package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/app"
	"github.com/kittithon-p/dream-social/internal/auth"
	"github.com/kittithon-p/dream-social/internal/config"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/mail"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/server"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/testutil/testdb"
	"github.com/kittithon-p/dream-social/internal/workspace/slug"
)

const testPassword = "correct horse battery staple"

type env struct {
	t    *testing.T
	pool *pgxpool.Pool
	keys *security.Keyring
	srv  *httptest.Server
}

func newEnv(t *testing.T) *env {
	t.Helper()
	return newEnvWith(t, nil, nil)
}

// newEnvWith is newEnv with a changed configuration and a stand-in for Google sign-in.
func newEnvWith(t *testing.T, mutate func(*config.Config), google auth.GoogleVerifier) *env {
	t.Helper()
	pool := testdb.New(t)
	key := bytes.Repeat([]byte{7}, 32)
	keys, err := security.NewKeyring(map[string][]byte{"v1": key}, "v1")
	if err != nil {
		t.Fatal(err)
	}
	appURL, _ := url.Parse("http://app.test")
	cfg := &config.Config{Env: config.EnvTest, AppURL: appURL, CookieSecure: false, SessionTTL: 24 * time.Hour, SessionIdleTTL: 12 * time.Hour,
		EncryptionKeys: map[string][]byte{"v1": key}, EncryptionActiveKey: "v1", AuditRetention: 24 * time.Hour}
	if mutate != nil {
		mutate(cfg)
	}
	start := time.Now()
	frozen := func() time.Time { return start }
	h := server.New(server.Deps{Plans: app.PlanGuard(cfg), Cfg: cfg, Pool: pool, Keys: keys, Limiter: ratelimit.NewMemoryAt(frozen), Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Version: "test",
		Google: google, RequestTimeout: 3 * time.Minute}) // password hashing under the race detector on a busy machine can exceed the default
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &env{t: t, pool: pool, keys: keys, srv: srv}
}

// createUser inserts a user directly (with its own workspace when wsName != "").
func (e *env) createUser(email, name, wsName string) (store.User, uuid.UUID) {
	e.t.Helper()
	ctx := context.Background()
	h, _ := security.HashPassword(context.Background(), testPassword)
	q := store.New(e.pool)
	now := time.Now()
	u, err := q.CreateUser(ctx, store.CreateUserParams{Email: email, PasswordHash: &h, DisplayName: name, Locale: "th", Timezone: "Asia/Bangkok", EmailVerifiedAt: &now})
	if err != nil {
		e.t.Fatal(err)
	}
	if wsName == "" {
		return u, uuid.Nil
	}
	ws, err := auth.CreateWorkspaceWithOwner(ctx, q, wsName, slug.Make(wsName), "Asia/Bangkok", "th", u.ID)
	if err != nil {
		e.t.Fatal(err)
	}
	return u, ws.ID
}

type client struct {
	t      *testing.T
	base   *url.URL
	hc     *http.Client
	bearer string
	origin string
	noCSRF bool
}

func (e *env) client() *client {
	jar, _ := cookiejar.New(nil)
	base, _ := url.Parse(e.srv.URL)
	return &client{t: e.t, base: base, hc: &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

type resp struct {
	Status int
	Header http.Header
	Body   []byte
}

func (c *client) do(method, path string, body any, headers ...string) resp {
	c.t.Helper()
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.base.String()+path, rdr)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.bearer != "" {
		req.Header.Set("Authorization", "Bearer "+c.bearer)
	}
	if c.origin != "" {
		req.Header.Set("Origin", c.origin)
	}
	if !c.noCSRF {
		for _, ck := range c.hc.Jar.Cookies(c.base) {
			if ck.Name == auth.CSRFCookie {
				req.Header.Set(auth.CSRFHeader, ck.Value)
			}
		}
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := c.hc.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return resp{Status: res.StatusCode, Header: res.Header, Body: b}
}

func (r resp) expect(t *testing.T, status int) resp {
	t.Helper()
	if r.Status != status {
		t.Fatalf("status = %d, want %d; body: %s", r.Status, status, r.Body)
	}
	return r
}

func (r resp) code() string {
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(r.Body, &body)
	return body.Error.Code
}

func (r resp) expectErr(t *testing.T, status int, code string) {
	t.Helper()
	r.expect(t, status)
	if got := r.code(); got != code {
		t.Fatalf("error code = %q, want %q; body: %s", got, code, r.Body)
	}
}

func data[T any](t *testing.T, r resp) T {
	t.Helper()
	var body struct {
		Data T `json:"data"`
	}
	if err := json.Unmarshal(r.Body, &body); err != nil {
		t.Fatalf("decode %s: %v", r.Body, err)
	}
	return body.Data
}

func (e *env) login(email, password string) *client {
	e.t.Helper()
	c := e.client()
	out := data[struct {
		MFARequired bool `json:"mfa_required"`
	}](e.t, c.do("POST", "/api/v1/auth/login", map[string]string{"email": email, "password": password}).expect(e.t, 200))
	if out.MFARequired {
		e.t.Fatalf("unexpected MFA challenge for %s", email)
	}
	return c
}

// lastEmail returns the newest queued e-mail for the address (decrypting the outbox payload).
func (e *env) lastEmail(to string) mail.Message {
	e.t.Helper()
	rows, err := e.pool.Query(context.Background(), "SELECT payload FROM outbox_events WHERE topic = $1 ORDER BY id DESC", outbox.TopicEmailSend)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var raw json.RawMessage
		_ = rows.Scan(&raw)
		if strings.Contains(string(raw), to) {
			e.t.Fatalf("e-mail address stored in clear text in outbox: %s", raw)
		}
		m, err := outbox.DecodeEmail(e.keys, raw)
		if err != nil {
			e.t.Fatal(err)
		}
		if m.To == to {
			return m
		}
	}
	e.t.Fatalf("no e-mail queued for %s", to)
	return mail.Message{}
}

var tokenRe = regexp.MustCompile(`token=([A-Za-z0-9_%-]+)`)

func tokenFrom(t *testing.T, m mail.Message) string {
	t.Helper()
	match := tokenRe.FindStringSubmatch(m.Body)
	if match == nil {
		t.Fatalf("no token in e-mail: %s", m.Body)
	}
	tok, _ := url.QueryUnescape(match[1])
	return tok
}

type idResp struct {
	ID uuid.UUID `json:"id"`
}

type roleResp struct {
	ID  uuid.UUID `json:"id"`
	Key string    `json:"key"`
}

func roleID(t *testing.T, c *client, ws uuid.UUID, key string) uuid.UUID {
	t.Helper()
	for _, r := range data[[]roleResp](t, c.do("GET", "/api/v1/workspaces/"+ws.String()+"/roles", nil).expect(t, 200)) {
		if r.Key == key {
			return r.ID
		}
	}
	t.Fatalf("role %s not found", key)
	return uuid.Nil
}

// invite sends an invitation as owner and accepts it from a fresh browser; it returns the new member's client.
func (e *env) invite(owner *client, ws uuid.UUID, email, role string, brandIDs []uuid.UUID) *client {
	e.t.Helper()
	body := map[string]any{"email": email, "role_id": roleID(e.t, owner, ws, role), "all_brands": brandIDs == nil, "brand_ids": brandIDs}
	// The web app translates a system role by its key, so every answer with a role name carries the key.
	created := data[map[string]any](e.t, owner.do("POST", wsPath(ws, "/invitations"), body).expect(e.t, 201))
	if created["role_key"] != role {
		e.t.Fatalf("invitation = %v, want role_key %s", created, role)
	}
	for _, open := range data[[]map[string]any](e.t, owner.do("GET", wsPath(ws, "/invitations"), nil).expect(e.t, 200)) {
		if open["email"] == created["email"] && open["role_key"] != role {
			e.t.Fatalf("open invitation = %v, want role_key %s", open, role)
		}
	}
	tok := tokenFrom(e.t, e.lastEmail(email))
	c := e.client()
	lookup := data[map[string]any](e.t, c.do("GET", "/api/v1/invitations/lookup?token="+url.QueryEscape(tok), nil).expect(e.t, 200))
	if lookup["user_exists"] != false || lookup["role_key"] != role {
		e.t.Fatalf("lookup = %v", lookup)
	}
	c.do("POST", "/api/v1/invitations/accept", map[string]string{"token": tok, "display_name": "สมาชิก " + role, "password": testPassword}).expect(e.t, 200)
	c.do("GET", "/api/v1/me", nil).expect(e.t, 200)
	// The link is single-use.
	e.client().do("POST", "/api/v1/invitations/accept", map[string]string{"token": tok, "display_name": "x", "password": testPassword}).expectErr(e.t, 404, "not_found")
	return c
}

func brandBody(name string) map[string]any {
	return map[string]any{"name": name, "color": "#354FCC", "publishing_rules": map[string]any{"min_interval_minutes": 120, "reels_min_lead_minutes": 45, "duplicate_check": true, "block_expired_content": true}}
}

func wsPath(ws uuid.UUID, rest string) string { return "/api/v1/workspaces/" + ws.String() + rest }
