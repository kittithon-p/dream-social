package publishing

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/publishing/pubtest"
	"github.com/kittithon-p/dream-social/internal/store"
)

// A backlog of one account goes out one at a time, in the order it was planned, without the jobs getting in each
// other's way; other accounts are not held up by it.
func TestBacklogOfOneAccountKeepsItsPlannedOrder(t *testing.T) {
	e := newEnv(t, Options{})
	busy, other := e.account("mock", ""), e.account("mock", "")
	var planned []uuid.UUID
	for range 4 {
		p := e.f.Post(t, pubtest.PostSpec{Brand: e.brand, Accounts: []store.SocialAccount{busy}})
		e.publishNow(p)
		planned = append(planned, p.Targets[0].ID)
	}
	// Planned in the reverse of the order they were created in.
	for i, id := range planned {
		e.f.Exec(t, "UPDATE post_targets SET scheduled_at = $2 WHERE id = $1", id, time.Now().Add(-time.Duration(i+1)*time.Minute))
	}
	lone := e.f.Post(t, pubtest.PostSpec{Brand: e.brand, Accounts: []store.SocialAccount{other}})
	e.publishNow(lone)

	queue := &fakeQueue{}
	if n, err := e.eng.Dispatch(e.ctx, queue); err != nil || n != 2 {
		t.Fatalf("dispatched %d, %v; want one job of each account", n, err)
	}
	e.expectJob(planned[3], JobDispatched)
	e.expectJob(lone.Targets[0].ID, JobDispatched)
	for i := 3; i >= 0; i-- {
		e.process(planned[i])
		e.expectTarget(planned[i], StatusPublished)
		if i == 0 {
			break
		}
		if n, err := e.eng.Dispatch(e.ctx, queue); err != nil || n != 1 {
			t.Fatalf("dispatched %d, %v", n, err)
		}
		e.expectJob(planned[i-1], JobDispatched)
	}
}

// A job waiting in a queue that lost its data is handed out again at once, not after its lease.
func TestDispatchedJobsCanBeTakenBack(t *testing.T) {
	e := newEnv(t, Options{})
	p := e.f.Post(t, e.spec(e.account("mock", "")))
	id := p.Targets[0].ID
	e.publishNow(p)
	queue := &fakeQueue{}
	if n, err := e.eng.Dispatch(e.ctx, queue); err != nil || n != 1 {
		t.Fatalf("dispatch: %d %v", n, err)
	}
	if n, err := e.eng.RequeueDispatched(e.ctx); err != nil || n != 1 {
		t.Fatalf("requeue: %d %v", n, err)
	}
	e.expectJob(id, JobQueued)
	if n, err := e.eng.Dispatch(e.ctx, queue); err != nil || n != 1 {
		t.Fatalf("dispatch again: %d %v", n, err)
	}
}
