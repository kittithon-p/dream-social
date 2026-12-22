package events_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"

	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/events"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/mock"
	"github.com/kittithon-p/dream-social/internal/socialaccounts"
)

type call struct {
	header http.Header
	body   []byte
}

type receiver struct {
	mu     sync.Mutex
	calls  []call
	status int
}

// Do stands in for the network: the endpoint URL is checked by the API, sending is checked here.
func (r *receiver) Do(req *http.Request) (*http.Response, error) {
	body, _ := io.ReadAll(req.Body)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, call{req.Header.Clone(), body})
	rec := httptest.NewRecorder()
	rec.WriteHeader(r.status)
	return rec.Result(), nil
}

type queue struct{ jobs []uuid.UUID }

func (q *queue) EnqueueContext(_ context.Context, task *asynq.Task, _ ...asynq.Option) (*asynq.TaskInfo, error) {
	var p struct {
		JobID uuid.UUID `json:"job_id"`
	}
	_ = json.Unmarshal(task.Payload(), &p)
	q.jobs = append(q.jobs, p.JobID)
	return &asynq.TaskInfo{}, nil
}

type fixture struct {
	t        *testing.T
	env      *apitest.Env
	o        apitest.Owner
	svc      *events.Service
	engine   *publishing.Engine
	receiver *receiver
	acct     uuid.UUID
}

func setup(t *testing.T) *fixture {
	f := &fixture{t: t, receiver: &receiver{status: http.StatusNoContent}}
	f.env = apitest.New(t, func(e *apitest.Env, m apitest.Mounts) {
		reg, err := social.NewRegistry(true, mock.New())
		if err != nil {
			t.Fatal(err)
		}
		log := slog.New(slog.NewTextHandler(io.Discard, nil))
		n := notify.New(e.Pool, e.Keys, "http://app.test", false)
		f.engine = publishing.New(publishing.Deps{Pool: e.Pool, Registry: reg, Credentials: publishing.KeyringCredentials{Keys: e.Keys}, Notifier: n, Log: log}, publishing.Options{})
		eng := posts.FromPublishing(f.engine)
		ap := approval.New(e.Pool, n, eng)
		posts.New(e.Pool, ap, eng, nil).Routes(m.WS)
		ap.Routes(m.WS)
		socialaccounts.New(e.Pool, e.Keys, reg, n, "http://app.test", false).Routes(m.WS)
		f.svc = events.New(e.Pool, e.Keys, n, ratelimit.NewMemory(), log)
		f.svc.Client = f.receiver
		f.svc.Routes(m.WS)
	})
	f.o = f.env.NewOwner("owner@example.com", map[string]any{"mode": "manual", "levels": 1})
	f.acct = apitest.Data[socialaccounts.AccountDTO](f.o.C.Do("POST", apitest.WS(f.o.WS, "/social-accounts/mock"), map[string]any{"brand_id": f.o.BrandA, "display_name": "Mock"}).Expect(201)).ID
	return f
}

func (f *fixture) scalar(sql string, args ...any) string {
	f.t.Helper()
	var s string
	if err := f.env.Pool.QueryRow(context.Background(), "SELECT COALESCE(("+sql+")::text, '')", args...).Scan(&s); err != nil {
		f.t.Fatal(sql, ": ", err)
	}
	return s
}

func (f *fixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.env.Pool.Exec(context.Background(), sql, args...); err != nil {
		f.t.Fatal(err)
	}
}

// drain runs the queued events and deliveries until none is due; failed ones stay for their retry.
func (f *fixture) drain() {
	f.t.Helper()
	handlers := map[string]outbox.Handler{}
	f.svc.RegisterHandlers(handlers)
	for range 50 {
		id := f.scalar("SELECT id FROM outbox_events WHERE topic LIKE 'webhook.%' AND status = 'pending' AND available_at <= now() ORDER BY available_at, id LIMIT 1")
		if id == "" {
			return
		}
		ev, err := f.env.Q().GetOutboxEvent(context.Background(), uuid.MustParse(id))
		if err != nil {
			f.t.Fatal(err)
		}
		err = handlers[ev.Topic](context.Background(), ev)
		var later *outbox.Later
		if errors.As(err, &later) { // the same event waits
			f.exec("UPDATE outbox_events SET available_at = now() + make_interval(secs => $2), attempts = attempts + 1 WHERE id = $1", ev.ID, later.After.Seconds())
			continue
		}
		if err != nil {
			f.t.Fatal(ev.Topic, ": ", err)
		}
		if err := f.env.Q().MarkOutboxProcessed(context.Background(), ev.ID); err != nil {
			f.t.Fatal(err)
		}
	}
	f.t.Fatal("deliveries never end")
}

func (f *fixture) hook(body map[string]any) events.EndpointDTO {
	f.t.Helper()
	return apitest.Data[events.EndpointDTO](f.o.C.Do("POST", apitest.WS(f.o.WS, "/event-webhooks"), body).Expect(201))
}

func (f *fixture) publish(caption string) string {
	f.t.Helper()
	created := apitest.Data[posts.CreateResponse](f.o.C.Do("POST", apitest.WS(f.o.WS, "/posts"), map[string]any{"brand_id": f.o.BrandA,
		"title": "SECRETTITLE", "caption": caption, "targets": []map[string]any{{"social_account_id": f.acct}}}).Expect(201))
	p := apitest.WS(f.o.WS, "/posts/"+created.Post.ID.String())
	f.o.C.Do("POST", p+"/submit", nil).Expect(200)
	f.o.C.Do("POST", p+"/approve", nil).Expect(200)
	f.o.C.Do("POST", p+"/publish-now", nil).Expect(200)
	f.env.Pool.Exec(context.Background(), "UPDATE publishing_jobs SET run_at = now() - interval '1 second'") //nolint:errcheck // test
	q := &queue{}
	if _, err := f.engine.Dispatch(context.Background(), q); err != nil {
		f.t.Fatal(err)
	}
	for _, id := range q.jobs {
		if err := f.engine.ProcessJob(context.Background(), id); err != nil {
			f.t.Fatal(err)
		}
	}
	return created.Post.ID.String()
}

func verify(t *testing.T, c call, secret string) {
	t.Helper()
	parts := strings.Split(c.header.Get("X-DS-Signature"), ",")
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strings.TrimPrefix(parts[0], "t=") + "."))
	mac.Write(c.body)
	want := "v1=" + hex.EncodeToString(mac.Sum(nil))
	for _, p := range parts[1:] {
		if p == want {
			return
		}
	}
	t.Fatalf("signature %v does not match", parts)
}

func TestEventsAreSignedAndCarryNoContent(t *testing.T) {
	f := setup(t)
	hook := f.hook(map[string]any{"brand_id": f.o.BrandA, "name": "h", "url": "https://hooks.example.com/x", "events": events.Names})
	if hook.Secret == "" {
		t.Fatal("no secret")
	}
	postID := f.publish("SECRETCAPTION")
	f.drain()
	got := map[string]map[string]any{}
	for _, c := range f.receiver.calls {
		verify(t, c, hook.Secret)
		if strings.Contains(string(c.body), "SECRET") || strings.Contains(string(c.body), "Mock") {
			t.Errorf("content or names in the body: %s", c.body)
		}
		var body map[string]any
		if err := json.Unmarshal(c.body, &body); err != nil {
			t.Fatal(err)
		}
		if body["post_id"] != postID || c.header.Get("X-DS-Delivery") != body["id"] {
			t.Errorf("body %v, delivery %s", body, c.header.Get("X-DS-Delivery"))
		}
		got[body["event"].(string)] = body
	}
	for _, name := range []string{events.ReviewRequested, events.ApprovalDecided, events.PostPublished} {
		if got[name] == nil {
			t.Errorf("no %s among %v", name, got)
		}
	}
	if got[events.ApprovalDecided] != nil && got[events.ApprovalDecided]["decision"] != "approved" {
		t.Errorf("decision: %v", got[events.ApprovalDecided])
	}

	// The list never shows a secret; rotating signs with both secrets for a while.
	list := f.o.C.Do("GET", apitest.WS(f.o.WS, "/event-webhooks"), nil).Expect(200)
	if strings.Contains(string(list.Body), hook.Secret) {
		t.Error("the list shows the secret")
	}
	base := apitest.WS(f.o.WS, "/event-webhooks/"+hook.ID.String())
	rotated := apitest.Data[events.EndpointDTO](f.o.C.Do("POST", base+"/rotate-secret", nil).Expect(200))
	f.receiver.calls = nil
	f.o.C.Do("POST", base+"/ping", nil).Expect(202)
	f.drain()
	if len(f.receiver.calls) != 1 {
		t.Fatalf("ping calls: %d", len(f.receiver.calls))
	}
	verify(t, f.receiver.calls[0], hook.Secret)
	verify(t, f.receiver.calls[0], rotated.Secret)

	// Every attempt is recorded and a delivery can be sent again under the same id.
	log := apitest.Data[[]events.DeliveryDTO](f.o.C.Do("GET", base+"/deliveries", nil).Expect(200))
	if len(log) != 4 || log[0].Status != "delivered" || len(log[0].Attempts) != 1 {
		t.Fatalf("log: %+v", log)
	}
	f.o.C.Do("POST", base+"/deliveries/"+log[0].ID.String()+"/redeliver", nil).Expect(202)
	f.drain()
	if len(f.receiver.calls) != 2 || f.receiver.calls[1].header.Get("X-DS-Delivery") != log[0].DeliveryID {
		t.Fatalf("redeliver: %d calls", len(f.receiver.calls))
	}
}

func TestAFailingEndpointNeverStopsPublishingAndIsSwitchedOffOnlyAfterDays(t *testing.T) {
	f := setup(t)
	f.receiver.status = http.StatusInternalServerError
	hook := f.hook(map[string]any{"brand_id": f.o.BrandA, "name": "h", "url": "https://hooks.example.com/x", "events": []string{events.PostPublished}})
	postID := f.publish("x")
	f.drain()
	if s := f.scalar("SELECT status FROM posts WHERE id = $1", postID); s != "PUBLISHED" {
		t.Fatal("post", s)
	}
	base := apitest.WS(f.o.WS, "/event-webhooks/"+hook.ID.String())
	// One event waits, however often it is tried, and each wait is a future one.
	if f.scalar("SELECT count(*) || ' ' || bool_and(available_at > now()) FROM outbox_events WHERE topic = 'webhook.deliver' AND status = 'pending'") != "1 true" {
		t.Fatal(f.scalar("SELECT string_agg(topic || ' ' || status, ',') FROM outbox_events"))
	}
	// Failures in a row pause the endpoint: the waiting delivery is put off without a request.
	sent := len(f.receiver.calls)
	f.exec("UPDATE webhooks SET failure_count = 5, retry_after = now() + interval '5 minutes'")
	f.exec("UPDATE outbox_events SET available_at = now() WHERE topic = 'webhook.deliver' AND status = 'pending'")
	f.drain()
	if len(f.receiver.calls) != sent {
		t.Fatal("sent to a paused endpoint")
	}
	f.exec("UPDATE webhooks SET retry_after = NULL")
	exec := func(sql string) { f.exec(sql) }
	exec("UPDATE webhooks SET failure_count = 100") // many failures, but all just now
	f.o.C.Do("POST", base+"/ping", nil).Expect(202)
	f.drain()
	if f.scalar("SELECT active FROM webhooks") != "true" {
		t.Fatal("switched off within minutes")
	}
	exec("UPDATE webhooks SET failing_since = now() - interval '4 days'")
	f.o.C.Do("POST", base+"/ping", nil).Expect(202)
	f.drain()
	if f.scalar("SELECT active || ' ' || disabled_reason FROM webhooks") != "false failing" {
		t.Fatal("still on after days of failures")
	}
	if f.scalar("SELECT count(*) FROM notifications WHERE data ->> 'code' = 'webhook_disabled_failing'") != "1" {
		t.Error("the owner was not told")
	}
	exec("UPDATE post_targets SET published_at = now() - interval '2 days', scheduled_at = now() - interval '2 days'")
	f.publish("y")
	f.drain()
	if f.scalar("SELECT count(*) FROM webhook_deliveries WHERE status = 'ignored'") != "1" {
		t.Error("an event while off is not recorded as skipped")
	}
	enabled := apitest.Data[events.EndpointDTO](f.o.C.Do("POST", base+"/enable", nil).Expect(200))
	if !enabled.Active || enabled.FailureCount != 0 {
		t.Errorf("enabled: %+v", enabled)
	}
}

func TestWhoMaySubscribe(t *testing.T) {
	f := setup(t)
	limited := f.env.User("limited@example.com", "Limited")
	f.env.Member(f.o.WS, limited, "admin", []uuid.UUID{f.o.BrandA})
	c := f.env.As(limited)
	path := apitest.WS(f.o.WS, "/event-webhooks")
	body := map[string]any{"name": "all", "url": "https://hooks.example.com/x", "events": []string{events.PostPublished}}
	c.Do("POST", path, body).ExpectErr(403, "all_brands_required")
	body["brand_id"] = f.o.BrandB
	c.Do("POST", path, body).ExpectErr(404, "not_found")
	body["brand_id"], body["url"] = f.o.BrandA, "http://hooks.example.com/x"
	c.Do("POST", path, body).ExpectErr(422, "validation_failed")
	body["url"], body["events"] = "https://hooks.example.com/x", []string{"automation"}
	c.Do("POST", path, body).ExpectErr(422, "validation_failed")
	body["events"] = []string{events.PostPublished}
	hook := apitest.Data[events.EndpointDTO](c.Do("POST", path, body).Expect(201))

	// Its creator loses the brand: the next delivery pauses it instead of sending.
	if _, err := f.env.Pool.Exec(context.Background(), "UPDATE workspace_members SET status = 'suspended' WHERE user_id = $1", limited); err != nil {
		t.Fatal(err)
	}
	f.publish("x")
	f.drain()
	if len(f.receiver.calls) != 0 || f.scalar("SELECT disabled_reason FROM webhooks WHERE id = $1", hook.ID) != events.ReasonAccessLost {
		t.Fatalf("calls %d, reason %s", len(f.receiver.calls), f.scalar("SELECT disabled_reason FROM webhooks"))
	}
}
