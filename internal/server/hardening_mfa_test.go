package server_test

import (
	"strings"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/platform/security"
)

const ownerEmail = "owner@example.com"

// enableTOTP turns 2FA on for a new user and returns the secret.
func enableTOTP(e *env) string {
	e.t.Helper()
	e.createUser(ownerEmail, "Owner", "WS")
	c := e.login(ownerEmail, testPassword)
	secret := data[map[string]string](e.t, c.do("POST", "/api/v1/me/2fa/setup", nil).expect(e.t, 200))["secret"]
	code, _ := security.TOTPCode(secret, security.TOTPStep(time.Now())-1)
	c.do("POST", "/api/v1/me/2fa/enable", map[string]string{"code": code}).expect(e.t, 200)
	return secret
}

func signInPassword(e *env) *client {
	e.t.Helper()
	c := e.client()
	c.do("POST", "/api/v1/auth/login", map[string]string{"email": ownerEmail, "password": testPassword}).expect(e.t, 200)
	return c
}

func guess(c *client) resp {
	return c.do("POST", "/api/v1/auth/mfa/verify", map[string]string{"recovery_code": "AAAA-AAAA-AAAA"})
}

func TestSecondFactorBudgetFollowsTheUser(t *testing.T) {
	e := newEnv(t)
	secret := enableTOTP(e)
	// Signing in again gives a new session, but not new guesses.
	var c *client
	for i := range 10 {
		if i%4 == 0 {
			c = signInPassword(e)
		}
		guess(c).expectErr(t, 401, "invalid_code")
	}
	c = signInPassword(e)
	code, _ := security.TOTPCode(secret, security.TOTPStep(time.Now())+1)
	c.do("POST", "/api/v1/auth/mfa/verify", map[string]string{"code": code}).expectErr(t, 429, "rate_limited")

	// The owner is told, once.
	if body := e.lastEmail(ownerEmail).Body; !strings.Contains(body, "สองขั้นตอน") {
		t.Fatalf("no second-factor alert: %s", body)
	}

	// A password reset gives the owner a new budget, and 2FA stays on.
	e.client().do("POST", "/api/v1/auth/password/forgot", map[string]string{"email": ownerEmail}).expect(t, 202)
	e.client().do("POST", "/api/v1/auth/password/reset", map[string]string{"token": tokenFrom(t, e.lastEmail(ownerEmail)), "password": testPassword + " again"}).expect(t, 204)
	c = e.client()
	out := data[map[string]any](t, c.do("POST", "/api/v1/auth/login", map[string]string{"email": ownerEmail, "password": testPassword + " again"}).expect(t, 200))
	if out["mfa_required"] != true {
		t.Fatalf("2FA was removed by the reset: %v", out)
	}
	c.do("POST", "/api/v1/auth/mfa/verify", map[string]string{"code": code}).expect(t, 200)
}

func TestCorrectPasswordAloneDoesNotClearTheEmailLimit(t *testing.T) {
	e := newEnv(t)
	enableTOTP(e) // one login happened before 2FA was on, which cleared its own count
	for range 10 {
		signInPassword(e)
	}
	e.client().do("POST", "/api/v1/auth/login", map[string]string{"email": ownerEmail, "password": testPassword}).expectErr(t, 429, "rate_limited")
}
