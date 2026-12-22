package socialaccounts

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/mastodon"
	"github.com/kittithon-p/dream-social/internal/store"
)

// OAuth connect flow (stateless, no table needed):
//
//  1. GET  /workspaces/{ws}/social-accounts/connect/{provider}/start?brand_id=  → {authorize_url}; sets the HttpOnly
//     cookie ds_oauth_state = Encrypt({state, PKCE verifier, ws, brand, user, exp}, AAD "oauth_state:<user>").
//  2. The provider redirects the browser to APP_URL/social-accounts/callback/{provider}?code&state (web page), which
//     calls GET /api/v1/social-accounts/callback/{provider}?code&state. The API checks state against the cookie
//     (constant time, same user, not expired), exchanges the code and returns the account candidates plus a
//     connection_token = Encrypt({credential, candidates, ws, brand, user, exp}, AAD "oauth_pending:<user>").
//     Tokens never reach the browser in clear text, and the blob is useless to anyone but this user for 15 minutes.
//  3. POST /workspaces/{ws}/social-accounts/connect/{provider}/finish {connection_token, external_account_ids}
//     creates (or reconnects) the chosen accounts and stores their credentials encrypted per account.

// StateCookie holds the encrypted OAuth state.
const StateCookie = "ds_oauth_state"

const connectTTL = 15 * time.Minute

type oauthState struct {
	State       string    `json:"s"`
	Verifier    string    `json:"v"`
	Provider    string    `json:"p"`
	WorkspaceID uuid.UUID `json:"w"`
	BrandID     uuid.UUID `json:"b"`
	UserID      uuid.UUID `json:"u"`
	Exp         int64     `json:"e"`
	// App is set for Mastodon, whose OAuth client is registered per server.
	App *instanceApp `json:"m,omitempty"`
}

type pendingConnection struct {
	Provider    string               `json:"p"`
	WorkspaceID uuid.UUID            `json:"w"`
	BrandID     uuid.UUID            `json:"b"`
	UserID      uuid.UUID            `json:"u"`
	Exp         int64                `json:"e"`
	Credential  storedCredential     `json:"c"`
	Accounts    []social.AccountInfo `json:"a"`
}

// storedCredential mirrors social.Credential with JSON tags (the type itself has no tags and redacts String()).
type storedCredential struct {
	AccessToken      string            `json:"at,omitempty"`
	RefreshToken     string            `json:"rt,omitempty"`
	Extra            map[string]string `json:"x,omitempty"`
	Scopes           []string          `json:"sc,omitempty"`
	ExpiresAt        *time.Time        `json:"ea,omitempty"`
	RefreshExpiresAt *time.Time        `json:"rea,omitempty"`
}

func fromCredential(c social.Credential) storedCredential {
	return storedCredential{AccessToken: c.AccessToken, RefreshToken: c.RefreshToken, Extra: c.Extra, Scopes: c.Scopes, ExpiresAt: c.ExpiresAt, RefreshExpiresAt: c.RefreshExpiresAt}
}

func (c storedCredential) credential() social.Credential {
	return social.Credential{AccessToken: c.AccessToken, RefreshToken: c.RefreshToken, Extra: c.Extra, Scopes: c.Scopes, ExpiresAt: c.ExpiresAt, RefreshExpiresAt: c.RefreshExpiresAt}
}

// candidateInfo strips per-account credentials before the candidate list is shown to the client.
type candidateInfo struct {
	ExternalAccountID string `json:"external_account_id"`
	DisplayName       string `json:"display_name"`
	Username          string `json:"username"`
	AvatarURL         string `json:"avatar_url"`
	AccountType       string `json:"account_type"`
	InstanceURL       string `json:"instance_url"`
	AlreadyConnected  bool   `json:"already_connected"`
}

func sealJSON(keys *security.Keyring, v any, aad string) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return keys.Encrypt(raw, aad)
}

func openJSON(keys *security.Keyring, ct, aad string, v any) error {
	raw, err := keys.Decrypt(ct, aad)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

func (s *Service) redirectURI(provider string) string {
	return s.AppURL + "/social-accounts/callback/" + provider
}

func (s *Service) connector(key string) (social.OAuthConnector, error) {
	p, ok := s.provider(key)
	if !ok {
		e := httpx.NotFound("provider not available")
		e.Code = "provider_unavailable"
		return nil, e
	}
	c, ok := p.(social.OAuthConnector)
	if !ok {
		return nil, apiError(http.StatusUnprocessableEntity, "oauth_not_supported", nil)
	}
	return c, nil
}

func (s *Service) newState(r *http.Request, provider string, brandID uuid.UUID) oauthState {
	return oauthState{State: randToken(24), Verifier: randToken(48), Provider: provider, WorkspaceID: identity.AccessFrom(r.Context()).WorkspaceID,
		BrandID: brandID, UserID: identity.PrincipalFrom(r.Context()).UserID, Exp: s.now().Add(connectTTL).Unix()}
}

func (s *Service) setStateCookie(w http.ResponseWriter, st oauthState) error {
	sealed, err := sealJSON(s.Keys, st, "oauth_state:"+st.UserID.String())
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure follows COOKIE_SECURE (true in production, enforced by config)
		Name: StateCookie, Value: sealed, Path: "/api/v1/social-accounts/callback", MaxAge: int(connectTTL.Seconds()),
		HttpOnly: true, Secure: s.CookieSecure, SameSite: http.SameSiteLaxMode})
	return nil
}

func (s *Service) handleConnectStart(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	key := chi.URLParam(r, "provider")
	conn, err := s.connector(key)
	if err != nil {
		return err
	}
	brandID, err := uuid.Parse(r.URL.Query().Get("brand_id"))
	if err != nil {
		return httpx.Validation{"brand_id": "required"}.Err()
	}
	if _, err := loadBrand(r, s.q(), brandID); err != nil {
		return err
	}
	if err := s.limitConnect(ctx); err != nil {
		return err
	}
	st := s.newState(r, key, brandID)
	if err := s.setStateCookie(w, st); err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, map[string]any{"authorize_url": conn.AuthorizeURL(st.State, st.Verifier, s.redirectURI(key)), "redirect_uri": s.redirectURI(key),
		"expires_at": time.Unix(st.Exp, 0).UTC()})
	return nil
}

var errBadState = apiError(http.StatusBadRequest, "oauth_state_invalid", nil)

func (s *Service) handleCallback(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := identity.PrincipalFrom(ctx)
	if !p.IsSessionUser() {
		return httpx.Unauthorized("unauthenticated", "sign in to connect an account")
	}
	key := chi.URLParam(r, "provider")
	provider, err := s.adapter(key)
	if err != nil {
		return err
	}
	conn, isOAuth := provider.(social.OAuthConnector)
	instance, perInstance := provider.(instanceConnector)
	if !isOAuth && !perInstance {
		return apiError(http.StatusUnprocessableEntity, "oauth_not_supported", nil)
	}
	qs := r.URL.Query()
	if e := qs.Get("error"); e != "" {
		return apiError(http.StatusBadRequest, "oauth_denied", nil)
	}
	ck, err := r.Cookie(StateCookie)
	if err != nil {
		return errBadState
	}
	var st oauthState
	if err := openJSON(s.Keys, ck.Value, "oauth_state:"+p.UserID.String(), &st); err != nil {
		return errBadState
	}
	if st.Provider != key || st.UserID != p.UserID || s.now().Unix() > st.Exp || !security.EqualConstantTime([]byte(qs.Get("state")), []byte(st.State)) {
		return errBadState
	}
	code := qs.Get("code")
	if code == "" || len(code) > 2048 {
		return httpx.BadRequest("oauth_code_missing", "missing authorization code")
	}
	// The state is single-use: clear the cookie whatever happens next.
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure follows COOKIE_SECURE (true in production, enforced by config)
		Name: StateCookie, Value: "", Path: "/api/v1/social-accounts/callback", MaxAge: -1, HttpOnly: true, Secure: s.CookieSecure, SameSite: http.SameSiteLaxMode})
	xctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	var cred social.Credential
	var accounts []social.AccountInfo
	switch {
	case isOAuth:
		cred, accounts, err = conn.Exchange(xctx, code, st.Verifier, s.redirectURI(key))
	case st.App == nil:
		cancel()
		return errBadState
	default:
		app := mastodon.App{Instance: st.App.Instance, ClientID: st.App.ClientID, ClientSecret: st.App.ClientSecret, Scopes: st.App.Scopes}
		var info social.AccountInfo
		if cred, info, err = instance.ExchangeFor(xctx, app, code, st.Verifier, s.redirectURI(key)); err == nil {
			accounts = []social.AccountInfo{info}
		}
	}
	cancel()
	if err != nil {
		pe := social.AsError(err)
		e := apiError(http.StatusUnprocessableEntity, "oauth_exchange_failed", nil)
		e.Details = map[string]string{"code": pe.Code}
		return e
	}
	if len(accounts) == 0 {
		return apiError(http.StatusUnprocessableEntity, "no_accounts", nil)
	}
	pc := pendingConnection{Provider: key, WorkspaceID: st.WorkspaceID, BrandID: st.BrandID, UserID: p.UserID, Exp: s.now().Add(connectTTL).Unix(),
		Credential: fromCredential(cred), Accounts: accounts}
	token, err := sealJSON(s.Keys, pc, "oauth_pending:"+p.UserID.String())
	if err != nil {
		return err
	}
	q := s.q()
	cands := make([]candidateInfo, 0, len(accounts))
	for _, a := range accounts {
		_, err := q.GetSocialAccountByExternal(ctx, store.GetSocialAccountByExternalParams{WorkspaceID: st.WorkspaceID, Provider: key, ExternalAccountID: a.ExternalAccountID})
		cands = append(cands, candidateInfo{ExternalAccountID: a.ExternalAccountID, DisplayName: a.DisplayName, Username: a.Username, AvatarURL: a.AvatarURL,
			AccountType: a.AccountType, InstanceURL: a.InstanceURL, AlreadyConnected: err == nil})
	}
	httpx.Data(w, http.StatusOK, map[string]any{"provider": key, "workspace_id": st.WorkspaceID, "brand_id": st.BrandID, "candidates": cands,
		"connection_token": token, "expires_at": time.Unix(pc.Exp, 0).UTC()})
	return nil
}

type finishRequest struct {
	ConnectionToken    string   `json:"connection_token"`
	ExternalAccountIDs []string `json:"external_account_ids"`
}

func authTypeFor(provider string) string {
	switch provider {
	case social.LineOA:
		return AuthChannelToken
	case social.Bluesky:
		return AuthAppPassword
	}
	return AuthOAuth2
}

func (s *Service) handleConnectFinish(w http.ResponseWriter, r *http.Request) error {
	var req finishRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	p := identity.PrincipalFrom(ctx)
	key := chi.URLParam(r, "provider")
	var pc pendingConnection
	if err := openJSON(s.Keys, req.ConnectionToken, "oauth_pending:"+p.UserID.String(), &pc); err != nil {
		return errBadState
	}
	if pc.Provider != key || pc.WorkspaceID != a.WorkspaceID || pc.UserID != p.UserID || s.now().Unix() > pc.Exp {
		return errBadState
	}
	if len(req.ExternalAccountIDs) == 0 || len(req.ExternalAccountIDs) > 50 {
		return httpx.Validation{"external_account_ids": "choose 1-50 accounts"}.Err()
	}
	out := []AccountDTO{}
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		b, err := loadBrand(r, q, pc.BrandID)
		if err != nil {
			return err
		}
		// Before any account row is locked, so that two connections cannot block each other.
		if err := s.Plans.Lock(ctx, q, a.WorkspaceID, plans.SocialAccounts); err != nil {
			return err
		}
		for _, ext := range req.ExternalAccountIDs {
			i := slices.IndexFunc(pc.Accounts, func(x social.AccountInfo) bool { return x.ExternalAccountID == ext })
			if i < 0 {
				return httpx.Validation{"external_account_ids": "unknown account " + ext}.Err()
			}
			info := pc.Accounts[i]
			acct, reconnect, err := s.upsertAccount(ctx, q, a.WorkspaceID, b.ID, key, info, userPtr(r))
			if err != nil {
				return err
			}
			cred := pc.Credential.credential()
			if info.Credential != nil { // e.g. a Facebook Page token issued per page
				cred = *info.Credential
			}
			if err := SaveCredential(ctx, q, s.Keys, a.WorkspaceID, acct.ID, authTypeFor(key), cred); err != nil {
				return err
			}
			action := "social_account.connect"
			if reconnect {
				action = "social_account.reconnect"
			}
			if err := audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &b.ID, Action: action, TargetType: "social_account",
				TargetID: acct.ID.String(), Metadata: map[string]any{"provider": key, "display_name": acct.DisplayName, "scopes": cred.Scopes}}); err != nil {
				return err
			}
			out = append(out, s.toDTO(acct))
		}
		return nil
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusCreated, out)
	return nil
}

// upsertAccount creates the account, or refreshes the profile of an account already connected to the same brand
// (reconnect). An account connected to another brand of the workspace is rejected: moving accounts between brands
// would silently re-route scheduled posts.
func (s *Service) upsertAccount(ctx context.Context, q *store.Queries, wsID, brandID uuid.UUID, provider string, info social.AccountInfo, by *uuid.UUID) (store.SocialAccount, bool, error) {
	existing, err := q.GetSocialAccountByExternal(ctx, store.GetSocialAccountByExternalParams{WorkspaceID: wsID, Provider: provider, ExternalAccountID: info.ExternalAccountID})
	switch {
	case err == nil && existing.BrandID != brandID:
		e := apiError(http.StatusConflict, "account_in_other_brand", nil)
		e.Details = map[string]string{"external_account_id": info.ExternalAccountID}
		return existing, false, e
	case err == nil:
		name := info.DisplayName
		if name == "" {
			name = existing.DisplayName
		}
		upd, err := q.UpdateSocialAccountProfile(ctx, store.UpdateSocialAccountProfileParams{DisplayName: clipName(name), Username: strPtr(info.Username, existing.Username),
			AvatarUrl: strPtr(info.AvatarURL, existing.AvatarUrl), AccountType: strPtr(info.AccountType, existing.AccountType), WorkspaceID: wsID, ID: existing.ID})
		return upd, true, err
	case !db.IsNotFound(err):
		return existing, false, err
	}
	// Only a new account counts; reconnecting above does not.
	if err := s.Plans.Check(ctx, q, wsID, plans.SocialAccounts, 1); err != nil {
		return existing, false, err
	}
	var inst *string
	if info.InstanceURL != "" {
		inst = &info.InstanceURL
	}
	acct, err := q.CreateSocialAccount(ctx, store.CreateSocialAccountParams{WorkspaceID: wsID, BrandID: brandID, Provider: provider, ExternalAccountID: info.ExternalAccountID,
		InstanceUrl: inst, DisplayName: clipName(info.DisplayName), Username: strPtr(info.Username, nil), AvatarUrl: strPtr(info.AvatarURL, nil),
		AccountType: strPtr(info.AccountType, nil), PublishMode: "validate_only", CapabilityFlags: []byte("{}"), ConnectedBy: by})
	return acct, false, err
}

func clipName(s string) string {
	if s == "" {
		return "(unnamed)"
	}
	r := []rune(s)
	if len(r) > 200 {
		return string(r[:200])
	}
	return s
}
