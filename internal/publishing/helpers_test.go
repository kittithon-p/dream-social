package publishing

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/publishing/pubtest"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/mock"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/testutil/testdb"
)

// env is one isolated database with a mock-provider engine.
type env struct {
	t     *testing.T
	ctx   context.Context
	f     *pubtest.Fixture
	q     *store.Queries
	mock  *mock.Provider
	keys  *security.Keyring
	eng   *Engine
	notes *recordingNotifier
	brand store.Brand
	deps  Deps
	opt   Options
}

type recordingNotifier struct {
	mu    sync.Mutex
	calls []string
}

func (n *recordingNotifier) PublishResult(_ context.Context, _ *store.Queries, _, _, _, _ uuid.UUID, status, _, _ string, _ map[string]any) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.calls = append(n.calls, status)
	return nil
}

func (n *recordingNotifier) statuses() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]string(nil), n.calls...)
}

func testKeyring(t *testing.T) *security.Keyring {
	k := make([]byte, 32)
	for i := range k {
		k[i] = byte(i + 1)
	}
	kr, err := security.NewKeyring(map[string][]byte{"k1": k}, "k1")
	if err != nil {
		t.Fatal(err)
	}
	return kr
}

func newEnv(t *testing.T, opt Options, extra ...social.Provider) *env {
	t.Helper()
	pool := testdb.New(t)
	f := pubtest.New(t, pool)
	m := mock.New()
	reg, err := social.NewRegistry(true, append([]social.Provider{m}, extra...)...)
	if err != nil {
		t.Fatal(err)
	}
	keys := testKeyring(t)
	notes := &recordingNotifier{}
	if opt.BackoffBase == 0 {
		opt.BackoffBase = 30 * time.Second
	}
	e := &env{t: t, ctx: context.Background(), f: f, q: f.Q, mock: m, keys: keys, notes: notes}
	e.deps = Deps{Pool: pool, Registry: reg, Credentials: KeyringCredentials{Keys: keys}, Notifier: notes, Log: slog.New(slog.DiscardHandler)}
	e.opt = opt
	e.eng = New(e.deps, opt)
	e.brand = f.Brand(t, "SunnyBooks", "")
	// Scenario tests publish several posts per account right away: relax the 2h interval (rule tests use their own brand).
	if _, err := f.Q.UpsertPostingRule(e.ctx, store.UpsertPostingRuleParams{WorkspaceID: f.WorkspaceID, BrandID: e.brand.ID, Timezone: "Asia/Bangkok",
		MinIntervalMinutes: 0, ReelsMinLeadMinutes: 45, DuplicateWindowDays: 30, BlockExpiredContent: true, Blackouts: json.RawMessage("[]"), Holidays: []pgtype.Date{}}); err != nil {
		t.Fatal(err)
	}
	return e
}

// restart returns a new engine (another worker process) sharing the database and providers.
func (e *env) restart() *Engine {
	opt := e.opt
	opt.WorkerID = ""
	return New(e.deps, opt)
}

func (e *env) spec(accounts ...store.SocialAccount) pubtest.PostSpec {
	return pubtest.PostSpec{Brand: e.brand, Accounts: accounts}
}

func (e *env) account(provider, mode string) store.SocialAccount {
	return e.f.Account(e.t, e.brand, provider, mode)
}

// tx runs fn in a transaction (what content-api does around every engine call).
func (e *env) tx(fn func(q *store.Queries) error) error {
	return pgx.BeginFunc(e.ctx, e.f.Pool, func(tx pgx.Tx) error { return fn(store.New(tx)) })
}

// publishNow queues every target of the post through the public API.
func (e *env) publishNow(p pubtest.Post) []TargetSchedule {
	e.t.Helper()
	var out []TargetSchedule
	if err := e.tx(func(q *store.Queries) error {
		var err error
		out, err = e.eng.PublishNow(e.ctx, q, ScheduleInput{WorkspaceID: p.Post.WorkspaceID, BrandID: p.Post.BrandID, PostID: p.Post.ID, ActorType: "user", ActorUserID: &e.f.UserID})
		return err
	}); err != nil {
		e.t.Fatalf("publish now: %v", err)
	}
	// run_at comes from this process's clock and Dispatch compares it with the database's: do not depend on the two agreeing.
	e.f.Exec(e.t, "UPDATE publishing_jobs SET run_at = now() - interval '1 second' WHERE post_target_id IN (SELECT id FROM post_targets WHERE post_id = $1) AND status = 'queued'", p.Post.ID)
	return out
}

func (e *env) job(targetID uuid.UUID) store.PublishingJob {
	e.t.Helper()
	jobs, err := e.q.ListJobsForTarget(e.ctx, targetID)
	if err != nil || len(jobs) == 0 {
		e.t.Fatalf("jobs for target: %v (%d)", err, len(jobs))
	}
	return jobs[0]
}

func (e *env) target(id uuid.UUID) store.PostTarget {
	e.t.Helper()
	t, err := e.q.GetPostTarget(e.ctx, id)
	if err != nil {
		e.t.Fatal(err)
	}
	return t
}

func (e *env) post(id uuid.UUID) store.Post {
	e.t.Helper()
	p, err := e.q.GetPost(e.ctx, store.GetPostParams{WorkspaceID: e.f.WorkspaceID, ID: id})
	if err != nil {
		e.t.Fatal(err)
	}
	return p
}

// process runs the worker handler for the job of a target (as the Asynq task would).
func (e *env) process(targetID uuid.UUID) {
	e.t.Helper()
	if err := e.eng.ProcessJob(e.ctx, e.job(targetID).ID); err != nil {
		e.t.Fatalf("process job: %v", err)
	}
}

// makeDue moves an open job's run_at into the past (instead of waiting for backoff).
func (e *env) makeDue(targetID uuid.UUID) {
	e.f.Exec(e.t, "UPDATE publishing_jobs SET run_at = now() - interval '1 second' WHERE post_target_id = $1 AND status IN ('queued','retry_wait')", targetID)
}

func (e *env) expectTarget(id uuid.UUID, status string) store.PostTarget {
	e.t.Helper()
	t := e.target(id)
	if t.Status != status {
		e.t.Fatalf("target status %s (reason %v, code %v), want %s", t.Status, deref(t.StatusReason), deref(t.LastErrorCode), status)
	}
	return t
}

func (e *env) expectJob(targetID uuid.UUID, status string) store.PublishingJob {
	e.t.Helper()
	j := e.job(targetID)
	if j.Status != status {
		e.t.Fatalf("job status %s (code %v), want %s", j.Status, deref(j.LastErrorCode), status)
	}
	return j
}

func (e *env) expectPost(id uuid.UUID, status string) {
	e.t.Helper()
	if p := e.post(id); p.Status != status {
		e.t.Fatalf("post status %s, want %s", p.Status, status)
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// fakeQueue records enqueued tasks (or fails) instead of talking to Redis.
type fakeQueue struct {
	mu    sync.Mutex
	tasks []uuid.UUID
	fail  bool
}

func (f *fakeQueue) EnqueueContext(_ context.Context, task *asynq.Task, _ ...asynq.Option) (*asynq.TaskInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return nil, errors.New("redis: connection refused")
	}
	var p TaskPayload
	if err := json.Unmarshal(task.Payload(), &p); err != nil {
		return nil, err
	}
	f.tasks = append(f.tasks, p.JobID)
	return &asynq.TaskInfo{ID: p.JobID.String()}, nil
}

func (f *fakeQueue) take() []uuid.UUID {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.tasks
	f.tasks = nil
	return out
}

// stubProvider is a scripted provider registered under a real provider key. It never touches the network; tests use
// it to exercise the real-provider paths (publishing guard, token refresh, inconclusive reconcile).
type stubProvider struct {
	key        string
	mu         sync.Mutex
	publishes  int
	refreshes  int
	validToken string
	publishErr error
	reconcile  social.ReconcileResult
	refreshFn  func(social.Credential) (social.Credential, error)
}

func (s *stubProvider) Key() string { return s.key }

func (s *stubProvider) Publish(_ context.Context, cred social.Credential, req social.PublishRequest) (social.PublishResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.publishes++
	if s.validToken != "" && cred.AccessToken != s.validToken {
		return social.PublishResult{}, &social.Error{Kind: social.AuthExpired, Code: "token_expired", Message: "stub: invalid token", HTTPStatus: 401}
	}
	if s.publishErr != nil {
		return social.PublishResult{}, s.publishErr
	}
	return social.PublishResult{ExternalID: "stub-" + req.IdempotencyKey, URL: "https://stub.invalid/p/" + req.IdempotencyKey, PublishedAt: time.Now()}, nil
}

func (s *stubProvider) Reconcile(context.Context, social.Credential, social.PublishRequest) (social.ReconcileResult, error) {
	return s.reconcile, nil
}

func (s *stubProvider) ValidateAccount(_ context.Context, _ social.Credential, a social.Account) (social.AccountInfo, error) {
	return social.AccountInfo{ExternalAccountID: a.ExternalAccountID}, nil
}

func (s *stubProvider) counts() (publishes, refreshes int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.publishes, s.refreshes
}

// refreshingStub adds social.Refresher.
type refreshingStub struct{ *stubProvider }

func (s refreshingStub) Refresh(_ context.Context, c social.Credential) (social.Credential, error) {
	s.mu.Lock()
	s.refreshes++
	fn := s.refreshFn
	s.mu.Unlock()
	return fn(c)
}
