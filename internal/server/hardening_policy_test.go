package server_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/rbac"
)

func TestOnlyAPersonChangesTheApprovalPolicy(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser(ownerEmail, "Owner", "WS")
	owner := e.login(ownerEmail, testPassword)
	brand := data[idResp](t, owner.do("POST", wsPath(ws, "/brands"), brandBody("Acme")).expect(t, 201)).ID
	bot := e.client()
	bot.bearer = data[struct {
		Token string `json:"token"`
	}](t, owner.do("POST", wsPath(ws, "/api-keys"), map[string]any{"name": "k", "scopes": []string{rbac.PermBrandsRead, rbac.PermBrandsManage}}).expect(t, 201)).Token

	loose := map[string]any{"mode": "automatic", "levels": 0, "require_different_approver": false, "allow_ai_self_approval": true}
	path := wsPath(ws, "/brands/"+brand.String())
	bot.do("PATCH", path, map[string]any{"approval_policy": loose}).expectErr(t, 403, "session_required")
	body := brandBody("Loose")
	body["approval_policy"] = loose
	bot.do("POST", wsPath(ws, "/brands"), body).expectErr(t, 403, "session_required")
	// Other changes, also sent together with the unchanged policy, stay possible.
	current := map[string]any{"mode": "manual", "levels": 1, "require_different_approver": false, "allow_ai_self_approval": false}
	bot.do("PATCH", path, map[string]any{"description": "d", "approval_policy": current}).expect(t, 200)
	owner.do("PATCH", path, map[string]any{"approval_policy": loose}).expect(t, 200)
}

// What happens to AI text sent through an API key is a part of the approval policy: approve at once until somebody chooses
// to wait, kept by a request that does not know the field, and changed by signed-in people only.
func TestWhatHappensToAITextThroughAKeyIsChosenByAPerson(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser(ownerEmail, "Owner", "WS")
	owner := e.login(ownerEmail, testPassword)
	type brandResp struct {
		ID             uuid.UUID `json:"id"`
		ApprovalPolicy struct {
			Mode      string `json:"mode"`
			ViaAPIKey string `json:"via_api_key"`
		} `json:"approval_policy"`
	}
	brand := data[brandResp](t, owner.do("POST", wsPath(ws, "/brands"), brandBody("Acme")).expect(t, 201))
	path := wsPath(ws, "/brands/"+brand.ID.String())
	want := func(step, value string) {
		t.Helper()
		if got := data[brandResp](t, owner.do("GET", path, nil).expect(t, 200)).ApprovalPolicy.ViaAPIKey; got != value {
			t.Errorf("%s: via_api_key = %q, want %q", step, got, value)
		}
	}
	if brand.ApprovalPolicy.ViaAPIKey != "approve" {
		t.Errorf("new brand: %q", brand.ApprovalPolicy.ViaAPIKey)
	}
	// A brand from before the choice existed.
	if _, err := e.pool.Exec(context.Background(), "UPDATE brands SET approval_policy = approval_policy - 'via_api_key' WHERE id = $1", brand.ID); err != nil {
		t.Fatal(err)
	}
	want("a brand without the field", "approve")

	policy := func(mode, value string) map[string]any {
		p := map[string]any{"mode": mode, "levels": 1, "require_different_approver": false, "allow_ai_self_approval": false}
		if value != "" {
			p["via_api_key"] = value
		}
		return map[string]any{"approval_policy": p}
	}
	var keys []*client
	for i, isAI := range []bool{false, true} {
		bot := e.client()
		bot.bearer = data[struct {
			Token string `json:"token"`
		}](t, owner.do("POST", wsPath(ws, "/api-keys"), map[string]any{"name": fmt.Sprint("k", i), "is_ai_agent": isAI, "scopes": []string{rbac.PermBrandsRead, rbac.PermBrandsManage}}).expect(t, 201)).Token
		keys = append(keys, bot)
	}
	for _, bot := range keys {
		bot.do("PATCH", path, policy("manual", "wait")).expectErr(t, 403, "session_required")
		body := brandBody("Held")
		body["approval_policy"] = policy("manual", "wait")["approval_policy"]
		bot.do("POST", wsPath(ws, "/brands"), body).expectErr(t, 403, "session_required")
	}
	owner.do("PATCH", path, policy("manual", "sometimes")).expect(t, 422)
	owner.do("PATCH", path, policy("manual", "wait")).expect(t, 200)
	want("chosen", "wait")
	owner.do("PATCH", path, policy("manual", "")).expect(t, 200)
	want("sent without the field", "wait")
	owner.do("PATCH", path, policy("risk_based", "")).expect(t, 200)
	want("another mode without the field", "wait")
	for _, bot := range keys {
		bot.do("PATCH", path, policy("risk_based", "approve")).expectErr(t, 403, "session_required")
		bot.do("PATCH", path, policy("risk_based", "")).expect(t, 200)
		want("a program that does not know the field", "wait")
	}
	owner.do("PATCH", path, policy("risk_based", "approve")).expect(t, 200)
	want("chosen back", "approve")
	var audited int
	if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM audit_logs WHERE action = 'brand.update' AND target_id = $1 AND metadata->'fields' ? 'approval_policy'", brand.ID.String()).Scan(&audited); err != nil || audited < 4 {
		t.Errorf("audited changes = %d, %v", audited, err)
	}
}
