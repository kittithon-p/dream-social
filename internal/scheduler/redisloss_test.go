package scheduler_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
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
