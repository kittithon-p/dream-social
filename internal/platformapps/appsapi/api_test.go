package appsapi_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/platformapps"
	"github.com/kittithon-p/dream-social/internal/platformapps/appsapi"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/providers"
	"github.com/kittithon-p/dream-social/internal/store"
)

const secret = "s3cret-value-never-shown"

type env struct {
	*apitest.Env
	o    apitest.Owner
	meta *int // answer of the stub Meta
}

func newEnv(t *testing.T, workspaceApps bool) *env {
	status := http.StatusOK
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if status == http.StatusOK {
			_, _ = w.Write([]byte(`{"access_token":"app|token"}`))
			return
		}
		_, _ = w.Write([]byte(`{"error":{"message":"Error validating client secret.","type":"OAuthException","code":1}}`))
	}))
	t.Cleanup(stub.Close)
	e := &env{meta: &status}
	e.Env = apitest.New(t, func(a *apitest.Env, m apitest.Mounts) {
		reg, err := social.NewRegistry(false)
		if err != nil {
			t.Fatal(err)
		}
		r := platformapps.New(reg, a.Keys, "https://app.test")
		r.Build, r.InstallationOnly = providers.All, !workspaceApps
		api := &appsapi.API{Pool: a.Pool, Apps: r, Limiter: ratelimit.NewMemory(), Environment: map[string]string{"X_CLIENT_ID": "envClient1", "X_CLIENT_SECRET": "env-secret"}, WorkspaceApps: workspaceApps, AppURL: "https://app.test", GraphURL: stub.URL}
		api.WorkspaceRoutes(m.WS)
		api.AdminRoutes(m.API)
	})
	e.o = e.NewOwner("owner@example.com", nil)
	return e
}

func (e *env) url(path string) string { return apitest.WS(e.o.WS, "/platform-apps"+path) }

func (e *env) family(list appsapi.List, family string) appsapi.Entry {
	for _, a := range list.Apps {
		if a.Family == family {
			return a
		}
	}
	e.T.Fatal("no family " + family)
	return appsapi.Entry{}
}

func TestEnterReplaceAndRemoveAnApp(t *testing.T) {
	e := newEnv(t, true)
	ctx := context.Background()
	var logs strings.Builder
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	first := e.o.C.Do("PUT", e.url("/meta"), map[string]any{"client_id": "111111", "client_secret": secret, "version": "v27.0"}).Expect(200)
	saved := apitest.Data[appsapi.Saved](first)
	if !saved.Checked || saved.App.ClientID != "111111" || saved.App.SecretSavedAt == nil {
		t.Fatalf("%+v", saved)
	}
	listed := e.o.C.Do("GET", e.url(""), nil).Expect(200)
	entry := e.family(apitest.Data[appsapi.List](listed), "meta")
	if entry.Effective != "workspace" || entry.Own == nil || len(entry.RedirectURIs) != 2 {
		t.Fatalf("%+v", entry)
	}

	// Bad values never reach the database or Meta.
	for _, bad := range []map[string]any{
		{"client_id": "111111", "version": "v27.0/../x"},
		{"client_id": "11/11", "client_secret": "x"},
		{"client_id": "222222"}, // a new client id needs its secret
	} {
		e.o.C.Do("PUT", e.url("/meta"), bad).ExpectErr(422, "validation_failed")
	}
	*e.meta = http.StatusBadRequest
	e.o.C.Do("PUT", e.url("/meta"), map[string]any{"client_id": "222222", "client_secret": secret}).ExpectErr(422, "app_check_failed")
	*e.meta = http.StatusInternalServerError
	unchecked := apitest.Data[appsapi.Saved](e.o.C.Do("PUT", e.url("/meta"), map[string]any{"client_id": "222222", "client_secret": secret}).Expect(200))
	if unchecked.Checked || unchecked.Reason != "unreachable" {
		t.Fatalf("%+v", unchecked)
	}
	// The first client id comes back to its own row.
	*e.meta = http.StatusOK
	e.o.C.Do("PUT", e.url("/meta"), map[string]any{"client_id": "111111", "client_secret": secret}).Expect(200)
	var rows int
	if err := e.Pool.QueryRow(ctx, "SELECT count(*) FROM platform_apps WHERE client_id = '111111'").Scan(&rows); err != nil || rows != 1 {
		t.Fatal(rows, err)
	}

	removed := e.o.C.Do("DELETE", e.url("/meta"), nil).Expect(200)
	if got := apitest.Data[appsapi.Removed](removed); got.AccountsNeedReconnect != 0 {
		t.Fatalf("%+v", got)
	}
	if entry := e.family(apitest.Data[appsapi.List](e.o.C.Do("GET", e.url(""), nil)), "meta"); entry.Own != nil || entry.Effective != "none" {
		t.Fatalf("%+v", entry)
	}

	// The secret is in no answer, log, audit entry or idempotency record, and it is encrypted in its row.
	for _, body := range []string{string(first.Body), string(listed.Body), string(removed.Body), logs.String()} {
		if strings.Contains(body, secret) {
			t.Fatalf("the secret leaked: %s", body)
		}
	}
	var found int
	err := e.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM audit_logs WHERE metadata::text LIKE '%' || $1 || '%')
		+ (SELECT count(*) FROM platform_apps WHERE secret_enc LIKE '%' || $1 || '%')`, secret).Scan(&found)
	if err != nil || found != 0 {
		t.Fatal(found, err)
	}
}

func TestRemovingTheKeysFlagsTheAccountsAtOnce(t *testing.T) {
	e := newEnv(t, true)
	ctx := context.Background()
	e.o.C.Do("PUT", e.url("/x"), map[string]any{"client_id": "abcDEF123", "client_secret": secret}).Expect(200)
	acct, err := e.Q().CreateSocialAccount(ctx, store.CreateSocialAccountParams{WorkspaceID: e.o.WS, BrandID: e.o.BrandA, Provider: "x",
		ExternalAccountID: "1", DisplayName: "X", PublishMode: "validate_only", CapabilityFlags: []byte("{}")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Pool.Exec(ctx, "INSERT INTO social_credentials (workspace_id, social_account_id, auth_type, platform_app_id) SELECT $1, $2, 'oauth2', id FROM platform_apps", e.o.WS, acct.ID); err != nil {
		t.Fatal(err)
	}
	// Removing without the keys leaves the account working.
	got := apitest.Data[appsapi.Removed](e.o.C.Do("DELETE", e.url("/x"), nil).Expect(200))
	if got.AccountsOnOld != 1 || got.AccountsNeedReconnect != 0 {
		t.Fatalf("%+v", got)
	}
	if entry := e.family(apitest.Data[appsapi.List](e.o.C.Do("GET", e.url(""), nil)), "x"); entry.AccountsOnRetired != 1 {
		t.Fatalf("%+v", entry)
	}
	got = apitest.Data[appsapi.Removed](e.o.C.Do("DELETE", e.url("/x?remove_keys=true"), nil).Expect(200))
	if got.AccountsNeedReconnect != 1 {
		t.Fatalf("%+v", got)
	}
	status := func() (s string) {
		if err := e.Pool.QueryRow(ctx, "SELECT status FROM social_accounts WHERE id = $1", acct.ID).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if status() != "needs_reconnect" {
		t.Fatal(status())
	}
	// Entering the keys again brings it back.
	e.o.C.Do("PUT", e.url("/x"), map[string]any{"client_id": "abcDEF123", "client_secret": secret}).Expect(200)
	if status() != "active" {
		t.Fatal(status())
	}
}

func TestWhoMayEnterApps(t *testing.T) {
	e := newEnv(t, true)
	body := map[string]any{"client_id": "abcDEF123", "client_secret": secret}
	// An API key with every scope, an AI agent and an editor get nothing.
	for _, c := range []*apitest.Client{
		e.AsKey(e.o.WS, e.o.UserID, []string{"social_accounts.manage", "settings.manage", "social_accounts.read"}, false),
		e.AsKey(e.o.WS, e.o.UserID, []string{"social_accounts.manage", "settings.manage"}, true),
	} {
		c.Do("GET", e.url(""), nil).Expect(403)
		c.Do("PUT", e.url("/x"), body).Expect(403)
		c.Do("DELETE", e.url("/x"), nil).Expect(403)
	}
	editor := e.User("editor@example.com", "Editor")
	e.Member(e.o.WS, editor, "editor", nil)
	e.As(editor).Do("PUT", e.url("/x"), body).Expect(403)
	// The installation's apps belong to the person who runs it, not to a workspace owner.
	e.o.C.Do("PUT", "/api/v1/admin/platform-apps/x", body).Expect(403)

	// Another workspace neither sees nor changes this one's app.
	e.o.C.Do("PUT", e.url("/x"), body).Expect(200)
	other := e.NewOwner("other@example.com", nil)
	if entry := e.family(apitest.Data[appsapi.List](other.C.Do("GET", apitest.WS(other.WS, "/platform-apps"), nil)), "x"); entry.Own != nil || entry.Effective != "none" {
		t.Fatalf("%+v", entry)
	}
	other.C.Do("DELETE", apitest.WS(other.WS, "/platform-apps/x"), nil).Expect(404)
	other.C.Do("GET", e.url(""), nil).Expect(404)

	off := newEnv(t, false)
	off.o.C.Do("PUT", off.url("/x"), body).ExpectErr(403, "workspace_apps_off")
	if got := apitest.Data[appsapi.List](off.o.C.Do("GET", off.url(""), nil).Expect(200)); got.CanEdit || got.WorkspaceAppsAllowed {
		t.Fatalf("%+v", got)
	}
}

// An account of the environment moves to the installation's row only when both halves of the pair were typed, and a
// disconnected YouTube account never turns derived numbers on.
func TestAdoptingNeedsTheEnvironmentsSecretAndApprovalIsNotAssumed(t *testing.T) {
	e := newEnv(t, true)
	ctx := context.Background()
	operator := e.AsOperator(e.o.UserID)
	account := func(provider string) store.SocialAccount {
		a, err := e.Q().CreateSocialAccount(ctx, store.CreateSocialAccountParams{WorkspaceID: e.o.WS, BrandID: e.o.BrandA, Provider: provider,
			ExternalAccountID: provider + "1", DisplayName: provider, PublishMode: "validate_only", CapabilityFlags: []byte("{}")})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	acct := account("x")
	if _, err := e.Pool.Exec(ctx, "INSERT INTO social_credentials (workspace_id, social_account_id, auth_type) VALUES ($1, $2, 'oauth2')", e.o.WS, acct.ID); err != nil {
		t.Fatal(err)
	}
	adopted := func() (ok bool) {
		if err := e.Pool.QueryRow(ctx, "SELECT platform_app_id IS NOT NULL FROM social_credentials WHERE social_account_id = $1", acct.ID).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	put := func(secret string) appsapi.Saved {
		return apitest.Data[appsapi.Saved](operator.Do("PUT", "/api/v1/admin/platform-apps/x", map[string]any{"client_id": "envClient1", "client_secret": secret}).Expect(200))
	}
	if got := put("env-secreT"); !got.EnvironmentSecretDiffers || adopted() {
		t.Fatalf("a mistyped secret reached a working account: %+v", got)
	}
	if got := put("env-secret"); got.EnvironmentSecretDiffers || !adopted() {
		t.Fatalf("%+v", got)
	}

	youtube := account("youtube")
	if _, err := e.Pool.Exec(ctx, "UPDATE social_accounts SET deleted_at = now() WHERE id = $1", youtube.ID); err != nil {
		t.Fatal(err)
	}
	n, err := e.Q().CountYouTubeWithoutApproval(ctx, store.CountYouTubeWithoutApprovalParams{WorkspaceID: e.o.WS})
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
}
