package publishing

import (
	"context"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/events"
	"github.com/kittithon-p/dream-social/internal/store"
)

// AggregateStatus computes posts.status from the statuses of the current version's targets (ARCHITECTURE §8.2):
// CANCELLED targets are ignored unless all are cancelled; any PROCESSING → PROCESSING; pending targets keep the post
// QUEUED/SCHEDULED/PAUSED (also while retrying the failed targets of a partially published post); all PUBLISHED → PUBLISHED; some PUBLISHED and some
// FAILED/UNKNOWN/EXPIRED → PARTIALLY_PUBLISHED; none published and any UNKNOWN → UNKNOWN; all FAILED (or FAILED and
// EXPIRED) → FAILED; all EXPIRED → EXPIRED. "" means "leave the post status alone" (targets not scheduled yet).
func AggregateStatus(statuses []string) string {
	c := map[string]int{}
	for _, s := range statuses {
		c[s]++
	}
	n := len(statuses)
	if n == 0 {
		return ""
	}
	if c[StatusCancelled] == n {
		return StatusCancelled
	}
	if c[StatusProcessing] > 0 {
		return StatusProcessing
	}
	pub := c[StatusPublished]
	bad := c[StatusFailed] + c[StatusUnknown] + c[StatusExpired]
	if c[StatusScheduled]+c[StatusQueued]+c[StatusPaused] > 0 {
		switch {
		case c[StatusQueued] > 0:
			return StatusQueued
		case c[StatusScheduled] > 0:
			return StatusScheduled
		default:
			return StatusPaused
		}
	}
	live := pub + bad
	switch {
	case live == 0:
		return ""
	case pub == live:
		return StatusPublished
	case pub > 0:
		return StatusPartiallyPublished
	case c[StatusUnknown] > 0:
		return StatusUnknown
	case c[StatusFailed] > 0:
		return StatusFailed
	default:
		return StatusExpired
	}
}

// approvalPhase statuses belong to the approval workflow (content-api); the engine never overrides them.
var approvalPhase = map[string]bool{StatusDraft: true, StatusPendingReview: true, StatusRejected: true}

// RecomputePost recalculates and stores the aggregate status of a post from its current-version targets. It returns
// the aggregate and whether the stored status changed. Call it in the transaction that changed a target.
func (e *Engine) RecomputePost(ctx context.Context, q *store.Queries, postID uuid.UUID) (string, bool, error) {
	post, err := q.GetPostByIDForUpdate(ctx, postID)
	if err != nil {
		return "", false, err
	}
	if post.CurrentVersionID == nil || post.DeletedAt != nil || approvalPhase[post.Status] {
		return post.Status, false, nil
	}
	rows, err := q.ListTargetsForVersion(ctx, *post.CurrentVersionID)
	if err != nil {
		return "", false, err
	}
	statuses := make([]string, len(rows))
	anyPublished := false
	for i, r := range rows {
		statuses[i] = r.Status
		anyPublished = anyPublished || r.Status == StatusPublished
	}
	if anyPublished && post.FirstPublishedAt == nil {
		if err := q.MarkPostFirstPublished(ctx, post.ID); err != nil {
			return "", false, err
		}
	}
	agg := AggregateStatus(statuses)
	if agg == "" || agg == post.Status {
		return post.Status, false, nil
	}
	if err := q.SetPostStatus(ctx, store.SetPostStatusParams{Status: agg, ID: post.ID}); err != nil {
		return "", false, err
	}
	announce(ctx, q, post, agg, rows)
	return agg, true, nil
}

// announce queues the event webhook of a post that reached a result. events.Emit cannot fail the publish.
func announce(ctx context.Context, q *store.Queries, post store.Post, status string, rows []store.ListTargetsForVersionRow) {
	event := map[string]string{StatusPublished: events.PostPublished, StatusPartiallyPublished: events.PostFailed,
		StatusFailed: events.PostFailed, StatusUnknown: events.PostUnknown}[status]
	if event == "" {
		return
	}
	targets := make([]events.Target, len(rows))
	for i, r := range rows {
		code := ""
		if r.LastErrorCode != nil {
			code = events.Code(*r.LastErrorCode)
		}
		targets[i] = events.Target{ID: r.ID, Status: r.Status, ErrorCode: code}
	}
	events.Emit(ctx, q, events.Body{Event: event, WorkspaceID: post.WorkspaceID, BrandID: post.BrandID, PostID: &post.ID, Status: status, Targets: targets})
}
