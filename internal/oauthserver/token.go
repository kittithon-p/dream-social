package oauthserver

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Token prefixes make leaked credentials recognisable to secret scanners and keep the two kinds from being confused.
const (
	accessTokenPrefix  = "dsat_"
	refreshTokenPrefix = "dsrt_"
	authCodePrefix     = "dsac_"
	maxFormBytes       = 16 << 10
)

// TokenResponse is the RFC 6749 §5.1 success body.
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
}

// tokenError is an RFC 6749 §5.2 error returned to the client.
type tokenError struct{ code, desc string }

func (e *tokenError) Error() string { return e.code + ": " + e.desc }

func invalidGrant(desc string) *tokenError { return &tokenError{code: "invalid_grant", desc: desc} }

// parseForm reads an application/x-www-form-urlencoded body. Parameters in the query string are ignored and a repeated
// parameter is rejected (RFC 6749 §3.2).
func parseForm(w http.ResponseWriter, r *http.Request) (map[string]string, *tokenError) {
	bad := &tokenError{code: "invalid_request", desc: "body must be application/x-www-form-urlencoded"}
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/x-www-form-urlencoded" {
		return nil, bad
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		return nil, bad
	}
	out := make(map[string]string, len(r.PostForm))
	for k, v := range r.PostForm {
		if len(v) != 1 {
			return nil, &tokenError{code: "invalid_request", desc: "parameters must not be repeated"}
		}
		out[k] = v[0]
	}
	return out, nil
}

func (s *Service) handleToken(w http.ResponseWriter, r *http.Request) {
	if s.limited(w, r, ruleToken, clientIP(r)) {
		return
	}
	form, ferr := parseForm(w, r)
	if ferr != nil {
		writeOAuthError(w, http.StatusBadRequest, ferr.code, ferr.desc)
		return
	}
	// Only public clients exist: a client that tries to authenticate is misconfigured.
	if r.Header.Get("Authorization") != "" || form["client_secret"] != "" {
		writeOAuthError(w, http.StatusUnauthorized, "invalid_client", "only public clients (no client authentication) are supported")
		return
	}
	grantType := form["grant_type"]
	if grantType != "authorization_code" && grantType != "refresh_token" {
		writeOAuthError(w, http.StatusBadRequest, "unsupported_grant_type", "use authorization_code or refresh_token")
		return
	}
	if form["client_id"] == "" {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "client_id is required")
		return
	}
	ctx := r.Context()
	if _, err := store.New(s.Pool).GetOAuthClient(ctx, form["client_id"]); db.IsNotFound(err) {
		writeOAuthError(w, http.StatusUnauthorized, "invalid_client", "unknown or disabled client")
		return
	} else if err != nil {
		s.serverError(ctx, w, "load client", err)
		return
	}
	var (
		res *TokenResponse
		err error
	)
	if grantType == "authorization_code" {
		res, err = s.exchangeCode(ctx, r.UserAgent(), form)
	} else {
		res, err = s.refresh(ctx, r.UserAgent(), form)
	}
	var te *tokenError
	switch {
	case errors.As(err, &te):
		writeOAuthError(w, http.StatusBadRequest, te.code, te.desc)
	case err != nil:
		s.serverError(ctx, w, grantType, err)
	default:
		writeJSON(w, http.StatusOK, res)
	}
}

func (s *Service) serverError(ctx context.Context, w http.ResponseWriter, op string, err error) {
	if httpx.Unstorable(err) {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "the request contains characters that are not allowed")
		return
	}
	slog.ErrorContext(ctx, "oauth endpoint failed", "op", op, "error", err)
	if db.IsUnavailable(err) {
		// RFC 6749 names this error for exactly this; a client keeps its tokens and tries again.
		w.Header().Set("Retry-After", "5")
		writeOAuthError(w, http.StatusServiceUnavailable, "temporarily_unavailable", "try again shortly")
		return
	}
	writeOAuthError(w, http.StatusInternalServerError, "server_error", "the request could not be processed")
}

// verifyPKCE checks base64url(sha256(verifier)) == challenge in constant time (RFC 7636 §4.6).
func verifyPKCE(verifier, challenge string) bool {
	if !pkceValue.MatchString(verifier) {
		return false
	}
	sum := sha256.Sum256([]byte(verifier))
	return security.EqualConstantTime([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(challenge))
}

// exchangeCode redeems a single-use authorization code. A rejection that must persist (reuse revocation) commits the
// transaction first and reports the error afterwards.
func (s *Service) exchangeCode(ctx context.Context, userAgent string, form map[string]string) (*TokenResponse, error) {
	if form["code"] == "" || form["code_verifier"] == "" || form["redirect_uri"] == "" {
		return nil, &tokenError{code: "invalid_request", desc: "code, code_verifier and redirect_uri are required"}
	}
	var (
		res    *TokenResponse
		denied *tokenError
	)
	hash := security.HashToken(form["code"])
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		c, err := q.GetOAuthCode(ctx, hash)
		if err == nil {
			// Lock the user first, then read the row again under a row lock: it may have been redeemed while waiting.
			if err := q.LockOAuthUser(ctx, c.UserID); err != nil {
				return err
			}
			c, err = q.GetOAuthCodeForUpdate(ctx, hash)
		}
		if db.IsNotFound(err) {
			return invalidGrant("unknown authorization code")
		}
		if err != nil {
			return err
		}
		if c.UsedAt != nil {
			denied = invalidGrant("authorization code was already used")
			if c.TokenFamilyID == nil {
				return nil
			}
			return s.revokeReused(ctx, q, userAgent, *c.TokenFamilyID, c.WorkspaceID, c.UserID, c.ClientID, "code_reuse")
		}
		switch {
		case !c.ExpiresAt.After(s.now()):
			return invalidGrant("authorization code expired")
		case c.ClientID != form["client_id"]:
			return invalidGrant("authorization code was issued to another client")
		case c.RedirectUri != form["redirect_uri"]:
			return invalidGrant("redirect_uri does not match the authorization request")
		case !verifyPKCE(form["code_verifier"], c.CodeChallenge):
			return invalidGrant("code_verifier does not match the code_challenge")
		}
		if err := s.checkResource(form["resource"], c.Resource); err != nil {
			return err
		}
		if _, err := s.activeAccess(ctx, q, c.UserID, c.WorkspaceID, c.CreatedAt); errors.Is(err, errSubjectInactive) {
			return invalidGrant("the user can no longer grant access")
		} else if err != nil {
			return err
		}
		family := uuid.New()
		if err := q.RedeemOAuthCode(ctx, store.RedeemOAuthCodeParams{ID: c.ID, TokenFamilyID: &family}); err != nil {
			return err
		}
		res, err = s.issue(ctx, q, issueParams{family: family, clientID: c.ClientID, userID: c.UserID, workspaceID: c.WorkspaceID,
			brandIDs: c.BrandIds, scopes: c.Scopes, grantScopes: c.Scopes, grantExpiresAt: c.CreatedAt.Add(s.Cfg.MaxGrantLifetime), resource: c.Resource})
		if err != nil {
			return err
		}
		return recordGrantEvent(ctx, q, userAgent, "oauth.token_issued", family, c.WorkspaceID, c.UserID,
			map[string]any{"client_id": c.ClientID, "scopes": c.Scopes})
	})
	if err != nil {
		return nil, err
	}
	if denied != nil {
		return nil, denied
	}
	return res, nil
}

// refresh rotates a refresh token. Presenting a rotated token revokes the whole family (RFC 9700 §4.14.2).
func (s *Service) refresh(ctx context.Context, userAgent string, form map[string]string) (*TokenResponse, error) {
	raw := form["refresh_token"]
	if raw == "" {
		return nil, &tokenError{code: "invalid_request", desc: "refresh_token is required"}
	}
	if !strings.HasPrefix(raw, refreshTokenPrefix) {
		return nil, invalidGrant("unknown refresh token")
	}
	hash := security.HashToken(raw)
	var (
		res    *TokenResponse
		denied *tokenError
	)
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		t, err := q.GetOAuthTokenByRefreshHash(ctx, hash)
		if db.IsNotFound(err) {
			return invalidGrant("unknown refresh token")
		}
		if err != nil {
			return err
		}
		// Lock the user, then read the row again: it may have been rotated or revoked while waiting.
		if err := q.LockOAuthUser(ctx, t.UserID); err != nil {
			return err
		}
		if t, err = q.GetOAuthTokenByRefreshHashForUpdate(ctx, hash); err != nil {
			return err
		}
		if t.RotatedAt != nil {
			denied = invalidGrant("refresh token was already used")
			return s.revokeReused(ctx, q, userAgent, t.FamilyID, t.WorkspaceID, t.UserID, t.ClientID, "refresh_reuse")
		}
		switch {
		case t.RevokedAt != nil:
			return invalidGrant("refresh token was revoked")
		case t.RefreshExpiresAt == nil || !t.RefreshExpiresAt.After(s.now()):
			return invalidGrant("refresh token expired")
		case !t.GrantExpiresAt.After(s.now()):
			return invalidGrant("the grant expired; authorize again")
		case t.ClientID != form["client_id"]:
			return invalidGrant("refresh token was issued to another client")
		}
		if err := s.checkResource(form["resource"], t.Resource); err != nil {
			return err
		}
		scopes, serr := narrowScopes(t.Scopes, form["scope"])
		if serr != nil {
			return serr
		}
		if _, err := s.activeAccess(ctx, q, t.UserID, t.WorkspaceID, t.CreatedAt); errors.Is(err, errSubjectInactive) {
			denied = invalidGrant("the user can no longer grant access")
			_, err = q.RevokeOAuthTokenFamily(ctx, store.RevokeOAuthTokenFamilyParams{FamilyID: t.FamilyID, Reason: ptr("subject_inactive")})
			return err
		} else if err != nil {
			return err
		}
		n, err := q.MarkOAuthTokenRotated(ctx, t.ID)
		if err != nil {
			return err
		}
		if n != 1 {
			return errors.New("oauthserver: locked refresh token could not be rotated")
		}
		res, err = s.issue(ctx, q, issueParams{family: t.FamilyID, clientID: t.ClientID, userID: t.UserID, workspaceID: t.WorkspaceID,
			brandIDs: t.BrandIds, scopes: scopes, grantScopes: t.GrantScopes, grantExpiresAt: t.GrantExpiresAt, resource: t.Resource})
		return err
	})
	if err != nil {
		return nil, err
	}
	if denied != nil {
		return nil, denied
	}
	return res, nil
}

// checkResource enforces the RFC 8707 audience. An omitted value keeps the audience fixed at authorization time.
func (s *Service) checkResource(requested, granted string) error {
	if granted != s.Cfg.Resource() || (requested != "" && strings.TrimRight(requested, "/") != granted) {
		return &tokenError{code: "invalid_target", desc: "resource must be " + s.Cfg.Resource()}
	}
	return nil
}

// narrowScopes returns the scopes of the next token pair. A refresh may drop scopes, never add them, and a dropped scope
// stays dropped (deliberately stricter than RFC 6749 §6).
func narrowScopes(granted []string, requested string) ([]string, *tokenError) {
	want := uniqueStrings(strings.Fields(requested))
	want = slices.DeleteFunc(want, func(sc string) bool { return sc == ScopeOfflineAccess })
	if len(want) == 0 {
		return granted, nil
	}
	for _, sc := range want {
		if !slices.Contains(granted, sc) {
			return nil, &tokenError{code: "invalid_scope", desc: "a refresh cannot add scopes"}
		}
	}
	return slices.DeleteFunc(slices.Clone(granted), func(sc string) bool { return !slices.Contains(want, sc) }), nil
}

type issueParams struct {
	family      uuid.UUID
	clientID    string
	userID      uuid.UUID
	workspaceID uuid.UUID
	brandIDs    []uuid.UUID
	scopes      []string
	resource    string

	grantScopes    []string
	grantExpiresAt time.Time
}

func (s *Service) issue(ctx context.Context, q *store.Queries, p issueParams) (*TokenResponse, error) {
	access := accessTokenPrefix + security.RandomToken(32)
	refresh := refreshTokenPrefix + security.RandomToken(32)
	now := s.now()
	refreshExp := now.Add(s.Cfg.RefreshTTL)
	if refreshExp.After(p.grantExpiresAt) {
		refreshExp = p.grantExpiresAt
	}
	accessExp := now.Add(s.Cfg.AccessTTL)
	if accessExp.After(p.grantExpiresAt) {
		accessExp = p.grantExpiresAt
	}
	if _, err := q.CreateOAuthToken(ctx, store.CreateOAuthTokenParams{FamilyID: p.family, ClientID: p.clientID, UserID: p.userID,
		WorkspaceID: p.workspaceID, BrandIds: p.brandIDs, Scopes: p.scopes, Resource: p.resource, AccessHash: security.HashToken(access),
		RefreshHash: security.HashToken(refresh), AccessExpiresAt: accessExp, RefreshExpiresAt: &refreshExp,
		GrantScopes: p.grantScopes, GrantExpiresAt: p.grantExpiresAt}); err != nil {
		return nil, fmt.Errorf("store token: %w", err)
	}
	return &TokenResponse{AccessToken: access, TokenType: "Bearer", ExpiresIn: int64(accessExp.Sub(now) / time.Second), RefreshToken: refresh,
		Scope: strings.Join(p.scopes, " ")}, nil
}

func ptr[T any](v T) *T { return &v }

func recordGrantEvent(ctx context.Context, q *store.Queries, userAgent, action string, family, wsID, userID uuid.UUID, meta map[string]any) error {
	return audit.Record(ctx, q, userAgent, audit.Entry{WorkspaceID: &wsID, ActorUserID: &userID, Action: action, TargetType: "oauth_grant",
		TargetID: family.String(), Metadata: meta})
}

// revokeReused revokes a family after a code or refresh token was presented twice.
func (s *Service) revokeReused(ctx context.Context, q *store.Queries, userAgent string, family, wsID, userID uuid.UUID, clientID, reason string) error {
	n, err := q.RevokeOAuthTokenFamily(ctx, store.RevokeOAuthTokenFamilyParams{FamilyID: family, Reason: &reason})
	if err != nil {
		return err
	}
	slog.WarnContext(ctx, "oauth credential reuse detected", "reason", reason, "client_id", clientID, "grant_id", family)
	return recordGrantEvent(ctx, q, userAgent, "oauth.reuse_detected", family, wsID, userID,
		map[string]any{"client_id": clientID, "reason": reason, "revoked": n})
}

// handleRevoke is RFC 7009. A match revokes the whole grant. Unknown or already revoked tokens answer 200; another
// client's token is refused (§2.1) so that no client believes it signed out when it did not.
func (s *Service) handleRevoke(w http.ResponseWriter, r *http.Request) {
	if s.limited(w, r, ruleRevoke, clientIP(r)) {
		return
	}
	form, ferr := parseForm(w, r)
	if ferr == nil && (form["token"] == "" || form["client_id"] == "") {
		ferr = &tokenError{code: "invalid_request", desc: "token and client_id are required"}
	}
	if ferr != nil {
		writeOAuthError(w, http.StatusBadRequest, ferr.code, ferr.desc)
		return
	}
	ctx := r.Context()
	hash := security.HashToken(form["token"])
	var foreign *tokenError
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		var (
			family, wsID, userID uuid.UUID
			clientID             string
		)
		if t, err := q.GetOAuthTokenByRefreshHash(ctx, hash); err == nil {
			family, wsID, userID, clientID = t.FamilyID, t.WorkspaceID, t.UserID, t.ClientID
		} else if !db.IsNotFound(err) {
			return err
		} else if a, err := q.GetOAuthTokenByAccessHash(ctx, hash); err == nil {
			family, wsID, userID, clientID = a.FamilyID, a.WorkspaceID, a.UserID, a.ClientID
		} else if db.IsNotFound(err) {
			return nil
		} else {
			return err
		}
		if form["client_id"] != clientID {
			foreign = invalidGrant("the token was not issued to this client")
			return nil
		}
		if err := q.LockOAuthUser(ctx, userID); err != nil {
			return err
		}
		n, err := q.RevokeOAuthTokenFamily(ctx, store.RevokeOAuthTokenFamilyParams{FamilyID: family, Reason: ptr("client_revoked")})
		if err != nil || n == 0 {
			return err
		}
		return recordGrantEvent(ctx, q, r.UserAgent(), "oauth.revoke", family, wsID, userID,
			map[string]any{"client_id": clientID, "reason": "client_revoked"})
	})
	if err != nil {
		s.serverError(ctx, w, "revoke", err)
		return
	}
	if foreign != nil {
		writeOAuthError(w, http.StatusBadRequest, foreign.code, foreign.desc)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
}

// --- Resource server side ------------------------------------------------------------------------------------------

// ErrInvalidToken means the bearer token must be rejected with 401. Other errors are server failures.
var ErrInvalidToken = errors.New("oauthserver: invalid access token")

var errSubjectInactive = errors.New("oauthserver: user can no longer act in the workspace")

// activeAccess returns the user's live workspace access, or errSubjectInactive when the user is disabled, changed their
// password after the credential was issued, or is no longer an active member.
func (s *Service) activeAccess(ctx context.Context, q *store.Queries, userID, wsID uuid.UUID, issuedAt time.Time) (*rbac.Access, error) {
	u, err := q.GetUserByID(ctx, userID)
	if db.IsNotFound(err) {
		return nil, errSubjectInactive
	}
	if err != nil {
		return nil, err
	}
	if u.Status != "active" || u.DeletedAt != nil || (u.PasswordChangedAt != nil && u.PasswordChangedAt.After(issuedAt)) {
		return nil, errSubjectInactive
	}
	a, err := LoadAccess(ctx, q, wsID, userID)
	if errors.Is(err, ErrNoAccess) {
		return nil, errSubjectInactive
	}
	return a, err
}

// Grant is what a valid access token stands for.
type Grant struct {
	TokenID     uuid.UUID
	FamilyID    uuid.UUID
	ClientID    string
	ClientName  string
	UserID      uuid.UUID
	WorkspaceID uuid.UUID
	Scopes      []string
	ExpiresAt   time.Time
	// Access is the user's live permissions already narrowed to the grant's brands and to what its scopes unlock.
	Access *rbac.Access
}

// HasScope reports whether the token carries scope.
func (g *Grant) HasScope(scope string) bool { return slices.Contains(g.Scopes, scope) }

// VerifyAccessToken checks a bearer token for the MCP resource. It reads the database on every call, so revocation,
// role changes and membership removal take effect immediately.
func (s *Service) VerifyAccessToken(ctx context.Context, raw string) (*Grant, error) {
	if !strings.HasPrefix(raw, accessTokenPrefix) {
		return nil, ErrInvalidToken
	}
	q := store.New(s.Pool)
	t, err := q.GetOAuthTokenByAccessHash(ctx, security.HashToken(raw))
	if db.IsNotFound(err) {
		return nil, ErrInvalidToken
	}
	if err != nil {
		return nil, err
	}
	if t.RevokedAt != nil || t.RotatedAt != nil || !t.AccessExpiresAt.After(s.now()) || t.Resource != s.Cfg.Resource() {
		return nil, ErrInvalidToken
	}
	a, err := s.activeAccess(ctx, q, t.UserID, t.WorkspaceID, t.CreatedAt)
	if errors.Is(err, errSubjectInactive) {
		return nil, ErrInvalidToken
	}
	if err != nil {
		return nil, err
	}
	RestrictBrands(a, t.BrandIds)
	a = RestrictScopes(a, t.Scopes)
	if err := q.TouchOAuthToken(ctx, t.ID); err != nil {
		slog.WarnContext(ctx, "oauth last_used_at not updated", "error", err)
	}
	return &Grant{TokenID: t.ID, FamilyID: t.FamilyID, ClientID: t.ClientID, ClientName: t.ClientName, UserID: t.UserID,
		WorkspaceID: t.WorkspaceID, Scopes: t.Scopes, ExpiresAt: t.AccessExpiresAt, Access: a}, nil
}
