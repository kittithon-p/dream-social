package billing_test

// Stripe is a local stub. No real key and no real Stripe service is used.

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/billing"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
)

const webhookSecret = "whsec_test_only"

type stripeStub struct {
	mu    sync.Mutex
	subs  map[string]map[string]any
	calls []string // method path idempotency-key form
	down  bool
}

func (s *stripeStub) set(id, customer, status, price string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.subs[id] = map[string]any{"id": id, "customer": customer, "status": status, "items": map[string]any{"data": []any{map[string]any{"price": map[string]any{"id": price}}}}}
}

func (s *stripeStub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = r.ParseForm()
	s.calls = append(s.calls, r.Method+" "+r.URL.Path+" "+r.Header.Get("Idempotency-Key")+" "+r.PostForm.Encode())
	if user, _, _ := r.BasicAuth(); user != "sk_test_stub" || r.Header.Get("Stripe-Version") == "" || s.down {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	var out any
	switch {
	case r.URL.Path == "/v1/customers":
		out = map[string]any{"id": "cus_1"}
	case r.URL.Path == "/v1/checkout/sessions":
		out = map[string]any{"url": "https://checkout.example/c/1"}
	case r.URL.Path == "/v1/billing_portal/sessions":
		out = map[string]any{"url": "https://billing.example/p/1"}
	case strings.HasPrefix(r.URL.Path, "/v1/subscriptions/"):
		sub, ok := s.subs[strings.TrimPrefix(r.URL.Path, "/v1/subscriptions/")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		out = sub
	}
	_ = json.NewEncoder(w).Encode(out)
}

type fixture struct {
	t        *testing.T
	env      *apitest.Env
	o        apitest.Owner
	svc      *billing.Service
	stub     *stripeStub
	guard    *plans.Guard
	handlers map[string]outbox.Handler
	now      time.Time
	events   int
}

func setup(t *testing.T) *fixture {
	f := &fixture{t: t, stub: &stripeStub{subs: map[string]map[string]any{}}, handlers: map[string]outbox.Handler{}, now: time.Now()}
	srv := httptest.NewServer(f.stub)
	t.Cleanup(srv.Close)
	f.env = apitest.New(t, func(e *apitest.Env, m apitest.Mounts) {
		f.svc = &billing.Service{Pool: e.Pool, Notifier: notify.New(e.Pool, e.Keys, "http://app.test", false), AppURL: "http://app.test", Grace: 14 * 24 * time.Hour,
			Now:      func() time.Time { return f.now },
			Provider: &billing.Stripe{SecretKey: "sk_test_stub", WebhookSecret: webhookSecret, BaseURL: srv.URL}}
		f.svc.WorkspaceRoutes(m.WS)
		f.svc.PublicRoutes(m.Root)
	})
	f.svc.RegisterHandlers(f.handlers)
	f.o = f.env.NewOwner("owner@example.com", nil)
	f.guard = &plans.Guard{Default: "free", Fallback: "lapsed", Now: func() time.Time { return f.now }}
	for code, price := range map[string]string{"free": "", "lapsed": "", "pro": "price_pro", "team": "price_team"} {
		if _, err := plans.Save(context.Background(), f.env.Q(), code, plans.Definition{Name: code, PriceID: price}); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func (f *fixture) path(suffix string) string { return apitest.WS(f.o.WS, suffix) }

func (f *fixture) scalar(sql string) string {
	f.t.Helper()
	var s string
	if err := f.env.Pool.QueryRow(context.Background(), "SELECT COALESCE(("+sql+")::text, '')").Scan(&s); err != nil {
		f.t.Fatal(sql, ": ", err)
	}
	return s
}

func sign(body []byte, at time.Time, secret string) string {
	ts := strconv.FormatInt(at.Unix(), 10)
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(ts + "."))
	m.Write(body)
	return "t=" + ts + ",v1=" + hex.EncodeToString(m.Sum(nil))
}

func (f *fixture) send(body []byte, header string) apitest.Resp {
	return f.env.Raw("POST", f.env.URL+billing.WebhookPath, body, map[string]string{"Stripe-Signature": header})
}

// deliver sends one subscription event and runs what it queued.
func (f *fixture) deliver(customer, sub string) []error {
	f.t.Helper()
	f.events++
	body := fmt.Appendf(nil, `{"id":"evt_%d","type":"customer.subscription.updated","data":{"object":{"object":"subscription","id":%q,"customer":%q,"status":"ignored"}}}`, f.events, sub, customer)
	f.send(body, sign(body, f.now, webhookSecret)).Expect(200)
	return f.drain()
}

func (f *fixture) drain() (errs []error) {
	f.t.Helper()
	ctx := context.Background()
	for range 20 {
		var id uuid.UUID
		if f.env.Pool.QueryRow(ctx, "SELECT id FROM outbox_events WHERE topic = $1 AND status NOT IN ('processed','dead') ORDER BY created_at LIMIT 1", billing.TopicSync).Scan(&id) != nil {
			return errs
		}
		ev, err := f.env.Q().GetOutboxEvent(ctx, id)
		if err != nil {
			f.t.Fatal(err)
		}
		if err := f.handlers[ev.Topic](ctx, ev); err != nil {
			errs = append(errs, err)
		}
		if err := f.env.Q().MarkOutboxProcessed(ctx, id); err != nil {
			f.t.Fatal(err)
		}
	}
	return errs
}

func (f *fixture) plan() (string, plans.Source) {
	f.t.Helper()
	p, err := f.guard.Effective(context.Background(), f.env.Q(), f.o.WS)
	if err != nil {
		f.t.Fatal(err)
	}
	return p.Code, p.Source
}

func (f *fixture) want(code string, source plans.Source) {
	f.t.Helper()
	if c, s := f.plan(); c != code || s != source {
		f.t.Fatalf("plan = %s (%s), want %s (%s)", c, s, code, source)
	}
}

func (f *fixture) checkout(plan string) apitest.Resp {
	return f.o.C.Do("POST", f.path("/billing/checkout"), map[string]any{"plan_code": plan})
}

func TestCheckoutAndPortal(t *testing.T) {
	f := setup(t)
	f.o.C.Do("POST", f.path("/billing/portal"), nil).ExpectErr(409, "billing_no_customer")
	f.checkout("free").Expect(422)
	f.checkout("nope").Expect(422)
	f.checkout("pro").Expect(200)
	f.checkout("pro").Expect(200)
	if len(f.stub.calls) != 3 {
		t.Fatal("one customer and two sessions, got", f.stub.calls)
	}
	first, second := f.stub.calls[1], f.stub.calls[2]
	if first != second || !strings.Contains(first, "customer=cus_1") || !strings.Contains(first, "price_pro") || !strings.Contains(first, "mode=subscription") {
		t.Fatal("two tabs must get one payment page:", first, second)
	}
	f.want("free", plans.SourceDefault) // nothing is paid yet
	f.o.C.Do("POST", f.path("/billing/portal"), nil).Expect(200)
	f.stub.set("sub_1", "cus_1", "active", "price_pro")
	f.deliver("cus_1", "sub_1")
	f.checkout("team").ExpectErr(409, "billing_subscription_exists")
	got := apitest.Data[billing.Status](f.o.C.Do("GET", f.path("/billing"), nil).Expect(200))
	if !got.Subscribed || got.Status != "active" || *got.PlanCode != "pro" || len(got.Offers) != 2 {
		t.Fatalf("%+v", got)
	}
	f.stub.down = true
	f.o.C.Do("POST", f.path("/billing/portal"), nil).ExpectErr(502, "billing_unavailable")
}

func TestWebhookSignatureAndReplay(t *testing.T) {
	f := setup(t)
	f.checkout("pro").Expect(200)
	body := []byte(`{"id":"evt_x","type":"invoice.paid","data":{"object":{"object":"invoice","customer":"cus_1","parent":{"subscription_details":{"subscription":"sub_1"}}}}}`)
	f.send(body, "").Expect(401)
	f.send(body, sign(body, f.now, "other")).Expect(401)
	f.send(body, sign(body, f.now.Add(-6*time.Minute), webhookSecret)).Expect(401)
	f.send(append([]byte(" "), body...), sign(body, f.now, webhookSecret)).Expect(401)
	if f.scalar("SELECT count(*) FROM outbox_events WHERE topic = 'billing.sync'") != "0" {
		t.Fatal("an unsigned event was queued")
	}
	f.stub.set("sub_1", "cus_1", "active", "price_pro")
	f.send(body, sign(body, f.now, webhookSecret)).Expect(200)
	if errs := f.drain(); len(errs) != 0 {
		t.Fatal(errs)
	}
	f.want("pro", plans.SourceSubscription)
	// Delivered again: nothing is queued.
	f.send(body, sign(body, f.now, webhookSecret)).Expect(200)
	if f.scalar("SELECT count(*) FROM outbox_events WHERE topic = 'billing.sync'") != "1" {
		t.Fatal("a replay was queued")
	}
}

func TestSubscriptionLifecycle(t *testing.T) {
	f := setup(t)
	f.checkout("pro").Expect(200)
	// The provider does not answer: the event is not marked as handled.
	f.stub.down = true
	if errs := f.deliver("cus_1", "sub_1"); len(errs) != 1 || f.scalar("SELECT count(*) FROM billing_events") != "0" {
		t.Fatal(errs)
	}
	f.stub.down = false
	f.stub.set("sub_1", "cus_1", "active", "price_pro")
	f.deliver("cus_1", "sub_1") // the state is read, whatever the event claimed
	f.want("pro", plans.SourceSubscription)

	// A second subscription and somebody else's are ignored.
	f.stub.set("sub_2", "cus_1", "canceled", "price_team")
	f.deliver("cus_1", "sub_2")
	f.want("pro", plans.SourceSubscription)
	f.stub.set("sub_1", "cus_other", "active", "price_team")
	f.deliver("cus_1", "sub_1")
	f.want("pro", plans.SourceSubscription)

	// Plan change, then an unknown price keeps the plan.
	f.stub.set("sub_1", "cus_1", "active", "price_team")
	f.deliver("cus_1", "sub_1")
	f.want("team", plans.SourceSubscription)
	f.stub.set("sub_1", "cus_1", "active", "price_unknown")
	f.deliver("cus_1", "sub_1")
	f.want("team", plans.SourceSubscription)

	// Failed payment: the grace period starts once.
	f.stub.set("sub_1", "cus_1", "past_due", "price_team")
	f.deliver("cus_1", "sub_1")
	until := f.scalar("SELECT grace_until FROM workspace_subscriptions")
	f.now = f.now.Add(10 * 24 * time.Hour)
	f.deliver("cus_1", "sub_1")
	if got := f.scalar("SELECT grace_until FROM workspace_subscriptions"); got != until {
		t.Fatal("the grace period moved", until, got)
	}
	f.want("team", plans.SourceSubscription)
	if n := f.scalar("SELECT count(*) FROM notifications WHERE data->>'code' = 'billing_past_due'"); n != "1" {
		t.Fatal("notifications", n)
	}
	f.now = f.now.Add(5 * 24 * time.Hour)
	f.want("lapsed", plans.SourceLapsed)

	// The provider stopped delivering: the daily re-read finds the end.
	f.stub.set("sub_1", "cus_1", "canceled", "price_team")
	if err := f.svc.Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.want("lapsed", plans.SourceLapsed)
	f.checkout("pro").Expect(200)
	f.stub.set("sub_3", "cus_1", "active", "price_pro")
	f.deliver("cus_1", "sub_3")
	f.want("pro", plans.SourceSubscription)
	// A late event of the old subscription changes nothing.
	f.deliver("cus_1", "sub_1")
	f.want("pro", plans.SourceSubscription)

	// The operator's decision wins over the subscription.
	if err := plans.Assign(context.Background(), f.env.Q(), f.o.WS, "free"); err != nil {
		t.Fatal(err)
	}
	f.want("free", plans.SourceOverride)
}

func TestBillingOff(t *testing.T) {
	env := apitest.New(t, func(_ *apitest.Env, m apitest.Mounts) {
		var off *billing.Service
		off.WorkspaceRoutes(m.WS)
		off.PublicRoutes(m.Root)
		off.RegisterHandlers(map[string]outbox.Handler{})
	})
	o := env.NewOwner("owner@example.com", nil)
	o.C.Do("GET", apitest.WS(o.WS, "/billing"), nil).ExpectErr(404, "not_found")
	env.Raw("POST", env.URL+billing.WebhookPath, []byte("{}"), nil).Expect(404)
	var off *billing.Service
	if err := off.Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
}
