package publishing

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5"

	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/publishing/pubtest"
	"github.com/kittithon-p/dream-social/internal/scheduling"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

func attempts(e *env, targetID uuid.UUID) []store.PublishingAttempt {
	e.t.Helper()
	a, err := e.q.ListAttemptsForTarget(e.ctx, targetID)
	if err != nil {
		e.t.Fatal(err)
	}
	return a
}

// §16 scenario 1: the worker dies after the provider published but before the result was stored. The lease expires,
// recovery marks the job reconciling and the next worker finds the post through Reconcile instead of re-publishing.
func TestScenario01WorkerCrashMidPublish(t *testing.T) {
	e := newEnv(t, Options{})
	acct := e.account("mock", "")
	p := e.f.Post(t, e.spec(acct))
	tg := p.Targets[0]
	e.publishNow(p)
	queue := &fakeQueue{}
	if n, err := e.eng.Dispatch(e.ctx, queue); err != nil || n != 1 {
		t.Fatalf("dispatch: %d %v", n, err)
	}
	e.eng.afterProvider = func(*run) error { return errors.New("simulated worker crash") }
	if err := e.eng.ProcessJob(e.ctx, queue.take()[0]); err == nil {
		t.Fatal("expected the simulated crash")
	}
	e.expectTarget(tg.ID, StatusProcessing)
	e.expectJob(tg.ID, JobRunning)
	if a := attempts(e, tg.ID); len(a) != 1 || a[0].Outcome != "in_flight" {
		t.Fatalf("attempt: %+v", a)
	}
	// The lease runs out (2 minutes in production).
	e.f.Exec(t, "UPDATE publishing_jobs SET locked_until = now() - interval '1 second' WHERE post_target_id = $1", tg.ID)
	e.f.Exec(t, "UPDATE social_account_locks SET lease_until = now() - interval '1 second' WHERE social_account_id = $1", acct.ID)
	worker2 := e.restart()
	if n, err := worker2.RecoverStale(e.ctx); err != nil || n != 1 {
		t.Fatalf("recover: %d %v", n, err)
	}
	e.expectJob(tg.ID, JobReconciling)
	if n, err := worker2.Dispatch(e.ctx, queue); err != nil || n != 1 {
		t.Fatalf("dispatch reconciling: %d %v", n, err)
	}
	if err := worker2.ProcessJob(e.ctx, queue.take()[0]); err != nil {
		t.Fatal(err)
	}
	got := e.expectTarget(tg.ID, StatusPublished)
	e.expectJob(tg.ID, JobSucceeded)
	e.expectPost(p.Post.ID, StatusPublished)
	if calls := e.mock.PublishCalls(ProviderKey(tg.ID)); calls != 1 || len(e.mock.Posts()) != 1 {
		t.Fatalf("provider publish calls %d, posts %d: duplicate post", calls, len(e.mock.Posts()))
	}
	a := attempts(e, tg.ID)
	if len(a) != 1 || a[0].Outcome != "reconciled_published" || got.ExternalPostID == nil {
		t.Fatalf("attempts %+v target %+v", a, got)
	}
	if e.post(p.Post.ID).FirstPublishedAt == nil {
		t.Fatal("first_published_at not set")
	}
}

// §16 scenario 2: the job was handed to Redis but the task was lost. Recovery returns it to the queue and it is
// published exactly once. An enqueue error puts the job straight back.
func TestScenario02RedisLossRecovery(t *testing.T) {
	e := newEnv(t, Options{})
	acct := e.account("mock", "")
	p := e.f.Post(t, e.spec(acct))
	tg := p.Targets[0]
	e.publishNow(p)

	broken := &fakeQueue{fail: true}
	if n, err := e.eng.Dispatch(e.ctx, broken); err != nil || n != 0 {
		t.Fatalf("dispatch with broken redis: %d %v", n, err)
	}
	e.expectJob(tg.ID, JobQueued)
	e.makeDue(tg.ID)

	lost := &fakeQueue{}
	if n, _ := e.eng.Dispatch(e.ctx, lost); n != 1 {
		t.Fatal("not dispatched")
	}
	lost.take() // Redis flushed: the task is gone
	e.expectJob(tg.ID, JobDispatched)
	e.f.Exec(t, "UPDATE publishing_jobs SET locked_until = now() - interval '1 second' WHERE post_target_id = $1", tg.ID)
	if n, err := e.eng.RecoverStale(e.ctx); err != nil || n != 1 {
		t.Fatalf("recover: %d %v", n, err)
	}
	e.expectJob(tg.ID, JobQueued)
	queue := &fakeQueue{}
	if n, _ := e.eng.Dispatch(e.ctx, queue); n != 1 {
		t.Fatal("not re-dispatched")
	}
	if err := e.eng.ProcessJob(e.ctx, queue.take()[0]); err != nil {
		t.Fatal(err)
	}
	e.expectTarget(tg.ID, StatusPublished)
	if calls := e.mock.PublishCalls(ProviderKey(tg.ID)); calls != 1 {
		t.Fatalf("publish calls %d", calls)
	}
}

// The dispatcher hands jobs to a real Asynq client (miniredis) with TaskID = job id and the worker handler publishes.
func TestDispatchThroughAsynq(t *testing.T) {
	e := newEnv(t, Options{})
	acct := e.account("mock", "")
	p := e.f.Post(t, e.spec(acct))
	tg := p.Targets[0]
	at := time.Now().Add(3 * time.Hour)
	if err := e.tx(func(q *store.Queries) error {
		_, err := e.eng.Schedule(e.ctx, q, ScheduleInput{WorkspaceID: e.f.WorkspaceID, BrandID: e.brand.ID, PostID: p.Post.ID, Mode: ModeAt, At: &at})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	e.expectTarget(tg.ID, StatusScheduled)
	e.expectPost(p.Post.ID, StatusScheduled)
	e.makeDue(tg.ID)
	mr := miniredis.RunT(t)
	opt := asynq.RedisClientOpt{Addr: mr.Addr()}
	client := asynq.NewClient(opt)
	defer func() { _ = client.Close() }()
	if n, err := e.eng.Dispatch(e.ctx, client); err != nil || n != 1 {
		t.Fatalf("dispatch: %d %v", n, err)
	}
	e.expectTarget(tg.ID, StatusQueued)
	insp := asynq.NewInspector(opt)
	defer func() { _ = insp.Close() }()
	tasks, err := insp.ListPendingTasks(QueueName)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("pending tasks: %v %v", tasks, err)
	}
	job := e.job(tg.ID)
	if tasks[0].ID != job.ID.String() || tasks[0].Type != TaskType {
		t.Fatalf("task %s/%s, want %s", tasks[0].ID, tasks[0].Type, job.ID)
	}
	if err := e.eng.ProcessTask(e.ctx, asynq.NewTask(TaskType, tasks[0].Payload)); err != nil {
		t.Fatal(err)
	}
	e.expectTarget(tg.ID, StatusPublished)
	e.expectPost(p.Post.ID, StatusPublished)
	if err := e.eng.ProcessTask(e.ctx, asynq.NewTask(TaskType, []byte("{"))); !errors.Is(err, asynq.SkipRetry) {
		t.Fatalf("bad payload: %v", err)
	}
}

// §16 scenario 3: an expired token is refreshed under the credential row lock before publishing; a failed refresh
// marks the account needs_reconnect and fails the target with auth_expired; a 401 on a token we believed valid
// triggers exactly one refresh.
func TestScenario03TokenExpiredRefresh(t *testing.T) {
	setup := func(t *testing.T, expiresIn time.Duration, refresh func(social.Credential) (social.Credential, error)) (*env, *stubProvider, pubtest.Post, store.SocialAccount) {
		stub := &stubProvider{key: social.Threads, validToken: "access-new-123456", refreshFn: refresh}
		e := newEnv(t, Options{RealPublishingEnabled: true}, refreshingStub{stub})
		acct := e.account(social.Threads, "live")
		exp := time.Now().Add(expiresIn)
		if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, acct.ID, "oauth2",
			social.Credential{AccessToken: "access-old-123456", RefreshToken: "refresh-old-123456", ExpiresAt: &exp}); err != nil {
			t.Fatal(err)
		}
		p := e.f.Post(t, e.spec(acct))
		e.publishNow(p)
		return e, stub, p, acct
	}
	okRefresh := func(social.Credential) (social.Credential, error) {
		exp := time.Now().Add(time.Hour)
		return social.Credential{AccessToken: "access-new-123456", RefreshToken: "refresh-new-123456", ExpiresAt: &exp}, nil
	}
	t.Run("refresh before publish", func(t *testing.T) {
		e, stub, p, acct := setup(t, -time.Minute, okRefresh)
		e.process(p.Targets[0].ID)
		e.expectTarget(p.Targets[0].ID, StatusPublished)
		if pub, ref := stub.counts(); pub != 1 || ref != 1 {
			t.Fatalf("publishes %d refreshes %d", pub, ref)
		}
		cred, err := (KeyringCredentials{Keys: e.keys}).LoadCredential(e.ctx, e.q, acct.ID)
		if err != nil || cred.AccessToken != "access-new-123456" || cred.RefreshToken != "refresh-new-123456" {
			t.Fatalf("stored credential not rotated: %v", err)
		}
		var raw string
		if err := e.f.Pool.QueryRow(e.ctx, "SELECT access_token_enc FROM social_credentials WHERE social_account_id = $1", acct.ID).Scan(&raw); err != nil || strings.Contains(raw, "access-new") {
			t.Fatalf("token stored in clear text: %v", err)
		}
		var logs string
		if err := e.f.Pool.QueryRow(e.ctx, "SELECT string_agg(message || ' ' || data::text, ' ') FROM publishing_logs").Scan(&logs); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(logs, "access-") || strings.Contains(logs, "refresh-") || !strings.Contains(logs, "access token refreshed") {
			t.Fatalf("publishing logs leak secrets or miss the refresh step: %s", logs)
		}
	})
	t.Run("refresh rejected needs reconnect", func(t *testing.T) {
		e, stub, p, acct := setup(t, -time.Minute, func(social.Credential) (social.Credential, error) {
			return social.Credential{}, &social.Error{Kind: social.AuthExpired, Code: "invalid_grant", Message: "refresh token revoked"}
		})
		e.process(p.Targets[0].ID)
		got := e.expectTarget(p.Targets[0].ID, StatusFailed)
		if deref(got.LastErrorCode) != CodeAuthExpired {
			t.Fatalf("code %s", deref(got.LastErrorCode))
		}
		e.expectJob(p.Targets[0].ID, JobFailed)
		e.expectPost(p.Post.ID, StatusFailed)
		a, _ := e.q.GetSocialAccountByID(e.ctx, acct.ID)
		if a.Status != "needs_reconnect" {
			t.Fatalf("account status %s", a.Status)
		}
		if pub, _ := stub.counts(); pub != 0 {
			t.Fatal("provider called with a dead token")
		}
		if n := e.notes.statuses(); !slices.Contains(n, StatusFailed) {
			t.Fatalf("notifications %v", n)
		}
	})
	t.Run("401 triggers one refresh", func(t *testing.T) {
		e, stub, p, _ := setup(t, time.Hour, okRefresh)
		e.process(p.Targets[0].ID)
		e.expectTarget(p.Targets[0].ID, StatusQueued)
		e.expectJob(p.Targets[0].ID, JobRetryWait)
		e.makeDue(p.Targets[0].ID)
		e.process(p.Targets[0].ID)
		e.expectTarget(p.Targets[0].ID, StatusPublished)
		if pub, ref := stub.counts(); pub != 2 || ref != 1 {
			t.Fatalf("publishes %d refreshes %d", pub, ref)
		}
	})
}

// §16 scenario 4: the provider times out after the post was created. The target becomes UNKNOWN and Reconcile finds
// the post; a request lost before the provider acted is definitively not found and retried safely; an inconclusive
// reconcile stays UNKNOWN for a human.
func TestScenario04ProviderTimeoutUnknownReconcile(t *testing.T) {
	t.Run("timeout then reconcile finds the post", func(t *testing.T) {
		e := newEnv(t, Options{})
		acct := e.account("mock", "")
		p := e.f.Post(t, pubtest.PostSpec{Brand: e.brand, Accounts: []store.SocialAccount{acct}, Caption: "ข่าว TCAS #mock:timeout"})
		tg := p.Targets[0]
		e.publishNow(p)
		e.process(tg.ID)
		e.expectTarget(tg.ID, StatusPublished)
		e.expectJob(tg.ID, JobSucceeded)
		a := attempts(e, tg.ID)
		if len(a) != 1 || a[0].Outcome != "reconciled_published" || deref(a[0].ErrorCode) != "timeout" {
			t.Fatalf("attempts %+v", a)
		}
		if e.mock.PublishCalls(ProviderKey(tg.ID)) != 1 || len(e.mock.Posts()) != 1 {
			t.Fatal("duplicate publish after timeout")
		}
		var steps []string
		rows, _ := e.q.ListPublishingLogsForTarget(e.ctx, tg.ID)
		for _, r := range rows {
			steps = append(steps, r.Step)
		}
		if !slices.Contains(steps, "reconcile") || !slices.Contains(steps, "publish") {
			t.Fatalf("log steps %v", steps)
		}
	})
	t.Run("lost request is definitively not found and retried", func(t *testing.T) {
		e := newEnv(t, Options{})
		acct := e.account("mock", "")
		p := e.f.Post(t, pubtest.PostSpec{Brand: e.brand, Accounts: []store.SocialAccount{acct}, TargetOptions: []string{`{"mock":"lost"}`}})
		tg := p.Targets[0]
		e.publishNow(p)
		e.process(tg.ID)
		e.expectTarget(tg.ID, StatusQueued)
		e.expectJob(tg.ID, JobQueued)
		if a := attempts(e, tg.ID); len(a) != 1 || a[0].Outcome != "reconciled_not_found" {
			t.Fatalf("attempts %+v", a)
		}
		e.f.Exec(t, `UPDATE post_targets SET options = '{"mock":"ok"}' WHERE id = $1`, tg.ID)
		e.process(tg.ID)
		e.expectTarget(tg.ID, StatusPublished)
		if a := attempts(e, tg.ID); len(a) != 2 || a[0].IdempotencyKey != ProviderKey(tg.ID)+"-a2" {
			t.Fatalf("attempts %+v", a)
		}
	})
	t.Run("a post missing from a list is re-checked before it is sent again", func(t *testing.T) {
		stub := &stubProvider{key: social.Facebook, publishErr: &social.Error{Kind: social.Unknown, Code: "timeout", Message: "no response"},
			reconcile: social.ReconcileResult{Definitive: true, Listed: true}}
		e := newEnv(t, Options{RealPublishingEnabled: true}, stub)
		acct := e.account(social.Facebook, "live")
		if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, acct.ID, "oauth2", social.Credential{AccessToken: "tok-123456"}); err != nil {
			t.Fatal(err)
		}
		late, missing := e.f.Post(t, e.spec(acct)), e.f.Post(t, e.spec(acct))
		check := func(id uuid.UUID, wantPublishes int, status, job string) {
			t.Helper()
			e.makeDue(id)
			e.process(id)
			e.expectTarget(id, status)
			e.expectJob(id, job)
			if pub, _ := stub.counts(); pub != wantPublishes {
				t.Fatalf("publishes %d, want %d", pub, wantPublishes)
			}
		}
		// The post shows up in the list on the third check: published once.
		id := late.Targets[0].ID
		if err := e.tx(func(q *store.Queries) error {
			_, err := e.eng.ScheduleTargets(e.ctx, q, late.Post, []uuid.UUID{id}, time.Now(), "user", nil)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		check(id, 1, StatusUnknown, JobRetryWait)
		check(id, 1, StatusUnknown, JobRetryWait)
		stub.reconcile = social.ReconcileResult{Found: true, ExternalID: "1_2", Definitive: true}
		check(id, 1, StatusPublished, JobSucceeded)
		// Still missing after the settling window: safe to queue another attempt.
		stub.reconcile = social.ReconcileResult{Definitive: true, Listed: true}
		id = missing.Targets[0].ID
		if err := e.tx(func(q *store.Queries) error {
			_, err := e.eng.ScheduleTargets(e.ctx, q, missing.Post, []uuid.UUID{id}, time.Now(), "user", nil)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		check(id, 2, StatusUnknown, JobRetryWait)
		e.f.Exec(t, "UPDATE publishing_attempts SET started_at = started_at - interval '16 minutes', finished_at = finished_at - interval '16 minutes' WHERE publishing_job_id = $1", e.job(id).ID)
		check(id, 2, StatusQueued, JobQueued)
	})
	t.Run("inconclusive reconcile waits for a human", func(t *testing.T) {
		stub := &stubProvider{key: social.TikTok, publishErr: &social.Error{Kind: social.Unknown, Code: "timeout", Message: "no response"},
			reconcile: social.ReconcileResult{Found: false, Definitive: false}}
		e := newEnv(t, Options{RealPublishingEnabled: true}, stub)
		acct := e.account(social.TikTok, "live")
		if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, acct.ID, "oauth2", social.Credential{AccessToken: "tok-123456"}); err != nil {
			t.Fatal(err)
		}
		p := e.f.Post(t, e.spec(acct))
		tg := p.Targets[0]
		e.publishNow(p)
		e.process(tg.ID)
		got := e.expectTarget(tg.ID, StatusUnknown)
		if deref(got.LastErrorCode) != CodeReconcileInconclusive {
			t.Fatalf("code %s", deref(got.LastErrorCode))
		}
		e.expectJob(tg.ID, JobFailed)
		e.expectPost(p.Post.ID, StatusUnknown)
		// Nothing re-sends it automatically.
		e.f.Exec(t, "UPDATE publishing_jobs SET run_at = now() - interval '1 hour' WHERE post_target_id = $1", tg.ID)
		if n, _ := e.eng.Dispatch(e.ctx, &fakeQueue{}); n != 0 {
			t.Fatal("UNKNOWN target was re-dispatched")
		}
		if pub, _ := stub.counts(); pub != 1 {
			t.Fatalf("publishes %d", pub)
		}
		// A human confirms it was published.
		if err := e.tx(func(q *store.Queries) error {
			return e.eng.ResolveTarget(e.ctx, q, e.f.WorkspaceID, tg.ID, true, "https://www.tiktok.com/@dream/video/1")
		}); err != nil {
			t.Fatal(err)
		}
		e.expectTarget(tg.ID, StatusPublished)
		e.expectPost(p.Post.ID, StatusPublished)
		if a := attempts(e, tg.ID); a[0].Outcome != "resolved_manually" {
			t.Fatalf("attempt outcome %s", a[0].Outcome)
		}
	})
}

// §16 scenario 5: a rate limit retries after Retry-After and blocks the account's other posts until
// rate_limited_until.
func TestScenario05RateLimitRetryAfter(t *testing.T) {
	e := newEnv(t, Options{})
	acct := e.account("mock", "")
	p := e.f.Post(t, pubtest.PostSpec{Brand: e.brand, Accounts: []store.SocialAccount{acct}, Caption: "rate #mock:ratelimit"})
	tg := p.Targets[0]
	e.publishNow(p)
	before := time.Now()
	e.process(tg.ID)
	e.expectTarget(tg.ID, StatusQueued)
	j := e.expectJob(tg.ID, JobRetryWait)
	if d := j.RunAt.Sub(before); d < 55*time.Second || d > 70*time.Second {
		t.Fatalf("retry in %s, want Retry-After 60s", d)
	}
	if a := attempts(e, tg.ID); a[0].Outcome != "rate_limited" || a[0].RetryAfterSeconds == nil || *a[0].RetryAfterSeconds != 60 {
		t.Fatalf("attempt %+v", a[0])
	}
	a, _ := e.q.GetSocialAccountByID(e.ctx, acct.ID)
	if a.Status != "rate_limited" || a.RateLimitedUntil == nil || a.RateLimitedUntil.Before(before.Add(55*time.Second)) {
		t.Fatalf("account %s until %v", a.Status, a.RateLimitedUntil)
	}
	// Another post of the same account waits for the window without calling the provider.
	p2 := e.f.Post(t, e.spec(acct))
	e.publishNow(p2)
	e.process(p2.Targets[0].ID)
	j2 := e.expectJob(p2.Targets[0].ID, JobRetryWait)
	if !j2.RunAt.Equal(*a.RateLimitedUntil) {
		t.Fatalf("second job run_at %s want %s", j2.RunAt, a.RateLimitedUntil)
	}
	if e.mock.PublishCalls(ProviderKey(p2.Targets[0].ID)) != 0 {
		t.Fatal("provider called while rate limited")
	}
}

// §16 scenario 6: two workers receive the same job (duplicate Asynq delivery / two claims); the provider is called
// once and later deliveries are no-ops.
func TestScenario06DuplicateDispatch(t *testing.T) {
	e := newEnv(t, Options{})
	acct := e.account("mock", "")
	p := e.f.Post(t, e.spec(acct))
	tg := p.Targets[0]
	e.publishNow(p)
	e.mock.SetDelay(150 * time.Millisecond)
	jobID := e.job(tg.ID).ID
	workers := []*Engine{e.eng, e.restart(), e.restart()}
	var wg sync.WaitGroup
	errs := make([]error, len(workers))
	for i, w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = w.ProcessJob(e.ctx, jobID)
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	e.expectTarget(tg.ID, StatusPublished)
	if err := e.eng.ProcessJob(e.ctx, jobID); err != nil {
		t.Fatal(err)
	}
	if calls := e.mock.PublishCalls(ProviderKey(tg.ID)); calls != 1 {
		t.Fatalf("provider called %d times", calls)
	}
	a := attempts(e, tg.ID)
	if len(a) != 1 || a[0].IdempotencyKey != ProviderKey(tg.ID)+"-a1" || e.job(tg.ID).ProviderIdempotencyKey != ProviderKey(tg.ID) {
		t.Fatalf("attempts %+v", a)
	}
}

// §16 scenario 8: cancelling before the scheduled time cancels the job; the provider is never called.
func TestScenario08CancelBeforeTime(t *testing.T) {
	e := newEnv(t, Options{})
	acct := e.account("mock", "")
	p := e.f.Post(t, e.spec(acct))
	tg := p.Targets[0]
	at := time.Now().Add(3 * time.Hour)
	if err := e.tx(func(q *store.Queries) error {
		_, err := e.eng.Schedule(e.ctx, q, ScheduleInput{WorkspaceID: e.f.WorkspaceID, BrandID: e.brand.ID, PostID: p.Post.ID, Mode: ModeAt, At: &at})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.tx(func(q *store.Queries) error {
		return e.eng.CancelTargets(e.ctx, q, e.f.WorkspaceID, []uuid.UUID{tg.ID}, "ประกาศถูกยกเลิก")
	}); err != nil {
		t.Fatal(err)
	}
	e.expectTarget(tg.ID, StatusCancelled)
	e.expectJob(tg.ID, JobCancelled)
	e.expectPost(p.Post.ID, StatusCancelled)
	e.f.Exec(t, "UPDATE publishing_jobs SET run_at = now() - interval '1 hour' WHERE post_target_id = $1", tg.ID)
	if n, _ := e.eng.Dispatch(e.ctx, &fakeQueue{}); n != 0 {
		t.Fatal("cancelled job dispatched")
	}
	if err := e.eng.ProcessJob(e.ctx, e.job(tg.ID).ID); err != nil {
		t.Fatal(err)
	}
	if e.mock.PublishCalls(ProviderKey(tg.ID)) != 0 {
		t.Fatal("provider called for a cancelled post")
	}
	// Re-scheduling a cancelled post reopens the same job (stable provider key).
	at2 := time.Now().Add(5 * time.Hour)
	if err := e.tx(func(q *store.Queries) error {
		_, err := e.eng.Schedule(e.ctx, q, ScheduleInput{WorkspaceID: e.f.WorkspaceID, BrandID: e.brand.ID, PostID: p.Post.ID, Mode: ModeAt, At: &at2})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	jobs, _ := e.q.ListJobsForTarget(e.ctx, tg.ID)
	if len(jobs) != 1 || jobs[0].Status != JobQueued || !jobs[0].RunAt.Equal(at2.UTC().Truncate(time.Microsecond)) {
		t.Fatalf("jobs after reschedule: %+v", jobs)
	}
}

// §16 scenario 9: one target succeeds and one fails → PARTIALLY_PUBLISHED; retry re-runs only the failed target.
func TestScenario09PartialSuccess(t *testing.T) {
	e := newEnv(t, Options{})
	fb, ig := e.account("mock", ""), e.account("mock", "")
	p := e.f.Post(t, pubtest.PostSpec{Brand: e.brand, Accounts: []store.SocialAccount{fb, ig}, TargetOptions: []string{"", `{"mock":"fail"}`}})
	ok, bad := p.Targets[0], p.Targets[1]
	e.publishNow(p)
	e.process(ok.ID)
	e.process(bad.ID)
	e.expectTarget(ok.ID, StatusPublished)
	got := e.expectTarget(bad.ID, StatusFailed)
	if deref(got.LastErrorCode) != "content_rejected" {
		t.Fatalf("code %s", deref(got.LastErrorCode))
	}
	e.expectPost(p.Post.ID, StatusPartiallyPublished)
	if n := e.notes.statuses(); !slices.Contains(n, StatusPartiallyPublished) {
		t.Fatalf("notifications %v", n)
	}
	err := e.tx(func(q *store.Queries) error { return e.eng.RetryTarget(e.ctx, q, e.f.WorkspaceID, ok.ID) })
	var he *httpx.Error
	if !errors.As(err, &he) || he.Status != 409 {
		t.Fatalf("retrying a published target: %v", err)
	}
	e.f.Exec(t, `UPDATE post_targets SET options = '{"mock":"ok"}' WHERE id = $1`, bad.ID)
	var n int
	if err := e.tx(func(q *store.Queries) error {
		var err error
		n, _, err = e.eng.RetryFailedTargets(e.ctx, q, e.f.WorkspaceID, p.Post.ID)
		return err
	}); err != nil || n != 1 {
		t.Fatalf("retry failed: %d %v", n, err)
	}
	e.expectJob(ok.ID, JobSucceeded)
	e.expectPost(p.Post.ID, StatusQueued)
	e.process(bad.ID)
	e.expectTarget(bad.ID, StatusPublished)
	e.expectPost(p.Post.ID, StatusPublished)
	if e.mock.PublishCalls(ProviderKey(ok.ID)) != 1 || e.mock.PublishCalls(ProviderKey(bad.ID)) != 2 {
		t.Fatalf("publish calls ok=%d bad=%d", e.mock.PublishCalls(ProviderKey(ok.ID)), e.mock.PublishCalls(ProviderKey(bad.ID)))
	}
}

// §16 scenario 10: the target's account belongs to another brand right before publishing → brand_mismatch, the
// provider is never called.
func TestScenario10CrossBrand(t *testing.T) {
	e := newEnv(t, Options{})
	acct := e.account("mock", "")
	p := e.f.Post(t, e.spec(acct))
	tg := p.Targets[0]
	e.publishNow(p)
	other := e.f.Brand(t, "Green4Living", "")
	// The composite foreign keys forbid this; bypass them to simulate a moved account / corrupted row.
	if err := pgx.BeginFunc(e.ctx, e.f.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(e.ctx, "SET LOCAL session_replication_role = replica"); err != nil {
			return err
		}
		_, err := tx.Exec(e.ctx, "UPDATE social_accounts SET brand_id = $1 WHERE id = $2", other.ID, acct.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	e.process(tg.ID)
	got := e.expectTarget(tg.ID, StatusFailed)
	if deref(got.LastErrorCode) != CodeBrandMismatch {
		t.Fatalf("code %s", deref(got.LastErrorCode))
	}
	e.expectJob(tg.ID, JobFailed)
	if e.mock.PublishCalls(ProviderKey(tg.ID)) != 0 {
		t.Fatal("provider called across brands")
	}
	// The failed target cannot be rescheduled either.
	err := e.tx(func(q *store.Queries) error {
		_, err := e.eng.RescheduleTargets(e.ctx, q, e.f.WorkspaceID, []uuid.UUID{tg.ID}, time.Now().Add(time.Hour))
		return err
	})
	if err == nil {
		t.Fatal("rescheduling a failed cross-brand target succeeded")
	}
}

// §16 scenario 11: the content expires while queued → EXPIRED, never published.
func TestScenario11ContentExpiredWhileQueued(t *testing.T) {
	e := newEnv(t, Options{})
	acct := e.account("mock", "")
	exp := time.Now().Add(time.Hour)
	p := e.f.Post(t, pubtest.PostSpec{Brand: e.brand, Accounts: []store.SocialAccount{acct}, ExpiresAt: &exp})
	tg := p.Targets[0]
	e.publishNow(p)
	e.f.Exec(t, "UPDATE posts SET expires_at = now() - interval '1 minute' WHERE id = $1", p.Post.ID)
	e.process(tg.ID)
	got := e.expectTarget(tg.ID, StatusExpired)
	if deref(got.LastErrorCode) != CodeContentExpired {
		t.Fatalf("code %s", deref(got.LastErrorCode))
	}
	e.expectJob(tg.ID, JobCancelled)
	e.expectPost(p.Post.ID, StatusExpired)
	if e.mock.PublishCalls(ProviderKey(tg.ID)) != 0 {
		t.Fatal("expired content published")
	}
}

// §16 scenario 13: concurrent dispatchers never claim the same job.
func TestScenario13ConcurrentDispatchers(t *testing.T) {
	e := newEnv(t, Options{DispatchBatch: 4})
	// One account each: an account has only one job handed out at a time.
	const total = 30
	for range total {
		e.publishNow(e.f.Post(t, e.spec(e.account("mock", ""))))
	}
	dispatchers := []*Engine{e.eng, e.restart(), e.restart(), e.restart()}
	queues := make([]*fakeQueue, len(dispatchers))
	var wg sync.WaitGroup
	for i, d := range dispatchers {
		queues[i] = &fakeQueue{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				n, err := d.Dispatch(e.ctx, queues[i])
				if err != nil {
					t.Error(err)
					return
				}
				if n == 0 {
					return
				}
			}
		}()
	}
	wg.Wait()
	seen := map[uuid.UUID]int{}
	for _, q := range queues {
		for _, id := range q.take() {
			seen[id]++
		}
	}
	if len(seen) != total {
		t.Fatalf("claimed %d distinct jobs, want %d", len(seen), total)
	}
	for id, n := range seen {
		if n != 1 {
			t.Fatalf("job %s claimed %d times", id, n)
		}
	}
}

// §16 scenario 15: after downtime, overdue jobs are still published once; content that expired meanwhile is not.
func TestScenario15DowntimeCatchUp(t *testing.T) {
	e := newEnv(t, Options{})
	acct := e.account("mock", "")
	exp := time.Now().Add(time.Hour)
	due := e.f.Post(t, e.spec(acct))
	expired := e.f.Post(t, pubtest.PostSpec{Brand: e.brand, Accounts: []store.SocialAccount{acct}, ExpiresAt: &exp})
	e.publishNow(due)
	e.publishNow(expired)
	// The system was down for three days.
	e.f.Exec(t, "UPDATE publishing_jobs SET run_at = now() - interval '3 days'")
	e.f.Exec(t, "UPDATE posts SET expires_at = now() - interval '2 days' WHERE id = $1", expired.Post.ID)
	worker := e.restart()
	queue := &fakeQueue{}
	if _, err := worker.RecoverStale(e.ctx); err != nil {
		t.Fatal(err)
	}
	// Both are of one account, so they go out one after the other.
	for range 2 {
		if n, err := worker.Dispatch(e.ctx, queue); err != nil || n != 1 {
			t.Fatalf("dispatch after downtime: %d %v", n, err)
		}
		for _, id := range queue.take() {
			if err := worker.ProcessJob(e.ctx, id); err != nil {
				t.Fatal(err)
			}
		}
	}
	e.expectTarget(due.Targets[0].ID, StatusPublished)
	e.expectTarget(expired.Targets[0].ID, StatusExpired)
	if n, _ := worker.Dispatch(e.ctx, queue); n != 0 {
		t.Fatal("jobs dispatched twice")
	}
	if e.mock.PublishCalls(ProviderKey(due.Targets[0].ID)) != 1 || e.mock.PublishCalls(ProviderKey(expired.Targets[0].ID)) != 0 {
		t.Fatal("wrong provider calls after downtime")
	}
}

// Real providers are only called with ALLOW_REAL_PUBLISHING=true AND publish_mode=live.
func TestRealPublishingDisabledGuard(t *testing.T) {
	cases := []struct {
		name    string
		enabled bool
		mode    string
		want    string
	}{
		{"env flag off", false, "live", StatusFailed},
		{"validate_only account", true, "validate_only", StatusFailed},
		{"enabled and live", true, "live", StatusPublished},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stub := &stubProvider{key: social.Facebook}
			e := newEnv(t, Options{RealPublishingEnabled: c.enabled}, stub)
			acct := e.account(social.Facebook, c.mode)
			if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, acct.ID, "oauth2", social.Credential{AccessToken: "page-token-123"}); err != nil {
				t.Fatal(err)
			}
			p := e.f.Post(t, e.spec(acct))
			e.publishNow(p)
			e.process(p.Targets[0].ID)
			got := e.expectTarget(p.Targets[0].ID, c.want)
			pub, _ := stub.counts()
			if c.want == StatusFailed {
				if pub != 0 || deref(got.LastErrorCode) != CodeRealPublishingDisabled || deref(got.StatusReasonCode) != "real_publishing_disabled" {
					t.Fatalf("guard: publishes=%d code=%s reason=%s", pub, deref(got.LastErrorCode), deref(got.StatusReason))
				}
				return
			}
			if pub != 1 {
				t.Fatalf("publishes %d", pub)
			}
		})
	}
}

// Retryable failures back off exponentially and end in the dead letter after max_attempts.
func TestDeadLetterAfterMaxAttempts(t *testing.T) {
	e := newEnv(t, Options{MaxAttempts: 3, BackoffBase: 30 * time.Second})
	acct := e.account("mock", "")
	p := e.f.Post(t, pubtest.PostSpec{Brand: e.brand, Accounts: []store.SocialAccount{acct}, Caption: "flaky #mock:retry=10"})
	tg := p.Targets[0]
	e.publishNow(p)
	for i := 1; i <= 3; i++ {
		before := time.Now()
		e.process(tg.ID)
		if i < 3 {
			e.expectTarget(tg.ID, StatusQueued)
			j := e.expectJob(tg.ID, JobRetryWait)
			ceiling := 30 * time.Second << (i - 1)
			if d := j.RunAt.Sub(before); d < 0 || d > ceiling+2*time.Second {
				t.Fatalf("attempt %d backoff %s outside [0, %s]", i, d, ceiling)
			}
			e.makeDue(tg.ID)
		}
	}
	got := e.expectTarget(tg.ID, StatusFailed)
	e.expectJob(tg.ID, JobDead)
	// The code and parameters are what clients show; status_reason is their English rendering.
	if deref(got.StatusReasonCode) != "retries_exhausted" || !strings.Contains(string(got.StatusReasonParams), `"max": 3`) ||
		!strings.Contains(deref(got.StatusReason), "after 3 attempts") {
		t.Fatalf("reason %s", deref(got.StatusReason))
	}
	dead, err := e.q.ListDeadJobs(e.ctx, store.ListDeadJobsParams{WorkspaceID: e.f.WorkspaceID})
	if err != nil || len(dead) != 1 {
		t.Fatalf("dead letter: %v %v", dead, err)
	}
	if e.mock.PublishCalls(ProviderKey(tg.ID)) != 3 {
		t.Fatalf("publish calls %d", e.mock.PublishCalls(ProviderKey(tg.ID)))
	}
}

// A queue pause/emergency stop blocks dispatch; resuming reschedules the held targets.
func TestQueuePauseAndResume(t *testing.T) {
	e := newEnv(t, Options{})
	acct := e.account("mock", "")
	p := e.f.Post(t, e.spec(acct))
	tg := p.Targets[0]
	e.publishNow(p)
	var pause store.QueuePause
	if err := e.tx(func(q *store.Queries) error {
		var err error
		if pause, err = q.CreateQueuePause(e.ctx, store.CreateQueuePauseParams{WorkspaceID: e.f.WorkspaceID, IsEmergency: true, Reason: "ข่าวผิด", PausedByType: "user"}); err != nil {
			return err
		}
		n, err := e.eng.ApplyPause(e.ctx, q, pause)
		if n != 1 {
			t.Errorf("paused %d targets", n)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	e.expectTarget(tg.ID, StatusPaused)
	e.expectPost(p.Post.ID, StatusPaused)
	e.process(tg.ID) // the job was already due: the worker re-checks the pause
	e.expectTarget(tg.ID, StatusPaused)
	e.expectJob(tg.ID, JobQueued)
	if e.mock.PublishCalls(ProviderKey(tg.ID)) != 0 {
		t.Fatal("published during emergency stop")
	}
	if err := e.tx(func(q *store.Queries) error {
		if _, err := q.ResumeQueuePause(e.ctx, store.ResumeQueuePauseParams{WorkspaceID: e.f.WorkspaceID, ID: pause.ID}); err != nil {
			return err
		}
		// As the API does it: the pause is read again, now marked resumed.
		resumed, err := q.GetQueuePause(e.ctx, store.GetQueuePauseParams{WorkspaceID: e.f.WorkspaceID, ID: pause.ID})
		if err != nil {
			return err
		}
		_, err = e.eng.ApplyResume(e.ctx, q, resumed)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	got := e.expectTarget(tg.ID, StatusScheduled)
	if got.ScheduledAt == nil || got.ScheduledAt.Before(time.Now().Add(-time.Minute)) {
		t.Fatalf("resumed at %v", got.ScheduledAt)
	}
	e.makeDue(tg.ID)
	e.process(tg.ID)
	e.expectTarget(tg.ID, StatusPublished)
}

// Schedule validates the posting rules and reports every violated target with stable codes.
func TestScheduleRejectsRuleViolations(t *testing.T) {
	e := newEnv(t, Options{})
	strict := e.f.Brand(t, "Strict", "") // default rules: 2h interval, reels 45m lead
	acct := e.f.Account(t, strict, "mock", "")
	reel := e.f.Post(t, pubtest.PostSpec{Brand: strict, Accounts: []store.SocialAccount{acct}, ContentKind: "reel", Format: "reel"})
	at := time.Now().Add(10 * time.Minute)
	err := e.tx(func(q *store.Queries) error {
		_, err := e.eng.Schedule(e.ctx, q, ScheduleInput{WorkspaceID: e.f.WorkspaceID, BrandID: strict.ID, PostID: reel.Post.ID, Mode: ModeAt, At: &at})
		return err
	})
	var he *httpx.Error
	if !errors.As(err, &he) || he.Status != 422 || he.Code != ErrCodeRuleViolation || he.Details[reel.Targets[0].ID.String()] != scheduling.CodeReelsLeadTime {
		t.Fatalf("schedule reel too early: %#v", err)
	}
	e.expectTarget(reel.Targets[0].ID, StatusApproved)
	// next_slot picks a compliant time instead.
	var out []TargetSchedule
	if err := e.tx(func(q *store.Queries) error {
		var err error
		out, err = e.eng.Schedule(e.ctx, q, ScheduleInput{WorkspaceID: e.f.WorkspaceID, BrandID: strict.ID, PostID: reel.Post.ID, Mode: ModeNextSlot})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ScheduledAt.Before(time.Now().Add(45*time.Minute)) {
		t.Fatalf("next slot %+v", out)
	}
	// An unapproved post cannot be scheduled when the brand requires approval.
	draft := e.f.Post(t, pubtest.PostSpec{Brand: strict, Accounts: []store.SocialAccount{acct}, Unapproved: true})
	err = e.tx(func(q *store.Queries) error {
		_, err := e.eng.PublishNow(e.ctx, q, ScheduleInput{WorkspaceID: e.f.WorkspaceID, BrandID: strict.ID, PostID: draft.Post.ID})
		return err
	})
	if !errors.As(err, &he) || he.Code != ErrCodeNotApproved {
		t.Fatalf("unapproved: %v", err)
	}
	// A post of another workspace is not found.
	err = e.tx(func(q *store.Queries) error {
		_, err := e.eng.PublishNow(e.ctx, q, ScheduleInput{WorkspaceID: uuid.New(), BrandID: strict.ID, PostID: reel.Post.ID})
		return err
	})
	if !errors.As(err, &he) || he.Status != 404 {
		t.Fatalf("cross workspace: %v", err)
	}
}

// The first comment failing does not fail the published post.
func TestFirstCommentFailureKeepsPostPublished(t *testing.T) {
	e := newEnv(t, Options{})
	acct := e.account("mock", "")
	p := e.f.Post(t, pubtest.PostSpec{Brand: e.brand, Accounts: []store.SocialAccount{acct}, Caption: "x #mock:comment-fail", FirstComment: "ลิงก์ในคอมเมนต์"})
	e.publishNow(p)
	e.process(p.Targets[0].ID)
	got := e.expectTarget(p.Targets[0].ID, StatusPublished)
	if deref(got.LastErrorCode) != CodeFirstCommentFailed {
		t.Fatalf("code %s", deref(got.LastErrorCode))
	}
	e.expectPost(p.Post.ID, StatusPublished)
}

func TestAggregateStatus(t *testing.T) {
	cases := []struct {
		in   []string
		want string
	}{
		{nil, ""},
		{[]string{StatusPublished, StatusPublished}, StatusPublished},
		{[]string{StatusPublished, StatusFailed}, StatusPartiallyPublished},
		{[]string{StatusPublished, StatusUnknown}, StatusPartiallyPublished},
		{[]string{StatusPublished, StatusCancelled}, StatusPublished},
		{[]string{StatusFailed, StatusFailed}, StatusFailed},
		{[]string{StatusFailed, StatusUnknown}, StatusUnknown},
		{[]string{StatusExpired, StatusExpired}, StatusExpired},
		{[]string{StatusCancelled, StatusCancelled}, StatusCancelled},
		{[]string{StatusProcessing, StatusPublished}, StatusProcessing},
		{[]string{StatusQueued, StatusPublished}, StatusQueued},
		{[]string{StatusScheduled, StatusPaused}, StatusScheduled},
		{[]string{StatusPaused}, StatusPaused},
		{[]string{StatusApproved}, ""},
	}
	for _, c := range cases {
		if got := AggregateStatus(c.in); got != c.want {
			t.Errorf("AggregateStatus(%v) = %q want %q", c.in, got, c.want)
		}
	}
}

func TestBackoffFullJitter(t *testing.T) {
	for attempt := 1; attempt <= 10; attempt++ {
		ceiling := min(30*time.Second<<(attempt-1), time.Hour)
		for range 50 {
			d := Backoff(attempt, 30*time.Second, time.Hour)
			if d < time.Second || d > ceiling {
				t.Fatalf("attempt %d: %s outside [1s, %s]", attempt, d, ceiling)
			}
		}
	}
}

func TestApprovalRequired(t *testing.T) {
	for raw, want := range map[string]bool{"": true, "{}": true, `{"mode":"manual","levels":1}`: true, `{"mode":"automatic"}`: false, `{"mode":"manual","levels":0}`: false} {
		if got := ApprovalRequired(json.RawMessage(raw)); got != want {
			t.Errorf("ApprovalRequired(%s) = %v", raw, got)
		}
	}
}

// A platform that only promises to recognise a repeated request was never asked whether the post exists. When the
// attempts run out the target must not be called unpublished: a person has to look, or they would send it twice.
func TestRepeatSafeUnknownNeverBecomesNotPublished(t *testing.T) {
	stub := &stubProvider{key: social.Facebook, publishErr: &social.Error{Kind: social.Unknown, Code: "timeout", Message: "no response"},
		reconcile: social.ReconcileResult{Definitive: true, RepeatSafe: true}}
	e := newEnv(t, Options{RealPublishingEnabled: true}, stub)
	acct := e.account(social.Facebook, "live")
	if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, acct.ID, "oauth2", social.Credential{AccessToken: "tok-123456"}); err != nil {
		t.Fatal(err)
	}
	p := e.f.Post(t, e.spec(acct))
	id := p.Targets[0].ID
	e.publishNow(p)
	e.process(id)
	e.expectTarget(id, StatusUnknown)
	if job := e.job(id); job.RunAt.Sub(job.UpdatedAt) < 10*time.Second {
		t.Fatalf("the repeat is due at once: %s after %s", job.RunAt, job.UpdatedAt)
	}
	for range 20 {
		if e.job(id).Status == JobFailed {
			break
		}
		e.makeDue(id)
		e.process(id)
	}
	got := e.expectTarget(id, StatusUnknown)
	if deref(got.LastErrorCode) != CodeReconcileInconclusive {
		t.Fatalf("code %s", deref(got.LastErrorCode))
	}
	if pub, _ := stub.counts(); pub != int(e.job(id).MaxAttempts) {
		t.Fatalf("%d sends, want every attempt used", pub)
	}
}

// While an answer is lost the post may be online. Until a platform or a person settles it, no other end than
// "published" may be recorded, and nothing that would let it be sent again.
func TestLostAnswerStaysUnknownUntilSettled(t *testing.T) {
	setup := func(t *testing.T) (*env, *stubProvider, uuid.UUID, uuid.UUID) {
		stub := &stubProvider{key: social.Facebook, publishErr: &social.Error{Kind: social.Unknown, Code: "timeout", Message: "no response"},
			reconcile: social.ReconcileResult{Definitive: true, RepeatSafe: true}}
		e := newEnv(t, Options{RealPublishingEnabled: true}, stub)
		acct := e.account(social.Facebook, "live")
		if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, acct.ID, "oauth2", social.Credential{AccessToken: "tok-123456"}); err != nil {
			t.Fatal(err)
		}
		p := e.f.Post(t, e.spec(acct))
		id := p.Targets[0].ID
		e.publishNow(p)
		e.process(id)
		e.expectTarget(id, StatusUnknown)
		e.expectJob(id, JobRetryWait)
		return e, stub, id, p.Post.ID
	}
	repeat := func(e *env, id uuid.UUID) {
		for range 20 {
			if s := e.job(id).Status; s != JobRetryWait && s != JobQueued {
				return
			}
			e.makeDue(id)
			e.process(id)
		}
	}
	t.Run("cancel is refused while the repeat waits", func(t *testing.T) {
		e, _, id, _ := setup(t)
		if err := e.tx(func(q *store.Queries) error {
			return e.eng.CancelTargets(e.ctx, q, e.f.WorkspaceID, []uuid.UUID{id}, "")
		}); err == nil {
			t.Fatal("cancelled a post that may be online")
		}
	})
	for name, after := range map[string]*social.Error{
		"then unavailable until the attempts run out": {Kind: social.Retryable, Code: "unavailable", Message: "503"},
		"then refused":       {Kind: social.Permanent, Code: "rejected", Message: "422"},
		"then token refused": {Kind: social.AuthExpired, Code: "token_expired", Message: "401"},
	} {
		t.Run(name, func(t *testing.T) {
			e, stub, id, _ := setup(t)
			stub.mu.Lock()
			stub.publishErr = after
			stub.mu.Unlock()
			repeat(e, id)
			e.expectTarget(id, StatusUnknown)
		})
	}
	t.Run("then expired", func(t *testing.T) {
		e, _, id, postID := setup(t)
		e.f.Exec(t, "UPDATE posts SET expires_at = now() - interval '1 minute', strict_expiry = true WHERE id = $1", postID)
		repeat(e, id)
		e.expectTarget(id, StatusUnknown)
	})
	t.Run("a later success settles it", func(t *testing.T) {
		e, stub, id, _ := setup(t)
		stub.mu.Lock()
		stub.publishErr = nil
		stub.mu.Unlock()
		e.makeDue(id)
		e.process(id)
		e.expectTarget(id, StatusPublished)
	})
}

// After an update that puts texts together differently, the platform's list is searched for a text that was never sent:
// a missing post must not be sent again.
func TestAMissingPostIsNotSentAgainWhenItsTextChanged(t *testing.T) {
	for name, tc := range map[string]struct {
		changed   bool
		want      string
		publishes int
	}{"the same text": {false, StatusPublished, 2}, "another text": {true, StatusUnknown, 1}} {
		t.Run(name, func(t *testing.T) {
			stub := &stubProvider{key: social.Facebook, publishErr: &social.Error{Kind: social.Unknown, Code: "timeout", Message: "no response"},
				reconcile: social.ReconcileResult{Definitive: true, Listed: true}}
			e := newEnv(t, Options{RealPublishingEnabled: true, ReconcileSettle: time.Hour, ReconcileListedLimit: 24 * time.Hour}, stub)
			acct := e.account(social.Facebook, "live")
			if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, acct.ID, "oauth2", social.Credential{AccessToken: "tok-123456"}); err != nil {
				t.Fatal(err)
			}
			p := e.f.Post(t, e.spec(acct))
			id := p.Targets[0].ID
			e.publishNow(p)
			e.process(id)
			e.expectTarget(id, StatusUnknown)
			if tc.changed {
				e.f.Exec(t, "UPDATE publishing_attempts SET request_hash = '\\x01' WHERE publishing_job_id = (SELECT id FROM publishing_jobs WHERE post_target_id = $1)", id)
			}
			e.f.Exec(t, "UPDATE publishing_attempts SET started_at = started_at - interval '2 hours', finished_at = finished_at - interval '2 hours' WHERE publishing_job_id = (SELECT id FROM publishing_jobs WHERE post_target_id = $1)", id)
			stub.mu.Lock()
			stub.publishErr = nil
			stub.mu.Unlock()
			for range 4 {
				if s := e.job(id).Status; s != JobRetryWait && s != JobQueued {
					break
				}
				e.makeDue(id)
				e.process(id)
			}
			e.expectTarget(id, tc.want)
			if n, _ := stub.counts(); n != tc.publishes {
				t.Fatalf("sent %d times, want %d", n, tc.publishes)
			}
		})
	}
}

// A post found after a lost answer keeps the time it went out, not the time it was found.
func TestAFoundPostKeepsItsOwnTime(t *testing.T) {
	e := newEnv(t, Options{})
	acct := e.account("mock", "")
	p := e.f.Post(t, pubtest.PostSpec{Brand: e.brand, Accounts: []store.SocialAccount{acct}, Caption: "x #mock:timeout"})
	tg := p.Targets[0]
	e.publishNow(p)
	before := time.Now()
	e.process(tg.ID)
	got := e.expectTarget(tg.ID, StatusPublished)
	a := attempts(e, tg.ID)
	if got.PublishedAt == nil || !got.PublishedAt.Equal(a[0].StartedAt) || a[0].StartedAt.Before(before.Add(-time.Minute)) {
		t.Fatal(got.PublishedAt, a[0].StartedAt)
	}
}
