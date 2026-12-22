package billing

// Stripe over its HTTP API, from the official documentation:
// customers           https://docs.stripe.com/api/customers/create
// checkout            https://docs.stripe.com/api/checkout/sessions/create
// customer portal     https://docs.stripe.com/api/customer_portal/sessions/create
// subscriptions       https://docs.stripe.com/api/subscriptions/list
// close a checkout    https://docs.stripe.com/api/checkout/sessions/expire
// API version         https://docs.stripe.com/api/versioning ("The current version is 2026-12-16.endive")
// webhook signatures  https://docs.stripe.com/webhooks
// idempotency         https://docs.stripe.com/api/idempotent_requests

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	stripeAPI = "https://api.stripe.com"
	// stripeVersion pins the shape of the answers.
	stripeVersion    = "2026-12-16.endive"
	webhookTolerance = 5 * time.Minute
)

// Stripe implements Provider.
type Stripe struct {
	SecretKey     string
	WebhookSecret string
	// BaseURL replaces api.stripe.com in tests; no setting reaches it.
	BaseURL string
	HTTP    *http.Client
}

func (s *Stripe) client() *http.Client {
	if s.HTTP != nil {
		return s.HTTP
	}
	// The key is sent with every request: never follow a redirect with it.
	return &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (s *Stripe) do(ctx context.Context, method, path string, form url.Values, idempotencyKey string, out any) error {
	base := s.BaseURL
	if base == "" {
		base = stripeAPI
	}
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, body)
	if err != nil {
		return err
	}
	req.SetBasicAuth(s.SecretKey, "")
	req.Header.Set("Stripe-Version", stripeVersion)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	res, err := s.client().Do(req)
	if err != nil {
		return fmt.Errorf("stripe %s %s: %w", method, path, err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		var e struct {
			Error struct{ Type, Code string }
		}
		_ = json.Unmarshal(raw, &e)
		return fmt.Errorf("stripe %s %s: status %d %s %s", method, path, res.StatusCode, e.Error.Type, e.Error.Code)
	}
	return json.Unmarshal(raw, out)
}

// CreateCustomer implements Provider.
func (s *Stripe) CreateCustomer(ctx context.Context, name, email, workspaceID, idempotencyKey string) (string, error) {
	var out struct{ ID string }
	form := url.Values{"name": {name}, "metadata[workspace_id]": {workspaceID}}
	if email != "" {
		form.Set("email", email)
	}
	err := s.do(ctx, http.MethodPost, "/v1/customers", form, idempotencyKey, &out)
	if err == nil && out.ID == "" {
		err = errors.New("stripe: customer without id")
	}
	return out.ID, err
}

// Checkout implements Provider.
func (s *Stripe) Checkout(ctx context.Context, r CheckoutRequest) (string, string, error) {
	var out struct{ ID, URL string }
	form := url.Values{"mode": {"subscription"}, "customer": {r.CustomerID}, "line_items[0][price]": {r.PriceID}, "line_items[0][quantity]": {"1"},
		"success_url": {r.SuccessURL}, "cancel_url": {r.CancelURL}}
	err := s.do(ctx, http.MethodPost, "/v1/checkout/sessions", form, r.IdempotencyKey, &out)
	if err == nil && out.ID == "" {
		err = errors.New("stripe: checkout session without id")
	}
	page, err := httpsURL(out.URL, err)
	return out.ID, page, err
}

// CloseCheckout implements Provider. Only an open session can be expired, so it is read first.
func (s *Stripe) CloseCheckout(ctx context.Context, sessionID string) (bool, error) {
	path := "/v1/checkout/sessions/" + url.PathEscape(sessionID)
	var session struct{ Status string }
	if err := s.do(ctx, http.MethodGet, path, nil, "", &session); err != nil {
		return false, err
	}
	if session.Status != "open" {
		return session.Status == "complete", nil
	}
	return false, s.do(ctx, http.MethodPost, path+"/expire", url.Values{}, "", &session)
}

// Portal implements Provider.
func (s *Stripe) Portal(ctx context.Context, customerID, returnURL string) (string, error) {
	var out struct{ URL string }
	err := s.do(ctx, http.MethodPost, "/v1/billing_portal/sessions", url.Values{"customer": {customerID}, "return_url": {returnURL}}, "", &out)
	return httpsURL(out.URL, err)
}

// httpsURL refuses to send a person anywhere but to an https page.
func httpsURL(raw string, err error) (string, error) {
	if err != nil {
		return "", err
	}
	if u, perr := url.Parse(raw); perr != nil || u.Scheme != "https" || u.Host == "" {
		return "", errors.New("stripe: no page address in the answer")
	}
	return raw, nil
}

// Subscriptions implements Provider.
func (s *Stripe) Subscriptions(ctx context.Context, customerID string) ([]Subscription, error) {
	var all []Subscription
	after := ""
	for range 10 { // far more than one customer of this product can have
		query := url.Values{"customer": {customerID}, "status": {"all"}, "limit": {"100"}}
		if after != "" {
			query.Set("starting_after", after)
		}
		var out struct {
			HasMore bool `json:"has_more"`
			Data    []struct {
				ID       string
				Customer string
				Status   string
				Created  int64
				Items    struct {
					Data []struct {
						Price struct{ ID string }
					}
				}
			}
		}
		if err := s.do(ctx, http.MethodGet, "/v1/subscriptions?"+query.Encode(), nil, "", &out); err != nil {
			return nil, err
		}
		for _, x := range out.Data {
			if x.ID == "" || x.Status == "" {
				return nil, errors.New("stripe: incomplete subscription")
			}
			sub := Subscription{ID: x.ID, CustomerID: x.Customer, Status: x.Status, Created: x.Created}
			for _, item := range x.Items.Data {
				sub.PriceIDs = append(sub.PriceIDs, item.Price.ID)
			}
			all, after = append(all, sub), x.ID
		}
		if !out.HasMore || len(out.Data) == 0 {
			return all, nil
		}
	}
	return nil, errors.New("stripe: too many subscriptions")
}

// ParseWebhook implements Provider: HMAC-SHA256 of "<t>.<payload>" against every v1 signature of the header.
func (s *Stripe) ParseWebhook(payload []byte, header string, now time.Time) (Event, error) {
	var ts string
	var sigs [][]byte
	for _, part := range strings.Split(header, ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch k {
		case "t":
			ts = v
		case "v1":
			if b, err := hex.DecodeString(v); err == nil {
				sigs = append(sigs, b)
			}
		}
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || s.WebhookSecret == "" || now.Sub(time.Unix(sec, 0)).Abs() > webhookTolerance {
		return Event{}, ErrSignature
	}
	mac := hmac.New(sha256.New, []byte(s.WebhookSecret))
	mac.Write([]byte(ts + "."))
	mac.Write(payload)
	want := mac.Sum(nil)
	ok := false
	for _, sig := range sigs {
		ok = hmac.Equal(sig, want) || ok
	}
	if !ok {
		return Event{}, ErrSignature
	}
	// Id and type first: an event that concerns no subscription may shape its object any way it likes.
	var head struct{ ID, Type string }
	if err := json.Unmarshal(payload, &head); err != nil || head.ID == "" {
		return Event{}, errors.New("stripe: invalid event")
	}
	ev := Event{ID: head.ID, Type: head.Type}
	if !relevant(head.Type) {
		return ev, nil
	}
	var raw struct {
		Data struct {
			Object struct{ Customer expandable }
		}
	}
	if err := json.Unmarshal(payload, &raw); err != nil {
		return Event{}, errors.New("stripe: invalid event")
	}
	ev.CustomerID = string(raw.Data.Object.Customer)
	return ev, nil
}

// relevant reports whether an event of this type can change a subscription.
func relevant(t string) bool {
	return t == "checkout.session.completed" || t == "invoice.paid" || t == "invoice.payment_failed" || strings.HasPrefix(t, "customer.subscription.")
}

// expandable is a reference that is an id, or the whole object when expanded.
type expandable string

func (e *expandable) UnmarshalJSON(b []byte) error {
	var id string
	if json.Unmarshal(b, &id) != nil {
		var o struct{ ID string }
		if err := json.Unmarshal(b, &o); err != nil {
			return err
		}
		id = o.ID
	}
	*e = expandable(id)
	return nil
}
