package oauthserver_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/oauthserver"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/store"
)

const (
	redirectURI = "https://client.example/callback"
	verifier    = "test-verifier-0123456789-abcdefghijklmnopqrstuvwxyz"
)

type stubFetcher struct {
	mu    sync.Mutex
	docs  map[string]string
	calls int
}

func (f *stubFetcher) Get(_ context.Context, u string) (*safehttp.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	body, ok := f.docs[u]
	if !ok {
		return &safehttp.Response{StatusCode: http.StatusNotFound, Header: http.Header{}}, nil
	}
	return &safehttp.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: []byte(body)}, nil
}

type fx struct {
	e      *apitest.Env
	svc    *oauthserver.Service
	owner  apitest.Owner
	client string
	mu     sync.Mutex
	offset time.Duration
}

func (f *fx) advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.offset += d
}

func newFx(t *testing.T, fetcher oauthserver.Fetcher) *fx {
	t.Helper()
	f := &fx{}
	f.e = apitest.New(t, func(e *apitest.Env, m apitest.Mounts) {
		f.svc = oauthserver.New(e.Pool, oauthserver.Config{Issuer: e.URL}, nil, fetcher)
		f.svc.Now = func() time.Time {
			f.mu.Lock()
			defer f.mu.Unlock()
			return time.Now().Add(f.offset)
		}
		f.svc.PublicRoutes(m.Root)
		f.svc.SessionRoutes(m.API)
	})
	f.owner = f.e.NewOwner("owner@example.com", nil)
	f.session(t, f.owner.C)
	f.client = f.register(t, redirectURI).ClientID
	return f
}

// session gives a test client a real session row, which consent re-checks.
func (f *fx) session(t *testing.T, c *apitest.Client) *apitest.Client {
	t.Helper()
	s, err := f.e.Q().CreateSession(context.Background(), store.CreateSessionParams{UserID: c.P.UserID, TokenHash: security.HashToken(uuid.NewString()),
		AuthMethod: "password", ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	c.P.SessionID = s.ID
	return c
}

func (f *fx) register(t *testing.T, uris ...string) oauthserver.DCRResponse {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"client_name": "Test Client", "redirect_uris": uris, "token_endpoint_auth_method": "none"})
	res := f.e.Raw(http.MethodPost, f.e.URL+"/oauth/register", body, map[string]string{"Content-Type": "application/json"}).Expect(http.StatusCreated)
	var out oauthserver.DCRResponse
	if err := json.Unmarshal(res.Body, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func challenge(v string) string {
	sum := sha256.Sum256([]byte(v))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (f *fx) params(scope string) map[string]any {
	return map[string]any{"response_type": "code", "client_id": f.client, "redirect_uri": redirectURI, "code_challenge": challenge(verifier),
		"code_challenge_method": "S256", "scope": scope, "state": "st-1", "resource": f.svc.Cfg.Resource()}
}

// decide approves the request as the owner and returns the redirect back to the client.
func (f *fx) decide(t *testing.T, c *apitest.Client, ws uuid.UUID, scope string, selected []string) *url.URL {
	t.Helper()
	body := f.params(scope)
	body["approve"], body["workspace_id"], body["scopes"] = true, ws, selected
	res := c.Do(http.MethodPost, "/api/v1/oauth/authorize/decision", body).Expect(http.StatusOK)
	u, err := url.Parse(apitest.Data[oauthserver.DecisionResponse](res).RedirectTo)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func (f *fx) code(t *testing.T) string {
	t.Helper()
	u := f.decide(t, f.owner.C, f.owner.WS, "social:read social:draft offline_access", nil)
	if u.Query().Get("state") != "st-1" || u.Query().Get("iss") != f.e.URL {
		t.Fatalf("redirect lacks state or iss: %s", u)
	}
	return u.Query().Get("code")
}

func (f *fx) post(path string, form url.Values) apitest.Resp {
	f.e.T.Helper()
	return f.e.Raw(http.MethodPost, f.e.URL+path, []byte(form.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
}

func (f *fx) codeForm(code string) url.Values {
	return url.Values{"grant_type": {"authorization_code"}, "code": {code}, "client_id": {f.client}, "redirect_uri": {redirectURI},
		"code_verifier": {verifier}, "resource": {f.svc.Cfg.Resource()}}
}

func (f *fx) refreshForm(token string) url.Values {
	return url.Values{"grant_type": {"refresh_token"}, "refresh_token": {token}, "client_id": {f.client}}
}

func tokens(t *testing.T, r apitest.Resp) oauthserver.TokenResponse {
	t.Helper()
	r.Expect(http.StatusOK)
	if r.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("token response must be no-store")
	}
	var out oauthserver.TokenResponse
	if err := json.Unmarshal(r.Body, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (f *fx) issue(t *testing.T) oauthserver.TokenResponse {
	t.Helper()
	return tokens(t, f.post("/oauth/token", f.codeForm(f.code(t))))
}

func oauthErr(t *testing.T, r apitest.Resp, status int, code string) {
	t.Helper()
	r.Expect(status)
	var b struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(r.Body, &b); err != nil || b.Error != code {
		t.Fatalf("error = %q, want %q; body %s", b.Error, code, r.Body)
	}
}

func (f *fx) valid(t *testing.T, access string, want bool) {
	t.Helper()
	_, err := f.svc.VerifyAccessToken(context.Background(), access)
	if (err == nil) != want {
		t.Fatalf("token valid = %v, want %v (%v)", err == nil, want, err)
	}
}

func (f *fx) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.e.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func TestCodeExchange(t *testing.T) {
	f := newFx(t, nil)
	tok := f.issue(t)
	if tok.TokenType != "Bearer" || tok.ExpiresIn != 3600 || tok.Scope != "social:read social:draft" ||
		!strings.HasPrefix(tok.AccessToken, "dsat_") || !strings.HasPrefix(tok.RefreshToken, "dsrt_") {
		t.Fatalf("unexpected token response: %+v", tok)
	}
	g, err := f.svc.VerifyAccessToken(context.Background(), tok.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if g.UserID != f.owner.UserID || g.WorkspaceID != f.owner.WS || g.ClientID != f.client || !g.HasScope("social:draft") || g.HasScope("social:publish") {
		t.Fatalf("unexpected grant: %+v", g)
	}
	// Only digests are stored.
	var n int
	if err := f.e.Pool.QueryRow(context.Background(), "SELECT count(*) FROM oauth_tokens WHERE access_hash = $1 AND refresh_hash = $2",
		security.HashToken(tok.AccessToken), security.HashToken(tok.RefreshToken)).Scan(&n); err != nil || n != 1 {
		t.Fatalf("hashed row count = %d, %v", n, err)
	}
	for _, bad := range []string{"", tok.RefreshToken, "dsat_unknown"} {
		f.valid(t, bad, false)
	}
}

func TestCodeExchangeRejections(t *testing.T) {
	f := newFx(t, nil)
	other := f.register(t, redirectURI).ClientID
	code := f.code(t)
	cases := []struct {
		name, field, value, want string
		status                   int
	}{
		{"wrong verifier", "code_verifier", strings.Repeat("x", 50), "invalid_grant", 400},
		{"short verifier", "code_verifier", "abc", "invalid_grant", 400},
		{"missing verifier", "code_verifier", "", "invalid_request", 400},
		{"redirect mismatch", "redirect_uri", redirectURI + "/", "invalid_grant", 400},
		{"other client", "client_id", other, "invalid_grant", 400},
		{"unknown client", "client_id", "dcr_nope_nope", "invalid_client", 401},
		{"audience mismatch", "resource", "https://evil.example/mcp", "invalid_target", 400},
		{"unknown code", "code", "dsac_nope", "invalid_grant", 400},
		{"client secret", "client_secret", "x", "invalid_client", 401},
		{"grant type", "grant_type", "client_credentials", "unsupported_grant_type", 400},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			form := f.codeForm(code)
			form.Set(c.field, c.value)
			oauthErr(t, f.post("/oauth/token", form), c.status, c.want)
		})
	}
	repeated := f.codeForm(code)
	repeated.Add("client_id", other)
	oauthErr(t, f.post("/oauth/token", repeated), 400, "invalid_request")
	body, _ := json.Marshal(map[string]string{"grant_type": "authorization_code"})
	oauthErr(t, f.e.Raw(http.MethodPost, f.e.URL+"/oauth/token", body, map[string]string{"Content-Type": "application/json"}), 400, "invalid_request")
	// None of the failures consumed the code.
	tokens(t, f.post("/oauth/token", f.codeForm(code)))

	expired := f.code(t)
	f.advance(2 * time.Minute)
	oauthErr(t, f.post("/oauth/token", f.codeForm(expired)), 400, "invalid_grant")
}

func TestCodeReuseRevokesFamily(t *testing.T) {
	f := newFx(t, nil)
	code := f.code(t)
	tok := tokens(t, f.post("/oauth/token", f.codeForm(code)))
	oauthErr(t, f.post("/oauth/token", f.codeForm(code)), 400, "invalid_grant")
	f.valid(t, tok.AccessToken, false)
	oauthErr(t, f.post("/oauth/token", f.refreshForm(tok.RefreshToken)), 400, "invalid_grant")
}

func TestConcurrentCodeRedemption(t *testing.T) {
	f := newFx(t, nil)
	form := f.codeForm(f.code(t))
	statuses := parallel(8, func() int { return f.post("/oauth/token", form).Status })
	if statuses[http.StatusOK] != 1 || statuses[http.StatusBadRequest] != 7 {
		t.Fatalf("statuses = %v", statuses)
	}
}

func parallel(n int, fn func() int) map[int]int {
	var (
		wg  sync.WaitGroup
		mu  sync.Mutex
		out = map[int]int{}
	)
	for range n {
		wg.Go(func() {
			s := fn()
			mu.Lock()
			defer mu.Unlock()
			out[s]++
		})
	}
	wg.Wait()
	return out
}

func TestRefreshRotationAndReuse(t *testing.T) {
	f := newFx(t, nil)
	first := f.issue(t)
	second := tokens(t, f.post("/oauth/token", f.refreshForm(first.RefreshToken)))
	if second.RefreshToken == first.RefreshToken || second.AccessToken == first.AccessToken {
		t.Fatal("tokens must rotate")
	}
	f.valid(t, first.AccessToken, false)
	f.valid(t, second.AccessToken, true)
	third := tokens(t, f.post("/oauth/token", f.refreshForm(second.RefreshToken)))
	// Replaying the oldest token kills every token of the grant.
	oauthErr(t, f.post("/oauth/token", f.refreshForm(first.RefreshToken)), 400, "invalid_grant")
	f.valid(t, third.AccessToken, false)
	oauthErr(t, f.post("/oauth/token", f.refreshForm(third.RefreshToken)), 400, "invalid_grant")
	var n int
	if err := f.e.Pool.QueryRow(context.Background(), "SELECT count(*) FROM audit_logs WHERE action = $1", "oauth.reuse_detected").Scan(&n); err != nil || n != 1 {
		t.Fatalf("reuse audit rows = %d, %v", n, err)
	}
}

func TestConcurrentRefreshLeavesNoSurvivor(t *testing.T) {
	f := newFx(t, nil)
	first := f.issue(t)
	second := tokens(t, f.post("/oauth/token", f.refreshForm(first.RefreshToken)))
	// The legitimate rotation of the current token races replays of the old one.
	var wg sync.WaitGroup
	wg.Go(func() { f.post("/oauth/token", f.refreshForm(second.RefreshToken)) })
	for range 4 {
		wg.Go(func() { f.post("/oauth/token", f.refreshForm(first.RefreshToken)) })
	}
	wg.Wait()
	var live int
	if err := f.e.Pool.QueryRow(context.Background(), "SELECT count(*) FROM oauth_tokens WHERE revoked_at IS NULL").Scan(&live); err != nil || live != 0 {
		t.Fatalf("live rows after reuse = %d, %v", live, err)
	}
}

func TestRefreshRules(t *testing.T) {
	f := newFx(t, nil)
	tok := f.issue(t)
	with := func(k, v string) url.Values {
		form := f.refreshForm(tok.RefreshToken)
		form.Set(k, v)
		return form
	}
	oauthErr(t, f.post("/oauth/token", with("scope", "social:read social:publish")), 400, "invalid_scope")
	oauthErr(t, f.post("/oauth/token", with("client_id", f.register(t, redirectURI).ClientID)), 400, "invalid_grant")
	oauthErr(t, f.post("/oauth/token", with("resource", "https://evil.example/mcp")), 400, "invalid_target")
	narrowed := tokens(t, f.post("/oauth/token", with("scope", "social:read offline_access")))
	if narrowed.Scope != "social:read" {
		t.Fatalf("scope = %q", narrowed.Scope)
	}
	// A dropped scope cannot be taken back.
	form := f.refreshForm(narrowed.RefreshToken)
	form.Set("scope", "social:read social:draft")
	oauthErr(t, f.post("/oauth/token", form), 400, "invalid_scope")
	var consented []string
	if err := f.e.Pool.QueryRow(context.Background(), "SELECT grant_scopes FROM oauth_tokens ORDER BY created_at DESC LIMIT 1").Scan(&consented); err != nil || len(consented) != 2 {
		t.Fatalf("consented scopes = %v, %v", consented, err)
	}
	f.advance(31 * 24 * time.Hour)
	f.valid(t, narrowed.AccessToken, false)
	oauthErr(t, f.post("/oauth/token", f.refreshForm(narrowed.RefreshToken)), 400, "invalid_grant")
}

func TestGrantAccessLimitedToScopes(t *testing.T) {
	f := newFx(t, nil)
	g, err := f.svc.VerifyAccessToken(context.Background(), f.issue(t).AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	// The owner holds every permission; the token holds read + draft only.
	if !g.Access.IsAIAgent || !g.Access.Has("posts.read") || !g.Access.Has("posts.draft") {
		t.Fatalf("access = %v", g.Access.Permissions())
	}
	for _, p := range []string{"posts.publish", "posts.approve", "posts.schedule", "posts.delete", "members.manage"} {
		if g.Access.Has(p) {
			t.Errorf("permission %s must not be reachable", p)
		}
	}
}

func TestCleanupExpired(t *testing.T) {
	f := newFx(t, nil)
	ctx := context.Background()
	count := func() (n int) {
		if err := f.e.Pool.QueryRow(ctx, "SELECT count(*) FROM oauth_tokens").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	cleanup := func() {
		if _, err := f.svc.CleanupExpired(ctx); err != nil {
			t.Fatal(err)
		}
	}
	first := f.issue(t)
	f.advance(20 * 24 * time.Hour)
	tokens(t, f.post("/oauth/token", f.refreshForm(first.RefreshToken)))
	f.advance(45 * 24 * time.Hour) // the rotated row expired 35 days ago, the live one only 15
	cleanup()
	if n := count(); n != 2 {
		t.Fatalf("rows = %d: a family is deleted as a whole", n)
	}
	f.advance(30 * 24 * time.Hour)
	cleanup()
	if n := count(); n != 0 {
		t.Fatalf("rows = %d after retention", n)
	}
}

func TestGrantLifetimeCap(t *testing.T) {
	f := newFx(t, nil)
	tok := f.issue(t)
	for range 7 {
		f.advance(29 * 24 * time.Hour)
		r := f.post("/oauth/token", f.refreshForm(tok.RefreshToken))
		if r.Status != http.StatusOK {
			oauthErr(t, r, 400, "invalid_grant")
			return
		}
		tok = tokens(t, r)
	}
	t.Fatal("sliding refresh outlived the grant lifetime")
}

func TestTokenFollowsSubject(t *testing.T) {
	cases := []struct{ name, sql string }{
		{"membership removed", "DELETE FROM workspace_members WHERE user_id = $1"},
		{"user disabled", "UPDATE users SET status = 'disabled' WHERE id = $1"},
		{"password changed", "UPDATE users SET password_changed_at = now() + interval '1 second' WHERE id = $1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFx(t, nil)
			tok := f.issue(t)
			pending := f.code(t)
			f.valid(t, tok.AccessToken, true)
			f.exec(t, c.sql, f.owner.UserID)
			f.valid(t, tok.AccessToken, false)
			oauthErr(t, f.post("/oauth/token", f.refreshForm(tok.RefreshToken)), 400, "invalid_grant")
			oauthErr(t, f.post("/oauth/token", f.codeForm(pending)), 400, "invalid_grant")
		})
	}
}

func TestConcurrentRefresh(t *testing.T) {
	f := newFx(t, nil)
	form := f.refreshForm(f.issue(t).RefreshToken)
	statuses := parallel(2, func() int { return f.post("/oauth/token", form).Status })
	if statuses[http.StatusOK] != 1 || statuses[http.StatusBadRequest] != 1 {
		t.Fatalf("statuses = %v", statuses)
	}
	// The loser presented a rotated token, so the whole grant is gone.
	var live int
	if err := f.e.Pool.QueryRow(context.Background(), "SELECT count(*) FROM oauth_tokens WHERE revoked_at IS NULL").Scan(&live); err != nil || live != 0 {
		t.Fatalf("live rows = %d, %v", live, err)
	}
}

func TestBulkRevoke(t *testing.T) {
	f := newFx(t, nil)
	ctx := context.Background()
	second := f.e.Workspace(f.owner.UserID, "second")
	inFirst := f.issue(t)
	u := f.decide(t, f.owner.C, second, "social:read", nil)
	inSecond := tokens(t, f.post("/oauth/token", f.codeForm(u.Query().Get("code"))))
	pending := f.code(t)

	if n, err := oauthserver.RevokeForMembership(ctx, f.e.Q(), f.owner.WS, f.owner.UserID, "member_removed"); err != nil || n != 1 {
		t.Fatalf("revoke membership: %d, %v", n, err)
	}
	f.valid(t, inFirst.AccessToken, false)
	f.valid(t, inSecond.AccessToken, true)
	oauthErr(t, f.post("/oauth/token", f.codeForm(pending)), 400, "invalid_grant")

	if n, err := oauthserver.RevokeAllForUser(ctx, f.e.Q(), f.owner.UserID, "password_changed"); err != nil || n != 1 {
		t.Fatalf("revoke all: %d, %v", n, err)
	}
	f.valid(t, inSecond.AccessToken, false)
	oauthErr(t, f.post("/oauth/token", f.refreshForm(inSecond.RefreshToken)), 400, "invalid_grant")
}

func TestAudienceMismatchRejected(t *testing.T) {
	f := newFx(t, nil)
	tok := f.issue(t)
	f.exec(t, "UPDATE oauth_tokens SET resource = 'https://other.example/mcp'")
	f.valid(t, tok.AccessToken, false)
	oauthErr(t, f.post("/oauth/token", f.refreshForm(tok.RefreshToken)), 400, "invalid_target")
}

func TestRevoke(t *testing.T) {
	f := newFx(t, nil)
	for _, pick := range []func(oauthserver.TokenResponse) string{
		func(r oauthserver.TokenResponse) string { return r.AccessToken },
		func(r oauthserver.TokenResponse) string { return r.RefreshToken },
	} {
		tok := f.issue(t)
		// Another client, or no client at all, cannot revoke it and is told so.
		oauthErr(t, f.post("/oauth/revoke", url.Values{"token": {pick(tok)}, "client_id": {"dcr_someone_else"}}), 400, "invalid_grant")
		oauthErr(t, f.post("/oauth/revoke", url.Values{"token": {pick(tok)}}), 400, "invalid_request")
		f.valid(t, tok.AccessToken, true)
		f.post("/oauth/revoke", url.Values{"token": {pick(tok)}, "client_id": {f.client}}).Expect(http.StatusOK)
		f.valid(t, tok.AccessToken, false)
		oauthErr(t, f.post("/oauth/token", f.refreshForm(tok.RefreshToken)), 400, "invalid_grant")
	}
	f.post("/oauth/revoke", url.Values{"token": {"dsat_unknown"}, "client_id": {f.client}}).Expect(http.StatusOK)
	oauthErr(t, f.post("/oauth/revoke", url.Values{}), 400, "invalid_request")
}

func TestConsentScopesAndGrants(t *testing.T) {
	f := newFx(t, nil)
	// A downgraded selection is honoured; nothing high-impact comes from the default.
	u := f.decide(t, f.owner.C, f.owner.WS, "social:read social:draft social:publish", []string{"social:read"})
	if got := tokens(t, f.post("/oauth/token", f.codeForm(u.Query().Get("code")))).Scope; got != "social:read" {
		t.Fatalf("scope = %q", got)
	}
	u = f.decide(t, f.owner.C, f.owner.WS, "social:read social:publish", nil)
	if got := tokens(t, f.post("/oauth/token", f.codeForm(u.Query().Get("code")))).Scope; got != "social:read" {
		t.Fatalf("default scope = %q", got)
	}
	// A viewer cannot grant what their role lacks, and a non-member cannot grant at all.
	viewer := f.e.User("viewer@example.com", "v")
	f.e.Member(f.owner.WS, viewer, apitest.RoleViewer, nil)
	body := f.params("social:read social:publish")
	body["approve"], body["workspace_id"], body["scopes"] = true, f.owner.WS, []string{"social:publish"}
	f.session(t, f.e.As(viewer)).Do(http.MethodPost, "/api/v1/oauth/authorize/decision", body).Expect(http.StatusUnprocessableEntity)
	f.e.As(f.e.User("x@example.com", "x")).Do(http.MethodPost, "/api/v1/oauth/authorize/decision", body).Expect(http.StatusNotFound)
	f.e.AsKey(f.owner.WS, f.owner.UserID, []string{"posts.read"}, false).Do(http.MethodPost, "/api/v1/oauth/authorize/decision", body).Expect(http.StatusForbidden)

	grants := apitest.Data[[]oauthserver.GrantDTO](f.owner.C.Do(http.MethodGet, "/api/v1/oauth/grants", nil).Expect(http.StatusOK))
	if len(grants) != 2 {
		t.Fatalf("grants = %d", len(grants))
	}
	f.e.As(viewer).Do(http.MethodDelete, "/api/v1/oauth/grants/"+grants[0].ID.String(), nil).Expect(http.StatusNotFound)
	f.owner.C.Do(http.MethodDelete, "/api/v1/oauth/grants/"+grants[0].ID.String(), nil).Expect(http.StatusNoContent)
	grants = apitest.Data[[]oauthserver.GrantDTO](f.owner.C.Do(http.MethodGet, "/api/v1/oauth/grants", nil).Expect(http.StatusOK))
	if len(grants) != 1 {
		t.Fatalf("grants after revoke = %d", len(grants))
	}
}

func TestConsentNeedsLiveSession(t *testing.T) {
	f := newFx(t, nil)
	body := f.params("social:read")
	body["approve"], body["workspace_id"] = true, f.owner.WS
	f.exec(t, "UPDATE sessions SET revoked_at = now() WHERE id = $1", f.owner.C.P.SessionID)
	f.owner.C.Do(http.MethodPost, "/api/v1/oauth/authorize/decision", body).ExpectErr(http.StatusUnauthorized, "unauthenticated")
	var n int
	if err := f.e.Pool.QueryRow(context.Background(), "SELECT count(*) FROM oauth_authorization_codes").Scan(&n); err != nil || n != 0 {
		t.Fatalf("codes = %d, %v", n, err)
	}
}

func TestDCRValidation(t *testing.T) {
	f := newFx(t, nil)
	cases := []struct{ name, body, want string }{
		{"http redirect", `{"redirect_uris":["http://evil.example/cb"]}`, "invalid_redirect_uri"},
		{"fragment", `{"redirect_uris":["https://a.example/cb#x"]}`, "invalid_redirect_uri"},
		{"custom scheme", `{"redirect_uris":["javascript:alert(1)"]}`, "invalid_redirect_uri"},
		{"none", `{"redirect_uris":[]}`, "invalid_redirect_uri"},
		{"confidential", `{"redirect_uris":["https://a.example/cb"],"token_endpoint_auth_method":"client_secret_basic"}`, "invalid_client_metadata"},
		{"grant", `{"redirect_uris":["https://a.example/cb"],"grant_types":["client_credentials"]}`, "invalid_client_metadata"},
		{"not json", `x`, "invalid_client_metadata"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			oauthErr(t, f.e.Raw(http.MethodPost, f.e.URL+"/oauth/register", []byte(c.body), nil), 400, c.want)
		})
	}
	f.register(t, "http://127.0.0.1:8976/cb", "http://localhost/cb")
}

func (f *fx) authorizeURL(clientID, redirect string) string {
	q := url.Values{"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {redirect}, "code_challenge": {challenge(verifier)},
		"code_challenge_method": {"S256"}, "scope": {"social:read"}, "state": {"s"}}
	return "/api/v1/oauth/authorize?" + q.Encode()
}

func TestCIMD(t *testing.T) {
	const id = "https://client.example/oauth/metadata.json"
	stub := &stubFetcher{docs: map[string]string{
		id:                                     `{"client_id":"` + id + `","client_name":"CIMD App","redirect_uris":["` + redirectURI + `"]}`,
		"https://client.example/mismatch.json": `{"client_id":"https://other.example/x","redirect_uris":["` + redirectURI + `"]}`,
	}}
	f := newFx(t, stub)
	data := apitest.Data[oauthserver.ConsentData](f.owner.C.Do(http.MethodGet, f.authorizeURL(id, redirectURI), nil).Expect(http.StatusOK))
	if data.Client.ClientName != "CIMD App" || data.Client.CreatedVia != "cimd" {
		t.Fatalf("client = %+v", data.Client)
	}
	f.owner.C.Do(http.MethodGet, f.authorizeURL(id, redirectURI), nil).Expect(http.StatusOK)
	if stub.calls != 1 {
		t.Fatalf("metadata fetched %d times, want cached", stub.calls)
	}
	f.owner.C.Do(http.MethodGet, f.authorizeURL(id, "https://attacker.example/cb"), nil).ExpectErr(http.StatusBadRequest, "invalid_request")
	f.owner.C.Do(http.MethodGet, f.authorizeURL("https://client.example/mismatch.json", redirectURI), nil).ExpectErr(http.StatusBadRequest, "invalid_client")
}

func TestCIMDPrivateAddressBlocked(t *testing.T) {
	f := newFx(t, safehttp.New(safehttp.Options{}))
	f.owner.C.Do(http.MethodGet, f.authorizeURL("https://127.0.0.1:9/client.json", redirectURI), nil).ExpectErr(http.StatusBadRequest, "invalid_client")
}

// Anyone can register a client, so registrations nobody approved must not pile up, and approved ones must stay even
// after their tokens are gone.
func TestCleanupDeletesNeverUsedClients(t *testing.T) {
	f := newFx(t, nil)
	ctx := context.Background()
	f.issue(t) // approves the fixture's client
	if _, err := f.e.Pool.Exec(ctx, "INSERT INTO oauth_clients (client_id, redirect_uris, created_via) VALUES ('dcr_never_used_1', '{https://c.example/cb}', 'dcr')"); err != nil {
		t.Fatal(err)
	}
	count := func(where string) (n int) {
		if err := f.e.Pool.QueryRow(ctx, "SELECT count(*) FROM oauth_clients WHERE "+where).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	used := count("used_at IS NOT NULL")
	for _, wait := range []time.Duration{29 * 24 * time.Hour, 200 * 24 * time.Hour} {
		f.advance(wait)
		for range 2 { // codes and tokens go first, then the client
			if _, err := f.svc.CleanupExpired(ctx); err != nil {
				t.Fatal(err)
			}
		}
		if wait < 30*24*time.Hour && count("client_id = 'dcr_never_used_1'") != 1 {
			t.Fatal("a young registration was deleted")
		}
	}
	if count("client_id = 'dcr_never_used_1'") != 0 || used == 0 || count("used_at IS NOT NULL") != used {
		t.Fatalf("never used left, or used clients deleted (%d used before)", used)
	}
}
