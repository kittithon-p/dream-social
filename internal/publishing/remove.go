package publishing

// Deleting a published post on the platform, where its API allows that.

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

// CanDelete reports whether posts published on a platform can be deleted through its API.
func (e *Engine) CanDelete(provider string) bool {
	return e.apps.CanDelete(provider)
}

// The comment and the post each have their own time, together under the time a request may take.
const (
	commentTimeout = 10 * time.Second
	deleteTimeout  = 15 * time.Second
)

// The stages DeletePublished reports: before the platform is asked, and together with marking the target removed.
const (
	DeleteAttempt = "attempt"
	DeleteDone    = "removed"
	// DeleteKeptPost: our first comment is gone but the post could not be deleted.
	DeleteKeptPost = "kept_post"
)

// DeletePublished removes one published destination from its platform, our first comment on it first (comment.go). The same guard as publishing applies: nothing
// reaches a real platform unless the server and the account are set to publish for real. record writes who did it, in
// the transaction of each stage; what was done at the platform is recorded even when the caller has gone away.
func (e *Engine) DeletePublished(ctx context.Context, workspaceID, targetID uuid.UUID, record func(context.Context, *store.Queries, string, string) error) error {
	q := store.New(e.pool)
	t, err := q.GetPostTarget(ctx, targetID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && t.WorkspaceID != workspaceID) {
		return httpx.NotFound("target not found")
	}
	if err != nil {
		return err
	}
	if t.Status != StatusPublished || t.RemovedAt != nil || t.ExternalPostID == nil || *t.ExternalPostID == "" {
		return httpx.Coded(http.StatusConflict, "delete_not_published", nil)
	}
	account, err := q.GetSocialAccount(ctx, store.GetSocialAccountParams{WorkspaceID: workspaceID, ID: t.SocialAccountID})
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.Coded(http.StatusConflict, "delete_account_gone", nil)
	}
	if err != nil {
		return err
	}
	if !e.apps.CanDelete(account.Provider) {
		return httpx.Coded(http.StatusConflict, "delete_unsupported", nil)
	}
	if account.Provider != social.Mock && (!e.opt.RealPublishingEnabled || account.PublishMode != "live") {
		return httpx.Coded(http.StatusConflict, "delete_real_disabled", nil)
	}
	var cred social.Credential
	var p social.Provider
	if e.creds != nil {
		res, err := e.tokens.Fresh(ctx, account.ID, e.opt.RefreshSkew, nil)
		if err != nil {
			return err
		}
		if res.Failure != nil || res.NoApp != nil || (res.Missing && account.Provider != social.Mock) {
			return httpx.Coded(http.StatusConflict, "delete_reconnect", nil)
		}
		cred, p = res.Credential, res.Provider
	} else if p, err = e.apps.For(ctx, q, account.Provider, workspaceID, nil); err != nil {
		return httpx.Coded(http.StatusConflict, "delete_unsupported", nil)
	}
	deleter, ok := p.(social.Deleter)
	if !ok {
		return httpx.Coded(http.StatusConflict, "delete_unsupported", nil)
	}
	if err := pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error { return record(ctx, store.New(tx), DeleteAttempt, "") }); err != nil {
		return err
	}
	done := context.WithoutCancel(ctx)
	// Our first comment before the post: once the post is gone, nobody would look for it.
	kctx, stop := context.WithTimeout(done, min(e.opt.Timeout, commentTimeout))
	comment, err := e.deleteFirstComment(kctx, p, cred, socialAccount(account), t.ID, *t.ExternalPostID)
	stop()
	if err != nil {
		e.log.WarnContext(done, "a first comment could not be deleted, the post is kept", "target_id", t.ID, "provider", p.Key(), "err", err)
		return httpx.Coded(http.StatusBadGateway, "delete_failed", map[string]any{"detail": social.AsError(err).Message})
	}
	cctx, cancel := context.WithTimeout(done, min(e.opt.Timeout, deleteTimeout))
	defer cancel()
	if err := deleter.Delete(cctx, cred, socialAccount(account), *t.ExternalPostID); err != nil {
		// Not there any more: removed by hand, or by an earlier try whose answer was lost.
		if se := social.AsError(err); se.HTTPStatus != http.StatusNotFound && se.HTTPStatus != http.StatusGone {
			e.log.WarnContext(done, "a published post could not be deleted", "target_id", t.ID, "provider", p.Key(), "err", err)
			code := "delete_failed"
			if comment == CommentDeleted {
				// Half done: say so, and leave a trace of the half.
				code = "delete_failed_comment_gone"
				if rerr := pgx.BeginFunc(done, e.pool, func(tx pgx.Tx) error { return record(done, store.New(tx), DeleteKeptPost, comment) }); rerr != nil {
					e.log.WarnContext(done, "the removal of a first comment could not be recorded", "target_id", t.ID, "err", rerr)
				}
			}
			return httpx.Coded(http.StatusBadGateway, code, map[string]any{"detail": se.Message})
		}
	}
	return pgx.BeginFunc(done, e.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if n, err := q.TargetMarkRemoved(done, t.ID); err != nil || n == 0 {
			return err
		}
		return record(done, q, DeleteDone, comment)
	})
}
