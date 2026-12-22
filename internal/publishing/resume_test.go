package publishing

import (
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/store"
)

func (e *env) pause(accountID *store.SocialAccount) store.QueuePause {
	e.t.Helper()
	var pause store.QueuePause
	if err := e.tx(func(q *store.Queries) error {
		arg := store.CreateQueuePauseParams{WorkspaceID: e.f.WorkspaceID, BrandID: &e.brand.ID, Reason: "x", PausedByType: "user"}
		if accountID != nil {
			arg.SocialAccountID = &accountID.ID
		}
		var err error
		if pause, err = q.CreateQueuePause(e.ctx, arg); err != nil {
			return err
		}
		_, err = e.eng.ApplyPause(e.ctx, q, pause)
		return err
	}); err != nil {
		e.t.Fatal(err)
	}
	return pause
}

// A held post a worker is looking at does not stop the others from being resumed.
func TestResumeSkipsAPostThatIsBeingLookedAt(t *testing.T) {
	e := newEnv(t, Options{})
	acct := e.account("mock", "")
	a, b := e.f.Post(t, e.spec(acct)), e.f.Post(t, e.spec(acct))
	e.publishNow(a)
	e.publishNow(b)
	pause := e.pause(nil)
	e.f.Exec(t, "UPDATE publishing_jobs SET status = 'running', locked_until = now() + interval '1 hour' WHERE post_target_id = $1", a.Targets[0].ID)
	if err := e.tx(func(q *store.Queries) error {
		if _, err := q.ResumeQueuePause(e.ctx, store.ResumeQueuePauseParams{WorkspaceID: e.f.WorkspaceID, ID: pause.ID}); err != nil {
			return err
		}
		pause.ResumedAt = &pause.PausedAt
		_, err := e.eng.ApplyResume(e.ctx, q, pause)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	e.expectTarget(a.Targets[0].ID, StatusPaused)
	e.expectTarget(b.Targets[0].ID, StatusScheduled)
}

// A pause that cannot be ended does not keep the others that are due from ending.
func TestOneFailingPauseDoesNotHoldBackTheOthers(t *testing.T) {
	e := newEnv(t, Options{})
	first, second := e.account("mock", ""), e.account("mock", "")
	a, b := e.f.Post(t, e.spec(first)), e.f.Post(t, e.spec(second))
	e.publishNow(a)
	e.publishNow(b)
	e.pause(&first)
	e.pause(&second)
	e.f.Exec(t, "UPDATE queue_pauses SET resume_at = now() - interval '1 minute'")
	e.f.Exec(t, `CREATE FUNCTION refuse() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN IF NEW.status = $$SCHEDULED$$ AND NEW.social_account_id = TG_ARGV[0]::uuid THEN RAISE EXCEPTION $$broken$$; END IF; RETURN NEW; END'`)
	e.f.Exec(t, "CREATE TRIGGER refuse BEFORE UPDATE ON post_targets FOR EACH ROW EXECUTE FUNCTION refuse('"+first.ID.String()+"')")
	if _, err := e.eng.ResumeExpiredPauses(e.ctx); err == nil {
		t.Fatal("the failure was swallowed")
	}
	e.expectTarget(a.Targets[0].ID, StatusPaused)
	if got := e.expectTarget(b.Targets[0].ID, StatusScheduled); got.ScheduledAt.Before(time.Now().Add(-time.Minute)) {
		t.Fatal(got.ScheduledAt)
	}
}
