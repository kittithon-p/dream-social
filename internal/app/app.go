// Package app wires shared process bootstrap (config, logger, database, Redis, keyring) for every binary.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	netmail "net/mail"
	"os"
	"time"

	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/kittithon-p/dream-social/internal/branding"
	"github.com/kittithon-p/dream-social/internal/config"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/errtrack"
	"github.com/kittithon-p/dream-social/internal/platform/logging"
	"github.com/kittithon-p/dream-social/internal/platform/mail"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/platform/tracing"
)

// Version is set at build time with -ldflags "-X github.com/kittithon-p/dream-social/internal/app.Version=...".
var Version = "dev"

// Runtime holds the resources shared by api, worker and scheduler.
type Runtime struct {
	Cfg      *config.Config
	Log      *slog.Logger
	Pool     *pgxpool.Pool
	Redis    *redis.Client
	RedisOpt asynq.RedisConnOpt
	Keys     *security.Keyring

	stopTelemetry func()
}

// Bootstrap loads configuration and connects to PostgreSQL and Redis.
func Bootstrap(ctx context.Context, service string) (*Runtime, error) {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	local := logging.New(os.Stdout, cfg.LogFormat, cfg.LogLevel, service)
	reporter, err := errtrack.New(os.Getenv, service, Version, local)
	if err != nil {
		return nil, err
	}
	brand, err := branding.Load(os.Getenv, nil)
	if err != nil {
		return nil, fmt.Errorf("branding: %w", err)
	}
	branding.Set(brand)
	log := reporter.Logger(local) // error records are reported too, when SENTRY_DSN is set
	slog.SetDefault(log)
	stopTracing, err := tracing.Setup(ctx, os.Getenv, service, Version, local)
	if err != nil {
		return nil, err
	}
	keys, err := security.NewKeyring(cfg.EncryptionKeys, cfg.EncryptionActiveKey)
	if err != nil {
		return nil, err
	}
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	redisOpts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("REDIS_URL: %w", err)
	}
	asynqOpt, err := asynq.ParseRedisURI(cfg.RedisURL)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("REDIS_URL: %w", err)
	}
	return &Runtime{Cfg: cfg, Log: log, Pool: pool, Redis: redis.NewClient(redisOpts), RedisOpt: asynqOpt, Keys: keys,
		stopTelemetry: func() { stopTracing(); reporter.Close() }}, nil
}

// Close releases connections.
func (rt *Runtime) Close() {
	_ = rt.Redis.Close()
	rt.Pool.Close()
	if rt.stopTelemetry != nil {
		rt.stopTelemetry() // last: it sends what is still queued, for a few seconds at most
	}
}

// Mailer builds the configured mail sender.
func (rt *Runtime) Mailer() (mail.Sender, error) {
	if rt.Cfg.Mail.Driver == "memory" {
		return &mail.Memory{}, nil
	}
	m := rt.Cfg.Mail
	brand := branding.Current()
	return mail.NewSMTP(mail.SMTPConfig{From: sender(m.From, brand), Footer: brand.MailFooter, Host: m.Host, Port: m.Port, Username: m.Username, Password: m.Password, TLSMode: m.TLSMode})
}

// Serve runs srv until ctx is cancelled, then shuts down gracefully.
func Serve(ctx context.Context, srv *http.Server, log *slog.Logger) error {
	errCh := make(chan error, 1)
	go func() {
		log.Info("http listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	log.Info("http shutting down")
	return srv.Shutdown(shutdownCtx)
}

// NewHTTPServer returns a server with conservative timeouts.
func NewHTTPServer(addr string, h http.Handler) *http.Server {
	return &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 60 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 120 * time.Second, MaxHeaderBytes: 1 << 20}
}

// sender puts the brand's name on the From address: always when the operator chose one, else only when the address
// has no name of its own.
func sender(from string, brand branding.Brand) string {
	address, err := netmail.ParseAddress(from)
	if err != nil || (address.Name != "" && !brand.Custom()) {
		return from // NewSMTP reports a bad address
	}
	address.Name = brand.SenderName()
	return address.String()
}
