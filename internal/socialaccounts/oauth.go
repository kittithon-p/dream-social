package socialaccounts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/platformapps"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/mastodon"
	"github.com/kittithon-p/dream-social/internal/social/metagraph"
	"github.com/kittithon-p/dream-social/internal/store"
)

// OAuth connect flow (stateless, no table needed):
//
//  1. GET  /workspaces/{ws}/social-accounts/connect/{provider}/start?brand_id=  → {authorize_url}; sets the HttpOnly
//     cookie ds_oauth_state_<start of state> = Encrypt({state, PKCE verifier, ws, brand, user, exp}, AAD "oauth_state:<user>").
//  2. The provider redirects the browser to APP_URL/social-accounts/callback/{provider}?code&state (web page), which
//     calls GET /api/v1/social-accounts/callback/{provider}?code&state. The API checks state against the cookie
//     (constant time, same user, not expired), exchanges the code and returns the account candidates plus a
//     connection_token = Encrypt({credential, candidates, ws, brand, user, exp}, AAD "oauth_pending:<user>").
//     Tokens never reach the browser in clear text, and the blob is useless to anyone but this user for 15 minutes.
//  3. POST /workspaces/{ws}/social-accounts/connect/{provider}/finish {connection_token, external_account_ids}
//     creates (or reconnects) the chosen accounts and stores their credentials encrypted per account.

// StateCookie holds the encrypted OAuth state. Every login has a cookie of its own, so that logins started in two tabs
// do not take each other's away.
func StateCookie(state string) string {
	return "ds_oauth_state_" + state[:min(len(state), 16)]
}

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
	// AppID is the platform app chosen when the connection started (nil = the environment's): the code and the tokens
	// belong to it, whatever is changed in between.
	AppID *uuid.UUID `json:"a,omitempty"`
}

type pendingConnection struct {
	Provider    string               `json:"p"`
	WorkspaceID uuid.UUID            `json:"w"`
	BrandID     uuid.UUID            `json:"b"`
	UserID      uuid.UUID            `json:"u"`
	Exp         int64                `json:"e"`
	Credential  storedCredential     `json:"c"`
	Accounts    []social.AccountInfo `json:"a"`
	AppID       *uuid.UUID           `json:"app,omitempty"`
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
	// UnavailableReason is the error code saying why it cannot be chosen.
	UnavailableReason string `json:"unavailable_reason,omitempty"`
	// ConnectedBrandID is where it already is, when the caller may see that brand.
	ConnectedBrandID *uuid.UUID `json:"connected_brand_id"`
	// SameAs is an account under the same name that has another id: some platforms give each app its own ids.
	SameAs *sameAccount `json:"possibly_same_as"`
}

type sameAccount struct {
	AccountID   uuid.UUID `json:"account_id"`
	DisplayName string    `json:"display_name"`
	BrandID     uuid.UUID `json:"brand_id"`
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

// connector is the adapter a new connection of the workspace uses, and the stored app it belongs to.
func (s *Service) connector(ctx context.Context, workspaceID uuid.UUID, key string) (social.OAuthConnector, *uuid.UUID, error) {
	p, appID, source, err := s.apps().Effective(ctx, s.q(), workspaceID, key)
	if err != nil {
		return nil, nil, err
	}
	if source == platformapps.SourceNone {
		return nil, nil, unavailable()
	}
	c, ok := p.(social.OAuthConnector)
	if !ok {
		return nil, nil, apiError(http.StatusUnprocessableEntity, "oauth_not_supported", nil)
	}
	return c, appID, nil
}

func unavailable() error {
	e := httpx.NotFound("provider not available")
	e.Code = "provider_unavailable"
	return e
}

// loginChoice says whether the platform lets a person pick the account while connecting ("asks") or signs them in
// with whoever the browser knows, so that another account needs a sign-out or a private window ("log_out_first").
// Only parameters the platforms document are used.
func loginChoice(provider string) string {
	if provider == social.YouTube || provider == social.GoogleBusiness {
		return "asks"
	}
	return "log_out_first"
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
	s.writeStateCookie(w, st.State, sealed, int(connectTTL.Seconds()))
	return nil
}

func (s *Service) writeStateCookie(w http.ResponseWriter, state, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure follows COOKIE_SECURE (true in production, enforced by config)
		Name: StateCookie(state), Value: value, Path: "/api/v1/social-accounts/callback", MaxAge: maxAge,
		HttpOnly: true, Secure: s.CookieSecure, SameSite: http.SameSiteLaxMode})
}

func (s *Service) handleConnectStart(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	key := chi.URLParam(r, "provider")
	conn, appID, err := s.connector(ctx, identity.AccessFrom(ctx).WorkspaceID, key)
	if err != nil {
		return err
	}
	brandID, err := uuid.Parse(r.URL.Query().Get("brand_id"))
	if err != nil {
		return httpx.Validation{"brand_id": "required"}.Err()
	}
	if _, err := loadActiveBrand(r, s.q(), brandID); err != nil {
		return err
	}
	if err := s.limitConnect(ctx); err != nil {
		return err
	}
	st := s.newState(r, key, brandID)
	st.AppID = appID
	if err := s.setStateCookie(w, st); err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, map[string]any{"authorize_url": conn.AuthorizeURL(st.State, st.Verifier, s.redirectURI(key)), "redirect_uri": s.redirectURI(key),
		"expires_at": time.Unix(st.Exp, 0).UTC(), "login_choice": loginChoice(key)})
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
	qs := r.URL.Query()
	ck, err := r.Cookie(StateCookie(qs.Get("state")))
	if qs.Get("error") != "" {
		if err == nil {
			s.writeStateCookie(w, qs.Get("state"), "", -1) // this login is over
		}
		return apiError(http.StatusBadRequest, "oauth_denied", nil)
	}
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
	// The app the connection started with, even if another one was entered since.
	provider, err := s.apps().For(ctx, s.q(), key, st.WorkspaceID, st.AppID)
	if errors.Is(err, platformapps.ErrNotConfigured) || errors.Is(err, platformapps.ErrUnusable) {
		return unavailable()
	}
	if err != nil {
		return err
	}
	conn, isOAuth := provider.(social.OAuthConnector)
	instance, perInstance := provider.(instanceConnector)
	if !isOAuth && !perInstance {
		return apiError(http.StatusUnprocessableEntity, "oauth_not_supported", nil)
	}
	code := qs.Get("code")
	if code == "" || len(code) > 2048 {
		return httpx.BadRequest("oauth_code_missing", "missing authorization code")
	}
	// The state is single-use: clear the cookie whatever happens next.
	s.writeStateCookie(w, st.State, "", -1)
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
		// The reason only, never the code or a token: without it nobody can tell later why a connection failed.
		slog.WarnContext(ctx, "connecting an account failed", "provider", key, "reason", pe.Code)
		switch pe.Code {
		case metagraph.NoPages, metagraph.NoPagesRole, metagraph.NoInstagram:
			return apiError(http.StatusUnprocessableEntity, pe.Code, nil)
		case metagraph.NoPagesPermission:
			return apiError(http.StatusUnprocessableEntity, pe.Code, map[string]any{"permissions": pe.Message})
		}
		e := apiError(http.StatusUnprocessableEntity, "oauth_exchange_failed", nil)
		e.Details = map[string]string{"code": pe.Code}
		return e
	}
	if len(accounts) == 0 {
		slog.WarnContext(ctx, "connecting an account failed", "provider", key, "reason", "no_accounts_found")
		return apiError(http.StatusUnprocessableEntity, "no_accounts_found", nil)
	}
	return s.offer(w, r, pendingConnection{Provider: key, WorkspaceID: st.WorkspaceID, BrandID: st.BrandID, UserID: p.UserID,
		Credential: fromCredential(cred), Accounts: accounts, AppID: st.AppID})
}

// offer seals what was found and lists it, for the finish step.
func (s *Service) offer(w http.ResponseWriter, r *http.Request, pc pendingConnection) error {
	pc.Exp = s.now().Add(connectTTL).Unix()
	token, err := sealJSON(s.Keys, pc, "oauth_pending:"+pc.UserID.String())
	if err != nil {
		return err
	}
	cands, err := s.candidates(r, oauthState{WorkspaceID: pc.WorkspaceID, UserID: pc.UserID, AppID: pc.AppID}, pc.Provider, pc.Accounts)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, map[string]any{"provider": pc.Provider, "workspace_id": pc.WorkspaceID, "brand_id": pc.BrandID, "candidates": cands,
		"connection_token": token, "expires_at": time.Unix(pc.Exp, 0).UTC()})
	return nil
}

// candidates lists what was found, saying which accounts are connected already.
func (s *Service) candidates(r *http.Request, st oauthState, key string, accounts []social.AccountInfo) ([]candidateInfo, error) {
	ctx, q := r.Context(), s.q()
	// The callback is not workspace-scoped: what the person may see is checked here.
	m, err := q.GetMembership(ctx, store.GetMembershipParams{WorkspaceID: st.WorkspaceID, UserID: st.UserID})
	if err != nil && !db.IsNotFound(err) {
		return nil, err
	}
	member := err == nil
	var brands []uuid.UUID
	if member && !m.AllBrands {
		if brands, err = q.ListMemberBrandIDs(ctx, m.ID); err != nil {
			return nil, err
		}
	}
	visible := func(brand uuid.UUID) bool { return member && (m.AllBrands || slices.Contains(brands, brand)) }
	have, err := q.ListAccountsWithApp(ctx, store.ListAccountsWithAppParams{WorkspaceID: st.WorkspaceID, Provider: key})
	if err != nil {
		return nil, err
	}
	out := make([]candidateInfo, 0, len(accounts))
	for _, a := range accounts {
		c := candidateInfo{ExternalAccountID: a.ExternalAccountID, DisplayName: a.DisplayName, Username: a.Username, AvatarURL: a.AvatarURL,
			AccountType: a.AccountType, InstanceURL: a.InstanceURL, UnavailableReason: a.Unavailable}
		for _, h := range have {
			if h.ExternalAccountID == a.ExternalAccountID {
				c.AlreadyConnected = true
				if visible(h.BrandID) {
					c.ConnectedBrandID = &h.BrandID
				}
			}
		}
		if !c.AlreadyConnected {
			if h, ok := sameName(key, have, a, st.AppID); ok && visible(h.BrandID) {
				c.SameAs = &sameAccount{AccountID: h.ID, DisplayName: h.DisplayName, BrandID: h.BrandID}
			}
		}
		out = append(out, c)
	}
	return out, nil
}

// idsPerApp lists the platforms that give each app its own id for the same account (TikTok's open_id). Everywhere
// else another id is another account, whatever its name: pages, channels and organisations keep one id for all apps.
func idsPerApp(provider string) bool { return provider == social.TikTok }

func sameApp(a, b *uuid.UUID) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

// sameName finds a connected account that looks like this one but was connected through another app. It is only ever
// offered to the person: nothing is merged or duplicated without an answer.
func sameName(provider string, have []store.ListAccountsWithAppRow, a social.AccountInfo, app *uuid.UUID) (store.ListAccountsWithAppRow, bool) {
	if !idsPerApp(provider) {
		return store.ListAccountsWithAppRow{}, false
	}
	for _, h := range have {
		if sameApp(h.AppID, app) || h.ExternalAccountID == a.ExternalAccountID {
			continue
		}
		if a.Username != "" && h.Username != nil && strings.EqualFold(*h.Username, a.Username) ||
			a.Username == "" && a.DisplayName != "" && strings.EqualFold(h.DisplayName, clipName(a.DisplayName)) {
			return h, true
		}
	}
	return store.ListAccountsWithAppRow{}, false
}

type finishAccount struct {
	ExternalAccountID string    `json:"external_account_id"`
	BrandID           uuid.UUID `json:"brand_id"` // empty = the brand the connection was started for
	// ReplacesAccountID continues an account that had another id under another app; Separate says it is a new one.
	ReplacesAccountID *uuid.UUID `json:"replaces_account_id"`
	Separate          bool       `json:"separate"`
}

type finishRequest struct {
	ConnectionToken    string          `json:"connection_token"`
	ExternalAccountIDs []string        `json:"external_account_ids"` // all into the brand of the start
	Accounts           []finishAccount `json:"accounts"`             // or one brand per account
}

func authTypeFor(provider string) string {
	switch provider {
	case social.LineOA:
		return AuthChannelToken
	case social.Bluesky:
		return AuthAppPassword
	case social.BufferIG:
		return AuthAPIKey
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
	items, field := req.Accounts, "accounts"
	if len(items) == 0 {
		field = "external_account_ids"
		for _, ext := range req.ExternalAccountIDs {
			items = append(items, finishAccount{ExternalAccountID: ext})
		}
	} else if len(req.ExternalAccountIDs) > 0 {
		return httpx.Validation{"accounts": "send accounts or external_account_ids, not both"}.Err()
	}
	if len(items) == 0 || len(items) > 50 {
		return httpx.Validation{field: "choose 1-50 accounts"}.Err()
	}
	seen, replacing := map[string]bool{}, map[uuid.UUID]bool{}
	var brands []uuid.UUID
	for i := range items {
		if items[i].BrandID == uuid.Nil {
			items[i].BrandID = pc.BrandID
		}
		if seen[items[i].ExternalAccountID] {
			return httpx.Validation{field: "each account once"}.Err()
		}
		seen[items[i].ExternalAccountID] = true
		if id := items[i].ReplacesAccountID; id != nil {
			if replacing[*id] {
				return httpx.Validation{field: "an account can be replaced only once"}.Err()
			}
			replacing[*id] = true
		}
		brands = append(brands, items[i].BrandID)
	}
	slices.SortFunc(brands, func(x, y uuid.UUID) int { return bytes.Compare(x[:], y[:]) })
	brands = slices.Compact(brands)
	// One order for all connections, so that two of them cannot block each other.
	slices.SortFunc(items, func(x, y finishAccount) int { return strings.Compare(x.ExternalAccountID, y.ExternalAccountID) })
	out := []AccountDTO{}
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		out = out[:0]
		for _, id := range brands {
			if _, err := loadActiveBrand(r, q, id); err != nil {
				return err
			}
		}
		// The keys may have been removed since the connection started.
		if _, err := s.apps().For(ctx, q, key, a.WorkspaceID, pc.AppID); errors.Is(err, platformapps.ErrNotConfigured) || errors.Is(err, platformapps.ErrUnusable) {
			return unavailable()
		} else if err != nil {
			return err
		}
		// Before any account row is locked, so that two connections cannot block each other.
		if err := s.Plans.Lock(ctx, q, a.WorkspaceID, plans.SocialAccounts); err != nil {
			return err
		}
		for _, item := range items {
			i := slices.IndexFunc(pc.Accounts, func(x social.AccountInfo) bool { return x.ExternalAccountID == item.ExternalAccountID })
			if i < 0 {
				return httpx.Validation{field: "unknown account " + item.ExternalAccountID}.Err()
			}
			if reason := pc.Accounts[i].Unavailable; reason != "" {
				return apiError(http.StatusUnprocessableEntity, reason, nil)
			}
			dto, err := s.finishOne(r, q, pc, item, pc.Accounts[i])
			if err != nil {
				return err
			}
			out = append(out, dto)
		}
		return s.withApps(ctx, q, out)
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusCreated, out)
	return nil
}

// finishOne connects one chosen account and stores its tokens with the app they were issued to.
func (s *Service) finishOne(r *http.Request, q *store.Queries, pc pendingConnection, item finishAccount, info social.AccountInfo) (AccountDTO, error) {
	ctx, a, key := r.Context(), identity.AccessFrom(r.Context()), pc.Provider
	none := AccountDTO{}
	existing, err := q.GetSocialAccountByExternal(ctx, store.GetSocialAccountByExternalParams{WorkspaceID: a.WorkspaceID, Provider: key, ExternalAccountID: info.ExternalAccountID})
	found := err == nil
	if err != nil && !db.IsNotFound(err) {
		return none, err
	}
	if item.ReplacesAccountID != nil && !idsPerApp(key) {
		return none, httpx.Validation{"accounts": "replaces_account_id is not used for this platform"}.Err()
	}
	replaced := false
	if !found && item.ReplacesAccountID != nil {
		old, err := q.GetSocialAccount(ctx, store.GetSocialAccountParams{WorkspaceID: a.WorkspaceID, ID: *item.ReplacesAccountID})
		if db.IsNotFound(err) || (err == nil && (old.Provider != key || !a.CanAccessBrand(old.BrandID))) {
			return none, errAccountNotFound
		}
		if err != nil {
			return none, err
		}
		have, err := q.ListAccountsWithApp(ctx, store.ListAccountsWithAppParams{WorkspaceID: a.WorkspaceID, Provider: key})
		if err != nil {
			return none, err
		}
		// Only an account connected through another app can have had another id.
		i := slices.IndexFunc(have, func(h store.ListAccountsWithAppRow) bool { return h.ID == old.ID })
		if i < 0 || sameApp(have[i].AppID, pc.AppID) {
			return none, httpx.Validation{"accounts": "that account was connected through the same app"}.Err()
		}
		existing, found, replaced = old, true, true
	}
	if !found && !item.Separate {
		have, err := q.ListAccountsWithApp(ctx, store.ListAccountsWithAppParams{WorkspaceID: a.WorkspaceID, Provider: key})
		if err != nil {
			return none, err
		}
		if h, ok := sameName(key, have, info, pc.AppID); ok {
			if !a.CanAccessBrand(h.BrandID) {
				e := apiError(http.StatusConflict, "account_maybe_same_hidden", nil)
				e.Details = map[string]string{"external_account_id": info.ExternalAccountID}
				return none, e
			}
			e := apiError(http.StatusConflict, "account_maybe_same", map[string]any{"name": h.DisplayName})
			e.Details = map[string]string{"external_account_id": info.ExternalAccountID, "account_id": h.ID.String()}
			return none, e
		}
	}
	var before *uuid.UUID
	if found {
		// The credential before the account: the order a refused refresh takes them in.
		cur, err := q.LockSocialCredential(ctx, existing.ID)
		if err != nil && !db.IsNotFound(err) {
			return none, err
		}
		before = cur.PlatformAppID
		if existing.ExternalAccountID != info.ExternalAccountID {
			if existing.BrandID != item.BrandID {
				e := apiError(http.StatusConflict, "account_in_other_brand", nil)
				e.Details = map[string]string{"external_account_id": info.ExternalAccountID}
				return none, e
			}
			if err := q.SetAccountExternalID(ctx, store.SetAccountExternalIDParams{ExternalAccountID: info.ExternalAccountID, ID: existing.ID}); err != nil {
				return none, err
			}
		}
	}
	acct, reconnect, err := s.upsertAccount(ctx, q, a.WorkspaceID, item.BrandID, key, info, userPtr(r))
	if err != nil {
		return none, err
	}
	// Another id is another address to post to: a person switches real posting on again.
	if replaced {
		if err := q.SetAccountValidateOnly(ctx, acct.ID); err != nil {
			return none, err
		}
		acct.PublishMode = "validate_only"
	}
	cred := pc.Credential.credential()
	if info.Credential != nil { // e.g. a Facebook Page token issued per page
		cred = *info.Credential
	}
	cred.AppID = pc.AppID
	if err := SaveCredential(ctx, q, s.Keys, a.WorkspaceID, acct.ID, authTypeFor(key), cred); err != nil {
		return none, err
	}
	// TikTok's audit is given to an app: an account carries what its app has, and another app starts without it.
	if key == social.TikTok && (pc.AppID != nil || before != nil) {
		audited := false
		if pc.AppID != nil {
			row, err := q.GetPlatformApp(ctx, *pc.AppID)
			if err != nil {
				return none, err
			}
			audited = row.TiktokAudited
		}
		if err := q.SetAccountTikTokAudited(ctx, store.SetAccountTikTokAuditedParams{Audited: audited, ID: acct.ID}); err != nil {
			return none, err
		}
		if acct, err = q.GetSocialAccountByID(ctx, acct.ID); err != nil {
			return none, err
		}
	}
	action := "social_account.connect"
	if reconnect {
		action = "social_account.reconnect"
	}
	if err := audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &item.BrandID, Action: action, TargetType: "social_account",
		TargetID: acct.ID.String(), Metadata: map[string]any{"provider": key, "display_name": acct.DisplayName, "scopes": cred.Scopes}}); err != nil {
		return none, err
	}
	return s.toDTO(acct), nil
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
			AvatarUrl: strPtr(info.AvatarURL, existing.AvatarUrl), AccountType: strPtr(info.AccountType, existing.AccountType), WorkspaceID: wsID, ID: existing.ID, NetworkAccountID: strPtr(info.NetworkAccountID, nil)})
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
		AccountType: strPtr(info.AccountType, nil), PublishMode: "validate_only", CapabilityFlags: []byte("{}"), ConnectedBy: by,
		NetworkAccountID: strPtr(info.NetworkAccountID, nil)})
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
