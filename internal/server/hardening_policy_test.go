package server_test

import (
	"testing"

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
