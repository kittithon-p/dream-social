// Package testdb gives each test its own throw-away PostgreSQL database, migrated to the latest version. The migrations run
// once per server into a template database that every test copies, which is far cheaper than migrating for each test.
// It needs TEST_DATABASE_URL pointing at a LOCAL server (loopback only, never production); tests skip without it.
package testdb

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/db/migrations"
	"github.com/kittithon-p/dream-social/internal/platform/db"
)

// New creates, migrates and (on cleanup) drops a uniquely named database.
func New(t testing.TB) *pgxpool.Pool {
	t.Helper()
	admin := os.Getenv("TEST_DATABASE_URL")
	if admin == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	u, err := url.Parse(admin)
	if err != nil {
		t.Fatalf("TEST_DATABASE_URL: %v", err)
	}
	if ip := net.ParseIP(u.Hostname()); u.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback()) {
		t.Fatalf("TEST_DATABASE_URL must point at a loopback host, got %q", u.Hostname())
	}
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	name := "ds_test_" + hex.EncodeToString(b)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	conn, err := pgx.Connect(ctx, admin)
	if err != nil {
		t.Fatalf("connect admin: %v", err)
	}
	tmpl, err := template(ctx, conn, *u)
	if err != nil {
		t.Fatalf("template database: %v", err)
	}
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+name+" TEMPLATE "+tmpl); err != nil {
		t.Fatalf("create database: %v", err)
	}
	_ = conn.Close(ctx)
	u.Path = "/" + name
	pool, err := db.Connect(ctx, u.String())
	if err != nil {
		t.Fatalf("connect test db: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if c, err := pgx.Connect(ctx, admin); err == nil {
			_, _ = c.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
			_ = c.Close(ctx)
		}
	})
	return pool
}

// template returns a migrated database for the current migrations, creating it on first use. The name contains a hash of
// the migration files, so editing one gives a new template. An advisory lock keeps test processes from building it twice,
// and it gets its final name only when complete.
func template(ctx context.Context, admin *pgx.Conn, u url.URL) (string, error) {
	h := sha256.New()
	files, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		return "", err
	}
	for _, f := range files {
		body, err := migrations.FS.ReadFile(f)
		if err != nil {
			return "", err
		}
		_, _ = fmt.Fprintf(h, "%s %d\n", f, len(body))
		_, _ = h.Write(body)
	}
	name := "ds_tmpl_" + hex.EncodeToString(h.Sum(nil))[:16]
	if ok, err := exists(ctx, admin, name); ok || err != nil {
		return name, err
	}
	const lock = 7_266_311_001 // any constant shared by all test processes
	if _, err := admin.Exec(ctx, "SELECT pg_advisory_lock($1)", int64(lock)); err != nil {
		return "", err
	}
	defer func() { _, _ = admin.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock($1)", int64(lock)) }()
	if ok, err := exists(ctx, admin, name); ok || err != nil {
		return name, err
	}
	build := name + "_build"
	if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+build+" WITH (FORCE)"); err != nil {
		return "", err
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+build); err != nil {
		return "", err
	}
	u.Path = "/" + build
	pool, err := db.Connect(ctx, u.String())
	if err != nil {
		return "", err
	}
	_, err = db.MigrateUp(ctx, pool)
	pool.Close()
	if err != nil {
		return "", err
	}
	_, err = admin.Exec(ctx, "ALTER DATABASE "+build+" RENAME TO "+name)
	return name, err
}

func exists(ctx context.Context, admin *pgx.Conn, name string) (bool, error) {
	var ok bool
	err := admin.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", name).Scan(&ok)
	return ok, err
}
