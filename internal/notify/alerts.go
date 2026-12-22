package notify

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
)

// queueAlert tells everybody who may control the queue of brand (the whole workspace when nil).
func (n *Notifier) queueAlert(ctx context.Context, q *store.Queries, workspaceID uuid.UUID, brandID *uuid.UUID, severity, code string, params map[string]any) error {
	brand := uuid.Nil
	if brandID != nil {
		brand = *brandID
	}
	users, err := Members(ctx, q, workspaceID, brand, rbac.PermQueueControl)
	if err != nil {
		return err
	}
	_, err = n.Send(ctx, q, Message{WorkspaceID: workspaceID, BrandID: brandID, Type: "system", Severity: severity, Code: code, Params: params, LinkPath: "/queue"}, users)
	return err
}

// EmergencyStop tells the queue controllers, in the app and by e-mail, that publishing was stopped. Call it in the
// transaction that creates the stop.
func (n *Notifier) EmergencyStop(ctx context.Context, q *store.Queries, workspaceID uuid.UUID, brandID *uuid.UUID, by, note string) error {
	if n == nil {
		return nil
	}
	return n.queueAlert(ctx, q, workspaceID, brandID, SeverityCritical, "emergency_stop", map[string]any{"name": by, "detail": note})
}

// PostsOverdue tells the queue controllers how many posts are too late to go out by themselves.
func (n *Notifier) PostsOverdue(ctx context.Context, q *store.Queries, workspaceID, brandID uuid.UUID, count int) error {
	if n == nil {
		return nil
	}
	return n.queueAlert(ctx, q, workspaceID, &brandID, SeverityWarning, "posts_overdue", map[string]any{"count": count})
}

// SeriesPaused tells that a recurring post was paused because the person who set it up lost the right to schedule.
func (n *Notifier) SeriesPaused(ctx context.Context, q *store.Queries, workspaceID, brandID uuid.UUID) error {
	if n == nil {
		return nil
	}
	return n.queueAlert(ctx, q, workspaceID, &brandID, SeverityWarning, "series_paused", map[string]any{})
}

// SeriesStopped tells that a recurring post ended because the post it repeats was removed.
func (n *Notifier) SeriesStopped(ctx context.Context, q *store.Queries, workspaceID, brandID uuid.UUID) error {
	if n == nil {
		return nil
	}
	return n.queueAlert(ctx, q, workspaceID, &brandID, SeverityWarning, "series_stopped", map[string]any{})
}

// SeriesMissed tells how many times of recurring posts will not be published.
func (n *Notifier) SeriesMissed(ctx context.Context, q *store.Queries, workspaceID, brandID uuid.UUID, count int) error {
	if n == nil {
		return nil
	}
	return n.queueAlert(ctx, q, workspaceID, &brandID, SeverityWarning, "series_missed", map[string]any{"count": count})
}

// BrandArchived tells how many scheduled posts are held because their brand was archived.
func (n *Notifier) BrandArchived(ctx context.Context, q *store.Queries, workspaceID, brandID uuid.UUID, count int) error {
	if n == nil {
		return nil
	}
	return n.queueAlert(ctx, q, workspaceID, &brandID, SeverityWarning, "brand_archived", map[string]any{"count": count})
}

// LongPauses reports, once each, the pauses that have lasted longer than after. The scheduler calls it.
func (n *Notifier) LongPauses(ctx context.Context, after time.Duration, now time.Time) error {
	return db.InTx(ctx, n.Pool, func(q *store.Queries) error {
		pauses, err := q.AlertClaimLongPauses(ctx, now.Add(-after))
		if err != nil {
			return err
		}
		for _, p := range pauses {
			if err := n.queueAlert(ctx, q, p.WorkspaceID, p.BrandID, SeverityWarning, "queue_paused_long", map[string]any{"at": p.PausedAt.UTC().Format(time.RFC3339)}); err != nil {
				return err
			}
		}
		return nil
	})
}
