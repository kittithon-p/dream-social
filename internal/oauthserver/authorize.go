package oauthserver

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
)

var pkceValue = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)

// AuthorizeParams are the RFC 6749 / 7636 / 8707 authorization request parameters.
type AuthorizeParams struct {
	ResponseType        string `json:"response_type"`
	ClientID            string `json:"client_id"`
	RedirectURI         string `json:"redirect_uri"`
	CodeChallenge       string `json:"code_challenge"`
	CodeChallengeMethod string `json:"code_challenge_method"`
	Scope               string `json:"scope"`
	State               string `json:"state"`
	Resource            string `json:"resource"`
}

func paramsFromQuery(v url.Values) AuthorizeParams {
	return AuthorizeParams{ResponseType: v.Get("response_type"), ClientID: v.Get("client_id"), RedirectURI: v.Get("redirect_uri"),
		CodeChallenge: v.Get("code_challenge"), CodeChallengeMethod: v.Get("code_challenge_method"), Scope: v.Get("scope"),
		State: v.Get("state"), Resource: v.Get("resource")}
}

// authzError is an authorization request error. Redirectable errors are sent back to the client's redirect URI;
// the others (unknown client, unregistered redirect URI) must never redirect.
type authzError struct {
	Code, Desc   string
	redirectable bool
}

func (e *authzError) Error() string { return e.Code + ": " + e.Desc }

// validatedAuthz is a request whose client and redirect URI were verified.
type validatedAuthz struct {
	Params      AuthorizeParams
	Client      store.OauthClient
	RedirectURI string
	Scopes      []string // requested resource scopes (offline_access removed)
	Resource    string
}

func (s *Service) normalizeResource(r string) (string, bool) {
	if r == "" {
		return s.Cfg.Resource(), true
	}
	return r, strings.TrimRight(r, "/") == s.Cfg.Resource()
}

// validateAuthorize checks an authorization request in RFC order: client and redirect URI first (never redirect on
// those), then everything else (redirectable).
func (s *Service) validateAuthorize(ctx context.Context, q *store.Queries, p AuthorizeParams) (validatedAuthz, *authzError) {
	v := validatedAuthz{Params: p}
	if p.ClientID == "" {
		return v, &authzError{Code: "invalid_request", Desc: "client_id is required"}
	}
	c, err := s.ResolveClient(ctx, q, p.ClientID)
	if err != nil {
		return v, &authzError{Code: "invalid_client", Desc: "unknown client or client metadata could not be validated"}
	}
	v.Client = c
	v.RedirectURI = p.RedirectURI
	if v.RedirectURI == "" && len(c.RedirectUris) == 1 {
		v.RedirectURI = c.RedirectUris[0]
	}
	if !redirectRegistered(c, v.RedirectURI) {
		return v, &authzError{Code: "invalid_request", Desc: "redirect_uri does not exactly match a registered redirect URI"}
	}
	if p.ResponseType != "code" {
		return v, &authzError{Code: "unsupported_response_type", Desc: "only response_type=code is supported", redirectable: true}
	}
	if p.CodeChallengeMethod != "S256" || !pkceValue.MatchString(p.CodeChallenge) {
		return v, &authzError{Code: "invalid_request", Desc: "PKCE is required: code_challenge with code_challenge_method=S256", redirectable: true}
	}
	if _, ok := s.normalizeResource(p.Resource); !ok {
		return v, &authzError{Code: "invalid_target", Desc: "resource must be " + s.Cfg.Resource(), redirectable: true}
	}
	v.Resource = s.Cfg.Resource()
	for _, sc := range uniqueStrings(strings.Fields(p.Scope)) {
		switch {
		case sc == ScopeOfflineAccess:
		case IsScope(sc):
			v.Scopes = append(v.Scopes, sc)
		default:
			return v, &authzError{Code: "invalid_scope", Desc: "unknown scope " + sc, redirectable: true}
		}
	}
	if len(v.Scopes) == 0 { // no scope requested: offer every scope, pre-select the defaults
		v.Scopes = append([]string{}, Scopes...)
	}
	return v, nil
}

// redirectWith builds redirect_uri?params&state&iss (RFC 9207).
func (s *Service) redirectWith(redirectURI, state string, kv ...string) string {
	u, err := url.Parse(redirectURI)
	if err != nil {
		return redirectURI
	}
	q := u.Query()
	for i := 0; i+1 < len(kv); i += 2 {
		q.Set(kv[i], kv[i+1])
	}
	if state != "" {
		q.Set("state", state)
	}
	q.Set("iss", s.Cfg.Issuer)
	u.RawQuery = q.Encode()
	return u.String()
}

func (s *Service) errorRedirect(v validatedAuthz, e *authzError) string {
	return s.redirectWith(v.RedirectURI, v.Params.State, "error", e.Code, "error_description", e.Desc)
}

// handleAuthorizeRedirect is GET /oauth/authorize, opened in the user's browser by the MCP client. It validates the
// request and sends the browser to the web consent page with the same query string; the page signs the user in when
// needed and calls the session API.
func (s *Service) handleAuthorizeRedirect(w http.ResponseWriter, r *http.Request) {
	if s.limited(w, r, ruleAuthorize, clientIP(r)) {
		return
	}
	v, aerr := s.validateAuthorize(r.Context(), store.New(s.Pool), paramsFromQuery(r.URL.Query()))
	if aerr != nil {
		if aerr.redirectable {
			// The target is a redirect URI that exactly matches one the client registered (checked above).
			http.Redirect(w, r, s.errorRedirect(v, aerr), http.StatusFound) //nolint:gosec // G710: registered redirect URI only
			return
		}
		writeOAuthError(w, http.StatusBadRequest, aerr.Code, aerr.Desc)
		return
	}
	// Same-origin consent page (configured issuer + path); only the already validated query string is forwarded.
	http.Redirect(w, r, s.Cfg.Issuer+s.Cfg.ConsentPath+"?"+r.URL.RawQuery, http.StatusFound) //nolint:gosec // G710: fixed same-origin target
}

func sessionUser(ctx context.Context) (*identity.Principal, error) {
	p := identity.PrincipalFrom(ctx)
	if p == nil {
		return nil, httpx.Unauthorized("unauthenticated", "sign in required")
	}
	if p.Kind != identity.KindUser {
		return nil, httpx.Forbidden("session_required", "OAuth consent requires a signed-in user, not an API key")
	}
	return p, nil
}

func consentError(s *Service, v validatedAuthz, e *authzError) error {
	he := httpx.BadRequest(e.Code, e.Desc)
	if e.redirectable {
		he.Details = map[string]string{"redirect_to": s.errorRedirect(v, e)}
	}
	return he
}

// ConsentClient describes the client on the consent screen.
type ConsentClient struct {
	ClientID   string  `json:"client_id"`
	ClientName string  `json:"client_name"`
	ClientURI  *string `json:"client_uri"`
	LogoURI    *string `json:"logo_uri"`
	CreatedVia string  `json:"created_via"`
}

// ScopeOption is one scope checkbox for one workspace.
type ScopeOption struct {
	Scope           string   `json:"scope"`
	Requested       bool     `json:"requested"`
	Allowed         bool     `json:"allowed"`
	DefaultSelected bool     `json:"default_selected"`
	HighImpact      bool     `json:"high_impact"`
	Permissions     []string `json:"permissions"`
	ReasonTH        string   `json:"reason_th,omitempty"`
}

// ConsentBrand is a brand the user can include in the grant.
type ConsentBrand struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Slug  string    `json:"slug"`
	Color string    `json:"color"`
}

// ConsentWorkspace is a workspace the user can grant, with its brands and scope options.
type ConsentWorkspace struct {
	ID        uuid.UUID      `json:"id"`
	Name      string         `json:"name"`
	Slug      string         `json:"slug"`
	Timezone  string         `json:"timezone"`
	RoleKey   string         `json:"role_key"`
	RoleName  string         `json:"role_name"`
	AllBrands bool           `json:"all_brands"`
	Brands    []ConsentBrand `json:"brands"`
	Scopes    []ScopeOption  `json:"scopes"`
}

// ConsentData is GET /api/v1/oauth/authorize: everything the consent page renders.
type ConsentData struct {
	Client          ConsentClient      `json:"client"`
	RedirectURI     string             `json:"redirect_uri"`
	Resource        string             `json:"resource"`
	RequestedScopes []string           `json:"requested_scopes"`
	Workspaces      []ConsentWorkspace `json:"workspaces"`
	Params          AuthorizeParams    `json:"params"`
}

func scopeOptions(a *rbac.Access, requested []string) []ScopeOption {
	out := make([]ScopeOption, 0, len(Scopes))
	for _, sc := range Scopes {
		o := ScopeOption{Scope: sc, Requested: slices.Contains(requested, sc), Allowed: ScopeAllowed(a, sc), HighImpact: slices.Contains(HighImpactScopes, sc),
			Permissions: ScopePermissions[sc]}
		switch {
		case !o.Requested:
			o.Allowed, o.ReasonTH = false, "แอปนี้ไม่ได้ขอสิทธิ์นี้"
		case !o.Allowed:
			o.ReasonTH = "บทบาทของคุณใน workspace นี้ไม่มีสิทธิ์ที่ต้องใช้"
		case o.HighImpact:
			o.ReasonTH = "สิทธิ์ผลสูง: AI จะใช้ได้เฉพาะเมื่อคุณติ๊กเอง และทุกครั้งต้องยืนยันก่อนทำงาน"
		}
		o.DefaultSelected = o.Allowed && slices.Contains(DefaultScopes, sc)
		out = append(out, o)
	}
	return out
}

func (s *Service) handleConsentData(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p, err := sessionUser(ctx)
	if err != nil {
		return err
	}
	q := store.New(s.Pool)
	v, aerr := s.validateAuthorize(ctx, q, paramsFromQuery(r.URL.Query()))
	if aerr != nil {
		return consentError(s, v, aerr)
	}
	rows, err := q.ListWorkspacesForUser(ctx, p.UserID)
	if err != nil {
		return err
	}
	out := ConsentData{Client: ConsentClient{ClientID: v.Client.ClientID, ClientName: v.Client.ClientName, ClientURI: v.Client.ClientUri,
		LogoURI: v.Client.LogoUri, CreatedVia: v.Client.CreatedVia}, RedirectURI: v.RedirectURI, Resource: v.Resource, RequestedScopes: v.Scopes,
		Workspaces: []ConsentWorkspace{}, Params: v.Params}
	for _, row := range rows {
		a, err := LoadAccess(ctx, q, row.ID, p.UserID)
		if errors.Is(err, ErrNoAccess) {
			continue
		}
		if err != nil {
			return err
		}
		brands, err := q.ListBrands(ctx, store.ListBrandsParams{WorkspaceID: row.ID, BrandIds: a.BrandFilter()})
		if err != nil {
			return err
		}
		cw := ConsentWorkspace{ID: row.ID, Name: row.Name, Slug: row.Slug, Timezone: row.Timezone, RoleKey: a.RoleKey, RoleName: a.RoleName,
			AllBrands: a.AllBrands, Brands: []ConsentBrand{}, Scopes: scopeOptions(a, v.Scopes)}
		for _, b := range brands {
			cw.Brands = append(cw.Brands, ConsentBrand{ID: b.ID, Name: b.Name, Slug: b.Slug, Color: b.Color})
		}
		out.Workspaces = append(out.Workspaces, cw)
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

// DecisionRequest is POST /api/v1/oauth/authorize/decision.
type DecisionRequest struct {
	AuthorizeParams
	Approve     bool        `json:"approve"`
	WorkspaceID uuid.UUID   `json:"workspace_id"`
	BrandIDs    []uuid.UUID `json:"brand_ids"` // null = every brand the user can access (evaluated live on every call)
	Scopes      []string    `json:"scopes"`    // null = default selection (social:read + social:draft when allowed)
}

// DecisionResponse tells the web page where to send the browser.
type DecisionResponse struct {
	RedirectTo string `json:"redirect_to"`
}

// selectScopes validates the user's selection: selected ⊆ requested ∩ allowed by the user's role. High-impact scopes
// are only granted when ticked explicitly (never through the default selection).
func selectScopes(a *rbac.Access, requested, selected []string) ([]string, error) {
	if selected == nil {
		var out []string
		for _, sc := range DefaultScopes {
			if slices.Contains(requested, sc) && ScopeAllowed(a, sc) {
				out = append(out, sc)
			}
		}
		if len(out) == 0 {
			return nil, httpx.Unprocessable("no_grantable_scope", "ไม่มีสิทธิ์ที่มอบให้แอปนี้ได้ กรุณาเลือกสิทธิ์")
		}
		return out, nil
	}
	selected = uniqueStrings(selected)
	if len(selected) == 0 {
		return nil, httpx.Unprocessable("no_scope_selected", "กรุณาเลือกสิทธิ์อย่างน้อยหนึ่งรายการ")
	}
	v := httpx.Validation{}
	for _, sc := range selected {
		switch {
		case !IsScope(sc):
			v.Add("scopes", "unknown scope "+sc)
		case !slices.Contains(requested, sc):
			v.Add("scopes", sc+" was not requested by the client")
		case !ScopeAllowed(a, sc):
			v.Add("scopes", sc+" needs a permission your role does not have")
		}
	}
	if err := v.Err(); err != nil {
		return nil, err
	}
	out := []string{}
	for _, sc := range Scopes { // canonical order
		if slices.Contains(selected, sc) {
			out = append(out, sc)
		}
	}
	return out, nil
}

func (s *Service) handleDecision(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p, err := sessionUser(ctx)
	if err != nil {
		return err
	}
	var req DecisionRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	q := store.New(s.Pool)
	v, aerr := s.validateAuthorize(ctx, q, req.AuthorizeParams)
	if aerr != nil {
		return consentError(s, v, aerr)
	}
	if !req.Approve {
		_ = audit.Record(ctx, q, r.UserAgent(), audit.Entry{Action: "oauth.consent_denied", TargetType: "oauth_client", TargetID: v.Client.ClientID})
		httpx.Data(w, http.StatusOK, DecisionResponse{RedirectTo: s.redirectWith(v.RedirectURI, req.State, "error", "access_denied",
			"error_description", "the user denied the request")})
		return nil
	}
	a, err := LoadAccess(ctx, q, req.WorkspaceID, p.UserID)
	if errors.Is(err, ErrNoAccess) {
		return httpx.NotFound("workspace not found")
	}
	if err != nil {
		return err
	}
	scopes, err := selectScopes(a, v.Scopes, req.Scopes)
	if err != nil {
		return err
	}
	var brands []uuid.UUID
	if req.BrandIDs != nil {
		ids := []uuid.UUID{}
		for _, id := range req.BrandIDs {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			return httpx.Validation{"brand_ids": "select at least one brand, or send null for all brands"}.Err()
		}
		for _, id := range ids {
			if _, err := q.GetBrand(ctx, store.GetBrandParams{WorkspaceID: a.WorkspaceID, ID: id}); err != nil || !a.CanAccessBrand(id) {
				if err != nil && !db.IsNotFound(err) {
					return err
				}
				return httpx.Validation{"brand_ids": "brand not found: " + id.String()}.Err()
			}
		}
		brands = ids
	}
	code := authCodePrefix + security.RandomToken(32)
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		// Serialise with revocations, then check access again: it may have been removed since it was loaded.
		if err := q.LockOAuthUser(ctx, p.UserID); err != nil {
			return err
		}
		if ok, err := q.IsSessionActive(ctx, store.IsSessionActiveParams{ID: p.SessionID, UserID: p.UserID}); err != nil {
			return err
		} else if !ok {
			return httpx.Unauthorized("unauthenticated", "sign in again")
		}
		if _, err := LoadAccess(ctx, q, a.WorkspaceID, p.UserID); errors.Is(err, ErrNoAccess) {
			return httpx.NotFound("workspace not found")
		} else if err != nil {
			return err
		}
		if _, err := q.CreateOAuthCode(ctx, store.CreateOAuthCodeParams{CodeHash: security.HashToken(code), ClientID: v.Client.ClientID, UserID: p.UserID,
			WorkspaceID: a.WorkspaceID, BrandIds: brands, Scopes: scopes, Resource: v.Resource, RedirectUri: v.RedirectURI,
			CodeChallenge: req.CodeChallenge, ExpiresAt: s.now().Add(s.Cfg.CodeTTL)}); err != nil {
			return err
		}
		ws := a.WorkspaceID
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &ws, Action: "oauth.grant", TargetType: "oauth_client", TargetID: v.Client.ClientID,
			Metadata: map[string]any{"client_name": v.Client.ClientName, "created_via": v.Client.CreatedVia, "scopes": scopes, "brand_ids": brands,
				"resource": v.Resource, "redirect_uri": v.RedirectURI}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, DecisionResponse{RedirectTo: s.redirectWith(v.RedirectURI, req.State, "code", code)})
	return nil
}

// GrantDTO is one active grant (token family) of the signed-in user, for the "API & MCP" settings page.
type GrantDTO struct {
	ID          uuid.UUID   `json:"id"`
	ClientID    string      `json:"client_id"`
	ClientName  string      `json:"client_name"`
	WorkspaceID uuid.UUID   `json:"workspace_id"`
	BrandIDs    []uuid.UUID `json:"brand_ids"`
	Scopes      []string    `json:"scopes"`
	CreatedAt   any         `json:"created_at"`
	LastUsedAt  any         `json:"last_used_at"`
	ExpiresAt   any         `json:"expires_at"`
}

func (s *Service) handleListGrants(w http.ResponseWriter, r *http.Request) error {
	p, err := sessionUser(r.Context())
	if err != nil {
		return err
	}
	rows, err := store.New(s.Pool).ListActiveOAuthGrants(r.Context(), p.UserID)
	if err != nil {
		return err
	}
	out := make([]GrantDTO, 0, len(rows))
	for _, g := range rows {
		out = append(out, GrantDTO{ID: g.FamilyID, ClientID: g.ClientID, ClientName: g.ClientName, WorkspaceID: g.WorkspaceID, BrandIDs: g.BrandIds,
			Scopes: g.Scopes, CreatedAt: g.CreatedAt, LastUsedAt: g.LastUsedAt, ExpiresAt: g.RefreshExpiresAt})
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func (s *Service) handleRevokeGrant(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p, err := sessionUser(ctx)
	if err != nil {
		return err
	}
	fid, err := uuid.Parse(chi.URLParam(r, "familyID"))
	if err != nil {
		return httpx.NotFound("grant not found")
	}
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		if err := q.LockOAuthUser(ctx, p.UserID); err != nil {
			return err
		}
		n, err := q.RevokeOAuthGrantForUser(ctx, store.RevokeOAuthGrantForUserParams{UserID: p.UserID, FamilyID: fid})
		if err != nil {
			return err
		}
		if n == 0 {
			return httpx.NotFound("grant not found")
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{Action: "oauth.revoke", TargetType: "oauth_grant", TargetID: fid.String(),
			Metadata: map[string]any{"reason": "user_revoked", "tokens": n}})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
