package publishing

import (
	"testing"
	"time"
)

// A job that cannot even be started must step aside, and not for ever: the later posts of its account wait behind it.
func TestJobThatCannotStartDoesNotBlockItsAccount(t *testing.T) {
	e := newEnv(t, Options{})
	acct := e.account("mock", "")
	bad, good := e.f.Post(t, e.spec(acct)), e.f.Post(t, e.spec(acct))
	badID, goodID := bad.Targets[0].ID, good.Targets[0].ID
	e.publishNow(bad)
	e.publishNow(good)
	e.f.Exec(t, "UPDATE post_targets SET scheduled_at = $2 WHERE id = $1", badID, time.Now().Add(-time.Hour))
	// Starting the first job always fails.
	e.f.Exec(t, `CREATE FUNCTION refuse_start() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
		IF NEW.status = 'running' AND NEW.post_target_id = TG_ARGV[0]::uuid THEN RAISE EXCEPTION 'refused'; END IF; RETURN NEW; END $$`)
	e.f.Exec(t, "CREATE TRIGGER refuse_start BEFORE UPDATE ON publishing_jobs FOR EACH ROW EXECUTE FUNCTION refuse_start('"+badID.String()+"')")

	queue := &fakeQueue{}
	dispatchAndProcess := func() {
		t.Helper()
		if _, err := e.eng.Dispatch(e.ctx, queue); err != nil {
			t.Fatal(err)
		}
		for _, id := range queue.take() {
			if err := e.eng.ProcessJob(e.ctx, id); err != nil {
				t.Fatal(err)
			}
		}
	}
	dispatchAndProcess() // the first fails to start and waits
	dispatchAndProcess() // the second goes out
	e.expectTarget(goodID, StatusPublished)
	for range maxPrepareFailures {
		e.makeDue(badID)
		dispatchAndProcess()
	}
	e.expectTarget(badID, StatusFailed)
	e.expectJob(badID, JobDead)
}
