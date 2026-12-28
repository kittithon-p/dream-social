package auth

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/mail"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace/slug"
)

const signupTTL = 24 * time.Hour

var (
	ruleSignupEmail  = ratelimit.Rule{Name: "signup_email", Max: 3, Window: time.Hour}
	ruleSignupVerify = ratelimit.Rule{Name: "signup_verify_ip", Max: 20, Window: time.Hour}
	ruleSignupLookup = ratelimit.Rule{Name: "signup_lookup_ip", Max: 60, Window: time.Hour}
)

var errSignupDisabled = httpx.Forbidden("signup_disabled", "self-service signup is disabled; ask a workspace owner for an invitation")

type registerRequest struct {
	Email string `json:"email"`
}

// handleRegister starts self-service signup (ALLOW_SIGNUP). It takes only an address and always answers 202: whether
// the address has an account is told to its mailbox, not to the caller. Both cases queue exactly one e-mail.
func (s *Service) handleRegister(w http.ResponseWriter, r *http.Request) error {
	if !s.Cfg.AllowSignup {
		return errSignupDisabled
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
	if email == "" {
		return httpx.Validation{"email": "must be a valid e-mail address"}.Err()
	}
	accepted := func() error { httpx.Data(w, http.StatusAccepted, map[string]any{}); return nil }
	if res, err := s.Limiter.Allow(ctx, ruleSignupEmail, email); err == nil && !res.Allowed {
		return accepted()
	}
	_, locale := clientPreferences(r, "UTC", "en")
	token := security.RandomToken(32)
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		app := s.Cfg.AppURL.String()
		entry := audit.Entry{Action: "auth.register_requested"}
		var msg mail.Message
		u, err := q.GetUserByEmail(ctx, email)
		switch {
		case err == nil:
			msg.Subject, msg.Body = mail.SignupExists(u.Locale, app+"/login", app+"/forgot-password")
			entry.ActorUserID, entry.TargetType, entry.TargetID = &u.ID, "user", u.ID.String()
		case db.IsNotFound(err):
			if err := q.CreatePendingSignup(ctx, store.CreatePendingSignupParams{Email: email, TokenHash: security.HashToken(token), ExpiresAt: s.now().Add(signupTTL)}); err != nil {
				return err
			}
			msg.Subject, msg.Body = mail.Signup(locale, app+"/register/verify?token="+url.QueryEscape(token), signupTTL)
		default:
			return err
		}
		msg.To = email
		if err := outbox.EnqueueEmail(ctx, q, s.Keys, nil, msg); err != nil {
			return err
		}
		return s.record(ctx, q, r, entry)
	})
	if err != nil {
		return err
	}
	return accepted()
}

type registerVerifyRequest struct {
	Token         string `json:"token"`
	Password      string `json:"password"`
	DisplayName   string `json:"display_name"`
	WorkspaceName string `json:"workspace_name"`
}

var errInvalidSignupToken = httpx.BadRequest("invalid_token", "the sign-up link is invalid or expired")

// handleRegisterLookup says which address a sign-up link is for, without using the link up. The confirmation page shows
// it, so that nobody fills in an account for an address that is not theirs.
func (s *Service) handleRegisterLookup(w http.ResponseWriter, r *http.Request) error {
	if !s.Cfg.AllowSignup {
		return errSignupDisabled
	}
	ctx := r.Context()
	if err := s.limit(ctx, ruleSignupLookup, httpx.RateKey(ctx)); err != nil {
		return err
	}
	token := r.URL.Query().Get("token")
	if token == "" || len(token) > 200 {
		return errInvalidSignupToken
	}
	email, err := s.q().GetPendingSignup(ctx, security.HashToken(token))
	if db.IsNotFound(err) {
		return errInvalidSignupToken
	}
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, map[string]any{"email": email})
	return nil
}

// handleRegisterVerify creates the account and its workspace for whoever holds the e-mailed link.
func (s *Service) handleRegisterVerify(w http.ResponseWriter, r *http.Request) error {
	if !s.Cfg.AllowSignup {
		return errSignupDisabled
	}
	ctx := r.Context()
	if err := s.limit(ctx, ruleSignupVerify, httpx.RateKey(ctx)); err != nil {
		return err
	}
	var req registerVerifyRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	if req.Token == "" || len(req.Token) > 200 {
		return errInvalidSignupToken
	}
	name, wsName := strings.TrimSpace(req.DisplayName), strings.TrimSpace(req.WorkspaceName)
	var user store.User
	var token string
	var exp time.Time
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		// A validation error rolls the deletion back, so the link stays usable.
		email, err := q.ConsumePendingSignup(ctx, security.HashToken(req.Token))
		if db.IsNotFound(err) {
			return errInvalidSignupToken
		}
		if err != nil {
			return err
		}
		v := httpx.Validation{}
		if reason := security.ValidatePassword(req.Password, email); reason != "" {
			v.Add("password", reason)
		}
		v.Check(validName(name, 120), "display_name", "must be 1-120 characters")
		v.Check(validName(wsName, 120), "workspace_name", "must be 1-120 characters")
		if err := v.Err(); err != nil {
			return err
		}
		hash, err := security.HashPassword(ctx, req.Password)
		if err != nil {
			return err
		}
		tz, locale := clientPreferences(r, "UTC", "en")
		user, err = q.CreateUser(ctx, store.CreateUserParams{Email: email, PasswordHash: &hash, DisplayName: name, Locale: locale, Timezone: tz, EmailVerifiedAt: ptr(s.now()), PasswordChangedAt: ptr(s.now())})
		if db.IsUniqueViolation(err, "") {
			return httpx.Conflict("email_taken", "an account with this e-mail already exists")
		}
		if err != nil {
			return err
		}
		if err := q.DeletePendingSignups(ctx, email); err != nil {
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
	out, err := userDTO(ctx, s.q(), user)
	if err != nil {
		return err
	}
	s.setSessionCookies(w, token, exp)
	httpx.Data(w, http.StatusCreated, map[string]any{"user": out})
	return nil
}

// sendPasswordReset queues a reset link for an existing account, replacing earlier links.
func (s *Service) sendPasswordReset(ctx context.Context, r *http.Request, u store.User) error {
	token := security.RandomToken(32)
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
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
}
