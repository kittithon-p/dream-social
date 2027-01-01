package mcpserver_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/auth"
	"github.com/kittithon-p/dream-social/internal/config"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/socialaccounts"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace"
)

// Every session-only action refuses both non-session principal kinds; API keys keep the errors they always had.
func TestSessionOnlyActionsRefuseNonSessionPrincipals(t *testing.T) {
	var (
		current *identity.Principal
		h       http.Handler
		account string
	)
	env := apitest.New(t, func(*apitest.Env, apitest.Mounts) {})
	owner := env.NewOwner("owner@example.com", nil)
	acct, err := env.Q().CreateSocialAccount(t.Context(), store.CreateSocialAccountParams{WorkspaceID: owner.WS, BrandID: owner.BrandA, Provider: "mock",
		ExternalAccountID: "1", DisplayName: "Mock", PublishMode: "validate_only", CapabilityFlags: []byte("{}")})
	if err != nil {
		t.Fatal(err)
	}
	account = acct.ID.String()

	wsSvc := &workspace.Service{Pool: env.Pool, Keys: env.Keys, AppURL: env.URL}
	accounts := socialaccounts.New(env.Pool, env.Keys, nil, nil, env.URL, false)
	wsSvc.Extra = accounts.Routes
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(identity.WithPrincipal(req.Context(), current)))
		})
	})
	wsSvc.Routes(r)
	accounts.CallbackRoutes(r)
	(&auth.Service{Pool: env.Pool, Cfg: &config.Config{}, Keys: env.Keys, Limiter: ratelimit.NewMemory(), Log: slog.New(slog.DiscardHandler)}).PublicRoutes(r)
	r.With(auth.RequireSessionUser).Get("/session-user", func(http.ResponseWriter, *http.Request) {})
	h = r

	call := func(method, path, body string) (int, string) {
		req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		b, _ := io.ReadAll(rec.Body)
		return rec.Code, string(b)
	}
	ws := "/workspaces/" + owner.WS.String()
	cases := []struct {
		method, path, body string
		status             int
		code               string
	}{
		{http.MethodGet, "/session-user", "", 403, "session_required"},
		{http.MethodPost, "/workspaces", `{"name":"x"}`, 403, "session_required"},
		{http.MethodGet, ws + "/members", "", 403, "session_required"},
		{http.MethodPost, ws + "/api-keys", `{"name":"x"}`, 403, "session_required"},
		{http.MethodGet, ws + "/social-accounts/connect/mock/start", "", 403, "session_required"},
		{http.MethodPatch, ws + "/social-accounts/" + account, `{"publish_mode":"live","confirm_live":true}`, 403, "session_required"},
		{http.MethodGet, "/social-accounts/callback/mock", "", 401, "unauthenticated"},
	}
	mcp := &identity.Principal{Kind: identity.KindMCP, UserID: owner.UserID, MCPClientID: "client", IsAIAgent: true}
	key := &identity.Principal{Kind: identity.KindAPIKey, UserID: owner.UserID, APIKeyWorkspaceID: owner.WS, APIKeyName: "k",
		APIKeyScopes: []string{"members.read", "api_keys.manage", "social_accounts.manage", "social_accounts.read"}}
	for _, p := range []*identity.Principal{mcp, key} {
		current = p
		for _, c := range cases {
			status, body := call(c.method, c.path, c.body)
			if status != c.status || !strings.Contains(body, c.code) {
				t.Errorf("%s: %s %s = %d %s, want %d %s", p.Kind, c.method, c.path, status, body, c.status, c.code)
			}
		}
	}
	// Accepting an invitation counts as "already signed in" only for a session: others must present the password.
	invited := env.User("invited@example.com", "i")
	password := "hash"
	if _, err := env.Pool.Exec(t.Context(), "UPDATE users SET password_hash = $1 WHERE id = $2", password, invited); err != nil {
		t.Fatal(err)
	}
	role, err := env.Q().GetSystemRoleByKey(t.Context(), apitest.RoleViewer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.Q().CreateInvitation(t.Context(), store.CreateInvitationParams{WorkspaceID: owner.WS, Email: "invited@example.com", RoleID: role.ID,
		AllBrands: true, BrandIds: []uuid.UUID{}, TokenHash: security.HashToken("invite-token"), InvitedBy: &owner.UserID,
		ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []*identity.Principal{{Kind: identity.KindMCP, UserID: invited}, {Kind: identity.KindAPIKey, UserID: invited}} {
		current = p
		if status, body := call(http.MethodPost, "/invitations/accept", `{"token":"invite-token"}`); status != 401 || !strings.Contains(body, "sign_in_required") {
			t.Errorf("%s accept = %d %s", p.Kind, status, body)
		}
	}
	// MCP principals cannot use the REST workspace routes at all.
	current = mcp
	for _, path := range []string{"/workspaces", ws + "/brands"} {
		if status, body := call(http.MethodGet, path, ""); status != 403 {
			t.Errorf("GET %s = %d %s", path, status, body)
		}
	}
}
