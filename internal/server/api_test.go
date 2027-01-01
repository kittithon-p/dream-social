package server_test

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/auth"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
)

func TestHealthAndOpenAPI(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	c.do("GET", "/healthz", nil).expect(t, 200)
	r := c.do("GET", "/readyz", nil).expect(t, 200)
	if !strings.Contains(string(r.Body), `"postgres":"up"`) {
		t.Fatalf("readyz: %s", r.Body)
	}
	if r := c.do("GET", "/api/openapi.yaml", nil).expect(t, 200); !strings.HasPrefix(string(r.Body), "openapi: 3.1") {
		t.Fatalf("openapi: %.40s", r.Body)
	}
	c.do("GET", "/api/v1/nope", nil).expectErr(t, 404, "not_found")
	if r.Header.Get("X-Request-ID") == "" || r.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing request id or security headers")
	}
}

func TestLoginSessionLogout(t *testing.T) {
	e := newEnv(t)
	e.createUser("owner@example.com", "เจ้าของ", "SunnyBooks Team")
	anon := e.client()
	anon.do("GET", "/api/v1/me", nil).expectErr(t, 401, "unauthenticated")
	anon.do("POST", "/api/v1/auth/login", map[string]string{"email": "owner@example.com", "password": "wrong password!!"}).expectErr(t, 401, "invalid_credentials")
	// Unknown e-mail gives the identical error (no account enumeration).
	anon.do("POST", "/api/v1/auth/login", map[string]string{"email": "ghost@example.com", "password": "wrong password!!"}).expectErr(t, 401, "invalid_credentials")

	c := e.login("OWNER@example.com ", testPassword)
	me := data[struct {
		User       auth.UserDTO `json:"user"`
		Workspaces []struct {
			RoleKey string `json:"role_key"`
		} `json:"workspaces"`
	}](t, c.do("GET", "/api/v1/me", nil).expect(t, 200))
	if me.User.Email != "owner@example.com" || len(me.Workspaces) != 1 || me.Workspaces[0].RoleKey != rbac.RoleOwner {
		t.Fatalf("me = %+v", me)
	}
	// Timestamps are serialized in UTC (stored as timestamptz, displayed in the user's IANA zone by the client).
	if raw := string(c.do("GET", "/api/v1/me", nil).Body); !strings.Contains(raw, `Z"`) || strings.Contains(raw, "+07:00") {
		t.Fatalf("timestamps not UTC: %s", raw)
	}
	// Session cookie flags.
	var sessionCookie *http.Cookie
	for _, ck := range c.hc.Jar.Cookies(c.base) {
		if ck.Name == auth.SessionCookie {
			sessionCookie = ck
		}
	}
	if sessionCookie == nil {
		t.Fatal("no session cookie")
	}
	// Session tokens are stored hashed, never in clear text.
	var n int
	_ = e.pool.QueryRow(context.Background(), "SELECT count(*) FROM sessions WHERE token_hash = $1", []byte(sessionCookie.Value)).Scan(&n)
	if n != 0 {
		t.Fatal("raw session token stored in database")
	}
	c.do("POST", "/api/v1/auth/logout", nil).expect(t, 204)
	c.do("GET", "/api/v1/me", nil).expectErr(t, 401, "unauthenticated")
}

func TestCSRFAndOriginProtection(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser("owner@example.com", "Owner", "WS")
	c := e.login("owner@example.com", testPassword)
	c.noCSRF = true
	c.do("POST", wsPath(ws, "/brands"), brandBody("SunnyBooks")).expectErr(t, 403, "csrf_failed")
	c.noCSRF = false
	c.origin = "https://evil.example"
	c.do("POST", wsPath(ws, "/brands"), brandBody("SunnyBooks")).expectErr(t, 403, "origin_mismatch")
	c.origin = "http://app.test"
	c.do("POST", wsPath(ws, "/brands"), brandBody("SunnyBooks")).expect(t, 201)
}

// A header the database cannot hold must neither hide a failed sign-in nor block a good one.
func TestBrokenUserAgentIsStillRecorded(t *testing.T) {
	e := newEnv(t)
	e.createUser("owner@example.com", "Owner", "")
	c := e.client()
	agent := "bad\xff agent " + strings.Repeat("ก", 300)
	c.do("POST", "/api/v1/auth/login", map[string]string{"email": "owner@example.com", "password": "wrong password!!"}, "User-Agent", agent).expect(t, 401)
	var failures int
	if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM audit_logs WHERE action = 'auth.login_failed' AND user_agent LIKE 'bad%'").Scan(&failures); err != nil || failures != 1 {
		t.Fatalf("audit rows = %d, %v", failures, err)
	}
	c.do("POST", "/api/v1/auth/login", map[string]string{"email": "owner@example.com", "password": testPassword}, "User-Agent", agent).expect(t, 200)
}

func TestLoginRateLimit(t *testing.T) {
	e := newEnv(t)
	e.createUser("owner@example.com", "Owner", "")
	c := e.client()
	for i := 0; i < 10; i++ {
		c.do("POST", "/api/v1/auth/login", map[string]string{"email": "owner@example.com", "password": "wrong password!!"}).expect(t, 401)
	}
	r := c.do("POST", "/api/v1/auth/login", map[string]string{"email": "owner@example.com", "password": testPassword})
	r.expectErr(t, 429, "rate_limited")
	if r.Header.Get("Retry-After") == "" {
		t.Fatal("missing Retry-After")
	}
	var failures int
	_ = e.pool.QueryRow(context.Background(), "SELECT count(*) FROM audit_logs WHERE action = 'auth.login_failed'").Scan(&failures)
	if failures != 10 {
		t.Fatalf("audit login_failed rows = %d, want 10", failures)
	}
}

func TestTwoFactorFlow(t *testing.T) {
	e := newEnv(t)
	e.createUser("owner@example.com", "Owner", "WS")
	c := e.login("owner@example.com", testPassword)
	setup := data[map[string]string](t, c.do("POST", "/api/v1/me/2fa/setup", nil).expect(t, 200))
	secret := setup["secret"]
	if !strings.HasPrefix(setup["otpauth_url"], "otpauth://totp/") {
		t.Fatalf("otpauth url %q", setup["otpauth_url"])
	}
	c.do("POST", "/api/v1/me/2fa/enable", map[string]string{"code": "000000"}).expectErr(t, 422, "validation_failed")
	now := time.Now()
	code, _ := security.TOTPCode(secret, security.TOTPStep(now)-1)
	type issued struct {
		RecoveryCodes []string  `json:"recovery_codes"`
		At            time.Time `json:"recovery_codes_at"`
	}
	made := data[issued](t, c.do("POST", "/api/v1/me/2fa/enable", map[string]string{"code": code}).expect(t, 200))
	codes := made.RecoveryCodes
	if len(codes) != 10 {
		t.Fatalf("recovery codes = %v", codes)
	}
	// Every page of the person can tell which codes count.
	counting := func() *time.Time {
		t.Helper()
		return data[struct {
			User auth.UserDTO `json:"user"`
		}](t, c.do("GET", "/api/v1/me", nil).expect(t, 200)).User.RecoveryCodesAt
	}
	if at := counting(); at == nil || made.At.IsZero() || !at.Equal(made.At) {
		t.Fatalf("codes of %v count, made %v", at, made.At)
	}

	// Also when they were replaced by something that knows nothing of this time, such as an older version during an update.
	if _, err := e.pool.Exec(t.Context(), `WITH gone AS (DELETE FROM user_recovery_codes RETURNING user_id, code_hash) INSERT INTO user_recovery_codes (user_id, code_hash, created_at) SELECT user_id, code_hash, now() FROM gone`); err != nil {
		t.Fatal(err)
	}
	if at := counting(); at == nil || !at.After(made.At) {
		t.Fatalf("codes of %v count, replaced after %v", at, made.At)
	}

	// New login now stops at the MFA challenge.
	b := e.client()
	out := data[map[string]any](t, b.do("POST", "/api/v1/auth/login", map[string]string{"email": "owner@example.com", "password": testPassword}).expect(t, 200))
	if out["mfa_required"] != true || out["user"] != nil {
		t.Fatalf("login = %v", out)
	}
	b.do("GET", "/api/v1/me", nil).expectErr(t, 401, "mfa_required")
	// The step used to enable 2FA cannot be replayed.
	b.do("POST", "/api/v1/auth/mfa/verify", map[string]string{"code": code}).expectErr(t, 401, "invalid_code")
	cur, _ := security.TOTPCode(secret, security.TOTPStep(now)+1)
	b.do("POST", "/api/v1/auth/mfa/verify", map[string]string{"code": cur}).expect(t, 200)
	b.do("GET", "/api/v1/me", nil).expect(t, 200)

	// Recovery code works once.
	r1 := e.client()
	r1.do("POST", "/api/v1/auth/login", map[string]string{"email": "owner@example.com", "password": testPassword}).expect(t, 200)
	r1.do("POST", "/api/v1/auth/mfa/verify", map[string]string{"recovery_code": strings.ToLower(codes[0])}).expect(t, 200)
	r2 := e.client()
	r2.do("POST", "/api/v1/auth/login", map[string]string{"email": "owner@example.com", "password": testPassword}).expect(t, 200)
	r2.do("POST", "/api/v1/auth/mfa/verify", map[string]string{"recovery_code": codes[0]}).expectErr(t, 401, "invalid_code")

	// The TOTP secret is encrypted at rest.
	var stored string
	_ = e.pool.QueryRow(context.Background(), "SELECT totp_secret_enc FROM users WHERE email = 'owner@example.com'").Scan(&stored)
	if strings.Contains(stored, secret) || !strings.HasPrefix(stored, "v1:") {
		t.Fatalf("totp secret not encrypted: %s", stored)
	}

	// New codes make the old ones void, and turning it off leaves none.
	step := func(ahead int64) string {
		_, err := e.pool.Exec(context.Background(), "UPDATE users SET totp_last_step = 0 WHERE email = 'owner@example.com'")
		if err != nil {
			t.Fatal(err)
		}
		code, _ := security.TOTPCode(secret, security.TOTPStep(time.Now())+ahead)
		return code
	}
	again := data[issued](t, c.do("POST", "/api/v1/me/2fa/recovery-codes", map[string]string{"code": step(0)}).expect(t, 200))
	if at := counting(); at == nil || !again.At.After(made.At) || !at.Equal(again.At) {
		t.Fatalf("codes of %v count, made %v and %v", at, made.At, again.At)
	}
	c.do("POST", "/api/v1/me/2fa/disable", map[string]string{"code": step(0), "password": testPassword}).expect(t, 204)
	if at := counting(); at != nil {
		t.Fatalf("codes of %v count after turning it off", at)
	}
}

func TestPasswordResetFlow(t *testing.T) {
	e := newEnv(t)
	e.createUser("owner@example.com", "Owner", "WS")
	old := e.login("owner@example.com", testPassword)
	anon := e.client()
	anon.do("POST", "/api/v1/auth/password/forgot", map[string]string{"email": "ghost@example.com"}).expect(t, 202)
	anon.do("POST", "/api/v1/auth/password/forgot", map[string]string{"email": "owner@example.com"}).expect(t, 202)
	msg := e.lastEmail("owner@example.com")
	if !strings.Contains(msg.Subject, "รหัสผ่าน") {
		t.Fatalf("thai subject expected, got %q", msg.Subject)
	}
	tok := tokenFrom(t, msg)
	anon.do("POST", "/api/v1/auth/password/reset", map[string]string{"token": tok, "password": "short"}).expectErr(t, 422, "validation_failed")
	anon.do("POST", "/api/v1/auth/password/reset", map[string]string{"token": tok, "password": "a brand new long passphrase"}).expect(t, 204)
	anon.do("POST", "/api/v1/auth/password/reset", map[string]string{"token": tok, "password": "another long passphrase!"}).expectErr(t, 400, "invalid_token")
	// Every existing session was revoked.
	old.do("GET", "/api/v1/me", nil).expectErr(t, 401, "unauthenticated")
	e.login("owner@example.com", "a brand new long passphrase")
}

func TestSessionsDeviceManagement(t *testing.T) {
	e := newEnv(t)
	e.createUser("owner@example.com", "Owner", "WS")
	a := e.login("owner@example.com", testPassword)
	b := e.login("owner@example.com", testPassword)
	sessions := data[[]auth.SessionDTO](t, a.do("GET", "/api/v1/me/sessions", nil).expect(t, 200))
	if len(sessions) != 2 {
		t.Fatalf("sessions = %d", len(sessions))
	}
	out := data[map[string]int](t, a.do("POST", "/api/v1/me/sessions/revoke-others", nil).expect(t, 200))
	if out["revoked"] != 1 {
		t.Fatalf("revoked = %v", out)
	}
	b.do("GET", "/api/v1/me", nil).expectErr(t, 401, "unauthenticated")
	a.do("GET", "/api/v1/me", nil).expect(t, 200)
	// Changing the password keeps the current session only.
	c := e.login("owner@example.com", testPassword)
	a.do("POST", "/api/v1/me/password", map[string]string{"current_password": "nope nope nope", "new_password": "x"}).expectErr(t, 422, "validation_failed")
	a.do("POST", "/api/v1/me/password", map[string]string{"current_password": testPassword, "new_password": "an even longer passphrase"}).expect(t, 204)
	c.do("GET", "/api/v1/me", nil).expectErr(t, 401, "unauthenticated")
	a.do("GET", "/api/v1/me", nil).expect(t, 200)
}

func TestTenantIsolation(t *testing.T) {
	e := newEnv(t)
	_, wsA := e.createUser("a@example.com", "A", "Workspace A")
	_, wsB := e.createUser("b@example.com", "B", "Workspace B")
	a := e.login("a@example.com", testPassword)
	b := e.login("b@example.com", testPassword)
	brandA := data[idResp](t, a.do("POST", wsPath(wsA, "/brands"), brandBody("Green4Living")).expect(t, 201)).ID
	// B cannot see workspace A or its brand, and gets 404 (not 403) so ids cannot be probed.
	b.do("GET", wsPath(wsA, ""), nil).expectErr(t, 404, "not_found")
	b.do("GET", wsPath(wsA, "/brands/"+brandA.String()), nil).expectErr(t, 404, "not_found")
	b.do("PATCH", wsPath(wsA, "/brands/"+brandA.String()), map[string]string{"name": "hijack"}).expectErr(t, 404, "not_found")
	// Using A's brand id under B's own workspace does not leak it either.
	b.do("GET", wsPath(wsB, "/brands/"+brandA.String()), nil).expectErr(t, 404, "not_found")
	if got := data[[]idResp](t, b.do("GET", wsPath(wsB, "/brands"), nil).expect(t, 200)); len(got) != 0 {
		t.Fatalf("B sees brands %v", got)
	}
}

func TestWorkspaceSlugMadeFromTheNameIsAlwaysFree(t *testing.T) {
	e := newEnv(t)
	e.createUser("owner@example.com", "Owner", "WS")
	c := e.login("owner@example.com", testPassword)
	for _, step := range []struct{ name, want string }{{"ร้านกาแฟ Cafe", "cafe"}, {"ร้านขนม Cafe", "cafe-2"}, {"Cafe", "cafe-3"}} {
		ws := data[map[string]any](t, c.do("POST", "/api/v1/workspaces", map[string]any{"name": step.name}).expect(t, 201))
		if ws["slug"] != step.want || ws["name"] != step.name {
			t.Fatalf("workspace = %v, want slug %s", ws, step.want)
		}
	}
	// One that was typed is taken as it is or refused.
	c.do("POST", "/api/v1/workspaces", map[string]any{"name": "Other", "slug": "cafe"}).expectErr(t, 422, "validation_failed")
}

func TestBrandCRUDAndValidation(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser("owner@example.com", "Owner", "WS")
	c := e.login("owner@example.com", testPassword)
	c.do("POST", wsPath(ws, "/brands"), map[string]any{"name": "", "color": "blue", "approval_policy": map[string]any{"mode": "yolo"}}).expectErr(t, 422, "validation_failed")
	c.do("POST", wsPath(ws, "/brands"), map[string]any{"name": "X", "unknown_field": 1}).expectErr(t, 400, "invalid_json")
	b := data[map[string]any](t, c.do("POST", wsPath(ws, "/brands"), brandBody("SunnyBooks")).expect(t, 201))
	id := b["id"].(string)
	if b["slug"] != "sunnybooks" || b["timezone"] != "Asia/Bangkok" {
		t.Fatalf("brand = %v", b)
	}
	c.do("POST", wsPath(ws, "/brands"), brandBody("SunnyBooks")).expectErr(t, 422, "validation_failed") // duplicate slug
	upd := data[map[string]any](t, c.do("PATCH", wsPath(ws, "/brands/"+id), map[string]any{"ai_settings": map[string]any{"tone_of_voice": "เป็นกันเอง", "forbidden_words": []string{"รับประกัน 100%"}, "monthly_budget_usd": 500}}).expect(t, 200))
	if upd["ai_settings"].(map[string]any)["tone_of_voice"] != "เป็นกันเอง" {
		t.Fatalf("update = %v", upd)
	}
	site := data[map[string]any](t, c.do("POST", wsPath(ws, "/brands/"+id+"/websites"), map[string]string{"name": "เว็บหลัก", "url": "https://sunnybooks.example", "cms_type": "ghost"}).expect(t, 201))
	c.do("POST", wsPath(ws, "/brands/"+id+"/websites"), map[string]string{"name": "bad", "url": "javascript:alert(1)"}).expectErr(t, 422, "validation_failed")
	c.do("DELETE", wsPath(ws, "/brands/"+id+"/websites/"+site["id"].(string)), nil).expect(t, 204)
	c.do("DELETE", wsPath(ws, "/brands/"+id), nil).expect(t, 204)
	c.do("GET", wsPath(ws, "/brands/"+id), nil).expectErr(t, 404, "not_found")
	// Audit trail recorded each change.
	logs := data[[]map[string]any](t, c.do("GET", wsPath(ws, "/audit-logs?action=brand."), nil).expect(t, 200))
	if len(logs) != 3 {
		t.Fatalf("brand audit entries = %d", len(logs))
	}
}

func TestRBACAndBrandScopedMembers(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser("owner@example.com", "Owner", "WS")
	owner := e.login("owner@example.com", testPassword)
	sunny := data[idResp](t, owner.do("POST", wsPath(ws, "/brands"), brandBody("SunnyBooks")).expect(t, 201)).ID
	green := data[idResp](t, owner.do("POST", wsPath(ws, "/brands"), brandBody("Green4Living")).expect(t, 201)).ID

	viewer := e.invite(owner, ws, "viewer@example.com", rbac.RoleViewer, nil)
	viewer.do("GET", wsPath(ws, "/brands"), nil).expect(t, 200)
	viewer.do("POST", wsPath(ws, "/brands"), brandBody("Nope")).expectErr(t, 403, "forbidden")
	viewer.do("GET", wsPath(ws, "/members"), nil).expectErr(t, 403, "forbidden")
	viewer.do("GET", wsPath(ws, "/audit-logs"), nil).expectErr(t, 403, "forbidden")

	// An editor restricted to Green4Living never sees SunnyBooks.
	editor := e.invite(owner, ws, "editor@example.com", rbac.RoleEditor, []uuid.UUID{green})
	brands := data[[]idResp](t, editor.do("GET", wsPath(ws, "/brands"), nil).expect(t, 200))
	if len(brands) != 1 || brands[0].ID != green {
		t.Fatalf("editor brands = %v", brands)
	}
	editor.do("GET", wsPath(ws, "/brands/"+sunny.String()), nil).expectErr(t, 404, "not_found")
	editor.do("GET", wsPath(ws, "/brands/"+sunny.String()+"/websites"), nil).expectErr(t, 404, "not_found")

	// Workspace access reports the effective permissions.
	acc := data[struct {
		Access struct {
			Permissions []string    `json:"permissions"`
			AllBrands   bool        `json:"all_brands"`
			BrandIDs    []uuid.UUID `json:"brand_ids"`
		} `json:"access"`
	}](t, editor.do("GET", wsPath(ws, ""), nil).expect(t, 200)).Access
	if acc.AllBrands || len(acc.BrandIDs) != 1 || contains(acc.Permissions, rbac.PermPostsApprove) {
		t.Fatalf("editor access = %+v", acc)
	}
}

func TestAuditLogPagesHoldOnlyTheBrandsOfTheReader(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser("owner@example.com", "Owner", "WS")
	owner := e.login("owner@example.com", testPassword)
	sunny := data[idResp](t, owner.do("POST", wsPath(ws, "/brands"), brandBody("SunnyBooks")).expect(t, 201)).ID
	green := data[idResp](t, owner.do("POST", wsPath(ws, "/brands"), brandBody("Green4Living")).expect(t, 201)).ID
	for _, color := range []string{"#111111", "#222222", "#333333"} {
		owner.do("PATCH", wsPath(ws, "/brands/"+sunny.String()), map[string]any{"color": color}).expect(t, 200)
	}
	manager := e.invite(owner, ws, "manager@example.com", rbac.RoleManager, []uuid.UUID{green})

	// The newest entries about a brand are all about the other brand: the first page still holds the reader's own.
	res := manager.do("GET", wsPath(ws, "/audit-logs?action=brand.&limit=2"), nil).expect(t, 200)
	logs := data[[]map[string]any](t, res)
	if len(logs) != 1 || logs[0]["brand_id"] != green.String() {
		t.Fatalf("restricted reader's first page = %v", logs)
	}
	// A reader of every brand still sees all of them.
	if all := data[[]map[string]any](t, owner.do("GET", wsPath(ws, "/audit-logs?action=brand.&limit=50"), nil).expect(t, 200)); len(all) != 5 {
		t.Fatalf("owner entries = %d", len(all))
	}
}

func TestPrivilegeEscalationBlocked(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser("owner@example.com", "Owner", "WS")
	owner := e.login("owner@example.com", testPassword)
	// A manager with members.manage via a custom role cannot hand out owner/admin.
	owner.do("POST", wsPath(ws, "/roles"), map[string]any{"key": "team_lead", "name": "Team lead", "permissions": []string{rbac.PermWorkspaceRead, rbac.PermMembersRead, rbac.PermMembersManage, rbac.PermBrandsRead}}).expect(t, 201)
	lead := e.invite(owner, ws, "lead@example.com", "team_lead", nil)
	lead.do("POST", wsPath(ws, "/invitations"), map[string]any{"email": "x@example.com", "role_id": roleID(t, owner, ws, rbac.RoleAdmin), "all_brands": true}).expectErr(t, 403, "role_escalation")
	lead.do("POST", wsPath(ws, "/invitations"), map[string]any{"email": "x@example.com", "role_id": roleID(t, owner, ws, "team_lead"), "all_brands": true}).expect(t, 201)
	// ...and cannot remove or demote the owner.
	members := data[[]struct {
		ID      uuid.UUID `json:"id"`
		RoleKey string    `json:"role_key"`
	}](t, owner.do("GET", wsPath(ws, "/members"), nil).expect(t, 200))
	var ownerMember uuid.UUID
	for _, m := range members {
		if m.RoleKey == rbac.RoleOwner {
			ownerMember = m.ID
		}
	}
	lead.do("DELETE", wsPath(ws, "/members/"+ownerMember.String()), nil).expectErr(t, 403, "role_escalation")
	// The only owner cannot demote themselves.
	owner.do("PATCH", wsPath(ws, "/members/"+ownerMember.String()), map[string]any{"role_id": roleID(t, owner, ws, rbac.RoleViewer)}).expectErr(t, 409, "self_change")
	// System roles are immutable.
	owner.do("PATCH", wsPath(ws, "/roles/"+roleID(t, owner, ws, rbac.RoleViewer).String()), map[string]any{"name": "x"}).expectErr(t, 403, "system_role")
}

func TestAPIKeysAndAIAgentLimits(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser("owner@example.com", "Owner", "WS")
	_, otherWS := e.createUser("other@example.com", "Other", "Other WS")
	owner := e.login("owner@example.com", testPassword)
	brand := data[idResp](t, owner.do("POST", wsPath(ws, "/brands"), brandBody("SunnyBooks")).expect(t, 201)).ID
	// AI agent keys can never approve or publish.
	owner.do("POST", wsPath(ws, "/api-keys"), map[string]any{"name": "ChatGPT", "scopes": []string{rbac.PermPostsRead, rbac.PermPostsApprove}, "is_ai_agent": true}).expectErr(t, 422, "validation_failed")
	created := data[struct {
		Token  string `json:"token"`
		APIKey struct {
			ID uuid.UUID `json:"id"`
		} `json:"api_key"`
	}](t, owner.do("POST", wsPath(ws, "/api-keys"), map[string]any{"name": "ChatGPT", "scopes": []string{rbac.PermWorkspaceRead, rbac.PermBrandsRead}, "is_ai_agent": true, "brand_ids": []uuid.UUID{brand}}).expect(t, 201))
	if !strings.HasPrefix(created.Token, "dsk_") {
		t.Fatalf("token %q", created.Token)
	}
	bot := e.client()
	bot.bearer = created.Token
	bot.do("GET", wsPath(ws, "/brands"), nil).expect(t, 200)
	// Scope-limited: no brand writes, no team, no other workspace, no account endpoints.
	bot.do("POST", wsPath(ws, "/brands"), brandBody("x")).expectErr(t, 403, "forbidden")
	bot.do("GET", wsPath(ws, "/members"), nil).expectErr(t, 403, "session_required")
	bot.do("POST", wsPath(ws, "/api-keys"), map[string]any{"name": "x", "scopes": []string{rbac.PermBrandsRead}}).expectErr(t, 403, "session_required")
	bot.do("GET", wsPath(otherWS, "/brands"), nil).expectErr(t, 404, "not_found")
	bot.do("POST", "/api/v1/me/2fa/setup", nil).expectErr(t, 403, "session_required")
	// API keys are not subject to cookie CSRF.
	bot.do("GET", "/api/v1/me", nil).expect(t, 200)
	// Revocation is immediate.
	owner.do("DELETE", wsPath(ws, "/api-keys/"+created.APIKey.ID.String()), nil).expect(t, 204)
	bot.do("GET", wsPath(ws, "/brands"), nil).expectErr(t, 401, "invalid_api_key")
	// The secret is stored only as a hash.
	var n int
	_ = e.pool.QueryRow(context.Background(), "SELECT count(*) FROM api_keys WHERE secret_hash = $1", []byte(created.Token)).Scan(&n)
	if n != 0 {
		t.Fatal("raw API key stored")
	}
}

func TestIdempotencyKey(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser("owner@example.com", "Owner", "WS")
	c := e.login("owner@example.com", testPassword)
	first := c.do("POST", wsPath(ws, "/brands"), brandBody("Green4Living"), "Idempotency-Key", "brand-create-0001").expect(t, 201)
	second := c.do("POST", wsPath(ws, "/brands"), brandBody("Green4Living"), "Idempotency-Key", "brand-create-0001").expect(t, 201)
	if second.Header.Get("Idempotent-Replayed") != "true" || string(first.Body) != string(second.Body) {
		t.Fatalf("replay mismatch: %s vs %s", first.Body, second.Body)
	}
	c.do("POST", wsPath(ws, "/brands"), brandBody("Other"), "Idempotency-Key", "brand-create-0001").expectErr(t, 422, "idempotency_key_reused")
	if got := data[[]idResp](t, c.do("GET", wsPath(ws, "/brands"), nil).expect(t, 200)); len(got) != 1 {
		t.Fatalf("brands = %d, want exactly 1", len(got))
	}
}

// Secrets (API key tokens) are never stored in the idempotency table and never replayed.
func TestIdempotencyNeverStoresSecrets(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser("owner@example.com", "Owner", "WS")
	c := e.login("owner@example.com", testPassword)
	body := map[string]any{"name": "CI", "scopes": []string{rbac.PermBrandsRead}}
	first := c.do("POST", wsPath(ws, "/api-keys"), body, "Idempotency-Key", "api-key-create-01").expect(t, 201)
	token := data[map[string]any](t, first)["token"].(string)
	if first.Header.Get("X-Ds-Sensitive-Response") != "" {
		t.Fatal("internal marker header leaked to the client")
	}
	c.do("POST", wsPath(ws, "/api-keys"), body, "Idempotency-Key", "api-key-create-01").expectErr(t, 409, "idempotency_secret_not_replayable")
	var n int
	_ = e.pool.QueryRow(context.Background(), "SELECT count(*) FROM idempotency_keys WHERE position($1::bytea in coalesce(response_body, ''::bytea)) > 0", []byte(token)).Scan(&n)
	if n != 0 {
		t.Fatal("API key token stored in idempotency_keys")
	}
	if keys := data[[]idResp](t, c.do("GET", wsPath(ws, "/api-keys"), nil).expect(t, 200)); len(keys) != 1 {
		t.Fatalf("keys = %d, want 1", len(keys))
	}
}

// Concurrency: parallel duplicate requests with one Idempotency-Key create exactly one brand.
func TestIdempotencyConcurrent(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser("owner@example.com", "Owner", "WS")
	c := e.login("owner@example.com", testPassword)
	var wg sync.WaitGroup
	statuses := make([]int, 8)
	for i := range statuses {
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses[i] = c.do("POST", wsPath(ws, "/brands"), brandBody("Parallel"), "Idempotency-Key", "parallel-key-001").Status
		}()
	}
	wg.Wait()
	for _, s := range statuses {
		if s != 201 && s != 409 {
			t.Fatalf("statuses = %v", statuses)
		}
	}
	if got := data[[]idResp](t, c.do("GET", wsPath(ws, "/brands"), nil).expect(t, 200)); len(got) != 1 {
		t.Fatalf("brands = %d, want exactly 1", len(got))
	}
}

// A member limited to some brands must not manage the team, even with members.manage.
func TestBrandScopedMemberCannotManageTeam(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser("owner@example.com", "Owner", "WS")
	owner := e.login("owner@example.com", testPassword)
	green := data[idResp](t, owner.do("POST", wsPath(ws, "/brands"), brandBody("Green4Living")).expect(t, 201)).ID
	owner.do("POST", wsPath(ws, "/roles"), map[string]any{"key": "brand_lead", "name": "Brand lead", "permissions": []string{rbac.PermWorkspaceRead, rbac.PermMembersRead, rbac.PermMembersManage, rbac.PermBrandsRead}}).expect(t, 201)
	lead := e.invite(owner, ws, "lead@example.com", "brand_lead", []uuid.UUID{green})
	e.invite(owner, ws, "viewer@example.com", rbac.RoleViewer, nil)
	var viewerID uuid.UUID
	for _, m := range data[[]struct {
		ID    uuid.UUID `json:"id"`
		Email string    `json:"email"`
	}](t, owner.do("GET", wsPath(ws, "/members"), nil).expect(t, 200)) {
		if m.Email == "viewer@example.com" {
			viewerID = m.ID
		}
	}
	lead.do("DELETE", wsPath(ws, "/members/"+viewerID.String()), nil).expectErr(t, 403, "brand_scope")
	lead.do("PATCH", wsPath(ws, "/members/"+viewerID.String()), map[string]string{"status": "suspended"}).expectErr(t, 403, "brand_scope")
	lead.do("POST", wsPath(ws, "/invitations"), map[string]any{"email": "x@example.com", "role_id": roleID(t, owner, ws, rbac.RoleViewer), "all_brands": true}).expectErr(t, 403, "brand_scope")
}

// Idle sessions are revoked after SESSION_IDLE_TTL; absolute expiry ends a session even when active.
func TestSessionIdleAndAbsoluteExpiry(t *testing.T) {
	e := newEnv(t)
	e.createUser("owner@example.com", "Owner", "WS")
	idle := e.login("owner@example.com", testPassword)
	absolute := e.login("owner@example.com", testPassword)
	ctx := context.Background()
	sessions := data[[]auth.SessionDTO](t, idle.do("GET", "/api/v1/me/sessions", nil).expect(t, 200))
	if len(sessions) != 2 {
		t.Fatalf("sessions = %d", len(sessions))
	}
	var idleID string
	for _, s := range sessions {
		if s.Current {
			idleID = s.ID.String()
		}
	}
	// Test env: idle TTL 12h, absolute TTL 24h.
	if _, err := e.pool.Exec(ctx, "UPDATE sessions SET last_seen_at = now() - interval '13 hours' WHERE id = $1", idleID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, "UPDATE sessions SET expires_at = now() - interval '1 second' WHERE id <> $1", idleID); err != nil {
		t.Fatal(err)
	}
	idle.do("GET", "/api/v1/me", nil).expectErr(t, 401, "unauthenticated")
	absolute.do("GET", "/api/v1/me", nil).expectErr(t, 401, "unauthenticated")
	var reason string
	_ = e.pool.QueryRow(ctx, "SELECT revoked_reason FROM sessions WHERE id = $1", idleID).Scan(&reason)
	if reason != "idle_timeout" {
		t.Fatalf("revoked_reason = %q", reason)
	}
}

// Security-sensitive changes queue a notification e-mail (Thai by default).
func TestSecurityNotificationEmails(t *testing.T) {
	e := newEnv(t)
	e.createUser("owner@example.com", "Owner", "WS")
	c := e.login("owner@example.com", testPassword)
	c.do("POST", "/api/v1/me/password", map[string]string{"current_password": testPassword, "new_password": "another long passphrase"}).expect(t, 204)
	if m := e.lastEmail("owner@example.com"); !strings.Contains(m.Subject, "แจ้งเตือนความปลอดภัย") || !strings.Contains(m.Body, "เปลี่ยนรหัสผ่าน") {
		t.Fatalf("notice = %+v", m)
	}
}

func TestProfileAndWorkspaceSettings(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser("owner@example.com", "Owner", "WS")
	c := e.login("owner@example.com", testPassword)
	c.do("PATCH", "/api/v1/me", map[string]string{"timezone": "Mars/Olympus"}).expectErr(t, 422, "validation_failed")
	u := data[struct {
		User auth.UserDTO `json:"user"`
	}](t, c.do("PATCH", "/api/v1/me", map[string]string{"display_name": "คิตติ", "locale": "en", "timezone": "Europe/London"}).expect(t, 200)).User
	if u.DisplayName != "คิตติ" || u.Locale != "en" || u.Timezone != "Europe/London" {
		t.Fatalf("user = %+v", u)
	}
	c.do("PATCH", wsPath(ws, ""), map[string]string{"currency": "baht"}).expectErr(t, 422, "validation_failed")
	w := data[map[string]any](t, c.do("PATCH", wsPath(ws, ""), map[string]string{"name": "Dream Social HQ", "currency": "usd"}).expect(t, 200))
	if w["name"] != "Dream Social HQ" || w["currency"] != "USD" {
		t.Fatalf("workspace = %v", w)
	}
}

func TestSuspendedMemberLosesAccess(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser("owner@example.com", "Owner", "WS")
	owner := e.login("owner@example.com", testPassword)
	editor := e.invite(owner, ws, "editor@example.com", rbac.RoleEditor, nil)
	members := data[[]struct {
		ID    uuid.UUID `json:"id"`
		Email string    `json:"email"`
	}](t, owner.do("GET", wsPath(ws, "/members"), nil).expect(t, 200))
	for _, m := range members {
		if m.Email == "editor@example.com" {
			owner.do("PATCH", wsPath(ws, "/members/"+m.ID.String()), map[string]string{"status": "suspended"}).expect(t, 204)
		}
	}
	editor.do("GET", wsPath(ws, "/brands"), nil).expectErr(t, 404, "not_found")
}

// Apps connected through OAuth (ChatGPT, Claude) must lose access when the account or membership is secured or removed.
func TestAccountChangesRevokeOAuthGrants(t *testing.T) {
	e := newEnv(t)
	ownerUser, ws := e.createUser("owner@example.com", "Owner", "WS")
	_, otherWS := e.createUser("other@example.com", "Other", "Other WS")
	owner := e.login("owner@example.com", testPassword)
	editor := e.invite(owner, ws, "editor@example.com", rbac.RoleEditor, nil)
	q := store.New(e.pool)
	ctx := context.Background()
	if _, err := q.CreateOAuthClient(ctx, store.CreateOAuthClientParams{ClientID: "test-client", ClientName: "Test", RedirectUris: []string{"https://app.example.com/cb"},
		CreatedVia: "static", Metadata: []byte("{}")}); err != nil {
		t.Fatal(err)
	}
	grant := func(user, workspace uuid.UUID) uuid.UUID {
		t.Helper()
		access, refresh := uuid.New(), uuid.New()
		exp := time.Now().Add(time.Hour)
		tok, err := q.CreateOAuthToken(ctx, store.CreateOAuthTokenParams{FamilyID: uuid.New(), ClientID: "test-client", UserID: user, WorkspaceID: workspace,
			Scopes: []string{"social:read"}, Resource: "https://app.example.com/mcp", AccessHash: security.HashToken(access.String()), RefreshHash: security.HashToken(refresh.String()),
			AccessExpiresAt: exp, RefreshExpiresAt: &exp, GrantScopes: []string{"social:read"}, GrantExpiresAt: exp})
		if err != nil {
			t.Fatal(err)
		}
		return tok.ID
	}
	revoked := func(id uuid.UUID) bool {
		t.Helper()
		var r bool
		if err := e.pool.QueryRow(ctx, "SELECT revoked_at IS NOT NULL FROM oauth_tokens WHERE id = $1", id).Scan(&r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	var member struct{ id, user uuid.UUID }
	if err := e.pool.QueryRow(ctx, "SELECT m.id, m.user_id FROM workspace_members m JOIN users u ON u.id = m.user_id WHERE m.workspace_id = $1 AND u.email = 'editor@example.com'", ws).Scan(&member.id, &member.user); err != nil {
		t.Fatal(err)
	}

	bystander, elsewhere := grant(ownerUser.ID, ws), grant(member.user, otherWS)
	id := grant(member.user, ws)
	owner.do("PATCH", wsPath(ws, "/members/"+member.id.String()), map[string]string{"status": "suspended"}).expect(t, 204)
	if !revoked(id) {
		t.Fatal("suspending a member must revoke their grants")
	}
	owner.do("PATCH", wsPath(ws, "/members/"+member.id.String()), map[string]string{"status": "active"}).expect(t, 204)
	id = grant(member.user, ws)
	owner.do("DELETE", wsPath(ws, "/members/"+member.id.String()), nil).expect(t, 204)
	if !revoked(id) {
		t.Fatal("removing a member must revoke their grants")
	}
	if revoked(bystander) || revoked(elsewhere) {
		t.Fatal("grants of other users or workspaces must survive")
	}
	// Coming back does not bring old credentials back.
	removed := id
	owner.do("POST", wsPath(ws, "/invitations"), map[string]any{"email": "editor@example.com", "role_id": roleID(t, owner, ws, rbac.RoleEditor), "all_brands": true}).expect(t, 201)
	editor.do("POST", "/api/v1/invitations/accept", map[string]string{"token": tokenFrom(t, e.lastEmail("editor@example.com"))}).expect(t, 200)
	if !revoked(removed) {
		t.Fatal("re-inviting a removed member must not restore their grants")
	}

	// Disabling 2FA revokes the user's grants.
	secret := data[map[string]string](t, owner.do("POST", "/api/v1/me/2fa/setup", nil).expect(t, 200))["secret"]
	step := security.TOTPStep(time.Now())
	enableCode, _ := security.TOTPCode(secret, step-1)
	owner.do("POST", "/api/v1/me/2fa/enable", map[string]string{"code": enableCode}).expect(t, 200)
	twoFA := grant(ownerUser.ID, ws)
	disableCode, _ := security.TOTPCode(secret, step+1)
	owner.do("POST", "/api/v1/me/2fa/disable", map[string]string{"password": testPassword, "code": disableCode}).expect(t, 204)
	if !revoked(twoFA) {
		t.Fatal("disabling 2FA must revoke the user's grants")
	}
	owner.do("POST", "/api/v1/me/password", map[string]string{"current_password": testPassword, "new_password": "an even longer passphrase"}).expect(t, 204)
	if !revoked(bystander) {
		t.Fatal("a password change must revoke the user's grants")
	}
	id = grant(ownerUser.ID, ws)
	anon := e.client()
	anon.do("POST", "/api/v1/auth/password/forgot", map[string]string{"email": "owner@example.com"}).expect(t, 202)
	anon.do("POST", "/api/v1/auth/password/reset", map[string]string{"token": tokenFrom(t, e.lastEmail("owner@example.com")), "password": "a brand new long passphrase"}).expect(t, 204)
	if !revoked(id) {
		t.Fatal("a password reset must revoke the user's grants")
	}
}

// The inbound webhook works without a session or CSRF token, tells strangers nothing, and is limited per address.
func TestInboundWebhookIsPublicAndRateLimited(t *testing.T) {
	c := newEnv(t).client()
	path := "/webhooks/inbound/" + uuid.NewString()
	first := c.do("POST", path, map[string]string{"x": "y"})
	if first.Status != 401 && first.Status != 404 {
		t.Fatalf("unknown integration: %d %s", first.Status, first.Body)
	}
	for range 130 {
		if r := c.do("POST", path, map[string]string{"x": "y"}); r.Status == 429 {
			if r.Header.Get("Retry-After") == "" {
				t.Fatal("429 without Retry-After")
			}
			return
		}
	}
	t.Fatal("webhook endpoint is not rate limited")
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
