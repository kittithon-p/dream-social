// Command seed fills an empty performance database with a large, made-up data set (development only).
//
//	go run ./scripts/perf/seed
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/auth"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace"
	"github.com/kittithon-p/dream-social/scripts/perf/perfdb"
)

//go:embed seed.sql
var seedSQL string

// password of every seeded user; the database never leaves this machine.
const password = "Perf-Password-2026" //nolint:gosec // G101: made-up test data

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	ctx := context.Background()
	url := os.Getenv("PERF_DATABASE_URL")
	if url == "" {
		url = perfdb.Default
	}
	pool, err := perfdb.Open(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	if _, err := db.MigrateUp(ctx, pool); err != nil {
		return err
	}
	hash, err := security.HashPassword(context.Background(), password)
	if err != nil {
		return err
	}
	var ws, owner, manager, limited uuid.UUID
	err = db.InTx(ctx, pool, func(q *store.Queries) error {
		if n, err := q.CountUsers(ctx); err != nil {
			return err
		} else if n > 0 {
			return fmt.Errorf("the database already has users: drop it and create it again")
		}
		now := time.Now()
		user := func(email string) (uuid.UUID, error) {
			u, err := q.CreateUser(ctx, store.CreateUserParams{Email: email, PasswordHash: &hash, DisplayName: email, Locale: "en", Timezone: "Asia/Bangkok",
				EmailVerifiedAt: &now, PasswordChangedAt: &now})
			return u.ID, err
		}
		if owner, err = user("owner@example.com"); err != nil {
			return err
		}
		if manager, err = user("manager@example.com"); err != nil {
			return err
		}
		if limited, err = user("limited@example.com"); err != nil {
			return err
		}
		w, err := auth.CreateWorkspaceWithOwner(ctx, q, "Performance", "performance", "Asia/Bangkok", "en", owner)
		ws = w.ID
		return err
	})
	if err != nil {
		return err
	}
	rules, err := json.Marshal(workspace.DefaultPublishingRules())
	if err != nil {
		return err
	}
	policy, err := json.Marshal(workspace.DefaultApprovalPolicy())
	if err != nil {
		return err
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "CREATE TEMP TABLE cfg (ws uuid, owner_id uuid, manager_id uuid, limited_id uuid, rules jsonb, policy jsonb)"); err != nil {
		return err
	}
	if _, err := conn.Exec(ctx, "INSERT INTO cfg VALUES ($1, $2, $3, $4, $5, $6)", ws, owner, manager, limited, rules, policy); err != nil {
		return err
	}
	start := time.Now()
	// The simple protocol runs the whole file, which has many statements.
	if _, err := conn.Conn().PgConn().Exec(ctx, seedSQL).ReadAll(); err != nil {
		return fmt.Errorf("seed.sql: %w", err)
	}
	fmt.Printf("seeded workspace %s in %s; sign in as manager@example.com / %s\n", ws, time.Since(start).Round(time.Second), password)
	return nil
}
