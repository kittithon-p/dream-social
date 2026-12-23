// Command scheduler runs periodic work: relaying the transactional outbox to Asynq, re-queuing events lost in Redis,
// dispatching due publishing jobs, recovering stale ones, resuming expired queue pauses and data-retention cleanup.
// Every tick takes a PostgreSQL advisory lock, so several scheduler instances can run for availability without doing
// the same work twice.
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/hibiken/asynq"
	"golang.org/x/sync/errgroup"

	"github.com/kittithon-p/dream-social/internal/app"
	"github.com/kittithon-p/dream-social/internal/oauthserver"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/health"
	"github.com/kittithon-p/dream-social/internal/platform/metrics"
	"github.com/kittithon-p/dream-social/internal/scheduler"
	"github.com/kittithon-p/dream-social/internal/store"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	rt, err := app.Bootstrap(ctx, "scheduler")
	if err != nil {
		return err
	}
	defer rt.Close()
	client := asynq.NewClient(rt.RedisOpt)
	defer func() { _ = client.Close() }()
	relay := &outbox.Relay{Pool: rt.Pool, Queue: client, Log: rt.Log, BatchSize: 100, MaxAttempts: 20, TaskRetries: 8}
	sch := scheduler.New(rt.Pool, rt.Log)
	sch.Every("outbox_relay", 2*time.Second, func(ctx context.Context) error {
		_, err := relay.RelayOnce(ctx)
		return err
	})
	sch.Every("outbox_requeue_stale", 5*time.Minute, func(ctx context.Context) error {
		n, err := relay.RequeueStale(ctx, 30*time.Minute)
		if n > 0 {
			rt.Log.Warn("re-queued outbox events that were dispatched but never processed", "count", n)
		}
		return err
	})
	sch.Every("retention_cleanup", time.Hour, scheduler.Retention(rt.Pool, rt.Cfg.AuditRetention, rt.Log))
	oauthSvc := oauthserver.New(rt.Pool, oauthserver.Config{Issuer: rt.Cfg.AppURL.String()}, nil, nil)
	sch.Every("oauth_cleanup", time.Hour, func(ctx context.Context) error {
		n, err := oauthSvc.CleanupExpired(ctx)
		if n > 0 {
			rt.Log.Info("deleted expired OAuth codes and tokens", "count", n)
		}
		return err
	})
	// Publishing: dispatch due jobs to Asynq (5s), recover jobs whose worker lease expired (30s), resume expired queue
	// pauses (1m) and publishing-log retention (1h). The scheduler never publishes;
	// the only provider calls it makes are token refreshes and, when switched on, reading metrics.
	content, err := rt.BuildContent(ctx)
	if err != nil {
		return err
	}
	content.Engine.Periodic(sch, client)
	sch.Every("redis_loss", 10*time.Second, scheduler.WatchRedis(rt.Redis, rt.Log,
		// Every dispatched event, however recent: the cut-off lies ahead to allow for the database's clock.
		func(ctx context.Context) (int64, error) { return relay.RequeueStale(ctx, -time.Hour) },
		content.Engine.RequeueDispatched))
	sch.Every("media_purge", 5*time.Minute, content.Media.Purge)
	sch.Every("media_clean", 15*time.Second, content.Media.QueueCleaning)
	sch.Every("media_describe", time.Minute, content.Media.DescribeVideos)
	sch.Every("rss_poll", time.Minute, content.Integrations.PollDue)
	sch.Every("billing_reconcile", 24*time.Hour, content.Billing.Reconcile)
	sch.Every("analytics_collect", 15*time.Minute, func(ctx context.Context) error {
		_, err := content.Collector.CollectDue(ctx)
		return err
	})
	// Runs even when collection is off: platform terms limit how long stored numbers may be kept.
	sch.Every("analytics_cleanup", 24*time.Hour, func(ctx context.Context) error {
		n, err := content.Collector.CleanupExpired(ctx)
		if n > 0 {
			rt.Log.Info("deleted expired metric snapshots", "count", n)
		}
		return err
	})
	content.Automation.Deferred = true
	sch.Every("daily_digest", 5*time.Minute, func(ctx context.Context) error { return content.Notifier.SendDigests(ctx, time.Now()) })
	sch.Every("automation", time.Minute, content.Automation.Tick)
	sch.Every("post_series", time.Minute, content.Series.Tick)
	// A retired platform app nothing uses any more is removed with its secret.
	sch.Every("platform_app_purge", 24*time.Hour, store.New(rt.Pool).PurgeUnusedPlatformApps)
	if content.TCAS != nil {
		sch.Every("tcas_reminders", time.Minute, content.TCAS.Tick)
	}
	sch.Every("webhook_purge", 24*time.Hour, content.Integrations.Purge)
	if after := rt.Cfg.PauseAlertAfter; after > 0 {
		sch.Every("long_pause_alerts", 10*time.Minute, func(ctx context.Context) error { return content.Notifier.LongPauses(ctx, after, time.Now()) })
	}

	m := metrics.New("scheduler")
	r := chi.NewRouter()
	r.Get("/healthz", health.Live)
	r.Get("/readyz", health.Ready(app.Version, health.Check{Name: "postgres", Fn: rt.Pool.Ping}, health.Check{Name: "redis", Fn: func(ctx context.Context) error { return rt.Redis.Ping(ctx).Err() }}))
	r.Method(http.MethodGet, "/metrics", m.Handler(rt.Cfg.MetricsToken))

	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error { sch.Run(gctx); return nil })
	g.Go(func() error { return app.Serve(gctx, app.NewHTTPServer(rt.Cfg.SchedulerAddr, r), rt.Log) })
	return g.Wait()
}
