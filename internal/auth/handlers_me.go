package auth

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/branding"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/oauthserver"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/idempotency"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/store"
)

// MeRoutes mounts account endpoints; they require a browser session (API keys cannot change account security).
func (s *Service) MeRoutes(r chi.Router) {
	r.Get("/me", httpx.Handle(s.handleMe))
	r.Group(func(r chi.Router) {
		r.Use(RequireSessionUser)
		r.Patch("/me", httpx.Handle(s.handleUpdateMe))
		r.Post("/me/password", httpx.Handle(s.handleChangePassword))
		r.Get("/me/sessions", httpx.Handle(s.handleListSessions))
		r.Delete("/me/sessions/{sessionID}", httpx.Handle(s.handleRevokeSession))
		r.Post("/me/sessions/revoke-others", httpx.Handle(s.handleRevokeOtherSessions))
		r.Post("/me/2fa/setup", httpx.Handle(s.handleTOTPSetup))
		r.Post("/me/2fa/enable", httpx.Handle(s.handleTOTPEnable))
		r.Post("/me/2fa/disable", httpx.Handle(s.handleTOTPDisable))
		r.Post("/me/2fa/recovery-codes", httpx.Handle(s.handleRegenerateRecoveryCodes))
	})
}

type workspaceSummary struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Slug     string    `json:"slug"`
	Timezone string    `json:"timezone"`
	RoleKey  string    `json:"role_key"`
	RoleName string    `json:"role_name"`
}

func (s *Service) handleMe(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := identity.PrincipalFrom(ctx)
	q := s.q()
	u, err := q.GetUserByID(ctx, p.UserID)
	if err != nil {
		return err
	}
	workspaces := []workspaceSummary{}
	if p.IsAPIKey() {
		ws, err := q.GetWorkspace(ctx, p.APIKeyWorkspaceID)
		if err != nil {
			return err
		}
		workspaces = append(workspaces, workspaceSummary{ID: ws.ID, Name: ws.Name, Slug: ws.Slug, Timezone: ws.Timezone, RoleKey: "api_key", RoleName: p.APIKeyName})
	} else {
		rows, err := q.ListWorkspacesForUser(ctx, p.UserID)
		if err != nil {
			return err
		}
		for _, w := range rows {
			workspaces = append(workspaces, workspaceSummary{ID: w.ID, Name: w.Name, Slug: w.Slug, Timezone: w.Timezone, RoleKey: w.RoleKey, RoleName: w.RoleName})
		}
	}
	user, err := userDTO(ctx, q, u)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, map[string]any{"user": user, "workspaces": workspaces})
	return nil
}

type updateMeRequest struct {
	DisplayName *string `json:"display_name"`
	Locale      *string `json:"locale"`
	Timezone    *string `json:"timezone"`
}

func (s *Service) handleUpdateMe(w http.ResponseWriter, r *http.Request) error {
	var req updateMeRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	p := identity.PrincipalFrom(ctx)
	u, err := s.q().GetUserByID(ctx, p.UserID)
	if err != nil {
		return err
	}
	arg := store.UpdateUserProfileParams{ID: u.ID, DisplayName: u.DisplayName, Locale: u.Locale, Timezone: u.Timezone}
	v := httpx.Validation{}
	if req.DisplayName != nil {
		arg.DisplayName = strings.TrimSpace(*req.DisplayName)
		v.Check(validName(arg.DisplayName, 120), "display_name", "must be 1-120 characters")
	}
	if req.Locale != nil {
		arg.Locale = *req.Locale
		code, ok := locales.ResolveEnabled(arg.Locale)
		v.Check(ok, "locale", "must be one of the supported languages")
		arg.Locale = code
	}
	if req.Timezone != nil {
		arg.Timezone = *req.Timezone
		v.Check(ValidTimezone(arg.Timezone), "timezone", "must be an IANA time zone such as Asia/Bangkok")
	}
	if err := v.Err(); err != nil {
		return err
	}
	var out UserDTO
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		u, err := q.UpdateUserProfile(ctx, arg)
		if err != nil {
			return err
		}
		if out, err = userDTO(ctx, q, u); err != nil {
			return err
		}
		return s.record(ctx, q, r, audit.Entry{Action: "user.update_profile", TargetType: "user", TargetID: u.ID.String()})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, map[string]any{"user": out})
	return nil
}

// ValidTimezone reports whether tz is a loadable IANA zone name (and not the ambiguous "Local").
func ValidTimezone(tz string) bool {
	if tz == "" || tz == "Local" || len(tz) > 64 {
		return false
	}
	_, err := time.LoadLocation(tz)
	return err == nil
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (s *Service) handleChangePassword(w http.ResponseWriter, r *http.Request) error {
	var req changePasswordRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	p := identity.PrincipalFrom(ctx)
	u, err := s.reauthenticate(r, p.UserID, req.CurrentPassword, true)
	if err != nil {
		return err
	}
	if reason := security.ValidatePassword(req.NewPassword, u.Email); reason != "" {
		return httpx.Validation{"new_password": reason}.Err()
	}
	hash, err := security.HashPassword(ctx, req.NewPassword)
	if err != nil {
		return err
	}
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		if err := q.UpdateUserPassword(ctx, store.UpdateUserPasswordParams{ID: u.ID, PasswordHash: &hash}); err != nil {
			return err
		}
		if _, err := q.RevokeUserSessions(ctx, store.RevokeUserSessionsParams{UserID: u.ID, Reason: ptr("password_changed"), ExceptID: &p.SessionID}); err != nil {
			return err
		}
		if _, err := oauthserver.RevokeAllForUser(ctx, q, u.ID, "password_changed"); err != nil {
			return err
		}
		if err := s.securityNotice(ctx, q, u, "password_changed"); err != nil {
			return err
		}
		if err := s.record(ctx, q, r, audit.Entry{Action: "user.password_change", TargetType: "user", TargetID: u.ID.String()}); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

// reauthenticate re-checks the password of the signed-in user before sensitive changes. requirePassword=false allows
// passwordless (Google-only) accounts to proceed when they have no password at all.
func (s *Service) reauthenticate(r *http.Request, userID uuid.UUID, password string, requirePassword bool) (store.User, error) {
	ctx := r.Context()
	if err := s.limit(ctx, ruleReauth, userID.String()); err != nil {
		return store.User{}, err
	}
	u, err := s.q().GetUserByID(ctx, userID)
	if err != nil {
		return u, err
	}
	if u.PasswordHash == nil {
		if requirePassword {
			return u, httpx.BadRequest("no_password", "this account signs in with Google and has no password; use password reset to create one")
		}
		return u, nil
	}
	ok, _, err := security.VerifyPassword(ctx, *u.PasswordHash, password)
	if err != nil {
		return u, err
	}
	if !ok {
		s.recordBestEffort(ctx, r, audit.Entry{Action: "user.reauth_failed", TargetType: "user", TargetID: u.ID.String()})
		return u, httpx.Validation{"current_password": "incorrect password"}.Err()
	}
	return u, nil
}

func (s *Service) handleListSessions(w http.ResponseWriter, r *http.Request) error {
	p := identity.PrincipalFrom(r.Context())
	rows, err := s.q().ListUserSessions(r.Context(), p.UserID)
	if err != nil {
		return err
	}
	out := make([]SessionDTO, 0, len(rows))
	for _, row := range rows {
		out = append(out, toSessionDTO(row, p.SessionID))
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func (s *Service) handleRevokeSession(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(chi.URLParam(r, "sessionID"))
	if err != nil {
		return httpx.NotFound("session not found")
	}
	ctx := r.Context()
	p := identity.PrincipalFrom(ctx)
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		n, err := q.RevokeSession(ctx, store.RevokeSessionParams{ID: id, UserID: p.UserID, Reason: ptr("revoked_by_user")})
		if err != nil {
			return err
		}
		if n == 0 {
			return httpx.NotFound("session not found")
		}
		if id == p.SessionID {
			s.clearSessionCookies(w)
		}
		if err := s.record(ctx, q, r, audit.Entry{Action: "user.session_revoke", TargetType: "session", TargetID: id.String()}); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

func (s *Service) handleRevokeOtherSessions(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := identity.PrincipalFrom(ctx)
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		n, err := q.RevokeUserSessions(ctx, store.RevokeUserSessionsParams{UserID: p.UserID, Reason: ptr("revoked_by_user"), ExceptID: &p.SessionID})
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, r, audit.Entry{Action: "user.sessions_revoke_others", TargetType: "user", TargetID: p.UserID.String(), Metadata: map[string]any{"revoked": n}}); err != nil {
			return err
		}
		httpx.Data(w, http.StatusOK, map[string]int64{"revoked": n})
		return nil
	})
}

// handleTOTPSetup creates a new (not yet enabled) secret. It refuses while 2FA is enabled: disable first.
func (s *Service) handleTOTPSetup(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := identity.PrincipalFrom(ctx)
	u, err := s.q().GetUserByID(ctx, p.UserID)
	if err != nil {
		return err
	}
	if u.TotpEnabledAt != nil {
		return httpx.Conflict("totp_already_enabled", "two-factor authentication is already enabled")
	}
	secret := security.NewTOTPSecret()
	enc, err := s.Keys.Encrypt([]byte(secret), totpAAD(u.ID))
	if err != nil {
		return err
	}
	if err := s.q().SetUserTOTPSecret(ctx, store.SetUserTOTPSecretParams{ID: u.ID, TotpSecretEnc: &enc}); err != nil {
		return err
	}
	idempotency.MarkSensitive(w)
	httpx.Data(w, http.StatusOK, map[string]string{"secret": secret, "otpauth_url": security.TOTPURL(branding.Name(), u.Email, secret)})
	return nil
}

type codeRequest struct {
	Code     string `json:"code"`
	Password string `json:"password"`
}

func (s *Service) handleTOTPEnable(w http.ResponseWriter, r *http.Request) error {
	var req codeRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	p := identity.PrincipalFrom(ctx)
	if err := s.limit(ctx, ruleMFA, "enable:"+p.UserID.String()); err != nil {
		return err
	}
	u, err := s.q().GetUserByID(ctx, p.UserID)
	if err != nil {
		return err
	}
	if u.TotpEnabledAt != nil {
		return httpx.Conflict("totp_already_enabled", "two-factor authentication is already enabled")
	}
	if u.TotpSecretEnc == nil {
		return httpx.Conflict("totp_not_setup", "call /me/2fa/setup first")
	}
	secret, err := s.Keys.Decrypt(*u.TotpSecretEnc, totpAAD(u.ID))
	if err != nil {
		return err
	}
	step, ok := security.VerifyTOTP(string(secret), req.Code, s.now())
	if !ok {
		return httpx.Validation{"code": "invalid code"}.Err()
	}
	codes := security.NewRecoveryCodes(recoveryCodesN)
	var at *time.Time
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		if err := q.EnableUserTOTP(ctx, store.EnableUserTOTPParams{ID: u.ID, TotpLastStep: step}); err != nil {
			return err
		}
		if at, err = replaceRecoveryCodes(r, q, u.ID, codes); err != nil {
			return err
		}
		if err := s.securityNotice(ctx, q, u, "two_factor_enabled"); err != nil {
			return err
		}
		return s.record(ctx, q, r, audit.Entry{Action: "user.2fa_enable", TargetType: "user", TargetID: u.ID.String()})
	})
	if err != nil {
		return err
	}
	idempotency.MarkSensitive(w)
	httpx.Data(w, http.StatusOK, map[string]any{"recovery_codes": codes, "recovery_codes_at": at})
	return nil
}

// replaceRecoveryCodes stores new codes instead of the old ones and returns when that was.
func replaceRecoveryCodes(r *http.Request, q *store.Queries, userID uuid.UUID, codes []string) (*time.Time, error) {
	if err := q.DeleteRecoveryCodes(r.Context(), userID); err != nil {
		return nil, err
	}
	for _, c := range codes {
		h, err := security.HashPassword(r.Context(), c)
		if err != nil {
			return nil, err
		}
		if err := q.InsertRecoveryCode(r.Context(), store.InsertRecoveryCodeParams{UserID: userID, CodeHash: h}); err != nil {
			return nil, err
		}
	}
	return recoveryCodesAt(r.Context(), q, userID)
}

// handleTOTPDisable requires both the password (when the account has one) and a current code.
func (s *Service) handleTOTPDisable(w http.ResponseWriter, r *http.Request) error {
	var req codeRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	p := identity.PrincipalFrom(ctx)
	u, err := s.reauthenticate(r, p.UserID, req.Password, false)
	if err != nil {
		return err
	}
	if u.TotpEnabledAt == nil {
		return httpx.Conflict("totp_not_enabled", "two-factor authentication is not enabled")
	}
	if err := s.limitSecondFactor(ctx, rulesMFAAction, u.ID.String()); err != nil {
		return err
	}
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		ok, _, err := s.verifySecondFactor(r, q, u, req.Code, "")
		if err != nil {
			return err
		}
		if !ok {
			return httpx.Validation{"code": "invalid code"}.Err()
		}
		if err := q.DisableUserTOTP(ctx, u.ID); err != nil {
			return err
		}
		if err := q.DeleteRecoveryCodes(ctx, u.ID); err != nil {
			return err
		}
		if _, err := oauthserver.RevokeAllForUser(ctx, q, u.ID, "2fa_disabled"); err != nil {
			return err
		}
		if err := s.securityNotice(ctx, q, u, "two_factor_disabled"); err != nil {
			return err
		}
		if err := s.record(ctx, q, r, audit.Entry{Action: "user.2fa_disable", TargetType: "user", TargetID: u.ID.String()}); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

func (s *Service) handleRegenerateRecoveryCodes(w http.ResponseWriter, r *http.Request) error {
	var req codeRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	p := identity.PrincipalFrom(ctx)
	if err := s.limitSecondFactor(ctx, rulesMFAAction, p.UserID.String()); err != nil {
		return err
	}
	u, err := s.q().GetUserByID(ctx, p.UserID)
	if err != nil {
		return err
	}
	if u.TotpEnabledAt == nil {
		return httpx.Conflict("totp_not_enabled", "two-factor authentication is not enabled")
	}
	codes := security.NewRecoveryCodes(recoveryCodesN)
	var at *time.Time
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		ok, _, err := s.verifySecondFactor(r, q, u, req.Code, "")
		if err != nil {
			return err
		}
		if !ok {
			return httpx.Validation{"code": "invalid code"}.Err()
		}
		if at, err = replaceRecoveryCodes(r, q, u.ID, codes); err != nil {
			return err
		}
		return s.record(ctx, q, r, audit.Entry{Action: "user.2fa_recovery_regenerate", TargetType: "user", TargetID: u.ID.String()})
	})
	if err != nil {
		return err
	}
	idempotency.MarkSensitive(w)
	httpx.Data(w, http.StatusOK, map[string]any{"recovery_codes": codes, "recovery_codes_at": at})
	return nil
}
