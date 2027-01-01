package server_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/kittithon-p/dream-social/internal/config"
	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
)

// heldBack sends the requests while the test holds a lock that stops the first one before it commits, and lets them go
// when all of them wait. The order they are given in is the order in which they are sent.
func (e *env) heldBack(lock string, requests ...func() resp) []resp {
	e.t.Helper()
	ctx := context.Background()
	hold, err := e.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = hold.Rollback(ctx) }()
	if _, err := hold.Exec(ctx, lock); err != nil {
		e.t.Fatal(err)
	}
	answers := make([]chan resp, len(requests))
	for i, send := range requests {
		answers[i] = make(chan resp, 1)
		go func() { answers[i] <- send() }()
		for deadline := time.Now().Add(time.Minute); ; time.Sleep(10 * time.Millisecond) {
			var waiting int
			err := e.pool.QueryRow(ctx, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'").Scan(&waiting)
			if err != nil {
				e.t.Fatal(err)
			}
			if waiting > i {
				break
			}
			if time.Now().After(deadline) {
				e.t.Fatalf("request %d never waited", i+1)
			}
		}
	}
	if err := hold.Commit(ctx); err != nil {
		e.t.Fatal(err)
	}
	out := make([]resp, len(requests))
	for i := range answers {
		out[i] = <-answers[i]
	}
	return out
}

func (e *env) activeOwners(ws uuid.UUID) (n int) {
	e.t.Helper()
	err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM workspace_members m JOIN roles r ON r.id = m.role_id
		WHERE m.workspace_id = $1 AND r.is_system AND r.key = 'owner' AND m.status = 'active'`, ws).Scan(&n)
	if err != nil {
		e.t.Fatal(err)
	}
	return n
}

// A change of role that read the member before the member lost access must not give the access back.
func TestARoleChangeMadeAtTheSameTimeDoesNotUndoALossOfAccess(t *testing.T) {
	for _, how := range []string{"suspend", "remove"} {
		t.Run(how, func(t *testing.T) {
			e := newEnv(t)
			_, ws := e.createUser("owner@example.com", "Owner", "WS")
			owner := e.login("owner@example.com", testPassword)
			admin := e.invite(owner, ws, "admin@example.com", rbac.RoleAdmin, nil)
			member := memberPath(t, owner, ws, "admin@example.com")
			editor := roleID(t, owner, ws, rbac.RoleEditor)
			lose := func() resp {
				if how == "remove" {
					return owner.do("DELETE", member, nil)
				}
				return owner.do("PATCH", member, map[string]string{"status": "suspended"})
			}

			answers := e.heldBack("SELECT 1 FROM workspace_members m JOIN users u ON u.id = m.user_id WHERE u.email = 'admin@example.com' FOR UPDATE OF m",
				lose, func() resp { return owner.do("PATCH", member, map[string]any{"role_id": editor}) })
			answers[0].expect(t, 204)
			if how == "remove" {
				answers[1].expectErr(t, 404, "not_found")
			} else {
				answers[1].expect(t, 204)
			}
			admin.do("GET", wsPath(ws, "/members"), nil).expectErr(t, 404, "not_found")
		})
	}
}

// Each of two owners acting on the other would pass the last-owner check if neither saw what the other did.
func TestTwoOwnersWhoActOnEachOtherAtOnceLeaveAnOwner(t *testing.T) {
	for _, how := range []string{"suspend", "remove", "demote"} {
		t.Run(how, func(t *testing.T) {
			e := newEnv(t)
			_, ws := e.createUser("first@example.com", "First", "WS")
			first := e.login("first@example.com", testPassword)
			second := e.invite(first, ws, "second@example.com", rbac.RoleOwner, nil)
			admin := roleID(t, first, ws, rbac.RoleAdmin)
			act := func(c *client, email string) func() resp {
				member := memberPath(t, first, ws, email)
				return func() resp {
					switch how {
					case "remove":
						return c.do("DELETE", member, nil)
					case "demote":
						return c.do("PATCH", member, map[string]any{"role_id": admin})
					}
					return c.do("PATCH", member, map[string]string{"status": "suspended"})
				}
			}

			answers := e.heldBack("LOCK TABLE audit_logs IN EXCLUSIVE MODE", act(first, "second@example.com"), act(second, "first@example.com"))
			if n := e.activeOwners(ws); n != 1 {
				t.Fatalf("active owners = %d after answers %d and %d", n, answers[0].Status, answers[1].Status)
			}
			answers[0].expect(t, 204)
			if how == "demote" {
				// The second is an administrator by then, and cannot change an owner.
				answers[1].expectErr(t, 403, "role_escalation")
			} else {
				// Who was removed or suspended meanwhile changes nothing any more.
				answers[1].expectErr(t, 404, "not_found")
			}
		})
	}
}

// A request that waited for another change is judged by what its sender may do after that change.
func TestAMemberChangeOfSomeoneWhoLostTheRightMeanwhileIsRefused(t *testing.T) {
	for how, code := range map[string]string{"demoted": "forbidden", "limited to a brand": "brand_scope"} {
		t.Run(how, func(t *testing.T) {
			e := newEnv(t)
			_, ws := e.createUser("owner@example.com", "Owner", "WS")
			owner := e.login("owner@example.com", testPassword)
			admin := e.invite(owner, ws, "admin@example.com", rbac.RoleAdmin, nil)
			e.invite(owner, ws, "editor@example.com", rbac.RoleEditor, nil)
			lose := map[string]any{"role_id": roleID(t, owner, ws, rbac.RoleViewer)}
			if how == "limited to a brand" {
				brand := data[struct{ ID uuid.UUID }](t, owner.do("POST", wsPath(ws, "/brands"), brandBody("One")).expect(t, 201))
				lose = map[string]any{"all_brands": false, "brand_ids": []uuid.UUID{brand.ID}}
			}
			administrator := memberPath(t, owner, ws, "admin@example.com")
			editor := memberPath(t, owner, ws, "editor@example.com")

			answers := e.heldBack("LOCK TABLE audit_logs IN EXCLUSIVE MODE",
				func() resp { return owner.do("PATCH", administrator, lose) },
				func() resp { return admin.do("PATCH", editor, map[string]string{"status": "suspended"}) })
			answers[0].expect(t, 204)
			answers[1].expectErr(t, 403, code)
		})
	}
}

// Changes of members, reactivations and invitations take several locks: however they meet, none may wait in a circle.
func TestManyMembershipChangesAtOnceDoNotDeadlock(t *testing.T) {
	e := newEnvWith(t, func(c *config.Config) { c.Plans = config.PlansConfig{Enabled: true, Default: "free"} }, nil)
	ctx := context.Background()
	// With a limit on members, reactivating and inviting take the lock of the plan too.
	if _, err := plans.Save(ctx, store.New(e.pool), "free", plans.Definition{Name: "free", Limits: map[string]float64{plans.Members: 100}}); err != nil {
		t.Fatal(err)
	}
	_, ws := e.createUser("owner@example.com", "Owner", "WS")
	owner := e.login("owner@example.com", testPassword)
	const people = 4
	admins, members := make([]*client, people), make([]string, people)
	for i := range people {
		email := fmt.Sprintf("admin%d@example.com", i)
		admins[i] = e.invite(owner, ws, email, rbac.RoleAdmin, nil)
		members[i] = memberPath(t, owner, ws, email)
	}
	// The role they hold already: writing it still takes the row, and they stay able to change each other and invite.
	adminRole := roleID(t, owner, ws, rbac.RoleAdmin)
	viewer := roleID(t, owner, ws, rbac.RoleViewer)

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
	invite := func(c *client, round, i int) {
		send("invite", c, "POST", wsPath(ws, "/invitations"), map[string]any{"email": fmt.Sprintf("new%d-%d@example.com", round, i), "role_id": viewer, "all_brands": true})
	}
	for round := range 8 {
		for i := range people {
			send("suspend", owner, "PATCH", members[i], map[string]string{"status": "suspended"})
			send("reactivate", owner, "PATCH", members[i], map[string]string{"status": "active"})
			send("role", owner, "PATCH", members[i], map[string]any{"role_id": adminRole})
			// Every administrator also invites, and suspends and reactivates a neighbour.
			invite(admins[i], round, i)
			send("neighbour", admins[i], "PATCH", members[(i+1)%people], map[string]string{"status": []string{"suspended", "active"}[(round+i)%2]})
		}
		wg.Wait()
		// Every other one starts the next round suspended, so that some reactivations are real ones.
		for i := range people {
			// 204, or 200 when the suspension cancelled an invitation that got in first.
			cancelledCount(t, owner.do("PATCH", members[i], map[string]string{"status": []string{"suspended", "active"}[(round+i)%2]}))
		}
	}
	for i := range people {
		invite(admins[i], 8, i)
		send("remove", owner, "DELETE", members[i], nil)
		send("reactivate", owner, "PATCH", members[i], map[string]string{"status": "active"})
		send("neighbour", admins[i], "DELETE", members[(i+1)%people], nil)
	}
	wg.Wait()
	if len(failed) != 0 {
		t.Fatalf("failed requests: %v", failed)
	}
	if n := e.activeOwners(ws); n != 1 {
		t.Fatalf("active owners = %d", n)
	}
}
