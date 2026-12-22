package plans

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/store"
)

const usage = "usage: api plans list | set <code> --file plan.json | archive <code> | assign <workspace-slug> <code> | unassign <workspace-slug> | assign-unassigned <code> | usage <workspace-slug>"

// Command runs "api plans …". g may be nil: plans can be prepared before PLANS_ENABLED is switched on, and "usage"
// then shows what would apply.
func Command(ctx context.Context, pool *pgxpool.Pool, g *Guard, args []string, out io.Writer) error {
	if g == nil {
		g = &Guard{}
	}
	if len(args) == 0 {
		return errors.New(usage)
	}
	print := func(v any) error {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(v)
	}
	record := func(q *store.Queries, ws *uuid.UUID, action, target string) error {
		return audit.Record(ctx, q, "api plans", audit.Entry{WorkspaceID: ws, Action: action, TargetType: "plan", TargetID: target})
	}
	workspace := func(q *store.Queries, slug string) (uuid.UUID, error) {
		id, err := q.PlanWorkspaceBySlug(ctx, slug)
		if db.IsNotFound(err) {
			return id, fmt.Errorf("no workspace %q", slug)
		}
		return id, err
	}
	switch cmd, rest := args[0], args[1:]; {
	case cmd == "list" && len(rest) == 0:
		list, err := List(ctx, store.New(pool))
		if err != nil {
			return err
		}
		return print(list)
	case cmd == "set" && len(rest) == 3 && rest[1] == "--file":
		raw, err := os.ReadFile(rest[2])
		if err != nil {
			return err
		}
		var d Definition
		if err := json.Unmarshal(raw, &d); err != nil {
			return fmt.Errorf("%s: %w", rest[2], err)
		}
		return db.InTx(ctx, pool, func(q *store.Queries) error {
			info, err := Save(ctx, q, rest[0], d)
			if err != nil {
				return err
			}
			if err := record(q, nil, "plan.save", rest[0]); err != nil {
				return err
			}
			return print(info)
		})
	case cmd == "archive" && len(rest) == 1:
		return db.InTx(ctx, pool, func(q *store.Queries) error {
			n, err := q.PlanArchive(ctx, rest[0])
			if err == nil && n == 0 {
				return errNoPlan
			}
			if err != nil {
				return err
			}
			return record(q, nil, "plan.archive", rest[0])
		})
	case cmd == "assign" && len(rest) == 2:
		return db.InTx(ctx, pool, func(q *store.Queries) error {
			id, err := workspace(q, rest[0])
			if err != nil {
				return err
			}
			if err := Assign(ctx, q, id, rest[1]); err != nil {
				return err
			}
			return record(q, &id, "plan.assign", rest[1])
		})
	case cmd == "unassign" && len(rest) == 1:
		return db.InTx(ctx, pool, func(q *store.Queries) error {
			id, err := workspace(q, rest[0])
			if err != nil {
				return err
			}
			if _, err := q.PlanOverrideDelete(ctx, id); err != nil {
				return err
			}
			return record(q, &id, "plan.unassign", "")
		})
	case cmd == "assign-unassigned" && len(rest) == 1:
		return db.InTx(ctx, pool, func(q *store.Queries) error {
			p, err := q.PlanGet(ctx, rest[0])
			if db.IsNotFound(err) || (err == nil && p.ArchivedAt != nil) {
				return errNoPlan
			}
			if err != nil {
				return err
			}
			n, err := q.PlanAssignUnassigned(ctx, rest[0])
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintf(out, "%d workspace(s) now have plan %s\n", n, rest[0])
			return record(q, nil, "plan.assign_unassigned", rest[0])
		})
	case cmd == "usage" && len(rest) == 1:
		q := store.New(pool)
		id, err := workspace(q, rest[0])
		if err != nil {
			return err
		}
		o, err := g.Overview(ctx, q, id)
		if err != nil {
			return err
		}
		return print(o)
	}
	return errors.New(usage)
}
