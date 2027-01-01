package publishing

import (
	"context"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

// refuseClaimed turns "published" into "a person decides" when the post found cannot be proved to be this target's:
// another target holds its id, or, for a post recognised only by its content, another target sent the same request.
func (e *Engine) refuseClaimed(ctx context.Context, q *store.Queries, r *run, f *finish) error {
	if f.targetStatus != StatusPublished || f.externalID == "" {
		return nil
	}
	search, _ := r.req.PriorState[social.StateSearchKey].(string)
	claimed, err := q.PostClaimedByAnotherTarget(ctx, store.PostClaimedByAnotherTargetParams{WorkspaceID: r.job.WorkspaceID, TargetID: r.target.ID,
		SocialAccountID: r.account.ID, ExternalPostID: f.externalID, Searched: f.searched, SearchKey: search})
	if err != nil || !claimed {
		return err
	}
	if r.attempt.ID != uuid.Nil {
		// The adapter leaves this post alone from now on, so that a person can still send the target again.
		if err := q.AttemptAddTakenPost(ctx, store.AttemptAddTakenPostParams{PostID: f.externalID, ID: r.attempt.ID}); err != nil {
			return err
		}
	}
	*f = finish{targetStatus: StatusUnknown, reason: msgResendNeedsConfirmation, code: social.CodeResendNeedsConfirmation, message: msgResendNeedsConfirmation,
		jobStatus: JobFailed, errKind: "unknown", attemptOutcome: "unknown", level: "warn", step: f.step, logMsg: "the post found may belong to another target, needs a human", notify: true}
	return nil
}
