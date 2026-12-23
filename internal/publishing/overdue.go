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

// ResumeReport counts the destinations a resume did not put back the way that was asked.
type ResumeReport struct {
	InProgress       int // a worker is on it right now and goes on by itself
	NoTime           int // no time could be found under the posting rules; it stays held and looks again
	WaitsForDecision int // late: it waits until a person publishes it, gives it a time or cancels it
	Delayed          int // "publish now" was asked but the posting rules only allow a later time
}

type resumeReportKey struct{}

// WithResumeReport makes ApplyResume count into r.
func WithResumeReport(ctx context.Context, r *ResumeReport) context.Context {
	return context.WithValue(ctx, resumeReportKey{}, r)
}

func resumeReport(ctx context.Context) *ResumeReport {
	if r, ok := ctx.Value(resumeReportKey{}).(*ResumeReport); ok {
		return r
	}
	return &ResumeReport{}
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
		rows, err := q.ClaimHeldOverdueTargets(ctx, e.now().UTC())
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

// ResumeCounts says how many destinations each choice for late posts would touch, before the pause is resumed.
type ResumeCounts struct {
	OnTime  int `json:"on_time"` // still ahead: they keep their time whatever is chosen
	Late    int `json:"late"`    // their time passed: new times, "publish now" or back to drafts
	Waiting int `json:"waiting"` // late from before: only "publish now" or "back to drafts" move them
	Expired int `json:"expired"` // their content expired: they are not published
}

// CountResume classifies what the pause holds as ApplyResume would find it.
func (e *Engine) CountResume(ctx context.Context, q *store.Queries, pause store.QueuePause) (ResumeCounts, error) {
	var c ResumeCounts
	held, err := e.heldTargets(ctx, q, pause)
	if err != nil {
		return c, err
	}
	now := e.now()
	for _, t := range held {
		cur, err := q.GetPostTarget(ctx, t.ID)
		if err != nil {
			return c, err
		}
		post, err := q.GetPost(ctx, store.GetPostParams{WorkspaceID: t.WorkspaceID, ID: t.PostID})
		if err != nil {
			return c, err
		}
		switch {
		case cur.StatusReasonCode != nil && *cur.StatusReasonCode == reasonOverdue:
			c.Waiting++
		case post.ExpiresAt != nil && post.ExpiresAt.Before(now):
			c.Expired++
		case t.ScheduledAt != nil && t.ScheduledAt.Before(now):
			c.Late++
		default:
			c.OnTime++
		}
	}
	return c, nil
}
