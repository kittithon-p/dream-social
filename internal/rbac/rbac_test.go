package rbac

import (
	"testing"

	"github.com/google/uuid"
)

func TestSystemRolesUseKnownPermissions(t *testing.T) {
	for role, perms := range SystemRoles {
		for _, p := range perms {
			if !IsKnown(p) {
				t.Errorf("role %s uses unknown permission %s", role, p)
			}
		}
	}
	if len(SystemRoles[RoleOwner]) != len(AllPermissions) {
		t.Fatal("owner must hold every permission")
	}
}

// The AI Agent role must never approve or publish by default (master prompt 6.9).
func TestAIAgentCannotApproveOrPublish(t *testing.T) {
	a := NewAccess(uuid.New(), RoleAIAgent, "AI Agent", SystemRoles[RoleAIAgent], true, nil)
	for _, p := range []string{PermPostsApprove, PermPostsPublish, PermPostsDelete, PermQueueControl, PermApiKeysManage, PermMembersManage} {
		if a.Has(p) {
			t.Errorf("ai_agent must not hold %s", p)
		}
	}
}

func TestBrandIsolation(t *testing.T) {
	b1, b2 := uuid.New(), uuid.New()
	a := NewAccess(uuid.New(), RoleEditor, "Editor", SystemRoles[RoleEditor], false, []uuid.UUID{b1})
	if !a.CanAccessBrand(b1) || a.CanAccessBrand(b2) {
		t.Fatal("restricted member must only see assigned brands")
	}
	if got := IntersectBrands([]uuid.UUID{b1, b2}, []uuid.UUID{b2}); len(got) != 1 || got[0] != b2 {
		t.Fatalf("intersect = %v", got)
	}
	if IntersectBrands(nil, nil) != nil {
		t.Fatal("nil ∩ nil must stay unrestricted")
	}
}

func TestCoversPreventsEscalation(t *testing.T) {
	editor := NewAccess(uuid.New(), RoleEditor, "Editor", SystemRoles[RoleEditor], true, nil)
	if editor.Covers(SystemRoles[RoleAdmin]) {
		t.Fatal("editor must not be able to grant admin permissions")
	}
	if !editor.Covers(SystemRoles[RoleViewer]) {
		t.Fatal("editor holds every viewer permission")
	}
}
