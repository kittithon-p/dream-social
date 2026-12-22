// Package auth implements sign-in (password, Google, TOTP 2FA), sessions with CSRF protection, password reset,
// invitation acceptance, the current-user endpoints and API-key authentication.
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"log/slog"
	"math"
	"net/http"
	"net/mail"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/config"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Cookie and header names shared with the web app.
const (
	SessionCookie = "ds_session"
	CSRFCookie    = "ds_csrf"
	CSRFHeader    = "X-CSRF-Token"
	oauthCookie   = "ds_oauth"
)

const (
	mfaPendingTTL  = 10 * time.Minute
	touchInterval  = 5 * time.Minute
	resetTokenTTL  = time.Hour
	forgotFloor    = 500 * time.Millisecond
	invitationTTL  = 7 * 24 * time.Hour
	recoveryCodesN = 10
	maxEmailLen    = 254 // RFC 5321 path limit, the same as the users table
	maxCodeLen     = 64  // one-time and recovery codes are far shorter
)

// Rate-limit rules. Keys are IPs, e-mails, session ids or API-key ids.
var (
	ruleLoginIP      = ratelimit.Rule{Name: "login_ip", Max: 30, Window: 15 * time.Minute}
	ruleLoginEmail   = ratelimit.Rule{Name: "login_email", Max: 10, Window: 15 * time.Minute}
	ruleMFA          = ratelimit.Rule{Name: "mfa", Max: 5, Window: 10 * time.Minute}
	ruleForgotIP     = ratelimit.Rule{Name: "forgot_ip", Max: 10, Window: time.Hour}
	ruleForgotEmail  = ratelimit.Rule{Name: "forgot_email", Max: 3, Window: time.Hour}
	ruleReauth       = ratelimit.Rule{Name: "reauth", Max: 5, Window: 15 * time.Minute}
	ruleRegisterIP   = ratelimit.Rule{Name: "register_ip", Max: 5, Window: time.Hour}
	ruleInvitationIP = ratelimit.Rule{Name: "invitation_ip", Max: 30, Window: time.Hour}
	ruleRevokeKeys   = ratelimit.Rule{Name: "reset_revoke_keys", Max: 30, Window: time.Hour}
	ruleAPIKey       = ratelimit.Rule{Name: "api_key", Max: 600, Window: time.Minute}
)

var errInvalidCredentials = httpx.Unauthorized("invalid_credentials", "e-mail or password is incorrect")

// Service holds the dependencies of every auth handler.
type Service struct {
	Pool    *pgxpool.Pool
	Cfg     *config.Config
	Keys    *security.Keyring
	Limiter ratelimit.Limiter
	Google  GoogleVerifier // nil when Google sign-in is not configured
	Log     *slog.Logger
	Now     func() time.Time

	// local counts second-factor guesses while the shared limiter is unavailable.
	localOnce sync.Once
	local     *ratelimit.Memory
}

func (s *Service) q() *store.Queries { return store.New(s.Pool) }

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// sessionInfo is the raw session behind the request, including MFA-pending sessions that carry no Principal.
type sessionInfo struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	Token      string
	MFAPending bool
}

type ctxKey int

const sessionKey ctxKey = 0

func sessionFrom(ctx context.Context) *sessionInfo {
	s, _ := ctx.Value(sessionKey).(*sessionInfo)
	return s
}

// csrfFor derives the CSRF token from the session token (HMAC-based token pattern): no server state, bound to the
// session, and unforgeable without the HttpOnly session cookie.
func csrfFor(sessionToken string) string {
	mac := hmac.New(sha256.New, []byte(sessionToken))
	mac.Write([]byte("dream-social csrf v1"))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *Service) setSessionCookies(w http.ResponseWriter, token string, expires time.Time) {
	maxAge := int(math.Ceil(time.Until(expires).Seconds()))
	// Secure follows COOKIE_SECURE, which config validation forces to true in production.
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: see above
		Name: SessionCookie, Value: token, Path: "/", MaxAge: maxAge, HttpOnly: true, Secure: s.Cfg.CookieSecure, SameSite: http.SameSiteLaxMode})
	// The CSRF cookie must be readable by JavaScript (double-submit), so HttpOnly is false by design.
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: intentional, see above
		Name: CSRFCookie, Value: csrfFor(token), Path: "/", MaxAge: maxAge, HttpOnly: false, Secure: s.Cfg.CookieSecure, SameSite: http.SameSiteLaxMode})
}

func (s *Service) clearSessionCookies(w http.ResponseWriter) {
	for _, name := range []string{SessionCookie, CSRFCookie} {
		http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: expiring cookies; attributes mirror the originals
			Name: name, Value: "", Path: "/", MaxAge: -1, HttpOnly: name == SessionCookie, Secure: s.Cfg.CookieSecure, SameSite: http.SameSiteLaxMode})
	}
}

// newSession inserts a session row and returns the raw token; callers set cookies only after their transaction commits.
func (s *Service) newSession(ctx context.Context, r *http.Request, q *store.Queries, userID uuid.UUID, method string, mfaPending bool) (string, time.Time, error) {
	token := security.RandomToken(32)
	ttl := s.Cfg.SessionTTL
	if mfaPending {
		ttl = mfaPendingTTL
	}
	exp := s.now().Add(ttl)
	_, err := q.CreateSession(ctx, store.CreateSessionParams{
		UserID: userID, TokenHash: security.HashToken(token), MfaPending: mfaPending, AuthMethod: method,
		UserAgent: truncate(r.UserAgent(), 512), Ip: httpx.ClientIPPtr(ctx), ExpiresAt: exp,
	})
	return token, exp, err
}

// Authenticate resolves the caller from an API key (Authorization: Bearer) or the session cookie, and enforces CSRF
// for cookie-authenticated unsafe requests. Anonymous requests pass through; RequireUser rejects them where needed.
func (s *Service) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if authz := r.Header.Get("Authorization"); authz != "" {
			p, err := s.authenticateAPIKey(ctx, authz, w.Header())
			if err != nil {
				httpx.WriteError(w, r, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(identity.WithPrincipal(ctx, p)))
			return
		}
		// Browsers always send Origin on cross-site unsafe requests; reject foreign origins before touching cookies.
		if o := r.Header.Get("Origin"); o != "" && !isSafeMethod(r.Method) && o != s.Cfg.Origin() {
			httpx.WriteError(w, r, httpx.Forbidden("origin_mismatch", "cross-origin request rejected"))
			return
		}
		c, err := r.Cookie(SessionCookie)
		if err != nil || c.Value == "" {
			next.ServeHTTP(w, r)
			return
		}
		info, p, err := s.resolveSession(ctx, c.Value)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		if info == nil { // unknown, expired or revoked: drop the stale cookie and continue anonymously
			s.clearSessionCookies(w)
			next.ServeHTTP(w, r)
			return
		}
		if !isSafeMethod(r.Method) && !security.EqualConstantTime([]byte(r.Header.Get(CSRFHeader)), []byte(csrfFor(info.Token))) {
			httpx.WriteError(w, r, httpx.Forbidden("csrf_failed", "missing or invalid CSRF token"))
			return
		}
		ctx = context.WithValue(ctx, sessionKey, info)
		if p != nil {
			ctx = identity.WithPrincipal(ctx, p)
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Service) resolveSession(ctx context.Context, token string) (*sessionInfo, *identity.Principal, error) {
	q := s.q()
	row, err := q.GetActiveSessionByTokenHash(ctx, security.HashToken(token))
	if db.IsNotFound(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	now := s.now()
	if row.UserStatus != "active" {
		return nil, nil, nil
	}
	if !row.MfaPending && now.Sub(row.LastSeenAt) > s.Cfg.SessionIdleTTL {
		_, _ = q.RevokeSession(ctx, store.RevokeSessionParams{ID: row.ID, UserID: row.UserID, Reason: ptr("idle_timeout")})
		return nil, nil, nil
	}
	if now.Sub(row.LastSeenAt) > touchInterval {
		_ = q.TouchSession(ctx, row.ID)
	}
	info := &sessionInfo{ID: row.ID, UserID: row.UserID, Token: token, MFAPending: row.MfaPending}
	if row.MfaPending {
		return info, nil, nil
	}
	return info, &identity.Principal{
		Kind: identity.KindUser, UserID: row.UserID, Email: row.UserEmail, DisplayName: row.UserDisplayName,
		Locale: row.UserLocale, Timezone: row.UserTimezone, IsSuperAdmin: row.UserIsSuperAdmin, SessionID: row.ID,
	}, nil
}

// RequireUser rejects anonymous requests (and MFA-pending sessions) with 401.
func (s *Service) RequireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if identity.PrincipalFrom(r.Context()) == nil {
			if si := sessionFrom(r.Context()); si != nil && si.MFAPending {
				httpx.WriteError(w, r, httpx.Unauthorized("mfa_required", "two-factor verification is required"))
				return
			}
			httpx.WriteError(w, r, httpx.Unauthorized("unauthenticated", "sign in required"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireSessionUser allows only browser sessions (not API keys), for account-level endpoints.
func RequireSessionUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p := identity.PrincipalFrom(r.Context()); !p.IsSessionUser() {
			httpx.WriteError(w, r, httpx.Forbidden("session_required", "this endpoint requires a signed-in user, not an API key"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Service) limit(ctx context.Context, rule ratelimit.Rule, key string) error {
	res, err := s.Limiter.Allow(ctx, rule, key)
	if err != nil {
		// Fail open: an unavailable Redis must not lock everyone out. The outage is logged and alerted on.
		s.Log.WarnContext(ctx, "rate limiter unavailable", "rule", rule.Name, "err", err)
		return nil
	}
	if !res.Allowed {
		e := httpx.TooManyRequests("too many attempts, try again later")
		e.RetryAfter = int(math.Ceil(res.RetryAfter.Seconds()))
		return e
	}
	return nil
}

func (s *Service) record(ctx context.Context, q *store.Queries, r *http.Request, e audit.Entry) error {
	return audit.Record(ctx, q, r.UserAgent(), e)
}

// recordBestEffort writes an audit row outside any transaction (failed attempts) and only logs failures.
func (s *Service) recordBestEffort(ctx context.Context, r *http.Request, e audit.Entry) {
	if err := audit.Record(ctx, s.q(), r.UserAgent(), e); err != nil {
		s.Log.ErrorContext(ctx, "audit write failed", "action", e.Action, "err", err)
	}
}

func isSafeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

// NormalizeEmail lower-cases and validates an address; it returns "" for invalid input.
func NormalizeEmail(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if len(s) < 3 || len(s) > 254 {
		return ""
	}
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s || !strings.Contains(s[strings.LastIndexByte(s, '@')+1:], ".") {
		return ""
	}
	return s
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func ptr[T any](v T) *T { return &v }

// contextLike keeps helper signatures short.
type contextLike = context.Context
