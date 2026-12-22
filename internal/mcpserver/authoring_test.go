package mcpserver_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/ai"
	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/automation"
	"github.com/kittithon-p/dream-social/internal/integrations"
	"github.com/kittithon-p/dream-social/internal/oauthserver"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
)

// aiStub answers like the OpenAI Responses API and serves one article page. No real provider is ever called.
type aiStub struct {
	calls atomic.Int32
	url   string
	page  atomic.Value // text of the article
}

type authoring struct {
	ai           *ai.Service
	automation   *automation.Service
	integrations *integrations.Service
}

func authoringMounts(t *testing.T, e *apitest.Env, ap *approval.Service, engine *stubEngine, stub *aiStub) authoring {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/article" {
			text, _ := stub.page.Load().(string)
			_, _ = io.WriteString(w, `<html><head><meta property="og:title" content="Opening hours"></head><body><p>We open at nine. `+text+`</p></body></html>`)
			return
		}
		stub.calls.Add(1)
		_, _ = io.WriteString(w, `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"Come and see us"}]}],"usage":{"input_tokens":100,"output_tokens":50}}`)
	}))
	t.Cleanup(srv.Close)
	stub.url = srv.URL
	c := safehttp.New(safehttp.Options{AllowPrefixes: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}, AllowAnyPort: true})
	aiSvc := ai.New(e.Pool, e.Keys, nil, c, c)
	aiSvc.SetBaseURL("openai", srv.URL)
	return authoring{ai: aiSvc, automation: automation.New(e.Pool, e.Keys, nil, ap, nil, aiSvc), integrations: integrations.New(e.Pool, e.Keys, c, engine, ap, nil)}
}

func (f *mfx) scalar(sql string, args ...any) string {
	f.t.Helper()
	var v string
	if err := f.env.Pool.QueryRow(f.t.Context(), "SELECT COALESCE(("+sql+")::text, '')", args...).Scan(&v); err != nil {
		f.t.Fatal(sql, ": ", err)
	}
	return v
}

func field(t *testing.T, o out, name string) string {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal(o.Data, &v); err != nil {
		t.Fatalf("%s: %v", o.Data, err)
	}
	s, _ := v[name].(string)
	return s
}

func TestAutomationTools(t *testing.T) {
	f := newMCP(t)
	token, _ := f.token(allScopes, nil)
	s := f.connect(token, "")
	rule := map[string]any{"brand_id": f.owner.BrandA, "name": "New article", "trigger_type": "article_published",
		"actions": []any{map[string]any{"type": "create_draft", "template": "{{title}} {{url}}"}}, "idempotency_key": key()}
	created := s.ok("create_automation", rule)
	id := field(t, created, "id")
	if field(t, created, "status") != "paused" {
		t.Fatalf("a rule written by an AI must start paused: %s", created.Data)
	}
	if again := s.ok("create_automation", rule); !again.Meta.IdempotentReplay || field(t, again, "id") != id {
		t.Fatal("not replayed")
	}
	if got := f.scalar("SELECT created_by_type || '/' || ai_authored FROM automations WHERE id = $1", id); got != "mcp_oauth/true" {
		t.Fatalf("authorship = %s", got)
	}

	// A person enables it and rewrites it; an AI change then needs a preview and pauses the rule again.
	f.exec("UPDATE automations SET status = 'active', ai_authored = false WHERE id = $1", id)
	change := map[string]any{"automation_id": id, "name": "Changed", "trigger_type": "article_published",
		"actions": []any{map[string]any{"type": "create_draft", "template": "Buy now {{url}}"}}}
	s.fails("confirmation_required", "update_automation", with(change, "idempotency_key", key()))
	dry := s.ok("update_automation", with(change, "dry_run", true))
	if !strings.Contains(string(dry.Data), "paused") {
		t.Fatalf("preview = %s", dry.Data)
	}
	updated := s.ok("update_automation", with(change, "idempotency_key", key(), "confirmation_token", dry.Meta.ConfirmationToken))
	if field(t, updated, "status") != "paused" || f.scalar("SELECT status || '/' || ai_authored FROM automations WHERE id = $1", id) != "paused/true" {
		t.Fatalf("updated = %s", updated.Data)
	}
	// Editing a paused rule starts nothing and needs no token; there is no way to enable it.
	s.ok("update_automation", with(change, "name", "Again", "idempotency_key", key()))
	f.exec("UPDATE automations SET status = 'active' WHERE id = $1", id)
	s.ok("pause_automation", map[string]any{"automation_id": id, "idempotency_key": key()})

	if list := s.ok("list_automations", map[string]any{"brand_id": f.owner.BrandA}); !strings.Contains(string(list.Data), id) {
		t.Fatalf("list = %s", list.Data)
	}
	other, _ := f.token(allScopes, []uuid.UUID{f.owner.BrandB})
	b := f.connect(other, "")
	b.fails("not_found", "pause_automation", map[string]any{"automation_id": id, "idempotency_key": key()})
	b.fails("not_found", "update_automation", with(change, "idempotency_key", key(), "dry_run", true))
	b.fails("not_found", "create_automation", with(rule, "idempotency_key", key()))
	if list := b.ok("list_automations", nil); strings.Contains(string(list.Data), id) {
		t.Fatalf("list shows another brand's rule: %s", list.Data)
	}

	// Only the listed triggers and actions: an inbound webhook would hand its one-time secret to the model.
	for _, bad := range []map[string]any{
		with(rule, "idempotency_key", key(), "trigger_type", "webhook_received"),
		with(rule, "idempotency_key", key(), "actions", []any{map[string]any{"type": "update_post"}}),
	} {
		s.fails("validation_failed", "create_automation", bad)
	}
	s.fails("validation_failed", "update_automation", with(change, "idempotency_key", key(), "trigger_type", "webhook_received", "dry_run", true))

	// What a rule does later needs the same scopes as doing it.
	draftOnly, _ := f.token([]string{oauthserver.ScopeRead, oauthserver.ScopeDraft}, nil)
	d := f.connect(draftOnly, "")
	for _, action := range []string{"schedule_post", "cancel_post"} {
		d.fails("insufficient_scope", "create_automation", with(rule, "idempotency_key", key(), "actions", []any{map[string]any{"type": action}}))
	}
}

func TestImportArticle(t *testing.T) {
	f := newMCP(t)
	token, _ := f.token(allScopes, nil)
	s := f.connect(token, "")
	args := map[string]any{"brand_id": f.owner.BrandA, "url": f.ai.url + "/article", "idempotency_key": key()}
	o := s.ok("import_article", args)
	if field(t, o, "title") != "Opening hours" || strings.Contains(string(o.Data), "body_text") {
		t.Fatalf("article = %s", o.Data)
	}
	if n := f.scalar("SELECT count(*) FROM outbox_events WHERE topic = 'article.event'"); n != "0" {
		t.Fatalf("%s rule events from an AI import", n)
	}
	// A re-import of a changed page that has a scheduled post needs a preview.
	article := field(t, o, "id")
	post := f.humanPost("from article")
	s.confirmed("approve_post", map[string]any{"post_id": post})
	f.exec("UPDATE posts SET article_id = $2 WHERE id = $1", post, article)
	f.ai.page.Store("Now at ten.")
	again := map[string]any{"brand_id": f.owner.BrandA, "url": f.ai.url + "/article"}
	s.fails("confirmation_required", "import_article", with(again, "idempotency_key", key()))
	dry := s.ok("import_article", with(again, "dry_run", true))
	if !strings.Contains(string(dry.Data), post) || !strings.Contains(string(dry.Data), "off the calendar") {
		t.Fatalf("preview = %s", dry.Data)
	}
	f.ai.page.Store("Now at eleven.")
	s.fails("confirmation_mismatch", "import_article", with(again, "idempotency_key", key(), "confirmation_token", dry.Meta.ConfirmationToken))
	s.confirmed("import_article", again)

	s.fails("ssrf_blocked", "import_article", map[string]any{"brand_id": f.owner.BrandA, "url": "http://169.254.169.254/latest", "idempotency_key": key()})
	other, _ := f.token(allScopes, []uuid.UUID{f.owner.BrandB})
	f.connect(other, "").fails("not_found", "import_article", with(args, "idempotency_key", key()))
}

func TestGenerateSocialPosts(t *testing.T) {
	f := newMCP(t)
	f.owner.C.Do(http.MethodPost, apitest.WS(f.owner.WS, "/ai/providers"), map[string]any{"provider": "openai", "name": "stub", "api_key": "test-key",
		"default_model": "m", "is_default": true, "models": []any{map[string]any{"name": "m", "input_usd_per_mtok": 1.0, "output_usd_per_mtok": 2.0}}}).
		Expect(http.StatusCreated)
	f.exec("UPDATE brands SET ai_settings = jsonb_set(ai_settings, '{monthly_budget_usd}', '1') WHERE id = $1", f.owner.BrandA)
	token, _ := f.token(allScopes, nil)
	s := f.connect(token, "")
	args := map[string]any{"brand_id": f.owner.BrandA, "social_account_ids": []any{f.account}, "text": "We open at nine."}
	s.fails("confirmation_required", "generate_social_posts", with(args, "idempotency_key", key()))
	dry := s.ok("generate_social_posts", with(args, "dry_run", true))
	var cost struct {
		Max       *float64 `json:"estimated_max_cost_usd"`
		Remaining float64  `json:"remaining_budget_usd"`
		Fits      bool     `json:"fits_budget"`
	}
	if err := json.Unmarshal(dry.Data, &cost); err != nil || cost.Max == nil || *cost.Max <= 0 || cost.Remaining != 1 || !cost.Fits {
		t.Fatalf("preview = %s, %v", dry.Data, err)
	}
	if f.ai.calls.Load() != 0 {
		t.Fatal("the dry run called the provider")
	}
	paid := with(args, "idempotency_key", key(), "confirmation_token", dry.Meta.ConfirmationToken)
	done := s.ok("generate_social_posts", paid)
	if !strings.Contains(string(done.Data), "Come and see us") || f.ai.calls.Load() != 1 {
		t.Fatalf("result = %s", done.Data)
	}
	if got := f.scalar("SELECT created_by_type || '/' || source FROM posts"); got != "mcp_oauth/mcp" {
		t.Fatalf("draft authorship = %s", got)
	}
	if got := f.scalar("SELECT actor_type FROM ai_usage"); got != "mcp" && got != "mcp_oauth" {
		t.Fatalf("usage actor = %s", got)
	}
	// A retry is answered from the stored result: nothing is paid twice.
	if again := s.ok("generate_social_posts", paid); !again.Meta.IdempotentReplay || f.ai.calls.Load() != 1 {
		t.Fatalf("calls = %d", f.ai.calls.Load())
	}
	// Without the right to save a draft nothing is paid for.
	f.exec("UPDATE workspace_members SET role_id = (SELECT id FROM roles WHERE key = 'reviewer' AND workspace_id IS NULL) WHERE user_id = $1", f.owner.UserID)
	s.fails("forbidden", "generate_social_posts", with(args, "dry_run", true))
	f.exec("UPDATE workspace_members SET role_id = (SELECT id FROM roles WHERE key = 'owner' AND workspace_id IS NULL) WHERE user_id = $1", f.owner.UserID)

	// The budget is never bypassed.
	f.exec("UPDATE brands SET ai_settings = jsonb_set(ai_settings, '{monthly_budget_usd}', '0') WHERE id = $1", f.owner.BrandA)
	dry = s.ok("generate_social_posts", with(args, "dry_run", true))
	if !strings.Contains(string(dry.Data), `"fits_budget":false`) {
		t.Fatalf("preview = %s", dry.Data)
	}
	s.fails("ai_budget_exceeded", "generate_social_posts", with(args, "idempotency_key", key(), "confirmation_token", dry.Meta.ConfirmationToken))
	if f.ai.calls.Load() != 1 {
		t.Fatal("called the provider over budget")
	}
	other, _ := f.token(allScopes, []uuid.UUID{f.owner.BrandB})
	f.connect(other, "").fails("not_found", "generate_social_posts", with(args, "dry_run", true))
}
