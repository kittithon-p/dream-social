package httpapi_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/scheduling"
	"github.com/kittithon-p/dream-social/internal/scheduling/httpapi"
	"github.com/kittithon-p/dream-social/internal/store"
)

func newEnv(t *testing.T) (*apitest.Env, apitest.Owner) {
	e := apitest.New(t, func(e *apitest.Env, m apitest.Mounts) { httpapi.New(e.Pool).Routes(m.WS) })
	return e, e.NewOwner("owner@example.com", nil)
}

func account(t *testing.T, e *apitest.Env, ws, brand uuid.UUID) uuid.UUID {
	t.Helper()
	a, err := e.Q().CreateSocialAccount(context.Background(), store.CreateSocialAccountParams{WorkspaceID: ws, BrandID: brand, Provider: "mock",
		ExternalAccountID: "mock-" + uuid.NewString()[:8], DisplayName: "Mock", PublishMode: "validate_only", CapabilityFlags: []byte("{}")})
	if err != nil {
		t.Fatal(err)
	}
	return a.ID
}

func TestSlotsDriveTheNextFreeTime(t *testing.T) {
	e, o := newEnv(t)
	acct := account(t, e, o.WS, o.BrandA)
	base := apitest.WS(o.WS, "/brands/"+o.BrandA.String())
	next := apitest.WS(o.WS, "/social-accounts/"+acct.String()+"/next-slots?count=3")

	got := apitest.Data[httpapi.Schedule](o.C.Do("POST", base+"/posting-slots", map[string]any{"weekdays": []int{1, 4}, "time": "10:30"}).Expect(200))
	if len(got.Slots) != 2 || got.Slots[0].Time != "10:30" || got.Slots[0].Weekday != 1 {
		t.Fatalf("slots %+v", got.Slots)
	}
	// Adding the same time again changes nothing.
	got = apitest.Data[httpapi.Schedule](o.C.Do("POST", base+"/posting-slots", map[string]any{"weekdays": []int{1}, "time": "10:30"}).Expect(200))
	if len(got.Slots) != 2 {
		t.Fatalf("duplicate slot %+v", got.Slots)
	}
	free := apitest.Data[httpapi.NextSlots](o.C.Do("GET", next, nil).Expect(200))
	loc, err := time.LoadLocation(free.Timezone)
	if err != nil || len(free.Times) != 3 {
		t.Fatalf("%+v %v", free, err)
	}
	for _, at := range free.Times {
		if l := at.In(loc); l.Format("15:04") != "10:30" || (l.Weekday() != time.Monday && l.Weekday() != time.Thursday) {
			t.Fatalf("not a posting time: %s", l)
		}
	}

	// A holiday of the brand is skipped, also by an account with limits of its own.
	first := free.Times[0].In(loc).Format(time.DateOnly)
	o.C.Do("PUT", base+"/posting-schedule", map[string]any{"holidays": []string{first, first}, "blackouts": []any{}}).Expect(200)
	got = apitest.Data[httpapi.Schedule](o.C.Do("PUT", base+"/posting-schedule/accounts/"+acct.String(), map[string]any{
		"min_interval_minutes": 0, "daily_post_limit": 1, "reels_min_lead_minutes": 0, "duplicate_window_days": 0, "block_expired_content": true,
		"holidays": []string{}, "blackouts": []map[string]any{{"weekday": []int{4}, "from": "00:00", "to": "00:00"}}}).Expect(200))
	if len(got.Brand.Holidays) != 1 || len(got.Accounts) != 1 || got.Accounts[0].DailyPostLimit != 1 {
		t.Fatalf("%+v", got)
	}
	free = apitest.Data[httpapi.NextSlots](o.C.Do("GET", next, nil).Expect(200))
	for _, at := range free.Times {
		if l := at.In(loc); l.Format(time.DateOnly) == first || l.Weekday() != time.Monday {
			t.Fatalf("the brand holiday or the account's blackout is ignored: %s", l)
		}
	}

	// The brand's time zone moves: the slots and the account's rules follow it.
	err = scheduling.SaveBrandRules(context.Background(), e.Q(), o.WS, o.BrandA, scheduling.BrandRules{Timezone: "America/Sao_Paulo", MinIntervalMinutes: 60})
	if err != nil {
		t.Fatal(err)
	}
	var zones int
	if err := e.Pool.QueryRow(context.Background(), "SELECT count(*) FROM (SELECT timezone FROM posting_slots UNION ALL SELECT timezone FROM posting_rules WHERE brand_id = $1) z WHERE timezone <> 'America/Sao_Paulo'", o.BrandA).Scan(&zones); err != nil || zones != 0 {
		t.Fatalf("zones left behind: %d %v", zones, err)
	}

	got = apitest.Data[httpapi.Schedule](o.C.Do("DELETE", base+"/posting-schedule/accounts/"+acct.String(), nil).Expect(200))
	if len(got.Accounts) != 0 || len(got.Brand.Holidays) != 1 {
		t.Fatalf("%+v", got)
	}
	got = apitest.Data[httpapi.Schedule](o.C.Do("DELETE", base+"/posting-slots/"+got.Slots[0].ID.String(), nil).Expect(200))
	if len(got.Slots) != 1 {
		t.Fatalf("%+v", got.Slots)
	}
}

func TestNewPeriodsLeaveScheduledPostsAloneAndSayWhich(t *testing.T) {
	e, o := newEnv(t)
	acct := account(t, e, o.WS, o.BrandA)
	ctx := context.Background()
	at := time.Now().Add(72 * time.Hour).UTC().Truncate(time.Hour)
	var postID, versionID uuid.UUID
	err := e.Pool.QueryRow(ctx, "INSERT INTO posts (workspace_id, brand_id, title, status, content_kind, created_by_type) VALUES ($1, $2, 'Sale', 'SCHEDULED', 'feed', 'user') RETURNING id", o.WS, o.BrandA).Scan(&postID)
	if err == nil {
		err = e.Pool.QueryRow(ctx, "INSERT INTO post_versions (workspace_id, brand_id, post_id, version_no, content_hash, created_by_type) VALUES ($1, $2, $3, 1, '\\x00', 'user') RETURNING id", o.WS, o.BrandA, postID).Scan(&versionID)
	}
	if err == nil {
		_, err = e.Pool.Exec(ctx, "UPDATE posts SET current_version_id = $1 WHERE id = $2", versionID, postID)
	}
	if err == nil {
		_, err = e.Pool.Exec(ctx, "INSERT INTO post_targets (workspace_id, brand_id, post_id, post_version_id, social_account_id, provider, content_format, status, scheduled_at) VALUES ($1, $2, $3, $4, $5, 'mock', 'feed', 'SCHEDULED', $6)", o.WS, o.BrandA, postID, versionID, acct, at)
	}
	if err != nil {
		t.Fatal(err)
	}
	url := apitest.WS(o.WS, "/brands/"+o.BrandA.String()+"/posting-schedule")
	zone := apitest.Data[httpapi.Schedule](o.C.Do("GET", url, nil).Expect(200)).Timezone
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	got := apitest.Data[httpapi.Schedule](o.C.Do("PUT", url, map[string]any{"holidays": []string{at.In(loc).Format(time.DateOnly)}}).Expect(200))
	if got.Affected.Count != 1 || len(got.Affected.Posts) != 1 || got.Affected.Posts[0].PostID != postID {
		t.Fatalf("%+v", got.Affected)
	}
	var status string
	var still time.Time
	if err := e.Pool.QueryRow(ctx, "SELECT status, scheduled_at FROM post_targets WHERE post_id = $1", postID).Scan(&status, &still); err != nil || status != "SCHEDULED" || !still.Equal(at) {
		t.Fatalf("the scheduled post changed: %s %s %v", status, still, err)
	}
	var logged int
	if err := e.Pool.QueryRow(ctx, "SELECT count(*) FROM audit_logs WHERE action = 'brand.posting_schedule_update'").Scan(&logged); err != nil || logged != 1 {
		t.Fatalf("audit %d %v", logged, err)
	}
}

func TestScheduleValidationAndAccess(t *testing.T) {
	e, o := newEnv(t)
	acctB := account(t, e, o.WS, o.BrandB)
	base := apitest.WS(o.WS, "/brands/"+o.BrandA.String())
	for _, bad := range []map[string]any{
		{"weekdays": []int{}, "time": "10:00"}, {"weekdays": []int{7}, "time": "10:00"}, {"weekdays": []int{1}, "time": "25:00"},
		{"weekdays": []int{1}, "time": "10:00", "content_kind": "nope"},
	} {
		o.C.Do("POST", base+"/posting-slots", bad).ExpectErr(422, "validation_failed")
	}
	o.C.Do("PUT", base+"/posting-schedule", map[string]any{"holidays": []string{"soon"}}).ExpectErr(422, "validation_failed")
	o.C.Do("PUT", base+"/posting-schedule", map[string]any{"blackouts": []map[string]any{{"from": "9", "to": "10:00"}}}).ExpectErr(422, "validation_failed")
	// An account of another brand does not exist under this one.
	o.C.Do("POST", base+"/posting-slots", map[string]any{"weekdays": []int{1}, "time": "10:00", "social_account_id": acctB}).Expect(404)
	o.C.Do("PUT", base+"/posting-schedule/accounts/"+acctB.String(), map[string]any{}).Expect(404)
	o.C.Do("DELETE", base+"/posting-slots/"+uuid.NewString(), nil).Expect(404)

	// An editor of brand A reads it and asks for free times, changes nothing and sees nothing of brand B.
	editor := e.User("editor@example.com", "Editor")
	e.Member(o.WS, editor, "editor", []uuid.UUID{o.BrandA})
	c := e.As(editor)
	c.Do("GET", base+"/posting-schedule", nil).Expect(200)
	c.Do("POST", base+"/posting-slots", map[string]any{"weekdays": []int{1}, "time": "10:00"}).Expect(403)
	c.Do("GET", apitest.WS(o.WS, "/brands/"+o.BrandB.String()+"/posting-schedule"), nil).Expect(404)
	c.Do("GET", apitest.WS(o.WS, "/social-accounts/"+acctB.String()+"/next-slots"), nil).Expect(404)
}
