package mastodon

// Deleting a published post through the publishing engine, against the stub server: the adapter needs the server
// address of the account, and what happened at the platform is recorded whatever becomes of the request.

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"testing"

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
	record := func(_ context.Context, _ *store.Queries, stage string) error {
		stages = append(stages, stage)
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
	// A refusal does not.
	s.On(http.MethodDelete, "/api/v1/statuses/3", pt.Reply(403, map[string]string{"error": "no"}))
	kept := published("3")
	if err := eng.DeletePublished(context.Background(), f.WorkspaceID, kept.ID, record); err == nil || removed(kept) {
		t.Fatal("removed although the server refused")
	}
}
