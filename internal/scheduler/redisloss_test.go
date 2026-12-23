package scheduler_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"

	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/scheduler"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/testutil/testdb"
)

func TestEmptiedRedisGetsItsWaitingWorkBack(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	server := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: server.Addr()})
	defer func() { _ = rdb.Close() }()
	q := store.New(pool)
	id, err := outbox.Enqueue(ctx, q, nil, "email.send", map[string]string{}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	dispatched := func() {
		if err := q.MarkOutboxDispatched(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	relay := &outbox.Relay{Pool: pool}
	watch := scheduler.WatchRedis(rdb, slog.New(slog.NewTextHandler(io.Discard, nil)),
		func(ctx context.Context) (int64, error) { return relay.RequeueStale(ctx, -time.Hour) })
	status := func() string {
		ev, err := q.GetOutboxEvent(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return ev.Status
	}
	for _, step := range []struct {
		name  string
		flush bool
		want  string
	}{{"first start", false, "pending"}, {"nothing lost", false, "dispatched"}, {"emptied", true, "pending"}} {
		dispatched()
		if step.flush {
			server.FlushAll()
		}
		if err := watch(ctx); err != nil {
			t.Fatal(err)
		}
		if got := status(); got != step.want {
			t.Fatalf("%s: event %s, want %s", step.name, got, step.want)
		}
	}
}

// An e-mail being sent while Redis loses its data must not be queued again: it would arrive twice.
func TestEmailBeingSentIsNotQueuedTwice(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	server := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: server.Addr()})
	defer func() { _ = rdb.Close() }()
	q := store.New(pool)
	id, err := outbox.Enqueue(ctx, q, nil, outbox.TopicEmailSend, map[string]string{}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if err := q.MarkOutboxDispatched(ctx, id); err != nil {
		t.Fatal(err)
	}
	relay := &outbox.Relay{Pool: pool}
	watch := scheduler.WatchRedis(rdb, slog.New(slog.NewTextHandler(io.Discard, nil)),
		func(ctx context.Context) (int64, error) { return relay.RequeueStale(ctx, -time.Hour) })
	sends := 0
	proc := &outbox.Processor{Pool: pool, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Handlers: map[string]outbox.Handler{
		outbox.TopicEmailSend: func(ctx context.Context, _ store.OutboxEvent) error {
			sends++
			if err := watch(ctx); err != nil { // Redis is found empty while the message is on its way
				return err
			}
			ev, err := q.GetOutboxEvent(ctx, id)
			if err == nil && ev.Status != "dispatched" {
				t.Errorf("queued again while being sent: %s", ev.Status)
			}
			return err
		},
	}}
	payload, _ := json.Marshal(outbox.TaskPayload{EventID: id})
	if err := proc.ProcessTask(ctx, asynq.NewTask(outbox.TaskType, payload)); err != nil || sends != 1 {
		t.Fatalf("process: %v, %d sends", err, sends)
	}
}
