package auth

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/oauthserver"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/idempotency"
	"github.com/kittithon-p/dream-social/internal/platform/mail"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace/slug"
)

// PublicRoutes mounts the endpoints that work without a full session.
func (s *Service) PublicRoutes(r chi.Router) {
	r.Get("/auth/config", httpx.Handle(s.handleConfig))
	r.Post("/auth/login", httpx.Handle(s.handleLogin))
	r.Post("/auth/mfa/verify", httpx.Handle(s.handleMFAVerify))
	r.Post("/auth/logout", httpx.Handle(s.handleLogout))
	r.Post("/auth/register", httpx.Handle(s.handleRegister))
	r.Post("/auth/register/verify", httpx.Handle(s.handleRegisterVerify))
	r.Get("/auth/register/lookup", httpx.Handle(s.handleRegisterLookup))
	r.Post("/auth/password/forgot", httpx.Handle(s.handleForgotPassword))
	r.Post("/auth/password/reset", httpx.Handle(s.handleResetPassword))
	r.Post("/auth/password/reset/revoke-keys", httpx.Handle(s.handleResetRevokeKeys))
	r.Get("/auth/google/start", s.handleGoogleStart)
	r.Get("/auth/google/callback", s.handleGoogleCallback)
	r.Get("/invitations/lookup", httpx.Handle(s.handleInvitationLookup))
	r.Post("/invitations/accept", httpx.Handle(s.handleInvitationAccept))
}

func (s *Service) handleConfig(w http.ResponseWriter, _ *http.Request) error {
	httpx.Data(w, http.StatusOK, map[string]bool{"google_enabled": s.Google != nil, "signup_enabled": s.Cfg.AllowSignup})
	return nil
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (s *Service) handleLogin(w http.ResponseWriter, r *http.Request) error {
	var req loginRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	v := httpx.Validation{}
	v.Check(email != "", "email", "required")
	// Refused before it is used as a limiter key or written to the audit log.
	v.Check(len(email) <= maxEmailLen, "email", "too long")
	v.Check(req.Password != "", "password", "required")
	v.Check(len(req.Password) <= 1024, "password", "too long")
	if err := v.Err(); err != nil {
		return err
	}
	ctx := r.Context()
	if err := s.limit(ctx, ruleLoginIP, httpx.RateKey(ctx)); err != nil {
		return err
	}
	if err := s.limit(ctx, ruleLoginEmail, email); err != nil {
		return err
	}
	u, err := s.q().GetUserByEmail(ctx, email)
	if db.IsNotFound(err) || (err == nil && u.PasswordHash == nil) {
		if err := security.BurnPasswordCheck(ctx, req.Password); err != nil {
			return err
		}
		var actor *uuid.UUID
		if err == nil {
			actor = &u.ID
		}
		s.recordBestEffort(ctx, r, audit.Entry{Action: "auth.login_failed", ActorUserID: actor, Metadata: map[string]any{"email": email, "reason": "unknown_or_passwordless"}})
		return errInvalidCredentials
	}
	if err != nil {
		return err
	}
	ok, rehash, err := security.VerifyPassword(ctx, *u.PasswordHash, req.Password)
	if err != nil {
		return err
	}
	if !ok {
		s.recordBestEffort(ctx, r, audit.Entry{Action: "auth.login_failed", ActorUserID: &u.ID, TargetType: "user", TargetID: u.ID.String(), Metadata: map[string]any{"reason": "bad_password"}})
		return errInvalidCredentials
	}
	if u.Status != "active" {
		return httpx.Forbidden("account_disabled", "this account is disabled")
	}
	// With 2FA on, the password alone does not clear the limit: that happens after the second factor.
	if u.TotpEnabledAt == nil {
		_ = s.Limiter.Reset(ctx, ruleLoginEmail, email)
	}
	if rehash {
		if h, err := security.HashPassword(ctx, req.Password); err == nil {
			_ = s.q().RehashUserPassword(ctx, store.RehashUserPasswordParams{ID: u.ID, PasswordHash: &h})
		}
	}
	mfa := u.TotpEnabledAt != nil
	var token string
	var exp time.Time
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		var err error
		if token, exp, err = s.newSession(ctx, r, q, u.ID, "password", mfa); err != nil {
			return err
		}
		action := "auth.login"
		if mfa {
			action = "auth.mfa_challenge"
		} else if err := q.TouchUserLogin(ctx, u.ID); err != nil {
			return err
		}
		return s.record(ctx, q, r, audit.Entry{Action: action, ActorUserID: &u.ID, TargetType: "user", TargetID: u.ID.String(), Metadata: map[string]any{"method": "password"}})
	})
	if err != nil {
		return err
	}
	if mfa {
		s.setSessionCookies(w, token, exp)
		httpx.Data(w, http.StatusOK, map[string]any{"mfa_required": true})
		return nil
	}
	user, err := userDTO(ctx, s.q(), u)
	if err != nil {
		return err
	}
	s.setSessionCookies(w, token, exp)
	httpx.Data(w, http.StatusOK, map[string]any{"mfa_required": false, "user": user})
	return nil
}

type mfaRequest struct {
	Code         string `json:"code"`
	RecoveryCode string `json:"recovery_code"`
}

func (s *Service) handleMFAVerify(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	si := sessionFrom(ctx)
	if si == nil || !si.MFAPending {
		return httpx.Unauthorized("mfa_session_missing", "sign in again to continue")
	}
	var req mfaRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	if (req.Code == "") == (req.RecoveryCode == "") {
		return httpx.Validation{"code": "provide either code or recovery_code"}.Err()
	}
	if len(req.Code) > maxCodeLen || len(req.RecoveryCode) > maxCodeLen {
		return httpx.Validation{"code": "too long"}.Err()
	}
	revoke := func(err error) error {
		_, _ = s.q().RevokeSession(ctx, store.RevokeSessionParams{ID: si.ID, UserID: si.UserID, Reason: ptr("mfa_rate_limited")})
		s.clearSessionCookies(w)
		return err
	}
	if err := s.limit(ctx, ruleMFA, si.ID.String()); err != nil {
		return revoke(err)
	}
	if err := s.limitSecondFactor(ctx, rulesMFASignIn, si.UserID.String()); err != nil {
		s.alertSecondFactor(ctx, r, si.UserID)
		return revoke(err)
	}
	u, err := s.q().GetUserByID(ctx, si.UserID)
	if err != nil {
		return err
	}
	ok, method, err := s.verifySecondFactor(r, s.q(), u, req.Code, req.RecoveryCode)
	if err != nil {
		return err
	}
	if !ok {
		s.recordBestEffort(ctx, r, audit.Entry{Action: "auth.mfa_failed", ActorUserID: &u.ID, TargetType: "user", TargetID: u.ID.String()})
		return httpx.Unauthorized("invalid_code", "the verification code is invalid or already used")
	}
	token := security.RandomToken(32)
	exp := s.now().Add(s.Cfg.SessionTTL)
	var user UserDTO
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		var err error
		if user, err = userDTO(ctx, q, u); err != nil {
			return err
		}
		if err := q.CompleteSessionMFA(ctx, store.CompleteSessionMFAParams{ID: si.ID, TokenHash: security.HashToken(token), ExpiresAt: exp}); err != nil {
			return err
		}
		if err := q.TouchUserLogin(ctx, u.ID); err != nil {
			return err
		}
		return s.record(ctx, q, r, audit.Entry{Action: "auth.login", ActorUserID: &u.ID, TargetType: "user", TargetID: u.ID.String(), Metadata: map[string]any{"second_factor": method}})
	})
	if err != nil {
		return err
	}
	s.resetLimits(ctx, rulesMFASignIn, u.ID.String())
	_ = s.Limiter.Reset(ctx, ruleLoginEmail, u.Email)
	s.setSessionCookies(w, token, exp)
	httpx.Data(w, http.StatusOK, map[string]any{"user": user})
	return nil
}

// verifySecondFactor checks a TOTP code (with replay protection) or burns one recovery code.
func (s *Service) verifySecondFactor(r *http.Request, q *store.Queries, u store.User, code, recovery string) (bool, string, error) {
	ctx := r.Context()
	if u.TotpSecretEnc == nil || u.TotpEnabledAt == nil {
		return false, "", nil
	}
	if code != "" {
		secret, err := s.Keys.Decrypt(*u.TotpSecretEnc, totpAAD(u.ID))
		if err != nil {
			return false, "", err
		}
		step, ok := security.VerifyTOTP(string(secret), code, s.now())
		if !ok {
			return false, "", nil
		}
		n, err := q.AdvanceTOTPStep(ctx, store.AdvanceTOTPStepParams{ID: u.ID, Step: step})
		return n == 1, "totp", err
	}
	codes, err := q.ListUnusedRecoveryCodes(ctx, u.ID)
	if err != nil {
		return false, "", err
	}
	normalized := security.NormalizeRecoveryCode(recovery)
	for _, c := range codes {
		ok, _, err := security.VerifyPassword(ctx, c.CodeHash, normalized)
		if errors.Is(err, security.ErrBusy) {
			return false, "", err
		}
		if ok {
			n, err := q.MarkRecoveryCodeUsed(ctx, c.ID)
			return n == 1, "recovery_code", err
		}
	}
	return false, "", nil
}

func totpAAD(userID uuid.UUID) string { return "user:" + userID.String() + ":totp" }

func (s *Service) handleLogout(w http.ResponseWriter, r *http.Request) error {
	if si := sessionFrom(r.Context()); si != nil {
		if _, err := s.q().RevokeSession(r.Context(), store.RevokeSessionParams{ID: si.ID, UserID: si.UserID, Reason: ptr("logout")}); err != nil {
			return err
		}
		s.recordBestEffort(r.Context(), r, audit.Entry{Action: "auth.logout", ActorUserID: &si.UserID, TargetType: "session", TargetID: si.ID.String()})
	}
	s.clearSessionCookies(w)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// CreateWorkspaceWithOwner creates a workspace and makes userID its owner. Slug collisions get a numeric suffix.
func CreateWorkspaceWithOwner(ctx contextLike, q *store.Queries, name, baseSlug, tz, locale string, userID uuid.UUID) (store.Workspace, error) {
	owner, err := q.GetSystemRoleByKey(ctx, rbac.RoleOwner)
	if err != nil {
		return store.Workspace{}, err
	}
	var ws store.Workspace
	for i := 0; ; i++ {
		candidate := slug.WithSuffix(baseSlug, i)
		ws, err = q.CreateWorkspace(ctx, store.CreateWorkspaceParams{Name: name, Slug: candidate, Timezone: tz, Locale: locale, Currency: "USD", CreatedBy: &userID})
		if db.IsNotFound(err) && i < 50 {
			continue // slug taken: try the next suffix
		}
		break
	}
	if err != nil {
		return ws, err
	}
	_, err = q.AddMember(ctx, store.AddMemberParams{WorkspaceID: ws.ID, UserID: userID, RoleID: owner.ID, AllBrands: true})
	return ws, err
}

type forgotRequest struct {
	Email string `json:"email"`
}

// handleForgotPassword always answers 202 so it cannot be used to discover registered addresses.
func (s *Service) handleForgotPassword(w http.ResponseWriter, r *http.Request) error {
	var req forgotRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	if err := s.limit(ctx, ruleForgotIP, httpx.RateKey(ctx)); err != nil {
		return err
	}
	email := NormalizeEmail(req.Email)
	if email == "" {
		return httpx.Validation{"email": "must be a valid e-mail address"}.Err()
	}
	// Every answer takes at least this long, so that the time a known address needs to get its link does not show.
	floor := time.NewTimer(forgotFloor)
	defer floor.Stop()
	accepted := func() error {
		select {
		case <-floor.C:
		case <-ctx.Done():
		}
		httpx.Data(w, http.StatusAccepted, map[string]any{})
		return nil
	}
	if res, err := s.Limiter.Allow(ctx, ruleForgotEmail, email); err == nil && !res.Allowed {
		return accepted()
	}
	u, err := s.q().GetUserByEmail(ctx, email)
	if db.IsNotFound(err) || (err == nil && u.Status != "active") {
		return accepted()
	}
	if err != nil {
		return err
	}
	if err := s.sendPasswordReset(ctx, r, u); err != nil {
		return err
	}
	return accepted()
}

type resetRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

func (s *Service) handleResetPassword(w http.ResponseWriter, r *http.Request) error {
	var req resetRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	if req.Token == "" || len(req.Token) > 200 {
		return httpx.BadRequest("invalid_token", "the reset link is invalid or expired")
	}
	ctx := r.Context()
	if err := s.limit(ctx, ruleForgotIP, httpx.RateKey(ctx)); err != nil {
		return err
	}
	var u store.User
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		tok, err := q.ConsumePasswordResetToken(ctx, security.HashToken(req.Token))
		if db.IsNotFound(err) {
			return httpx.BadRequest("invalid_token", "the reset link is invalid or expired")
		}
		if err != nil {
			return err
		}
		if u, err = q.GetUserByID(ctx, tok.UserID); err != nil {
			return err
		}
		if reason := security.ValidatePassword(req.Password, u.Email); reason != "" {
			return httpx.Validation{"password": reason}.Err() // rolls back: the token stays usable
		}
		hash, err := security.HashPassword(ctx, req.Password)
		if err != nil {
			return err
		}
		if err := q.UpdateUserPassword(ctx, store.UpdateUserPasswordParams{ID: u.ID, PasswordHash: &hash}); err != nil {
			return err
		}
		if _, err := q.RevokeUserSessions(ctx, store.RevokeUserSessionsParams{UserID: u.ID, Reason: ptr("password_reset")}); err != nil {
			return err
		}
		if _, err := oauthserver.RevokeAllForUser(ctx, q, u.ID, "password_reset"); err != nil {
			return err
		}
		if err := q.InvalidateUserResetTokens(ctx, u.ID); err != nil {
			return err
		}
		// An account whose address was never confirmed may have been set up by someone else: its API keys die with the old
		// password. 2FA stays, so that the mailbox alone never opens an account protected by it.
		if u.EmailVerifiedAt == nil {
			if _, err := q.RevokeAPIKeysCreatedBy(ctx, u.ID); err != nil {
				return err
			}
		}
		if err := q.MarkUserEmailVerified(ctx, u.ID); err != nil {
			return err
		}
		if err := s.securityNotice(ctx, q, u, "password_reset"); err != nil {
			return err
		}
		return s.record(ctx, q, r, audit.Entry{Action: "auth.password_reset", ActorUserID: &u.ID, TargetType: "user", TargetID: u.ID.String()})
	})
	if err != nil {
		return err
	}
	// The mailbox is proven and the old password is gone: whoever was guessing has to start again.
	s.resetLimits(ctx, rulesMFASignIn, u.ID.String())
	s.resetLimits(ctx, rulesMFAAction, u.ID.String())
	_ = s.Limiter.Reset(ctx, ruleLoginEmail, u.Email)
	s.clearSessionCookies(w)
	review, err := s.keysAfterReset(r, u.ID)
	if err != nil {
		// The password is changed either way; the keys can also be revoked after signing in.
		s.Log.ErrorContext(ctx, "cannot list API keys after a password reset", "err", err)
	}
	if review != nil {
		idempotency.MarkSensitive(w)
		httpx.Data(w, http.StatusOK, review)
		return nil
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) securityNotice(ctx contextLike, q *store.Queries, u store.User, event string) error {
	loc, err := time.LoadLocation(u.Timezone)
	if err != nil {
		loc = time.UTC
	}
	subject, body := mail.SecurityNotice(u.Locale, u.DisplayName, event, s.now(), loc)
	return outbox.EnqueueEmail(ctx, q, s.Keys, nil, mail.Message{To: u.Email, Subject: subject, Body: body})
}

func validName(s string, max int) bool {
	n := utf8.RuneCountInString(s)
	return n >= 1 && n <= max && !strings.ContainsAny(s, "\r\n\t")
}
