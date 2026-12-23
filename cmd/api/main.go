// Command api serves the REST API and runs database migrations.
//
//	api serve           start the HTTP server (default)
//	api migrate up      apply pending migrations
//	api migrate down    revert one migration
//	api migrate status  show migration state
//	api bootstrap       create the first owner + workspace (+ default brands) on an empty database
//	api healthcheck [u] probe an HTTP health endpoint (used by Docker healthchecks)
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/kittithon-p/dream-social/internal/app"
	"github.com/kittithon-p/dream-social/internal/auth"
	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/metrics"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/server"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cmd := "serve"
	if len(args) > 0 {
		cmd = args[0]
	}
	if cmd == "healthcheck" { // container probe: no config or database needed
		target := "http://127.0.0.1:8080/healthz"
		if len(args) > 1 {
			target = args[1]
		}
		return healthcheck(ctx, target)
	}
	rt, err := app.Bootstrap(ctx, "api")
	if err != nil {
		return err
	}
	defer rt.Close()
	switch cmd {
	case "serve":
		return serve(ctx, rt)
	case "migrate":
		sub := "up"
		if len(args) > 1 {
			sub = args[1]
		}
		return migrate(ctx, rt, sub)
	case "bootstrap":
		return bootstrap(ctx, rt, os.Getenv)
	case "users":
		return users(ctx, rt, args[1:])
	case "keys":
		return keys(ctx, rt, args[1:])
	case "plans":
		return plans.Command(ctx, rt.Pool, app.PlanGuard(rt.Cfg), args[1:], os.Stdout)
	default:
		return fmt.Errorf("unknown command %q (serve|migrate up|migrate down|migrate status|bootstrap|users reset-2fa <email>|keys rotate|plans …|healthcheck [url])", cmd)
	}
}

func serve(ctx context.Context, rt *app.Runtime) error {
	if os.Getenv("AUTO_MIGRATE") == "true" {
		if _, err := db.MigrateUp(ctx, rt.Pool); err != nil {
			return err
		}
	}
	var google auth.GoogleVerifier
	if rt.Cfg.Google.Enabled() {
		discoverCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		g, err := auth.NewOIDCGoogle(discoverCtx, rt.Cfg.Google.ClientID, rt.Cfg.Google.ClientSecret, rt.Cfg.AppURL.String()+"/api/v1/auth/google/callback")
		cancel()
		if err != nil {
			rt.Log.Error("google sign-in disabled: discovery failed", "err", err)
		} else {
			google = g
		}
	}
	content, err := rt.BuildContent(ctx)
	if err != nil {
		return err
	}
	h := server.New(server.Deps{Cfg: rt.Cfg, Pool: rt.Pool, Redis: rt.Redis, Keys: rt.Keys, Limiter: ratelimit.NewRedis(rt.Redis), Google: google,
		Log: rt.Log, Metrics: metrics.New("api"), Version: app.Version,
		MediaStore: content.Storage, Registry: content.Registry, Apps: content.Apps, Engine: posts.FromPublishing(content.Engine), TCAS: content.TCAS, AI: content.AI, Automation: content.Automation,
		Plans: app.PlanGuard(rt.Cfg), Billing: content.Billing})
	return app.Serve(ctx, app.NewHTTPServer(rt.Cfg.HTTPAddr, h), rt.Log)
}

func healthcheck(ctx context.Context, target string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil) //nolint:gosec // G704: operator-supplied probe URL inside the container
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req) //nolint:gosec // G704: see above
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s returned %d", target, res.StatusCode)
	}
	return nil
}

func migrate(ctx context.Context, rt *app.Runtime, sub string) error {
	switch sub {
	case "up":
		v, err := db.MigrateUp(ctx, rt.Pool)
		if err == nil {
			fmt.Println("database at version", v)
		}
		return err
	case "down":
		v, err := db.MigrateDown(ctx, rt.Pool)
		if err == nil {
			fmt.Println("database at version", v)
		}
		return err
	case "status":
		st, err := db.MigrationStatus(ctx, rt.Pool)
		if err != nil {
			return err
		}
		for _, s := range st {
			fmt.Printf("%05d  %-8s  %s\n", s.Source.Version, s.State, s.Source.Path)
		}
		return nil
	default:
		return fmt.Errorf("unknown migrate subcommand %q", sub)
	}
}
