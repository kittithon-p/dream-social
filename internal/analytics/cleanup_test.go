package analytics_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/analytics"
	"github.com/kittithon-p/dream-social/internal/social"
)

func (f *fx) cleanup(t *testing.T) {
	t.Helper()
	if _, err := f.collector.CleanupExpired(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// fetched stores a snapshot dated and fetched days before the fixture's now.
func (f *fx) fetched(t *testing.T, target uuid.UUID, daysAgo int) {
	t.Helper()
	at := f.now.AddDate(0, 0, -daysAgo)
	f.Exec(t, `INSERT INTO analytics_snapshots (workspace_id, brand_id, post_target_id, social_account_id, metric_date, likes, fetched_at)
		SELECT workspace_id, brand_id, id, social_account_id, $2::date, 1, $3 FROM post_targets WHERE id = $1`, target, at.Format(time.DateOnly), at)
}

func (f *fx) kept(t *testing.T, target uuid.UUID) int {
	t.Helper()
	_, rows := f.likes(t, target)
	return rows
}

func TestCleanupRetention(t *testing.T) {
	f := newFx(t)
	post := func(provider string, ages ...int) uuid.UUID {
		id := f.published(t, f.Account(t, f.brand, provider, "live"), 800*24*time.Hour)
		for _, age := range ages {
			f.fetched(t, id, age)
		}
		return id
	}
	fb := post(social.Facebook, 10, 200, 740)
	li := post(social.LinkedIn, 10, 179, 181)
	ytOK := post(social.YouTube, 29, 300)    // verified 29 days ago: history stays
	ytStale := post(social.YouTube, 31, 300) // not verified: everything goes
	pin := post(social.Pinterest, 1)
	gone := post(social.Facebook, 1)
	f.Exec(t, `INSERT INTO analytics_fetch_state (subject_type, subject_id, social_account_id, last_attempt_at, next_attempt_at, done, last_error_code)
		SELECT 'post', id, social_account_id, now(), now(), true, 'post_gone' FROM post_targets WHERE id = $1`, gone)
	disconnected := post(social.Facebook, 1)
	recent := post(social.Facebook, 1)
	for target, ago := range map[uuid.UUID]time.Duration{disconnected: 7 * 24 * time.Hour, recent: 24 * time.Hour} {
		f.Exec(t, "UPDATE social_accounts SET deleted_at = $2 WHERE id = (SELECT social_account_id FROM post_targets WHERE id = $1)", target, f.now.Add(-ago))
	}
	f.cleanup(t)
	for name, want := range map[string]struct {
		id   uuid.UUID
		rows int
	}{"facebook 24 months": {fb, 2}, "linkedin 180 days": {li, 2}, "youtube verified": {ytOK, 2}, "youtube unverified": {ytStale, 0},
		"pinterest": {pin, 0}, "gone": {gone, 0}, "disconnected": {disconnected, 0}, "just disconnected": {recent, 1}} {
		if got := f.kept(t, want.id); got != want.rows {
			t.Errorf("%s: %d rows, want %d", name, got, want.rows)
		}
	}
	// A shorter setting applies to everyone; Pinterest is kept when the operator opted in.
	pin = post(social.Pinterest, 1)
	f.collector.Options.RetentionDays, f.collector.Options.CollectPinterest = 30, true
	f.cleanup(t)
	if f.kept(t, fb) != 1 || f.kept(t, li) != 1 || f.kept(t, pin) != 1 {
		t.Errorf("rows = %d %d %d", f.kept(t, fb), f.kept(t, li), f.kept(t, pin))
	}
}

func TestYouTubeIsVerifiedAgain(t *testing.T) {
	f := newFx(t)
	id := f.published(t, f.Account(t, f.brand, social.YouTube, "live"), 90*24*time.Hour)
	f.fetched(t, id, 26)
	yt := f.sources[social.YouTube]
	f.run(t)
	f.now = f.now.Add(15 * time.Minute)
	f.run(t)
	if yt.calls != 1 || f.kept(t, id) != 2 {
		t.Fatalf("calls %d, rows %d", yt.calls, f.kept(t, id))
	}
	f.now = f.now.AddDate(0, 0, 10)
	f.cleanup(t)
	if f.kept(t, id) != 2 {
		t.Fatal("verified history was deleted")
	}
	// The video disappears: it can no longer be verified, so its numbers go within 30 days.
	yt.err = analytics.ErrPostGone
	f.now = f.now.AddDate(0, 0, 16)
	for range 4 * 24 * 5 {
		f.run(t)
		f.now = f.now.Add(15 * time.Minute)
	}
	f.now = f.now.AddDate(0, 0, 10)
	f.cleanup(t)
	if n := f.kept(t, id); n != 0 {
		t.Fatalf("%d rows of a deleted video kept", n)
	}
}

func TestPinterestNeedsOptIn(t *testing.T) {
	f := newFx(t)
	pin := &fakeSource{likes: 1}
	f.collector.Sources[social.Pinterest] = pin
	f.published(t, f.Account(t, f.brand, social.Pinterest, "live"), 2*time.Hour)
	f.run(t)
	if pin.calls != 0 {
		t.Fatal("collected without opting in")
	}
	f.collector.Options.CollectPinterest = true
	f.run(t)
	if pin.calls != 1 {
		t.Fatalf("calls = %d", pin.calls)
	}
}

func TestYouTubeStaysOutOfDerivedNumbers(t *testing.T) {
	f := newFx(t)
	yt := f.on(t, f.Account(t, f.brand, social.YouTube, "live"), "2026-11-28T03:00:00Z")
	fb := f.on(t, f.Account(t, f.brand, social.Facebook, "live"), "2026-12-03T03:00:00Z")
	f.snapshot(t, yt, "2026-11-30", 100, nil)
	f.snapshot(t, yt, "2026-12-05", 130, nil)
	f.snapshot(t, fb, "2026-12-04", 6, nil)
	reports := &analytics.Reports{Pool: f.Pool, Now: func() time.Time { return f.now }}
	filter := analytics.Filter{WorkspaceID: f.WorkspaceID, From: date("2026-12-01"), To: date("2026-12-09")}
	ctx := context.Background()

	sum, err := reports.Overview(ctx, filter)
	if err != nil || sum.Posts != 1 || show(sum.Metrics["likes"]) != 6 {
		t.Fatalf("overview: %d posts, %d likes, %v", sum.Posts, show(sum.Metrics["likes"]), err)
	}
	groups, err := reports.Compare(ctx, filter, "platform")
	if err != nil || len(groups) != 1 {
		t.Fatalf("groups = %v, %v", groups, err)
	}
	top, err := reports.Top(ctx, filter, "likes", 10)
	if err != nil || len(top) != 1 || top[0].TargetID != fb {
		t.Fatalf("top = %d, %v", len(top), err)
	}
	// The post list shows YouTube's own count to date, with nothing computed from it.
	posts, err := reports.Posts(ctx, filter)
	if err != nil || len(posts) != 2 {
		t.Fatal(err)
	}
	for _, p := range posts {
		if p.TargetID == yt && (!p.ToDate || show(p.Metrics["likes"]) != 130 || p.Metrics["engagements"] != nil) {
			t.Fatalf("youtube = %+v", p)
		}
	}
	reports.YouTubeApproved = true
	if sum, err = reports.Overview(ctx, filter); err != nil || show(sum.Metrics["likes"]) != 36 || show(sum.Metrics["engagements"]) != 36 {
		t.Fatalf("approved: %d likes, %v", show(sum.Metrics["likes"]), err)
	}
}
