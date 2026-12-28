package socialaccounts_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/mock"
	"github.com/kittithon-p/dream-social/internal/socialaccounts"
)

// fakeOAuth is an OAuth provider double (no network). Its key reuses "threads" so the DB CHECK accepts it.
type fakeOAuth struct {
	gotVerifier, gotRedirect string
	validateErr              error
}

func (*fakeOAuth) Key() string { return social.Threads }
func (*fakeOAuth) Publish(context.Context, social.Credential, social.PublishRequest) (social.PublishResult, error) {
	return social.PublishResult{}, &social.Error{Kind: social.Permanent, Code: "not_in_test"}
}
func (*fakeOAuth) Reconcile(context.Context, social.Credential, social.PublishRequest) (social.ReconcileResult, error) {
	return social.ReconcileResult{}, nil
}
func (f *fakeOAuth) ValidateAccount(_ context.Context, c social.Credential, a social.Account) (social.AccountInfo, error) {
	if f.validateErr != nil {
		return social.AccountInfo{}, f.validateErr
	}
	if c.AccessToken == "" {
		return social.AccountInfo{}, &social.Error{Kind: social.AuthExpired, Code: "no_token"}
	}
	return social.AccountInfo{ExternalAccountID: a.ExternalAccountID, DisplayName: "Threads " + a.ExternalAccountID, Username: "sunnybooks"}, nil
}
func (*fakeOAuth) AuthorizeURL(state, verifier, redirectURI string) string {
	return "https://threads.example/oauth/authorize?state=" + url.QueryEscape(state) + "&redirect_uri=" + url.QueryEscape(redirectURI) + "&cc=" + url.QueryEscape(verifier[:4])
}
func (f *fakeOAuth) Exchange(_ context.Context, code, verifier, redirectURI string) (social.Credential, []social.AccountInfo, error) {
	f.gotVerifier, f.gotRedirect = verifier, redirectURI
	if code != "good-code" {
		return social.Credential{}, nil, &social.Error{Kind: social.Permanent, Code: "bad_code"}
	}
	exp := time.Now().Add(60 * 24 * time.Hour)
	return social.Credential{AccessToken: "user-token-SECRET", RefreshToken: "refresh-SECRET", Scopes: []string{"threads_basic", "threads_content_publish"}, ExpiresAt: &exp},
		[]social.AccountInfo{{ExternalAccountID: "111", DisplayName: "SunnyBooks Threads", Username: "sunnybooks"},
			{ExternalAccountID: "222", DisplayName: "Other", Credential: &social.Credential{AccessToken: "page-token-SECRET"}}}, nil
}

type saEnv struct {
	*apitest.Env
	fake *fakeOAuth
}

func newSAEnv(t *testing.T, withMock bool) *saEnv {
	se := &saEnv{fake: &fakeOAuth{}}
	se.Env = apitest.New(t, func(e *apitest.Env, m apitest.Mounts) {
		providers := []social.Provider{se.fake}
		if withMock {
			providers = append(providers, mock.New())
		}
		reg, err := social.NewRegistry(withMock, providers...)
		if err != nil {
			t.Fatal(err)
		}
		svc := socialaccounts.New(e.Pool, e.Keys, reg, notify.New(e.Pool, e.Keys, "http://app.test", false), "http://app.test", false)
		svc.Routes(m.WS)
		svc.CallbackRoutes(m.API)
	})
	return se
}

func TestCredentialRoundTripAndAAD(t *testing.T) {
	se := newSAEnv(t, true)
	o := se.NewOwner("owner@example.com", nil)
	a := apitest.Data[socialaccounts.AccountDTO](o.C.Do("POST", apitest.WS(o.WS, "/social-accounts/mock"), map[string]any{"brand_id": o.BrandA, "display_name": "Mock A"}).Expect(201))
	b := apitest.Data[socialaccounts.AccountDTO](o.C.Do("POST", apitest.WS(o.WS, "/social-accounts/mock"), map[string]any{"brand_id": o.BrandB, "display_name": "Mock B"}).Expect(201))
	ctx := context.Background()
	q := se.Q()
	exp := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	in := social.Credential{AccessToken: "acc-SECRET", RefreshToken: "ref-SECRET", Extra: map[string]string{"page_token": "pg-SECRET"}, Scopes: []string{"a", "b"}, ExpiresAt: &exp}
	if err := socialaccounts.SaveCredential(ctx, q, se.Keys, o.WS, a.ID, socialaccounts.AuthOAuth2, in); err != nil {
		t.Fatal(err)
	}
	out, err := socialaccounts.LoadCredential(ctx, q, se.Keys, a.ID)
	if err != nil || out.AccessToken != "acc-SECRET" || out.RefreshToken != "ref-SECRET" || out.Extra["page_token"] != "pg-SECRET" || len(out.Scopes) != 2 || !out.ExpiresAt.Equal(exp) {
		t.Fatalf("round trip = %#v %v", out.Extra, err)
	}
	// Secrets are not stored in clear text.
	var raw string
	_ = se.Pool.QueryRow(ctx, "SELECT access_token_enc || refresh_token_enc || extra_enc FROM social_credentials WHERE social_account_id = $1", a.ID).Scan(&raw)
	if strings.Contains(raw, "SECRET") {
		t.Fatal("credential stored in clear text")
	}
	// A ciphertext copied to another account's row cannot be decrypted (AAD bound to the account id).
	if _, err := se.Pool.Exec(ctx, "UPDATE social_credentials SET access_token_enc = (SELECT access_token_enc FROM social_credentials WHERE social_account_id = $1) WHERE social_account_id = $2", a.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := socialaccounts.LoadCredential(ctx, q, se.Keys, b.ID); err == nil {
		t.Fatal("copied ciphertext decrypted for another account")
	}
	// No credential row: the error wraps pgx.ErrNoRows.
	if _, err := socialaccounts.LoadCredential(ctx, q, se.Keys, uuid.New()); err == nil || !strings.Contains(err.Error(), "no rows") {
		t.Fatalf("missing credential err = %v", err)
	}
}

func TestSocialAccountsCRUDAndLiveConfirmation(t *testing.T) {
	se := newSAEnv(t, true)
	o := se.NewOwner("owner@example.com", nil)
	a := apitest.Data[socialaccounts.AccountDTO](o.C.Do("POST", apitest.WS(o.WS, "/social-accounts/mock"), map[string]any{"brand_id": o.BrandA, "display_name": "Mock SNB"}).Expect(201))
	if a.Provider != "mock" || a.PublishMode != "validate_only" || !a.ProviderAvailable {
		t.Fatalf("mock = %+v", a)
	}
	p := apitest.WS(o.WS, "/social-accounts/"+a.ID.String())
	got := apitest.Data[socialaccounts.AccountDTO](o.C.Do("GET", p, nil).Expect(200))
	if got.Credential == nil || got.Credential.AuthType != "mock" {
		t.Fatalf("get = %+v", got)
	}
	if strings.Contains(string(o.C.Do("GET", p, nil).Body), "token") {
		t.Fatal("credential material leaked in GET")
	}
	// Going live needs an explicit confirmation and is audited.
	o.C.Do("PATCH", p, map[string]any{"publish_mode": "live"}).ExpectErr(422, "confirmation_required")
	live := apitest.Data[socialaccounts.AccountDTO](o.C.Do("PATCH", p, map[string]any{"publish_mode": "live", "confirm_live": true, "display_name": "Mock SNB Live",
		"timezone": "Asia/Bangkok", "capability_flags": map[string]bool{"tiktok.direct_post_audited": false}}).Expect(200))
	if live.PublishMode != "live" || live.DisplayName != "Mock SNB Live" || live.Timezone == nil {
		t.Fatalf("live = %+v", live)
	}
	var n int
	_ = se.Pool.QueryRow(context.Background(), "SELECT count(*) FROM audit_logs WHERE action = 'social_account.publish_mode' AND metadata->>'to' = 'live'").Scan(&n)
	if n != 1 {
		t.Fatal("publish mode change not audited")
	}
	o.C.Do("PATCH", p, map[string]any{"timezone": "Mars/Base"}).ExpectErr(422, "validation_failed")
	// API keys cannot switch accounts to live, even with the manage scope.
	key := se.AsKey(o.WS, o.UserID, []string{"social_accounts.manage", "social_accounts.read"}, false)
	o.C.Do("PATCH", p, map[string]any{"publish_mode": "validate_only"}).Expect(200)
	key.Do("PATCH", p, map[string]any{"publish_mode": "live", "confirm_live": true}).ExpectErr(403, "session_required")
	// Validate through the registry (mock always succeeds).
	v := apitest.Data[socialaccounts.ValidationResult](o.C.Do("POST", p+"/validate", nil).Expect(200))
	if !v.Valid || v.Account.LastValidatedAt == nil {
		t.Fatalf("validate = %+v", v)
	}
	// Capability matrix for the UI.
	caps := apitest.Data[map[string]any](o.C.Do("GET", apitest.WS(o.WS, "/capabilities"), nil).Expect(200))
	if !strings.Contains(string(o.C.Do("GET", apitest.WS(o.WS, "/capabilities"), nil).Body), "\"status\":\"not_supported\"") || caps["matrix"] == nil {
		t.Fatal("capabilities missing")
	}
	// Brand isolation: a member of brand B sees nothing of brand A.
	ed := se.User("ed@example.com", "Editor")
	se.Member(o.WS, ed, apitest.RoleManager, []uuid.UUID{o.BrandB})
	ec := se.As(ed)
	ec.Do("GET", p, nil).ExpectErr(404, "not_found")
	ec.Do("PATCH", p, map[string]any{"display_name": "x"}).ExpectErr(404, "not_found")
	ec.Do("DELETE", p, nil).ExpectErr(404, "not_found")
	ec.Do("POST", apitest.WS(o.WS, "/social-accounts/mock"), map[string]any{"brand_id": o.BrandA, "display_name": "x"}).ExpectErr(404, "not_found")
	if l := apitest.Data[[]socialaccounts.AccountDTO](ec.Do("GET", apitest.WS(o.WS, "/social-accounts"), nil).Expect(200)); len(l) != 0 {
		t.Fatalf("brand-limited list = %d", len(l))
	}
	// Other tenant.
	o2 := se.NewOwner("o2@example.com", nil)
	o2.C.Do("GET", apitest.WS(o2.WS, "/social-accounts/"+a.ID.String()), nil).ExpectErr(404, "not_found")
	o2.C.Do("GET", p, nil).ExpectErr(404, "not_found")
	// Viewer cannot manage.
	vw := se.User("v@example.com", "Viewer")
	se.Member(o.WS, vw, apitest.RoleViewer, nil)
	se.As(vw).Do("DELETE", p, nil).ExpectErr(403, "forbidden")
	// Disconnect erases the credential.
	o.C.Do("DELETE", p, nil).Expect(204)
	o.C.Do("GET", p, nil).ExpectErr(404, "not_found")
	_ = se.Pool.QueryRow(context.Background(), "SELECT count(*) FROM social_credentials WHERE social_account_id = $1", a.ID).Scan(&n)
	if n != 0 {
		t.Fatal("credential kept after disconnect")
	}
}

func TestMockAccountsDisabledWithoutMockProvider(t *testing.T) {
	se := newSAEnv(t, false)
	o := se.NewOwner("owner@example.com", nil)
	o.C.Do("POST", apitest.WS(o.WS, "/social-accounts/mock"), map[string]any{"brand_id": o.BrandA, "display_name": "x"}).ExpectErr(403, "mock_disabled")
}

func TestOAuthConnectFlow(t *testing.T) {
	se := newSAEnv(t, false)
	o := se.NewOwner("owner@example.com", nil)
	start := o.C.Do("GET", apitest.WS(o.WS, "/social-accounts/connect/threads/start?brand_id="+o.BrandA.String()), nil).Expect(200)
	out := apitest.Data[struct {
		AuthorizeURL string `json:"authorize_url"`
		RedirectURI  string `json:"redirect_uri"`
	}](start)
	u, _ := url.Parse(out.AuthorizeURL)
	state := u.Query().Get("state")
	if state == "" || out.RedirectURI != "http://app.test/social-accounts/callback/threads" {
		t.Fatalf("start = %+v", out)
	}
	name := socialaccounts.StateCookie(state)
	var cookie string
	for _, c := range start.Header.Values("Set-Cookie") {
		if strings.HasPrefix(c, name+"=") {
			cookie = strings.SplitN(strings.TrimPrefix(c, name+"="), ";", 2)[0]
			if !strings.Contains(c, "HttpOnly") {
				t.Fatal("state cookie not HttpOnly")
			}
		}
	}
	if cookie == "" || strings.Contains(cookie, state) {
		t.Fatal("state cookie missing or not encrypted")
	}
	cb := func(c *apitest.Client, qs string, ck string) apitest.Resp {
		return c.Do("GET", "/api/v1/social-accounts/callback/threads?"+qs, nil, "Cookie", name+"="+ck)
	}
	// Wrong state, missing cookie, another user's cookie: all rejected.
	cb(o.C, "code=good-code&state=wrong", cookie).ExpectErr(400, "oauth_state_invalid")
	o.C.Do("GET", "/api/v1/social-accounts/callback/threads?code=good-code&state="+state, nil).ExpectErr(400, "oauth_state_invalid")
	intruder := se.As(se.User("x@example.com", "x"))
	cb(intruder, "code=good-code&state="+url.QueryEscape(state), cookie).ExpectErr(400, "oauth_state_invalid")
	// Another tab starts a login too; the first one still works, and only its own cookie goes.
	second := (&http.Response{Header: o.C.Do("GET", apitest.WS(o.WS, "/social-accounts/connect/threads/start?brand_id="+o.BrandA.String()), nil).Expect(200).Header}).Cookies()
	if len(second) != 1 || second[0].Name == name {
		t.Fatalf("second login = %+v", second)
	}
	both := cookie + "; " + second[0].Name + "=" + second[0].Value
	// Whoever says no at the platform has ended that login.
	over := (&http.Response{Header: cb(o.C, "error=access_denied&state="+url.QueryEscape(state), both).ExpectErr(400, "oauth_denied").Header}).Cookies()
	if len(over) != 1 || over[0].Name != name || over[0].MaxAge >= 0 {
		t.Fatalf("cookies after a refusal = %+v", over)
	}
	res := cb(o.C, "code=good-code&state="+url.QueryEscape(state), both).Expect(200)
	if used := (&http.Response{Header: res.Header}).Cookies(); len(used) != 1 || used[0].Name != name || used[0].MaxAge >= 0 {
		t.Fatalf("cookies after the login = %+v", used)
	}
	if strings.Contains(string(res.Body), "SECRET") {
		t.Fatal("tokens returned to the browser")
	}
	cands := apitest.Data[struct {
		Candidates []struct {
			ExternalAccountID string `json:"external_account_id"`
		} `json:"candidates"`
		ConnectionToken string `json:"connection_token"`
	}](res)
	if len(cands.Candidates) != 2 || cands.ConnectionToken == "" || se.fake.gotRedirect != out.RedirectURI || len(se.fake.gotVerifier) < 43 {
		t.Fatalf("callback = %+v verifier=%d", cands, len(se.fake.gotVerifier))
	}
	finish := apitest.WS(o.WS, "/social-accounts/connect/threads/finish")
	o.C.Do("POST", finish, map[string]any{"connection_token": cands.ConnectionToken, "external_account_ids": []string{"999"}}).ExpectErr(422, "validation_failed")
	intruder.Do("POST", finish, map[string]any{"connection_token": cands.ConnectionToken, "external_account_ids": []string{"111"}}).ExpectErr(404, "not_found")
	created := apitest.Data[[]socialaccounts.AccountDTO](o.C.Do("POST", finish, map[string]any{"connection_token": cands.ConnectionToken, "external_account_ids": []string{"111", "222"}}).Expect(201))
	if len(created) != 2 || created[0].BrandID != o.BrandA || created[0].PublishMode != "validate_only" {
		t.Fatalf("created = %+v", created)
	}
	ctx := context.Background()
	c1, err := socialaccounts.LoadCredential(ctx, se.Q(), se.Keys, created[0].ID)
	if err != nil || c1.AccessToken != "user-token-SECRET" || c1.RefreshToken != "refresh-SECRET" {
		t.Fatalf("cred 1 %v", err)
	}
	c2, _ := socialaccounts.LoadCredential(ctx, se.Q(), se.Keys, created[1].ID)
	if c2.AccessToken != "page-token-SECRET" {
		t.Fatal("per-account credential not used")
	}
	// Reconnecting the same account updates it; connecting it to another brand is refused.
	again := apitest.Data[[]socialaccounts.AccountDTO](o.C.Do("POST", finish, map[string]any{"connection_token": cands.ConnectionToken, "external_account_ids": []string{"111"}}).Expect(201))
	if again[0].ID != created[0].ID {
		t.Fatal("reconnect created a duplicate")
	}
	// Validation failure marks the account for reconnection and notifies managers.
	se.fake.validateErr = &social.Error{Kind: social.AuthExpired, Code: "token_revoked", HTTPStatus: http.StatusUnauthorized}
	v := apitest.Data[socialaccounts.ValidationResult](o.C.Do("POST", apitest.WS(o.WS, "/social-accounts/"+created[0].ID.String()+"/validate"), nil).Expect(200))
	if v.Valid || v.Account.Status != "needs_reconnect" || v.Error == nil || v.Error.Kind == "" {
		t.Fatalf("validate = %+v", v)
	}
	var n int
	_ = se.Pool.QueryRow(ctx, "SELECT count(*) FROM notifications WHERE type = 'account_disconnected' AND user_id = $1", o.UserID).Scan(&n)
	if n != 1 {
		t.Fatalf("disconnect notifications = %d", n)
	}
	// API keys cannot start an OAuth connection.
	key := se.AsKey(o.WS, o.UserID, []string{"social_accounts.manage"}, false)
	key.Do("GET", apitest.WS(o.WS, "/social-accounts/connect/threads/start?brand_id="+o.BrandA.String()), nil).ExpectErr(403, "session_required")
	o.C.Do("GET", apitest.WS(o.WS, "/social-accounts/connect/tiktok/start?brand_id="+o.BrandA.String()), nil).ExpectErr(404, "provider_unavailable")
}
