package auth

import (
	"net/http"
	"net/url"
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
	r.Post("/auth/password/forgot", httpx.Handle(s.handleForgotPassword))
	r.Post("/auth/password/reset", httpx.Handle(s.handleResetPassword))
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
		security.BurnPasswordCheck(req.Password)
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
	ok, rehash, err := security.VerifyPassword(*u.PasswordHash, req.Password)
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
		if h, err := security.HashPassword(req.Password); err == nil {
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
	s.setSessionCookies(w, token, exp)
	if mfa {
		httpx.Data(w, http.StatusOK, map[string]any{"mfa_required": true})
		return nil
	}
	httpx.Data(w, http.StatusOK, map[string]any{"mfa_required": false, "user": ToUserDTO(u)})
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
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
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
	httpx.Data(w, http.StatusOK, map[string]any{"user": ToUserDTO(u)})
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
		if ok, _, _ := security.VerifyPassword(c.CodeHash, normalized); ok {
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

type registerRequest struct {
	Email         string `json:"email"`
	Password      string `json:"password"`
	DisplayName   string `json:"display_name"`
	WorkspaceName string `json:"workspace_name"`
}

// handleRegister is self-service signup, disabled by default for the self-hosted deployment (ALLOW_SIGNUP=false).
func (s *Service) handleRegister(w http.ResponseWriter, r *http.Request) error {
	if !s.Cfg.AllowSignup {
		return httpx.Forbidden("signup_disabled", "self-service signup is disabled; ask a workspace owner for an invitation")
	}
	ctx := r.Context()
	if err := s.limit(ctx, ruleRegisterIP, httpx.RateKey(ctx)); err != nil {
		return err
	}
	var req registerRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	email := NormalizeEmail(req.Email)
	name := strings.TrimSpace(req.DisplayName)
	wsName := strings.TrimSpace(req.WorkspaceName)
	v := httpx.Validation{}
	v.Check(email != "", "email", "must be a valid e-mail address")
	if reason := security.ValidatePassword(req.Password, email); reason != "" {
		v.Add("password", reason)
	}
	v.Check(validName(name, 120), "display_name", "must be 1-120 characters")
	v.Check(validName(wsName, 120), "workspace_name", "must be 1-120 characters")
	if err := v.Err(); err != nil {
		return err
	}
	hash, err := security.HashPassword(req.Password)
	if err != nil {
		return err
	}
	var user store.User
	var token string
	var exp time.Time
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		var err error
		tz, locale := clientPreferences(r, "UTC", "en")
		user, err = q.CreateUser(ctx, store.CreateUserParams{Email: email, PasswordHash: &hash, DisplayName: name, Locale: locale, Timezone: tz, PasswordChangedAt: ptr(s.now())})
		if db.IsUniqueViolation(err, "") {
			return httpx.Conflict("email_taken", "an account with this e-mail already exists")
		}
		if err != nil {
			return err
		}
		ws, err := CreateWorkspaceWithOwner(ctx, q, wsName, slug.Make(wsName), tz, locale, user.ID)
		if err != nil {
			return err
		}
		if token, exp, err = s.newSession(ctx, r, q, user.ID, "password", false); err != nil {
			return err
		}
		return s.record(ctx, q, r, audit.Entry{WorkspaceID: &ws.ID, Action: "auth.register", ActorUserID: &user.ID, TargetType: "user", TargetID: user.ID.String()})
	})
	if err != nil {
		return err
	}
	s.setSessionCookies(w, token, exp)
	httpx.Data(w, http.StatusCreated, map[string]any{"user": ToUserDTO(user)})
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
	accepted := func() error { httpx.Data(w, http.StatusAccepted, map[string]any{}); return nil }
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
	token := security.RandomToken(32)
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		if err := q.InvalidateUserResetTokens(ctx, u.ID); err != nil {
			return err
		}
		if _, err := q.CreatePasswordResetToken(ctx, store.CreatePasswordResetTokenParams{UserID: u.ID, TokenHash: security.HashToken(token), RequestedIp: httpx.ClientIPPtr(ctx), ExpiresAt: s.now().Add(resetTokenTTL)}); err != nil {
			return err
		}
		link := s.Cfg.AppURL.String() + "/reset-password?token=" + url.QueryEscape(token)
		subject, body := mail.PasswordReset(u.Locale, u.DisplayName, link, resetTokenTTL)
		if err := outbox.EnqueueEmail(ctx, q, s.Keys, nil, mail.Message{To: u.Email, Subject: subject, Body: body}); err != nil {
			return err
		}
		return s.record(ctx, q, r, audit.Entry{Action: "auth.password_reset_requested", ActorUserID: &u.ID, TargetType: "user", TargetID: u.ID.String()})
	})
	if err != nil {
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
		hash, err := security.HashPassword(req.Password)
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
