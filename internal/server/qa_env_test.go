package server_test

// The server and the data of the QA round: everything switched on, two workspaces, one principal per role.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/app"
	"github.com/kittithon-p/dream-social/internal/config"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/server"
	"github.com/kittithon-p/dream-social/internal/testutil/testdb"
)

// marker is in every name of the other workspace: no answer to our principals may ever show it.
const marker = "QAOTHER"

type unlimited struct{}

func (unlimited) Allow(context.Context, ratelimit.Rule, string) (ratelimit.Result, error) {
	return ratelimit.Result{Allowed: true}, nil
}
func (unlimited) Reset(context.Context, ratelimit.Rule, string) error { return nil }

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
	logs *lockedBuffer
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
	rt := &app.Runtime{Cfg: cfg, Log: log, Pool: pool, Keys: keys}
	content, err := rt.BuildContent(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	h := server.New(server.Deps{Cfg: cfg, Pool: pool, Keys: keys, Limiter: unlimited{}, Log: log, Version: "test",
		MediaStore: content.Storage, Registry: content.Registry, Engine: posts.FromPublishing(content.Engine),
		TCAS: content.TCAS, AI: content.AI, Automation: content.Automation, RequestTimeout: time.Minute})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &qaEnv{env: &env{t: t, pool: pool, keys: keys, srv: srv}, logs: logs}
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
}

func (p principal) has(perm string) bool { return p.perms == nil || slices.Contains(p.perms, perm) }

type qaWorld struct {
	ids        map[string]string // path parameter or body property -> id, workspace A
	other      map[string]string // the same in workspace B
	owner      principal
	otherOwner principal
	others     []principal // every other role, and API keys with few scopes
}

func (q *qaEnv) login(email string) *client {
	q.t.Helper()
	c := q.client()
	c.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": testPassword}).expect(q.t, 200)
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

// workspace fills one workspace and returns its ids.
func (q *qaEnv) workspace(email, tag string) (map[string]string, *client) {
	t := q.t
	t.Helper()
	u, ws := q.createUser(email, tag+" owner", tag+" space")
	c := q.login(email)
	w := "/api/v1/workspaces/" + ws.String()
	ids := map[string]string{"workspaceID": ws.String(), "workspace_id": ws.String(), "userID": u.ID.String()}
	set := func(id string, names ...string) {
		for _, n := range names {
			ids[n] = id
		}
	}
	set(q.mk(c, w+"/brands", obj{"name": tag + " brand"}), "brandID", "brand_id")
	set(q.mk(c, w+"/brands", obj{"name": tag + " spare brand"}), "spareBrandID")
	set(q.mk(c, w+"/brands/"+ids["brandID"]+"/websites", obj{"name": tag + " site", "url": "https://qa.invalid", "cms_type": "none"}), "websiteID", "website_id")
	set(q.mk(c, w+"/campaigns", obj{"name": tag + " campaign", "brand_id": ids["brandID"]}), "campaignID", "campaign_id")
	set(q.mk(c, w+"/templates", obj{"name": tag + " template", "brand_id": ids["brandID"], "body": tag + " text"}), "templateID")
	set(q.mk(c, w+"/media-folders", obj{"name": tag + " folder", "brand_id": ids["brandID"]}), "folderID", "folder_id", "parent_id")
	set(q.mk(c, w+"/social-accounts/mock", obj{"brand_id": ids["brandID"], "display_name": tag + " account"}), "accountID", "social_account_id")
	upload := c.do("POST", w+"/media/uploads", obj{"brand_id": ids["brandID"], "filename": tag + ".png", "content_type": "image/png", "size_bytes": 70})
	upload.expect(t, 201)
	set(q.row("SELECT id FROM media_assets WHERE workspace_id = $1 LIMIT 1", ws), "mediaID", "media_asset_id")
	post := func(name string) string {
		return q.mk(c, w+"/posts", obj{"brand_id": ids["brandID"], "title": tag + " " + name, "caption": tag + " caption " + name,
			"targets": []any{obj{"social_account_id": ids["accountID"]}}}, "post")
	}
	set(post("draft"), "postID", "post_id")
	set(q.row("SELECT current_version_id FROM posts WHERE id = $1", ids["postID"]), "versionID")
	set(q.row("SELECT id FROM post_targets WHERE post_id = $1", ids["postID"]), "targetID")
	review := post("review")
	c.do("POST", w+"/posts/"+review+"/submit", obj{}).expect(t, 200)
	set(review, "reviewPostID")
	set(q.mk(c, w+"/roles", obj{"key": strings.ToLower(tag) + "_role", "name": tag + " role", "permissions": []any{"posts.read"}}), "roleID", "role_id")
	set(q.mk(c, w+"/invitations", obj{"email": strings.ToLower(tag) + "-invite@example.com", "role_id": ids["roleID"], "all_brands": true}), "invitationID")
	set(q.mk(c, w+"/api-keys", obj{"name": tag + " key", "scopes": []any{"posts.read"}}, "api_key"), "keyID")
	set(q.mk(c, w+"/integrations", obj{"brand_id": ids["brandID"], "type": "generic_webhook", "name": tag + " source"}), "integrationID")
	set(q.row(`INSERT INTO articles (workspace_id, brand_id, url, title, status, content_hash) VALUES ($1, $2, 'https://qa.invalid/a', $3, 'published', 'x') RETURNING id`,
		ws, ids["brandID"], tag+" article"), "articleID", "article_id")
	set(q.row(`INSERT INTO automations (workspace_id, brand_id, name, trigger_type, actions, status, created_by_type, created_by_user_id)
		VALUES ($1, $2, $3, 'post_failed', '[{"type":"send_notification","message":"x"}]', 'paused', 'user', $4) RETURNING id`,
		ws, ids["brandID"], tag+" rule", u.ID), "automationID")
	set(q.row(`INSERT INTO automation_runs (workspace_id, automation_id, automation_version, trigger_event, dedupe_key, status)
		VALUES ($1, $2, 1, 'post_failed', 'qa', 'failed') RETURNING id`, ws, ids["automationID"]), "runID")
	set(q.mk(c, w+"/automation-webhooks", obj{"brand_id": ids["brandID"], "name": tag + " hook", "url": "https://qa.invalid/hook"}), "automationWebhookID", "webhook_id")
	set(q.mk(c, w+"/event-webhooks", obj{"name": tag + " events", "url": "https://qa.invalid/events", "events": []any{"post.published"}}), "eventWebhookID")
	set(uuid.NewString(), "deliveryID")
	set(q.mk(c, w+"/ai/providers", obj{"provider": "openai_compatible", "name": tag + " model", "api_key": "qa-key", "base_url": "https://qa.invalid/v1",
		"default_model": "m", "models": []any{obj{"name": "m", "input_usd_per_mtok": 1, "output_usd_per_mtok": 1}}}), "providerID")
	set(q.row(`INSERT INTO notifications (workspace_id, user_id, type, title) VALUES ($1, $2, 'system', $3) RETURNING id`, ws, u.ID, tag+" note"), "notificationID", "ids")
	set(q.row(`INSERT INTO queue_pauses (workspace_id, brand_id, reason, paused_by_type, paused_by_user_id) VALUES ($1, $2, $3, 'user', $4) RETURNING id`,
		ws, ids["spareBrandID"], tag+" pause", u.ID), "pause_id")
	set(q.row("SELECT id FROM sessions WHERE user_id = $1 LIMIT 1", u.ID), "sessionID")
	set(uuid.NewString(), "programID", "familyID")
	set("mock", "provider")
	set("qa-plan", "code")
	set("qa-token", "token")
	return ids, c
}

func newQAWorld(q *qaEnv) *qaWorld {
	t := q.t
	t.Helper()
	ids, owner := q.workspace("qa-owner@example.com", "Ours")
	other, otherOwner := q.workspace("qa-other@example.com", marker)
	w := &qaWorld{ids: ids, other: other, owner: principal{name: "owner", c: owner}, otherOwner: principal{name: "other owner", c: otherOwner}}
	ws := ids["workspaceID"]
	member := func(role string, allBrands bool) principal {
		email := "qa-" + strings.ReplaceAll(role, "_", "-") + "@example.com"
		name := role
		if !allBrands {
			email, name = "qa-limited@example.com", role+" of the spare brand"
		}
		u, _ := q.createUser(email, name, "")
		id := q.row(`INSERT INTO workspace_members (workspace_id, user_id, role_id, all_brands) SELECT $1, $2, id, $3 FROM roles
			WHERE workspace_id IS NULL AND key = $4 RETURNING id`, ws, u.ID, allBrands, role)
		if !allBrands {
			q.row("INSERT INTO workspace_member_brands (member_id, brand_id, workspace_id) VALUES ($1, $2, $3) RETURNING brand_id", id, ids["spareBrandID"], ws)
		}
		perms := strings.Split(q.row(`SELECT string_agg(rp.permission_key, ',') FROM role_permissions rp JOIN roles r ON r.id = rp.role_id
			 WHERE r.workspace_id IS NULL AND r.key = $1`, role), ",")
		return principal{name: name, c: q.login(email), perms: perms}
	}
	for _, role := range []string{"admin", "manager", "editor", "content_creator", "reviewer", "analyst", "viewer"} {
		w.others = append(w.others, member(role, true))
	}
	limited := member("manager", false)
	w.others = append(w.others, limited)
	// somebody to change and remove
	victim, _ := q.createUser("qa-victim@example.com", "victim", "")
	ids["memberID"] = q.row(`INSERT INTO workspace_members (workspace_id, user_id, role_id) SELECT $1, $2, id FROM roles WHERE workspace_id IS NULL AND key = 'viewer' RETURNING id`, ws, victim.ID)
	ids["user_id"] = victim.ID.String()
	_, otherVictim := q.createUser("qa-victim2@example.com", marker+" victim", "")
	_ = otherVictim
	other["memberID"] = q.row("SELECT id FROM workspace_members WHERE workspace_id = $1 LIMIT 1", other["workspaceID"])
	for _, scopes := range [][]any{{"posts.read"}, {"brands.read", "analytics.read"}} {
		r := owner.do("POST", "/api/v1/workspaces/"+ws+"/api-keys", obj{"name": "narrow", "scopes": scopes})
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
		w.others = append(w.others, principal{name: "API key " + strings.Join(perms, "+"), apiKey: true, perms: perms,
			c: &client{t: t, base: base, bearer: out.Data.Token, hc: &http.Client{Jar: jar}}})
	}
	return w
}
