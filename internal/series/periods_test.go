package series_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/scheduling/httpapi"
	"github.com/kittithon-p/dream-social/internal/series"
	"github.com/kittithon-p/dream-social/internal/store"
)

var (
	automatic = map[string]any{"mode": "automatic"}
	manual    = map[string]any{"mode": "manual", "levels": 1, "require_different_approver": false}
)

// inDays is the date a number of days from now.
func inDays(n int) string { return time.Now().UTC().AddDate(0, 0, n).Format(time.DateOnly) }

// dates makes a series of the post at ten in the morning of each date, in the time zone of the brand.
func (e *env) dates(o apitest.Owner, post uuid.UUID, days ...string) series.DTO {
	e.T.Helper()
	at := make([]string, len(days))
	for i, d := range days {
		at[i] = d + " 10:00"
	}
	return apitest.Data[series.DTO](o.C.Do("POST", apitest.WS(o.WS, "/posts/"+post.String()+"/series"), map[string]any{"kind": "dates", "dates": at}).Expect(201))
}

// save saves the periods of the brand, or the rules of one account, and returns what the change newly covers.
func (e *env) save(o apitest.Owner, account *uuid.UUID, body map[string]any) httpapi.NewlyAffected {
	e.T.Helper()
	url := apitest.WS(o.WS, "/brands/"+o.BrandA.String()+"/posting-schedule")
	if account != nil {
		url += "/accounts/" + account.String()
		rules := map[string]any{"min_interval_minutes": 0, "daily_post_limit": 0, "reels_min_lead_minutes": 0, "duplicate_window_days": 0,
			"block_expired_content": true, "blackouts": []any{}, "holidays": []string{}}
		for k, v := range body {
			rules[k] = v
		}
		body = rules
	}
	got := apitest.Data[struct {
		NewlyAffected *httpapi.NewlyAffected `json:"newly_affected"`
	}](o.C.Do("PUT", url, body).Expect(200))
	if got.NewlyAffected == nil {
		return httpapi.NewlyAffected{PostCount: -1}
	}
	return *got.NewlyAffected
}

func holidays(days ...string) map[string]any { return map[string]any{"holidays": days} }

// mornings is a blackout period of every day around the time the series go out.
var mornings = map[string]any{"blackouts": []map[string]any{{"weekday": []int{}, "from": "09:00", "to": "11:00"}}}

func (e *env) accountOf(post uuid.UUID) (id uuid.UUID) {
	e.T.Helper()
	if err := e.Pool.QueryRow(context.Background(), "SELECT social_account_id FROM post_targets WHERE post_id = $1 LIMIT 1", post).Scan(&id); err != nil {
		e.T.Fatal(err)
	}
	return id
}

func (e *env) tick(daysAhead int) {
	e.T.Helper()
	e.svc.Now = func() time.Time { return time.Now().AddDate(0, 0, daysAhead) }
	if err := e.svc.Tick(context.Background()); err != nil {
		e.T.Fatal(err)
	}
}

// entries are the times of a series as the API tells them.
func (e *env) entries(o apitest.Owner, s series.DTO) []series.Entry {
	e.T.Helper()
	return apitest.Data[series.DTO](o.C.Do("GET", apitest.WS(o.WS, "/series/"+s.ID.String()), nil).Expect(200)).Occurrences
}

// goesOut checks that the time has a copy that is scheduled for exactly that time.
func (e *env) goesOut(entry series.Entry) {
	e.T.Helper()
	if entry.State != "scheduled" || entry.PostID == nil {
		e.T.Fatalf("%s is %s (%s), want scheduled", entry.Local, entry.State, entry.ReasonCode)
	}
	if n := e.count("SELECT count(*) FROM post_targets WHERE post_id = $1 AND status = 'SCHEDULED' AND scheduled_at = $2", *entry.PostID, entry.At); n == 0 {
		e.T.Fatalf("%s: the copy is not scheduled for its time", entry.Local)
	}
}

func skipped(t *testing.T, entry series.Entry, reason string) {
	t.Helper()
	if entry.State != "skipped" || entry.ReasonCode != reason {
		t.Fatalf("%s is %s (%s), want skipped (%s)", entry.Local, entry.State, entry.ReasonCode, reason)
	}
}

// A period set over a repeating post that is already planned does not take a time away: the copy that is made later
// goes out, like the one that exists. Only what is planned after the period is held to it.
func TestAPeriodSetAfterASeriesWasPlannedKeepsItsTimes(t *testing.T) {
	near, far := inDays(3), inDays(40)
	for name, c := range map[string]struct {
		body   map[string]any
		ofOne  bool
		reason string
	}{
		"holiday of the brand":   {body: holidays(near, far), reason: "holiday"},
		"blackout of the brand":  {body: mornings, reason: "blackout"},
		"holiday of the account": {body: holidays(near, far), ofOne: true, reason: "holiday"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			o := e.NewOwner("owner@example.com", automatic)
			post := e.source(o)
			s := e.dates(o, post, near, far)
			var account *uuid.UUID
			if c.ofOne {
				id := e.accountOf(post)
				account = &id
			}

			told := e.save(o, account, c.body)
			if told.Count != 2 || len(told.Posts) != 2 {
				t.Fatalf("newly covered %+v", told)
			}
			// The copy that exists, then the time whose copy is still to be made, shown with the post it repeats.
			if made := e.entries(o, s)[0].PostID; made == nil || told.Posts[0].PostID != *made || told.Posts[1].PostID != post ||
				told.Posts[1].Title != "Weekly tip" || !told.Posts[1].ScheduledAt.After(told.Posts[0].ScheduledAt) {
				t.Fatalf("newly covered %+v", told.Posts)
			}
			// Only the second is a planned time of the series: its post is the source, which cannot move that one time.
			if told.Posts[0].SeriesID != nil || told.Posts[0].State != "" || told.Posts[1].SeriesID == nil || *told.Posts[1].SeriesID != s.ID || told.Posts[1].State != "" {
				t.Fatalf("marks %+v", told.Posts)
			}
			// Saving the same again adds nothing; removing and setting the period again does no harm.
			if again := e.save(o, account, c.body); again.Count != 0 || len(again.Posts) != 0 {
				t.Fatalf("saved again %+v", again)
			}
			if removed := e.save(o, account, map[string]any{}); removed.Count != 0 {
				t.Fatalf("removed %+v", removed)
			}
			if back := e.save(o, account, c.body); back.Count != 2 {
				t.Fatalf("set again %+v", back)
			}

			e.tick(20)
			got := e.entries(o, s)
			e.goesOut(got[0])
			e.goesOut(got[1])

			// A series that is planned while the period is in force does not use it.
			later := apitest.Data[struct {
				Post posts.PostDTO `json:"post"`
			}](o.C.Do("POST", apitest.WS(o.WS, "/posts"), map[string]any{"brand_id": o.BrandA, "title": "Later", "caption": "Planned afterwards",
				"targets": []map[string]any{{"social_account_id": e.accountOf(post), "content_format": "feed"}}}).Expect(201)).Post.ID
			e.svc.Now = time.Now
			ls := e.dates(o, later, near, far)
			e.tick(20)
			for _, entry := range e.entries(o, ls) {
				skipped(t, entry, c.reason)
			}
		})
	}
}

// A copy that waits for its approval when the period is set does not lose its time, and neither does one made later.
func TestAPeriodDoesNotTakeTheTimeFromACopyThatWaitsForApproval(t *testing.T) {
	e := newEnv(t)
	o := e.NewOwner("owner@example.com", manual)
	s := e.dates(o, e.source(o), inDays(3), inDays(40))
	approve := func(i int) {
		t.Helper()
		entry := e.entries(o, s)[i]
		if entry.State != "waiting" || entry.PostID == nil {
			t.Fatalf("%s is %s (%s), want waiting", entry.Local, entry.State, entry.ReasonCode)
		}
		o.C.Do("POST", apitest.WS(o.WS, "/posts/"+entry.PostID.String()+"/approve"), map[string]any{}).Expect(200)
	}
	told := e.save(o, nil, holidays(inDays(3), inDays(40)))
	if told.Count != 2 || len(told.Posts) != 2 || told.Posts[0].PostID != *e.entries(o, s)[0].PostID {
		t.Fatalf("newly covered %+v", told)
	}
	// The copy that waits says so; the time that has no copy yet is a planned time of the series.
	if told.Posts[0].State != "awaiting_approval" || told.Posts[0].SeriesID != nil || told.Posts[1].State != "" || told.Posts[1].SeriesID == nil {
		t.Fatalf("marks %+v", told.Posts)
	}
	approve(0)
	e.tick(0)
	e.goesOut(e.entries(o, s)[0])
	e.tick(20)
	approve(1)
	e.tick(20)
	e.goesOut(e.entries(o, s)[1])
}

// A time that a period already covered when the series was made is not freed by another period.
func TestATimeThatAPeriodAlreadyCoveredStaysSkipped(t *testing.T) {
	e := newEnv(t)
	o := e.NewOwner("owner@example.com", automatic)
	post := e.source(o)
	second, err := e.Q().CreateSocialAccount(context.Background(), store.CreateSocialAccountParams{WorkspaceID: o.WS, BrandID: o.BrandA, Provider: "mock",
		ExternalAccountID: "mock-2", DisplayName: "Second", PublishMode: "validate_only", CapabilityFlags: []byte("{}")})
	if err != nil {
		t.Fatal(err)
	}
	o.C.Do("PATCH", apitest.WS(o.WS, "/posts/"+post.String()), map[string]any{"targets": []map[string]any{
		{"social_account_id": e.accountOf(post), "content_format": "feed"}, {"social_account_id": second.ID, "content_format": "feed"}}}).Expect(200)
	// Both dates are a holiday of one of the two accounts before anything is planned.
	e.save(o, &second.ID, holidays(inDays(3), inDays(40)))
	s := e.dates(o, post, inDays(3), inDays(40))

	if told := e.save(o, nil, holidays(inDays(3), inDays(40))); told.Count != 0 || len(told.Posts) != 0 {
		t.Fatalf("newly covered %+v", told)
	}
	e.tick(20)
	for _, entry := range e.entries(o, s) {
		skipped(t, entry, "holiday")
	}
}

// The period is the only rule a time that was planned before is spared.
func TestATimeKeptThroughAPeriodStillMeetsTheOtherRules(t *testing.T) {
	e := newEnv(t)
	o := e.NewOwner("owner@example.com", automatic)
	post := e.source(o)
	account := e.accountOf(post)
	s := e.dates(o, post, inDays(40))
	// Another post takes the one place of that day.
	other := apitest.Data[struct {
		Post posts.PostDTO `json:"post"`
	}](o.C.Do("POST", apitest.WS(o.WS, "/posts"), map[string]any{"brand_id": o.BrandA, "title": "Sale", "caption": "One day only",
		"targets": []map[string]any{{"social_account_id": account, "content_format": "feed"}}}).Expect(201)).Post.ID
	o.C.Do("POST", apitest.WS(o.WS, "/posts/"+other.String()+"/schedule"), map[string]any{"mode": "at", "local_date": inDays(40), "local_time": "15:00", "version_id": e.version(other)}).Expect(200)

	e.save(o, nil, holidays(inDays(40)))
	e.save(o, &account, map[string]any{"daily_post_limit": 1})
	e.tick(20)
	skipped(t, e.entries(o, s)[0], "daily_limit")
}

// The planned times of a paused series are listed as paused: they are spared the period too, for when it continues.
func TestAPeriodOverAPausedSeries(t *testing.T) {
	e := newEnv(t)
	o := e.NewOwner("owner@example.com", automatic)
	s := e.dates(o, e.source(o), inDays(3), inDays(40))
	o.C.Do("POST", apitest.WS(o.WS, "/series/"+s.ID.String()+"/pause"), map[string]any{}).Expect(200)

	told := e.save(o, nil, holidays(inDays(3), inDays(40)))
	// The copy that exists is scheduled whatever the series does; the time without a copy is not made while it is paused.
	if told.Count != 2 || len(told.Posts) != 2 || told.Posts[0].State != "" || told.Posts[1].State != "paused" || told.Posts[1].SeriesID == nil {
		t.Fatalf("newly covered %+v", told)
	}
	o.C.Do("POST", apitest.WS(o.WS, "/series/"+s.ID.String()+"/resume"), map[string]any{}).Expect(200)
	e.tick(20)
	e.goesOut(e.entries(o, s)[1])
}

// A series that is being created while a period is saved is not missed: the save waits for it, and its times, which were
// planned without the period, keep it.
func TestSavingAPeriodWaitsForASeriesBeingCreated(t *testing.T) {
	e := newEnv(t)
	o := e.NewOwner("owner@example.com", automatic)
	post := e.source(o)
	ctx := context.Background()
	tx, err := e.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// What creating a series does, stopped before it commits.
	q := store.New(tx)
	if err := q.LockSeriesCreation(ctx, o.BrandA.String()); err != nil {
		t.Fatal(err)
	}
	var owner uuid.UUID
	if err := tx.QueryRow(ctx, "SELECT user_id FROM workspace_members WHERE workspace_id = $1 LIMIT 1", o.WS).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	ser, err := q.CreateSeries(ctx, store.CreateSeriesParams{WorkspaceID: o.WS, BrandID: o.BrandA, SourcePostID: post, SourceVersionID: e.version(post),
		Timezone: "UTC", Rule: []byte("{}"), CreatedBy: owner})
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC().AddDate(0, 0, 40)
	if err := q.CreateOccurrence(ctx, store.CreateOccurrenceParams{SeriesID: ser.ID, WorkspaceID: o.WS, LocalAt: at.Format("2006-01-02 15:04"), DueAt: at}); err != nil {
		t.Fatal(err)
	}

	saved := make(chan apitest.Resp, 1)
	go func() {
		saved <- o.C.Do("PUT", apitest.WS(o.WS, "/brands/"+o.BrandA.String()+"/posting-schedule"),
			map[string]any{"blackouts": []map[string]any{{"weekday": []int{}, "from": "00:00", "to": "00:00"}}})
	}()
	deadline := time.After(10 * time.Second)
	for e.count("SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND NOT granted AND database = (SELECT oid FROM pg_database WHERE datname = current_database())") == 0 {
		select {
		case <-saved:
			t.Fatal("the period was saved while a series was being created")
		case <-deadline:
			t.Fatal("the save neither waits nor ends")
		case <-time.After(10 * time.Millisecond):
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	got := apitest.Data[struct {
		NewlyAffected *httpapi.NewlyAffected `json:"newly_affected"`
	}]((<-saved).Expect(200))
	if got.NewlyAffected == nil || got.NewlyAffected.Count != 1 {
		t.Fatalf("newly covered %+v", got.NewlyAffected)
	}
	if e.count("SELECT count(*) FROM post_occurrences WHERE series_id = $1 AND ignore_periods", ser.ID) != 1 {
		t.Fatal("the time of the new series was not kept")
	}
}

// Each planned time counts once, on however many accounts it goes out: the notice calls them posts.
func TestPlannedTimesOnTwoAccountsAreCountedOncePerTime(t *testing.T) {
	e := newEnv(t)
	o := e.NewOwner("owner@example.com", automatic)
	post := e.source(o)
	e.dates(o, post, inDays(40), inDays(41))
	second, err := e.Q().CreateSocialAccount(context.Background(), store.CreateSocialAccountParams{WorkspaceID: o.WS, BrandID: o.BrandA, Provider: "mock",
		ExternalAccountID: "mock-2", DisplayName: "Mock", PublishMode: "validate_only", CapabilityFlags: []byte("{}")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Pool.Exec(context.Background(), `INSERT INTO post_targets (workspace_id, brand_id, post_id, post_version_id, social_account_id, provider, content_format, status)
		SELECT workspace_id, brand_id, post_id, post_version_id, $1, provider, content_format, status FROM post_targets WHERE post_id = $2`, second.ID, post); err != nil {
		t.Fatal(err)
	}
	if told := e.save(o, nil, holidays(inDays(40), inDays(41))); told.Count != 4 || told.PostCount != 2 || len(told.Posts) != 4 {
		t.Fatalf("newly covered %+v", told)
	}
}
