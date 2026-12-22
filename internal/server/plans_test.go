package server_test

// Plans are off unless configured; when on, the server enforces them.

import (
	"context"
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
