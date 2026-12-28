package mcpserver_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kittithon-p/dream-social/internal/analytics"
	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/mcpserver"
	"github.com/kittithon-p/dream-social/internal/oauthserver"
	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/idempotency"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/scheduling"
	"github.com/kittithon-p/dream-social/internal/store"
)

// stubEngine stands in for the publishing engine: it only records calls and moves statuses.
type stubEngine struct {
	mu    sync.Mutex
	calls []string
}

func (e *stubEngine) log(s string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, s)
}

func (e *stubEngine) count(s string) (n int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, c := range e.calls {
		if c == s {
			n++
		}
	}
	return n
}

func (e *stubEngine) set(ctx context.Context, q *store.Queries, in posts.ScheduleInput, status string) ([]posts.TargetSchedule, error) {
	targets, err := q.ListTargetsForVersion(ctx, in.VersionID)
	if err != nil {
		return nil, err
	}
	at := time.Now().Add(time.Hour)
	var out []posts.TargetSchedule
	for _, t := range targets {
		if err := q.SetTargetStatus(ctx, store.SetTargetStatusParams{Status: status, ScheduledAt: &at, ID: t.ID}); err != nil {
			return nil, err
		}
		out = append(out, posts.TargetSchedule{TargetID: t.ID, ScheduledAt: at})
	}
	return out, q.SetPostStatus(ctx, store.SetPostStatusParams{Status: status, ID: in.PostID})
}

func (e *stubEngine) Schedule(ctx context.Context, q *store.Queries, in posts.ScheduleInput) ([]posts.TargetSchedule, error) {
	e.log("schedule")
	return e.set(ctx, q, in, "SCHEDULED")
}

func (e *stubEngine) PublishNow(ctx context.Context, q *store.Queries, in posts.ScheduleInput) ([]posts.TargetSchedule, error) {
	e.log("publish")
	return e.set(ctx, q, in, "QUEUED")
}

func (e *stubEngine) CancelTargets(context.Context, *store.Queries, uuid.UUID, []uuid.UUID, string) error {
	e.log("cancel")
	return nil
}

func (e *stubEngine) RetryTarget(context.Context, *store.Queries, uuid.UUID, uuid.UUID) error {
	return nil
}

// RetryFailedTargets reports one target whose outcome is unknown: it may only be checked, never resent.
func (e *stubEngine) RetryFailedTargets(ctx context.Context, _ *store.Queries, _, _ uuid.UUID) (int, int, error) {
	e.log("retry")
	if publishing.HumanDecision(ctx) {
		e.log("human decision")
	}
	return 0, 1, nil
}

func (e *stubEngine) ResolveTarget(context.Context, *store.Queries, uuid.UUID, uuid.UUID, bool, string) error {
	return nil
}

func (e *stubEngine) ApplyPause(context.Context, *store.Queries, store.QueuePause) (int, error) {
	e.log("pause")
	return 0, nil
}

func (e *stubEngine) CanDelete(string) bool { return true }

func (e *stubEngine) DeletePublished(context.Context, uuid.UUID, uuid.UUID, func(context.Context, *store.Queries, string, string) error) error {
	return nil
}

func (e *stubEngine) FirstCommentPlan(context.Context, *store.Queries, string, uuid.UUID) (string, error) {
	return "", nil
}

func (e *stubEngine) CountResume(context.Context, *store.Queries, store.QueuePause) (publishing.ResumeCounts, error) {
	return publishing.ResumeCounts{}, nil
}

func (e *stubEngine) OverduePosts(context.Context, *store.Queries, store.QueuePause) ([]uuid.UUID, error) {
	return nil, nil
}

func (e *stubEngine) LockHeldPosts(context.Context, *store.Queries, store.QueuePause) error {
	return nil
}
func (e *stubEngine) ApplyResume(context.Context, *store.Queries, store.QueuePause, ...bool) (int, error) {
	return 0, nil
}

type mfx struct {
	t       *testing.T
	env     *apitest.Env
	owner   apitest.Owner
	engine  *stubEngine
	url     string
	account uuid.UUID
	uploads int

	authoring authoring
	ai        aiStub
	mu        sync.Mutex
	offset    time.Duration
	// meanwhile runs once, after a confirmation was checked and before the change it was given for.
	meanwhile func()
}

func (f *mfx) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.env.Pool.Exec(f.t.Context(), sql, args...); err != nil {
		f.t.Fatal(err)
	}
}

func newMCP(t *testing.T) *mfx { return newMCPLimited(t, nil) }

func newMCPLimited(t *testing.T, limiter ratelimit.Limiter, guard ...*plans.Guard) *mfx {
	t.Helper()
	var pg *plans.Guard
	if len(guard) > 0 {
		pg = guard[0]
	}
	f := &mfx{t: t, engine: &stubEngine{}}
	var ap *approval.Service
	var ps *posts.Service
	f.env = apitest.New(t, func(e *apitest.Env, m apitest.Mounts) {
		ap = approval.New(e.Pool, nil, f.engine)
		ps = posts.New(e.Pool, ap, f.engine, nil)
		ps.Routes(m.WS)
		ap.Routes(m.WS)
		f.authoring = authoringMounts(t, e, ap, f.engine, &f.ai)
		f.authoring.ai.Routes(m.WS)
	})
	f.owner = f.env.NewOwner("owner@example.com", nil)
	acct, err := f.env.Q().CreateSocialAccount(t.Context(), store.CreateSocialAccountParams{WorkspaceID: f.owner.WS, BrandID: f.owner.BrandA, Provider: "mock",
		ExternalAccountID: "1", DisplayName: "Mock", PublishMode: "validate_only", CapabilityFlags: []byte("{}")})
	if err != nil {
		t.Fatal(err)
	}
	f.account = acct.ID

	var handler http.Handler
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { handler.ServeHTTP(w, r) }))
	t.Cleanup(srv.Close)
	f.url = srv.URL
	// A stub upload route: the real one needs object storage.
	uploads := func(r chi.Router) {
		r.Post("/media/uploads", func(w http.ResponseWriter, req *http.Request) {
			f.uploads++
			if body, _ := io.ReadAll(req.Body); strings.Contains(string(body), `"filename":"big"`) {
				httpx.Data(w, http.StatusCreated, strings.Repeat("x", 1<<20))
				return
			}
			httpx.Data(w, http.StatusCreated, map[string]string{"upload_url": "https://storage.example/put?sig=topsecret"})
		})
		r.Post("/media/{mediaID}/complete", func(w http.ResponseWriter, _ *http.Request) {
			idempotency.MarkSensitive(w)
			httpx.Data(w, http.StatusOK, map[string]string{"token": "topsecret-header"})
		})
		r.Get("/media", func(w http.ResponseWriter, _ *http.Request) { httpx.Data(w, http.StatusOK, strings.Repeat("x", 1<<20)) })
		r.Get("/media/{mediaID}", func(http.ResponseWriter, *http.Request) { panic("boom with details") })
	}
	s := mcpserver.New(mcpserver.Config{Pool: f.env.Pool, OAuth: oauthserver.New(f.env.Pool, oauthserver.Config{Issuer: srv.URL}, nil, nil), Keys: f.env.Keys, Plans: pg, Slots: scheduling.NewService(), Limiter: limiter, AI: f.authoring.ai, Integrations: f.authoring.integrations,
		Mounts: []mcpserver.Routes{func(r chi.Router) {
			r.Group(func(r chi.Router) {
				r.Use(func(next http.Handler) http.Handler {
					return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
						if fn := f.meanwhile; fn != nil && req.Method == http.MethodPost {
							f.meanwhile = nil
							fn()
						}
						next.ServeHTTP(w, req)
					})
				})
				ps.Routes(r)
			})
		}, ap.Routes, uploads, (&analytics.Reports{Pool: f.env.Pool}).Routes, f.authoring.automation.Routes,
			f.authoring.integrations.Routes, f.authoring.ai.Routes}, Version: "test", Now: func() time.Time {
			f.mu.Lock()
			defer f.mu.Unlock()
			return time.Now().Add(f.offset)
		}})
	// Mounted inside a chi router like in cmd/mcp-server: the bridge must not inherit this router's state.
	root := chi.NewRouter()
	root.Mount("/", s.Handler())
	handler = root
	return f
}

var allScopes = oauthserver.Scopes

// token grants an access token for the owner to a new client.
func (f *mfx) token(scopes []string, brands []uuid.UUID) (string, string) {
	f.t.Helper()
	q := f.env.Q()
	client := "dcr_" + uuid.NewString()
	if _, err := q.CreateOAuthClient(f.t.Context(), store.CreateOAuthClientParams{ClientID: client, ClientName: "Test", RedirectUris: []string{"https://c.example/cb"},
		CreatedVia: "dcr", Metadata: []byte("{}")}); err != nil {
		f.t.Fatal(err)
	}
	raw := "dsat_" + security.RandomToken(32)
	exp := time.Now().Add(time.Hour)
	if _, err := q.CreateOAuthToken(f.t.Context(), store.CreateOAuthTokenParams{FamilyID: uuid.New(), ClientID: client, UserID: f.owner.UserID, WorkspaceID: f.owner.WS,
		BrandIds: brands, Scopes: scopes, GrantScopes: scopes, Resource: f.url + "/mcp", AccessHash: security.HashToken(raw), RefreshHash: security.HashToken(raw + "r"),
		AccessExpiresAt: exp, RefreshExpiresAt: &exp, GrantExpiresAt: exp}); err != nil {
		f.t.Fatal(err)
	}
	return raw, client
}

type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}

type session struct {
	f *mfx
	s *mcp.ClientSession
}

func (f *mfx) connect(token, protocol string) session {
	f.t.Helper()
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	s, err := c.Connect(f.t.Context(), &mcp.StreamableClientTransport{Endpoint: f.url + "/mcp", HTTPClient: &http.Client{Transport: bearer(token)},
		DisableStandaloneSSE: true}, &mcp.ClientSessionOptions{ProtocolVersion: protocol})
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() { _ = s.Close() })
	return session{f, s}
}

type out struct {
	code string
	text string
	Data json.RawMessage `json:"data"`
	Meta mcpserver.Meta  `json:"meta"`
}

// call invokes a tool; workspace_id defaults to the owner's workspace.
func (s session) call(name string, args map[string]any) out {
	t := s.f.t
	t.Helper()
	full := map[string]any{"workspace_id": s.f.owner.WS}
	for k, v := range args {
		full[k] = v
	}
	if name == "list_workspaces" {
		delete(full, "workspace_id")
	}
	res, err := s.s.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: full})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var o out
	if len(res.Content) > 0 {
		if tc, ok := res.Content[0].(*mcp.TextContent); ok {
			o.text = tc.Text
		}
	}
	if res.IsError {
		o.code, _, _ = strings.Cut(o.text, ":")
		return o
	}
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &o); err != nil {
		t.Fatal(err)
	}
	return o
}

func (s session) ok(name string, args map[string]any) out {
	s.f.t.Helper()
	o := s.call(name, args)
	if o.code != "" {
		s.f.t.Fatalf("%s failed: %s", name, o.text)
	}
	return o
}

func (s session) fails(code, name string, args map[string]any) {
	s.f.t.Helper()
	if o := s.call(name, args); o.code != code {
		s.f.t.Fatalf("%s: code = %q (%s), want %q", name, o.code, o.text, code)
	}
}

func key() string { return "key-" + uuid.NewString() }

func (f *mfx) content(title string) map[string]any {
	return map[string]any{"brand_id": f.owner.BrandA, "title": title, "caption": title + " เปิดรับสมัครแล้ว",
		"targets": []map[string]any{{"social_account_id": f.account, "content_format": "feed"}}}
}

func with(m map[string]any, kv ...any) map[string]any {
	n := map[string]any{}
	for k, v := range m {
		n[k] = v
	}
	for i := 0; i+1 < len(kv); i += 2 {
		n[kv[i].(string)] = kv[i+1]
	}
	return n
}

// humanPost is a post written and submitted by a person through the REST API.
func (f *mfx) humanPost(title string) string {
	f.t.Helper()
	id := apitest.Data[struct {
		Post posts.PostDTO `json:"post"`
	}](f.owner.C.Do(http.MethodPost, apitest.WS(f.owner.WS, "/posts"), f.content(title)).Expect(http.StatusCreated)).Post.ID
	f.owner.C.Do(http.MethodPost, apitest.WS(f.owner.WS, "/posts/"+id.String()+"/submit"), nil).Expect(http.StatusOK)
	return id.String()
}

// approve runs the two-step confirmation.
func (s session) confirmed(name string, args map[string]any) out {
	s.f.t.Helper()
	dry := s.ok(name, with(args, "dry_run", true))
	return s.ok(name, with(args, "idempotency_key", key(), "confirmation_token", dry.Meta.ConfirmationToken))
}

func TestToolsList(t *testing.T) {
	f := newMCP(t)
	token, _ := f.token([]string{oauthserver.ScopeRead}, nil)
	for _, protocol := range []string{"", "2025-11-25"} {
		res, err := f.connect(token, protocol).s.ListTools(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, tool := range res.Tools {
			names = append(names, tool.Name)
			a := tool.Annotations
			if a == nil || a.Title == "" || a.DestructiveHint == nil || a.OpenWorldHint == nil || tool.OutputSchema == nil {
				t.Errorf("%s: incomplete definition", tool.Name)
			}
		}
		if len(names) != 45 {
			t.Fatalf("protocol %q: %d tools: %v", protocol, len(names), names)
		}
		for _, want := range []string{"publish_post", "create_draft", "get_api_costs", "generate_social_posts", "get_best_posting_times"} {
			if !slices.Contains(names, want) {
				t.Errorf("missing %s", want)
			}
		}
	}
}

func TestReadAndDraftFlow(t *testing.T) {
	f := newMCP(t)
	token, client := f.token(allScopes, nil)
	s := f.connect(token, "")
	for _, name := range []string{"list_workspaces", "list_brands", "list_posts", "get_queue", "list_pending_approvals"} {
		s.ok(name, nil)
	}
	s.ok("get_brand", map[string]any{"brand_id": f.owner.BrandA})
	s.ok("get_calendar", map[string]any{"from": "2026-12-01", "to": "2026-12-31"})

	args := with(f.content("draft"), "idempotency_key", key())
	first := s.ok("create_draft", args)
	again := s.ok("create_draft", args)
	if !again.Meta.IdempotentReplay || string(again.Data) != string(first.Data) {
		t.Fatalf("replay = %+v", again.Meta)
	}
	s.fails("idempotency_key_reused", "create_draft", with(args, "title", "other"))
	s.fails("validation_failed", "create_draft", f.content("no key"))
	var n int
	var actor, oauthClient string
	if err := f.env.Pool.QueryRow(t.Context(), "SELECT count(*) FROM posts WHERE created_by_type = 'mcp_oauth' AND source = 'mcp'").Scan(&n); err != nil || n != 1 {
		t.Fatalf("posts = %d, %v", n, err)
	}
	if err := f.env.Pool.QueryRow(t.Context(), "SELECT actor_type, metadata->>'oauth_client_id' FROM audit_logs WHERE action = 'post.create'").
		Scan(&actor, &oauthClient); err != nil || actor != "mcp_oauth" || oauthClient != client {
		t.Fatalf("audit = %q %q, %v", actor, oauthClient, err)
	}
	var created struct {
		Post posts.PostDTO `json:"post"`
	}
	if err := json.Unmarshal(first.Data, &created); err != nil {
		t.Fatal(err)
	}
	id := created.Post.ID
	s.ok("get_post", map[string]any{"post_id": id})
	s.ok("preview_post", map[string]any{"post_id": id})
	s.ok("update_draft", map[string]any{"post_id": id, "caption": "แก้ไข", "idempotency_key": key()})
	s.ok("duplicate_post", map[string]any{"post_id": id, "idempotency_key": key()})
	s.ok("submit_for_approval", map[string]any{"post_id": id, "idempotency_key": key()})

	// Content an AI wrote needs a person.
	dry := s.ok("approve_post", map[string]any{"post_id": id, "dry_run": true})
	s.fails("ai_self_approval_forbidden", "approve_post", map[string]any{"post_id": id, "idempotency_key": key(), "confirmation_token": dry.Meta.ConfirmationToken})

}

func TestConfirmationAndPublish(t *testing.T) {
	f := newMCP(t)
	token, _ := f.token(allScopes, nil)
	s := f.connect(token, "2025-11-25")
	id := f.humanPost("publish me")
	s.fails("confirmation_required", "approve_post", map[string]any{"post_id": id, "idempotency_key": key()})
	// The owner needs no approval, but an AI client acting for them does, even with the publish scope.
	wait := s.ok("publish_post", map[string]any{"post_id": id, "dry_run": true})
	s.fails("approval_required", "publish_post", map[string]any{"post_id": id, "idempotency_key": key(), "confirmation_token": wait.Meta.ConfirmationToken})
	s.confirmed("approve_post", map[string]any{"post_id": id})

	args := map[string]any{"post_id": id}
	s.fails("confirmation_required", "publish_post", with(args, "idempotency_key", key()))
	dry := s.ok("publish_post", with(args, "dry_run", true))
	if !dry.Meta.DryRun || dry.Meta.ConfirmationToken == "" || f.engine.count("publish") != 0 {
		t.Fatalf("dry run = %+v", dry.Meta)
	}
	confirmed := with(args, "idempotency_key", key(), "confirmation_token", dry.Meta.ConfirmationToken)

	// Another client, other arguments or another tool cannot use the token.
	otherToken, _ := f.token(allScopes, nil)
	f.connect(otherToken, "").fails("confirmation_mismatch", "publish_post", confirmed)
	s.fails("confirmation_mismatch", "publish_post", with(confirmed, "post_id", f.humanPost("another")))
	s.fails("confirmation_mismatch", "retry_failed_post", confirmed)
	s.fails("confirmation_mismatch", "publish_post", with(confirmed, "confirmation_token", "v1:garbage"))

	f.mu.Lock()
	f.offset = 6 * time.Minute
	f.mu.Unlock()
	s.fails("confirmation_expired", "publish_post", confirmed)
	f.mu.Lock()
	f.offset = 0
	f.mu.Unlock()

	first := s.ok("publish_post", confirmed)
	// A client that lost the response retries with the same key and token and gets the stored result.
	again := s.ok("publish_post", confirmed)
	if !again.Meta.IdempotentReplay || string(again.Data) != string(first.Data) || f.engine.count("publish") != 1 {
		t.Fatalf("replay = %+v, publishes = %d", again.Meta, f.engine.count("publish"))
	}
	s.fails("confirmation_mismatch", "publish_post", with(confirmed, "idempotency_key", key()))

	// A token is single use even when the state did not change.
	pause := s.ok("pause_queue", map[string]any{"dry_run": true, "reason": "holiday"})
	use := map[string]any{"reason": "holiday", "confirmation_token": pause.Meta.ConfirmationToken, "idempotency_key": key()}
	s.ok("pause_queue", use)
	// The nonce row outlives its token, so cleanup cannot revive one.
	var short int
	if err := f.env.Pool.QueryRow(t.Context(), "SELECT count(*) FROM idempotency_keys WHERE scope = 'mcp-confirm' AND expires_at < now() + interval '30 minutes'").
		Scan(&short); err != nil || short != 0 {
		t.Fatalf("short-lived nonce rows = %d, %v", short, err)
	}
	s.fails("confirmation_used", "pause_queue", with(use, "idempotency_key", key()))
	if f.engine.count("pause") != 1 {
		t.Fatalf("pauses = %d", f.engine.count("pause"))
	}
}

func TestConfirmationStaleAfterEdit(t *testing.T) {
	f := newMCP(t)
	token, _ := f.token(allScopes, nil)
	s := f.connect(token, "")
	id := f.humanPost("stale")
	dry := s.ok("approve_post", map[string]any{"post_id": id, "dry_run": true})
	f.owner.C.Do(http.MethodPatch, apitest.WS(f.owner.WS, "/posts/"+id), map[string]any{"caption": "changed"}).Expect(http.StatusOK)
	s.fails("confirmation_mismatch", "approve_post", map[string]any{"post_id": id, "idempotency_key": key(), "confirmation_token": dry.Meta.ConfirmationToken})
}

// Another version may be approved between the check of a confirmation and the change: only the previewed one goes out.
func TestAConfirmationIsForTheVersionPreviewed(t *testing.T) {
	f := newMCP(t)
	token, _ := f.token(allScopes, nil)
	s := f.connect(token, "")
	id := f.humanPost("seen")
	s.confirmed("approve_post", map[string]any{"post_id": id})
	n := 0
	replaced := func() {
		n++
		f.owner.C.Do(http.MethodPatch, apitest.WS(f.owner.WS, "/posts/"+id), map[string]any{"caption": "not seen " + strings.Repeat("x", n)}).Expect(http.StatusOK)
		f.owner.C.Do(http.MethodPost, apitest.WS(f.owner.WS, "/posts/"+id+"/submit"), nil).Expect(http.StatusOK)
		f.owner.C.Do(http.MethodPost, apitest.WS(f.owner.WS, "/posts/"+id+"/approve"), nil).Expect(http.StatusOK)
	}
	soon := map[string]any{"post_id": id, "mode": "at", "at": time.Now().Add(5 * time.Minute).Format(time.RFC3339)}
	for _, c := range []struct {
		tool string
		args map[string]any
	}{{"publish_post", map[string]any{"post_id": id}}, {"schedule_post", soon}, {"reschedule_post", soon}} {
		dry := s.ok(c.tool, with(c.args, "dry_run", true))
		f.meanwhile = replaced
		s.fails("version_conflict", c.tool, with(c.args, "idempotency_key", key(), "confirmation_token", dry.Meta.ConfirmationToken))
	}
	if n != 3 || f.engine.count("publish") != 0 || f.engine.count("schedule") != 0 {
		t.Fatalf("replaced %d times, calls = %v", n, f.engine.calls)
	}
	s.confirmed("publish_post", map[string]any{"post_id": id})
}

func TestScheduleConfirmationNearPublish(t *testing.T) {
	f := newMCP(t)
	token, _ := f.token(allScopes, nil)
	s := f.connect(token, "")
	id := f.humanPost("schedule")
	s.confirmed("approve_post", map[string]any{"post_id": id})
	at := func(d time.Duration) map[string]any {
		return map[string]any{"post_id": id, "mode": "at", "at": time.Now().Add(d).Format(time.RFC3339), "idempotency_key": key()}
	}
	s.fails("confirmation_required", "schedule_post", at(10*time.Minute))
	s.fails("confirmation_required", "schedule_post", map[string]any{"post_id": id, "mode": "next_slot", "idempotency_key": key()})
	s.ok("schedule_post", at(2*time.Hour))
	s.fails("confirmation_required", "reschedule_post", at(5*time.Minute))
	s.confirmed("reschedule_post", map[string]any{"post_id": id, "mode": "at", "at": time.Now().Add(5 * time.Minute).Format(time.RFC3339)})
}

func TestIsolationAndIDs(t *testing.T) {
	f := newMCP(t)
	token, _ := f.token(allScopes, []uuid.UUID{f.owner.BrandB})
	s := f.connect(token, "")
	id := f.humanPost("brand A")
	s.fails("not_found", "get_post", map[string]any{"post_id": id})
	s.fails("not_found", "get_brand", map[string]any{"brand_id": f.owner.BrandA})
	s.fails("not_found", "create_draft", with(f.content("x"), "idempotency_key", key()))
	s.fails("not_found", "list_brands", map[string]any{"workspace_id": uuid.New()})
	for _, bad := range []string{id + "/publish-now?", "../" + id, "", "x"} {
		s.fails("validation_failed", "get_post", map[string]any{"post_id": bad})
		s.fails("validation_failed", "publish_post", map[string]any{"post_id": bad, "dry_run": true})
	}
	if f.engine.count("publish") != 0 {
		t.Fatal("published")
	}
}

func (f *mfx) post(token, body string, headers ...string) (*http.Response, string) {
	f.t.Helper()
	req, _ := http.NewRequestWithContext(f.t.Context(), http.MethodPost, f.url+"/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return res, string(b)
}

func TestHTTPGate(t *testing.T) {
	f := newMCP(t)
	token, _ := f.token([]string{oauthserver.ScopeRead}, nil)
	list := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`

	res, _ := f.post("", list)
	if h := res.Header.Get("WWW-Authenticate"); res.StatusCode != 401 || !strings.Contains(h, f.url+"/.well-known/oauth-protected-resource/mcp") ||
		!strings.Contains(h, `scope="social:read social:draft"`) || strings.Contains(h, "error=") {
		t.Fatalf("no token: %d %q", res.StatusCode, h)
	}
	res, _ = f.post("dsat_nope", list)
	if res.StatusCode != 401 || !strings.Contains(res.Header.Get("WWW-Authenticate"), `error="invalid_token"`) {
		t.Fatalf("bad token: %d", res.StatusCode)
	}
	if res, _ = f.post(token, list, "Origin", "https://evil.example"); res.StatusCode != 403 {
		t.Fatalf("origin: %d", res.StatusCode)
	}
	if res, _ = f.post(token, strings.Repeat(" ", 2<<20)); res.StatusCode != 413 {
		t.Fatalf("body cap: %d", res.StatusCode)
	}
	call := func(params string) string {
		return `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":` + params + "}"
	}
	publish := `"arguments":{"workspace_id":"` + f.owner.WS.String() + `","post_id":"` + uuid.NewString() + `","dry_run":true}`
	res, _ = f.post(token, call(`{"name":"publish_post",`+publish+"}"))
	if h := res.Header.Get("WWW-Authenticate"); res.StatusCode != 403 || !strings.Contains(h, `error="insufficient_scope", scope="social:read social:publish"`) {
		t.Fatalf("step-up: %d %q", res.StatusCode, h)
	}
	// The peek may be fooled by duplicate or differently cased keys; the tool still checks the scope itself.
	for _, params := range []string{
		`{"name":"publish_post","Name":"list_posts",` + publish + "}",
		`{"name":"list_posts","name":"publish_post",` + publish + "}",
		`{"Name":"list_posts","name":"publish_post",` + publish + "}",
	} {
		res, body := f.post(token, call(params))
		if res.StatusCode == 200 && strings.Contains(body, "confirmation_token\":\"") {
			t.Fatalf("scope gate bypassed with %s: %s", params, body)
		}
	}

	res, body := f.post(token, "")
	_ = body
	if res.StatusCode >= 500 {
		t.Fatalf("empty body: %d", res.StatusCode)
	}
	f.env.Pool.Exec(t.Context(), "UPDATE oauth_tokens SET revoked_at = now()") //nolint:errcheck // checked by the status below
	if res, _ = f.post(token, list); res.StatusCode != 401 {
		t.Fatalf("revoked: %d", res.StatusCode)
	}
}

// A database failure is a 503, never a 401: an outage must not make clients sign in again.
func TestTokenCheckFailureIsNotUnauthorized(t *testing.T) {
	f := newMCP(t)
	token, _ := f.token(allScopes, nil)
	if _, err := f.env.Pool.Exec(t.Context(), "ALTER TABLE oauth_tokens RENAME TO oauth_tokens_gone"); err != nil {
		t.Fatal(err)
	}
	res, body := f.post(token, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if res.StatusCode != 503 || strings.Contains(body, "oauth_tokens") {
		t.Fatalf("%d %s", res.StatusCode, body)
	}
}

func TestSlotsAndMediaValidation(t *testing.T) {
	f := newMCP(t)
	token, _ := f.token(allScopes, nil)
	s := f.connect(token, "")
	var slots struct {
		Slots []string `json:"slots"`
	}
	o := s.ok("get_available_slots", map[string]any{"social_account_ids": []any{f.account}, "count": 3})
	if err := json.Unmarshal(o.Data, &slots); err != nil || len(slots.Slots) != 3 {
		t.Fatalf("slots = %s, %v", o.Data, err)
	}
	s.ok("get_next_available_slot", map[string]any{"social_account_ids": []any{f.account}})
	s.fails("validation_failed", "get_next_available_slot", map[string]any{"social_account_ids": []any{}})
	s.fails("not_found", "get_next_available_slot", map[string]any{"social_account_ids": []any{uuid.New()}})

	asset, err := f.env.Q().CreateMediaAsset(t.Context(), store.CreateMediaAssetParams{WorkspaceID: f.owner.WS, BrandID: f.owner.BrandA, Kind: "image",
		Purpose: "image", Status: "ready", StorageDriver: "local", Bucket: "local", StorageKey: "images/" + uuid.NewString(), OriginalName: "a.jpg",
		MimeType: "image/jpeg", SizeBytes: 10, Tags: []string{}, Metadata: []byte("{}")})
	if err != nil {
		t.Fatal(err)
	}
	check := func(format string, valid bool) {
		t.Helper()
		o := s.ok("validate_media", map[string]any{"media_id": asset.ID, "targets": []any{map[string]any{"social_account_id": f.account, "content_format": format}}})
		if strings.Contains(string(o.Data), `"valid":true`) != valid {
			t.Fatalf("%s: %s", format, o.Data)
		}
	}
	check("feed", true)
	check("reel", false) // a reel needs a video

	// Neither tool looks outside the grant's brands.
	other, _ := f.token(allScopes, []uuid.UUID{f.owner.BrandB})
	b := f.connect(other, "")
	b.fails("not_found", "get_next_available_slot", map[string]any{"social_account_ids": []any{f.account}})
	b.fails("not_found", "validate_media", map[string]any{"media_id": asset.ID, "targets": []any{map[string]any{"social_account_id": f.account}}})
}

func TestScheduleZoneIsTheBrands(t *testing.T) {
	f := newMCP(t)
	token, _ := f.token(allScopes, nil)
	s := f.connect(token, "")
	id := f.humanPost("tokyo")
	s.confirmed("approve_post", map[string]any{"post_id": id})
	f.exec("UPDATE brands SET timezone = 'Asia/Tokyo' WHERE id = $1", f.owner.BrandA)
	local := func(d time.Duration) map[string]any {
		loc, err := time.LoadLocation("Asia/Tokyo")
		if err != nil {
			t.Fatal(err)
		}
		at := time.Now().In(loc).Add(d)
		return map[string]any{"post_id": id, "mode": "at", "local_date": at.Format("2006-01-02"), "local_time": at.Format("15:04"), "idempotency_key": key()}
	}
	// Read as Bangkok time this would be two hours away; in the brand's zone it is minutes away.
	s.fails("confirmation_required", "schedule_post", local(8*time.Minute))
	s.ok("schedule_post", local(3*time.Hour))
}

func TestResumeQueueNeedsPreview(t *testing.T) {
	f := newMCP(t)
	token, _ := f.token(allScopes, nil)
	s := f.connect(token, "")
	var pause uuid.UUID
	if err := f.env.Pool.QueryRow(t.Context(), `INSERT INTO queue_pauses (workspace_id, reason, is_emergency, paused_by_type, paused_by_user_id)
		VALUES ($1, 'wrong prices', true, 'user', $2) RETURNING id`, f.owner.WS, f.owner.UserID).Scan(&pause); err != nil {
		t.Fatal(err)
	}
	args := map[string]any{"pause_id": pause}
	// A workspace-wide pause is not shown to a grant limited to some brands.
	limited, _ := f.token(allScopes, []uuid.UUID{f.owner.BrandA})
	f.connect(limited, "").fails("not_found", "resume_queue", with(args, "dry_run", true))
	s.fails("confirmation_required", "resume_queue", with(args, "idempotency_key", key()))
	dry := s.ok("resume_queue", with(args, "dry_run", true))
	if !strings.Contains(string(dry.Data), "wrong prices") || !strings.Contains(string(dry.Data), `"emergency":true`) {
		t.Fatalf("preview = %s", dry.Data)
	}
	// The pause changed since the preview.
	f.exec("UPDATE queue_pauses SET reason = 'still wrong' WHERE id = $1", pause)
	s.fails("confirmation_mismatch", "resume_queue", with(args, "idempotency_key", key(), "confirmation_token", dry.Meta.ConfirmationToken))
	s.confirmed("resume_queue", args)
}

func TestEditingDecidedPostNeedsPreview(t *testing.T) {
	f := newMCP(t)
	token, _ := f.token(allScopes, nil)
	s := f.connect(token, "")
	id := f.humanPost("decided") // PENDING_REVIEW
	args := map[string]any{"post_id": id, "caption": "changed by AI"}
	s.fails("confirmation_required", "update_draft", with(args, "idempotency_key", key()))
	dry := s.ok("update_draft", with(args, "dry_run", true))
	if !strings.Contains(string(dry.Data), "resets its approval") {
		t.Fatalf("preview = %s", dry.Data)
	}
	s.ok("update_draft", with(args, "idempotency_key", key(), "confirmation_token", dry.Meta.ConfirmationToken))
	// The edit resubmitted it, so the next edit needs a preview again.
	s.fails("confirmation_required", "update_draft", with(args, "caption", "again", "idempotency_key", key()))
	// A plain DRAFT is edited without one.
	draft := s.ok("create_draft", with(f.content("plain"), "idempotency_key", key()))
	var created struct {
		Post posts.PostDTO `json:"post"`
	}
	if err := json.Unmarshal(draft.Data, &created); err != nil {
		t.Fatal(err)
	}
	s.ok("update_draft", map[string]any{"post_id": created.Post.ID, "caption": "edited", "idempotency_key": key()})
}

// The approval acts on the previewed version: a caller's other hash is refused.
func TestApproveUsesThePreviewedContent(t *testing.T) {
	f := newMCP(t)
	token, _ := f.token(allScopes, nil)
	s := f.connect(token, "")
	id := f.humanPost("hash")
	args := map[string]any{"post_id": id, "content_hash": strings.Repeat("ab", 32)}
	dry := s.ok("approve_post", with(args, "dry_run", true))
	if len(dry.Meta.ConfirmationToken) > 512 {
		t.Fatalf("token is %d characters", len(dry.Meta.ConfirmationToken))
	}
	s.fails("confirmation_mismatch", "approve_post", with(args, "idempotency_key", key(), "confirmation_token", dry.Meta.ConfirmationToken))
}

// An account may have a text of its own. Whoever confirms an approval or a publication sees that text, not only the main one.
func TestThePreviewShowsWhatEachAccountGets(t *testing.T) {
	f := newMCP(t)
	token, _ := f.token(allScopes, nil)
	s := f.connect(token, "")
	body := with(f.content("outgoing"), "link_url", "https://example.com/news",
		"targets", []map[string]any{{"social_account_id": f.account, "content_format": "feed", "caption": "Only for this account"}})
	id := apitest.Data[struct {
		Post posts.PostDTO `json:"post"`
	}](f.owner.C.Do(http.MethodPost, apitest.WS(f.owner.WS, "/posts"), body).Expect(http.StatusCreated)).Post.ID.String()
	f.owner.C.Do(http.MethodPost, apitest.WS(f.owner.WS, "/posts/"+id+"/submit"), nil).Expect(http.StatusOK)
	for _, name := range []string{"approve_post", "reject_post", "publish_post"} {
		args := map[string]any{"post_id": id, "dry_run": true}
		if name == "reject_post" {
			args["comment"] = "no"
		}
		dry := s.ok(name, args)
		var got struct {
			Outgoing struct {
				Targets []struct {
					Caption string `json:"caption"`
					LinkURL string `json:"link_url"`
				} `json:"targets"`
			} `json:"outgoing"`
		}
		if err := json.Unmarshal(dry.Data, &got); err != nil {
			t.Fatal(err)
		}
		if len(got.Outgoing.Targets) != 1 || !strings.HasPrefix(got.Outgoing.Targets[0].Caption, "Only for this account") ||
			!strings.HasPrefix(got.Outgoing.Targets[0].LinkURL, "https://example.com/news") {
			t.Errorf("%s: outgoing = %+v", name, got.Outgoing)
		}
	}
}

func TestRetryNeverCarriesAHumanDecision(t *testing.T) {
	f := newMCP(t)
	token, _ := f.token(allScopes, nil)
	s := f.connect(token, "")
	id := f.humanPost("retry")
	s.confirmed("approve_post", map[string]any{"post_id": id})
	f.exec("UPDATE posts SET status = 'FAILED' WHERE id = $1", id)
	o := s.confirmed("retry_failed_post", map[string]any{"post_id": id})
	if !strings.Contains(string(o.Data), `"checking_targets":1`) || f.engine.count("retry") != 1 || f.engine.count("human decision") != 0 {
		t.Fatalf("data = %s, calls = %v", o.Data, f.engine.calls)
	}
}

func TestChangeLimitsAndAudit(t *testing.T) {
	start := time.Now() // a slow run must not cross into the next minute
	f := newMCPLimited(t, ratelimit.NewMemoryAt(func() time.Time { return start }))
	token, _ := f.token(allScopes, nil)
	s := f.connect(token, "")
	id := f.humanPost("limits")
	s.confirmed("approve_post", map[string]any{"post_id": id})
	f.exec("UPDATE posts SET status = 'FAILED' WHERE id = $1", id)
	for range 10 {
		s.confirmed("retry_failed_post", map[string]any{"post_id": id})
	}
	dry := s.ok("retry_failed_post", map[string]any{"post_id": id, "dry_run": true})
	s.fails("rate_limited", "retry_failed_post", map[string]any{"post_id": id, "idempotency_key": key(), "confirmation_token": dry.Meta.ConfirmationToken})
	// Previews and reads are not changes; other changes stop at 30 a minute.
	limited := false
	for range 30 {
		limited = limited || s.call("duplicate_post", map[string]any{"post_id": id, "idempotency_key": key()}).code == "rate_limited"
	}
	if !limited {
		t.Fatal("no write limit")
	}
	s.ok("list_posts", nil)

	f.post("dsat_bad", "{}")
	read, _ := f.token([]string{oauthserver.ScopeRead}, nil)
	f.post(read, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"publish_post"}}`)
	for action, where := range map[string]string{
		"mcp.retry_failed_post.dry_run": "target_id = '" + id + "'",
		"mcp.retry_failed_post":         "target_id = '" + id + "' AND metadata->>'error_code' = 'rate_limited' AND actor_type = 'mcp_oauth'",
		"mcp.auth_rejected":             "metadata->>'reason' = 'invalid_token'",
		"mcp.scope_stepup":              "metadata->>'reason' = 'publish_post'",
	} {
		var n int
		if err := f.env.Pool.QueryRow(t.Context(), "SELECT count(*) FROM audit_logs WHERE action = $1 AND "+where, action).Scan(&n); err != nil || n == 0 {
			t.Errorf("no audit entry %s: %v", action, err)
		}
	}
}

func TestAnalyticsTools(t *testing.T) {
	f := newMCP(t)
	token, _ := f.token(allScopes, nil)
	s := f.connect(token, "")
	id := f.humanPost("numbers")
	// The account is a mock, whose posts are not part of real reports.
	f.exec("UPDATE post_targets SET status = 'PUBLISHED', provider = 'facebook', external_post_id = 'x1', published_at = now() - interval '1 day' WHERE post_id = $1", id)
	f.exec(`INSERT INTO analytics_snapshots (workspace_id, brand_id, post_target_id, social_account_id, metric_date, likes)
		SELECT workspace_id, brand_id, id, social_account_id, current_date, 7 FROM post_targets WHERE post_id = $1`, id)
	for name, args := range map[string]map[string]any{
		"get_post_analytics": {"post_id": id}, "get_account_analytics": nil, "get_brand_analytics": {"brand_id": f.owner.BrandA},
		"get_top_posts": {"metric": "likes"}, "get_best_posting_times": nil, "get_performance_report": nil, "get_api_costs": nil,
	} {
		o := s.ok(name, args)
		switch name {
		case "get_post_analytics", "get_top_posts", "get_performance_report":
			// Reported values are numbers, unreported ones null: never zero.
			if !strings.Contains(string(o.Data), `"likes":7`) || !strings.Contains(string(o.Data), `"reach":null`) {
				t.Errorf("%s: %s", name, o.Data)
			}
		case "get_best_posting_times":
			if !strings.Contains(string(o.Data), `"enough_data":false`) {
				t.Errorf("%s: %s", name, o.Data)
			}
		}
	}
	other, _ := f.token(allScopes, []uuid.UUID{f.owner.BrandB})
	b := f.connect(other, "")
	b.fails("not_found", "get_post_analytics", map[string]any{"post_id": id})
	b.fails("not_found", "get_brand_analytics", map[string]any{"brand_id": f.owner.BrandA})
}

func TestBridgeGuards(t *testing.T) {
	f := newMCP(t)
	token, _ := f.token(allScopes, nil)
	s := f.connect(token, "")
	s.fails("result_too_large", "list_media", nil)
	if o := s.call("get_media", map[string]any{"media_id": uuid.New()}); o.code != "internal_error" || strings.Contains(o.text, "boom") {
		t.Fatalf("panic: %q", o.text)
	}
	// A response marked sensitive by a handler is not stored either.
	args := map[string]any{"complete_media_id": uuid.New(), "idempotency_key": key()}
	s.ok("upload_media", args)
	s.fails("idempotency_secret_not_replayable", "upload_media", args)
	// A change that succeeded is not reported as a failure just because its answer is too large.
	big := map[string]any{"brand_id": f.owner.BrandB, "filename": "big", "content_type": "image/jpeg", "size_bytes": 1, "idempotency_key": key()}
	if o := s.ok("upload_media", big); string(o.Data) != `{"ok":true}` {
		t.Fatalf("oversized success = %.80s", o.Data)
	}
	if before := f.uploads; !s.ok("upload_media", big).Meta.IdempotentReplay || f.uploads != before {
		t.Fatal("an oversized success must not run again")
	}
}

func TestToolScopeAndRoleAreRechecked(t *testing.T) {
	f := newMCP(t)
	// social:delete alone cannot cancel; the client is asked for every missing scope at once.
	token, _ := f.token([]string{oauthserver.ScopeDelete}, nil)
	res, _ := f.post(token, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"cancel_post","arguments":{}}}`)
	if h := res.Header.Get("WWW-Authenticate"); res.StatusCode != 403 || !strings.Contains(h, `scope="social:delete social:schedule social:read"`) {
		t.Fatalf("step-up: %d %q", res.StatusCode, h)
	}
	// A scope never outlives the role: the owner becomes a viewer and the same token can no longer draft.
	full, _ := f.token(allScopes, nil)
	s := f.connect(full, "")
	if _, err := f.env.Pool.Exec(t.Context(), "UPDATE workspace_members SET role_id = (SELECT id FROM roles WHERE key = 'viewer' AND workspace_id IS NULL) WHERE user_id = $1",
		f.owner.UserID); err != nil {
		t.Fatal(err)
	}
	s.fails("forbidden", "create_draft", with(f.content("x"), "idempotency_key", key()))
	s.ok("list_posts", nil)
}

func TestUploadURLIsNeverStored(t *testing.T) {
	f := newMCP(t)
	token, _ := f.token(allScopes, nil)
	s := f.connect(token, "")
	args := map[string]any{"brand_id": f.owner.BrandA, "filename": "a.jpg", "content_type": "image/jpeg", "size_bytes": 10, "idempotency_key": key()}
	first := s.ok("upload_media", args)
	if !strings.Contains(string(first.Data), "topsecret") {
		t.Fatalf("data = %s", first.Data)
	}
	s.fails("idempotency_secret_not_replayable", "upload_media", args)
	var leaked int
	if err := f.env.Pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM idempotency_keys WHERE convert_from(COALESCE(response_body, ''), 'UTF8') LIKE '%topsecret%')
		+ (SELECT count(*) FROM audit_logs WHERE metadata::text LIKE '%topsecret%')`).Scan(&leaked); err != nil || leaked != 0 || f.uploads != 1 {
		t.Fatalf("leaked = %d, uploads = %d, %v", leaked, f.uploads, err)
	}
}

func TestAnArchivedBrandTakesNoDraftFromAnAIClient(t *testing.T) {
	f := newMCP(t)
	token, _ := f.token(allScopes, nil)
	s := f.connect(token, "")
	if _, err := f.env.Pool.Exec(t.Context(), "UPDATE brands SET status = 'archived' WHERE id = $1", f.owner.BrandA); err != nil {
		t.Fatal(err)
	}
	s.fails("brand_inactive", "create_draft", with(f.content("draft"), "idempotency_key", key()))
}
