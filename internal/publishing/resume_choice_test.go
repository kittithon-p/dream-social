package publishing

import (
	"testing"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

// A post waiting because it is late stays waiting when a person resumes with new times, goes out with "publish now",
// and is among the posts "back to drafts" turns into drafts.
func TestResumeChoicesAndAWaitingPost(t *testing.T) {
	for name, publishNow := range map[string]bool{"new times": false, "publish now": true} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, Options{})
			acct := e.account(social.Mock, "validate_only")
			p := e.f.Post(t, e.spec(acct))
			e.publishNow(p)
			e.f.Exec(t, "UPDATE post_targets SET scheduled_at = now() - interval '48 hours'")
			e.process(p.Targets[0].ID)
			held := e.expectTarget(p.Targets[0].ID, StatusPaused)
			if held.StatusReasonCode == nil || *held.StatusReasonCode != reasonOverdue {
				t.Fatalf("%v", held.StatusReasonCode)
			}
			pause := e.pause(&acct)
			if err := e.tx(func(q *store.Queries) error {
				if _, err := q.ResumeQueuePause(e.ctx, store.ResumeQueuePauseParams{WorkspaceID: e.f.WorkspaceID, ID: pause.ID}); err != nil {
					return err
				}
				ids, err := e.eng.OverduePosts(e.ctx, q, pause)
				if err != nil {
					return err
				}
				if len(ids) != 1 {
					t.Errorf("drafts would see %d posts", len(ids))
				}
				if err := e.eng.LockHeldPosts(e.ctx, q, pause); err != nil {
					return err
				}
				_, err = e.eng.ApplyResume(e.ctx, q, pause, publishNow)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			want := StatusPaused
			if publishNow {
				want = StatusScheduled
			}
			e.expectTarget(p.Targets[0].ID, want)
		})
	}
}
