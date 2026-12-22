package publishing

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/kittithon-p/dream-social/internal/store"
)

// A post that could not go out in time does not go out by itself later than Options.OverdueAfter: whatever delayed it
// (a pause, a broken account, downtime, retries), its content may no longer be right. It waits, PAUSED, until a person
// publishes it now, gives it a new time or cancels it.
const reasonOverdue = "overdue_needs_decision"

// overdue reports whether a target meant for scheduledAt is too late to be sent by itself.
func (e *Engine) overdue(scheduledAt *time.Time) bool {
	return scheduledAt != nil && e.now().Sub(*scheduledAt) > e.opt.OverdueAfter
}

func (e *Engine) overdueParams() map[string]any {
	return map[string]any{"hours": int(e.opt.OverdueAfter / time.Hour)}
}

// holdOverdue takes a held target off the queue until a person decides.
func (e *Engine) holdOverdue(ctx context.Context, q *store.Queries, targetID uuid.UUID) error {
	jobs, err := q.ListJobsForTarget(ctx, targetID)
	if err != nil {
		return err
	}
	for _, j := range jobs {
		if openJob[j.Status] {
			if err := q.FinishJob(ctx, store.FinishJobParams{Status: JobCancelled, LastErrorCode: strPtr(reasonOverdue), ID: j.ID}); err != nil {
				return err
			}
		}
	}
	text, code, raw := reasonColumns(reasonOverdue, e.overdueParams())
	if err := q.SetTargetStatus(ctx, store.SetTargetStatusParams{Status: StatusPaused, StatusReason: text, StatusReasonCode: code, StatusReasonParams: raw, ID: targetID}); err != nil {
		return err
	}
	return q.ResetOverdueNotice(ctx, targetID)
}

// overdueNotifier is the part of *notify.Notifier the overdue notice uses.
type overdueNotifier interface {
	PostsOverdue(ctx context.Context, q *store.Queries, workspaceID, brandID uuid.UUID, count int) error
}

// NotifyOverdue (job "overdue_notice") tells the managers of each brand, in one collected message, how many posts wait
// for their decision.
func (e *Engine) NotifyOverdue(ctx context.Context) error {
	notes, ok := e.notifier.(overdueNotifier)
	if !ok {
		return nil
	}
	return pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		rows, err := q.ClaimHeldOverdueTargets(ctx)
		if err != nil {
			return err
		}
		type brand struct{ workspace, id uuid.UUID }
		counts := map[brand]int{}
		for _, r := range rows {
			counts[brand{r.WorkspaceID, r.BrandID}]++
		}
		for b, n := range counts {
			if err := notes.PostsOverdue(ctx, q, b.workspace, b.id, n); err != nil {
				return err
			}
		}
		return nil
	})
}
