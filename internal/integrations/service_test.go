package integrations_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/approval"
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
)

type fixture struct {
	t        *testing.T
	env      *apitest.Env
	o        apitest.Owner
	svc      *integrations.Service
	handlers map[string]outbox.Handler
	events   []integrations.ArticleEvent
}

// setup wires the real posts, approval and publishing services (mock provider) behind the integration routes.
func setup(t *testing.T, policy map[string]any) *fixture {
	f := &fixture{t: t, handlers: map[string]outbox.Handler{}}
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
		fetcher := safehttp.New(safehttp.Options{AllowPrefixes: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}, AllowAnyPort: true})
		f.svc = integrations.New(e.Pool, e.Keys, fetcher, engine, ap, n)
		f.svc.AllowInsecureCMS = true
		f.svc.Routes(m.WS)
		f.svc.PublicRoutes(m.Root)
	})
	f.svc.OnArticle(func(_ context.Context, ev integrations.ArticleEvent) error {
		f.events = append(f.events, ev)
		return nil
	})
	f.svc.RegisterHandlers(f.handlers)
	f.o = f.env.NewOwner("owner@example.com", policy)
	return f
}

func (f *fixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.env.Pool.Exec(context.Background(), sql, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) scalar(sql string, args ...any) string {
	f.t.Helper()
	var s string
	if err := f.env.Pool.QueryRow(context.Background(), "SELECT COALESCE(("+sql+")::text, '')", args...).Scan(&s); err != nil {
		f.t.Fatal(sql, ": ", err)
	}
	return s
}

// drain runs the due outbox events of this module.
func (f *fixture) drain() {
	f.t.Helper()
	for range 50 {
		var id uuid.UUID
		err := f.env.Pool.QueryRow(context.Background(), `SELECT id FROM outbox_events WHERE status NOT IN ('processed','dead')
			AND topic LIKE ANY(ARRAY['integrations.%','article.%']) AND available_at <= now() ORDER BY available_at, id LIMIT 1`).Scan(&id)
		if err != nil {
			return
		}
		ev, err := f.env.Q().GetOutboxEvent(context.Background(), id)
		if err != nil {
			f.t.Fatal(err)
		}
		if err := f.handlers[ev.Topic](context.Background(), ev); err != nil {
			f.t.Fatalf("%s: %v", ev.Topic, err)
		}
		if err := f.env.Q().MarkOutboxProcessed(context.Background(), id); err != nil {
			f.t.Fatal(err)
		}
	}
	f.t.Fatal("outbox did not drain")
}

type source struct {
	f          *fixture
	id, secret string
}

func (f *fixture) generic() source {
	f.t.Helper()
	d := apitest.Data[integrations.DTO](f.o.C.Do("POST", apitest.WS(f.o.WS, "/integrations"), map[string]any{"brand_id": f.o.BrandA, "type": "generic_webhook", "name": "Site"}).Expect(201))
	if d.WebhookSecret == "" || d.WebhookPath == "" {
		f.t.Fatalf("create = %+v", d)
	}
	return source{f: f, id: d.ID.String(), secret: d.WebhookSecret}
}

func signed(secret string, body []byte, at time.Time) map[string]string {
	ts := strconv.FormatInt(at.Unix(), 10)
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(ts + "."))
	m.Write(body)
	return map[string]string{"X-DS-Signature": "t=" + ts + ",v1=" + hex.EncodeToString(m.Sum(nil))}
}

func articleBody(event, title string, updated time.Time) []byte {
	b, _ := json.Marshal(map[string]any{"event": event, "article": map[string]any{"id": "a1", "url": "https://example.com/news/1", "title": title,
		"body": "รายละเอียด " + title, "updated_at": updated.UTC().Format(time.RFC3339)}})
	return b
}

func (s source) send(body []byte, headers map[string]string) apitest.Resp {
	return s.f.env.Raw("POST", s.f.env.URL+"/webhooks/inbound/"+s.id, body, headers)
}

func (s source) deliver(event, title string, updated time.Time) {
	s.f.t.Helper()
	b := articleBody(event, title, updated)
	s.send(b, signed(s.secret, b, time.Now())).Expect(200)
	s.f.drain()
}

// post creates a post from the only article, approves it and schedules it on the given mock accounts.
func (f *fixture) scheduledPost(accounts ...uuid.UUID) string {
	f.t.Helper()
	var targets []map[string]any
	for _, a := range accounts {
		targets = append(targets, map[string]any{"social_account_id": a})
	}
	cr := apitest.Data[struct {
		Post posts.PostDTO `json:"post"`
	}](f.o.C.Do("POST", apitest.WS(f.o.WS, "/posts"), map[string]any{"brand_id": f.o.BrandA, "caption": "อ่านต่อ #mock:ok", "targets": targets}).Expect(201))
	p := apitest.WS(f.o.WS, "/posts/"+cr.Post.ID.String())
	articleID := uuid.MustParse(f.scalar("SELECT id FROM articles LIMIT 1"))
	a, err := f.env.Q().IntgGetArticle(context.Background(), storeArticleParams(f.o.WS, articleID))
	if err != nil {
		f.t.Fatal(err)
	}
	if err := integrations.LinkPost(context.Background(), f.env.Q(), a, cr.Post.ID); err != nil {
		f.t.Fatal(err)
	}
	f.o.C.Do("POST", p+"/submit", nil).Expect(200)
	if f.scalar("SELECT status FROM posts WHERE id = $1", cr.Post.ID) == "PENDING_REVIEW" {
		f.o.C.Do("POST", p+"/approve", nil).Expect(200)
	}
	f.o.C.Do("POST", p+"/schedule", map[string]any{"mode": "at", "at": time.Now().Add(26 * time.Hour).UTC().Format(time.RFC3339)}).Expect(200)
	return cr.Post.ID.String()
}

func (f *fixture) account(name string) uuid.UUID {
	f.t.Helper()
	return apitest.Data[socialaccounts.AccountDTO](f.o.C.Do("POST", apitest.WS(f.o.WS, "/social-accounts/mock"), map[string]any{"brand_id": f.o.BrandA, "display_name": name}).Expect(201)).ID
}

func (f *fixture) state(post string) (status, targets string, openJobs string) {
	return f.scalar("SELECT status FROM posts WHERE id = $1", post),
		f.scalar("SELECT string_agg(status, ',' ORDER BY status) FROM post_targets WHERE post_id = $1", post),
		f.scalar("SELECT count(*) FROM publishing_jobs j JOIN post_targets t ON t.id = j.post_target_id WHERE t.post_id = $1 AND j.status IN ('queued','dispatched','retry_wait')", post)
}

func (f *fixture) expect(post, status, targets, jobs string) {
	f.t.Helper()
	s, tg, j := f.state(post)
	if s != status || tg != targets || j != jobs {
		f.t.Fatalf("post = %s targets = %s open jobs = %s, want %s %s %s", s, tg, j, status, targets, jobs)
	}
}

func TestWebhookIntakeAndReplay(t *testing.T) {
	f := setup(t, nil)
	src := f.generic()
	body := articleBody("article.published", "หัวข้อ", time.Now())
	h := signed(src.secret, body, time.Now())

	src.send(body, signed("wrong", body, time.Now())).Expect(401)
	src.send(body, signed("wrong", body, time.Now())).Expect(401)
	src.send(body, signed(src.secret, body, time.Now().Add(-10*time.Minute))).Expect(401)
	if n := f.scalar("SELECT count(*) FROM webhook_deliveries"); n != "1" {
		t.Fatalf("rejected rows = %s, want one per hour", n)
	}
	src.send(body, h).Expect(200)
	src.send(body, h).Expect(200) // replay
	if n := f.scalar("SELECT count(*) FROM outbox_events WHERE topic = 'integrations.webhook'"); n != "1" {
		t.Fatalf("queued = %s", n)
	}
	f.drain()
	if f.scalar("SELECT count(*) FROM articles") != "1" || len(f.events) != 1 || f.events[0].Event != "published" {
		t.Fatalf("events = %+v", f.events)
	}
	big := make([]byte, 1<<20+1)
	src.send(big, signed(src.secret, big, time.Now())).Expect(413)

	// The secret is shown once; rotation keeps the previous one valid.
	got := apitest.Data[map[string]any](f.o.C.Do("GET", apitest.WS(f.o.WS, "/integrations/"+src.id), nil).Expect(200))
	if _, ok := got["webhook_secret"]; ok {
		t.Fatal("secret returned by GET")
	}
	rot := apitest.Data[integrations.DTO](f.o.C.Do("POST", apitest.WS(f.o.WS, "/integrations/"+src.id+"/rotate-secret"), nil).Expect(200))
	b2 := articleBody("article.published", "หัวข้อสอง", time.Now().Add(time.Second))
	src.send(b2, signed(src.secret, b2, time.Now())).Expect(200)
	b3 := articleBody("article.published", "หัวข้อสาม", time.Now().Add(2*time.Second))
	src.send(b3, signed(rot.WebhookSecret, b3, time.Now())).Expect(200)
	rev := apitest.Data[integrations.DTO](f.o.C.Do("POST", apitest.WS(f.o.WS, "/integrations/"+src.id+"/rotate-secret?revoke_previous=true"), nil).Expect(200))
	b4 := articleBody("article.published", "หัวข้อสี่", time.Now().Add(3*time.Second))
	src.send(b4, signed(rot.WebhookSecret, b4, time.Now())).Expect(401)
	src.send(b4, signed(rev.WebhookSecret, b4, time.Now())).Expect(200)
	f.drain()
	// The previous secret expires, can be revoked at once, and old deliveries are purged.
	rot2 := apitest.Data[integrations.DTO](f.o.C.Do("POST", apitest.WS(f.o.WS, "/integrations/"+src.id+"/rotate-secret"), nil).Expect(200))
	f.exec("UPDATE integrations SET webhook_secret_prev_expires_at = now() - interval '1 second'")
	b5 := articleBody("article.published", "หัวข้อห้า", time.Now().Add(4*time.Second))
	src.send(b5, signed(rev.WebhookSecret, b5, time.Now())).Expect(401)
	rev = apitest.Data[integrations.DTO](f.o.C.Do("POST", apitest.WS(f.o.WS, "/integrations/"+src.id+"/rotate-secret"), nil).Expect(200))
	src.send(b5, signed(rot2.WebhookSecret, b5, time.Now())).Expect(200)
	f.o.C.Do("POST", apitest.WS(f.o.WS, "/integrations/"+src.id+"/revoke-previous-secret"), nil).Expect(200)
	b6 := articleBody("article.published", "หัวข้อหก", time.Now().Add(5*time.Second))
	src.send(b6, signed(rot2.WebhookSecret, b6, time.Now())).Expect(401)
	f.exec("UPDATE webhook_deliveries SET received_at = now() - interval '31 days' WHERE status = 'rejected'")
	if err := f.svc.Purge(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.scalar("SELECT count(*) FROM webhook_deliveries WHERE status = 'rejected'") != "0" || f.scalar("SELECT count(*) FROM webhook_deliveries") == "0" {
		t.Fatal("purge removed the wrong rows")
	}
	// A removal older than the stored article is ignored.
	old := articleBody("article.deleted", "หัวข้อ", time.Now().Add(-time.Hour))
	src.send(old, signed(rev.WebhookSecret, old, time.Now())).Expect(200)
	f.drain()
	if got := f.scalar("SELECT status FROM articles"); got != "published" {
		t.Fatalf("late removal applied: %s", got)
	}
	if strings.Contains(f.scalar("SELECT webhook_secret_enc FROM integrations"), rot.WebhookSecret) {
		t.Fatal("secret stored in clear")
	}
}

func TestArticleChangeSendsPostsBackToReview(t *testing.T) {
	f := setup(t, map[string]any{"mode": "automatic", "allow_ai_self_approval": true})
	src := f.generic()
	t0 := time.Now().Add(-time.Hour)
	src.deliver("article.published", "รับสมัครถึง 10", t0)
	post := f.scheduledPost(f.account("Mock"))
	f.expect(post, "SCHEDULED", "SCHEDULED", "1")

	src.deliver("article.updated", "รับสมัครถึง 10", t0) // same content again
	f.expect(post, "SCHEDULED", "SCHEDULED", "1")

	src.deliver("article.updated", "รับสมัครถึง 15", t0.Add(time.Minute))
	// Automatic brand with AI self-approval still ends in front of a person.
	f.expect(post, "PENDING_REVIEW", "PENDING_REVIEW", "0")
	if f.scalar("SELECT approved_version_id FROM posts WHERE id = $1", post) != "" {
		t.Fatal("approval kept")
	}
	if f.scalar("SELECT count(*) FROM notifications WHERE type = 'approval_requested'") == "0" {
		t.Fatal("nobody was told")
	}
	// A queue pause and resume must not bring the post back.
	paused := apitest.Data[struct {
		Pause struct {
			ID uuid.UUID `json:"id"`
		} `json:"pause"`
	}](f.o.C.Do("POST", apitest.WS(f.o.WS, "/queue/pause"), map[string]any{"reason": "x"}).Expect(201))
	f.o.C.Do("POST", apitest.WS(f.o.WS, "/queue/resume"), map[string]any{"pause_id": paused.Pause.ID}).Expect(200)
	f.expect(post, "PENDING_REVIEW", "PENDING_REVIEW", "0")

	// After a person re-approved, a late older version and a repeat of the current one change nothing.
	p := apitest.WS(f.o.WS, "/posts/"+post)
	f.o.C.Do("POST", p+"/approve", nil).Expect(200)
	f.o.C.Do("POST", p+"/schedule", map[string]any{"mode": "at", "at": time.Now().Add(50 * time.Hour).UTC().Format(time.RFC3339)}).Expect(200)
	src.deliver("article.updated", "รับสมัครถึง 10", t0)
	src.deliver("article.updated", "รับสมัครถึง 15", t0.Add(time.Minute))
	f.expect(post, "SCHEDULED", "SCHEDULED", "1")

	// A duplicate keeps following the article.
	dup := apitest.Data[struct {
		Post posts.PostDTO `json:"post"`
	}](f.o.C.Do("POST", p+"/duplicate", nil).Expect(201))
	if f.scalar("SELECT article_id FROM posts WHERE id = $1", dup.Post.ID) == "" {
		t.Fatal("duplicate lost the article link")
	}

	src.deliver("article.unpublished", "รับสมัครถึง 15", t0.Add(2*time.Minute))
	f.expect(post, "CANCELLED", "CANCELLED", "0")
	if got := f.scalar("SELECT status FROM posts WHERE id = $1", dup.Post.ID); got != "CANCELLED" {
		t.Fatalf("duplicate = %s", got)
	}
	if f.scalar("SELECT count(*) FROM approval_requests WHERE post_id = $1 AND status IN ('approved','pending')", post) != "0" {
		t.Fatal("approval not revoked")
	}
	// Whoever has no right to publish needs a new approval first.
	editor := f.env.User("editor@example.com", "editor")
	f.env.Member(f.o.WS, editor, apitest.RoleEditor, nil)
	f.env.As(editor).Do("POST", p+"/schedule", map[string]any{"mode": "at", "at": time.Now().Add(60 * time.Hour).UTC().Format(time.RFC3339)}).ExpectErr(409, "approval_required")
}

func TestAuthorCannotApproveResubmittedPost(t *testing.T) {
	f := setup(t, map[string]any{"mode": "manual", "levels": 1, "require_different_approver": true})
	src := f.generic()
	t0 := time.Now().Add(-time.Hour)
	src.deliver("article.published", "a", t0)
	reviewer := f.env.User("rev@example.com", "rev")
	f.env.Member(f.o.WS, reviewer, apitest.RoleReviewer, nil)
	acct := f.account("Mock")
	cr := apitest.Data[struct {
		Post posts.PostDTO `json:"post"`
	}](f.o.C.Do("POST", apitest.WS(f.o.WS, "/posts"), map[string]any{"brand_id": f.o.BrandA, "caption": "x #mock:ok", "targets": []map[string]any{{"social_account_id": acct}}}).Expect(201))
	p := apitest.WS(f.o.WS, "/posts/"+cr.Post.ID.String())
	a, err := f.env.Q().IntgGetArticle(context.Background(), storeArticleParams(f.o.WS, uuid.MustParse(f.scalar("SELECT id FROM articles LIMIT 1"))))
	if err != nil {
		t.Fatal(err)
	}
	if err := integrations.LinkPost(context.Background(), f.env.Q(), a, cr.Post.ID); err != nil {
		t.Fatal(err)
	}
	f.o.C.Do("POST", p+"/submit", nil).Expect(200)
	f.env.As(reviewer).Do("POST", p+"/approve", nil).Expect(200)
	src.deliver("article.updated", "b", t0.Add(time.Minute))
	f.o.C.Do("POST", p+"/approve", nil).ExpectErr(403, "self_approval_forbidden")
	f.env.As(reviewer).Do("POST", p+"/approve", nil).Expect(200)
}

func TestPublishingTargetIsRetriedNotSkipped(t *testing.T) {
	f := setup(t, nil)
	src := f.generic()
	t0 := time.Now().Add(-time.Hour)
	src.deliver("article.published", "a", t0)
	one, two := f.account("One"), f.account("Two")
	post := f.scheduledPost(one, two)
	f.exec("UPDATE post_targets SET status = 'PROCESSING' WHERE post_id = $1 AND social_account_id = $2", post, one)

	src.deliver("article.deleted", "a", t0.Add(time.Minute))
	if got := f.scalar("SELECT string_agg(status, ',' ORDER BY status) FROM post_targets WHERE post_id = $1", post); got != "CANCELLED,PROCESSING" {
		t.Fatalf("targets = %s", got)
	}
	if f.scalar("SELECT approved_version_id FROM posts WHERE id = $1", post) != "" {
		t.Fatal("approval must be withdrawn while waiting")
	}
	if f.scalar("SELECT count(*) FROM outbox_events WHERE topic = 'integrations.article_posts' AND status = 'pending' AND available_at > now()") != "1" {
		t.Fatal("no retry queued")
	}
	// The attempt failed and fell back to the queue: the retry stops it.
	f.exec("UPDATE post_targets SET status = 'QUEUED' WHERE post_id = $1 AND social_account_id = $2", post, one)
	f.exec("UPDATE outbox_events SET available_at = now() WHERE status = 'pending'")
	f.drain()
	f.expect(post, "CANCELLED", "CANCELLED,CANCELLED", "0")
}

func TestBrandAndPermissionIsolation(t *testing.T) {
	f := setup(t, nil)
	src := f.generic()
	u := f.env.User("m@example.com", "m")
	f.env.Member(f.o.WS, u, "admin", []uuid.UUID{f.o.BrandB})
	other := f.env.As(u)
	other.Do("GET", apitest.WS(f.o.WS, "/integrations/"+src.id), nil).Expect(404)
	other.Do("DELETE", apitest.WS(f.o.WS, "/integrations/"+src.id), nil).Expect(404)
	other.Do("POST", apitest.WS(f.o.WS, "/integrations"), map[string]any{"brand_id": f.o.BrandA, "type": "generic_webhook", "name": "n"}).Expect(404)
	editor := f.env.User("e@example.com", "e")
	f.env.Member(f.o.WS, editor, apitest.RoleEditor, nil)
	f.env.As(editor).Do("GET", apitest.WS(f.o.WS, "/integrations"), nil).Expect(403)
	f.o.C.Do("DELETE", apitest.WS(f.o.WS, "/integrations/"+src.id), nil).Expect(204)
	src.send([]byte("{}"), nil).Expect(404)
}

func TestRSSPollAndURLImport(t *testing.T) {
	var round atomic.Int32
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/page" {
			_, _ = io.WriteString(w, `<html><head><title>หน้าเว็บ</title><meta property="og:description" content="สรุป"></head><body><p>เนื้อหา</p></body></html>`)
			return
		}
		item := func(n string) string {
			return "<item><title>t" + n + "</title><link>https://example.com/" + n + "</link><guid>g" + n + "</guid></item>"
		}
		etag := "v" + strconv.Itoa(int(round.Load()))
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		items := item("1")
		if round.Load() > 0 {
			items = item("2") + items
		}
		w.Header().Set("ETag", etag)
		_, _ = io.WriteString(w, `<rss version="2.0"><channel>`+items+`</channel></rss>`)
	}))
	t.Cleanup(feed.Close)
	f := setup(t, nil)
	d := apitest.Data[integrations.DTO](f.o.C.Do("POST", apitest.WS(f.o.WS, "/integrations"), map[string]any{"brand_id": f.o.BrandA, "type": "rss", "name": "feed", "base_url": feed.URL + "/feed"}).Expect(201))
	poll := func() {
		t.Helper()
		f.exec("UPDATE integrations SET next_poll_at = now()")
		if err := f.svc.PollDue(context.Background()); err != nil {
			t.Fatal(err)
		}
		f.drain()
	}
	poll()
	if f.scalar("SELECT count(*) FROM articles") != "1" || len(f.events) != 0 {
		t.Fatalf("first sync must be silent: %+v (%s)", f.events, f.scalar("SELECT last_error FROM integrations"))
	}
	poll() // 304
	round.Store(1)
	poll()
	f.o.C.Do("POST", apitest.WS(f.o.WS, "/integrations/"+d.ID.String()+"/sync"), nil).Expect(200)
	if f.scalar("SELECT count(*) FROM articles") != "2" || len(f.events) != 1 {
		t.Fatalf("events = %+v", f.events)
	}
	a := apitest.Data[integrations.ArticleDTO](f.o.C.Do("POST", apitest.WS(f.o.WS, "/articles/import"), map[string]any{"brand_id": f.o.BrandA, "url": feed.URL + "/page"}).Expect(201))
	if a.Title != "หน้าเว็บ" || a.BodyText != "เนื้อหา" || a.Excerpt != "สรุป" {
		t.Fatalf("import = %+v", a)
	}
	strict := safehttp.New(safehttp.Options{})
	f.svc.Fetcher = strict
	f.o.C.Do("POST", apitest.WS(f.o.WS, "/articles/import"), map[string]any{"brand_id": f.o.BrandA, "url": "http://127.0.0.1:6379/"}).ExpectErr(422, "ssrf_blocked")
}

func TestGhostWebhookFetchesFromCMS(t *testing.T) {
	var gone atomic.Bool
	ghost := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Ghost ") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if gone.Load() {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"errors":[{"type":"NotFoundError"}]}`)
			return
		}
		_, _ = io.WriteString(w, `{"posts":[{"id":"abc123","title":"จาก Ghost","url":"https://blog.example.com/p/","html":"<p>จริง</p>","status":"published","updated_at":"2026-01-01T00:00:00.000Z","tags":[{"name":"TCAS"}]}]}`)
	}))
	t.Cleanup(ghost.Close)
	f := setup(t, nil)
	d := apitest.Data[integrations.DTO](f.o.C.Do("POST", apitest.WS(f.o.WS, "/integrations"), map[string]any{"brand_id": f.o.BrandA, "type": "ghost", "name": "blog",
		"base_url": ghost.URL, "credentials": map[string]any{"admin_api_key": "kid:00ff00ff"}}).Expect(201))
	send := func(payload string) {
		t.Helper()
		ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
		m := hmac.New(sha256.New, []byte(d.WebhookSecret))
		m.Write([]byte(payload + ts))
		f.env.Raw("POST", f.env.URL+"/webhooks/inbound/"+d.ID.String(), []byte(payload), map[string]string{"X-Ghost-Signature": "sha256=" + hex.EncodeToString(m.Sum(nil)) + ", t=" + ts}).Expect(200)
		f.drain()
	}
	send(`{"post":{"current":{"id":"abc123","title":"ปลอม","updated_at":"2026-01-01T00:00:00.000Z"},"previous":{}}}`)
	if got := f.scalar("SELECT title || '|' || body_text FROM articles"); got != "จาก Ghost|จริง" {
		t.Fatalf("article = %q", got)
	}
	gone.Store(true)
	send(`{"post":{"current":{},"previous":{"id":"abc123","updated_at":"2026-01-01T00:00:00.000Z"}}}`)
	if got := f.scalar("SELECT status FROM articles"); got != "deleted" {
		t.Fatalf("status = %s", got)
	}
	// The server cannot be moved without entering the key again.
	f.o.C.Do("PATCH", apitest.WS(f.o.WS, "/integrations/"+d.ID.String()), map[string]any{"base_url": "https://evil.example.com"}).Expect(422)
}

func TestCMSCredentialsNeverFollowRedirects(t *testing.T) {
	var leaked atomic.Bool
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			leaked.Store(true)
		}
	}))
	t.Cleanup(other.Close)
	ghost := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusFound)
	}))
	t.Cleanup(ghost.Close)
	f := setup(t, nil)
	d := apitest.Data[integrations.DTO](f.o.C.Do("POST", apitest.WS(f.o.WS, "/integrations"), map[string]any{"brand_id": f.o.BrandA, "type": "ghost", "name": "blog",
		"base_url": ghost.URL, "credentials": map[string]any{"admin_api_key": "kid:00ff00ff"}}).Expect(201))
	res := apitest.Data[integrations.TestResult](f.o.C.Do("POST", apitest.WS(f.o.WS, "/integrations/"+d.ID.String()+"/test"), nil).Expect(200))
	if res.Connected || leaked.Load() {
		t.Fatalf("connected = %v leaked = %v", res.Connected, leaked.Load())
	}
}
