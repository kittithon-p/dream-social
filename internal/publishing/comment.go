package publishing

// Our first comment goes when the post is deleted: the comment first, then the post, so that nothing of ours stays
// behind unnoticed. A comment that cannot be deleted is said so in the result.

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

// What happens, or happened, to the first comment when a post is deleted. "" means the post has none.
const (
	// CommentGoes: it is deleted with the post. CommentDeleted: it was.
	CommentGoes    = "with_post"
	CommentDeleted = "deleted"
	// CommentStays: the platform does not let it be deleted here.
	CommentStays = "stays"
	// CommentUnknown: the post was to have one, but we have no record of it. Somebody should look.
	CommentUnknown = "unknown"
)

// FirstCommentPlan says what deleting a published destination would do with its first comment.
func (e *Engine) FirstCommentPlan(ctx context.Context, q *store.Queries, provider string, targetID uuid.UUID) (string, error) {
	c, err := q.TargetFirstComment(ctx, targetID)
	if err != nil {
		return "", err
	}
	switch {
	case c.CommentID != "":
		if e.apps.CanDeleteComment(provider) {
			return CommentGoes, nil
		}
		return CommentStays, nil
	case c.Wanted:
		return CommentUnknown, nil
	}
	return "", nil
}

// gone says that the platform no longer has what was to be deleted.
func gone(err error) bool {
	s := social.AsError(err).HTTPStatus
	return s == http.StatusNotFound || s == http.StatusGone
}

// deleteFirstComment removes our comment before the post goes. It returns an error only for trouble that may pass
// (or a sign-in that must be renewed): then nothing else is deleted and the person can try again. A comment the
// platform refuses to delete is reported, and the post can still be removed.
func (e *Engine) deleteFirstComment(ctx context.Context, p social.Provider, cred social.Credential, acct social.Account, targetID uuid.UUID, postID string) (string, error) {
	c, err := store.New(e.pool).TargetFirstComment(ctx, targetID)
	if err != nil {
		return "", err
	}
	if c.CommentID == "" {
		if c.Wanted {
			return CommentUnknown, nil
		}
		return "", nil
	}
	deleter, ok := p.(social.CommentDeleter)
	if !ok {
		return CommentStays, nil
	}
	err = deleter.DeleteComment(ctx, cred, acct, postID, c.CommentID)
	switch {
	case err == nil, gone(err):
		return CommentDeleted, nil
	case social.AsError(err).Kind == social.Permanent:
		e.log.WarnContext(ctx, "a first comment could not be deleted", "target_id", targetID, "provider", p.Key(), "err", err)
		return CommentStays, nil
	}
	return "", err
}
