// Command worker processes background jobs from Asynq (Redis): outbox events and publishing jobs. Job state lives in
// PostgreSQL; Redis only transports ids, so a Redis or worker restart never loses work (the scheduler re-relays
// unprocessed outbox events and recovers publishing jobs whose lease expired).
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
	"github.com/kittithon-p/dream-social/internal/jobs"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/health"
	"github.com/kittithon-p/dream-social/internal/platform/metrics"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	if err := hideProcess(); err != nil {
		return fmt.Errorf("protect process: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	rt, err := app.Bootstrap(ctx, "worker")
	if err != nil {
		return err
	}
	defer rt.Close()
	mailer, err := rt.Mailer()
	if err != nil {
		return err
	}
	// Storage, provider registry (mock only when ALLOW_MOCK_PROVIDER), media, notifier and publishing engine are built
	// exactly as in the api. Real providers only publish when ALLOW_REAL_PUBLISHING=true and publish_mode is "live".
	content, err := rt.BuildContent(ctx)
	if err != nil {
		return err
	}
	rt.Log.Info("publishing engine ready", "worker_id", content.Engine.WorkerID(), "providers", content.Registry.Keys(),
		"allow_real_publishing", rt.Cfg.Publishing.AllowRealPublishing)
	proc := &outbox.Processor{Pool: rt.Pool, Log: rt.Log, Handlers: jobs.Handlers(rt.Keys, mailer, content.Media, content.Integrations, content.Automation, content.Billing)}
	srv := asynq.NewServer(rt.RedisOpt, asynq.Config{
		Concurrency:     rt.Cfg.WorkerConcurrency,
		Queues:          rt.Cfg.WorkerQueues,
		ShutdownTimeout: 25 * time.Second,
		Logger:          asynqLogger{rt},
		RetryDelayFunc:  jobs.RetryDelay,
	})
	mux := asynq.NewServeMux()
	jobs.Register(mux, proc, content.Engine)

	m := metrics.New("worker")
	r := chi.NewRouter()
	r.Get("/healthz", health.Live)
	r.Get("/readyz", health.Ready(app.Version, health.Check{Name: "postgres", Fn: rt.Pool.Ping}, health.Check{Name: "redis", Fn: func(ctx context.Context) error { return rt.Redis.Ping(ctx).Err() }}))
	r.Method(http.MethodGet, "/metrics", m.Handler(rt.Cfg.MetricsToken))

	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		if err := srv.Start(mux); err != nil {
			return err
		}
		<-gctx.Done()
		srv.Shutdown()
		return nil
	})
	g.Go(func() error { return app.Serve(gctx, app.NewHTTPServer(rt.Cfg.WorkerAddr, r), rt.Log) })
	return g.Wait()
}

type asynqLogger struct{ rt *app.Runtime }

func (l asynqLogger) Debug(args ...any) { l.rt.Log.Debug(fmt.Sprint(args...)) }
func (l asynqLogger) Info(args ...any)  { l.rt.Log.Info(fmt.Sprint(args...)) }
func (l asynqLogger) Warn(args ...any)  { l.rt.Log.Warn(fmt.Sprint(args...)) }

// Asynq's text can hold a task's error: it stays in the local log, and the constant message is what error tracking sees.
func (l asynqLogger) Error(args ...any) { l.rt.Log.Error("asynq error", "detail", fmt.Sprint(args...)) }
func (l asynqLogger) Fatal(args ...any) {
	l.rt.Log.Error("asynq fatal error", "detail", fmt.Sprint(args...))
	os.Exit(1)
}
