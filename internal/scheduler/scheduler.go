// Package scheduler runs named periodic jobs guarded by PostgreSQL advisory locks (one runner cluster-wide per job).
package scheduler

import (
	"context"
	"hash/fnv"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/store"
)

type job struct {
	name     string
	interval time.Duration
	fn       func(ctx context.Context) error
}

// Scheduler owns a set of periodic jobs.
type Scheduler struct {
	pool *pgxpool.Pool
	log  *slog.Logger
	jobs []job

	locks *pgxpool.Pool // set by Run
}

// New returns an empty scheduler.
func New(pool *pgxpool.Pool, log *slog.Logger) *Scheduler { return &Scheduler{pool: pool, log: log} }

// Every registers fn to run every interval.
func (s *Scheduler) Every(name string, interval time.Duration, fn func(ctx context.Context) error) {
	s.jobs = append(s.jobs, job{name: name, interval: interval, fn: fn})
}

// Run blocks until ctx is cancelled.
//
// Every running job keeps one connection for its advisory lock. Those come from a separate pool with one connection per
// job: taken from the shared pool they could use it up, and every job would then wait for a second connection that none
// of them gives back.
func (s *Scheduler) Run(ctx context.Context) {
	cfg := s.pool.Config()
	cfg.MinConns, cfg.MinIdleConns, cfg.MaxConns = 0, 0, int32(max(len(s.jobs), 1)) //nolint:gosec // G115: a handful of jobs
	locks, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		s.log.Error("scheduler cannot open its lock pool", "err", err)
		return
	}
	defer locks.Close()
	s.locks = locks
	var wg sync.WaitGroup
	for _, j := range s.jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t := time.NewTicker(j.interval)
			defer t.Stop()
			for {
				s.tick(ctx, j)
				select {
				case <-ctx.Done():
					return
				case <-t.C:
				}
			}
		}()
	}
	wg.Wait()
}

// LockKey maps a job name to a stable advisory-lock key.
func LockKey(name string) int64 {
	h := fnv.New64a()
	h.Write([]byte("dream-social:" + name))
	return int64(h.Sum64()) //nolint:gosec // G115: wrap-around is intended; any stable 64-bit key works
}

// RunLocked runs fn only if this process wins the advisory lock for name; ran reports whether fn ran. It holds one
// connection of pool while fn runs, so fn should do its own work on another pool when many jobs run at once.
func RunLocked(ctx context.Context, pool *pgxpool.Pool, name string, timeout time.Duration, fn func(ctx context.Context) error) (ran bool, err error) {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return false, err
	}
	defer conn.Release()
	var got bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", LockKey(name)).Scan(&got); err != nil {
		return false, err
	}
	if !got {
		return false, nil
	}
	defer func() {
		_, _ = conn.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock($1)", LockKey(name))
	}()
	jobCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return true, fn(jobCtx)
}

func (s *Scheduler) tick(ctx context.Context, j job) {
	timeout := j.interval * 5
	if timeout < 30*time.Second {
		timeout = 30 * time.Second
	}
	if _, err := RunLocked(ctx, s.locks, j.name, timeout, j.fn); err != nil && ctx.Err() == nil {
		s.log.Error("scheduled job failed", "job", j.name, "err", err)
	}
}

// Retention deletes expired auth artefacts, idempotency keys, processed outbox rows and old audit logs.
func Retention(pool *pgxpool.Pool, auditRetention time.Duration, log *slog.Logger) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		q := store.New(pool)
		now := time.Now()
		sessions, err := q.DeleteExpiredSessions(ctx, now.Add(-7*24*time.Hour))
		if err != nil {
			return err
		}
		resets, err := q.DeleteExpiredResetTokens(ctx, now.Add(-24*time.Hour))
		if err != nil {
			return err
		}
		idem, err := q.DeleteExpiredIdempotencyKeys(ctx, now)
		if err != nil {
			return err
		}
		signups, err := q.DeleteExpiredPendingSignups(ctx, now)
		if err != nil {
			return err
		}
		before := now.Add(-7 * 24 * time.Hour)
		outboxRows, err := q.DeleteProcessedOutboxBefore(ctx, &before)
		if err != nil {
			return err
		}
		auditRows, err := q.DeleteAuditLogsBefore(ctx, now.Add(-auditRetention))
		if err != nil {
			return err
		}
		if sessions+resets+signups+idem+outboxRows+auditRows > 0 {
			log.Info("retention cleanup", "sessions", sessions, "reset_tokens", resets, "pending_signups", signups, "idempotency_keys", idem, "outbox", outboxRows, "audit_logs", auditRows)
		}
		return nil
	}
}
