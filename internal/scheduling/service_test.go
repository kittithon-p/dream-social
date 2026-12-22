package scheduling_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/kittithon-p/dream-social/internal/publishing/pubtest"
	"github.com/kittithon-p/dream-social/internal/scheduling"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/testutil/testdb"
)

func slotTime(h, m int) pgtype.Time {
	return pgtype.Time{Microseconds: int64(h*3600+m*60) * 1_000_000, Valid: true}
}

func target(p pubtest.Post, i int) scheduling.Target {
	t := p.Targets[i]
	return scheduling.Target{WorkspaceID: t.WorkspaceID, BrandID: t.BrandID, AccountID: t.SocialAccountID, PostID: t.PostID, Format: t.ContentFormat,
		ContentKind: p.Post.ContentKind, ContentHash: p.Version.ContentHash, ExpiresAt: p.Post.ExpiresAt}
}

func TestNextAvailableSlotWithExistingTargets(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := pubtest.New(t, pool)
	b := f.Brand(t, "SunnyBooks", "")
	acct := f.Account(t, b, "mock", "")
	bkk, _ := time.LoadLocation("Asia/Bangkok")
	now := time.Date(2026, 12, 21, 8, 0, 0, 0, bkk) // Monday 08:00
	svc := scheduling.NewService()
	svc.Now = func() time.Time { return now }
	// Brand slots every day at 09:00, 10:00 and 13:00 Bangkok.
	for wd := int16(0); wd < 7; wd++ {
		for _, h := range []int{9, 10, 13} {
			if _, err := f.Q.CreatePostingSlot(ctx, store.CreatePostingSlotParams{WorkspaceID: f.WorkspaceID, BrandID: b.ID, Weekday: wd, LocalTime: slotTime(h, 0), Timezone: "Asia/Bangkok", Source: "manual"}); err != nil {
				t.Fatal(err)
			}
		}
	}
	// An existing scheduled post at 09:00 blocks 09:00 and (2h interval) 10:00.
	at9 := time.Date(2026, 12, 21, 9, 0, 0, 0, bkk)
	f.Post(t, pubtest.PostSpec{Brand: b, Accounts: []store.SocialAccount{acct}, TargetStatus: "SCHEDULED", ScheduledAt: &at9})
	p := f.Post(t, pubtest.PostSpec{Brand: b, Accounts: []store.SocialAccount{acct}})
	got, err := svc.NextAvailableSlot(ctx, f.Q, target(p, 0), now)
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 21, 13, 0, 0, 0, bkk); !got.Equal(want) {
		t.Fatalf("next slot %s want %s", got.In(bkk), want)
	}
	five, err := svc.AvailableSlots(ctx, f.Q, target(p, 0), now, 5)
	if err != nil || len(five) != 5 {
		t.Fatalf("5 slots: %v %v", five, err)
	}
	wantFive := []time.Time{time.Date(2026, 12, 21, 13, 0, 0, 0, bkk), time.Date(2026, 12, 22, 9, 0, 0, 0, bkk), time.Date(2026, 12, 22, 13, 0, 0, 0, bkk),
		time.Date(2026, 12, 23, 9, 0, 0, 0, bkk), time.Date(2026, 12, 23, 13, 0, 0, 0, bkk)}
	for i := range wantFive {
		if !five[i].Equal(wantFive[i]) {
			t.Fatalf("slot %d = %s want %s", i, five[i].In(bkk), wantFive[i])
		}
	}
	// Account-level rule (daily limit 1) overrides the brand default.
	if _, err := f.Q.UpsertPostingRule(ctx, store.UpsertPostingRuleParams{WorkspaceID: f.WorkspaceID, BrandID: b.ID, SocialAccountID: &acct.ID, Timezone: "Asia/Bangkok",
		MinIntervalMinutes: 120, DailyPostLimit: 1, ReelsMinLeadMinutes: 45, DuplicateWindowDays: 30, BlockExpiredContent: true, Blackouts: json.RawMessage("[]"), Holidays: []pgtype.Date{}}); err != nil {
		t.Fatal(err)
	}
	got, err = svc.NextAvailableSlot(ctx, f.Q, target(p, 0), now)
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 22, 9, 0, 0, 0, bkk); !got.Equal(want) {
		t.Fatalf("with daily limit: %s want %s", got.In(bkk), want)
	}
}

func TestNextAvailableSlotFallbackWithoutSlots(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := pubtest.New(t, pool)
	b := f.Brand(t, "SunnyBooks", "")
	acct := f.Account(t, b, "mock", "")
	now := time.Date(2026, 12, 21, 3, 7, 0, 0, time.UTC)
	svc := scheduling.NewService()
	svc.Now = func() time.Time { return now }
	reel := f.Post(t, pubtest.PostSpec{Brand: b, Accounts: []store.SocialAccount{acct}, ContentKind: "reel", Format: "reel"})
	got, err := svc.NextAvailableSlot(ctx, f.Q, target(reel, 0), now)
	if err != nil {
		t.Fatal(err)
	}
	// now + 45m = 03:52 → next 15-minute boundary 04:00
	if want := time.Date(2026, 12, 21, 4, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Fatalf("reel fallback %s want %s", got, want)
	}
}

func TestValidateDuplicateAndPause(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := pubtest.New(t, pool)
	b := f.Brand(t, "SunnyBooks", "")
	acct := f.Account(t, b, "mock", "")
	now := time.Now()
	svc := scheduling.NewService()
	at := now.Add(48 * time.Hour)
	prev := now.Add(-time.Hour)
	f.Post(t, pubtest.PostSpec{Brand: b, Accounts: []store.SocialAccount{acct}, Caption: "same caption", TargetStatus: "SCHEDULED", ScheduledAt: &prev})
	p := f.Post(t, pubtest.PostSpec{Brand: b, Accounts: []store.SocialAccount{acct}, Caption: "same caption"})
	vs, err := svc.Validate(ctx, f.Q, target(p, 0), at)
	if err != nil {
		t.Fatal(err)
	}
	if scheduling.Codes(vs) != scheduling.CodeDuplicateContent {
		t.Fatalf("violations %v", vs)
	}
	if _, err := f.Q.CreateQueuePause(ctx, store.CreateQueuePauseParams{WorkspaceID: f.WorkspaceID, IsEmergency: true, PausedByType: "user", Reason: "test"}); err != nil {
		t.Fatal(err)
	}
	paused, code, err := svc.IsPaused(ctx, f.Q, target(p, 0))
	if err != nil || !paused || code != scheduling.CodeEmergencyStop {
		t.Fatalf("paused=%v code=%q err=%v", paused, code, err)
	}
}

// Two transactions reserving the next slot for the same account at the same time must get different slots: the
// per-account advisory lock serialises them and the second sees the first's committed target.
func TestConcurrentReservationGetsDistinctSlots(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := pubtest.New(t, pool)
	b := f.Brand(t, "SunnyBooks", "")
	acct := f.Account(t, b, "mock", "")
	now := time.Now().Add(time.Minute)
	posts := []pubtest.Post{
		f.Post(t, pubtest.PostSpec{Brand: b, Accounts: []store.SocialAccount{acct}}),
		f.Post(t, pubtest.PostSpec{Brand: b, Accounts: []store.SocialAccount{acct}}),
	}
	svc := scheduling.NewService()
	results := make([]time.Time, 2)
	errs := make([]error, 2)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range posts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
				q := store.New(tx)
				at, err := svc.ReserveNextSlot(ctx, q, target(posts[i], 0), now)
				if err != nil {
					return err
				}
				time.Sleep(50 * time.Millisecond) // widen the race window
				results[i] = at
				return q.ScheduleTarget(ctx, store.ScheduleTargetParams{ScheduledAt: &at, ID: posts[i].Targets[0].ID})
			})
		}()
	}
	close(start)
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	d := results[0].Sub(results[1])
	if d < 0 {
		d = -d
	}
	if d < 120*time.Minute {
		t.Fatalf("reservations %s and %s violate the 2h interval", results[0], results[1])
	}
}
