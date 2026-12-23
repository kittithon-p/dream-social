package series_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/series"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/mock"
	"github.com/kittithon-p/dream-social/internal/store"
)

type env struct {
	*apitest.Env
	svc *series.Service
}

func newEnv(t *testing.T) *env {
	e := &env{}
	e.Env = apitest.New(t, func(a *apitest.Env, m apitest.Mounts) {
		reg, err := social.NewRegistry(true, mock.New())
		if err != nil {
			t.Fatal(err)
		}
		n := notify.New(a.Pool, a.Keys, "http://app.test", true)
		eng := publishing.New(publishing.Deps{Pool: a.Pool, Registry: reg, Credentials: publishing.KeyringCredentials{Keys: a.Keys}, Notifier: n}, publishing.Options{})
		ap := approval.New(a.Pool, n, posts.FromPublishing(eng))
		ps := posts.New(a.Pool, ap, posts.FromPublishing(eng), nil)
		e.svc = series.New(a.Pool, ap, posts.FromPublishing(eng), n)
		ps.Routes(m.WS)
		ap.Routes(m.WS)
		e.svc.Routes(m.WS)
	})
	return e
}

func (e *env) count(query string, args ...any) (n int) {
	e.T.Helper()
	if err := e.Pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		e.T.Fatal(err)
	}
	return n
}

func (e *env) source(o apitest.Owner) uuid.UUID {
	e.T.Helper()
	a, err := e.Q().CreateSocialAccount(context.Background(), store.CreateSocialAccountParams{WorkspaceID: o.WS, BrandID: o.BrandA, Provider: "mock",
		ExternalAccountID: "mock-1", DisplayName: "Mock", PublishMode: "validate_only", CapabilityFlags: []byte("{}")})
	if err != nil {
		e.T.Fatal(err)
	}
	out := apitest.Data[struct {
		Post posts.PostDTO `json:"post"`
	}](o.C.Do("POST", apitest.WS(o.WS, "/posts"), map[string]any{"brand_id": o.BrandA, "title": "Weekly tip", "caption": "A tip",
		"targets": []map[string]any{{"social_account_id": a.ID, "content_format": "feed"}}}).Expect(201))
	return out.Post.ID
}

func monday(weeks int) string {
	d := time.Now().UTC().AddDate(0, 0, 1)
	for d.Weekday() != time.Monday {
		d = d.AddDate(0, 0, 1)
	}
	return d.AddDate(0, 0, 7*weeks).Format(time.DateOnly)
}

func TestWeeklySeriesIsCreatedAheadAndNeverTwice(t *testing.T) {
	e := newEnv(t)
	o := e.NewOwner("owner@example.com", map[string]any{"mode": "automatic"})
	post := e.source(o)
	base := apitest.WS(o.WS, "/posts/"+post.String()+"/series")
	rule := map[string]any{"kind": "weekly", "start": monday(0), "time": "09:00", "count": 8}

	preview := apitest.Data[series.Preview](o.C.Do("POST", base+"/preview", rule).Expect(200))
	if preview.Count != 8 || len(preview.First) != 5 {
		t.Fatalf("%+v", preview)
	}
	got := apitest.Data[series.DTO](o.C.Do("POST", base, rule).Expect(201))
	// Only the next four weeks are created; the rest stays planned.
	made := got.Counts["scheduled"]
	if made < 3 || made > 4 || got.Counts["planned"] != 8-made {
		t.Fatalf("%+v", got.Counts)
	}
	for range 2 {
		if err := e.svc.Tick(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if n := e.count("SELECT count(*) FROM posts WHERE source = 'recurring'"); n != made {
		t.Fatalf("%d posts, want %d", n, made)
	}
	// Each is a post of its own with its own approval.
	if n := e.count("SELECT count(DISTINCT post_id) FROM approval_requests WHERE status = 'approved'"); n != made {
		t.Fatalf("approvals %d", n)
	}
	// Stopping can take back what has not gone out.
	got = apitest.Data[series.DTO](o.C.Do("POST", apitest.WS(o.WS, "/series/"+got.ID.String()+"/stop"), map[string]any{"cancel_posts": true}).Expect(200))
	if got.State != "stopped" || got.Counts["cancelled"] != 8 {
		t.Fatalf("%s %+v", got.State, got.Counts)
	}
	if n := e.count("SELECT count(*) FROM post_targets t JOIN posts p ON p.id = t.post_id WHERE p.source = 'recurring' AND t.status = 'SCHEDULED'"); n != 0 {
		t.Fatalf("%d still scheduled", n)
	}
}

func TestSeriesWaitsForApprovalAndKeepsOthersWhenOneTimeIsRefused(t *testing.T) {
	e := newEnv(t)
	o := e.NewOwner("owner@example.com", map[string]any{"mode": "manual", "levels": 1, "require_different_approver": false})
	post := e.source(o)
	base := apitest.WS(o.WS, "/posts/"+post.String()+"/series")
	d := func(days int) string { return time.Now().UTC().AddDate(0, 0, days).Format(time.DateOnly) }
	// The second date is a holiday of the brand: that one is refused, the others are made.
	e.Pool.Exec(context.Background(), "UPDATE posting_rules SET holidays = ARRAY[$1::date], timezone = 'UTC' WHERE brand_id = $2", d(5), o.BrandA) //nolint:errcheck
	e.Pool.Exec(context.Background(), "UPDATE brands SET timezone = 'UTC' WHERE id = $1", o.BrandA)                                                //nolint:errcheck
	got := apitest.Data[series.DTO](o.C.Do("POST", base, map[string]any{"kind": "dates", "dates": []string{d(3) + " 10:00", d(5) + " 10:00", d(7) + " 10:00"}}).Expect(201))
	if e.count("SELECT count(*) FROM posting_rules WHERE brand_id = $1", o.BrandA) == 1 && (got.Counts["skipped"] != 1 || got.Counts["waiting"] != 2) {
		t.Fatalf("%+v %+v", got.Counts, got.Occurrences)
	}
	waiting := e.count("SELECT count(*) FROM post_occurrences WHERE state = 'waiting'")
	// Approve the first one: it gets scheduled. The second passes its time without approval: missed, never published late.
	var first, second uuid.UUID
	rows, err := e.Pool.Query(context.Background(), "SELECT post_id FROM post_occurrences WHERE state = 'waiting' ORDER BY due_at")
	if err != nil || waiting < 2 {
		t.Logf("waiting %d err %v counts %+v %+v", waiting, err, got.Counts, got.Occurrences)
		t.FailNow()
	}
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	first, second = ids[0], ids[1]
	o.C.Do("POST", apitest.WS(o.WS, "/posts/"+first.String()+"/approve"), map[string]any{}).Expect(200)
	e.Pool.Exec(context.Background(), "UPDATE post_occurrences SET due_at = now() - interval '1 minute' WHERE post_id = $1", second) //nolint:errcheck
	for range 2 {
		if err := e.svc.Tick(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if n := e.count("SELECT count(*) FROM post_targets WHERE post_id = $1 AND status = 'SCHEDULED'", first); n != 1 {
		t.Fatal("the approved one is not scheduled")
	}
	if e.count("SELECT count(*) FROM post_occurrences WHERE post_id = $1 AND state = 'missed'", second) != 1 ||
		e.count("SELECT count(*) FROM notifications WHERE data->>'code' = 'series_missed'") != 1 {
		t.Fatal("missed time not recorded and told once")
	}
}

// The path used in production: the scheduler makes the posts as they come up. Changing what a series says makes the
// caller answer for it, and a post that was approved but cannot be scheduled is told to the managers.
func TestTickCreatesAndUpdateContentTakesResponsibility(t *testing.T) {
	e := newEnv(t)
	o := e.NewOwner("owner@example.com", map[string]any{"mode": "manual", "levels": 1, "require_different_approver": true})
	post := e.source(o)
	far := time.Now().UTC().AddDate(0, 0, 40).Format(time.DateOnly)
	got := apitest.Data[series.DTO](o.C.Do("POST", apitest.WS(o.WS, "/posts/"+post.String()+"/series"), map[string]any{"kind": "dates", "dates": []string{far + " 10:00"}}).Expect(201))
	if got.Counts["planned"] != 1 {
		t.Fatalf("%+v", got.Counts)
	}
	other := e.User("other@example.com", "Other")
	e.Member(o.WS, other, "admin", nil)
	b := e.As(other)
	b.Do("POST", apitest.WS(o.WS, "/series/"+got.ID.String()+"/update-content"), nil).Expect(200)
	e.svc.Now = func() time.Time { return time.Now().Add(20 * 24 * time.Hour) }
	if err := e.svc.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	var made uuid.UUID
	if err := e.Pool.QueryRow(context.Background(), "SELECT post_id FROM post_occurrences WHERE state = 'waiting'").Scan(&made); err != nil {
		t.Fatal(err)
	}
	// B changed the content, so B may not approve it.
	b.Do("POST", apitest.WS(o.WS, "/posts/"+made.String()+"/approve"), map[string]any{}).Expect(403)
	o.C.Do("POST", apitest.WS(o.WS, "/posts/"+made.String()+"/approve"), map[string]any{}).Expect(200)
	// The brand meanwhile takes the day off: the approved post is not scheduled, and someone is told.
	e.Pool.Exec(context.Background(), "INSERT INTO posting_rules (workspace_id, brand_id, timezone, holidays) VALUES ($1, $2, 'UTC', ARRAY[$3::date]) ON CONFLICT (brand_id, social_account_id) DO UPDATE SET holidays = EXCLUDED.holidays, timezone = 'UTC'", o.WS, o.BrandA, far) //nolint:errcheck
	for range 2 {
		if err := e.svc.Tick(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if e.count("SELECT count(*) FROM post_occurrences WHERE state = 'skipped'") != 1 || e.count("SELECT count(*) FROM notifications WHERE data->>'code' = 'series_missed' AND user_id = $1", o.UserID) != 1 {
		t.Fatal("skipped time not told once")
	}
}

// An AI client that changes what a series says makes it an AI series: under an automatic policy that does not let AI
// approve itself, the next copy waits for a person.
func TestAnAIClientCannotSlipTextPastApprovalThroughASeries(t *testing.T) {
	e := newEnv(t)
	o := e.NewOwner("owner@example.com", map[string]any{"mode": "automatic", "allow_ai_self_approval": false})
	post := e.source(o)
	far := time.Now().UTC().AddDate(0, 0, 40).Format(time.DateOnly)
	got := apitest.Data[series.DTO](o.C.Do("POST", apitest.WS(o.WS, "/posts/"+post.String()+"/series"), map[string]any{"kind": "dates", "dates": []string{far + " 10:00"}}).Expect(201))
	ai := e.AsKey(o.WS, o.UserID, []string{"posts.read", "posts.draft", "posts.schedule"}, true)
	ai.Do("POST", apitest.WS(o.WS, "/series/"+got.ID.String()+"/update-content"), nil).Expect(200)
	e.svc.Now = func() time.Time { return time.Now().Add(20 * 24 * time.Hour) }
	if err := e.svc.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if e.count("SELECT count(*) FROM post_occurrences WHERE state = 'waiting'") != 1 {
		t.Fatal("the AI's content was approved by itself")
	}
}

// A waiting copy that a person deleted is cancelled, not reported as missed.
func TestADeletedWaitingCopyIsCancelled(t *testing.T) {
	e := newEnv(t)
	o := e.NewOwner("owner@example.com", map[string]any{"mode": "manual", "levels": 1})
	post := e.source(o)
	d := time.Now().UTC().AddDate(0, 0, 3).Format(time.DateOnly)
	apitest.Data[series.DTO](o.C.Do("POST", apitest.WS(o.WS, "/posts/"+post.String()+"/series"), map[string]any{"kind": "dates", "dates": []string{d + " 10:00"}}).Expect(201))
	e.Pool.Exec(context.Background(), "UPDATE posts SET deleted_at = now() WHERE source = 'recurring'") //nolint:errcheck
	if err := e.svc.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if e.count("SELECT count(*) FROM post_occurrences WHERE state = 'cancelled' AND reason_code = 'post_removed'") != 1 {
		t.Fatal("not cancelled")
	}
}

func TestAnArchivedBrandGetsNoPostFromASeries(t *testing.T) {
	e := newEnv(t)
	o := e.NewOwner("owner@example.com", map[string]any{"mode": "automatic"})
	post := e.source(o)
	far := time.Now().UTC().AddDate(0, 0, 40).Format(time.DateOnly)
	base := apitest.WS(o.WS, "/posts/"+post.String()+"/series")
	rule := map[string]any{"kind": "dates", "dates": []string{far + " 10:00"}}
	apitest.Data[series.DTO](o.C.Do("POST", base, rule).Expect(201))
	if _, err := e.Pool.Exec(context.Background(), "UPDATE brands SET status = 'archived' WHERE id = $1", o.BrandA); err != nil {
		t.Fatal(err)
	}
	o.C.Do("POST", base, rule).ExpectErr(409, "brand_inactive")
	e.svc.Now = func() time.Time { return time.Now().Add(20 * 24 * time.Hour) }
	if err := e.svc.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if e.count("SELECT count(*) FROM posts WHERE source = 'recurring'") != 0 || e.count("SELECT count(*) FROM post_occurrences WHERE state = 'planned'") != 1 {
		t.Fatal("the archived brand got a post, or lost its planned time")
	}
}

// A copy a person published by hand is not reported as "not approved in time", however the publishing went.
func TestACopyPublishedByHandIsNotMissed(t *testing.T) {
	for _, status := range []string{"PROCESSING", "PARTIALLY_PUBLISHED", "FAILED", "PAUSED"} {
		t.Run(status, func(t *testing.T) {
			e := newEnv(t)
			o := e.NewOwner("owner@example.com", map[string]any{"mode": "manual", "levels": 1})
			post := e.source(o)
			d := time.Now().UTC().AddDate(0, 0, 3).Format(time.DateOnly)
			apitest.Data[series.DTO](o.C.Do("POST", apitest.WS(o.WS, "/posts/"+post.String()+"/series"), map[string]any{"kind": "dates", "dates": []string{d + " 10:00"}}).Expect(201))
			if _, err := e.Pool.Exec(context.Background(), "UPDATE posts SET status = $1 WHERE source = 'recurring'", status); err != nil {
				t.Fatal(err)
			}
			e.svc.Now = func() time.Time { return time.Now().AddDate(0, 0, 5) }
			if err := e.svc.Tick(context.Background()); err != nil {
				t.Fatal(err)
			}
			if e.count("SELECT count(*) FROM post_occurrences WHERE state = 'scheduled'") != 1 {
				t.Fatal("reported as not published")
			}
		})
	}
}

// A brand has a bounded number of recurring posts that still make posts; a stopped one frees its place.
func TestLiveSeriesOfABrandAreLimited(t *testing.T) {
	e := newEnv(t)
	o := e.NewOwner("owner@example.com", map[string]any{"mode": "manual", "levels": 1})
	post := e.source(o)
	far := time.Now().UTC().AddDate(0, 0, 40).Format(time.DateOnly)
	base := apitest.WS(o.WS, "/posts/"+post.String()+"/series")
	rule := map[string]any{"kind": "dates", "dates": []string{far + " 10:00"}}
	var last series.DTO
	for range 50 {
		last = apitest.Data[series.DTO](o.C.Do("POST", base, rule).Expect(201))
	}
	o.C.Do("POST", base, rule).ExpectErr(409, "series_limit")
	o.C.Do("POST", apitest.WS(o.WS, "/series/"+last.ID.String()+"/stop"), map[string]any{}).Expect(200)
	o.C.Do("POST", base, rule).Expect(201)
}
