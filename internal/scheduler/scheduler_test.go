package scheduler_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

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

// More jobs than pool connections must still all run: a lock connection taken from the shared pool would leave every
// job waiting for a second connection.
func TestJobsRunWhenThereAreMoreThanPoolConnections(t *testing.T) {
	cfg := testdb.New(t).Config()
	cfg.MaxConns = 2
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	const jobs = 8
	s := scheduler.New(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	var started, done sync.WaitGroup
	started.Add(jobs)
	done.Add(jobs)
	for i := range jobs {
		var once sync.Once
		s.Every(fmt.Sprintf("starvation_%d", i), time.Hour, func(ctx context.Context) error {
			once.Do(func() {
				started.Done()
				started.Wait() // every job holds its lock now
				if _, err := pool.Exec(ctx, "SELECT 1"); err != nil {
					t.Errorf("job query: %v", err)
				}
				done.Done()
			})
			return nil
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	stopped, finished := make(chan struct{}), make(chan struct{})
	go func() { s.Run(ctx); close(stopped) }()
	go func() { done.Wait(); close(finished) }()
	select {
	case <-finished:
	case <-time.After(15 * time.Second):
		t.Error("jobs starved each other of connections")
	}
	cancel()
	if !t.Failed() {
		<-stopped
	}
}
