package server_test

// The server and the data of the QA round: everything switched on, two workspaces, one principal per role.

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/argon2"

	"github.com/kittithon-p/dream-social/internal/app"
	"github.com/kittithon-p/dream-social/internal/auth"
	"github.com/kittithon-p/dream-social/internal/billing"
	"github.com/kittithon-p/dream-social/internal/config"
	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/platform/metrics"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/server"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/testutil/testdb"
	"github.com/kittithon-p/dream-social/internal/workspace/slug"
)

// marker is in every name of the other workspace: no answer to our principals may ever show it.
const marker = "QAOTHER"

// mainMarker is in every name of the first brand: somebody limited to the spare brand may never see it.
const mainMarker = "Ours QAMAIN"

// stubProvider stands in for the payment provider.
type stubProvider struct{}

func (stubProvider) CreateCustomer(_ context.Context, _, _, workspaceID, _ string) (string, error) {
	return "cus_" + workspaceID, nil
}
func (stubProvider) Checkout(context.Context, billing.CheckoutRequest) (string, string, error) {
	return "cs_" + uuid.NewString(), "https://pay.qa.invalid/x", nil
}
func (stubProvider) CloseCheckout(context.Context, string) (bool, error) { return false, nil }
func (stubProvider) Portal(context.Context, string, string) (string, error) {
	return "https://pay.qa.invalid/portal", nil
}
func (stubProvider) ParseWebhook(_ []byte, signature string, _ time.Time) (billing.Event, error) {
	if signature != "qa-signed" {
		return billing.Event{}, billing.ErrSignature
	}
	return billing.Event{ID: "evt_" + uuid.NewString(), Type: "qa.event"}, nil
}
func (stubProvider) Subscriptions(context.Context, string) ([]billing.Subscription, error) {
	return nil, nil
}

const qaMetricsToken = "qa-metrics-token-0123456789"

// steppingLimiter is the real in-memory limiter with a clock the test moves: limits are enforced within one step
// (a burst), and a step later every window is new.
type steppingLimiter struct {
	memory ratelimit.Limiter
	steps  atomic.Int64
}

func (l *steppingLimiter) now() time.Time {
	return time.Unix(1_900_000_000, 0).Add(time.Duration(l.steps.Load()) * 25 * time.Hour)
}
func (l *steppingLimiter) step() { l.steps.Add(1) }
func (l *steppingLimiter) Allow(ctx context.Context, r ratelimit.Rule, key string) (ratelimit.Result, error) {
	return l.memory.Allow(ctx, r, key)
}
func (l *steppingLimiter) Reset(ctx context.Context, r ratelimit.Rule, key string) error {
	return l.memory.Reset(ctx, r, key)
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

// matching returns the error lines logged for a request.
func (l *lockedBuffer) matching(requestID string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, line := range strings.Split(l.b.String(), "\n") {
		if strings.Contains(line, requestID) && strings.Contains(line, `"err"`) {
			return line
		}
	}
	return ""
}

// noNetwork makes every name lookup fail, so that no made-up URL of this test reaches anybody.
func noNetwork(t *testing.T) {
	old := net.DefaultResolver
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) {
		return nil, errors.New("qa: no network")
	}}
	t.Cleanup(func() { net.DefaultResolver = old })
}

type qaEnv struct {
	*env
	logs   *lockedBuffer
	limits *steppingLimiter
}

func newQAEnv(t *testing.T) *qaEnv {
	t.Helper()
	noNetwork(t)
	pool := testdb.New(t)
	key := bytes.Repeat([]byte{7}, 32)
	keys, err := security.NewKeyring(map[string][]byte{"v1": key}, "v1")
	if err != nil {
		t.Fatal(err)
	}
	vars := map[string]string{
		"APP_ENV": "test", "APP_URL": "http://app.test", "COOKIE_SECURE": "false", "DATABASE_URL": "postgres://unused@127.0.0.1:1/unused",
		"ENCRYPTION_KEYS": "v1:BwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwc=", "ENCRYPTION_ACTIVE_KEY": "v1",
		"MEDIA_LOCAL_DIR": t.TempDir(), "ALLOW_MOCK_PROVIDER": "true", "ENABLE_TCAS": "true", "ALLOW_SIGNUP": "true",
		"PLANS_ENABLED": "true", "PLAN_DEFAULT": "qa", "METRICS_TOKEN": qaMetricsToken,
	}
	cfg, err := config.Load(func(k string) string { return vars[k] })
	if err != nil {
		t.Fatal(err)
	}
	logs := &lockedBuffer{}
	log := slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelWarn}))
	previous := slog.Default()
	slog.SetDefault(log)
	t.Cleanup(func() { slog.SetDefault(previous) })
	// Plans are on, with a default plan that allows everything, so that the checks run. A second one can be bought.
	everything := map[string]bool{"ai": true, "automation": true, "integrations": true, "api_access": true}
	for code, price := range map[string]string{"qa": "", "qa-paid": "price_qa"} {
		if _, err := plans.Save(context.Background(), store.New(pool), code, plans.Definition{Name: code, Features: everything, PriceID: price}); err != nil {
			t.Fatal(err)
		}
	}
	rt := &app.Runtime{Cfg: cfg, Log: log, Pool: pool, Keys: keys}
	content, err := rt.BuildContent(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	limiter := &steppingLimiter{}
	limiter.memory = ratelimit.NewMemoryAt(limiter.now)
	cfg.PlatformAppsWorkspace = true
	h := server.New(server.Deps{Billing: &billing.Service{Pool: pool, Provider: stubProvider{}, AppURL: "http://app.test", Grace: time.Hour, Log: log},
		Plans: app.PlanGuard(cfg), Cfg: cfg, Pool: pool, Keys: keys, Limiter: limiter, Log: log, Version: "test", Metrics: metrics.New("qa"),
		MediaStore: content.Storage, Registry: content.Registry, Engine: posts.FromPublishing(content.Engine),
		TCAS: content.TCAS, AI: content.AI, Automation: content.Automation, RequestTimeout: 3 * time.Minute})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &qaEnv{env: &env{t: t, pool: pool, keys: keys, srv: srv}, logs: logs, limits: limiter}
}

// call sends raw bytes; unlike client.do it never stops the test.
func (q *qaEnv) call(c *client, method, path, contentType string, body []byte, headers ...string) (resp, error) {
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, q.srv.URL+path, rdr)
	if err != nil {
		return resp{}, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c.bearer != "" {
		req.Header.Set("Authorization", "Bearer "+c.bearer)
	}
	for _, ck := range c.hc.Jar.Cookies(c.base) {
		if ck.Name == "ds_csrf" {
			req.Header.Set("X-CSRF-Token", ck.Value)
		}
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := c.hc.Do(req)
	if err != nil {
		return resp{}, err
	}
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	return resp{Status: res.StatusCode, Header: res.Header, Body: b}, err
}

type principal struct {
	name   string
	c      *client
	perms  []string // nil: the owner, everything
	apiKey bool
	// limited to the spare brand: nothing of the first brand is theirs to see.
	limited bool
}

func (p principal) has(perm string) bool { return p.perms == nil || slices.Contains(p.perms, perm) }

type qaWorld struct {
	ids        map[string]string // path parameter or body property -> id, first brand of workspace A
	spare      map[string]string // the same for the spare brand of workspace A
	other      map[string]string // the same in workspace B
	owner      principal
	otherOwner principal
	others     []principal // every other role, and API keys with few scopes
}

// Password hashing is meant to be slow, and many times slower under the race detector. The QA round needs hundreds of
// users, so their stored hash is deliberately weak (the server verifies with the stored parameters) and their sessions
// are made directly. Signing in itself is still exercised by the requests to the auth operations.
var weakHash = func() string {
	salt := []byte("qa-salt-qa-salt!")
	b64 := base64.RawStdEncoding.EncodeToString
	return fmt.Sprintf("$argon2id$v=%d$m=64,t=1,p=1$%s$%s", argon2.Version, b64(salt), b64(argon2.IDKey([]byte(testPassword), salt, 1, 64, 1, 32)))
}()

func (q *qaEnv) createUser(email, name, wsName string) (store.User, uuid.UUID) {
	q.t.Helper()
	ctx := context.Background()
	queries := store.New(q.pool)
	now := time.Now()
	u, err := queries.CreateUser(ctx, store.CreateUserParams{Email: email, PasswordHash: &weakHash, DisplayName: name, Locale: "th", Timezone: "Asia/Bangkok", EmailVerifiedAt: &now})
	if err != nil {
		q.t.Fatal(err)
	}
	if wsName == "" {
		return u, uuid.Nil
	}
	ws, err := auth.CreateWorkspaceWithOwner(ctx, queries, wsName, slug.Make(wsName), "Asia/Bangkok", "th", u.ID)
	if err != nil {
		q.t.Fatal(err)
	}
	return u, ws.ID
}

func (q *qaEnv) login(email string) *client {
	q.t.Helper()
	token := security.RandomToken(32)
	if _, err := store.New(q.pool).CreateSession(context.Background(), store.CreateSessionParams{
		UserID: uuid.MustParse(q.row("SELECT id FROM users WHERE email = $1", email)), TokenHash: security.HashToken(token), AuthMethod: "password",
		ExpiresAt: time.Now().Add(12 * time.Hour)}); err != nil {
		q.t.Fatal(err)
	}
	c := q.client()
	mac := hmac.New(sha256.New, []byte(token))
	mac.Write([]byte("dream-social csrf v1")) // as auth.csrfFor
	c.hc.Jar.SetCookies(c.base, []*http.Cookie{{Name: auth.SessionCookie, Value: token, Path: "/"},
		{Name: auth.CSRFCookie, Value: base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), Path: "/"}})
	return c
}

// mk creates something through the API and returns its id (found at data.id or data.<nest>.id).
func (q *qaEnv) mk(c *client, path string, body any, nest ...string) string {
	q.t.Helper()
	r := c.do("POST", path, body)
	if r.Status >= 300 {
		q.t.Fatalf("fixture POST %s: %d %s", path, r.Status, r.Body)
	}
	var out struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(r.Body, &out); err != nil {
		q.t.Fatalf("fixture POST %s: %s", path, r.Body)
	}
	v := out.Data
	for _, n := range nest {
		v, _ = v[n].(map[string]any)
	}
	id, _ := v["id"].(string)
	if id == "" {
		q.t.Fatalf("fixture POST %s: no id in %s", path, r.Body)
	}
	return id
}

func (q *qaEnv) row(sql string, args ...any) string {
	q.t.Helper()
	var s string
	if err := q.pool.QueryRow(context.Background(), sql, args...).Scan(&s); err != nil {
		q.t.Fatalf("%s: %v", sql, err)
	}
	return s
}

// brandThings creates one of everything that belongs to a brand; tag is in every name.
func (q *qaEnv) brandThings(c *client, ws, userID uuid.UUID, brandID, tag string) map[string]string {
	t := q.t
	t.Helper()
	w := "/api/v1/workspaces/" + ws.String()
	ids := map[string]string{}
	set := func(id string, names ...string) {
		for _, n := range names {
			ids[n] = id
		}
	}
	set(brandID, "brandID", "brand_id")
	set(q.mk(c, w+"/brands/"+brandID+"/websites", obj{"name": tag + " site", "url": "https://qa.invalid", "cms_type": "none"}), "websiteID", "website_id")
	set(q.mk(c, w+"/campaigns", obj{"name": tag + " campaign", "brand_id": brandID}), "campaignID", "campaign_id")
	set(q.mk(c, w+"/templates", obj{"name": tag + " template", "brand_id": brandID, "body": tag + " text"}), "templateID")
	set(q.mk(c, w+"/media-folders", obj{"name": tag + " folder", "brand_id": brandID}), "folderID", "folder_id", "parent_id")
	set(q.mk(c, w+"/social-accounts/mock", obj{"brand_id": brandID, "display_name": tag + " account"}), "accountID", "social_account_id")
	c.do("POST", w+"/media/uploads", obj{"brand_id": brandID, "filename": tag + ".png", "content_type": "image/png", "size_bytes": 70}).expect(t, 201)
	set(q.row("SELECT id FROM media_assets WHERE brand_id = $1 LIMIT 1", brandID), "mediaID", "media_asset_id")
	set(q.post(c, ws, ids, tag+" draft"), "postID", "post_id")
	set(q.row("SELECT current_version_id FROM posts WHERE id = $1", ids["postID"]), "versionID")
	set(q.row("SELECT id FROM post_targets WHERE post_id = $1", ids["postID"]), "targetID")
	set(q.review(c, ws, ids, tag+" review"), "reviewPostID")
	set(q.mk(c, w+"/integrations", obj{"brand_id": brandID, "type": "generic_webhook", "name": tag + " source"}), "integrationID")
	set(q.row(`INSERT INTO articles (workspace_id, brand_id, url, title, status, content_hash) VALUES ($1, $2, $4, $3, 'published', 'x') RETURNING id`,
		ws, brandID, tag+" article", "https://qa.invalid/"+brandID), "articleID", "article_id")
	set(q.row(`INSERT INTO automations (workspace_id, brand_id, name, trigger_type, actions, status, created_by_type, created_by_user_id)
		VALUES ($1, $2, $3, 'post_failed', '[{"type":"send_notification","message":"x"}]', 'paused', 'user', $4) RETURNING id`,
		ws, brandID, tag+" rule", userID), "automationID")
	set(q.row(`INSERT INTO automation_runs (workspace_id, automation_id, automation_version, trigger_event, dedupe_key, status)
		VALUES ($1, $2, 1, 'post_failed', 'qa', 'failed') RETURNING id`, ws, ids["automationID"]), "runID")
	set(q.mk(c, w+"/automation-webhooks", obj{"brand_id": brandID, "name": tag + " hook", "url": "https://qa.invalid/hook"}), "automationWebhookID", "webhook_id")
	set(q.mk(c, w+"/event-webhooks", obj{"name": tag + " events", "brand_id": brandID, "url": "https://qa.invalid/events", "events": []any{"post.published"}}), "eventWebhookID")
	set(q.row(`INSERT INTO queue_pauses (workspace_id, brand_id, reason, paused_by_type, paused_by_user_id) VALUES ($1, $2, $3, 'user', $4) RETURNING id`,
		ws, brandID, tag+" pause", userID), "pause_id")
	c.do("POST", w+"/brands/"+brandID+"/posting-slots", obj{"weekdays": []any{1}, "time": "09:00"}).expect(t, 200)
	set(q.row("SELECT id FROM posting_slots WHERE brand_id = $1 LIMIT 1", brandID), "slotID")
	set(q.mk(c, w+"/brands/"+brandID+"/hashtag-sets", obj{"name": tag + " tags", "tags": []any{"qa"}}), "setID")
	return ids
}

func (q *qaEnv) post(c *client, ws uuid.UUID, ids map[string]string, title string) string {
	q.t.Helper()
	return q.mk(c, "/api/v1/workspaces/"+ws.String()+"/posts", obj{"brand_id": ids["brandID"], "title": title, "caption": title + " caption " + uuid.NewString(),
		"targets": []any{obj{"social_account_id": ids["accountID"]}}}, "post")
}

// review is a post waiting for approval.
func (q *qaEnv) review(c *client, ws uuid.UUID, ids map[string]string, title string) string {
	q.t.Helper()
	id := q.post(c, ws, ids, title)
	c.do("POST", "/api/v1/workspaces/"+ws.String()+"/posts/"+id+"/submit", obj{}).expect(q.t, 200)
	return id
}

// workspace fills one workspace: its own things, a brand (mainTag) and a spare brand, each with everything.
func (q *qaEnv) workspace(email, tag, mainTag string) (ids, spare map[string]string, c *client) {
	t := q.t
	t.Helper()
	u, ws := q.createUser(email, tag+" owner", tag+" space")
	c = q.login(email)
	w := "/api/v1/workspaces/" + ws.String()
	common := map[string]string{"workspaceID": ws.String(), "workspace_id": ws.String(), "userID": u.ID.String()}
	set := func(id string, names ...string) {
		for _, n := range names {
			common[n] = id
		}
	}
	main := q.mk(c, w+"/brands", obj{"name": mainTag + " brand"})
	second := q.mk(c, w+"/brands", obj{"name": tag + " spare brand"})
	set(q.mk(c, w+"/roles", obj{"key": strings.ToLower(tag) + "_role", "name": tag + " role", "permissions": []any{"posts.read"}}), "roleID", "role_id")
	set(q.mk(c, w+"/invitations", obj{"email": strings.ToLower(tag) + "-invite@example.com", "role_id": common["roleID"], "all_brands": true}), "invitationID")
	set(q.mk(c, w+"/api-keys", obj{"name": tag + " key", "scopes": []any{"posts.read"}}, "api_key"), "keyID")
	set(q.mk(c, w+"/ai/providers", obj{"provider": "openai_compatible", "name": tag + " model", "api_key": "qa-key", "base_url": "https://qa.invalid/v1",
		"default_model": "m", "is_default": true, "enabled": true, "models": []any{obj{"name": "m", "input_usd_per_mtok": 1, "output_usd_per_mtok": 1}}}), "providerID")
	set(q.row(`INSERT INTO notifications (workspace_id, user_id, type, title) VALUES ($1, $2, 'system', $3) RETURNING id`, ws, u.ID, tag+" note"), "notificationID", "ids")
	set(q.row("SELECT id FROM sessions WHERE user_id = $1 LIMIT 1", u.ID), "sessionID")
	set(uuid.NewString(), "programID", "familyID", "deliveryID")
	set("mock", "provider")
	set("x", "family")
	set("qa-spare", "code")
	set("qa-token", "token")
	ids, spare = q.brandThings(c, ws, u.ID, main, mainTag), q.brandThings(c, ws, u.ID, second, tag+" spare")
	maps.Copy(ids, common)
	maps.Copy(spare, common)
	ids["spareBrandID"], spare["spareBrandID"] = second, second
	return ids, spare, c
}

func newQAWorld(q *qaEnv) *qaWorld {
	t := q.t
	t.Helper()
	ids, spare, owner := q.workspace("qa-owner@example.com", "Ours", mainMarker)
	other, _, otherOwner := q.workspace("qa-other@example.com", marker, marker)
	// The owner also runs the installation, so that the operator endpoints can be asked.
	q.row("UPDATE users SET is_super_admin = true WHERE id = $1 RETURNING id", ids["userID"])
	w := &qaWorld{ids: ids, spare: spare, other: other, owner: principal{name: "owner", c: owner}, otherOwner: principal{name: "other owner", c: otherOwner}}
	ws := ids["workspaceID"]
	member := func(role string, allBrands bool) principal {
		email := "qa-" + strings.ReplaceAll(role, "_", "-") + "@example.com"
		name := role
		if !allBrands {
			email, name = "qa-limited-"+role+"@example.com", role+" of the spare brand"
		}
		u, _ := q.createUser(email, name, "")
		id := q.row(`INSERT INTO workspace_members (workspace_id, user_id, role_id, all_brands) SELECT $1, $2, id, $3 FROM roles
			WHERE workspace_id IS NULL AND key = $4 RETURNING id`, ws, u.ID, allBrands, role)
		if !allBrands {
			q.row("INSERT INTO workspace_member_brands (member_id, brand_id, workspace_id) VALUES ($1, $2, $3) RETURNING brand_id", id, ids["spareBrandID"], ws)
		}
		perms := strings.Split(q.row(`SELECT string_agg(rp.permission_key, ',') FROM role_permissions rp JOIN roles r ON r.id = rp.role_id
			 WHERE r.workspace_id IS NULL AND r.key = $1`, role), ",")
		return principal{name: name, c: q.login(email), perms: perms, limited: !allBrands}
	}
	for _, role := range []string{"admin", "manager", "editor", "content_creator", "reviewer", "analyst", "viewer"} {
		w.others = append(w.others, member(role, true))
	}
	w.others = append(w.others, member("manager", false), member("admin", false))
	// somebody to change and remove
	victim, _ := q.createUser("qa-victim@example.com", "victim", "")
	ids["memberID"] = q.row(`INSERT INTO workspace_members (workspace_id, user_id, role_id) SELECT $1, $2, id FROM roles WHERE workspace_id IS NULL AND key = 'viewer' RETURNING id`, ws, victim.ID)
	ids["user_id"] = victim.ID.String()
	_, otherVictim := q.createUser("qa-victim2@example.com", marker+" victim", "")
	_ = otherVictim
	other["memberID"] = q.row("SELECT id FROM workspace_members WHERE workspace_id = $1 LIMIT 1", other["workspaceID"])
	for i, scopes := range [][]any{{"posts.read"}, {"brands.read", "analytics.read"}, {"posts.read", "posts.draft", "posts.schedule", "posts.delete", "media.read", "media.manage", "brands.read", "brands.manage",
		"campaigns.manage", "analytics.read", "social_accounts.read", "social_accounts.manage", "automation.read", "automation.manage", "integrations.manage",
		"audit.read", "websites.manage", "queue.control"}} {
		key := obj{"name": "narrow", "scopes": scopes}
		if i == 2 {
			key["brand_ids"] = []any{ids["spareBrandID"]}
		}
		r := owner.do("POST", "/api/v1/workspaces/"+ws+"/api-keys", key)
		r.expect(t, 201)
		var out struct {
			Data struct {
				Token string `json:"token"`
			} `json:"data"`
		}
		if err := json.Unmarshal(r.Body, &out); err != nil || out.Data.Token == "" {
			t.Fatalf("api key: %s", r.Body)
		}
		jar, _ := cookiejar.New(nil)
		base, _ := url.Parse(q.srv.URL)
		var perms []string
		for _, s := range scopes {
			perms = append(perms, s.(string))
		}
		w.others = append(w.others, principal{name: "API key " + strings.Join(perms, "+"), apiKey: true, perms: perms, limited: i == 2,
			c: &client{t: t, base: base, bearer: out.Data.Token, hc: &http.Client{Jar: jar}}})
	}
	return w
}
