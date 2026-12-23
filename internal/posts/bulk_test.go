package posts_test

// Bulk actions, cancelling an article's posts, what resume does with overdue posts, and deleting a published post,
// against the real publishing engine and the mock platform.

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/mock"
	"github.com/kittithon-p/dream-social/internal/socialaccounts"
)

type bulkEnv struct {
	t    *testing.T
	env  *apitest.Env
	o    apitest.Owner
	eng  *publishing.Engine
	acct uuid.UUID
}

func newBulkEnv(t *testing.T) *bulkEnv {
	f := &bulkEnv{t: t}
	f.env = apitest.New(t, func(e *apitest.Env, m apitest.Mounts) {
		reg, err := social.NewRegistry(true, mock.New())
		if err != nil {
			t.Fatal(err)
		}
		n := notify.New(e.Pool, e.Keys, "http://app.test", false)
		f.eng = publishing.New(publishing.Deps{Pool: e.Pool, Registry: reg, Credentials: publishing.KeyringCredentials{Keys: e.Keys}, Notifier: n,
			Log: slog.New(slog.NewTextHandler(io.Discard, nil))}, publishing.Options{})
		eng := posts.FromPublishing(f.eng)
		ap := approval.New(e.Pool, n, eng)
		posts.New(e.Pool, ap, eng, nil).Routes(m.WS)
		ap.Routes(m.WS)
		socialaccounts.New(e.Pool, e.Keys, reg, n, "http://app.test", false).Routes(m.WS)
	})
	f.o = f.env.NewOwner("owner@example.com", map[string]any{"mode": "automatic"})
	f.acct = apitest.Data[socialaccounts.AccountDTO](f.o.C.Do("POST", apitest.WS(f.o.WS, "/social-accounts/mock"), map[string]any{"brand_id": f.o.BrandA, "display_name": "Mock"}).Expect(201)).ID
	return f
}

func (f *bulkEnv) path(p string) string { return apitest.WS(f.o.WS, p) }

func (f *bulkEnv) scalar(sql string, args ...any) string {
	f.t.Helper()
	var s string
	if err := f.env.Pool.QueryRow(context.Background(), "SELECT COALESCE(("+sql+")::text, '')", args...).Scan(&s); err != nil {
		f.t.Fatal(sql, ": ", err)
	}
	return s
}

func (f *bulkEnv) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.env.Pool.Exec(context.Background(), sql, args...); err != nil {
		f.t.Fatal(sql, ": ", err)
	}
}

// approved creates a post that is ready to be scheduled.
func (f *bulkEnv) approved(caption string) uuid.UUID {
	f.t.Helper()
	cr := apitest.Data[createResp](f.o.C.Do("POST", f.path("/posts"), map[string]any{"brand_id": f.o.BrandA, "caption": caption,
		"targets": []map[string]any{{"social_account_id": f.acct}}}).Expect(201))
	f.o.C.Do("POST", f.path("/posts/"+cr.Post.ID.String()+"/submit"), nil).Expect(200)
	return cr.Post.ID
}

type bulkOut struct {
	Results []posts.BulkResult `json:"results"`
}

func (f *bulkEnv) bulk(path string, body map[string]any) []posts.BulkResult {
	f.t.Helper()
	return apitest.Data[bulkOut](f.o.C.Do("POST", f.path(path), body).Expect(200)).Results
}

func TestBulkScheduleAndCancelArticle(t *testing.T) {
	f := newBulkEnv(t)
	a, b := f.approved("one #mock:ok"), f.approved("two #mock:ok")
	got := f.bulk("/posts/bulk/schedule", map[string]any{"post_ids": []uuid.UUID{a, b, uuid.New()}, "mode": "queue"})
	if len(got) != 3 || !got[0].OK || !got[1].OK || got[2].OK || got[2].Code != "not_found" {
		t.Fatalf("%+v", got)
	}
	// In the order given, with the brand's interval between them.
	if !got[1].Targets[0].ScheduledAt.After(got[0].Targets[0].ScheduledAt.Add(time.Hour)) {
		t.Fatal("not spaced", got[0].Targets[0].ScheduledAt, got[1].Targets[0].ScheduledAt)
	}
	var article string
	if err := f.env.Pool.QueryRow(context.Background(), "INSERT INTO articles (workspace_id, brand_id, url, title, status, content_hash) VALUES ($1, $2, 'https://example.com/a', 'a', 'published', 'x') RETURNING id::text", f.o.WS, f.o.BrandA).Scan(&article); err != nil {
		t.Fatal(err)
	}
	f.exec("UPDATE posts SET article_id = $1 WHERE id = $2", article, a)
	list := apitest.Data[struct {
		Posts []posts.ArticlePost `json:"posts"`
	}](f.o.C.Do("GET", f.path("/articles/"+article+"/scheduled-posts"), nil).Expect(200)).Posts
	if len(list) != 1 || list[0].PostID != a || list[0].Scheduled != 1 {
		t.Fatalf("%+v", list)
	}
	if res := f.bulk("/articles/"+article+"/cancel-posts", map[string]any{"reason": "withdrawn"}); len(res) != 1 || !res[0].OK {
		t.Fatalf("%+v", res)
	}
	if got := f.scalar("SELECT status FROM posts WHERE id = $1", a) + f.scalar("SELECT status FROM posts WHERE id = $1", b); got != "CANCELLEDSCHEDULED" {
		t.Fatal(got)
	}
	res := f.bulk("/posts/bulk/cancel", map[string]any{"post_ids": []uuid.UUID{a, b}})
	if res[0].OK || res[0].Code != "nothing_to_cancel" || !res[1].OK {
		t.Fatalf("%+v", res)
	}
}

func TestResumeChoices(t *testing.T) {
	f := newBulkEnv(t)
	held := func() (uuid.UUID, string) {
		id := f.approved("held " + uuid.NewString() + " #mock:ok")
		f.o.C.Do("POST", f.path("/posts/"+id.String()+"/schedule"), map[string]any{"mode": "next_slot"}).Expect(200)
		pz := apitest.Data[map[string]any](f.o.C.Do("POST", f.path("/queue/pause"), map[string]any{"brand_id": f.o.BrandA, "reason": "x"}).Expect(201))
		f.exec("UPDATE post_targets SET scheduled_at = now() - interval '3 hours' WHERE post_id = $1", id)
		if got := f.scalar("SELECT status FROM post_targets WHERE post_id = $1", id); got != "PAUSED" {
			t.Fatal(got)
		}
		return id, pz["pause"].(map[string]any)["id"].(string)
	}
	resume := func(pause, overdue string) map[string]any {
		return apitest.Data[map[string]any](f.o.C.Do("POST", f.path("/queue/resume"), map[string]any{"pause_id": pause, "overdue": overdue}).Expect(200))
	}
	id, pause := held()
	f.o.C.Do("POST", f.path("/queue/resume"), map[string]any{"pause_id": pause, "overdue": "later"}).Expect(422)
	if out := resume(pause, "draft"); out["returned_to_draft"].(float64) != 1 {
		t.Fatal(out)
	}
	if got := f.scalar("SELECT status || '|' || (approved_version_id IS NULL)::text FROM posts WHERE id = $1", id); got != "DRAFT|true" {
		t.Fatal(got)
	}
	id, pause = held()
	resume(pause, "publish_now")
	if got := f.scalar("SELECT status || '|' || (scheduled_at > now() - interval '1 minute' AND scheduled_at <= now() + interval '10 seconds')::text FROM post_targets WHERE post_id = $1", id); got != "SCHEDULED|true" {
		t.Fatal("not at once", got)
	}
	// Within the interval of the one just sent out, "spread" takes a later time.
	id, pause = held()
	resume(pause, "")
	if got := f.scalar("SELECT status || '|' || (scheduled_at > now() + interval '1 hour')::text FROM post_targets WHERE post_id = $1", id); got != "SCHEDULED|true" {
		t.Fatal(got)
	}

	// The answer says what was not done as asked: of two late posts only one can go at once.
	first, pause := held()
	second := f.approved("second " + uuid.NewString() + " #mock:ok")
	f.exec("UPDATE post_targets SET status = 'PAUSED', scheduled_at = now() - interval '3 hours' WHERE post_id = $1", second)
	f.exec("UPDATE posts SET status = 'PAUSED' WHERE id = $1", second)
	out := resume(pause, "publish_now")
	if out["delayed_by_rules"].(float64) < 1 {
		t.Fatal(out, first)
	}

	// Before resuming, the numbers per choice can be asked.
	{
		_, pause := held()
		got := apitest.Data[map[string]float64](f.o.C.Do("GET", f.path("/queue/resume-preview?pause_id="+pause), nil).Expect(200))
		if got["late"] < 1 || got["draft_posts"] < 1 {
			t.Fatal(got)
		}
		resume(pause, "draft")
		f.o.C.Do("GET", f.path("/queue/resume-preview?pause_id="+pause), nil).ExpectErr(409, "already_resumed")
	}

	// A post already waiting because it is late: new times leave it, "back to drafts" takes it.
	wait := func() (uuid.UUID, string) {
		id, pause := held()
		f.exec("UPDATE post_targets SET status_reason_code = 'overdue_needs_decision' WHERE post_id = $1", id)
		return id, pause
	}
	id, pause = wait()
	if out := resume(pause, "spread"); out["not_moved"].(map[string]any)["waits_for_decision"].(float64) < 1 {
		t.Fatal(out)
	}
	if got := f.scalar("SELECT status FROM post_targets WHERE post_id = $1", id); got != "PAUSED" {
		t.Fatal("a waiting post was given a new time:", got)
	}
	id, pause = wait()
	resume(pause, "draft")
	if got := f.scalar("SELECT status FROM posts WHERE id = $1", id); got != "DRAFT" {
		t.Fatal(got)
	}
}

func TestDeletePublishedPost(t *testing.T) {
	f := newBulkEnv(t)
	id := f.approved("x #mock:ok")
	target := f.scalar("SELECT id FROM post_targets WHERE post_id = $1", id)
	path := f.path("/posts/" + id.String() + "/targets/" + target + "/delete-published")
	f.o.C.Do("POST", path, nil).ExpectErr(409, "delete_not_published")
	f.o.C.Do("POST", f.path("/posts/"+id.String()+"/publish-now"), nil).Expect(200)
	job := uuid.MustParse(f.scalar("SELECT id FROM publishing_jobs WHERE post_target_id = $1", target))
	if err := f.eng.ProcessJob(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	// A post deleted on the platform by hand is only recorded here: a person, once, never an API key.
	mark := strings.TrimSuffix(path, "/delete-published") + "/mark-removed"
	f.env.AsKey(f.o.WS, f.o.UserID, []string{"posts.read", "posts.publish", "posts.delete"}, false).Do("POST", mark, nil).Expect(403)
	f.o.C.Do("POST", mark, nil).Expect(200)
	f.o.C.Do("POST", mark, nil).ExpectErr(409, "delete_not_published")
	if got := f.scalar("SELECT (removed_at IS NOT NULL AND removed_by_hand AND removed_by IS NOT NULL)::text FROM post_targets WHERE id = $1", target); got != "true" {
		t.Fatal(got)
	}
	f.exec("UPDATE post_targets SET removed_at = NULL, removed_by_hand = false WHERE id = $1", target)

	// An API key cannot delete public posts.
	key := f.env.AsKey(f.o.WS, f.o.UserID, []string{"posts.read", "posts.publish", "posts.delete"}, false)
	key.Do("POST", path, nil).Expect(403)
	f.o.C.Do("POST", path, nil).Expect(200)
	if got := f.scalar("SELECT status || '|' || (removed_at IS NOT NULL)::text FROM post_targets WHERE id = $1", target); got != "PUBLISHED|true" {
		t.Fatal(got)
	}
	f.o.C.Do("POST", path, nil).ExpectErr(409, "delete_not_published")
}

// The first comment is recorded when it is published, offered for deletion and removed with the post.
func TestDeletePublishedPostTakesTheFirstComment(t *testing.T) {
	f := newBulkEnv(t)
	cr := apitest.Data[createResp](f.o.C.Do("POST", f.path("/posts"), map[string]any{"brand_id": f.o.BrandA, "caption": "x #mock:ok", "first_comment": "and more",
		"targets": []map[string]any{{"social_account_id": f.acct}}}).Expect(201))
	id := cr.Post.ID
	f.o.C.Do("POST", f.path("/posts/"+id.String()+"/submit"), nil).Expect(200)
	f.o.C.Do("POST", f.path("/posts/"+id.String()+"/publish-now"), nil).Expect(200)
	target := f.scalar("SELECT id FROM post_targets WHERE post_id = $1", id)
	if err := f.eng.ProcessJob(context.Background(), uuid.MustParse(f.scalar("SELECT id FROM publishing_jobs WHERE post_target_id = $1", target))); err != nil {
		t.Fatal(err)
	}
	detail := apitest.Data[struct {
		Version struct {
			Targets []struct {
				Plan string `json:"delete_first_comment"`
			} `json:"targets"`
		} `json:"version"`
	}](f.o.C.Do("GET", f.path("/posts/"+id.String()), nil).Expect(200))
	if len(detail.Version.Targets) != 1 || detail.Version.Targets[0].Plan != publishing.CommentGoes {
		t.Fatalf("%+v", detail)
	}
	out := apitest.Data[map[string]any](f.o.C.Do("POST", f.path("/posts/"+id.String()+"/targets/"+target+"/delete-published"), nil).Expect(200))
	if out["first_comment"] != publishing.CommentDeleted {
		t.Fatal(out)
	}
}
