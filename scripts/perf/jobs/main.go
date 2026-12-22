// Command jobs times the scheduler's jobs against the performance database (development only). No worker runs, so
// nothing is published: dispatch only moves jobs to Redis, and the command puts them back afterwards.
//
//	go run ./scripts/perf/jobs        # needs the environment scripts/perf/jobs.sh sets
package main

import (
	"context"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/hibiken/asynq"

	"github.com/kittithon-p/dream-social/internal/app"
	"github.com/kittithon-p/dream-social/internal/oauthserver"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/scheduler"
	"github.com/kittithon-p/dream-social/scripts/perf/perfdb"
)

const runs = 7

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	ctx := context.Background()
	// Refuse anything but a local performance database before the application connects to it.
	guard, err := perfdb.Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	guard.Close()
	rt, err := app.Bootstrap(ctx, "perf")
	if err != nil {
		return err
	}
	defer rt.Close()
	if host := rt.Redis.Options().Addr; host != "127.0.0.1:55471" {
		return fmt.Errorf("refusing Redis at %s: use the one of the performance check", host)
	}
	content, err := rt.BuildContent(ctx)
	if err != nil {
		return err
	}
	client := asynq.NewClient(rt.RedisOpt)
	defer func() { _ = client.Close() }()

	exec := func(sql string, args ...any) error {
		_, err := rt.Pool.Exec(ctx, sql, args...)
		return err
	}
	// job runs prepare (not timed) and fn several times.
	job := func(name string, prepare, fn func(context.Context) error) error {
		var took []time.Duration
		for range runs {
			if prepare != nil {
				if err := prepare(ctx); err != nil {
					return fmt.Errorf("%s: prepare: %w", name, err)
				}
			}
			start := time.Now()
			if err := fn(ctx); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			took = append(took, time.Since(start))
		}
		slices.Sort(took)
		fmt.Printf("| %s | %.1f | %.1f |\n", name, float64(took[len(took)/2].Microseconds())/1000, float64(took[len(took)-1].Microseconds())/1000)
		return nil
	}

	// Put dispatched jobs back and make the next due ones.
	restore := func(context.Context) error {
		if err := rt.Redis.FlushDB(ctx).Err(); err != nil {
			return err
		}
		for _, sql := range []string{
			"UPDATE posts SET status = 'SCHEDULED' WHERE status = 'QUEUED'",
			"UPDATE post_targets SET status = 'SCHEDULED' WHERE status = 'QUEUED'",
			"UPDATE publishing_jobs SET status = 'queued', run_at = now() + interval '30 days', locked_by = NULL, locked_until = NULL, dispatched_at = NULL WHERE status IN ('queued', 'dispatched')",
		} {
			if err := exec(sql); err != nil {
				return err
			}
		}
		return nil
	}
	due := func(n int) func(context.Context) error {
		return func(ctx context.Context) error {
			if err := restore(ctx); err != nil {
				return err
			}
			return exec("UPDATE publishing_jobs SET run_at = now() WHERE id IN (SELECT id FROM publishing_jobs WHERE status = 'queued' ORDER BY id LIMIT $1)", n)
		}
	}
	dispatch := func(ctx context.Context) error {
		_, err := content.Engine.Dispatch(ctx, client)
		return err
	}
	relay := &outbox.Relay{Pool: rt.Pool, Queue: client, Log: rt.Log, BatchSize: 100, MaxAttempts: 20, TaskRetries: 8}
	relayOnce := func(ctx context.Context) error {
		_, err := relay.RelayOnce(ctx)
		return err
	}
	oauth := oauthserver.New(rt.Pool, oauthserver.Config{Issuer: rt.Cfg.AppURL.String()}, nil, nil)

	fmt.Println("| job | median ms | max ms |\n|---|---:|---:|")
	steps := []struct {
		name        string
		prepare, fn func(context.Context) error
	}{
		{"publishing_dispatch, nothing due", restore, dispatch},
		{"publishing_dispatch, 100 jobs due", due(100), dispatch},
		{"publishing_recover_stale", restore, func(ctx context.Context) error { _, err := content.Engine.RecoverStale(ctx); return err }},
		{"queue_pause_resume", nil, func(ctx context.Context) error { _, err := content.Engine.ResumeExpiredPauses(ctx); return err }},
		{"publishing_log_retention", nil, func(ctx context.Context) error { _, err := content.Engine.CleanupLogs(ctx); return err }},
		{"token_refresh", nil, content.Engine.MaintainTokens},
		{"outbox_relay, nothing pending", nil, relayOnce},
		{"outbox_relay, 100 events pending", func(context.Context) error {
			if err := rt.Redis.FlushDB(ctx).Err(); err != nil {
				return err
			}
			return exec("UPDATE outbox_events SET status = 'pending', available_at = now() WHERE id IN (SELECT id FROM outbox_events ORDER BY id LIMIT 100)")
		}, relayOnce},
		{"outbox_requeue_stale", nil, func(ctx context.Context) error { _, err := relay.RequeueStale(ctx, 30*time.Minute); return err }},
		{"rss_poll (no integration due)", nil, content.Integrations.PollDue},
		{"analytics_collect (collection off)", nil, func(ctx context.Context) error { _, err := content.Collector.CollectDue(ctx); return err }},
		{"analytics_cleanup", nil, func(ctx context.Context) error { _, err := content.Collector.CleanupExpired(ctx); return err }},
		{"automation (100 active rules)", nil, content.Automation.Tick},
		{"retention_cleanup", nil, scheduler.Retention(rt.Pool, rt.Cfg.AuditRetention, rt.Log)},
		{"oauth_cleanup", nil, func(ctx context.Context) error { _, err := oauth.CleanupExpired(ctx); return err }},
		{"webhook_purge", nil, content.Integrations.Purge},
	}
	for _, s := range steps {
		if err := job(s.name, s.prepare, s.fn); err != nil {
			fmt.Printf("| %v | error | |\n", err)
		}
	}
	return restore(ctx)
}
