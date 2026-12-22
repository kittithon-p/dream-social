package server_test

import (
	"context"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/auth"
	"github.com/kittithon-p/dream-social/internal/config"
	"github.com/kittithon-p/dream-social/internal/store"
)

const victim = "victim@example.com"

type fakeGoogle struct{ id auth.GoogleIdentity }

func (f fakeGoogle) AuthCodeURL(state, _, _ string) string {
	return "https://google.test/auth?state=" + url.QueryEscape(state)
}
func (f fakeGoogle) Exchange(context.Context, string, string, string) (auth.GoogleIdentity, error) {
	return f.id, nil
}

func signupEnv(t *testing.T) *env {
	g := fakeGoogle{auth.GoogleIdentity{Subject: "g-1", Email: victim, EmailVerified: true, Name: "Victim"}}
	return newEnvWith(t, func(c *config.Config) { c.AllowSignup = true }, g)
}

// googleSignIn runs the round trip and returns where the browser is sent afterwards.
func googleSignIn(c *client) string {
	c.t.Helper()
	start := c.do("GET", "/api/v1/auth/google/start", nil).expect(c.t, 302)
	to, _ := url.Parse(start.Header.Get("Location"))
	return c.do("GET", "/api/v1/auth/google/callback?code=x&state="+url.QueryEscape(to.Query().Get("state")), nil).expect(c.t, 302).Header.Get("Location")
}

func signupBody(token string) map[string]string {
	return map[string]string{"token": token, "password": testPassword, "display_name": "Victim", "workspace_name": "Mine"}
}

func count(e *env, query string) (n int) {
	e.t.Helper()
	if err := e.pool.QueryRow(context.Background(), query).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// Registering somebody else's address must leave the person who does it with nothing.
func TestSignupNeedsTheMailbox(t *testing.T) {
	e := signupEnv(t)
	attacker := e.client()
	attacker.do("POST", "/api/v1/auth/register", map[string]string{"email": victim}).expect(t, 202)
	if n := count(e, "SELECT count(*) FROM users"); n != 0 {
		t.Fatalf("%d accounts before the address was confirmed", n)
	}
	token := tokenFrom(t, e.lastEmail(victim))
	owner := e.client()
	// A rejected form keeps the link usable.
	// The page can show whose account it is, without using the link up.
	if got := data[map[string]string](t, owner.do("GET", "/api/v1/auth/register/lookup?token="+url.QueryEscape(token), nil).expect(t, 200)); got["email"] != victim {
		t.Fatalf("lookup = %v", got)
	}
	owner.do("GET", "/api/v1/auth/register/lookup?token=nope", nil).expectErr(t, 400, "invalid_token")
	bad := signupBody(token)
	bad["password"] = "short"
	owner.do("POST", "/api/v1/auth/register/verify", bad).expectErr(t, 422, "validation_failed")

	// Two requests with one link make one account.
	var wg sync.WaitGroup
	status := make([]int, 2)
	clients := []*client{owner, e.client()}
	for i := range clients {
		wg.Add(1)
		go func() {
			defer wg.Done()
			status[i] = clients[i].do("POST", "/api/v1/auth/register/verify", signupBody(token)).Status
		}()
	}
	wg.Wait()
	if status[0]+status[1] != 201+400 {
		t.Fatalf("statuses = %v, want one 201 and one 400", status)
	}
	if n := count(e, "SELECT count(*) FROM users WHERE email_verified_at IS NOT NULL"); n != 1 {
		t.Fatalf("%d verified accounts, want 1", n)
	}
	attacker.do("GET", "/api/v1/me", nil).expectErr(t, 401, "unauthenticated")

	// An address with an account gets the same answer and a mail without a link to set a password for it.
	e.client().do("POST", "/api/v1/auth/register", map[string]string{"email": victim}).expect(t, 202)
	if body := e.lastEmail(victim).Body; !strings.Contains(body, "/forgot-password") || strings.Contains(body, "token=") {
		t.Fatalf("mail for an existing account: %s", body)
	}
}

// legacyUnverified is an account created by the old sign-up: a password somebody chose, an address nobody confirmed,
// with a session and an API key.
func legacyUnverified(e *env) (*client, store.User) {
	e.t.Helper()
	u, ws := e.createUser(victim, "Somebody", "Theirs")
	intruder := e.login(victim, testPassword)
	intruder.do("POST", wsPath(ws, "/api-keys"), map[string]any{"name": "k", "scopes": []string{"posts.read"}}).expect(e.t, 201)
	if _, err := e.pool.Exec(context.Background(), "UPDATE users SET email_verified_at = NULL, totp_secret_enc = 'v1:x', totp_enabled_at = now() WHERE id = $1", u.ID); err != nil {
		e.t.Fatal(err)
	}
	return intruder, u
}

func TestGoogleDoesNotLinkAnUnconfirmedAccount(t *testing.T) {
	e := signupEnv(t)
	intruder, _ := legacyUnverified(e)
	owner := e.client()
	if to := googleSignIn(owner); !strings.Contains(to, "error=account_unverified") {
		t.Fatalf("redirected to %s", to)
	}
	owner.do("GET", "/api/v1/me", nil).expectErr(t, 401, "unauthenticated")
	if n := count(e, "SELECT count(*) FROM oauth_identities"); n != 0 {
		t.Fatal("the Google identity was linked")
	}

	// The mailbox owner takes the account over: sessions and keys die, 2FA stays.
	owner.do("POST", "/api/v1/auth/password/reset", map[string]string{"token": tokenFrom(t, e.lastEmail(victim)), "password": testPassword + " again"}).expect(t, 204)
	intruder.do("GET", "/api/v1/me", nil).expectErr(t, 401, "unauthenticated")
	if n := count(e, "SELECT count(*) FROM api_keys WHERE revoked_at IS NULL"); n != 0 {
		t.Fatalf("%d API keys survived", n)
	}
	if n := count(e, "SELECT count(*) FROM users WHERE totp_enabled_at IS NOT NULL AND email_verified_at IS NOT NULL"); n != 1 {
		t.Fatal("2FA was removed or the address not marked confirmed")
	}
	if to := googleSignIn(e.client()); !strings.HasPrefix(to, "/login/mfa") {
		t.Fatalf("redirected to %s, want the second factor", to)
	}
}

// The answer for an address without an account must not come back sooner than for one with an account.
func TestForgottenPasswordAnswersInConstantTime(t *testing.T) {
	e := newEnv(t)
	e.createUser(ownerEmail, "Owner", "")
	for _, email := range []string{ownerEmail, "nobody@example.com"} {
		start := time.Now()
		e.client().do("POST", "/api/v1/auth/password/forgot", map[string]string{"email": email}).expect(t, 202)
		if took := time.Since(start); took < 500*time.Millisecond {
			t.Errorf("%s answered after %s", email, took)
		}
	}
}

func TestSignupDisabledByDefault(t *testing.T) {
	e := newEnv(t)
	e.client().do("POST", "/api/v1/auth/register", map[string]string{"email": victim}).expectErr(t, 403, "signup_disabled")
	e.client().do("POST", "/api/v1/auth/register/verify", signupBody("x")).expectErr(t, 403, "signup_disabled")
}

func TestOperatorCanResetTwoFactor(t *testing.T) {
	e := newEnv(t)
	enableTOTP(e)
	s := &auth.Service{Pool: e.pool, Cfg: &config.Config{}, Keys: e.keys}
	if err := s.ResetTwoFactor(context.Background(), ownerEmail); err != nil {
		t.Fatal(err)
	}
	e.login(ownerEmail, testPassword) // no second factor asked any more
	if n := count(e, "SELECT count(*) FROM audit_logs WHERE action = 'user.2fa_reset_by_operator'"); n != 1 {
		t.Fatalf("audit rows = %d", n)
	}
}
