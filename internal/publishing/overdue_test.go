package publishing

import (
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

func TestAPostMoreThanADayLateWaitsForAPerson(t *testing.T) {
	e := newEnv(t, Options{})
	e.deps.Notifier = notify.New(e.f.Pool, e.keys, "http://app.test", true)
	e.eng = e.restart()
	e.f.Exec(t, "INSERT INTO workspace_members (workspace_id, user_id, role_id) SELECT $1, $2, id FROM roles WHERE key = 'owner' AND workspace_id IS NULL", e.f.WorkspaceID, e.f.UserID)
	acct := e.account(social.Mock, "validate_only")
	held := func(id any) {
		t.Helper()
		var status, code string
		if err := e.f.Pool.QueryRow(e.ctx, "SELECT status, COALESCE(status_reason_code, '') FROM post_targets WHERE id = $1", id).Scan(&status, &code); err != nil {
			t.Fatal(err)
		}
		if status != StatusPaused || code != "overdue_needs_decision" {
			t.Fatalf("%s %s", status, code)
		}
	}
	notices := func() (n int) {
		if err := e.f.Pool.QueryRow(e.ctx, "SELECT count(*) FROM notifications WHERE data->>'code' = 'posts_overdue' AND data->'params'->>'count' = '2'").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	late := func(id any, hours int) {
		e.f.Exec(t, "UPDATE post_targets SET scheduled_at = now() - make_interval(hours => $2) WHERE id = $1", id, hours)
	}

	// Downtime: the job is still there, two days later.
	first := e.f.Post(t, e.spec(acct))
	e.publishNow(first)
	late(first.Targets[0].ID, 48)
	e.process(first.Targets[0].ID)
	held(first.Targets[0].ID)

	// A timed pause that ends by itself: held too. An hour late still goes out.
	second := e.f.Post(t, e.spec(acct))
	e.publishNow(second)
	pause := e.pause(&acct)
	e.process(second.Targets[0].ID)
	late(second.Targets[0].ID, 25)
	e.f.Exec(t, "UPDATE queue_pauses SET resume_at = now() - interval '1 second' WHERE id = $1", pause.ID)
	if _, err := e.eng.ResumeExpiredPauses(e.ctx); err != nil {
		t.Fatal(err)
	}
	held(second.Targets[0].ID)

	// Both are reported once, in one message.
	for range 2 {
		if err := e.eng.NotifyOverdue(e.ctx); err != nil {
			t.Fatal(err)
		}
	}
	var sent int
	if err := e.f.Pool.QueryRow(e.ctx, "SELECT count(*) FROM notifications WHERE data->>'code' = 'posts_overdue' AND user_id = $1", e.f.UserID).Scan(&sent); err != nil || sent != 1 || notices() != 1 {
		var dump string
		_ = e.f.Pool.QueryRow(e.ctx, "SELECT COALESCE(string_agg(user_id::text || ' ' || data::text, '; '), 'none') || ' | held ' || (SELECT count(*) FROM post_targets WHERE overdue_notified_at IS NOT NULL) || ' members ' || (SELECT count(*) FROM workspace_members) FROM notifications").Scan(&dump)
		t.Fatalf("notices %d %v %s", sent, err, dump)
	}

	// A person who publishes it now is obeyed.
	e.publishNow(second)
	e.process(second.Targets[0].ID)
	e.expectTarget(second.Targets[0].ID, StatusPublished)

	// A resume that no person made (an API key, an AI client) decides nothing about late posts.
	byKey := e.f.Post(t, e.spec(acct))
	e.publishNow(byKey)
	pause = e.pause(&acct)
	e.process(byKey.Targets[0].ID)
	late(byKey.Targets[0].ID, 48)
	if err := e.tx(func(q *store.Queries) error {
		if _, err := q.ResumeQueuePause(e.ctx, store.ResumeQueuePauseParams{WorkspaceID: e.f.WorkspaceID, ID: pause.ID}); err != nil {
			return err
		}
		_, err := e.eng.ApplyResume(e.ctx, q, pause)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	held(byKey.Targets[0].ID)

	// A person who resumes the queue has decided: the post gets a new time.
	third := e.f.Post(t, e.spec(acct))
	e.publishNow(third)
	pause = e.pause(&acct)
	e.process(third.Targets[0].ID)
	late(third.Targets[0].ID, 48)
	if err := e.tx(func(q *store.Queries) error {
		if _, err := q.ResumeQueuePause(e.ctx, store.ResumeQueuePauseParams{WorkspaceID: e.f.WorkspaceID, ID: pause.ID}); err != nil {
			return err
		}
		_, err := e.eng.ApplyResume(WithHumanDecision(e.ctx), q, pause)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	e.expectTarget(third.Targets[0].ID, StatusScheduled)

	// A post already waiting for its own decision is not taken along by a later resume.
	fourth := e.f.Post(t, e.spec(acct))
	e.publishNow(fourth)
	late(fourth.Targets[0].ID, 48)
	e.process(fourth.Targets[0].ID)
	held(fourth.Targets[0].ID)
	pause = e.pause(&acct)
	if err := e.tx(func(q *store.Queries) error {
		if _, err := q.ResumeQueuePause(e.ctx, store.ResumeQueuePauseParams{WorkspaceID: e.f.WorkspaceID, ID: pause.ID}); err != nil {
			return err
		}
		_, err := e.eng.ApplyResume(WithHumanDecision(e.ctx), q, pause)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	held(fourth.Targets[0].ID)
}

// A post nobody decides about is told again after two days, then weekly, and not in between.
func TestAWaitingPostIsRemindedAfterTwoDaysThenWeekly(t *testing.T) {
	now := time.Now()
	e := newEnv(t, Options{Now: func() time.Time { return now }})
	e.deps.Notifier = notify.New(e.f.Pool, e.keys, "http://app.test", true)
	e.eng = e.restart()
	acct := e.account(social.Mock, "validate_only")
	p := e.f.Post(t, e.spec(acct))
	if err := e.q.SetTargetStatus(e.ctx, store.SetTargetStatusParams{Status: StatusPaused, StatusReasonCode: strPtr(reasonOverdue), ID: p.Targets[0].ID}); err != nil {
		t.Fatal(err)
	}
	told := func(after time.Duration) int {
		now = now.Add(after)
		if err := e.eng.NotifyOverdue(e.ctx); err != nil {
			t.Fatal(err)
		}
		var n int
		if err := e.f.Pool.QueryRow(e.ctx, "SELECT overdue_reminders + (overdue_notified_at IS NOT NULL)::int FROM post_targets WHERE id = $1", p.Targets[0].ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	day := 24 * time.Hour
	for _, step := range []struct {
		after time.Duration
		want  int
	}{{0, 1}, {day, 1}, {day + time.Minute, 2}, {3 * day, 2}, {4*day + time.Minute, 3}, {7*day + time.Minute, 4}} {
		if got := told(step.after); got != step.want {
			t.Fatalf("after %s: told %d times, want %d", step.after, got, step.want)
		}
	}
}

// Hundreds of held posts of one kind do not delay the account's other posts: they only look again at their pause.
func TestHeldPostsDoNotTakeTheTurnOfOthers(t *testing.T) {
	e := newEnv(t, Options{})
	acct := e.account(social.Mock, "validate_only")
	for range 3 {
		p := e.f.Post(t, e.spec(acct))
		e.publishNow(p)
		e.f.Exec(t, "UPDATE post_targets SET status = 'PAUSED', scheduled_at = now() - interval '2 hours' WHERE id = $1", p.Targets[0].ID)
	}
	ready := e.f.Post(t, e.spec(acct))
	e.publishNow(ready)
	queue := &fakeQueue{}
	if n, err := e.eng.Dispatch(e.ctx, queue); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if err := e.eng.ProcessJob(e.ctx, queue.take()[0]); err != nil {
		t.Fatal(err)
	}
	e.expectTarget(ready.Targets[0].ID, StatusPublished)
}
