package server_test

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/rbac"
)

// sendTo is sendInvitation for a chosen role and brands; no brands means all of them.
func (e *env) sendTo(c *client, ws uuid.UUID, email string, role uuid.UUID, brands ...uuid.UUID) invitation {
	e.t.Helper()
	body := map[string]any{"email": email, "role_id": role, "all_brands": brands == nil, "brand_ids": brands}
	inv := data[invitation](e.t, c.do("POST", wsPath(ws, "/invitations"), body).expect(e.t, 201))
	inv.token = tokenFrom(e.t, e.lastEmail(email))
	return inv
}

func customRole(t *testing.T, c *client, ws uuid.UUID, key string, perms ...string) uuid.UUID {
	t.Helper()
	body := map[string]any{"key": key, "name": key, "permissions": perms}
	return data[roleResp](t, c.do("POST", wsPath(ws, "/roles"), body).expect(t, 201)).ID
}

// leadPerms can manage the team and draft posts: what the custom role of the tests below starts with.
func leadPerms(without string, more ...string) []string {
	perms := append([]string{rbac.PermMembersRead, rbac.PermMembersManage, rbac.PermPostsDraft}, rbac.SystemRoles[rbac.RoleViewer]...)
	return append(slices.DeleteFunc(perms, func(p string) bool { return p == without }), more...)
}

// cancelledCount reads how many invitations a change says it cancelled; an empty answer says none.
func cancelledCount(t *testing.T, r resp) int {
	t.Helper()
	if r.Status == 204 {
		return 0
	}
	r.expect(t, 200)
	return data[struct {
		Cancelled int `json:"cancelled_invitations"`
	}](t, r).Cancelled
}

func (e *env) expectCancelled(ws uuid.UUID, reason string, invitations ...invitation) {
	e.t.Helper()
	want := []string{}
	for _, i := range invitations {
		e.lookup(i).expectErr(e.t, 404, "not_found")
		want = append(want, i.ID.String()+" "+reason)
	}
	got := e.cancelledForAReason(ws)
	for _, w := range want {
		if !slices.Contains(got, w) {
			e.t.Fatalf("audit = %v, want %s", got, w)
		}
	}
}

func expectOpen(t *testing.T, c *client, ws uuid.UUID, emails ...string) {
	t.Helper()
	slices.Sort(emails)
	if got := openInvitations(t, c, ws); !slices.Equal(got, emails) {
		t.Fatalf("open invitations = %v, want %v", got, emails)
	}
}

func (e *env) accept(inv invitation) resp {
	e.t.Helper()
	return e.client().do("POST", "/api/v1/invitations/accept", map[string]string{"token": inv.token, "display_name": "Invited", "password": testPassword})
}

// An invitation sent as an owner must not make an owner after its sender stopped being one.
func TestALoweredRoleCancelsTheInvitationsItNoLongerAllows(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser("owner@example.com", "Owner", "WS")
	owner := e.login("owner@example.com", testPassword)
	boss := e.invite(owner, ws, "boss@example.com", rbac.RoleOwner, nil)
	member := memberPath(t, owner, ws, "boss@example.com")
	asOwner := e.sendTo(boss, ws, "as-owner@example.com", roleID(t, boss, ws, rbac.RoleOwner))
	asAdmin := e.sendTo(boss, ws, "as-admin@example.com", roleID(t, boss, ws, rbac.RoleAdmin))
	asViewer := e.sendTo(boss, ws, "as-viewer@example.com", roleID(t, boss, ws, rbac.RoleViewer))
	e.sendTo(owner, ws, "other@example.com", roleID(t, owner, ws, rbac.RoleOwner))

	res := owner.do("PATCH", member, map[string]any{"role_id": roleID(t, owner, ws, rbac.RoleAdmin)})
	expectOpen(t, owner, ws, "as-admin@example.com", "as-viewer@example.com", "other@example.com")
	e.expectCancelled(ws, "member_changed", asOwner)
	if n := cancelledCount(t, res); n != 1 {
		t.Fatalf("cancelled = %d, want 1", n)
	}
	// A change that leaves every open invitation allowed cancels nothing and says so.
	owner.do("PATCH", member, map[string]any{"role_id": roleID(t, owner, ws, rbac.RoleAdmin)}).expect(t, 204)

	// An editor cannot invite anyone.
	res = owner.do("PATCH", member, map[string]any{"role_id": roleID(t, owner, ws, rbac.RoleEditor)})
	expectOpen(t, owner, ws, "other@example.com")
	e.expectCancelled(ws, "member_changed", asAdmin, asViewer)
	if n := cancelledCount(t, res); n != 2 {
		t.Fatalf("cancelled = %d, want 2", n)
	}
}

// Suspending and removing say how many they cancelled too; a suspension without open invitations cancels none.
func TestASuspensionSaysHowManyInvitationsItCancelled(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser("owner@example.com", "Owner", "WS")
	owner := e.login("owner@example.com", testPassword)
	admin := e.invite(owner, ws, "admin@example.com", rbac.RoleAdmin, nil)
	member := memberPath(t, owner, ws, "admin@example.com")
	owner.do("PATCH", member, map[string]string{"status": "suspended"}).expect(t, 204)
	owner.do("PATCH", member, map[string]string{"status": "active"}).expect(t, 204)
	e.sendInvitation(admin, ws, "second@example.com")
	if n := cancelledCount(t, owner.do("PATCH", member, map[string]string{"status": "suspended"})); n != 1 {
		t.Fatalf("cancelled = %d, want 1", n)
	}
}

func TestBrandsTakenAwayCancelTheInvitationsForThem(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser("owner@example.com", "Owner", "WS")
	owner := e.login("owner@example.com", testPassword)
	admin := e.invite(owner, ws, "admin@example.com", rbac.RoleAdmin, nil)
	brand := func(name string) uuid.UUID {
		return data[struct{ ID uuid.UUID }](t, owner.do("POST", wsPath(ws, "/brands"), brandBody(name)).expect(t, 201)).ID
	}
	one, two, gone := brand("One"), brand("Two"), brand("Gone")
	viewer := roleID(t, owner, ws, rbac.RoleViewer)
	everything := e.sendTo(admin, ws, "everything@example.com", viewer)
	kept := e.sendTo(admin, ws, "one@example.com", viewer, one)
	lost := e.sendTo(admin, ws, "two@example.com", viewer, two)
	partly := e.sendTo(admin, ws, "both@example.com", viewer, one, two)
	// A deleted brand is not given to anyone any more, so it does not count against the sender.
	deleted := e.sendTo(admin, ws, "deleted@example.com", viewer, one, gone)
	owner.do("DELETE", wsPath(ws, "/brands/"+gone.String()), nil).expect(t, 204)

	res := owner.do("PATCH", memberPath(t, owner, ws, "admin@example.com"), map[string]any{"all_brands": false, "brand_ids": []uuid.UUID{one}})
	expectOpen(t, owner, ws, "one@example.com", "deleted@example.com")
	e.expectCancelled(ws, "member_changed", everything, lost, partly)
	if n := cancelledCount(t, res); n != 3 {
		t.Fatalf("cancelled = %d, want 3", n)
	}
	e.accept(kept).expect(t, 200)
	e.accept(deleted).expect(t, 200)
}

func TestAChangedCustomRoleCancelsTheInvitationsItNoLongerAllows(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser("owner@example.com", "Owner", "WS")
	owner := e.login("owner@example.com", testPassword)
	admin := e.invite(owner, ws, "admin@example.com", rbac.RoleAdmin, nil)
	leads := customRole(t, owner, ws, "leads", leadPerms("")...)
	drafters := customRole(t, owner, ws, "drafters", rbac.PermPostsRead, rbac.PermPostsDraft)
	lead := e.invite(owner, ws, "lead@example.com", "leads", nil)
	viewer := roleID(t, owner, ws, rbac.RoleViewer)
	asViewer := e.sendTo(lead, ws, "viewer@example.com", viewer)
	asLead := e.sendTo(lead, ws, "peer@example.com", leads)
	asDrafter := e.sendTo(lead, ws, "drafter@example.com", drafters)
	byAdmin := e.sendTo(admin, ws, "by-admin@example.com", leads)
	e.sendTo(owner, ws, "by-owner@example.com", leads)
	role := wsPath(ws, "/roles/"+leads.String())
	change := func(perms []string) int {
		return cancelledCount(t, owner.do("PATCH", role, map[string]any{"permissions": perms}).expect(t, 200))
	}

	// The holders can no longer give what the role lost, but can still give the role itself.
	n := change(leadPerms(rbac.PermPostsDraft))
	expectOpen(t, owner, ws, "viewer@example.com", "peer@example.com", "by-admin@example.com", "by-owner@example.com")
	e.expectCancelled(ws, "role_changed", asDrafter)
	if n != 1 {
		t.Fatalf("cancelled = %d, want 1", n)
	}

	// An administrator cannot give a role that now holds more than an administrator does.
	n = change(leadPerms(rbac.PermPostsDraft, rbac.PermWorkspaceDelete))
	expectOpen(t, owner, ws, "viewer@example.com", "peer@example.com", "by-owner@example.com")
	e.expectCancelled(ws, "role_changed", byAdmin)
	if n != 1 {
		t.Fatalf("cancelled = %d, want 1", n)
	}

	// Without the permission to manage the team, its holders cannot invite at all.
	n = change(leadPerms(rbac.PermMembersManage))
	expectOpen(t, owner, ws, "by-owner@example.com")
	e.expectCancelled(ws, "role_changed", asViewer, asLead)
	if n != 2 {
		t.Fatalf("cancelled = %d, want 2", n)
	}
}

// Whatever changed the sender, and whenever: accepting asks what they may give now.
func TestAnInvitationIsCheckedAgainWhenItIsAccepted(t *testing.T) {
	const sender = "(SELECT id FROM users WHERE email = 'admin@example.com')"
	for how, change := range map[string]string{
		"lower role":          "UPDATE workspace_members SET role_id = (SELECT id FROM roles WHERE workspace_id IS NULL AND key = 'editor') WHERE user_id = " + sender,
		"fewer brands":        "UPDATE workspace_members SET all_brands = false WHERE user_id = " + sender,
		"suspended":           "UPDATE workspace_members SET status = 'suspended' WHERE user_id = " + sender,
		"no longer a member":  "DELETE FROM workspace_members WHERE user_id = " + sender,
		"account disabled":    "UPDATE users SET status = 'disabled' WHERE id = " + sender,
		"sender not recorded": "UPDATE invitations SET invited_by = NULL WHERE email = 'second@example.com'",
	} {
		t.Run(how, func(t *testing.T) {
			e := newEnv(t)
			_, ws := e.createUser("owner@example.com", "Owner", "WS")
			owner := e.login("owner@example.com", testPassword)
			admin := e.invite(owner, ws, "admin@example.com", rbac.RoleAdmin, nil)
			sent := e.sendTo(admin, ws, "second@example.com", roleID(t, admin, ws, rbac.RoleAdmin))
			e.lookup(sent).expect(t, 200)
			// Written to the database directly, as for a change made before this rule or outside the app.
			if _, err := e.pool.Exec(context.Background(), change); err != nil {
				t.Fatal(err)
			}
			e.lookup(sent).expectErr(t, 404, "not_found")
			e.accept(sent).expectErr(t, 404, "not_found")
		})
	}
}

// An invitation created while its sender's access shrinks must not survive, whichever comes first.
func TestAnInvitationCreatedWhileItsSenderIsLoweredDoesNotSurvive(t *testing.T) {
	// what changes, and how creating is refused when the change is first
	cases := map[string]struct {
		status int
		code   string
	}{
		"member role":        {403, "forbidden"},
		"member brands":      {403, "brand_scope"},
		"role of the sender": {403, "role_escalation"},
		"role being given":   {403, "role_escalation"},
	}
	for how, refused := range cases {
		for _, first := range []string{"change", "invitation stored"} {
			t.Run(how+", "+first+" first", func(t *testing.T) {
				e := newEnv(t)
				ctx := context.Background()
				_, ws := e.createUser("owner@example.com", "Owner", "WS")
				owner := e.login("owner@example.com", testPassword)
				leads := customRole(t, owner, ws, "leads", leadPerms("")...)
				senderRole := "leads"
				if how == "role being given" {
					senderRole = rbac.RoleAdmin
				}
				if how == "member role" || how == "member brands" {
					senderRole = rbac.RoleAdmin
				}
				sender := e.invite(owner, ws, "sender@example.com", senderRole, nil)
				member := memberPath(t, owner, ws, "sender@example.com")
				brand := data[struct{ ID uuid.UUID }](t, owner.do("POST", wsPath(ws, "/brands"), brandBody("One")).expect(t, 201)).ID
				given := roleID(t, owner, ws, rbac.RoleViewer)
				var change func() resp
				switch how {
				case "member role":
					change = func() resp {
						return owner.do("PATCH", member, map[string]any{"role_id": roleID(t, owner, ws, rbac.RoleEditor)})
					}
				case "member brands":
					change = func() resp {
						return owner.do("PATCH", member, map[string]any{"all_brands": false, "brand_ids": []uuid.UUID{brand}})
					}
				case "role of the sender":
					given = leads
					change = func() resp {
						return owner.do("PATCH", wsPath(ws, "/roles/"+leads.String()), map[string]any{"permissions": leadPerms(rbac.PermMembersManage)})
					}
					refused.code = "forbidden"
				case "role being given":
					given = leads
					change = func() resp {
						return owner.do("PATCH", wsPath(ws, "/roles/"+leads.String()), map[string]any{"permissions": leadPerms("", rbac.PermWorkspaceDelete)})
					}
				}
				body := map[string]any{"email": "second@example.com", "role_id": given, "all_brands": true}

				// Hold the request that creates the invitation where the order is decided: at the quota lock, after it
				// checked its sender and before anything is stored, or at the e-mail, after the invitation is stored.
				hold, err := e.pool.Begin(ctx)
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = hold.Rollback(ctx) }()
				if first == "change" {
					_, err = hold.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('invitation:sender:' || (SELECT id FROM users WHERE email = 'sender@example.com'), 0))`)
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
				go func() { created <- sender.do("POST", wsPath(ws, "/invitations"), body) }()
				for deadline := time.Now().Add(time.Minute); waiting() < 1; time.Sleep(10 * time.Millisecond) {
					if time.Now().After(deadline) {
						t.Fatal("the invitation request never waited")
					}
				}
				changed := make(chan resp, 1)
				go func() { changed <- change() }()
				// It either finishes, or waits for the invitation that is being stored.
				for deadline := time.Now().Add(time.Minute); len(changed) == 0 && waiting() < 2; time.Sleep(10 * time.Millisecond) {
					if time.Now().After(deadline) {
						t.Fatal("the change neither finished nor waited")
					}
				}
				if err := hold.Commit(ctx); err != nil {
					t.Fatal(err)
				}
				result := <-changed
				res := <-created
				if result.Status >= 300 {
					t.Fatalf("change: %d %s", result.Status, result.Body)
				}
				expectOpen(t, owner, ws)
				if first == "change" {
					res.expectErr(t, refused.status, refused.code)
				} else {
					res.expect(t, 201)
				}
			})
		}
	}
}

// A change of a role that waited for the change of its sender is judged by what the sender may do after it.
func TestARoleChangeOfSomeoneWhoLostTheRightMeanwhileIsRefused(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser("owner@example.com", "Owner", "WS")
	owner := e.login("owner@example.com", testPassword)
	admin := e.invite(owner, ws, "admin@example.com", rbac.RoleAdmin, nil)
	drafters := customRole(t, owner, ws, "drafters", rbac.PermPostsRead, rbac.PermPostsDraft)
	member := memberPath(t, owner, ws, "admin@example.com")
	viewer := roleID(t, owner, ws, rbac.RoleViewer)

	answers := e.heldBack("LOCK TABLE audit_logs IN EXCLUSIVE MODE",
		func() resp { return owner.do("PATCH", member, map[string]any{"role_id": viewer}) },
		func() resp {
			return admin.do("PATCH", wsPath(ws, "/roles/"+drafters.String()), map[string]any{"permissions": []string{rbac.PermPostsRead}})
		})
	answers[0].expect(t, 204)
	answers[1].expectErr(t, 403, "forbidden")
}

// Role changes, member changes, invitations and accepting take several locks: none may wait in a circle.
func TestRoleChangesAndInvitationsAtOnceDoNotDeadlock(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser("owner@example.com", "Owner", "WS")
	owner := e.login("owner@example.com", testPassword)
	leads := customRole(t, owner, ws, "leads", leadPerms("")...)
	viewer := roleID(t, owner, ws, rbac.RoleViewer)
	const people = 3
	senders, members := make([]*client, people), make([]string, people)
	for i := range people {
		email := fmt.Sprintf("lead%d@example.com", i)
		senders[i] = e.invite(owner, ws, email, "leads", nil)
		members[i] = memberPath(t, owner, ws, email)
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	failed := map[string]int{}
	send := func(what string, c *client, method, path string, body any) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if r := c.do(method, path, body); r.Status >= 500 {
				mu.Lock()
				defer mu.Unlock()
				failed[fmt.Sprintf("%s: %d", what, r.Status)]++
			}
		}()
	}
	for round := range 6 {
		var accept []invitation
		for i := range people {
			accept = append(accept, e.sendTo(senders[i], ws, fmt.Sprintf("open%d-%d@example.com", round, i), []uuid.UUID{viewer, leads}[i%2]))
		}
		for i := range people {
			perms := leadPerms([]string{"", rbac.PermPostsDraft}[(round+i)%2])
			send("role", owner, "PATCH", wsPath(ws, "/roles/"+leads.String()), map[string]any{"permissions": perms})
			send("member", owner, "PATCH", members[i], map[string]any{"role_id": leads})
			send("invite", senders[i], "POST", wsPath(ws, "/invitations"), map[string]any{"email": fmt.Sprintf("new%d-%d@example.com", round, i), "role_id": leads, "all_brands": true})
			send("accept", e.client(), "POST", "/api/v1/invitations/accept", map[string]string{"token": accept[i].token, "display_name": "Invited", "password": testPassword})
		}
		wg.Wait()
	}
	if len(failed) != 0 {
		t.Fatalf("failed requests: %v", failed)
	}
}
