package server_test

// Plans are off unless configured; when on, the server enforces them.

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/config"
	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/store"
)

func TestPlansOffChangesNothing(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser("owner@example.com", "Owner", "One")
	c := e.login("owner@example.com", testPassword)
	base := "/api/v1/workspaces/" + ws.String()
	c.do("GET", base+"/plan", nil).expectErr(t, 404, "not_found")
	if data[struct {
		PlansEnabled bool `json:"plans_enabled"`
	}](t, c.do("GET", base, nil).expect(t, 200)).PlansEnabled {
		t.Fatal("plans reported on")
	}
	c.do("GET", "/api/v1/operator/plans", nil).expectErr(t, 404, "not_found")
	// A plan in the database does nothing while the switch is off.
	q := store.New(e.pool)
	if _, err := plans.Save(context.Background(), q, "tiny", plans.Definition{Name: "Tiny", Limits: map[string]float64{plans.Brands: 0}}); err != nil {
		t.Fatal(err)
	}
	if err := plans.Assign(context.Background(), q, ws, "tiny"); err != nil {
		t.Fatal(err)
	}
	c.do("POST", base+"/brands", map[string]any{"name": "Brand"}).expect(t, 201)
}

func TestPlanLimits(t *testing.T) {
	e := newEnvWith(t, func(c *config.Config) { c.Plans = config.PlansConfig{Enabled: true, Default: "free"} }, nil)
	ctx := context.Background()
	q := store.New(e.pool)
	save := func(code string, limits map[string]float64, features map[string]bool) {
		t.Helper()
		if _, err := plans.Save(ctx, q, code, plans.Definition{Name: code, Limits: limits, Features: features}); err != nil {
			t.Fatal(err)
		}
	}
	save("free", map[string]float64{plans.Brands: 2, plans.OwnWorkspaces: 2}, nil)
	save("big", map[string]float64{plans.Brands: 10}, nil)
	_, ws := e.createUser("owner@example.com", "Owner", "One")
	c := e.login("owner@example.com", testPassword)
	base := "/api/v1/workspaces/" + ws.String()

	if !data[struct {
		PlansEnabled bool `json:"plans_enabled"`
	}](t, c.do("GET", base, nil).expect(t, 200)).PlansEnabled {
		t.Fatal("plans not reported")
	}

	// Parallel creation cannot pass the limit.
	var wg sync.WaitGroup
	var mu sync.Mutex
	got := map[int]int{}
	for i := range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := c.do("POST", base+"/brands", map[string]any{"name": "Brand " + string(rune('a'+i))})
			mu.Lock()
			got[r.Status]++
			mu.Unlock()
		}()
	}
	wg.Wait()
	if got[201] != 2 || got[403] != 4 {
		t.Fatal(got)
	}
	r := c.do("POST", base+"/brands", map[string]any{"name": "Z"})
	r.expectErr(t, 403, plans.CodeLimit)
	o := data[plans.Overview](t, c.do("GET", base+"/plan", nil).expect(t, 200))
	if !o.Enabled || o.Code != "free" || o.Source != plans.SourceDefault || len(o.Limits) != 1 || o.Limits[0].Used != 2 {
		t.Fatalf("%+v", o)
	}

	// One more free workspace, not two.
	c.do("POST", "/api/v1/workspaces", map[string]any{"name": "Two", "slug": "two"}).expect(t, 201)
	c.do("POST", "/api/v1/workspaces", map[string]any{"name": "Three", "slug": "three"}).expectErr(t, 403, plans.CodeLimit)

	// Only a super admin reaches the operator pages.
	c.do("GET", "/api/v1/operator/plans", nil).expectErr(t, 404, "not_found")
	if _, err := e.pool.Exec(ctx, "UPDATE users SET is_super_admin = true"); err != nil {
		t.Fatal(err)
	}
	c.do("GET", "/api/v1/operator/plans", nil).expect(t, 200)
	// The search takes what is typed as it is written: a wildcard is not "every workspace".
	for _, q := range []string{"%25", "_", "%5C"} {
		if found := data[[]plans.WorkspaceRow](t, c.do("GET", "/api/v1/operator/workspaces?q="+q, nil).expect(t, 200)); len(found) != 0 {
			t.Errorf("search %s = %v", q, found)
		}
	}
	if found := data[[]plans.WorkspaceRow](t, c.do("GET", "/api/v1/operator/workspaces?q=one", nil).expect(t, 200)); len(found) != 1 {
		t.Errorf("search one = %v", found)
	}
	c.do("PUT", "/api/v1/operator/plans/bad", map[string]any{"name": "Bad", "limits": map[string]any{"nope": 1}}).expect(t, 422)
	c.do("PUT", "/api/v1/operator/workspaces/"+ws.String()+"/plan", map[string]any{"plan_code": "big"}).expect(t, 204)
	c.do("POST", base+"/brands", map[string]any{"name": "Third"}).expect(t, 201)

	// Downgrade: nothing is removed, only new ones are refused.
	c.do("DELETE", "/api/v1/operator/workspaces/"+ws.String()+"/plan", nil).expect(t, 204)
	c.do("POST", base+"/brands", map[string]any{"name": "Fourth"}).expectErr(t, 403, plans.CodeLimit)
	if n, _ := q.PlanCountBrands(ctx, ws); n != 3 {
		t.Fatal(n)
	}
}

func TestPlanScheduledApiCallsAndFeatures(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	q := store.New(e.pool)
	_, ws := e.createUser("owner@example.com", "Owner", "One")
	g := &plans.Guard{Default: "p"}
	if _, err := plans.Save(ctx, q, "p", plans.Definition{Name: "P", Limits: map[string]float64{plans.ScheduledPosts: 1, plans.APICalls: 2},
		Features: map[string]bool{plans.FeatureAutomation: false}}); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(time.Hour)
	if err := g.Scheduled(ctx, q, ws, []plans.Slot{{TargetID: uuid.New(), At: at}}); err != nil {
		t.Fatal(err)
	}
	if err := g.Scheduled(ctx, q, ws, []plans.Slot{{TargetID: uuid.New(), At: at}, {TargetID: uuid.New(), At: at}}); err == nil || !strings.Contains(err.Error(), plans.CodeLimit) {
		t.Fatal(err)
	}
	for i := range 3 {
		err := g.APICall(ctx, q, ws)
		if (err != nil) != (i == 2) {
			t.Fatal(i, err)
		}
	}
	if on, err := g.Allowed(ctx, q, ws, plans.FeatureAutomation); on || err != nil {
		t.Fatal(on, err)
	}
	if on, err := g.Allowed(ctx, q, ws, plans.FeatureAI); !on || err != nil {
		t.Fatal(on, err)
	}
	limit := g.Feature(ctx, q, ws, plans.FeatureAutomation)
	for i, want := range []bool{true, false} {
		first, err := g.FirstNotice(ctx, q, ws, limit)
		if err != nil || first != want {
			t.Fatal(i, first, err)
		}
	}
	// A nil guard allows everything.
	var off *plans.Guard
	if off.Check(ctx, q, ws, plans.Brands, 100) != nil || off.APICall(ctx, q, ws) != nil || off.Feature(ctx, q, ws, plans.FeatureAutomation) != nil {
		t.Fatal("nil guard refused")
	}
}

// Only places that are planned or were published count; what the system takes off the schedule keeps its place, and a
// bulk assignment is not payment.
func TestPlanMonthlyPlacesAndBulkAssignment(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	q := store.New(e.pool)
	user, ws := e.createUser("owner@example.com", "Owner", "One")
	if _, err := plans.Save(ctx, q, "p", plans.Definition{Name: "P", Limits: map[string]float64{plans.ScheduledPosts: 1, plans.OwnWorkspaces: 1}}); err != nil {
		t.Fatal(err)
	}
	g := &plans.Guard{Default: "p"}
	exec := func(sql string, args ...any) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := e.pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	brand := exec("INSERT INTO brands (workspace_id, name, slug) VALUES ($1, 'B', 'b') RETURNING id", ws)
	acct := exec("INSERT INTO social_accounts (workspace_id, brand_id, provider, external_account_id, display_name) VALUES ($1, $2, 'mock', 'x', 'x') RETURNING id", ws, brand)
	at := time.Now().Add(time.Hour)
	post := func(status string, reason any) uuid.UUID {
		id := exec("INSERT INTO posts (workspace_id, brand_id, status, created_by_type) VALUES ($1, $2, 'APPROVED', 'user') RETURNING id", ws, brand)
		ver := exec("INSERT INTO post_versions (workspace_id, brand_id, post_id, version_no, caption, content_hash, created_by_type) VALUES ($1, $2, $3, 1, 'c', '\\x00', 'user') RETURNING id", ws, brand, id)
		exec("INSERT INTO post_targets (workspace_id, brand_id, post_id, post_version_id, social_account_id, provider, content_format, status, status_reason_code, scheduled_at) VALUES ($1, $2, $3, $4, $5, 'mock', 'feed', $6, $7, $8) RETURNING id",
			ws, brand, id, ver, acct, status, reason, at)
		return id
	}
	add := func(p uuid.UUID) error {
		return g.Scheduled(ctx, q, ws, []plans.Slot{{TargetID: uuid.New(), PostID: p, At: at}})
	}
	post("FAILED", nil)
	post("CANCELLED", "cancelled_by_user")
	if err := add(uuid.New()); err != nil {
		t.Fatal("failed and cancelled destinations counted: ", err)
	}
	moved := post("CANCELLED", "deadline_changed")
	post("SCHEDULED", nil) // the month is full
	if err := add(uuid.New()); err == nil {
		t.Fatal("a full month accepted a new post")
	}
	if err := add(moved); err != nil {
		t.Fatal("a moved reminder lost its place: ", err)
	}

	if _, err := q.PlanAssignUnassigned(ctx, "p"); err != nil {
		t.Fatal(err)
	}
	if err := g.NewWorkspace(ctx, q, user.ID); err == nil {
		t.Fatal("a bulk assignment counted as payment")
	}
	if err := plans.Assign(ctx, q, ws, "p"); err != nil {
		t.Fatal(err)
	}
	if err := g.NewWorkspace(ctx, q, user.ID); err != nil {
		t.Fatal(err)
	}
}

// Editing a scheduled post does not free its place for another post, and it gets that place back.
func TestAnEditedPostKeepsItsPlaceOfTheMonth(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	q := store.New(e.pool)
	_, ws := e.createUser("owner@example.com", "Owner", "One")
	limit := func(n float64) {
		if _, err := plans.Save(ctx, q, "p", plans.Definition{Name: "P", Limits: map[string]float64{plans.ScheduledPosts: n}}); err != nil {
			t.Fatal(err)
		}
	}
	limit(2)
	g := &plans.Guard{Default: "p"}
	exec := func(sql string, args ...any) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := e.pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	brand := exec("INSERT INTO brands (workspace_id, name, slug) VALUES ($1, 'B', 'b') RETURNING id", ws)
	acct := exec("INSERT INTO social_accounts (workspace_id, brand_id, provider, external_account_id, display_name) VALUES ($1, $2, 'mock', 'x', 'x') RETURNING id", ws, brand)
	at := time.Now().Add(time.Hour)
	// A post that was scheduled and then edited.
	edited := func() uuid.UUID {
		id := exec("INSERT INTO posts (workspace_id, brand_id, status, created_by_type) VALUES ($1, $2, 'DRAFT', 'user') RETURNING id", ws, brand)
		ver := exec("INSERT INTO post_versions (workspace_id, brand_id, post_id, version_no, caption, content_hash, created_by_type) VALUES ($1, $2, $3, 1, 'c', '\\x00', 'user') RETURNING id", ws, brand, id)
		exec("INSERT INTO post_targets (workspace_id, brand_id, post_id, post_version_id, social_account_id, provider, content_format, status, status_reason_code, scheduled_at) VALUES ($1, $2, $3, $4, $5, 'mock', 'feed', 'CANCELLED', 'content_edited', $6) RETURNING id",
			ws, brand, id, ver, acct, at)
		return id
	}
	add := func(p uuid.UUID) error {
		return g.Scheduled(ctx, q, ws, []plans.Slot{{TargetID: uuid.New(), PostID: p, At: at}})
	}
	a, b := edited(), edited()
	if err := add(uuid.New()); err == nil {
		t.Fatal("editing freed the month for another post")
	}
	if err := add(a); err != nil {
		t.Fatal("an edited post lost its place: ", err)
	}
	limit(1)
	if err := add(a); err != nil {
		t.Fatal("lowering the plan took the place of an edited post: ", err)
	}
	// A place given up since is not had again: cancelled after being scheduled once more, or moved to another month.
	live := func(p uuid.UUID, when time.Time) uuid.UUID {
		ver := exec("INSERT INTO post_versions (workspace_id, brand_id, post_id, version_no, caption, content_hash, created_by_type) VALUES ($1, $2, $3, 2, 'd', '\\x01', 'user') RETURNING id", ws, brand, p)
		return exec(`INSERT INTO post_targets (workspace_id, brand_id, post_id, post_version_id, social_account_id, provider, content_format, status, scheduled_at)
			VALUES ($1, $2, $3, $4, $5, 'mock', 'feed', 'SCHEDULED', $6) RETURNING id`, ws, brand, p, ver, acct, when)
	}
	limit(2) // b holds one place, a the other
	moved := live(a, at.AddDate(0, 1, 0))
	full := live(edited(), at)
	if err := g.Scheduled(ctx, q, ws, []plans.Slot{{TargetID: moved, PostID: a, At: at}}); err == nil {
		t.Fatal("moved away and back in above the limit")
	}
	exec("UPDATE post_targets SET status = 'CANCELLED', status_reason_code = 'cancelled_by_user' WHERE id = $1 RETURNING id", moved)
	exec("UPDATE posts SET status = 'CANCELLED' WHERE id = $1 RETURNING id", a)
	if err := add(a); err == nil {
		t.Fatal("cancelled and scheduled again above the limit")
	}
	exec("UPDATE post_targets SET status = 'CANCELLED', status_reason_code = 'cancelled_by_user' WHERE id = $1 RETURNING id", full)
	exec("UPDATE posts SET status = 'CANCELLED' WHERE id IN (SELECT post_id FROM post_targets WHERE id = $1) RETURNING id", full)
	exec("UPDATE posts SET deleted_at = now() WHERE id = $1 RETURNING id", b)
	if err := g.Scheduled(ctx, q, ws, []plans.Slot{{TargetID: uuid.New(), At: at}, {TargetID: uuid.New(), At: at}}); err != nil {
		t.Fatal("a cancelled or deleted post kept its place: ", err)
	}
}

// Whatever a person does with posts, the places used in a month never pass the limit, and they are the number shown:
// a random walk of schedule, edit, cancel, move to the next month and back, delete and publish, checked at each step.
func TestPlanPlacesStayWithinTheLimitWhateverIsDone(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	q := store.New(e.pool)
	_, ws := e.createUser("owner@example.com", "Owner", "One")
	const limit = 4
	if _, err := plans.Save(ctx, q, "p", plans.Definition{Name: "P", Limits: map[string]float64{plans.ScheduledPosts: limit}}); err != nil {
		t.Fatal(err)
	}
	g := &plans.Guard{Default: "p"}
	exec := func(sql string, args ...any) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := e.pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			t.Fatal(err)
		}
		return id
	}
	brand := exec("INSERT INTO brands (workspace_id, name, slug) VALUES ($1, 'B', 'b') RETURNING id", ws)
	var accounts [3]uuid.UUID
	for i := range accounts {
		accounts[i] = exec("INSERT INTO social_accounts (workspace_id, brand_id, provider, external_account_id, display_name) VALUES ($1, $2, 'mock', $3, 'x') RETURNING id", ws, brand, fmt.Sprint(i))
	}
	now := time.Now().UTC()
	months := [2]time.Time{time.Date(now.Year(), now.Month(), 15, 12, 0, 0, 0, time.UTC), time.Date(now.Year(), now.Month()+1, 15, 12, 0, 0, 0, time.UTC)}

	// The model counts places per post, on its own.
	type post struct {
		id, version  uuid.UUID
		versions     int
		targets      []uuid.UUID // the destinations of the current version, one per account it goes to
		month        int         // the month (1 or 2) of the live or kept places
		live, edited int         // how many places
		published    int
		cancelled    bool
		deleted      bool
	}
	var all []*post
	// PLAN_WALK_STEPS and PLAN_WALK_SEED make a longer walk, or the same one again.
	seed, steps := uint64(time.Now().UnixNano()), 600
	if v, err := strconv.ParseUint(os.Getenv("PLAN_WALK_SEED"), 10, 64); err == nil {
		seed = v
	}
	if v, err := strconv.Atoi(os.Getenv("PLAN_WALK_STEPS")); err == nil {
		steps = v
	}
	rng := rand.New(rand.NewPCG(seed, 1))
	newVersion := func(p *post) {
		p.versions++
		p.version = exec("INSERT INTO post_versions (workspace_id, brand_id, post_id, version_no, caption, content_hash, created_by_type) VALUES ($1, $2, $3, $4, 'c', '\\x00', 'user') RETURNING id", ws, brand, p.id, p.versions)
		p.targets = nil
		set := rng.Perm(len(accounts))[:1+rng.IntN(len(accounts))]
		for _, a := range set {
			p.targets = append(p.targets, exec("INSERT INTO post_targets (workspace_id, brand_id, post_id, post_version_id, social_account_id, provider, content_format, status) VALUES ($1, $2, $3, $4, $5, 'mock', 'feed', 'DRAFT') RETURNING id", ws, brand, p.id, p.version, accounts[a]))
		}
	}
	create := func() *post {
		p := &post{id: exec("INSERT INTO posts (workspace_id, brand_id, status, created_by_type) VALUES ($1, $2, 'APPROVED', 'user') RETURNING id", ws, brand)}
		newVersion(p)
		all = append(all, p)
		return p
	}
	slots := func(p *post, at time.Time) (out []plans.Slot) {
		for _, id := range p.targets {
			out = append(out, plans.Slot{TargetID: id, PostID: p.id, At: at})
		}
		return out
	}
	used := func() (u [2]int) {
		for _, p := range all {
			switch {
			case p.published > 0:
				u[p.month-1] += p.published
			case p.deleted:
			case p.live > 0:
				u[p.month-1] += p.live
			case p.edited > 0 && !p.cancelled:
				u[p.month-1] += p.edited
			}
		}
		return u
	}
	open := []*post{create(), create(), create(), create(), create()}
	var trail []string
	done := map[string]int{}
	for step := range steps {
		i := rng.IntN(len(open))
		p := open[i]
		op := []string{"schedule", "schedule", "schedule", "schedule", "schedule", "schedule", "edit", "edit", "edit", "move", "move", "move", "cancel", "delete", "publish"}[rng.IntN(15)]
		month := 1 + rng.IntN(2)
		trail = append(trail, fmt.Sprintf("%d:%s p%d m%d", step, op, i, month))
		fail := func(format string, args ...any) {
			t.Helper()
			t.Fatalf("seed %d: %s\n%v", seed, fmt.Sprintf(format, args...), trail[max(0, len(trail)-25):])
		}
		switch {
		case op == "schedule" && p.live == 0:
			err := g.Scheduled(ctx, q, ws, slots(p, months[month-1]))
			// A month refuses only what would take it past the limit; the places the post still holds there are its own.
			own := 0
			if p.edited > 0 && !p.cancelled && p.month == month {
				own = p.edited
			}
			add := len(p.targets)
			if want := add <= own || used()[month-1]-own+add <= limit; (err == nil) != want {
				fail("schedule %d: allowed=%v, want %v, used %v, own %d (%v)", add, err == nil, want, used(), own, err)
			}
			if err != nil {
				continue
			}
			exec("UPDATE post_targets SET status = 'SCHEDULED', status_reason_code = NULL, scheduled_at = $2 WHERE post_version_id = $1", p.version, months[month-1])
			exec("UPDATE posts SET status = 'SCHEDULED' WHERE id = $1", p.id)
			p.month, p.live, p.edited, p.cancelled = month, add, 0, false
		case op == "move" && p.live > 0:
			to := 3 - p.month
			err := g.Scheduled(ctx, q, ws, slots(p, months[to-1]))
			if want := used()[to-1]+p.live <= limit; (err == nil) != want {
				fail("move %d: allowed=%v, want %v, used %v (%v)", p.live, err == nil, want, used(), err)
			}
			if err != nil {
				continue
			}
			exec("UPDATE post_targets SET scheduled_at = $2 WHERE post_version_id = $1", p.version, months[to-1])
			p.month = to
		case op == "edit":
			if p.live > 0 {
				exec("UPDATE post_targets SET status = 'CANCELLED', status_reason_code = 'content_edited' WHERE post_version_id = $1", p.version)
				p.edited, p.live = p.live, 0
			}
			newVersion(p)
			exec("UPDATE posts SET status = 'DRAFT' WHERE id = $1", p.id)
			p.cancelled = false
		case op == "cancel" && p.live > 0:
			exec("UPDATE post_targets SET status = 'CANCELLED', status_reason_code = 'cancelled_by_user' WHERE post_version_id = $1", p.version)
			exec("UPDATE posts SET status = 'CANCELLED' WHERE id = $1", p.id)
			p.live, p.edited, p.cancelled = 0, 0, true
		case op == "delete":
			exec("UPDATE post_targets SET status = 'CANCELLED', status_reason_code = 'post_deleted' WHERE post_id = $1 AND status = 'SCHEDULED'", p.id)
			exec("UPDATE posts SET deleted_at = now() WHERE id = $1", p.id)
			p.live, p.deleted = 0, true
			open[i] = create()
		case op == "publish" && p.live > 0:
			exec("UPDATE post_targets SET status = 'PUBLISHED', external_post_id = id::text WHERE post_version_id = $1", p.version)
			exec("UPDATE posts SET status = 'PUBLISHED' WHERE id = $1", p.id)
			p.published, p.live = p.live, 0
			open[i] = create()
		default:
			continue
		}
		done[op]++
		model := used()
		for m, at := range months {
			rows, err := q.PlanScheduledByMonth(ctx, store.PlanScheduledByMonthParams{WorkspaceID: ws, Moving: []uuid.UUID{}, Posts: []uuid.UUID{},
				FromTime: &[]time.Time{plans.Month(at)}[0], ToTime: &[]time.Time{plans.Month(at).AddDate(0, 1, 0)}[0]})
			if err != nil {
				t.Fatal(err)
			}
			shown := 0
			if len(rows) > 0 {
				shown = int(rows[0].Others)
			}
			if shown != model[m] || model[m] > limit {
				fail("month %d: shown %d, held %d, limit %d", m+1, shown, model[m], limit)
			}
		}
		// Published places stay for good: without this a long walk would only refuse.
		if step%60 == 59 {
			exec("DELETE FROM post_targets WHERE workspace_id = $1 AND status = 'PUBLISHED'", ws)
			for _, x := range all {
				x.published = 0
			}
		}
	}
	t.Logf("seed %d, %d steps: %v", seed, steps, done)
	for _, op := range []string{"schedule", "move", "edit", "cancel", "delete", "publish"} {
		if done[op] == 0 {
			t.Fatalf("seed %d: %s never happened %v", seed, op, done)
		}
	}
}

// Changing which accounts a post goes to never adds places: what an edited post held is given up as soon as a later
// version of it is scheduled.
func TestSwappingAccountsDoesNotLiftThePlanLimit(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	q := store.New(e.pool)
	_, ws := e.createUser("owner@example.com", "Owner", "One")
	if _, err := plans.Save(ctx, q, "p", plans.Definition{Name: "P", Limits: map[string]float64{plans.ScheduledPosts: 1}}); err != nil {
		t.Fatal(err)
	}
	g := &plans.Guard{Default: "p"}
	exec := func(sql string, args ...any) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := e.pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			t.Fatal(err)
		}
		return id
	}
	brand := exec("INSERT INTO brands (workspace_id, name, slug) VALUES ($1, 'B', 'b') RETURNING id", ws)
	account := map[string]uuid.UUID{}
	for _, name := range []string{"x", "y", "z"} {
		account[name] = exec("INSERT INTO social_accounts (workspace_id, brand_id, provider, external_account_id, display_name) VALUES ($1, $2, 'mock', $3, $3) RETURNING id", ws, brand, name)
	}
	id := exec("INSERT INTO posts (workspace_id, brand_id, status, created_by_type) VALUES ($1, $2, 'APPROVED', 'user') RETURNING id", ws, brand)
	at, versions := time.Now().Add(time.Hour), 0
	// schedule edits the post to go to these accounts and schedules it; false when the month refuses.
	schedule := func(names ...string) bool {
		t.Helper()
		exec("UPDATE post_targets SET status = 'CANCELLED', status_reason_code = 'content_edited' WHERE post_id = $1 AND status = 'SCHEDULED'", id)
		versions++
		ver := exec("INSERT INTO post_versions (workspace_id, brand_id, post_id, version_no, caption, content_hash, created_by_type) VALUES ($1, $2, $3, $4, 'c', '\\x00', 'user') RETURNING id", ws, brand, id, versions)
		var slots []plans.Slot
		for _, n := range names {
			tg := exec("INSERT INTO post_targets (workspace_id, brand_id, post_id, post_version_id, social_account_id, provider, content_format, status) VALUES ($1, $2, $3, $4, $5, 'mock', 'feed', 'DRAFT') RETURNING id", ws, brand, id, ver, account[n])
			slots = append(slots, plans.Slot{TargetID: tg, PostID: id, At: at})
		}
		if g.Scheduled(ctx, q, ws, slots) != nil {
			return false
		}
		exec("UPDATE post_targets SET status = 'SCHEDULED', scheduled_at = $2 WHERE post_version_id = $1", ver, at)
		return true
	}
	if !schedule("x") || !schedule("y") || !schedule("z") {
		t.Fatal("swapping the one account in a full month was refused")
	}
	if schedule("x", "y", "z") {
		t.Fatal("three destinations within a limit of one")
	}
	if _, err := plans.Save(ctx, q, "p", plans.Definition{Name: "P", Limits: map[string]float64{plans.ScheduledPosts: 2}}); err != nil {
		t.Fatal(err)
	}
	if !schedule("x", "y") || !schedule("x") {
		t.Fatal("refused within the limit")
	}
	rows, err := q.PlanScheduledByMonth(ctx, store.PlanScheduledByMonthParams{WorkspaceID: ws, Moving: []uuid.UUID{}, Posts: []uuid.UUID{},
		FromTime: &[]time.Time{plans.Month(at)}[0], ToTime: &[]time.Time{plans.Month(at).AddDate(0, 1, 0)}[0]})
	if err != nil || len(rows) != 1 || rows[0].Others != 1 {
		t.Fatal("the dropped account's place is not free", rows, err)
	}
}
