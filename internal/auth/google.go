package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace/slug"
)

// GoogleIdentity is the verified subset of a Google ID token.
type GoogleIdentity struct {
	Subject       string
	Email         string
	EmailVerified bool
	Name          string
	HostedDomain  string
}

// GoogleVerifier abstracts the OpenID Connect round trip so handlers can be tested without Google.
type GoogleVerifier interface {
	AuthCodeURL(state, nonce, pkceVerifier string) string
	Exchange(ctx context.Context, code, pkceVerifier, nonce string) (GoogleIdentity, error)
}

// OIDCGoogle is the production verifier (authorization code flow + PKCE, ID token signature/audience/nonce checks).
type OIDCGoogle struct {
	cfg      oauth2.Config
	verifier *oidc.IDTokenVerifier
}

// NewOIDCGoogle discovers Google's OIDC configuration.
func NewOIDCGoogle(ctx context.Context, clientID, clientSecret, redirectURL string) (*OIDCGoogle, error) {
	provider, err := oidc.NewProvider(ctx, "https://accounts.google.com")
	if err != nil {
		return nil, fmt.Errorf("google oidc discovery: %w", err)
	}
	return &OIDCGoogle{
		cfg:      oauth2.Config{ClientID: clientID, ClientSecret: clientSecret, RedirectURL: redirectURL, Endpoint: provider.Endpoint(), Scopes: []string{oidc.ScopeOpenID, "email", "profile"}},
		verifier: provider.Verifier(&oidc.Config{ClientID: clientID}),
	}, nil
}

// AuthCodeURL implements GoogleVerifier.
func (g *OIDCGoogle) AuthCodeURL(state, nonce, pkceVerifier string) string {
	return g.cfg.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(pkceVerifier), oauth2.SetAuthURLParam("prompt", "select_account"))
}

// Exchange implements GoogleVerifier.
func (g *OIDCGoogle) Exchange(ctx context.Context, code, pkceVerifier, nonce string) (GoogleIdentity, error) {
	var id GoogleIdentity
	tok, err := g.cfg.Exchange(ctx, code, oauth2.VerifierOption(pkceVerifier))
	if err != nil {
		return id, fmt.Errorf("token exchange: %w", err)
	}
	raw, ok := tok.Extra("id_token").(string)
	if !ok {
		return id, errors.New("no id_token in token response")
	}
	idTok, err := g.verifier.Verify(ctx, raw)
	if err != nil {
		return id, fmt.Errorf("verify id_token: %w", err)
	}
	if !security.EqualConstantTime([]byte(idTok.Nonce), []byte(nonce)) {
		return id, errors.New("id_token nonce mismatch")
	}
	var claims struct {
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
		HD            string `json:"hd"`
	}
	if err := idTok.Claims(&claims); err != nil {
		return id, err
	}
	return GoogleIdentity{Subject: idTok.Subject, Email: strings.ToLower(claims.Email), EmailVerified: claims.EmailVerified, Name: claims.Name, HostedDomain: claims.HD}, nil
}

type oauthState struct {
	State    string    `json:"s"`
	Nonce    string    `json:"n"`
	Verifier string    `json:"v"`
	Redirect string    `json:"r"`
	Expires  time.Time `json:"e"`
	Timezone string    `json:"z,omitempty"`
}

const oauthAAD = "oauth:google"

func (s *Service) handleGoogleStart(w http.ResponseWriter, r *http.Request) {
	if s.Google == nil {
		http.Redirect(w, r, "/login?error=google_disabled", http.StatusFound)
		return
	}
	st := oauthState{State: security.RandomToken(24), Nonce: security.RandomToken(24), Verifier: oauth2.GenerateVerifier(),
		Redirect: SafeRedirect(r.URL.Query().Get("redirect")), Expires: s.now().Add(10 * time.Minute),
		Timezone: r.URL.Query().Get("timezone")} // the browser's zone, used only when this sign-in creates the account
	raw, _ := json.Marshal(st)
	sealed, err := s.Keys.Encrypt(raw, oauthAAD)
	if err != nil {
		http.Redirect(w, r, "/login?error=oauth_failed", http.StatusFound)
		return
	}
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure follows COOKIE_SECURE (forced true in production by config validation)
		Name: oauthCookie, Value: sealed, Path: "/api/v1/auth/google", MaxAge: 600, HttpOnly: true, Secure: s.Cfg.CookieSecure, SameSite: http.SameSiteLaxMode})
	http.Redirect(w, r, s.Google.AuthCodeURL(st.State, st.Nonce, st.Verifier), http.StatusFound)
}

func (s *Service) handleGoogleCallback(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	fail := func(code string, err error) {
		if err != nil {
			s.Log.WarnContext(ctx, "google sign-in failed", "code", code, "err", err)
		}
		http.Redirect(w, r, "/login?error="+code, http.StatusFound)
	}
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure follows COOKIE_SECURE (forced true in production)
		Name: oauthCookie, Value: "", Path: "/api/v1/auth/google", MaxAge: -1, HttpOnly: true, Secure: s.Cfg.CookieSecure, SameSite: http.SameSiteLaxMode})
	if s.Google == nil {
		fail("google_disabled", nil)
		return
	}
	if e := r.URL.Query().Get("error"); e != "" {
		fail("oauth_denied", nil)
		return
	}
	c, err := r.Cookie(oauthCookie)
	if err != nil {
		fail("oauth_state", err)
		return
	}
	raw, err := s.Keys.Decrypt(c.Value, oauthAAD)
	var st oauthState
	if err != nil || json.Unmarshal(raw, &st) != nil || s.now().After(st.Expires) ||
		!security.EqualConstantTime([]byte(st.State), []byte(r.URL.Query().Get("state"))) {
		fail("oauth_state", err)
		return
	}
	if err := s.limit(ctx, ruleLoginIP, httpx.RateKey(ctx)); err != nil {
		fail("rate_limited", nil)
		return
	}
	gid, err := s.Google.Exchange(ctx, r.URL.Query().Get("code"), st.Verifier, st.Nonce)
	if err != nil {
		fail("oauth_failed", err)
		return
	}
	if !gid.EmailVerified || NormalizeEmail(gid.Email) == "" {
		fail("email_unverified", nil)
		return
	}
	if domains := s.Cfg.Google.AllowedDomains; len(domains) > 0 {
		domain := gid.Email[strings.LastIndexByte(gid.Email, '@')+1:]
		if !slices.Contains(domains, domain) {
			fail("domain_not_allowed", nil)
			return
		}
	}
	var user store.User
	var token string
	var exp time.Time
	var mfa bool
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		var err error
		tz, locale := clientPreferences(r, st.Timezone, "en")
		if !ValidTimezone(tz) {
			tz = "UTC"
		}
		user, err = s.resolveGoogleUser(ctx, q, gid, tz, locale)
		if err != nil {
			return err
		}
		if user.Status != "active" {
			return errAccountDisabled
		}
		mfa = user.TotpEnabledAt != nil
		if token, exp, err = s.newSession(ctx, r, q, user.ID, "google", mfa); err != nil {
			return err
		}
		action := "auth.login"
		if mfa {
			action = "auth.mfa_challenge"
		} else if err := q.TouchUserLogin(ctx, user.ID); err != nil {
			return err
		}
		return s.record(ctx, q, r, audit.Entry{Action: action, ActorUserID: &user.ID, TargetType: "user", TargetID: user.ID.String(), Metadata: map[string]any{"method": "google"}})
	})
	switch {
	case errors.Is(err, errUnverified):
		if res, lerr := s.Limiter.Allow(ctx, ruleForgotEmail, user.Email); lerr != nil || res.Allowed {
			if err := s.sendPasswordReset(ctx, r, user); err != nil {
				fail("oauth_failed", err)
				return
			}
		}
		fail("account_unverified", nil)
		return
	case errors.Is(err, errNoAccount):
		fail("no_account", nil)
		return
	case errors.Is(err, errAccountDisabled):
		fail("account_disabled", nil)
		return
	case err != nil:
		fail("oauth_failed", err)
		return
	}
	s.setSessionCookies(w, token, exp)
	if mfa {
		http.Redirect(w, r, "/login/mfa?next="+url.QueryEscape(st.Redirect), http.StatusFound)
		return
	}
	http.Redirect(w, r, st.Redirect, http.StatusFound)
}

var (
	errNoAccount       = errors.New("no account for this google identity")
	errAccountDisabled = errors.New("account disabled")
	errUnverified      = errors.New("the account for this address is unconfirmed")
)

// resolveGoogleUser finds the linked user, links an existing account with the same verified e-mail, or creates a new
// account when self-service signup is enabled. Otherwise sign-in is invitation-only.
func (s *Service) resolveGoogleUser(ctx context.Context, q *store.Queries, gid GoogleIdentity, tz, locale string) (store.User, error) {
	if link, err := q.GetOAuthIdentity(ctx, store.GetOAuthIdentityParams{Provider: "google", Subject: gid.Subject}); err == nil {
		return q.GetUserByID(ctx, link.UserID)
	} else if !db.IsNotFound(err) {
		return store.User{}, err
	}
	user, err := q.GetUserByEmail(ctx, gid.Email)
	switch {
	case err == nil && user.EmailVerifiedAt == nil:
		// Someone else may have created this account with the address. It is not linked until the owner of the mailbox
		// has taken it over with a password reset.
		return user, errUnverified
	case db.IsNotFound(err) && s.Cfg.AllowSignup:
		name := strings.TrimSpace(gid.Name)
		if !validName(name, 120) {
			name = gid.Email[:strings.IndexByte(gid.Email, '@')]
		}
		user, err = q.CreateUser(ctx, store.CreateUserParams{Email: gid.Email, DisplayName: name, Locale: locale, Timezone: tz, EmailVerifiedAt: ptr(s.now())})
		if err != nil {
			return user, err
		}
		if err := q.DeletePendingSignups(ctx, gid.Email); err != nil {
			return user, err
		}
		wsName := name + " Workspace"
		if _, err := CreateWorkspaceWithOwner(ctx, q, wsName, slug.Make(wsName), tz, locale, user.ID); err != nil {
			return user, err
		}
	case db.IsNotFound(err):
		return user, errNoAccount
	case err != nil:
		return user, err
	}
	if _, err := q.CreateOAuthIdentity(ctx, store.CreateOAuthIdentityParams{UserID: user.ID, Provider: "google", Subject: gid.Subject, Email: gid.Email}); err != nil {
		return user, err
	}
	if err := q.MarkUserEmailVerified(ctx, user.ID); err != nil {
		return user, err
	}
	return user, nil
}
