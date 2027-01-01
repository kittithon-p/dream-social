package server_test

import (
	"context"
	"slices"
	"testing"

	"github.com/kittithon-p/dream-social/internal/rbac"
)

// A role is not deleted from under an invitation: the link would stop working and nobody would be told.
func TestARoleAnOpenInvitationGivesCannotBeDeleted(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser("owner@example.com", "Owner", "WS")
	owner := e.login("owner@example.com", testPassword)
	role := customRole(t, owner, ws, "temp", rbac.PermPostsRead)
	path := wsPath(ws, "/roles/"+role.String())
	inv := e.sendTo(owner, ws, "x@example.com", role)

	owner.do("DELETE", path, nil).expectErr(t, 409, "role_in_use")

	if open := openInvitations(t, owner, ws); !slices.Equal(open, []string{"x@example.com"}) {
		t.Fatalf("open invitations = %v", open)
	}
	e.client().do("POST", "/api/v1/invitations/accept", map[string]string{"token": inv.token, "display_name": "X", "password": testPassword}).expect(t, 200)
}

// An invitation that nobody can accept any more does not hold its role.
func TestAClosedInvitationDoesNotKeepItsRole(t *testing.T) {
	for _, how := range []string{"revoked", "accepted", "expired"} {
		t.Run(how, func(t *testing.T) {
			e := newEnv(t)
			_, ws := e.createUser("owner@example.com", "Owner", "WS")
			owner := e.login("owner@example.com", testPassword)
			role := customRole(t, owner, ws, "temp", rbac.PermPostsRead)
			switch how {
			case "accepted":
				e.invite(owner, ws, "x@example.com", "temp", nil)
				owner.do("DELETE", memberPath(t, owner, ws, "x@example.com"), nil).expect(t, 204)
			case "revoked":
				inv := e.sendTo(owner, ws, "x@example.com", role)
				owner.do("DELETE", wsPath(ws, "/invitations/"+inv.ID.String()), nil).expect(t, 204)
			case "expired":
				e.sendTo(owner, ws, "x@example.com", role)
				if _, err := e.pool.Exec(context.Background(), "UPDATE invitations SET expires_at = now() - interval '1 second' WHERE workspace_id = $1", ws); err != nil {
					t.Fatal(err)
				}
			}
			owner.do("DELETE", wsPath(ws, "/roles/"+role.String()), nil).expect(t, 204)
		})
	}
}

// Whichever of the two comes first, no invitation is lost: the delete is refused, or the invitation is not made.
func TestARoleDeletedWhileSomebodyIsInvitedToIt(t *testing.T) {
	for _, first := range []string{"invitation", "delete"} {
		t.Run(first+" first", func(t *testing.T) {
			e := newEnv(t)
			_, ws := e.createUser("owner@example.com", "Owner", "WS")
			owner := e.login("owner@example.com", testPassword)
			role := customRole(t, owner, ws, "temp", rbac.PermPostsRead)
			other := e.login("owner@example.com", testPassword)
			invite := func() resp {
				return owner.do("POST", wsPath(ws, "/invitations"), map[string]any{"email": "x@example.com", "role_id": role, "all_brands": true})
			}
			del := func() resp { return other.do("DELETE", wsPath(ws, "/roles/"+role.String()), nil) }
			// Both write the activity log last, so this holds the first of them just before it commits.
			const lock = "LOCK TABLE audit_logs IN EXCLUSIVE MODE"
			if first == "invitation" {
				got := e.heldBack(lock, invite, del)
				got[0].expect(t, 201)
				got[1].expectErr(t, 409, "role_in_use")
				if open := openInvitations(t, owner, ws); !slices.Equal(open, []string{"x@example.com"}) {
					t.Fatalf("open invitations = %v", open)
				}
				return
			}
			got := e.heldBack(lock, del, invite)
			got[0].expect(t, 204)
			got[1].expectErr(t, 422, "validation_failed")
			if open := openInvitations(t, owner, ws); len(open) != 0 {
				t.Fatalf("open invitations = %v", open)
			}
		})
	}
}
