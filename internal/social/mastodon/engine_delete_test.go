package mastodon

// Deleting a published post through the publishing engine, against the stub server: the adapter needs the server
// address of the account, and what happened at the platform is recorded whatever becomes of the request.

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"testing"

	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/publishing/pubtest"
	"github.com/kittithon-p/dream-social/internal/social"
	pt "github.com/kittithon-p/dream-social/internal/social/providertest"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/testutil/testdb"
)

func TestEngineDeletesAPublishedStatus(t *testing.T) {
	s, p := setup(t)
	pool := testdb.New(t)
	f := pubtest.New(t, pool)
	reg, err := social.NewRegistry(false, p)
	if err != nil {
		t.Fatal(err)
	}
	eng := publishing.New(publishing.Deps{Pool: pool, Registry: reg, Log: slog.New(slog.DiscardHandler)}, publishing.Options{RealPublishingEnabled: true})
	brand := f.Brand(t, "b", "")
	account := f.Account(t, brand, social.Mastodon, "live")
	f.Exec(t, "UPDATE social_accounts SET instance_url = 'https://mastodon.example' WHERE id = $1", account.ID)
	published := func(external string) store.PostTarget {
		post := f.Post(t, pubtest.PostSpec{Brand: brand, Accounts: []store.SocialAccount{account}})
		f.Exec(t, "UPDATE post_targets SET status = 'PUBLISHED', external_post_id = $2 WHERE id = $1", post.Targets[0].ID, external)
		return post.Targets[0]
	}
	removed := func(id store.PostTarget) bool {
		got, err := f.Q.GetPostTarget(context.Background(), id.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got.RemovedAt != nil
	}
	var stages []string
	var comment string
	record := func(_ context.Context, _ *store.Queries, stage, outcome string) error {
		stages = append(stages, stage)
		comment = outcome
		return nil
	}
	// The person who asked goes away while the server is deleting.
	ctx, cancel := context.WithCancel(context.Background())
	s.On(http.MethodDelete, "/api/v1/statuses/1", func(w http.ResponseWriter, _ pt.Request, _ int) {
		cancel()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"id": "1"})
	})
	first := published("1")
	if err := eng.DeletePublished(ctx, f.WorkspaceID, first.ID, record); err != nil || !removed(first) {
		t.Fatal(err)
	}
	if len(stages) != 2 || stages[1] != publishing.DeleteDone {
		t.Fatal(stages)
	}
	// Already gone on the server counts as removed.
	s.On(http.MethodDelete, "/api/v1/statuses/2", pt.Reply(404, map[string]string{"error": "Record not found"}))
	gone := published("2")
	if err := eng.DeletePublished(context.Background(), f.WorkspaceID, gone.ID, record); err != nil || !removed(gone) {
		t.Fatal(err)
	}
	// Our first comment goes first, then the post.
	withComment := func(external, commentID string) store.PostTarget {
		tg := published(external)
		f.Exec(t, "UPDATE post_targets SET first_comment_override = 'hello' WHERE id = $1", tg.ID)
		f.Exec(t, "INSERT INTO publishing_jobs (workspace_id, brand_id, post_target_id, social_account_id, kind, status, run_at, max_attempts, provider_idempotency_key, created_by_type) VALUES ($1, $2, $3, $4, 'publish', 'succeeded', now(), 5, $5, 'user')",
			f.WorkspaceID, brand.ID, tg.ID, account.ID, publishing.ProviderKey(tg.ID))
		if commentID != "" {
			f.Exec(t, "INSERT INTO publishing_attempts (workspace_id, publishing_job_id, attempt_no, idempotency_key, worker_id, fencing_token, request_hash, provider_state) SELECT workspace_id, id, 1, provider_idempotency_key, 'w', 1, 'h', jsonb_build_object('first_comment_id', $2::text) FROM publishing_jobs WHERE post_target_id = $1", tg.ID, commentID)
		}
		return tg
	}
	ok := pt.Reply(200, map[string]any{})
	var order []string
	noted := func(name string, h pt.Handler) pt.Handler {
		return func(w http.ResponseWriter, r pt.Request, n int) { order = append(order, name); h(w, r, n) }
	}
	s.On(http.MethodDelete, "/api/v1/statuses/10", noted("post", ok))
	s.On(http.MethodDelete, "/api/v1/statuses/11", noted("comment", ok))
	both := withComment("10", "11")
	if err := eng.DeletePublished(context.Background(), f.WorkspaceID, both.ID, record); err != nil || !removed(both) || comment != publishing.CommentDeleted {
		t.Fatal(err, comment)
	}
	if len(order) != 2 || order[0] != "comment" || order[1] != "post" {
		t.Fatal(order)
	}
	// Trouble that may pass keeps the post, so that both can be tried again.
	s.On(http.MethodDelete, "/api/v1/statuses/21", pt.Reply(503, map[string]string{"error": "busy"}))
	s.On(http.MethodDelete, "/api/v1/statuses/20", noted("post", ok))
	order = nil
	busy := withComment("20", "21")
	if err := eng.DeletePublished(context.Background(), f.WorkspaceID, busy.ID, record); err == nil || removed(busy) || len(order) != 0 {
		t.Fatal("the post went although its comment may still be there", err, order)
	}
	// Comment gone, post refused: said and recorded.
	s.On(http.MethodDelete, "/api/v1/statuses/51", ok)
	s.On(http.MethodDelete, "/api/v1/statuses/50", pt.Reply(403, map[string]string{"error": "no"}))
	half := withComment("50", "51")
	stages = nil
	err = eng.DeletePublished(context.Background(), f.WorkspaceID, half.ID, record)
	var coded *httpx.Error
	if !errors.As(err, &coded) || coded.Code != "delete_failed_comment_gone" || removed(half) || len(stages) != 2 || stages[1] != publishing.DeleteKeptPost || comment != publishing.CommentDeleted {
		t.Fatal(err, stages, comment)
	}
	// A comment the server refuses to delete is reported; the post can still go.
	s.On(http.MethodDelete, "/api/v1/statuses/31", pt.Reply(403, map[string]string{"error": "no"}))
	s.On(http.MethodDelete, "/api/v1/statuses/30", ok)
	refused := withComment("30", "31")
	if err := eng.DeletePublished(context.Background(), f.WorkspaceID, refused.ID, record); err != nil || !removed(refused) || comment != publishing.CommentStays {
		t.Fatal(err, comment)
	}
	// No record of a comment the post was to have: said so.
	s.On(http.MethodDelete, "/api/v1/statuses/40", ok)
	lost := withComment("40", "")
	if err := eng.DeletePublished(context.Background(), f.WorkspaceID, lost.ID, record); err != nil || comment != publishing.CommentUnknown {
		t.Fatal(err, comment)
	}
	// A refusal does not.
	s.On(http.MethodDelete, "/api/v1/statuses/3", pt.Reply(403, map[string]string{"error": "no"}))
	kept := published("3")
	if err := eng.DeletePublished(context.Background(), f.WorkspaceID, kept.ID, record); err == nil || removed(kept) {
		t.Fatal("removed although the server refused")
	}
}
