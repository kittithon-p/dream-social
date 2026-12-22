package publishing

import (
	"testing"

	"github.com/kittithon-p/dream-social/internal/store"
)

// "Back to draft" must see every held post the way resuming sees it: a pause of reels also holds a feed post whose
// destination is a reel.
func TestOverduePostsMatchesLikeResume(t *testing.T) {
	e := newEnv(t, Options{})
	acct := e.account("mock", "")
	spec := e.spec(acct)
	spec.Format = "reel"
	p := e.f.Post(t, spec)
	e.publishNow(p)
	kind := "reel"
	var pause store.QueuePause
	if err := e.tx(func(q *store.Queries) error {
		var err error
		if pause, err = q.CreateQueuePause(e.ctx, store.CreateQueuePauseParams{WorkspaceID: e.f.WorkspaceID, BrandID: &e.brand.ID, ContentKind: &kind, Reason: "x", PausedByType: "user"}); err != nil {
			return err
		}
		_, err = e.eng.ApplyPause(e.ctx, q, pause)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	e.expectTarget(p.Targets[0].ID, StatusPaused)
	e.f.Exec(t, "UPDATE post_targets SET scheduled_at = now() - interval '1 hour'")
	if err := e.tx(func(q *store.Queries) error {
		ids, err := e.eng.OverduePosts(e.ctx, q, pause)
		if len(ids) != 1 || ids[0] != p.Post.ID {
			t.Errorf("overdue = %v", ids)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
