package server_test

import (
	"context"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/rbac"
)

// invitation is what an administrator sees of an open invitation, and the token only its addressee gets.
type invitation struct {
	ID    uuid.UUID `json:"id"`
	Email string    `json:"email"`
	token string
}

func (e *env) sendInvitation(c *client, ws uuid.UUID, email string) invitation {
	e.t.Helper()
	body := map[string]any{"email": email, "role_id": roleID(e.t, c, ws, rbac.RoleViewer), "all_brands": true}
	inv := data[invitation](e.t, c.do("POST", wsPath(ws, "/invitations"), body).expect(e.t, 201))
	inv.token = tokenFrom(e.t, e.lastEmail(email))
	return inv
}

func (e *env) lookup(inv invitation) resp {
	e.t.Helper()
	return e.client().do("GET", "/api/v1/invitations/lookup?token="+url.QueryEscape(inv.token), nil)
}

func openInvitations(t *testing.T, c *client, ws uuid.UUID) []string {
	t.Helper()
	emails := []string{}
	for _, i := range data[[]invitation](t, c.do("GET", wsPath(ws, "/invitations"), nil).expect(t, 200)) {
		emails = append(emails, i.Email)
	}
	slices.Sort(emails)
	return emails
}

func memberPath(t *testing.T, c *client, ws uuid.UUID, email string) string {
	t.Helper()
	for _, m := range data[[]map[string]any](t, c.do("GET", wsPath(ws, "/members"), nil).expect(t, 200)) {
		if m["email"] == email {
			return wsPath(ws, "/members/"+m["id"].(string))
		}
	}
	t.Fatalf("no member %s", email)
	return ""
}

// cancelledForAReason lists the invitations the audit log says were cancelled for a reason, as "invitation reason".
func (e *env) cancelledForAReason(ws uuid.UUID) []string {
	e.t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT target_id || ' ' || (metadata->>'reason') FROM audit_logs
		WHERE workspace_id = $1 AND action = 'invitation.revoke' AND metadata ? 'reason'`, ws)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

// A person who is removed must not come back through an invitation sent to a second address of their own.
func TestRemovingAMemberCancelsTheInvitationsTheySent(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser("owner@example.com", "Owner", "WS")
	_, otherWS := e.createUser("other@example.com", "Other", "Other WS")
	owner, other := e.login("owner@example.com", testPassword), e.login("other@example.com", testPassword)
	admin := e.invite(owner, ws, "admin@example.com", rbac.RoleAdmin, nil)
	// The same person is an administrator of a second workspace too.
	body := map[string]any{"email": "admin@example.com", "role_id": roleID(t, other, otherWS, rbac.RoleAdmin), "all_brands": true}
	other.do("POST", wsPath(otherWS, "/invitations"), body).expect(t, 201)
	admin.do("POST", "/api/v1/invitations/accept", map[string]string{"token": tokenFrom(t, e.lastEmail("admin@example.com"))}).expect(t, 200)

	// One that was accepted already is not open any more: it is neither cancelled nor logged as cancelled.
	e.invite(admin, ws, "joined@example.com", rbac.RoleViewer, nil)
	sent := e.sendInvitation(admin, ws, "second@example.com")
	withdrawn := e.sendInvitation(admin, ws, "withdrawn@example.com")
	admin.do("DELETE", wsPath(ws, "/invitations/"+withdrawn.ID.String()), nil).expect(t, 204)
	elsewhere := e.sendInvitation(admin, otherWS, "third@example.com")
	someoneElses := e.sendInvitation(owner, ws, "fourth@example.com")

	owner.do("DELETE", memberPath(t, owner, ws, "admin@example.com"), nil).expect(t, 204)

	e.lookup(sent).expectErr(t, 404, "not_found")
	e.client().do("POST", "/api/v1/invitations/accept", map[string]string{"token": sent.token, "display_name": "Second", "password": testPassword}).expectErr(t, 404, "not_found")
	e.lookup(someoneElses).expect(t, 200)
	e.lookup(elsewhere).expect(t, 200)
	if got := openInvitations(t, owner, ws); !slices.Equal(got, []string{"fourth@example.com"}) {
		t.Fatalf("open invitations = %v", got)
	}
	if got := e.cancelledForAReason(ws); !slices.Equal(got, []string{sent.ID.String() + " member_removed"}) {
		t.Fatalf("audit = %v", got)
	}
}

func TestSuspendingAMemberCancelsTheInvitationsTheySent(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser("owner@example.com", "Owner", "WS")
	owner := e.login("owner@example.com", testPassword)
	admin := e.invite(owner, ws, "admin@example.com", rbac.RoleAdmin, nil)
	sent := e.sendInvitation(admin, ws, "second@example.com")
	member := memberPath(t, owner, ws, "admin@example.com")

	// A role that can still send the invitation is not a loss of access: nothing is cancelled.
	owner.do("PATCH", member, map[string]any{"role_id": roleID(t, owner, ws, rbac.RoleOwner)}).expect(t, 204)
	e.lookup(sent).expect(t, 200)

	if got := cancelledCount(t, owner.do("PATCH", member, map[string]string{"status": "suspended"})); got != 1 {
		t.Fatalf("cancelled = %d, want 1", got)
	}
	e.lookup(sent).expectErr(t, 404, "not_found")
	if got := e.cancelledForAReason(ws); !slices.Equal(got, []string{sent.ID.String() + " member_suspended"}) {
		t.Fatalf("audit = %v", got)
	}
	owner.do("PATCH", member, map[string]string{"status": "active"}).expect(t, 204)
	e.lookup(sent).expectErr(t, 404, "not_found")
}

// An invitation that is being created while its sender loses access must not survive, whichever comes first.
func TestAnInvitationCreatedWhileItsSenderLosesAccessDoesNotSurvive(t *testing.T) {
	for _, how := range []string{"remove", "suspend"} {
		for _, first := range []string{"access lost", "invitation stored"} {
			t.Run(how+", "+first+" first", func(t *testing.T) {
				e := newEnv(t)
				ctx := context.Background()
				_, ws := e.createUser("owner@example.com", "Owner", "WS")
				owner := e.login("owner@example.com", testPassword)
				admin := e.invite(owner, ws, "admin@example.com", rbac.RoleAdmin, nil)
				member := memberPath(t, owner, ws, "admin@example.com")
				body := map[string]any{"email": "second@example.com", "role_id": roleID(t, admin, ws, rbac.RoleViewer), "all_brands": true}
				lose := func() resp {
					if how == "remove" {
						return owner.do("DELETE", member, nil)
					}
					return owner.do("PATCH", member, map[string]string{"status": "suspended"})
				}

				// Hold the request that creates the invitation where the order in question is decided: at the quota lock,
				// before anything is stored, or at the e-mail, after the invitation is stored.
				hold, err := e.pool.Begin(ctx)
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = hold.Rollback(ctx) }()
				if first == "access lost" {
					_, err = hold.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('invitation:sender:' || (SELECT id FROM users WHERE email = 'admin@example.com'), 0))`)
				} else {
					_, err = hold.Exec(ctx, "LOCK TABLE outbox_events IN EXCLUSIVE MODE")
				}
				if err != nil {
					t.Fatal(err)
				}
				waiting := func() (n int) {
					err := e.pool.QueryRow(ctx, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'").Scan(&n)
					if err != nil {
						t.Fatal(err)
					}
					return n
				}
				created := make(chan resp, 1)
				go func() { created <- admin.do("POST", wsPath(ws, "/invitations"), body) }()
				for deadline := time.Now().Add(time.Minute); waiting() < 1; time.Sleep(10 * time.Millisecond) {
					if time.Now().After(deadline) {
						t.Fatal("the invitation request never waited")
					}
				}
				lost := make(chan resp, 1)
				go func() { lost <- lose() }()
				// It either finishes, or waits for the invitation that is being stored.
				for deadline := time.Now().Add(time.Minute); len(lost) == 0 && waiting() < 2; time.Sleep(10 * time.Millisecond) {
					if time.Now().After(deadline) {
						t.Fatal("losing access neither finished nor waited")
					}
				}
				if err := hold.Commit(ctx); err != nil {
					t.Fatal(err)
				}
				// A suspension says so when it cancelled the invitation that got stored first.
				if how == "suspend" && first == "invitation stored" {
					if got := cancelledCount(t, <-lost); got != 1 {
						t.Fatalf("cancelled = %d, want 1", got)
					}
				} else {
					(<-lost).expect(t, 204)
				}
				res := <-created
				if first == "access lost" {
					res.expectErr(t, 404, "not_found")
				} else {
					res.expect(t, 201)
				}
				if got := openInvitations(t, owner, ws); len(got) != 0 {
					t.Fatalf("open invitations = %v", got)
				}
			})
		}
	}
}
