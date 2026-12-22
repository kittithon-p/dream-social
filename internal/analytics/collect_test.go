package analytics_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/analytics"
	"github.com/kittithon-p/dream-social/internal/publishing/pubtest"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/testutil/testdb"
)

// fakeSource answers from memory.
type fakeSource struct {
	likes int64
	none  bool // report likes as not available
	err   error
	only  string // err applies to this external post id only
	calls int
}

func (f *fakeSource) Post(_ context.Context, _ social.Credential, _ social.Account, p analytics.PostRef) (analytics.Metrics, error) {
	f.calls++
	if f.err != nil && (f.only == "" || f.only == p.ExternalID) {
		return analytics.Metrics{}, f.err
	}
	v := f.likes
	if f.none {
		return analytics.Metrics{Views: &v}, nil
	}
	return analytics.Metrics{Likes: &v}, nil
}

func (f *fakeSource) Account(context.Context, social.Credential, social.Account) (analytics.AccountMetrics, error) {
	return analytics.AccountMetrics{}, analytics.ErrNoMetrics
}

type fx struct {
	*pubtest.Fixture
	brand     store.Brand
	now       time.Time
	collector *analytics.Collector
	sources   map[string]*fakeSource
}

func newFx(t *testing.T) *fx {
	t.Helper()
	f := &fx{Fixture: pubtest.New(t, testdb.New(t)), now: time.Date(2026, 12, 10, 3, 0, 0, 0, time.UTC), sources: map[string]*fakeSource{}}
	f.brand = f.Brand(t, "ExampleBrand", "")
	sources := map[string]analytics.Source{}
	for _, p := range []string{social.Facebook, social.YouTube, social.X} {
		f.sources[p] = &fakeSource{likes: 5}
		sources[p] = f.sources[p]
	}
	f.collector = &analytics.Collector{Pool: f.Pool, Sources: sources, Now: func() time.Time { return f.now },
		Options: analytics.CollectorOptions{Enabled: true},
		Credentials: func(context.Context, uuid.UUID) (social.Credential, error) {
			return social.Credential{AccessToken: "t"}, nil
		}}
	return f
}

// published creates a post published age ago on the account and returns its target id.
func (f *fx) published(t *testing.T, a store.SocialAccount, age time.Duration) uuid.UUID {
	t.Helper()
	p := f.Post(t, pubtest.PostSpec{Brand: f.brand, Accounts: []store.SocialAccount{a}, TargetStatus: "APPROVED"})
	f.Exec(t, "UPDATE post_targets SET status = 'PUBLISHED', external_post_id = $2, published_at = $3 WHERE id = $1",
		p.Targets[0].ID, "ext-"+p.Targets[0].ID.String(), f.now.Add(-age))
	return p.Targets[0].ID
}

func (f *fx) run(t *testing.T) analytics.CollectReport {
	t.Helper()
	rep, err := f.collector.CollectDue(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func (f *fx) likes(t *testing.T, target uuid.UUID) (likes *int64, rows int) {
	t.Helper()
	if err := f.Pool.QueryRow(context.Background(), "SELECT max(likes), count(*) FROM analytics_snapshots WHERE post_target_id = $1", target).Scan(&likes, &rows); err != nil {
		t.Fatal(err)
	}
	return likes, rows
}

func TestCollectCadenceAndFailures(t *testing.T) {
	f := newFx(t)
	account := f.Account(t, f.brand, social.Facebook, "live")
	target := f.published(t, account, 2*time.Hour)
	fb := f.sources[social.Facebook]
	f.run(t)
	if likes, rows := f.likes(t, target); rows != 1 || *likes != 5 {
		t.Fatalf("rows = %d", rows)
	}
	// Not due again for six hours.
	f.now = f.now.Add(time.Hour)
	f.run(t)
	if fb.calls != 1 {
		t.Fatalf("calls = %d", fb.calls)
	}
	// Success then failure on the same day: the data stays and the next tick does not retry.
	f.now = f.now.Add(6 * time.Hour)
	fb.err = &social.Error{Kind: social.Retryable, Code: "boom", HTTPStatus: 502}
	f.run(t)
	f.now = f.now.Add(15 * time.Minute)
	f.run(t)
	if likes, _ := f.likes(t, target); fb.calls != 2 || likes == nil || *likes != 5 {
		t.Fatalf("calls = %d, likes = %v", fb.calls, likes)
	}
	// A value that stops being reported does not erase the one stored that day.
	f.now = f.now.Add(2 * time.Hour)
	fb.err, fb.none = nil, true
	f.run(t)
	if likes, _ := f.likes(t, target); likes == nil || *likes != 5 {
		t.Fatalf("likes erased: %v", likes)
	}
	// A post missing from several answers over more than two days is given up, but only while the account still answers
	// about other posts.
	f.now = f.now.Add(24 * time.Hour)
	fb.err, fb.only = analytics.ErrPostGone, "ext-"+target.String()
	start := f.now
	for range 4 * 24 * 7 {
		f.run(t)
		f.now = f.now.Add(15 * time.Minute)
	}
	if _, rows := f.likes(t, target); rows == 0 {
		t.Fatal("deleted without any other answer from the account")
	}
	f.published(t, account, 2*time.Hour)
	for range 4 * 24 * 7 {
		f.run(t)
		f.now = f.now.Add(15 * time.Minute)
		var done bool
		if err := f.Pool.QueryRow(context.Background(), "SELECT done FROM analytics_fetch_state WHERE subject_id = $1", target).Scan(&done); err != nil {
			t.Fatal(err)
		}
		if done {
			break
		}
	}
	var done bool
	if err := f.Pool.QueryRow(context.Background(), "SELECT done FROM analytics_fetch_state WHERE subject_id = $1", target).Scan(&done); err != nil {
		t.Fatal(err)
	}
	if _, rows := f.likes(t, target); !done || rows != 0 || f.now.Sub(start) < 48*time.Hour {
		t.Fatalf("done %v, rows %d after %v", done, rows, f.now.Sub(start))
	}
}

// A 404 for everything (retired API version, wrong server address) must never cost any history.
func TestNotFoundEverywhereDeletesNothing(t *testing.T) {
	f := newFx(t)
	account := f.Account(t, f.brand, social.Facebook, "live")
	a, b := f.published(t, account, 2*time.Hour), f.published(t, account, 3*time.Hour)
	f.run(t)
	f.sources[social.Facebook].err = &social.Error{Kind: social.Permanent, Code: "http_404", HTTPStatus: 404}
	for range 4 * 24 * 6 {
		f.now = f.now.Add(15 * time.Minute)
		f.run(t)
	}
	f.cleanup(t)
	for _, id := range []uuid.UUID{a, b} {
		if _, rows := f.likes(t, id); rows == 0 {
			t.Fatal("history deleted after 404s")
		}
	}
	f.collector.Options.RetentionDays = 3
	if _, err := f.collector.CleanupExpired(context.Background()); err == nil {
		t.Fatal("a tiny retention was accepted")
	}
}

func TestCollectNewPostNotListedYet(t *testing.T) {
	f := newFx(t)
	account := f.Account(t, f.brand, social.Facebook, "live")
	fresh := f.published(t, account, 10*time.Minute)
	fb := f.sources[social.Facebook]
	fb.err = analytics.ErrPostGone
	f.run(t)
	if fb.calls != 0 {
		t.Fatal("asked within the first hour")
	}
	f.now = f.now.Add(time.Hour)
	f.run(t)
	fb.err = nil
	f.now = f.now.Add(2 * time.Hour)
	f.run(t)
	if likes, _ := f.likes(t, fresh); likes == nil || fb.calls != 2 {
		t.Fatalf("an empty first answer ended collection: calls %d", fb.calls)
	}
}

func TestCollectNoStarvation(t *testing.T) {
	f := newFx(t)
	busy := f.Account(t, f.brand, social.Facebook, "live")
	yt := f.Account(t, f.brand, social.YouTube, "live")
	other := f.Account(t, f.brand, social.Facebook, "live")
	// Far more overdue rows than one batch, from a paused platform and from one busy account.
	for _, a := range []store.SocialAccount{busy, yt} {
		for range 250 {
			f.published(t, a, 20*24*time.Hour)
		}
	}
	quiet := f.published(t, other, 2*time.Hour)
	f.Exec(t, "INSERT INTO analytics_provider_pauses (provider, paused_until) VALUES ('youtube', $1)", f.now.Add(time.Hour))
	f.run(t)
	if likes, _ := f.likes(t, quiet); likes == nil {
		t.Fatal("the quiet account was starved")
	}
}

func TestCollectLimits(t *testing.T) {
	f := newFx(t)
	fbAccount := f.Account(t, f.brand, social.Facebook, "live")
	yt := f.Account(t, f.brand, social.YouTube, "live")
	f.published(t, f.Account(t, f.brand, social.X, "live"), time.Hour)
	f.published(t, fbAccount, time.Hour)
	f.published(t, yt, time.Hour)
	f.published(t, yt, 2*time.Hour)
	f.sources[social.YouTube].err = &social.Error{Kind: social.Permanent, Code: "quotaExceeded", HTTPStatus: 403, Message: "quota exceeded"}
	before := f.Account(t, f.brand, social.Facebook, "live")
	f.published(t, before, time.Hour)
	f.Exec(t, "UPDATE social_accounts SET status = 'rate_limited', rate_limited_until = $2 WHERE id = $1", before.ID, f.now.Add(time.Hour))

	f.run(t)
	if f.sources[social.YouTube].calls != 1 || f.sources[social.Facebook].calls != 1 || f.sources[social.X].calls != 0 {
		t.Fatalf("calls: youtube %d, facebook %d, x %d", f.sources[social.YouTube].calls, f.sources[social.Facebook].calls, f.sources[social.X].calls)
	}
	// Nothing publishing reads was touched.
	var status string
	if err := f.Pool.QueryRow(context.Background(), "SELECT status FROM social_accounts WHERE id = $1", yt.ID).Scan(&status); err != nil || status != "active" {
		t.Fatalf("status = %s, %v", status, err)
	}
	// The rate limit is over but no publish has cleared the status: the account is collected again. YouTube waits for its quota.
	f.now = f.now.Add(2 * time.Hour)
	f.run(t)
	if f.sources[social.Facebook].calls != 2 || f.sources[social.YouTube].calls != 1 {
		t.Fatalf("calls: facebook %d, youtube %d", f.sources[social.Facebook].calls, f.sources[social.YouTube].calls)
	}
	// Paid reads only when enabled, with their price recorded.
	f.collector.Options.PaidReads = true
	f.run(t)
	var cost int64
	if err := f.Pool.QueryRow(context.Background(), "SELECT cost_usd_micros FROM api_usage WHERE provider = 'x'").Scan(&cost); err != nil || cost != 5000 {
		t.Fatalf("x cost = %d, %v", cost, err)
	}
}

func TestCollectSwitches(t *testing.T) {
	f := newFx(t)
	f.published(t, f.Account(t, f.brand, social.Facebook, "live"), time.Hour)
	mock := f.published(t, f.Account(t, f.brand, social.Mock, "live"), time.Hour)
	f.collector.Options = analytics.CollectorOptions{}
	if rep := f.run(t); rep.Calls != 0 || f.sources[social.Facebook].calls != 0 {
		t.Fatalf("disabled collector made calls: %+v", rep)
	}
	f.collector.Options = analytics.CollectorOptions{Enabled: true}
	f.run(t)
	if _, rows := f.likes(t, mock); rows != 0 {
		t.Fatal("mock account collected without the simulated source")
	}
	f.collector.Options = analytics.CollectorOptions{SimulateMock: true}
	f.run(t)
	var simulated bool
	if err := f.Pool.QueryRow(context.Background(), "SELECT is_simulated FROM analytics_snapshots WHERE post_target_id = $1", mock).Scan(&simulated); err != nil || !simulated {
		t.Fatalf("simulated = %v, %v", simulated, err)
	}
}

func TestCollectExpiredTokenMakesNoCall(t *testing.T) {
	f := newFx(t)
	f.published(t, f.Account(t, f.brand, social.Facebook, "live"), time.Hour)
	f.collector.Credentials = func(context.Context, uuid.UUID) (social.Credential, error) {
		return social.Credential{}, analytics.ErrTokenExpired
	}
	rep := f.run(t)
	if rep.Calls != 0 || rep.Failed == 0 || f.sources[social.Facebook].calls != 0 {
		t.Fatalf("report = %+v", rep)
	}
}
