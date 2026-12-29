package socialaccounts_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/lineoa"
	"github.com/kittithon-p/dream-social/internal/social/mastodon"
	"github.com/kittithon-p/dream-social/internal/social/pinterest"
	pt "github.com/kittithon-p/dream-social/internal/social/providertest"
	"github.com/kittithon-p/dream-social/internal/social/tiktok"
	"github.com/kittithon-p/dream-social/internal/socialaccounts"
	"github.com/kittithon-p/dream-social/internal/store"
)

const (
	lineSecret  = "line-channel-SECRET"
	appPassword = "bsky-app-password-SECRET"
	clientSec   = "masto-client-SECRET"
)

// The Bluesky and Mastodon adapters only reach public https hosts, so doubles stand in for them here.
type fakeBluesky struct{ fakeOAuth }

func (*fakeBluesky) Key() string { return social.Bluesky }
func (*fakeBluesky) Connect(_ context.Context, server, handle, password string) (social.Credential, social.AccountInfo, error) {
	if password != appPassword {
		return social.Credential{}, social.AccountInfo{}, &social.Error{Kind: social.AuthExpired, Code: "AuthenticationRequired", Message: "platform said " + password}
	}
	cred := social.Credential{AccessToken: "bsky-access-SECRET", RefreshToken: "bsky-refresh-SECRET"}
	return cred, social.AccountInfo{ExternalAccountID: "did:plc:abc", Username: handle, DisplayName: handle, InstanceURL: server}, nil
}

type fakeMastodon struct{}

func (fakeMastodon) Key() string { return social.Mastodon }
func (fakeMastodon) Publish(context.Context, social.Credential, social.PublishRequest) (social.PublishResult, error) {
	return social.PublishResult{}, nil
}
func (fakeMastodon) Reconcile(context.Context, social.Credential, social.PublishRequest) (social.ReconcileResult, error) {
	return social.ReconcileResult{}, nil
}
func (fakeMastodon) ValidateAccount(context.Context, social.Credential, social.Account) (social.AccountInfo, error) {
	return social.AccountInfo{}, nil
}
func (fakeMastodon) RegisterApp(_ context.Context, instance, _ string) (mastodon.App, error) {
	if instance != "mastodon.example" {
		return mastodon.App{}, &social.Error{Kind: social.Permanent, Code: "instance_url_invalid"}
	}
	return mastodon.App{Instance: "https://mastodon.example", ClientID: "cid", ClientSecret: clientSec, Scopes: "profile"}, nil
}
func (fakeMastodon) AuthorizeURLFor(app mastodon.App, state, _, _ string) (string, error) {
	return app.Instance + "/oauth/authorize?state=" + url.QueryEscape(state), nil
}
func (fakeMastodon) ExchangeFor(_ context.Context, app mastodon.App, code, _, _ string) (social.Credential, social.AccountInfo, error) {
	if app.ClientSecret != clientSec || code != "good-code" {
		return social.Credential{}, social.AccountInfo{}, &social.Error{Kind: social.Permanent, Code: "bad_code"}
	}
	cred := social.Credential{AccessToken: "masto-token-SECRET", Extra: map[string]string{mastodon.ExtraAccountID: "7"}}
	info := social.AccountInfo{ExternalAccountID: "a@mastodon.example", Username: "a@mastodon.example", DisplayName: "A", InstanceURL: app.Instance}
	c := cred
	info.Credential = &c
	return cred, info, nil
}

func newConnectEnv(t *testing.T) (*apitest.Env, *pt.Server) {
	stub := pt.New(t)
	env := apitest.New(t, func(e *apitest.Env, m apitest.Mounts) {
		reg, err := social.NewRegistry(false, lineoa.New(lineoa.Config{BaseURL: stub.URL}, stub.Client),
			pinterest.New(pinterest.Config{BaseURL: stub.URL}, stub.Client), tiktok.New(tiktok.Config{BaseURL: stub.URL}, stub.Client), &fakeBluesky{}, fakeMastodon{})
		if err != nil {
			t.Fatal(err)
		}
		svc := socialaccounts.New(e.Pool, e.Keys, reg, notify.New(e.Pool, e.Keys, "http://app.test", false), "http://app.test", false)
		svc.Routes(m.WS)
		svc.CallbackRoutes(m.API)
	})
	return env, stub
}

// noSecrets checks a response and everything audited for leaked secrets.
func noSecrets(t *testing.T, env *apitest.Env, res apitest.Resp) {
	t.Helper()
	var audit string
	if err := env.Pool.QueryRow(context.Background(), "SELECT coalesce(string_agg(row_to_json(a)::text, ' '), '') FROM audit_logs a").Scan(&audit); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{string(res.Body), audit} {
		if strings.Contains(text, "SECRET") {
			t.Fatalf("secret leaked: %s", text)
		}
	}
}

func TestConnectLINEAndBluesky(t *testing.T) {
	env, stub := newConnectEnv(t)
	o := env.NewOwner("owner@example.com", nil)
	stub.On("POST", "/oauth2/v3/token", pt.Reply(200, map[string]any{"access_token": "line-token-SECRET", "expires_in": 900}))
	stub.On("GET", "/v2/bot/info", pt.Reply(200, map[string]any{"userId": "U1", "displayName": "Green4Living"}))
	path := apitest.WS(o.WS, "/social-accounts/connect/")

	body := map[string]any{"brand_id": o.BrandA, "channel_id": "123", "channel_secret": lineSecret}
	res := o.C.Do("POST", path+"line_oa", body, "Idempotency-Key", "connect-line-1").Expect(201)
	line := apitest.Data[socialaccounts.AccountDTO](res)
	if line.Provider != social.LineOA || line.ExternalAccountID != "U1" || line.PublishMode != "validate_only" {
		t.Fatalf("line = %+v", line)
	}
	noSecrets(t, env, res)
	cred, err := socialaccounts.LoadCredential(context.Background(), env.Q(), env.Keys, line.ID)
	if err != nil || cred.Extra[lineoa.ExtraChannelSecret] != lineSecret {
		t.Fatalf("credential not stored: %v", err)
	}

	bsky := map[string]any{"brand_id": o.BrandA, "handle": "green4living.bsky.social", "app_password": "wrong-SECRET"}
	bad := o.C.Do("POST", path+"bluesky", bsky)
	bad.ExpectErr(422, "connect_failed")
	noSecrets(t, env, bad)
	bsky["app_password"] = appPassword
	res = o.C.Do("POST", path+"bluesky", bsky).Expect(201)
	noSecrets(t, env, res)
	var authType string
	_ = env.Pool.QueryRow(context.Background(), "SELECT auth_type FROM social_credentials WHERE social_account_id = $1", apitest.Data[socialaccounts.AccountDTO](res).ID).Scan(&authType)
	if authType != socialaccounts.AuthAppPassword {
		t.Fatalf("auth type = %q", authType)
	}

	// Validation, unsupported platforms, brand access and who may connect.
	o.C.Do("POST", path+"line_oa", map[string]any{"brand_id": o.BrandA}).ExpectErr(422, "validation_failed")
	o.C.Do("POST", path+"pinterest", body).ExpectErr(422, "manual_connect_not_supported")
	o.C.Do("POST", path+"mastodon", body).ExpectErr(422, "manual_connect_not_supported")
	archived := env.Brand(o.WS, "Archived", nil)
	if _, err := env.Pool.Exec(context.Background(), "UPDATE brands SET status = 'archived' WHERE id = $1", archived); err != nil {
		t.Fatal(err)
	}
	o.C.Do("POST", path+"line_oa", map[string]any{"brand_id": archived, "channel_id": "123", "channel_secret": lineSecret}).ExpectErr(409, "brand_inactive")
	o.C.Do("POST", path+"mastodon/start", map[string]any{"brand_id": archived, "instance": "mastodon.example"}).ExpectErr(409, "brand_inactive")
	other := env.NewOwner("other@example.com", nil)
	o.C.Do("POST", path+"line_oa", map[string]any{"brand_id": other.BrandA, "channel_id": "1", "channel_secret": "x"}).ExpectErr(404, "not_found")
	key := env.AsKey(o.WS, o.UserID, []string{"social_accounts.read", "social_accounts.manage"}, false)
	if r := key.Do("POST", path+"line_oa", body); r.Status != http.StatusForbidden {
		t.Fatalf("api key: %d", r.Status)
	}
	mcp := env.As(o.UserID)
	mcp.P.Kind = identity.KindMCP
	if r := mcp.Do("POST", path+"line_oa", body); r.Status != http.StatusForbidden {
		t.Fatalf("mcp: %d", r.Status)
	}
}

func TestConnectMastodonThroughStateCookie(t *testing.T) {
	env, _ := newConnectEnv(t)
	o := env.NewOwner("owner@example.com", nil)
	start := apitest.WS(o.WS, "/social-accounts/connect/mastodon/start")
	o.C.Do("POST", start, map[string]any{"brand_id": o.BrandA, "instance": "127.0.0.1"}).ExpectErr(422, "connect_failed")
	o.C.Do("POST", apitest.WS(o.WS, "/social-accounts/connect/bluesky/start"), map[string]any{"brand_id": o.BrandA, "instance": "x.example"}).
		ExpectErr(422, "instance_connect_not_supported")

	res := o.C.Do("POST", start, map[string]any{"brand_id": o.BrandA, "instance": "mastodon.example"}).Expect(200)
	noSecrets(t, env, res)
	authorize, _ := url.Parse(apitest.Data[map[string]any](res)["authorize_url"].(string))
	cookie := (&http.Response{Header: res.Header}).Cookies()
	if len(cookie) != 1 || !cookie[0].HttpOnly || strings.Contains(cookie[0].Value, "SECRET") {
		t.Fatalf("state cookie = %+v", cookie)
	}
	cb := o.C.Do("GET", "/api/v1/social-accounts/callback/mastodon?code=good-code&state="+url.QueryEscape(authorize.Query().Get("state")), nil,
		"Cookie", cookie[0].Name+"="+cookie[0].Value).Expect(200)
	noSecrets(t, env, cb)
	var data struct {
		Token string `json:"connection_token"`
	}
	raw, _ := json.Marshal(apitest.Data[map[string]any](cb))
	_ = json.Unmarshal(raw, &data)
	fin := o.C.Do("POST", apitest.WS(o.WS, "/social-accounts/connect/mastodon/finish"),
		map[string]any{"connection_token": data.Token, "external_account_ids": []string{"a@mastodon.example"}}).Expect(201)
	noSecrets(t, env, fin)
	acct := apitest.Data[[]socialaccounts.AccountDTO](fin)[0]
	cred, err := socialaccounts.LoadCredential(context.Background(), env.Q(), env.Keys, acct.ID)
	if err != nil || cred.Extra[mastodon.ExtraAccountID] != "7" || acct.InstanceURL == nil || *acct.InstanceURL != "https://mastodon.example" {
		t.Fatalf("account = %+v err = %v", acct, err)
	}
}

func TestPinterestBoards(t *testing.T) {
	env, stub := newConnectEnv(t)
	o := env.NewOwner("owner@example.com", nil)
	ctx := context.Background()
	a, err := env.Q().CreateSocialAccount(ctx, store.CreateSocialAccountParams{WorkspaceID: o.WS, BrandID: o.BrandA, Provider: social.Pinterest,
		ExternalAccountID: "u1", DisplayName: "P", PublishMode: "validate_only", CapabilityFlags: []byte("{}")})
	if err != nil {
		t.Fatal(err)
	}
	path := apitest.WS(o.WS, "/social-accounts/"+a.ID.String()+"/pinterest-boards")
	o.C.Do("GET", path, nil).ExpectErr(422, "credential_missing")
	if err := socialaccounts.SaveCredential(ctx, env.Q(), env.Keys, o.WS, a.ID, socialaccounts.AuthOAuth2, social.Credential{AccessToken: "pin-token-SECRET"}); err != nil {
		t.Fatal(err)
	}
	stub.On("GET", "/v5/boards", pt.Seq(pt.Reply(200, map[string]any{"items": []any{map[string]any{"id": "b1", "name": "Health"}}}),
		pt.Reply(401, map[string]any{"message": "bad pin-token-SECRET"})))
	res := o.C.Do("GET", path, nil).Expect(200)
	if b := apitest.Data[[]pinterest.Board](res); len(b) != 1 || b[0].ID != "b1" {
		t.Fatalf("boards = %+v", b)
	}
	denied := o.C.Do("GET", path, nil)
	denied.ExpectErr(422, "boards_unavailable")
	if reason := refusal(t, denied); reason != "reconnect" {
		t.Fatalf("a revoked login is answered with %q", reason)
	}
	noSecrets(t, env, denied)
	other := env.NewOwner("other@example.com", nil)
	if r := other.C.Do("GET", path, nil); r.Status != http.StatusForbidden && r.Status != http.StatusNotFound {
		t.Fatalf("another workspace: %d", r.Status)
	}
}

func TestExpiredTokensAreRenewedBeforeUse(t *testing.T) {
	env, stub := newConnectEnv(t)
	o := env.NewOwner("owner@example.com", nil)
	ctx := context.Background()
	a, err := env.Q().CreateSocialAccount(ctx, store.CreateSocialAccountParams{WorkspaceID: o.WS, BrandID: o.BrandA, Provider: social.Pinterest,
		ExternalAccountID: "u1", DisplayName: "P", PublishMode: "validate_only", CapabilityFlags: []byte("{}")})
	if err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	expired := social.Credential{AccessToken: "old-SECRET", RefreshToken: "refresh-SECRET", ExpiresAt: &past}
	if err := socialaccounts.SaveCredential(ctx, env.Q(), env.Keys, o.WS, a.ID, socialaccounts.AuthOAuth2, expired); err != nil {
		t.Fatal(err)
	}
	stub.On("POST", "/v5/oauth/token", pt.Seq(pt.Reply(200, map[string]any{"access_token": "new-SECRET", "expires_in": 2592000}),
		pt.Reply(400, map[string]any{"error": "invalid_grant"})))
	stub.On("GET", "/v5/boards", pt.Reply(200, map[string]any{"items": []any{}}))
	base := apitest.WS(o.WS, "/social-accounts/"+a.ID.String())
	o.C.Do("GET", base+"/pinterest-boards", nil).Expect(200)
	if got := stub.Last("GET", "/v5/boards").Header.Get("Authorization"); got != "Bearer new-SECRET" {
		t.Fatalf("boards used %q", got)
	}

	// A refused renewal is the validation result and flags the account; the platform is not asked with a dead token.
	if err := socialaccounts.SaveCredential(ctx, env.Q(), env.Keys, o.WS, a.ID, socialaccounts.AuthOAuth2, expired); err != nil {
		t.Fatal(err)
	}
	res := o.C.Do("POST", base+"/validate", nil).Expect(200)
	noSecrets(t, env, res)
	v := apitest.Data[socialaccounts.ValidationResult](res)
	if v.Valid || v.Account.Status != "needs_reconnect" || stub.Count("GET", "/v5/user_account") != 0 {
		t.Fatalf("validate = %+v", v)
	}
}

// refusal is the reason an error names in its parameters.
func refusal(t *testing.T, r apitest.Resp) string {
	t.Helper()
	var body struct {
		Error struct {
			Params struct {
				Reason string `json:"reason"`
			} `json:"params"`
		} `json:"error"`
	}
	if err := json.Unmarshal(r.Body, &body); err != nil {
		t.Fatal(err)
	}
	return body.Error.Params.Reason
}

func TestTikTokCreator(t *testing.T) {
	env, stub := newConnectEnv(t)
	o := env.NewOwner("owner@example.com", nil)
	ctx := context.Background()
	account := func(provider, id, flags string) string {
		t.Helper()
		a, err := env.Q().CreateSocialAccount(ctx, store.CreateSocialAccountParams{WorkspaceID: o.WS, BrandID: o.BrandA, Provider: provider,
			ExternalAccountID: id, DisplayName: id, PublishMode: "validate_only", CapabilityFlags: []byte(flags)})
		if err != nil {
			t.Fatal(err)
		}
		if err := socialaccounts.SaveCredential(ctx, env.Q(), env.Keys, o.WS, a.ID, socialaccounts.AuthOAuth2, social.Credential{AccessToken: "tt-token-SECRET"}); err != nil {
			t.Fatal(err)
		}
		return apitest.WS(o.WS, "/social-accounts/"+a.ID.String()+"/tiktok-creator")
	}
	o.C.Do("GET", account(social.Pinterest, "p1", "{}"), nil).ExpectErr(422, "not_tiktok")
	const query = "/v2/post/publish/creator_info/query/"
	stub.On("POST", query, pt.Seq(
		pt.Reply(200, map[string]any{"data": map[string]any{"creator_nickname": "Cafe", "creator_username": "cafe", "privacy_level_options": []string{"PUBLIC_TO_EVERYONE", "SELF_ONLY"},
			"comment_disabled": false, "duet_disabled": true, "stitch_disabled": false, "max_video_post_duration_sec": 300}, "error": map[string]any{"code": "ok"}}),
		pt.Reply(200, map[string]any{"data": map[string]any{}, "error": map[string]any{"code": "ok"}}),
		pt.Reply(200, map[string]any{"error": map[string]any{"code": "spam_risk_too_many_posts", "message": "bad tt-token-SECRET"}}),
		pt.Reply(401, map[string]any{"error": map[string]any{"code": "access_token_invalid", "message": "bad tt-token-SECRET"}})))
	reviewed := account(social.TikTok, "t1", `{"tiktok.direct_post_audited": true}`)
	got := apitest.Data[socialaccounts.TikTokCreator](o.C.Do("GET", reviewed, nil).Expect(200))
	want := socialaccounts.TikTokCreator{Nickname: "Cafe", Username: "cafe", Reviewed: true, PrivacyLevels: []string{"PUBLIC_TO_EVERYONE", "SELF_ONLY"}, DuetDisabled: true, MaxVideoSeconds: 300}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("creator = %+v", got)
	}
	if got := apitest.Data[socialaccounts.TikTokCreator](o.C.Do("GET", account(social.TikTok, "t2", "{}"), nil).Expect(200)); got.Reviewed || got.PrivacyLevels == nil {
		t.Fatalf("without a review: %+v", got)
	}
	denied := o.C.Do("GET", reviewed, nil)
	denied.ExpectErr(422, "creator_unavailable")
	noSecrets(t, env, denied)
	if reason := refusal(t, denied); reason == "reconnect" {
		t.Fatal("a new connection does not help against too many posts")
	}
	expired := o.C.Do("GET", reviewed, nil)
	expired.ExpectErr(422, "creator_unavailable")
	noSecrets(t, env, expired)
	if reason := refusal(t, expired); reason != "reconnect" {
		t.Fatalf("an expired login is answered with %q", reason)
	}
}
