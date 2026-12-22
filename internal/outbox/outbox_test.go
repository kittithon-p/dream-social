package outbox_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/hibiken/asynq"

	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/mail"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/testutil/testdb"
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

func keyring(t *testing.T) *security.Keyring {
	k, err := security.NewKeyring(map[string][]byte{"v1": bytes.Repeat([]byte{1}, 32)}, "v1")
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// fakeQueue records enqueued task ids and can simulate a Redis outage.
type fakeQueue struct {
	mu   sync.Mutex
	ids  []string
	down bool
	seen map[string]bool
}

func (f *fakeQueue) EnqueueContext(_ context.Context, task *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		return nil, errors.New("dial tcp: connection refused")
	}
	if f.seen == nil {
		f.seen = map[string]bool{}
	}
	var id string
	for _, o := range opts {
		if o.Type() == asynq.TaskIDOpt {
			id = o.Value().(string)
		}
	}
	if f.seen[id] {
		return nil, asynq.ErrTaskIDConflict
	}
	f.seen[id] = true
	f.ids = append(f.ids, id)
	return &asynq.TaskInfo{ID: id}, nil
}

func status(t *testing.T, q *store.Queries, ctx context.Context) map[string]int64 {
	t.Helper()
	rows, err := q.CountOutboxByStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int64{}
	for _, r := range rows {
		out[r.Status] = r.Total
	}
	return out
}

// Redis outage: enqueue fails, events stay pending in PostgreSQL with backoff, and are relayed once Redis is back.
func TestRelaySurvivesRedisOutage(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	q := store.New(pool)
	kr := keyring(t)
	for i := 0; i < 3; i++ {
		if err := outbox.EnqueueEmail(ctx, q, kr, nil, mail.Message{To: "a@example.com", Subject: "s", Body: "b"}); err != nil {
			t.Fatal(err)
		}
	}
	fq := &fakeQueue{down: true}
	relay := &outbox.Relay{Pool: pool, Queue: fq, Log: discard, BatchSize: 10, MaxAttempts: 5, TaskRetries: 3}
	if n, err := relay.RelayOnce(ctx); err != nil || n != 0 {
		t.Fatalf("relay during outage: n=%d err=%v", n, err)
	}
	if st := status(t, q, ctx); st["pending"] != 3 {
		t.Fatalf("after outage %v", st)
	}
	// Backoff moved available_at into the future; make them due again and bring Redis back.
	if _, err := pool.Exec(ctx, "UPDATE outbox_events SET available_at = now()"); err != nil {
		t.Fatal(err)
	}
	fq.down = false
	if n, err := relay.RelayOnce(ctx); err != nil || n != 3 {
		t.Fatalf("relay after recovery: n=%d err=%v", n, err)
	}
	if st := status(t, q, ctx); st["dispatched"] != 3 {
		t.Fatalf("after recovery %v", st)
	}
}

// Redis restart that loses queued tasks: dispatched-but-unprocessed events are re-queued and processed exactly once.
func TestRequeueLostTasksAndIdempotentProcessing(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	q := store.New(pool)
	kr := keyring(t)
	if err := outbox.EnqueueEmail(ctx, q, kr, nil, mail.Message{To: "a@example.com", Subject: "s", Body: "b"}); err != nil {
		t.Fatal(err)
	}
	fq := &fakeQueue{}
	relay := &outbox.Relay{Pool: pool, Queue: fq, Log: discard, BatchSize: 10, MaxAttempts: 5, TaskRetries: 3}
	if _, err := relay.RelayOnce(ctx); err != nil {
		t.Fatal(err)
	}
	// Simulate the task being lost (Redis flushed) and time passing.
	if _, err := pool.Exec(ctx, "UPDATE outbox_events SET dispatched_at = now() - interval '2 hours'"); err != nil {
		t.Fatal(err)
	}
	if n, err := relay.RequeueStale(ctx, 30*time.Minute); err != nil || n != 1 {
		t.Fatalf("requeue: n=%d err=%v", n, err)
	}
	fq.seen = nil // new Redis instance has no memory of the task id
	if n, err := relay.RelayOnce(ctx); err != nil || n != 1 {
		t.Fatalf("re-relay: n=%d err=%v", n, err)
	}
	if len(fq.ids) != 2 || fq.ids[0] != fq.ids[1] {
		t.Fatalf("task ids %v: the re-relayed task must reuse the event id", fq.ids)
	}
	// Both deliveries reach the worker: the handler runs once, the duplicate is skipped.
	var sends atomic.Int32
	sender := &countingSender{n: &sends}
	proc := &outbox.Processor{Pool: pool, Log: discard, Handlers: map[string]outbox.Handler{
		outbox.TopicEmailSend: func(ctx context.Context, ev store.OutboxEvent) error {
			m, err := outbox.DecodeEmail(kr, ev.Payload)
			if err != nil {
				return err
			}
			return sender.Send(ctx, m)
		},
	}}
	payload := []byte(`{"event_id":"` + fq.ids[0] + `"}`)
	for i := 0; i < 2; i++ {
		if err := proc.ProcessTask(ctx, asynq.NewTask(outbox.TaskType, payload)); err != nil {
			t.Fatal(err)
		}
	}
	if sends.Load() != 1 {
		t.Fatalf("email sent %d times, want 1", sends.Load())
	}
	if st := status(t, q, ctx); st["processed"] != 1 {
		t.Fatalf("status %v", st)
	}
}

// Two relays running at once (e.g. two scheduler instances) never dispatch the same event twice.
func TestConcurrentRelaysDoNotDoubleDispatch(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	q := store.New(pool)
	for i := 0; i < 50; i++ {
		if _, err := outbox.Enqueue(ctx, q, nil, "test.topic", map[string]int{"i": i}, time.Time{}); err != nil {
			t.Fatal(err)
		}
	}
	fq := &fakeQueue{}
	var wg sync.WaitGroup
	var total atomic.Int64
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			relay := &outbox.Relay{Pool: pool, Queue: fq, Log: discard, BatchSize: 7, MaxAttempts: 5, TaskRetries: 3}
			for {
				n, err := relay.RelayOnce(ctx)
				if err != nil {
					t.Error(err)
					return
				}
				if n == 0 {
					return
				}
				total.Add(int64(n))
			}
		}()
	}
	wg.Wait()
	if total.Load() != 50 || len(fq.ids) != 50 {
		t.Fatalf("dispatched %d, enqueued %d tasks; want 50 each", total.Load(), len(fq.ids))
	}
}

func TestFailedEventGoesDeadAfterMaxRetries(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	q := store.New(pool)
	id, err := outbox.Enqueue(ctx, q, nil, "unknown.topic", map[string]int{}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	proc := &outbox.Processor{Pool: pool, Log: discard, Handlers: map[string]outbox.Handler{}}
	err = proc.ProcessTask(ctx, asynq.NewTask(outbox.TaskType, []byte(`{"event_id":"`+id.String()+`"}`)))
	if !errors.Is(err, asynq.SkipRetry) {
		t.Fatalf("err = %v, want SkipRetry", err)
	}
	if st := status(t, q, ctx); st["dead"] != 1 {
		t.Fatalf("status %v", st)
	}
}

// End-to-end through a real Asynq client/server on an in-memory Redis.
func TestAsynqRoundTrip(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	q := store.New(pool)
	kr := keyring(t)
	mr := miniredis.RunT(t)
	opt := asynq.RedisClientOpt{Addr: mr.Addr()}
	client := asynq.NewClient(opt)
	defer func() { _ = client.Close() }()
	if err := outbox.EnqueueEmail(ctx, q, kr, nil, mail.Message{To: "thai@example.com", Subject: "ทดสอบ", Body: "สวัสดี"}); err != nil {
		t.Fatal(err)
	}
	relay := &outbox.Relay{Pool: pool, Queue: client, Log: discard, BatchSize: 10, MaxAttempts: 5, TaskRetries: 3}
	if n, err := relay.RelayOnce(ctx); err != nil || n != 1 {
		t.Fatalf("relay n=%d err=%v", n, err)
	}
	mem := &mail.Memory{}
	srv := asynq.NewServer(opt, asynq.Config{Concurrency: 2, Queues: map[string]int{"critical": 1, "default": 1}, Logger: nopLogger{}})
	mux := asynq.NewServeMux()
	proc := &outbox.Processor{Pool: pool, Log: discard, Handlers: map[string]outbox.Handler{
		outbox.TopicEmailSend: func(ctx context.Context, ev store.OutboxEvent) error {
			m, err := outbox.DecodeEmail(kr, ev.Payload)
			if err != nil {
				return err
			}
			return mem.Send(ctx, m)
		},
	}}
	mux.HandleFunc(outbox.TaskType, proc.ProcessTask)
	if err := srv.Start(mux); err != nil {
		t.Fatal(err)
	}
	defer srv.Shutdown()
	deadline := time.Now().Add(15 * time.Second)
	for len(mem.Sent()) == 0 && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if sent := mem.Sent(); len(sent) != 1 || sent[0].Subject != "ทดสอบ" {
		t.Fatalf("sent = %+v", sent)
	}
}

type countingSender struct{ n *atomic.Int32 }

func (c *countingSender) Send(context.Context, mail.Message) error { c.n.Add(1); return nil }

type nopLogger struct{}

func (nopLogger) Debug(...any) {}
func (nopLogger) Info(...any)  {}
func (nopLogger) Warn(...any)  {}
func (nopLogger) Error(...any) {}
func (nopLogger) Fatal(...any) {}

// However many webhook deliveries are waiting, an e-mail queued after them goes out in the next pass, and a webhook
// task leaves no finished copy behind that would stop the same event from being queued again.
func TestWaitingWebhooksDoNotDelayEmail(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	q := store.New(pool)
	for range 300 {
		if _, err := outbox.Enqueue(ctx, q, nil, "webhook.deliver", map[string]any{}, time.Time{}); err != nil {
			t.Fatal(err)
		}
	}
	mailID, err := outbox.Enqueue(ctx, q, nil, outbox.TopicEmailSend, map[string]any{}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	queue := &fakeQueue{}
	relay := &outbox.Relay{Pool: pool, Queue: queue, Log: discard, BatchSize: 100, MaxAttempts: 20, TaskRetries: 8}
	n, err := relay.RelayOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(queue.ids, mailID.String()) || n != 21 {
		t.Fatalf("%d relayed; e-mail included: %v", n, slices.Contains(queue.ids, mailID.String()))
	}
}

func TestBackoffGrowsAndIsBounded(t *testing.T) {
	for n, base := range map[int]time.Duration{-1: 10 * time.Second, 0: 10 * time.Second, 2: 40 * time.Second, 6: 10 * time.Minute, 99: 10 * time.Minute} {
		if d := outbox.Backoff(n); d < base || d >= base+base/4 {
			t.Errorf("Backoff(%d) = %s", n, d)
		}
	}
}
