package publishing

import (
	"testing"
	"time"
)

// A long provider call keeps renewing the job and account leases, so stale-job recovery never steals a job that is
// still running (which would otherwise lead to a reconcile racing the original publish).
func TestLeaseHeartbeatDuringLongPublish(t *testing.T) {
	e := newEnv(t, Options{JobLease: 2 * time.Second, LeaseRenew: 200 * time.Millisecond})
	acct := e.account("mock", "")
	p := e.f.Post(t, e.spec(acct))
	tg := p.Targets[0]
	e.publishNow(p)
	e.mock.SetDelay(3 * time.Second)
	done := make(chan error, 1)
	jobID := e.job(tg.ID).ID
	go func() { done <- e.eng.ProcessJob(e.ctx, jobID) }()
	time.Sleep(2500 * time.Millisecond) // past the original 2s lease
	n, err := e.restart().RecoverStale(e.ctx)
	if err != nil || n != 0 {
		t.Fatalf("recovered %d running jobs (err %v): lease was not renewed", n, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	e.expectTarget(tg.ID, StatusPublished)
	e.expectJob(tg.ID, JobSucceeded)
}
