package socialaccounts_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/platformapps"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
	"github.com/kittithon-p/dream-social/internal/socialaccounts"
	"github.com/kittithon-p/dream-social/internal/store"
)

// pages is an adapter built for one app: the code says which login it was, the tokens say which app.
type pages struct {
	fakeMastodon
	app, provider string
}

func (p pages) Key() string { return p.provider }
func (p pages) AuthorizeURL(state, _, _ string) string {
	return "https://fb.invalid/oauth?client_id=" + p.app + "&state=" + url.QueryEscape(state)
}
func (p pages) Exchange(_ context.Context, code, _, _ string) (social.Credential, []social.AccountInfo, error) {
	if reason, ok := strings.CutPrefix(code, "fail."); ok {
		return social.Credential{}, nil, adapterkit.Permanent(reason, "business_management", nil)
	}
	if code == "empty" {
		return social.Credential{AccessToken: "user"}, nil, nil
	}
	var out []social.AccountInfo
	for _, id := range strings.Split(code, "-") {
		// The same name under other ids: "1", "901" and "801" are all called page1.
		out = append(out, social.AccountInfo{ExternalAccountID: id, DisplayName: "Page " + id[len(id)-1:], Username: "page" + id[len(id)-1:],
			Credential: &social.Credential{AccessToken: "token-" + id + "-of-" + p.app}})
	}
	return social.Credential{AccessToken: "user-of-" + p.app}, out, nil
}

type appConnect struct {
	*apitest.Env
	resolver *platformapps.Resolver
}

func newAppConnect(t *testing.T) *appConnect {
	out := &appConnect{}
	out.Env = apitest.New(t, func(e *apitest.Env, m apitest.Mounts) {
		reg, err := social.NewRegistry(false)
		if err != nil {
			t.Fatal(err)
		}
		out.resolver = platformapps.New(reg, e.Keys, "http://app.test")
		out.resolver.Build = func(cfgs map[string]adapterkit.Config, _ *http.Client) []social.Provider {
			for key, cfg := range cfgs {
				return []social.Provider{pages{app: cfg.ClientID, provider: key}}
			}
			return nil
		}
		svc := socialaccounts.New(e.Pool, e.Keys, reg, nil, "http://app.test", false)
		svc.Apps = out.resolver
		svc.Routes(m.WS)
		svc.CallbackRoutes(m.API)
	})
	return out
}

func (e *appConnect) app(ws uuid.UUID, client string) { e.appOf("meta", ws, client) }

func (e *appConnect) appOf(family string, ws uuid.UUID, client string) {
	e.T.Helper()
	ctx := context.Background()
	id := uuid.Must(uuid.NewV7())
	enc, err := e.Keys.Encrypt([]byte("secret"), platformapps.SecretAAD(id))
	if err != nil {
		e.T.Fatal(err)
	}
	if _, err := e.Pool.Exec(ctx, "UPDATE platform_apps SET retired_at = now() WHERE workspace_id = $1 AND family = $2 AND retired_at IS NULL", ws, family); err != nil {
		e.T.Fatal(err)
	}
	if _, err := e.Q().InsertPlatformApp(ctx, store.InsertPlatformAppParams{ID: id, WorkspaceID: &ws, Family: family, ClientID: client, SecretEnc: &enc}); err != nil {
		e.T.Fatal(err)
	}
}

type pending struct {
	Token      string `json:"connection_token"`
	Candidates []struct {
		ExternalAccountID string     `json:"external_account_id"`
		Connected         bool       `json:"already_connected"`
		ConnectedBrand    *uuid.UUID `json:"connected_brand_id"`
		SameAs            *struct {
			AccountID uuid.UUID `json:"account_id"`
		} `json:"possibly_same_as"`
	} `json:"candidates"`
}

// login runs a connection up to the list of accounts; between is called after the start, before the platform answers.
func (e *appConnect) login(o apitest.Owner, code string, between func()) (pending, string) {
	e.T.Helper()
	return e.loginTo(social.Facebook, o, code, between)
}

func (e *appConnect) loginTo(provider string, o apitest.Owner, code string, between func()) (pending, string) {
	e.T.Helper()
	res, choice, client := e.answer(provider, o, code, between)
	if choice != "log_out_first" {
		e.T.Fatal("login choice", choice)
	}
	return apitest.Data[pending](res.Expect(200)), client
}

// answer runs a connection up to our answer to the platform's redirect.
func (e *appConnect) answer(provider string, o apitest.Owner, code string, between func()) (apitest.Resp, string, string) {
	e.T.Helper()
	start := o.C.Do("GET", apitest.WS(o.WS, "/social-accounts/connect/"+provider+"/start?brand_id="+o.BrandA.String()), nil).Expect(200)
	out := apitest.Data[struct {
		URL    string `json:"authorize_url"`
		Choice string `json:"login_choice"`
	}](start)
	u, _ := url.Parse(out.URL)
	name := socialaccounts.StateCookie(u.Query().Get("state"))
	var cookie string
	for _, c := range start.Header.Values("Set-Cookie") {
		if v, ok := strings.CutPrefix(c, name+"="); ok {
			cookie = strings.SplitN(v, ";", 2)[0]
		}
	}
	if between != nil {
		between()
	}
	res := o.C.Do("GET", "/api/v1/social-accounts/callback/"+provider+"?code="+code+"&state="+url.QueryEscape(u.Query().Get("state")), nil, "Cookie", name+"="+cookie)
	return res, out.Choice, u.Query().Get("client_id")
}

// Somebody whose sign-in worked but gave no account has to read why, not "nothing selected".
func TestASignInWithoutAccountsSaysWhy(t *testing.T) {
	e := newAppConnect(t)
	o := e.NewOwner("owner@example.com", nil)
	e.app(o.WS, "app1")
	for code, want := range map[string]string{"fail.no_pages": "no_pages", "fail.no_pages_role": "no_pages_role", "fail.no_instagram": "no_instagram",
		"fail.no_pages_permission": "no_pages_permission", "fail.something_else": "oauth_exchange_failed", "empty": "no_accounts_found"} {
		res, _, _ := e.answer(social.Facebook, o, code, nil)
		res.ExpectErr(422, want)
		if want == "no_pages_permission" && !strings.Contains(string(res.Body), "business_management") {
			t.Fatal("the missing permission is not named", string(res.Body))
		}
	}
}

// used is the app and token publishing and refreshing would use for an account.
func (e *appConnect) used(account uuid.UUID) string {
	e.T.Helper()
	res, err := publishing.NewTokenRefresher(e.Pool, publishing.KeyringCredentials{Keys: e.Keys}, e.resolver, 0).Fresh(context.Background(), account, 0, nil)
	if err != nil || res.NoApp != nil {
		e.T.Fatal(err, res.NoApp)
	}
	return res.Provider.(pages).app + " " + res.Credential.AccessToken
}

func TestTwoLoginsFivePagesInTheirOwnBrandsAndApps(t *testing.T) {
	e := newAppConnect(t)
	o := e.NewOwner("owner@example.com", nil)
	finish := apitest.WS(o.WS, "/social-accounts/connect/facebook/finish")
	e.app(o.WS, "app-one")

	// The app is replaced while the person is at the platform: this connection stays with the one it started with.
	first, client := e.login(o, "1-2-3", func() { e.app(o.WS, "app-two") })
	if client != "app-one" || len(first.Candidates) != 3 {
		t.Fatal(client, first)
	}
	item := func(id string, brand uuid.UUID) map[string]any {
		return map[string]any{"external_account_id": id, "brand_id": brand}
	}
	// One brand that is not there saves nothing.
	o.C.Do("POST", finish, map[string]any{"connection_token": first.Token, "accounts": []any{item("1", o.BrandA), item("2", uuid.New())}}).ExpectErr(404, "not_found")
	a := apitest.Data[[]socialaccounts.AccountDTO](o.C.Do("POST", finish, map[string]any{"connection_token": first.Token,
		"accounts": []any{item("1", o.BrandA), item("2", o.BrandB), item("3", o.BrandA)}}).Expect(201))

	second, client := e.login(o, "4-5", nil)
	if client != "app-two" {
		t.Fatal(client)
	}
	b := apitest.Data[[]socialaccounts.AccountDTO](o.C.Do("POST", finish, map[string]any{"connection_token": second.Token,
		"accounts": []any{item("4", o.BrandB), item("5", o.BrandA)}}).Expect(201))
	all := append(a, b...)
	if len(all) != 5 || all[1].BrandID != o.BrandB || all[3].BrandID != o.BrandB {
		t.Fatalf("%+v", all)
	}
	for i, x := range all {
		app := "app-one"
		if i >= 3 {
			app = "app-two"
		}
		if got := e.used(x.ID); got != app+" token-"+x.ExternalAccountID+"-of-"+app {
			t.Fatal(got)
		}
		if x.App == nil || x.App.Source != "workspace" || !x.ProviderAvailable {
			t.Fatalf("%+v", x.App)
		}
	}
	listed := apitest.Data[[]socialaccounts.AccountDTO](o.C.Do("GET", apitest.WS(o.WS, "/social-accounts"), nil).Expect(200))
	retired := 0
	for _, x := range listed {
		if x.App.Retired {
			retired++
		}
	}
	if retired != 3 {
		t.Fatal("retired", retired)
	}

	// Another workspace sees none of it, and its connections do not use this app.
	other := e.NewOwner("other@example.com", nil)
	other.C.Do("GET", apitest.WS(other.WS, "/social-accounts/connect/facebook/start?brand_id="+other.BrandA.String()), nil).ExpectErr(404, "provider_unavailable")
	other.C.Do("POST", apitest.WS(other.WS, "/social-accounts/connect/facebook/finish"), map[string]any{"connection_token": first.Token, "external_account_ids": []string{"1"}}).ExpectErr(400, "oauth_state_invalid")

	// A page has one id for every app: the same name under another id is another page, and nothing is asked.
	third, _ := e.login(o, "901", nil)
	if c := third.Candidates[0]; c.Connected || c.SameAs != nil {
		t.Fatalf("%+v", c)
	}
	replace := func(id string, account uuid.UUID) map[string]any {
		return map[string]any{"external_account_id": id, "brand_id": o.BrandA, "replaces_account_id": account}
	}
	o.C.Do("POST", finish, map[string]any{"connection_token": third.Token, "accounts": []any{replace("901", all[0].ID)}}).ExpectErr(422, "validation_failed")
	more := apitest.Data[[]socialaccounts.AccountDTO](o.C.Do("POST", finish, map[string]any{"connection_token": third.Token, "external_account_ids": []string{"901"}}).Expect(201))
	if more[0].ID == all[0].ID {
		t.Fatal("two pages became one account")
	}

	// Keys removed for good between start and finish: nothing is saved.
	fourth, _ := e.login(o, "7", nil)
	if _, err := e.Pool.Exec(context.Background(), "UPDATE platform_apps SET secret_enc = NULL, retired_at = COALESCE(retired_at, now())"); err != nil {
		t.Fatal(err)
	}
	o.C.Do("POST", finish, map[string]any{"connection_token": fourth.Token, "external_account_ids": []string{"7"}}).ExpectErr(404, "provider_unavailable")
}

// TikTok gives each app its own id for one profile: the person is asked, and never guessed for.
func TestTheSameProfileUnderAnotherAppIsAsked(t *testing.T) {
	e := newAppConnect(t)
	o := e.NewOwner("owner@example.com", nil)
	finish := apitest.WS(o.WS, "/social-accounts/connect/tiktok/finish")
	e.appOf("tiktok", o.WS, "app-one")
	first, _ := e.loginTo(social.TikTok, o, "1", nil)
	a := apitest.Data[[]socialaccounts.AccountDTO](o.C.Do("POST", finish, map[string]any{"connection_token": first.Token, "external_account_ids": []string{"1"}}).Expect(201))[0]
	replace := func(token string, ids ...string) map[string]any {
		var items []any
		for _, id := range ids {
			items = append(items, map[string]any{"external_account_id": id, "replaces_account_id": a.ID})
		}
		return map[string]any{"connection_token": token, "accounts": items}
	}
	// Under the same app another id is another profile.
	same, _ := e.loginTo(social.TikTok, o, "901", nil)
	if same.Candidates[0].SameAs != nil {
		t.Fatal("asked although the app is the same")
	}
	o.C.Do("POST", finish, replace(same.Token, "901")).ExpectErr(422, "validation_failed")

	e.appOf("tiktok", o.WS, "app-two")
	if _, err := e.Pool.Exec(context.Background(), "UPDATE social_accounts SET publish_mode = 'live' WHERE id = $1", a.ID); err != nil {
		t.Fatal(err)
	}
	next, _ := e.loginTo(social.TikTok, o, "901-801", nil)
	if c := next.Candidates[0]; c.SameAs == nil || c.SameAs.AccountID != a.ID {
		t.Fatalf("%+v", c)
	}
	o.C.Do("POST", finish, map[string]any{"connection_token": next.Token, "external_account_ids": []string{"901"}}).ExpectErr(409, "account_maybe_same")
	o.C.Do("POST", finish, replace(next.Token, "901", "801")).ExpectErr(422, "validation_failed")
	got := apitest.Data[[]socialaccounts.AccountDTO](o.C.Do("POST", finish, replace(next.Token, "901")).Expect(201))[0]
	if got.ID != a.ID || got.ExternalAccountID != "901" || got.PublishMode != "validate_only" {
		t.Fatalf("%+v", got)
	}
}
