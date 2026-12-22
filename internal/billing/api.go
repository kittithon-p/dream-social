package billing

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/idempotency"
	"github.com/kittithon-p/dream-social/internal/store"
)

// WebhookPath is where the provider delivers events; the signature authenticates them.
const WebhookPath = "/webhooks/billing"

const maxWebhookBody = 1 << 20

// WorkspaceRoutes mounts below /workspaces/{workspaceID}, behind workspace.Resolve, a browser session and
// billing.manage.
func (s *Service) WorkspaceRoutes(r chi.Router) {
	r.Get("/billing", s.on(s.handleGet))
	r.Post("/billing/checkout", s.on(s.handleCheckout))
	r.Post("/billing/portal", s.on(s.handlePortal))
}

// PublicRoutes mounts the webhook on the root router.
func (s *Service) PublicRoutes(r chi.Router) { r.Post(WebhookPath, s.on(s.handleWebhook)) }

func (s *Service) on(h httpx.HandlerFunc) http.HandlerFunc {
	return httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		if s == nil {
			return httpx.NotFound("route not found")
		}
		return h(w, r)
	})
}

// Offer is a plan that can be bought. Prices are shown by the provider's page.
type Offer struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// Status is what the billing page shows.
type Status struct {
	PlanCode   *string    `json:"plan_code"`
	Status     string     `json:"status"` // the provider's subscription status, "" without one
	GraceUntil *time.Time `json:"grace_until"`
	// Subscribed means changes are made on the portal; otherwise a plan is bought through checkout.
	Subscribed bool    `json:"subscribed"`
	Portal     bool    `json:"portal_available"`
	Offers     []Offer `json:"offers"`
}

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	out := Status{Offers: []Offer{}}
	row, err := s.q().PlanSubscriptionGet(ctx, identity.AccessFrom(ctx).WorkspaceID)
	switch {
	case err == nil:
		out.PlanCode, out.Status, out.GraceUntil, out.Portal, out.Subscribed = row.PlanCode, row.Status, row.GraceUntil, true, hasLiveSubscription(row)
	case !db.IsNotFound(err):
		return err
	}
	plans, err := s.q().PlanList(ctx)
	if err != nil {
		return err
	}
	for _, p := range plans {
		if p.ArchivedAt == nil && p.PriceID != nil {
			out.Offers = append(out.Offers, Offer{Code: p.Code, Name: p.Name})
		}
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func unavailable(err error, s *Service, r *http.Request) error {
	s.log().ErrorContext(r.Context(), "billing: the payment provider refused or did not answer", "err", err)
	return httpx.Coded(http.StatusBadGateway, "billing_unavailable", nil)
}

func (s *Service) handleCheckout(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		PlanCode string `json:"plan_code"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	ws := identity.AccessFrom(ctx).WorkspaceID
	p := identity.PrincipalFrom(ctx)
	plan, err := s.q().PlanGet(ctx, req.PlanCode)
	if db.IsNotFound(err) || (err == nil && (plan.ArchivedAt != nil || plan.PriceID == nil)) {
		return httpx.Validation{"plan_code": "not a plan that can be bought"}.Err()
	}
	if err != nil {
		return err
	}
	// Paying would change nothing while the operator has decided the plan.
	if _, err := s.q().PlanOverrideGet(ctx, ws); err == nil {
		return httpx.Coded(http.StatusConflict, "billing_plan_set_by_operator", nil)
	} else if !db.IsNotFound(err) {
		return err
	}
	row, err := s.q().PlanSubscriptionGet(ctx, ws)
	if db.IsNotFound(err) {
		// The customer exists and is stored before anything is paid, so every event maps through our own table.
		workspace, err := s.q().GetWorkspace(ctx, ws)
		if err != nil {
			return err
		}
		customer, err := s.Provider.CreateCustomer(ctx, workspace.Name, p.Email, ws.String(), "customer:"+ws.String()+":"+p.UserID.String())
		if err != nil {
			return unavailable(err, s, r)
		}
		if err := s.q().BillingCustomerCreate(ctx, store.BillingCustomerCreateParams{WorkspaceID: ws, CustomerID: customer}); err != nil {
			return err
		}
		if row, err = s.q().PlanSubscriptionGet(ctx, ws); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	page, err := s.openCheckout(ctx, r, row.CustomerID, plan)
	if errors.Is(err, errSubscribed) {
		// The provider knows of a subscription that we may not have heard of yet.
		if serr := s.sync(ctx, syncJob{CustomerID: row.CustomerID}); serr != nil {
			return serr
		}
		return httpx.Coded(http.StatusConflict, "billing_subscription_exists", nil)
	}
	if err != nil {
		return err
	}
	idempotency.MarkSensitive(w)
	httpx.Data(w, http.StatusOK, map[string]string{"url": page})
	return nil
}

var errSubscribed = errors.New("billing: already subscribed")

// openCheckout makes the one payment page of a workspace. The row is locked throughout: the page opened before is
// closed first, and nothing is opened while the provider knows of a subscription.
func (s *Service) openCheckout(ctx context.Context, r *http.Request, customerID string, plan store.Plan) (string, error) {
	page := ""
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		row, err := q.BillingByCustomerForUpdate(ctx, customerID)
		if err != nil {
			return err
		}
		subscribed := func() error {
			subs, err := s.subscriptions(ctx, customerID)
			if err != nil {
				return unavailable(err, s, r)
			}
			if slices.ContainsFunc(subs, func(x Subscription) bool { return !ended(x.Status) && x.Status != "incomplete" }) {
				return errSubscribed
			}
			return nil
		}
		if err := subscribed(); err != nil {
			return err
		}
		if row.CheckoutSessionID != nil {
			paid, err := s.Provider.CloseCheckout(ctx, *row.CheckoutSessionID)
			if err != nil {
				return unavailable(err, s, r)
			}
			if paid { // between the two questions
				if err := subscribed(); err != nil {
					return err
				}
			}
		}
		base := strings.TrimRight(s.AppURL, "/") + "/settings?billing="
		session, url, err := s.Provider.Checkout(ctx, CheckoutRequest{CustomerID: customerID, PriceID: *plan.PriceID, SuccessURL: base + "success", CancelURL: base + "cancelled",
			// A retry after a failed write gets the same page.
			IdempotencyKey: "checkout:" + customerID + ":" + value(row.CheckoutSessionID) + ":" + *plan.PriceID})
		if err != nil {
			return unavailable(err, s, r)
		}
		page = url
		if err := q.BillingSetCheckout(ctx, store.BillingSetCheckoutParams{WorkspaceID: row.WorkspaceID, CheckoutSessionID: &session}); err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &row.WorkspaceID, Action: "billing.checkout", TargetType: "plan", TargetID: plan.Code})
	})
	return page, err
}

func (s *Service) handlePortal(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	ws := identity.AccessFrom(ctx).WorkspaceID
	row, err := s.q().PlanSubscriptionGet(ctx, ws)
	if db.IsNotFound(err) {
		return httpx.Coded(http.StatusConflict, "billing_no_customer", nil)
	}
	if err != nil {
		return err
	}
	url, err := s.Provider.Portal(ctx, row.CustomerID, strings.TrimRight(s.AppURL, "/")+"/settings")
	if err != nil {
		return unavailable(err, s, r)
	}
	if err := audit.Record(ctx, s.q(), r.UserAgent(), audit.Entry{WorkspaceID: &ws, Action: "billing.portal", TargetType: "workspace", TargetID: ws.String()}); err != nil {
		return err
	}
	idempotency.MarkSensitive(w) // the address opens the customer's billing pages
	httpx.Data(w, http.StatusOK, map[string]string{"url": url})
	return nil
}

// handleWebhook checks the signature and queues the work; the answer does not wait for the provider's API.
func (s *Service) handleWebhook(w http.ResponseWriter, r *http.Request) error {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxWebhookBody))
	if err != nil {
		return &httpx.Error{Status: http.StatusRequestEntityTooLarge, Code: "body_too_large", Message: "body too large"}
	}
	ev, err := s.Provider.ParseWebhook(body, r.Header.Get("Stripe-Signature"), s.now())
	if errors.Is(err, ErrSignature) {
		return httpx.Unauthorized("invalid_signature", "invalid signature")
	}
	if err != nil {
		return httpx.BadRequest("invalid_json", "invalid event")
	}
	ctx := r.Context()
	if ev.CustomerID != "" {
		err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
			row, err := q.BillingByCustomer(ctx, ev.CustomerID)
			if db.IsNotFound(err) {
				return nil
			}
			if err != nil {
				return err
			}
			if seen, err := q.BillingEventSeen(ctx, ev.ID); err != nil || seen {
				return err
			}
			_, err = outbox.Enqueue(ctx, q, &row.WorkspaceID, TopicSync, syncJob{EventID: ev.ID, CustomerID: ev.CustomerID}, time.Time{})
			return err
		})
		if err != nil {
			return err
		}
	}
	httpx.Data(w, http.StatusOK, map[string]bool{"received": true})
	return nil
}
