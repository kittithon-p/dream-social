package automation_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/ai"
	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/automation"
	"github.com/kittithon-p/dream-social/internal/integrations"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/mock"
	"github.com/kittithon-p/dream-social/internal/socialaccounts"
	"github.com/kittithon-p/dream-social/internal/store"
)

// fakeAI writes a fixed text and checks it like the real service.
type fakeAI struct {
	text   string
	calls  atomic.Int32
	during func() // runs while the model is "writing"
	mu     sync.Mutex
	asked  []string // the platform of each request
}

func (f *fakeAI) Generate(_ context.Context, req ai.Request) (ai.Result, error) {
	f.calls.Add(1)
	f.mu.Lock()
	f.asked = append(f.asked, req.Platform)
	f.mu.Unlock()
	if f.during != nil {
		f.during()
	}
	issues := ai.CheckFacts(f.text, req.Sources)
	return ai.Result{Text: f.text, Issues: issues, NeedsReview: len(issues) > 0 || ai.HasFacts(f.text)}, nil
}

type fixture struct {
	t    *testing.T
	env  *apitest.Env
	o    apitest.Owner
	svc  *automation.Service
	ai   *fakeAI
	acct uuid.UUID
}

func setup(t *testing.T, policy map[string]any) *fixture {
	f := &fixture{t: t, ai: &fakeAI{text: "บทความใหม่มาแล้ว"}}
	f.env = apitest.New(t, func(e *apitest.Env, m apitest.Mounts) {
		reg, err := social.NewRegistry(true, mock.New())
		if err != nil {
			t.Fatal(err)
		}
		n := notify.New(e.Pool, e.Keys, "http://app.test", false)
		engine := publishing.New(publishing.Deps{Pool: e.Pool, Registry: reg, Credentials: publishing.KeyringCredentials{Keys: e.Keys}, Notifier: n,
			Log: slog.New(slog.NewTextHandler(io.Discard, nil))}, publishing.Options{})
		eng := posts.FromPublishing(engine)
		ap := approval.New(e.Pool, n, eng)
		posts.New(e.Pool, ap, eng, nil).Routes(m.WS)
		ap.Routes(m.WS)
		socialaccounts.New(e.Pool, e.Keys, reg, n, "http://app.test", false).Routes(m.WS)
		f.svc = automation.New(e.Pool, e.Keys, engine, ap, n, f.ai)
		f.svc.Webhooks = safehttp.New(safehttp.Options{AllowPrefixes: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}, AllowAnyPort: true, MaxRedirects: -1})
		f.svc.Routes(m.WS)
		f.svc.PublicRoutes(m.Root)
	})
	f.o = f.env.NewOwner("owner@example.com", policy)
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

func (f *fixture) rule(trigger string, extra map[string]any, actions ...map[string]any) automation.DTO {
	f.t.Helper()
	body := map[string]any{"brand_id": f.o.BrandA, "name": "rule " + trigger, "trigger_type": trigger, "actions": actions}
	for k, v := range extra {
		body[k] = v
	}
	return apitest.Data[automation.DTO](f.o.C.Do("POST", apitest.WS(f.o.WS, "/automations"), body).Expect(201))
}

func (f *fixture) article(title string) integrations.ArticleEvent {
	f.t.Helper()
	a, err := f.env.Q().IntgInsertArticle(context.Background(), store.IntgInsertArticleParams{WorkspaceID: f.o.WS, BrandID: f.o.BrandA,
		Url: "https://example.com/" + uuid.NewString(), Title: title, Tags: []string{"news"}, Status: "published", ContentHash: []byte(title)})
	if err != nil {
		f.t.Fatal(err)
	}
	return integrations.ArticleEvent{WorkspaceID: f.o.WS, BrandID: f.o.BrandA, ArticleID: a.ID, Event: integrations.EventPublished, Revision: a.Revision}
}

func (f *fixture) runs(id uuid.UUID) []automation.RunDTO {
	f.t.Helper()
	return apitest.Data[[]automation.RunDTO](f.o.C.Do("GET", apitest.WS(f.o.WS, "/automations/"+id.String()+"/runs"), nil).Expect(200))
}

var draft = map[string]any{"type": "create_draft"}
var request = map[string]any{"type": "request_approval"}
var schedule = map[string]any{"type": "schedule_post"}

func TestArticleToDraftOnceAndScheduleAfterApproval(t *testing.T) {
	f := setup(t, nil) // manual approval
	a := f.rule("article_published", map[string]any{"conditions": []any{map[string]any{"field": "tag", "op": "has", "value": "news"}}}, draft, request, schedule)
	skip := f.rule("article_published", map[string]any{"conditions": []any{map[string]any{"field": "tag", "op": "has", "value": "sport"}}}, draft)
	ev := f.article("เรื่องใหม่")
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if err := f.svc.OnArticle(context.Background(), ev); err != nil && !strings.Contains(err.Error(), "in progress") {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n := f.scalar("SELECT count(*) FROM posts"); n != "1" {
		t.Fatalf("posts = %s", n)
	}
	if got := f.runs(skip.ID); len(got) != 1 || got[0].Status != "condition_false" {
		t.Fatalf("skip = %+v", got)
	}
	run := f.runs(a.ID)[0]
	var out automation.Output
	if err := json.Unmarshal(run.Output, &out); err != nil || run.Status != "succeeded" || !out.PendingSchedule {
		t.Fatalf("run = %+v %s", run, run.Output)
	}
	post := out.PostID.String()
	if got := f.scalar("SELECT status || '|' || created_by_type || '|' || (article_id IS NOT NULL)::text FROM posts"); got != "PENDING_REVIEW|system|true" {
		t.Fatalf("post = %s", got)
	}
	f.o.C.Do("POST", apitest.WS(f.o.WS, "/posts/"+post+"/approve"), nil).Expect(200)
	for range 2 {
		if err := f.svc.Tick(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.scalar("SELECT status FROM posts"); got != "SCHEDULED" {
		t.Fatalf("after approval = %s (%s)", got, f.scalar("SELECT output FROM automation_runs WHERE automation_id = $1", a.ID))
	}
}

func TestAITextCountsAsAIAndUnsupportedFactsAreNotSubmitted(t *testing.T) {
	f := setup(t, map[string]any{"mode": "automatic"})
	useAI := map[string]any{"type": "create_draft", "use_ai": true}
	a := f.rule("article_published", nil, useAI, request, schedule)
	if err := f.svc.OnArticle(context.Background(), f.article("หนึ่ง")); err != nil {
		t.Fatal(err)
	}
	// Automatic brand, but AI wrote it and self approval is off: a person has to decide.
	if got := f.scalar("SELECT status || '|' || created_by_type FROM posts"); got != "PENDING_REVIEW|automation" {
		t.Fatalf("post = %s", got)
	}
	f.ai.text = "สมัครภายใน 31 ม.ค. ค่าสมัคร 300 บาท"
	if err := f.svc.OnArticle(context.Background(), f.article("สอง")); err != nil {
		t.Fatal(err)
	}
	if got := f.scalar("SELECT count(*) FROM posts WHERE status = 'DRAFT'"); got != "1" {
		t.Fatalf("invented facts were submitted: %s drafts", got)
	}
	if got := f.runs(a.ID)[0]; got.Status != "needs_review" {
		t.Fatalf("run = %+v", got)
	}
	if f.scalar("SELECT count(*) FROM publishing_jobs") != "0" {
		t.Fatal("unreviewed AI text was scheduled")
	}
}

func TestPauseRateLimitLoopAndDryRun(t *testing.T) {
	f := setup(t, nil)
	a := f.rule("article_published", map[string]any{"max_runs_per_hour": 1}, draft)
	sample := f.article("ตัวอย่าง")
	dry := apitest.Data[automation.DryRunResult](f.o.C.Do("POST", apitest.WS(f.o.WS, "/automations/"+a.ID.String()+"/dry-run"), map[string]any{"article_id": sample.ArticleID}).Expect(200))
	if !dry.WouldRun || len(dry.Steps) != 1 || f.scalar("SELECT count(*) FROM posts") != "0" || f.scalar("SELECT count(*) FROM automation_runs") != "0" {
		t.Fatalf("dry run = %+v", dry)
	}
	p := apitest.WS(f.o.WS, "/automations/"+a.ID.String())
	f.o.C.Do("POST", p+"/pause", nil).Expect(200)
	if err := f.svc.OnArticle(context.Background(), sample); err != nil || len(f.runs(a.ID)) != 0 {
		t.Fatal("a paused rule ran", err)
	}
	f.o.C.Do("POST", p+"/resume", nil).Expect(200)
	for range 2 {
		if err := f.svc.OnArticle(context.Background(), f.article("x")); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.runs(a.ID); len(got) != 2 || got[0].Status != "skipped_rate" {
		t.Fatalf("rate = %+v", got)
	}
	// An event that this rule already caused is not handled again.
	row, err := f.env.Q().AutoGet(context.Background(), store.AutoGetParams{WorkspaceID: f.o.WS, ID: a.ID})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Fire(context.Background(), row, automation.Event{WorkspaceID: f.o.WS, BrandID: f.o.BrandA, Trigger: a.TriggerType, Key: "loop", Chain: []uuid.UUID{a.ID}}); err != nil {
		t.Fatal(err)
	}
	if got := f.scalar("SELECT status FROM automation_runs WHERE dedupe_key = 'loop'"); got != "skipped_loop" {
		t.Fatalf("loop = %s", got)
	}
}

func TestCancelAndSignedWebhook(t *testing.T) {
	var got atomic.Value
	hookSrv := httptest.NewTLSServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got.Store(r.Header.Get("X-DS-Signature") + "|" + r.Header.Get("X-DS-Delivery"))
	}))
	t.Cleanup(hookSrv.Close)
	f := setup(t, nil)
	// Trust the certificate of the stub; the SSRF checks stay as they are.
	transport, ok := f.svc.Webhooks.HTTPClient().Transport.(*http.Transport)
	if !ok {
		t.Fatal("unexpected transport")
	}
	transport.TLSClientConfig = hookSrv.Client().Transport.(*http.Transport).TLSClientConfig
	hook := apitest.Data[automation.WebhookDTO](f.o.C.Do("POST", apitest.WS(f.o.WS, "/automation-webhooks"), map[string]any{"brand_id": f.o.BrandA, "name": "h", "url": hookSrv.URL}).Expect(201))
	if hook.Secret == "" {
		t.Fatal("no secret")
	}
	f.rule("article_published", nil, draft, request)
	f.rule("article_unpublished", nil, map[string]any{"type": "cancel_post"}, map[string]any{"type": "call_webhook", "webhook_id": hook.ID})
	ev := f.article("จะถูกถอน")
	if err := f.svc.OnArticle(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	ev.Event, ev.Revision = integrations.EventUnpublished, ev.Revision+1
	if err := f.svc.OnArticle(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	for f.drain(automation.TopicCancel) {
	}
	if s := f.scalar("SELECT status FROM posts"); s != "CANCELLED" {
		t.Fatalf("post = %s (%s)", s, f.scalar("SELECT string_agg(COALESCE(error, status), ';') FROM automation_runs"))
	}
	handlers := map[string]outbox.Handler{}
	f.svc.RegisterHandlers(handlers)
	id := uuid.MustParse(f.scalar("SELECT id FROM outbox_events WHERE topic = $1", automation.TopicWebhook))
	row, err := f.env.Q().GetOutboxEvent(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 { // a redelivery after success sends nothing
		if err := handlers[automation.TopicWebhook](context.Background(), row); err != nil {
			t.Fatal(err)
		}
		if f.scalar("SELECT attempts FROM webhook_deliveries") != "1" {
			t.Fatal("sent twice")
		}
	}
	if sig, _ := got.Load().(string); !strings.HasPrefix(sig, "t=") || !strings.Contains(sig, ",v1=") || !strings.Contains(sig, ":1") {
		t.Fatalf("delivery headers = %q", sig)
	}
}

func TestPermissionsAndValidation(t *testing.T) {
	f := setup(t, nil)
	url := apitest.WS(f.o.WS, "/automations")
	f.o.C.Do("POST", url, map[string]any{"brand_id": f.o.BrandA, "name": "n", "trigger_type": "engagement_threshold", "actions": []any{draft}}).Expect(422)
	f.o.C.Do("POST", url, map[string]any{"brand_id": f.o.BrandA, "name": "n", "trigger_type": "article_published", "actions": []any{map[string]any{"type": "delete_everything"}}}).Expect(422)
	f.o.C.Do("POST", url, map[string]any{"brand_id": f.o.BrandA, "name": "n", "trigger_type": "article_published",
		"actions": []any{map[string]any{"type": "create_draft", "account_ids": []any{uuid.New()}}}}).Expect(422)
	a := f.rule("post_published", nil, map[string]any{"type": "send_notification", "message": "เผยแพร่แล้ว {{title}}"})
	u := f.env.User("e@example.com", "e")
	f.env.Member(f.o.WS, u, apitest.RoleEditor, nil)
	f.env.As(u).Do("POST", url, map[string]any{"brand_id": f.o.BrandA, "name": "n", "trigger_type": "article_published", "actions": []any{draft}}).Expect(403)
	other := f.env.User("m@example.com", "m")
	f.env.Member(f.o.WS, other, apitest.RoleManager, []uuid.UUID{f.o.BrandB})
	f.env.As(other).Do("GET", url+"/"+a.ID.String(), nil).Expect(404)
	f.env.As(other).Do("POST", url, map[string]any{"brand_id": f.o.BrandA, "name": "n", "trigger_type": "article_published", "actions": []any{draft}}).Expect(404)
	if err := f.svc.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// drain runs one due outbox event of a topic and reports whether there was one.
func (f *fixture) drain(topic string) bool {
	f.t.Helper()
	id := f.scalar("SELECT id FROM outbox_events WHERE topic = $1 AND status = 'pending' AND available_at <= now() ORDER BY available_at LIMIT 1", topic)
	if id == "" {
		return false
	}
	handlers := map[string]outbox.Handler{}
	f.svc.RegisterHandlers(handlers)
	ev, err := f.env.Q().GetOutboxEvent(context.Background(), uuid.MustParse(id))
	if err != nil {
		f.t.Fatal(err)
	}
	if err := handlers[topic](context.Background(), ev); err != nil {
		f.t.Fatal(err)
	}
	if err := f.env.Q().MarkOutboxProcessed(context.Background(), ev.ID); err != nil {
		f.t.Fatal(err)
	}
	return true
}

func TestAIRuleTextEditorAndChangedArticle(t *testing.T) {
	f := setup(t, map[string]any{"mode": "automatic", "require_different_approver": true})
	// An AI client wrote the rule text: AI-created, so an automatic brand still needs a person.
	key := f.env.AsKey(f.o.WS, f.o.UserID, []string{"automation.read", "automation.manage", "posts.draft"}, true)
	body := map[string]any{"brand_id": f.o.BrandA, "name": "ai", "trigger_type": "article_published",
		"actions": []any{map[string]any{"type": "create_draft", "template": "ข้อความจาก AI"}, request}}
	rule := apitest.Data[automation.DTO](key.Do("POST", apitest.WS(f.o.WS, "/automations"), body).Expect(201))
	if err := f.svc.OnArticle(context.Background(), f.article("หนึ่ง")); err != nil {
		t.Fatal(err)
	}
	if got := f.scalar("SELECT status || '|' || created_by_type FROM posts"); got != "PENDING_REVIEW|automation" {
		t.Fatalf("post = %s", got)
	}
	// The person who last edited the rule is the author and may not approve its post.
	manager := f.env.User("m@example.com", "m")
	f.env.Member(f.o.WS, manager, apitest.RoleManager, nil)
	f.env.AsKey(f.o.WS, manager, []string{"automation.read", "automation.manage", "posts.draft"}, true).Do("PUT", apitest.WS(f.o.WS, "/automations/"+rule.ID.String()), body).Expect(200)
	if err := f.svc.OnArticle(context.Background(), f.article("สอง")); err != nil {
		t.Fatal(err)
	}
	post := f.scalar("SELECT id FROM posts ORDER BY created_at DESC LIMIT 1")
	f.env.As(manager).Do("POST", apitest.WS(f.o.WS, "/posts/"+post+"/approve"), nil).ExpectErr(403, "self_approval_forbidden")
	f.o.C.Do("POST", apitest.WS(f.o.WS, "/posts/"+post+"/approve"), nil).Expect(200)

	// The article changes while the AI is writing: nothing is created from the old text.
	f.o.C.Do("POST", apitest.WS(f.o.WS, "/automations/"+rule.ID.String()+"/pause"), nil).Expect(200)
	ai := f.rule("article_published", nil, map[string]any{"type": "create_draft", "use_ai": true})
	ev := f.article("สาม")
	f.ai.during = func() {
		if _, err := f.env.Pool.Exec(context.Background(), "UPDATE articles SET revision = revision + 1 WHERE id = $1", ev.ArticleID); err != nil {
			t.Error(err)
		}
	}
	before := f.scalar("SELECT count(*) FROM posts")
	if err := f.svc.OnArticle(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	if got := f.runs(ai.ID)[0]; got.Status != "condition_false" || f.scalar("SELECT count(*) FROM posts") != before {
		t.Fatalf("run = %+v", got)
	}
}

func TestAnArchivedBrandGetsNoDraftFromARule(t *testing.T) {
	f := setup(t, nil)
	a := f.rule("article_published", nil, draft)
	ev := f.article("news")
	if _, err := f.env.Pool.Exec(context.Background(), "UPDATE brands SET status = 'archived' WHERE id = $1", f.o.BrandA); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.OnArticle(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	if n := f.scalar("SELECT count(*) FROM posts"); n != "0" {
		t.Fatalf("posts = %s (%+v)", n, f.runs(a.ID))
	}
}
