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
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/scheduling/httpapi"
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
		httpapi.New(a.Pool).Routes(m.WS)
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

// version is the current version of a post, as a person looking at it has it on the screen.
func (e *env) version(post uuid.UUID) (v uuid.UUID) {
	e.T.Helper()
	if err := e.Pool.QueryRow(context.Background(), "SELECT current_version_id FROM posts WHERE id = $1", post).Scan(&v); err != nil {
		e.T.Fatal(err)
	}
	return v
}

// asset is an image without a description in the library of the brand.
func (e *env) asset(o apitest.Owner) uuid.UUID {
	e.T.Helper()
	a, err := e.Q().CreateMediaAsset(context.Background(), store.CreateMediaAssetParams{WorkspaceID: o.WS, BrandID: o.BrandA, Kind: "image", Purpose: "image", Status: "ready",
		StorageDriver: "local", Bucket: "local", StorageKey: "images/2026-12/" + uuid.NewString() + ".jpg", OriginalName: "f", MimeType: "image/jpeg", SizeBytes: 100, Tags: []string{}, Metadata: []byte("{}")})
	if err != nil {
		e.T.Fatal(err)
	}
	return a.ID
}

// picture adds an image without a description to the post.
func (e *env) picture(o apitest.Owner, post uuid.UUID) {
	e.T.Helper()
	o.C.Do("PATCH", apitest.WS(o.WS, "/posts/"+post.String()), map[string]any{"media": []map[string]any{{"media_asset_id": e.asset(o)}}}).Expect(200)
}

// member is a client of a new member with exactly these permissions.
func (e *env) member(o apitest.Owner, name string, perms ...string) *apitest.Client {
	e.T.Helper()
	ctx, user := context.Background(), e.User(name+"@example.com", name)
	var role uuid.UUID
	if err := e.Pool.QueryRow(ctx, "INSERT INTO roles (workspace_id, key, name) VALUES ($1, $2, $2) RETURNING id", o.WS, name).Scan(&role); err != nil {
		e.T.Fatal(err)
	}
	e.allow(role, perms...)
	if _, err := e.Q().AddMember(ctx, store.AddMemberParams{WorkspaceID: o.WS, UserID: user, RoleID: role, AllBrands: true}); err != nil {
		e.T.Fatal(err)
	}
	return e.As(user)
}

// allow replaces the permissions of a role.
func (e *env) allow(role uuid.UUID, perms ...string) {
	e.T.Helper()
	if _, err := e.Pool.Exec(context.Background(), "WITH gone AS (DELETE FROM role_permissions WHERE role_id = $1 AND permission_key <> ALL($2)) INSERT INTO role_permissions SELECT $1, unnest($2::text[]) ON CONFLICT DO NOTHING", role, perms); err != nil {
		e.T.Fatal(err)
	}
}

// writer may write and schedule, but not publish: their posts follow the approval policy.
var writer = []string{rbac.PermWorkspaceRead, rbac.PermBrandsRead, rbac.PermSocialAccountsRead, rbac.PermPostsRead, rbac.PermPostsDraft, rbac.PermPostsSchedule}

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
	got := apitest.Data[series.DTO](e.member(o, "writer", writer...).Do("POST", base, map[string]any{"kind": "dates", "dates": []string{d(3) + " 10:00", d(5) + " 10:00", d(7) + " 10:00"}}).Expect(201))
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
	b := e.member(o, "other", append([]string{rbac.PermPostsApprove}, writer...)...)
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

// What an AI agent's key wrote stays the text of an AI, also when a person or an ordinary key repeats it. What an ordinary
// key repeats waits for a person where the brand says so, whoever wrote it, and also where AI may approve its own work.
func TestASeriesOfATextFromAnAIKeyAsksForApproval(t *testing.T) {
	perms := []string{"posts.read", "posts.draft", "posts.schedule"}
	for name, tc := range map[string]struct {
		aiWrites, allowed, wait bool
		want                    string
	}{
		"written by an AI key":                          {aiWrites: true, wait: true, want: "waiting"},
		"written by an AI key, AI may approve":          {aiWrites: true, allowed: true, wait: true, want: "waiting"},
		"written by an ordinary key":                    {wait: true, want: "waiting"},
		"written by an AI key, brand approves at once":  {aiWrites: true, want: "scheduled"},
		"written by an ordinary key, approving at once": {want: "scheduled"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			o := e.NewOwner("owner@example.com", map[string]any{"mode": "automatic", "allow_ai_self_approval": tc.allowed})
			if tc.wait {
				e.viaKey(o.BrandA, "wait")
			}
			post := e.source(o)
			e.AsKey(o.WS, o.UserID, perms, tc.aiWrites).Do("PATCH", apitest.WS(o.WS, "/posts/"+post.String()), map[string]any{"caption": "Another tip"}).Expect(200)
			day := time.Now().UTC().AddDate(0, 0, 3).Format(time.DateOnly)
			e.AsKey(o.WS, o.UserID, perms, false).Do("POST", apitest.WS(o.WS, "/posts/"+post.String()+"/series"), map[string]any{"kind": "dates", "dates": []string{day + " 10:00"}}).Expect(201)
			if e.count("SELECT count(*) FROM post_occurrences WHERE state = $1", tc.want) != 1 {
				t.Fatalf("the copy is not %s", tc.want)
			}
		})
	}
}

// A copy that an AI agent set up or wrote waits for a person: where the brand says so, an ordinary key cannot release it,
// and a series made from it asks again.
func TestAnOrdinaryKeyDoesNotReleaseWhatAnAISetUp(t *testing.T) {
	perms := []string{"posts.read", "posts.draft", "posts.schedule"}
	day := time.Now().UTC().AddDate(0, 0, 3).Format(time.DateOnly)
	for name, aiWrites := range map[string]bool{"text of a person": false, "text of the AI": true} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			o := e.NewOwner("owner@example.com", map[string]any{"mode": "automatic", "allow_ai_self_approval": false})
			e.viaKey(o.BrandA, "wait")
			post := e.source(o)
			ai := e.AsKey(o.WS, o.UserID, perms, true)
			if aiWrites {
				ai.Do("PATCH", apitest.WS(o.WS, "/posts/"+post.String()), map[string]any{"caption": "Another tip"}).Expect(200)
			}
			ai.Do("POST", apitest.WS(o.WS, "/posts/"+post.String()+"/series"), map[string]any{"kind": "dates", "dates": []string{day + " 10:00"}}).Expect(201)
			var occ uuid.UUID
			if err := e.Pool.QueryRow(context.Background(), "SELECT post_id FROM post_occurrences WHERE state = 'waiting'").Scan(&occ); err != nil {
				t.Fatal(err)
			}
			key := e.AsKey(o.WS, o.UserID, append([]string{"posts.publish"}, perms...), false)
			key.Do("POST", apitest.WS(o.WS, "/posts/"+occ.String()+"/schedule"), map[string]any{"mode": "at", "at": time.Now().Add(48 * time.Hour).Format(time.RFC3339), "version_id": e.version(occ)}).ExpectErr(409, "approval_required")
			// The series is made from the copy, and the next one from the copy of the copy.
			for i, at := range []string{" 15:00", " 20:00"} {
				key.Do("POST", apitest.WS(o.WS, "/posts/"+occ.String()+"/series"), map[string]any{"kind": "dates", "dates": []string{day + at}}).Expect(201)
				if e.count("SELECT count(*) FROM post_occurrences WHERE state = 'waiting'") != i+2 {
					t.Fatalf("the copy at%s was approved by itself", at)
				}
				if err := e.Pool.QueryRow(context.Background(), "SELECT post_id FROM post_occurrences WHERE local_at = $1", day+at).Scan(&occ); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

// A waiting copy that a person deleted is cancelled, not reported as missed.
func TestADeletedWaitingCopyIsCancelled(t *testing.T) {
	e := newEnv(t)
	o := e.NewOwner("owner@example.com", map[string]any{"mode": "manual", "levels": 1})
	post := e.source(o)
	d := time.Now().UTC().AddDate(0, 0, 3).Format(time.DateOnly)
	apitest.Data[series.DTO](e.member(o, "writer", writer...).Do("POST", apitest.WS(o.WS, "/posts/"+post.String()+"/series"), map[string]any{"kind": "dates", "dates": []string{d + " 10:00"}}).Expect(201))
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

// Whoever may publish sets up a repeating post that needs no approval, as for a single post. The right is looked at again
// for every copy, and it does not pass on to somebody who may not publish.
func TestASeriesOfAPublisherNeedsNoApproval(t *testing.T) {
	strict := map[string]any{"mode": "manual", "levels": 2, "require_different_approver": true}
	soon, far := time.Now().UTC().AddDate(0, 0, 3).Format(time.DateOnly)+" 10:00", time.Now().UTC().AddDate(0, 0, 40).Format(time.DateOnly)+" 10:00"
	publisher := append([]string{rbac.PermPostsPublish}, writer...)
	for name, tc := range map[string]struct {
		then func(e *env, o apitest.Owner, id, post uuid.UUID) // between the first copy and the second one
		want string
	}{
		"still a publisher": {then: func(*env, apitest.Owner, uuid.UUID, uuid.UUID) {}, want: "scheduled"},
		"lost the permission": {then: func(e *env, o apitest.Owner, _, _ uuid.UUID) {
			var role uuid.UUID
			if err := e.Pool.QueryRow(context.Background(), "SELECT id FROM roles WHERE workspace_id = $1 AND key = 'publisher'", o.WS).Scan(&role); err != nil {
				e.T.Fatal(err)
			}
			e.allow(role, writer...)
		}, want: "waiting"},
		"account disabled": {then: func(e *env, o apitest.Owner, _, _ uuid.UUID) {
			if _, err := e.Pool.Exec(context.Background(), "UPDATE users SET status = 'disabled' WHERE email = 'publisher@example.com'"); err != nil {
				e.T.Fatal(err)
			}
		}, want: "planned"},
		"a writer changed what it says": {then: func(e *env, o apitest.Owner, id, post uuid.UUID) {
			e.member(o, "writer", writer...).Do("POST", apitest.WS(o.WS, "/series/"+id.String()+"/update-content"), map[string]any{"version_id": e.version(post)}).Expect(200)
		}, want: "waiting"},
		"a key that may only schedule changed it": {then: func(e *env, o apitest.Owner, id, post uuid.UUID) {
			e.AsKey(o.WS, o.UserID, writer, false).Do("POST", apitest.WS(o.WS, "/series/"+id.String()+"/update-content"), map[string]any{"version_id": e.version(post)}).Expect(200)
		}, want: "waiting"},
		"another publisher changed it": {then: func(e *env, o apitest.Owner, id, post uuid.UUID) {
			o.C.Do("POST", apitest.WS(o.WS, "/series/"+id.String()+"/update-content"), map[string]any{"version_id": e.version(post)}).Expect(200)
		}, want: "scheduled"},
		"a publisher changed it without saying what they saw": {then: func(e *env, o apitest.Owner, id, _ uuid.UUID) {
			o.C.Do("POST", apitest.WS(o.WS, "/series/"+id.String()+"/update-content"), nil).Expect(200)
		}, want: "waiting"},
		"the library got a description since": {then: func(e *env, _ apitest.Owner, _, _ uuid.UUID) {
			if _, err := e.Pool.Exec(context.Background(), "UPDATE media_assets SET alt_text = 'Nobody has seen this'"); err != nil {
				e.T.Fatal(err)
			}
		}, want: "scheduled"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			o := e.NewOwner("owner@example.com", strict)
			c := e.member(o, "publisher", publisher...)
			post := e.source(o)
			e.picture(o, post)
			rule := map[string]any{"kind": "dates", "dates": []string{soon, far}, "version_id": e.version(post)}
			got := apitest.Data[series.DTO](c.Do("POST", apitest.WS(o.WS, "/posts/"+post.String()+"/series"), rule).Expect(201))
			if got.Counts["scheduled"] != 1 || got.Counts["planned"] != 1 || e.count("SELECT count(*) FROM approval_history WHERE action = 'released' AND actor_user_id = $1", c.P.UserID) != 1 {
				t.Fatalf("first copy: %+v", got.Counts)
			}
			tc.then(e, o, got.ID, post)
			// The page says what holds for the copies to come, not what the person who looks at it may do.
			if shown := apitest.Data[series.DTO](o.C.Do("GET", apitest.WS(o.WS, "/series/"+got.ID.String()), nil).Expect(200)); !got.SkipsApproval || shown.SkipsApproval != (e.count("SELECT count(*) FROM post_series WHERE skips_approval") == 1) || (tc.want == "scheduled" && !shown.SkipsApproval) {
				t.Fatalf("shown as needing no approval: %v, then %v", got.SkipsApproval, shown.SkipsApproval)
			}
			e.svc.Now = func() time.Time { return time.Now().Add(20 * 24 * time.Hour) }
			if err := e.svc.Tick(context.Background()); err != nil {
				t.Fatal(err)
			}
			if n := e.count("SELECT count(*) FROM post_occurrences WHERE state = $1 AND local_at = $2", tc.want, far); n != 1 {
				t.Fatalf("the second copy is not %s", tc.want)
			}
			// Each copy on its way is in the audit log with who is behind it, and says that nobody approved it.
			released := e.count("SELECT count(*) FROM approval_history WHERE action = 'released'")
			if n := e.count(`SELECT count(*) FROM audit_logs a JOIN post_occurrences o ON o.post_id::text = a.target_id JOIN post_series s ON s.id = o.series_id
				WHERE a.action = 'post.schedule' AND a.metadata->>'without_approval' = 'true' AND a.metadata->>'series_id' = s.id::text
				AND a.metadata->>'version_id' IS NOT NULL AND a.actor_type = 'user' AND a.actor_user_id = (SELECT p.created_by_user_id FROM posts p WHERE p.id = o.post_id)`); n != released || n == 0 {
				t.Fatalf("%d of %d releases in the audit log", n, released)
			}
			if n := e.count("SELECT count(*) FROM post_series WHERE pause_reason = 'creator_lost_access'"); (n == 1) != (tc.want == "planned") {
				t.Fatalf("paused series: %d", n)
			}
			if n := e.count("SELECT count(*) FROM post_media WHERE alt_text <> ''"); n != 0 {
				t.Fatal("a copy has a description that the source does not have")
			}
		})
	}
}

// An account disconnected since is left out of the next copies, with the pictures made for it. The others get exactly what
// the publisher read, so nobody is asked again, as with a single post that is already scheduled.
func TestADisconnectedAccountIsLeftOutOfACopy(t *testing.T) {
	ctx, e := context.Background(), newEnv(t)
	o := e.NewOwner("owner@example.com", map[string]any{"mode": "manual", "levels": 1})
	c := e.member(o, "publisher", append([]string{rbac.PermPostsPublish}, writer...)...)
	post := e.source(o)
	var first uuid.UUID
	if err := e.Pool.QueryRow(ctx, "SELECT id FROM social_accounts").Scan(&first); err != nil {
		t.Fatal(err)
	}
	second, err := e.Q().CreateSocialAccount(ctx, store.CreateSocialAccountParams{WorkspaceID: o.WS, BrandID: o.BrandA, Provider: "mock",
		ExternalAccountID: "mock-2", DisplayName: "Second", PublishMode: "validate_only", CapabilityFlags: []byte("{}")})
	if err != nil {
		t.Fatal(err)
	}
	o.C.Do("PATCH", apitest.WS(o.WS, "/posts/"+post.String()), map[string]any{
		"targets": []map[string]any{{"social_account_id": first, "content_format": "feed"}, {"social_account_id": second.ID, "content_format": "feed"}},
		"media":   []map[string]any{{"media_asset_id": e.asset(o)}, {"media_asset_id": e.asset(o), "target_social_account_id": second.ID}}}).Expect(200)
	day := func(n int) string { return time.Now().UTC().AddDate(0, 0, n).Format(time.DateOnly) + " 10:00" }
	got := apitest.Data[series.DTO](c.Do("POST", apitest.WS(o.WS, "/posts/"+post.String()+"/series"),
		map[string]any{"kind": "dates", "dates": []string{day(3), day(40)}, "version_id": e.version(post)}).Expect(201))
	if got.Counts["scheduled"] != 1 {
		t.Fatalf("first copy: %+v", got.Counts)
	}
	if _, err := e.Pool.Exec(ctx, "UPDATE social_accounts SET status = 'disabled', deleted_at = now() WHERE id = $1", second.ID); err != nil {
		t.Fatal(err)
	}
	e.svc.Now = func() time.Time { return time.Now().Add(20 * 24 * time.Hour) }
	if err := e.svc.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	const copied = " FROM post_occurrences o JOIN posts p ON p.id = o.post_id "
	if n := e.count("SELECT count(*)"+copied+"WHERE o.state = 'scheduled' AND o.local_at = $1", day(40)); n != 1 {
		t.Fatal("the second copy waits")
	}
	if n := e.count("SELECT count(*)"+copied+"JOIN post_targets t ON t.post_version_id = p.current_version_id WHERE o.local_at = $1", day(40)); n != 1 {
		t.Fatalf("%d accounts", n)
	}
	if n := e.count("SELECT count(*)"+copied+"JOIN post_media m ON m.post_version_id = p.current_version_id WHERE o.local_at = $1", day(40)); n != 1 {
		t.Fatalf("%d pictures", n)
	}
}

// A person who names the version they saw decides about it, also when an AI wrote it; nobody else's right is borrowed.
// A key does so too, unless the brand waits for a person for what a key sends.
func TestWhoDecidesAboutASeries(t *testing.T) {
	strict := map[string]any{"mode": "manual", "levels": 1}
	soon := time.Now().UTC().AddDate(0, 0, 3).Format(time.DateOnly) + " 10:00"
	scopes := append([]string{rbac.PermPostsPublish}, writer...)
	for name, tc := range map[string]struct {
		byAI  bool // the source is written by an AI agent
		named bool // the request names the version
		wait  bool // the brand waits for a person for what an API key sends
		as    func(e *env, o apitest.Owner) *apitest.Client
		want  string
	}{
		"a publisher who saw it":                      {named: true, as: func(_ *env, o apitest.Owner) *apitest.Client { return o.C }, want: "scheduled"},
		"a publisher who names nothing":               {as: func(_ *env, o apitest.Owner) *apitest.Client { return o.C }, want: "waiting"},
		"a publisher who saw what an AI wrote":        {byAI: true, named: true, wait: true, as: func(_ *env, o apitest.Owner) *apitest.Client { return o.C }, want: "scheduled"},
		"a publisher's key, written by an AI":         {byAI: true, named: true, wait: true, as: func(e *env, o apitest.Owner) *apitest.Client { return e.AsKey(o.WS, o.UserID, scopes, false) }, want: "waiting"},
		"a publisher's key, AI text goes out at once": {byAI: true, named: true, as: func(e *env, o apitest.Owner) *apitest.Client { return e.AsKey(o.WS, o.UserID, scopes, false) }, want: "scheduled"},
		"a writer's key, AI text goes out at once":    {byAI: true, named: true, as: func(e *env, o apitest.Owner) *apitest.Client { return e.AsKey(o.WS, o.UserID, writer, false) }, want: "waiting"},
		"a publisher's key, written by a person":      {named: true, as: func(e *env, o apitest.Owner) *apitest.Client { return e.AsKey(o.WS, o.UserID, scopes, false) }, want: "scheduled"},
		"a publisher's key, the brand waits":          {named: true, wait: true, as: func(e *env, o apitest.Owner) *apitest.Client { return e.AsKey(o.WS, o.UserID, scopes, false) }, want: "waiting"},
		"a person where the brand waits":              {named: true, wait: true, as: func(_ *env, o apitest.Owner) *apitest.Client { return o.C }, want: "scheduled"},
		"an AI agent with every scope":                {named: true, as: func(e *env, o apitest.Owner) *apitest.Client { return e.AsKey(o.WS, o.UserID, scopes, true) }, want: "waiting"},
		"a writer":                                    {named: true, as: func(e *env, o apitest.Owner) *apitest.Client { return e.member(o, "writer", writer...) }, want: "waiting"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			o := e.NewOwner("owner@example.com", strict)
			if tc.wait {
				e.viaKey(o.BrandA, "wait")
			}
			post := e.source(o)
			if tc.byAI {
				e.AsKey(o.WS, o.UserID, scopes, true).Do("PATCH", apitest.WS(o.WS, "/posts/"+post.String()), map[string]any{"caption": "Written by an AI"}).Expect(200)
			}
			rule := map[string]any{"kind": "dates", "dates": []string{soon}}
			if tc.named {
				rule["version_id"] = e.version(post)
			}
			got := apitest.Data[series.DTO](tc.as(e, o).Do("POST", apitest.WS(o.WS, "/posts/"+post.String()+"/series"), rule).Expect(201))
			if got.Counts[tc.want] != 1 {
				t.Fatalf("want %s: %+v", tc.want, got.Counts)
			}
		})
	}
}

// A publisher who read the edited text decides about the next posts, and the answer says so before and after; a series an AI
// set up goes on asking whoever takes a new text over.
func TestAPublisherWhoTakesTheNewTextDecidesAboutIt(t *testing.T) {
	far := time.Now().UTC().AddDate(0, 0, 40).Format(time.DateOnly) + " 10:00"
	for name, byAI := range map[string]bool{"set up by an editor": false, "set up by an AI": true} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			o := e.NewOwner("owner@example.com", map[string]any{"mode": "manual", "levels": 1})
			post := e.source(o)
			by := e.member(o, "editor", writer...)
			if byAI {
				by = e.AsKey(o.WS, o.UserID, writer, true)
			}
			got := apitest.Data[series.DTO](by.Do("POST", apitest.WS(o.WS, "/posts/"+post.String()+"/series"), map[string]any{"kind": "dates", "dates": []string{far}, "version_id": e.version(post)}).Expect(201))
			if got.SkipsApproval || got.MadeByAI != byAI {
				t.Fatalf("set up: skips %v, by an AI %v", got.SkipsApproval, got.MadeByAI)
			}
			o.C.Do("PATCH", apitest.WS(o.WS, "/posts/"+post.String()), map[string]any{"caption": "Edited"}).Expect(200)
			got = apitest.Data[series.DTO](o.C.Do("POST", apitest.WS(o.WS, "/series/"+got.ID.String()+"/update-content"), map[string]any{"version_id": e.version(post)}).Expect(200))
			if got.SkipsApproval == byAI || got.MadeByAI != byAI {
				t.Fatalf("taken over: skips %v, by an AI %v", got.SkipsApproval, got.MadeByAI)
			}
			e.svc.Now = func() time.Time { return time.Now().Add(20 * 24 * time.Hour) }
			if err := e.svc.Tick(context.Background()); err != nil {
				t.Fatal(err)
			}
			want := map[bool]string{false: "scheduled", true: "waiting"}[byAI]
			if n := e.count("SELECT count(*) FROM post_occurrences WHERE state = $1", want); n != 1 {
				t.Fatalf("the copy is not %s", want)
			}
		})
	}
}

// Whoever continues a series after its creator left answers for it, but has not read it: it asks if it asked before.
func TestTakingOverASeriesReleasesNothingNew(t *testing.T) {
	soon, far := time.Now().UTC().AddDate(0, 0, 3).Format(time.DateOnly)+" 10:00", time.Now().UTC().AddDate(0, 0, 40).Format(time.DateOnly)+" 10:00"
	for want, perms := range map[string][]string{"waiting": writer, "scheduled": append([]string{rbac.PermPostsPublish}, writer...)} {
		t.Run(want, func(t *testing.T) {
			e := newEnv(t)
			o := e.NewOwner("owner@example.com", map[string]any{"mode": "manual", "levels": 1})
			post := e.source(o)
			got := apitest.Data[series.DTO](e.member(o, "gone", perms...).Do("POST", apitest.WS(o.WS, "/posts/"+post.String()+"/series"),
				map[string]any{"kind": "dates", "dates": []string{soon, far}, "version_id": e.version(post)}).Expect(201))
			if _, err := e.Pool.Exec(context.Background(), "UPDATE post_series SET state = 'paused', pause_reason = 'creator_lost_access' WHERE id = $1", got.ID); err != nil {
				t.Fatal(err)
			}
			// Pausing it once more does not hide that somebody has to take it over.
			o.C.Do("POST", apitest.WS(o.WS, "/series/"+got.ID.String()+"/pause"), nil).Expect(200)
			o.C.Do("POST", apitest.WS(o.WS, "/series/"+got.ID.String()+"/resume"), nil).Expect(200)
			e.svc.Now = func() time.Time { return time.Now().Add(20 * 24 * time.Hour) }
			if err := e.svc.Tick(context.Background()); err != nil {
				t.Fatal(err)
			}
			if n := e.count("SELECT count(*) FROM post_occurrences o JOIN post_series s ON s.id = o.series_id WHERE o.state = $1 AND o.local_at = $2 AND s.created_by = $3", want, far, o.UserID); n != 1 {
				t.Fatalf("the copy after the takeover is not %s", want)
			}
		})
	}
}

// The campaign and the expiry are kept with the post, not with its version. Whoever set the series up has not seen a later one.
func TestASeriesAsksAfterTheSourceWasChanged(t *testing.T) {
	soon, far := time.Now().UTC().AddDate(0, 0, 3).Format(time.DateOnly)+" 10:00", time.Now().UTC().AddDate(0, 0, 40).Format(time.DateOnly)+" 10:00"
	campaign := func(e *env, o apitest.Owner) map[string]any {
		made := apitest.Data[struct {
			ID uuid.UUID `json:"id"`
		}](o.C.Do("POST", apitest.WS(o.WS, "/campaigns"), map[string]any{"brand_id": o.BrandA, "name": "Later", "utm_campaign": "later"}).Expect(201))
		return map[string]any{"campaign_id": made.ID}
	}
	for name, tc := range map[string]struct {
		change func(e *env, o apitest.Owner) map[string]any
		want   string
	}{
		"nothing changed":  {want: "scheduled"},
		"another name":     {change: func(*env, apitest.Owner) map[string]any { return map[string]any{"title": "Only the name"} }, want: "scheduled"},
		"another text":     {change: func(*env, apitest.Owner) map[string]any { return map[string]any{"caption": "Not taken over"} }, want: "scheduled"},
		"another campaign": {change: campaign, want: "waiting"},
		"another expiry": {change: func(*env, apitest.Owner) map[string]any {
			return map[string]any{"expires_at": time.Now().AddDate(0, 0, 90)}
		}, want: "waiting"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			o := e.NewOwner("owner@example.com", map[string]any{"mode": "manual", "levels": 1})
			post := e.source(o)
			e.picture(o, post)
			got := apitest.Data[series.DTO](o.C.Do("POST", apitest.WS(o.WS, "/posts/"+post.String()+"/series"),
				map[string]any{"kind": "dates", "dates": []string{soon, far}, "version_id": e.version(post)}).Expect(201))
			if tc.change != nil {
				e.member(o, "writer", writer...).Do("PATCH", apitest.WS(o.WS, "/posts/"+post.String()), tc.change(e, o)).Expect(200)
			}
			e.svc.Now = func() time.Time { return time.Now().Add(20 * 24 * time.Hour) }
			if err := e.svc.Tick(context.Background()); err != nil {
				t.Fatal(err)
			}
			if n := e.count("SELECT count(*) FROM post_occurrences WHERE series_id = $1 AND state = $2 AND local_at = $3", got.ID, tc.want, far); n != 1 {
				t.Fatalf("the copy is not %s", tc.want)
			}
			if n := e.count("SELECT count(*) FROM post_occurrences WHERE series_id = $1 AND state = 'scheduled' AND local_at = $2", got.ID, soon); n != 1 {
				t.Fatal("a copy that was made before is left alone")
			}
		})
	}
}

// A copy carries the value the campaign had in the text that was read, not the one of the day it is made.
func TestCopiesKeepTheValueOfTheCampaign(t *testing.T) {
	soon, far := time.Now().UTC().AddDate(0, 0, 3).Format(time.DateOnly)+" 10:00", time.Now().UTC().AddDate(0, 0, 40).Format(time.DateOnly)+" 10:00"
	e := newEnv(t)
	o := e.NewOwner("owner@example.com", map[string]any{"mode": "manual", "levels": 1})
	post := e.source(o)
	campaign := apitest.Data[posts.CampaignDTO](o.C.Do("POST", apitest.WS(o.WS, "/campaigns"), map[string]any{"brand_id": o.BrandA, "name": "Spring", "utm_campaign": "spring27"}).Expect(201))
	o.C.Do("PATCH", apitest.WS(o.WS, "/posts/"+post.String()), map[string]any{"campaign_id": campaign.ID, "link_url": "https://example.com/news"}).Expect(200)
	o.C.Do("POST", apitest.WS(o.WS, "/posts/"+post.String()+"/series"), map[string]any{"kind": "dates", "dates": []string{soon, far}, "version_id": e.version(post)}).Expect(201)
	o.C.Do("PATCH", apitest.WS(o.WS, "/campaigns/"+campaign.ID.String()), map[string]any{"utm_campaign": "autumn27"}).Expect(200)
	e.svc.Now = func() time.Time { return time.Now().Add(20 * 24 * time.Hour) }
	if err := e.svc.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := e.count("SELECT count(*) FROM post_occurrences o JOIN post_versions v ON v.post_id = o.post_id WHERE o.state = 'scheduled' AND v.campaign_utm = 'spring27'"); n != 2 {
		t.Fatalf("%d copies with the value that was read", n)
	}
}

// Somebody who looked at an older text is not made to answer for a newer one.
func TestASeriesOfAnotherVersionIsRefused(t *testing.T) {
	e := newEnv(t)
	o := e.NewOwner("owner@example.com", nil)
	post := e.source(o)
	far := time.Now().UTC().AddDate(0, 0, 40).Format(time.DateOnly)
	base := apitest.WS(o.WS, "/posts/"+post.String()+"/series")
	rule := func(version any) map[string]any {
		return map[string]any{"kind": "dates", "dates": []string{far + " 10:00"}, "version_id": version}
	}
	o.C.Do("POST", base, rule(uuid.New())).ExpectErr(409, "version_conflict")
	version := e.version(post)
	got := apitest.Data[series.DTO](o.C.Do("POST", base, rule(version)).Expect(201))
	update := apitest.WS(o.WS, "/series/"+got.ID.String()+"/update-content")
	o.C.Do("POST", update, map[string]any{"version_id": uuid.New()}).ExpectErr(409, "version_conflict")
	o.C.Do("POST", update, map[string]any{"version_id": version}).Expect(200)
}
