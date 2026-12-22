// Package db owns the PostgreSQL connection pool, migrations and transaction helper.
package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/kittithon-p/dream-social/db/migrations"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Connect opens a pgx pool and verifies connectivity. Sessions always run in UTC.
func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("db: parse DATABASE_URL: %w", err)
	}
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	cfg.ConnConfig.RuntimeParams["application_name"] = "dream-social"
	// pgx defaults to one connection per CPU (at least 4), which is too few on a small VPS.
	if cfg.MaxConns < 10 && !strings.Contains(url, "pool_max_conns") {
		cfg.MaxConns = 10
	}
	cfg.MaxConnIdleTime = 5 * time.Minute
	// Scan timestamptz as UTC so every API timestamp is RFC 3339 with "Z" regardless of the server's local zone.
	cfg.AfterConnect = func(_ context.Context, conn *pgx.Conn) error {
		conn.TypeMap().RegisterType(&pgtype.Type{Name: "timestamptz", OID: pgtype.TimestamptzOID, Codec: &pgtype.TimestamptzCodec{ScanLocation: time.UTC}})
		return nil
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("db: ping: %w", err)
	}
	return pool, nil
}

func provider(pool *pgxpool.Pool) (*goose.Provider, *sql.DB, error) {
	sqlDB := stdlib.OpenDBFromPool(pool)
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		_ = sqlDB.Close()
		return nil, nil, err
	}
	return p, sqlDB, nil
}

// MigrateUp applies all pending migrations and returns the resulting version.
func MigrateUp(ctx context.Context, pool *pgxpool.Pool) (int64, error) {
	p, sqlDB, err := provider(pool)
	if err != nil {
		return 0, err
	}
	defer func() { _ = sqlDB.Close() }()
	if _, err := p.Up(ctx); err != nil {
		return 0, fmt.Errorf("db: migrate up: %w", err)
	}
	return p.GetDBVersion(ctx)
}

// MigrateDown reverts exactly one migration.
func MigrateDown(ctx context.Context, pool *pgxpool.Pool) (int64, error) {
	p, sqlDB, err := provider(pool)
	if err != nil {
		return 0, err
	}
	defer func() { _ = sqlDB.Close() }()
	if _, err := p.Down(ctx); err != nil {
		return 0, fmt.Errorf("db: migrate down: %w", err)
	}
	return p.GetDBVersion(ctx)
}

// MigrationStatus reports applied/pending state per migration.
func MigrationStatus(ctx context.Context, pool *pgxpool.Pool) ([]*goose.MigrationStatus, error) {
	p, sqlDB, err := provider(pool)
	if err != nil {
		return nil, err
	}
	defer func() { _ = sqlDB.Close() }()
	return p.Status(ctx)
}

// InTx runs fn inside a transaction, committing when fn returns nil.
func InTx(ctx context.Context, pool *pgxpool.Pool, fn func(q *store.Queries) error) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return fn(store.New(tx)) })
}

// IsNotFound reports whether err means "no row".
func IsNotFound(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// IsUniqueViolation reports a unique_violation, optionally only for the named constraint/index.
func IsUniqueViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return false
	}
	return constraint == "" || pgErr.ConstraintName == constraint
}

// IsForeignKeyViolation reports a foreign_key_violation.
func IsForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}
