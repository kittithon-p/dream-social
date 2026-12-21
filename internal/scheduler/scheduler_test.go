package scheduler_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/scheduler"
	"github.com/kittithon-p/dream-social/internal/testutil/testdb"
)

// While one scheduler instance holds a job's advisory lock, every other instance skips the job (mutual exclusion
// across processes). The guarantee is "never concurrently", not "once per tick": jobs must be idempotent.
func TestAdvisoryLockGivesMutualExclusion(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	inside, release := make(chan struct{}), make(chan struct{})
	holderDone := make(chan error, 1)
	go func() {
		ran, err := scheduler.RunLocked(ctx, pool, "outbox_relay", 30*time.Second, func(context.Context) error {
			close(inside)
			<-release
			return nil
		})
		if err == nil && !ran {
			t.Error("first instance did not get the lock")
		}
		holderDone <- err
	}()
	<-inside

	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ran, err := scheduler.RunLocked(ctx, pool, "outbox_relay", time.Second, func(context.Context) error {
				t.Error("a second instance entered the critical section while the lock was held")
				return nil
			})
			if err != nil || ran {
				t.Errorf("contender: ran=%v err=%v, want skipped", ran, err)
			}
		}()
	}
	wg.Wait()

	// A different job name is independent.
	if ran, err := scheduler.RunLocked(ctx, pool, "retention_cleanup", time.Second, func(context.Context) error { return nil }); err != nil || !ran {
		t.Fatalf("other job blocked: ran=%v err=%v", ran, err)
	}

	close(release)
	if err := <-holderDone; err != nil {
		t.Fatal(err)
	}
	// The lock is released afterwards (also when the holder's connection returns to the pool).
	if ran, err := scheduler.RunLocked(ctx, pool, "outbox_relay", time.Second, func(context.Context) error { return nil }); err != nil || !ran {
		t.Fatalf("lock not released: ran=%v err=%v", ran, err)
	}
}
