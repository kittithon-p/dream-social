package series_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/series"
)

// viaKey sets what the brand does with what a program sends with an ordinary API key.
func (e *env) viaKey(brand uuid.UUID, value string) {
	e.T.Helper()
	if _, err := e.Pool.Exec(context.Background(), "UPDATE brands SET approval_policy = approval_policy || jsonb_build_object('via_api_key', $2::text) WHERE id = $1", brand, value); err != nil {
		e.T.Fatal(err)
	}
}

// keySeries is a series of three times of which only the first is near enough to have a post at the start.
type keySeries struct {
	e          *env
	o          apitest.Owner
	post       uuid.UUID
	key        *apitest.Client // an ordinary key that may publish
	dates      [3]string
	scopes     []string
	aiAgentKey *apitest.Client
}

func newKeySeries(t *testing.T, aiText bool) keySeries {
	e := newEnv(t)
	o := e.NewOwner("owner@example.com", map[string]any{"mode": "manual", "levels": 1})
	scopes := append([]string{rbac.PermPostsPublish}, writer...)
	k := keySeries{e: e, o: o, post: e.source(o), scopes: scopes, key: e.AsKey(o.WS, o.UserID, scopes, false), aiAgentKey: e.AsKey(o.WS, o.UserID, writer, true)}
	for i, days := range []int{3, 40, 55} {
		k.dates[i] = time.Now().UTC().AddDate(0, 0, days).Format(time.DateOnly) + " 10:00"
	}
	if aiText {
		k.aiAgentKey.Do("PATCH", apitest.WS(o.WS, "/posts/"+k.post.String()), map[string]any{"caption": "Written by an AI"}).Expect(200)
	}
	return k
}

func (k keySeries) setUp(c *apitest.Client) series.DTO {
	k.e.T.Helper()
	return apitest.Data[series.DTO](c.Do("POST", apitest.WS(k.o.WS, "/posts/"+k.post.String()+"/series"),
		map[string]any{"kind": "dates", "dates": k.dates[:], "version_id": k.e.version(k.post)}).Expect(201))
}

func (k keySeries) get(id uuid.UUID) series.DTO {
	k.e.T.Helper()
	return apitest.Data[series.DTO](k.o.C.Do("GET", apitest.WS(k.o.WS, "/series/"+id.String()), nil).Expect(200))
}

// later moves the clock so that the posts of the following times are created.
func (k keySeries) later(days int) {
	k.e.T.Helper()
	k.e.svc.Now = func() time.Time { return time.Now().Add(time.Duration(days) * 24 * time.Hour) }
	if err := k.e.svc.Tick(context.Background()); err != nil {
		k.e.T.Fatal(err)
	}
}

// want checks the state of the posts of the three times.
func (k keySeries) want(first, second, third string) {
	k.e.T.Helper()
	for i, state := range []string{first, second, third} {
		if k.e.count("SELECT count(*) FROM post_occurrences WHERE local_at = $1 AND state = $2", k.dates[i], state) != 1 {
			k.e.T.Errorf("time %d is not %s", i+1, state)
		}
	}
}

// The texts a series may repeat: one an AI wrote and one a person wrote.
var sources = map[string]bool{"an AI's text": true, "a person's text": false}

// The copies of a series a key set up go out for as long as the brand says so, whoever wrote the text. Once it waits for a
// person they wait, and going back releases nothing that was waiting.
func TestASeriesOfAnOrdinaryKeyFollowsTheChoiceOfTheBrand(t *testing.T) {
	for name, aiText := range sources {
		t.Run(name, func(t *testing.T) {
			k := newKeySeries(t, aiText)
			got := k.setUp(k.key)
			k.want("scheduled", "planned", "planned")
			if !got.SkipsApproval {
				t.Error("the series does not say that its posts go out without an approval")
			}
			k.e.viaKey(k.o.BrandA, "wait")
			if now := k.get(got.ID); now.SkipsApproval || now.MadeByAI {
				t.Errorf("while the brand waits for a person: %+v", now)
			}
			// The copy that waits is not for an AI to approve either, also where the brand lets AI approve its own work.
			if _, err := k.e.Pool.Exec(context.Background(), "UPDATE brands SET approval_policy = approval_policy || '{\"allow_ai_self_approval\": true}' WHERE id = $1", k.o.BrandA); err != nil {
				t.Fatal(err)
			}
			k.later(20)
			k.want("scheduled", "waiting", "planned")
			var occ uuid.UUID
			if err := k.e.Pool.QueryRow(context.Background(), "SELECT post_id FROM post_occurrences WHERE state = 'waiting'").Scan(&occ); err != nil {
				t.Fatal(err)
			}
			approver := k.e.AsKey(k.o.WS, k.o.UserID, []string{rbac.PermPostsRead, rbac.PermPostsApprove}, true)
			approver.Do("POST", apitest.WS(k.o.WS, "/posts/"+occ.String()+"/approve"), nil).ExpectErr(403, "person_approval_required")
			ordinary := k.e.AsKey(k.o.WS, k.o.UserID, []string{rbac.PermPostsRead, rbac.PermPostsApprove}, false)
			ordinary.Do("POST", apitest.WS(k.o.WS, "/posts/"+occ.String()+"/approve"), nil).ExpectErr(403, "person_approval_required")
			k.e.viaKey(k.o.BrandA, "approve")
			if now := k.get(got.ID); !now.SkipsApproval || now.MadeByAI {
				t.Errorf("once the brand approves at once again: %+v", now)
			}
			k.later(35)
			k.want("scheduled", "waiting", "scheduled")
		})
	}
}

// A series set up while the brand waits was not released by anyone: once the brand approves at once again its copies
// follow the approval mode of the brand, which here asks.
func TestASeriesAKeySetUpWhileTheBrandWaitedGoesOnAsking(t *testing.T) {
	for name, aiText := range sources {
		t.Run(name, func(t *testing.T) {
			k := newKeySeries(t, aiText)
			k.e.viaKey(k.o.BrandA, "wait")
			got := k.setUp(k.key)
			if got.SkipsApproval || got.MadeByAI {
				t.Errorf("series = %+v", got)
			}
			k.want("waiting", "planned", "planned")
			k.e.viaKey(k.o.BrandA, "approve")
			k.later(20)
			k.want("missed", "waiting", "planned") // the first time went by without anyone approving
		})
	}
}

// A person who read the text and set up the series decides, whatever the brand says about keys (ADR-022). A key that
// changes what such a series says brings it under the choice of the brand.
func TestASeriesOfAPersonIsNotHeldUntilAKeyChangesIt(t *testing.T) {
	for name, wait := range map[string]bool{"the brand waits": true, "the brand approves at once": false} {
		for source, aiText := range sources {
			t.Run(name+", "+source, func(t *testing.T) {
				k := newKeySeries(t, aiText)
				k.e.viaKey(k.o.BrandA, "wait")
				got := k.setUp(k.o.C)
				k.later(20)
				k.want("scheduled", "scheduled", "planned")
				if !wait {
					k.e.viaKey(k.o.BrandA, "approve")
				}
				k.key.Do("POST", apitest.WS(k.o.WS, "/series/"+got.ID.String()+"/update-content"), map[string]any{"version_id": k.e.version(k.post)}).Expect(200)
				k.e.viaKey(k.o.BrandA, "wait")
				k.later(35)
				k.want("scheduled", "scheduled", "waiting")
			})
		}
	}
}

// A key that takes a series over, of a person who may not go on with it, does not get it past a brand that waits.
func TestAKeyThatTakesASeriesOverDoesNotReleaseIt(t *testing.T) {
	for name, wait := range map[string]bool{"taken over while the brand waits": true, "taken over before the brand waits": false} {
		for source, aiText := range sources {
			t.Run(name+", "+source, func(t *testing.T) {
				k := newKeySeries(t, aiText)
				editor := k.e.member(k.o, "editor", append([]string{rbac.PermPostsPublish}, writer...)...)
				got := k.setUp(editor)
				if _, err := k.e.Pool.Exec(context.Background(), "UPDATE post_series SET state = 'paused', pause_reason = 'creator_lost_access' WHERE id = $1", got.ID); err != nil {
					t.Fatal(err)
				}
				if wait {
					k.e.viaKey(k.o.BrandA, "wait")
				}
				k.key.Do("POST", apitest.WS(k.o.WS, "/series/"+got.ID.String()+"/resume"), nil).Expect(200)
				k.e.viaKey(k.o.BrandA, "wait")
				k.later(20)
				k.want("scheduled", "waiting", "planned")
			})
		}
	}
}

// The migration that brings by_api_key says from the audit trail which series there are now a key set up, changed or took
// over.
func TestTheMigrationSaysWhichSeriesAKeyHasAHandIn(t *testing.T) {
	k := newKeySeries(t, false)
	ctx := context.Background()
	editor := k.e.member(k.o, "editor", append([]string{rbac.PermPostsPublish}, writer...)...)
	update := func(c *apitest.Client, id uuid.UUID) {
		k.e.T.Helper()
		c.Do("POST", apitest.WS(k.o.WS, "/series/"+id.String()+"/update-content"), map[string]any{"version_id": k.e.version(k.post)}).Expect(200)
	}
	takeOver := func(c *apitest.Client, id uuid.UUID) {
		k.e.T.Helper()
		if _, err := k.e.Pool.Exec(ctx, "UPDATE post_series SET state = 'paused', pause_reason = 'creator_lost_access' WHERE id = $1", id); err != nil {
			k.e.T.Fatal(err)
		}
		c.Do("POST", apitest.WS(k.o.WS, "/series/"+id.String()+"/resume"), nil).Expect(200)
	}
	original := k.post
	setUp := func(c *apitest.Client) uuid.UUID {
		k.post = apitest.Data[struct {
			Post struct {
				ID uuid.UUID `json:"id"`
			} `json:"post"`
		}](k.o.C.Do("POST", apitest.WS(k.o.WS, "/posts/"+original.String()+"/duplicate"), nil).Expect(201)).Post.ID
		return k.setUp(c).ID
	}
	want := map[string]bool{}
	ids := map[string]uuid.UUID{}
	add := func(name string, id uuid.UUID, byKey bool) { ids[name], want[name] = id, byKey }
	add("set up by a key", setUp(k.key), true)
	add("set up by a person", setUp(k.o.C), false)
	add("set up by an AI agent's key", setUp(k.e.AsKey(k.o.WS, k.o.UserID, writer, true)), false)
	id := setUp(k.o.C)
	update(k.key, id)
	add("changed by a key", id, true)
	id = setUp(k.key)
	update(k.o.C, id)
	add("changed by a person after a key set it up", id, false)
	id = setUp(editor)
	takeOver(k.key, id)
	add("taken over by a key", id, true)
	id = setUp(editor)
	takeOver(k.o.C, id)
	add("taken over by a person", id, false)

	check := func(when string) {
		t.Helper()
		for name, id := range ids {
			var got bool
			if err := k.e.Pool.QueryRow(ctx, "SELECT by_api_key FROM post_series WHERE id = $1", id).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != want[name] {
				t.Errorf("%s, a series %s: by_api_key = %v", when, name, got)
			}
		}
	}
	check("as written")
	for {
		v, err := db.MigrateDown(ctx, k.e.Pool)
		if err != nil {
			t.Fatal(err)
		}
		if v < 51 {
			break
		}
	}
	if _, err := db.MigrateUp(ctx, k.e.Pool); err != nil {
		t.Fatal(err)
	}
	check("as migrated")
}

// Where the brand approves at once, a key that may publish the text may also publish a copy that waits because an AI agent
// set up its series; the series itself goes on asking.
func TestAnOrdinaryKeyPublishesWhatAnAISetUpWhereTheBrandAllows(t *testing.T) {
	k := newKeySeries(t, false)
	k.setUp(k.aiAgentKey)
	k.want("waiting", "planned", "planned")
	var occ uuid.UUID
	if err := k.e.Pool.QueryRow(context.Background(), "SELECT post_id FROM post_occurrences WHERE state = 'waiting'").Scan(&occ); err != nil {
		t.Fatal(err)
	}
	k.key.Do("POST", apitest.WS(k.o.WS, "/posts/"+occ.String()+"/schedule"), map[string]any{"mode": "at", "at": time.Now().Add(48 * time.Hour).Format(time.RFC3339), "version_id": k.e.version(occ)}).Expect(200)
	k.later(20)
	k.want("scheduled", "waiting", "planned")
}
