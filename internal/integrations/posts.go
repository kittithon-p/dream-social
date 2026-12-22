package integrations

// Effect of article changes on posts. It runs from the outbox, one transaction per post, so that a post that is being
// published right now only delays its own handling.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/posts/compose"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
)

// TopicArticlePosts applies an article change to the posts made from it.
const TopicArticlePosts = "integrations.article_posts"

const maxSyncAttempts = 100 // about a day with the backoff below

const (
	reasonChanged = "source_changed"
	reasonRemoved = "source_removed"
)

type postSyncEvent struct {
	WorkspaceID uuid.UUID `json:"workspace_id"`
	ArticleID   uuid.UUID `json:"article_id"`
	Attempt     int       `json:"attempt"`
}

var (
	// cancellable targets can be stopped; PROCESSING, UNKNOWN and PUBLISHED may already be on the platform.
	cancellable = map[string]bool{"DRAFT": true, "PENDING_REVIEW": true, "REJECTED": true, "APPROVED": true, "SCHEDULED": true,
		"QUEUED": true, "PAUSED": true, "FAILED": true}
	// pausable targets are approved (or waiting for approval) content that would otherwise go out unreviewed.
	pausable = map[string]bool{"PENDING_REVIEW": true, "APPROVED": true, "SCHEDULED": true, "QUEUED": true, "PAUSED": true, "FAILED": true}
)

// LinkPost ties a post to the article it was made from and records that it reflects the current revision. Callers that
// create posts from articles must use it in the same transaction.
func LinkPost(ctx context.Context, q *store.Queries, a store.Article, postID uuid.UUID) error {
	n, err := q.IntgSetPostArticle(ctx, store.IntgSetPostArticleParams{ArticleID: &a.ID, WorkspaceID: a.WorkspaceID, BrandID: a.BrandID, ID: postID})
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("integrations: post does not belong to the article brand")
	}
	return markHandled(ctx, q, a, postID)
}

func markHandled(ctx context.Context, q *store.Queries, a store.Article, postID uuid.UUID) error {
	return q.IntgMarkPostHandled(ctx, store.IntgMarkPostHandledParams{PostID: postID, WorkspaceID: a.WorkspaceID, ArticleID: a.ID,
		HandledRevision: a.Revision, HandledHash: a.ContentHash})
}

func (s *Service) enqueuePostSync(ctx context.Context, q *store.Queries, a store.Article) error {
	_, err := outbox.Enqueue(ctx, q, &a.WorkspaceID, TopicArticlePosts, postSyncEvent{WorkspaceID: a.WorkspaceID, ArticleID: a.ID}, time.Time{})
	return err
}

func (s *Service) handlePostSync(ctx context.Context, ev store.OutboxEvent) error {
	var p postSyncEvent
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	ids, err := s.q().IntgListArticlePosts(ctx, store.IntgListArticlePostsParams{WorkspaceID: p.WorkspaceID, ArticleID: &p.ArticleID})
	if err != nil {
		return err
	}
	var errs []error
	later := false
	for _, id := range ids {
		var waiting bool
		err := db.InTx(ctx, s.Pool, func(q *store.Queries) (err error) {
			waiting, err = s.syncPost(ctx, q, p, id)
			return err
		})
		var he *httpx.Error
		switch {
		case errors.As(err, &he) && he.Status == http.StatusConflict:
			later = true // the engine is publishing it: try again, never treat as done
		case err != nil:
			errs = append(errs, err)
		case waiting:
			later = true
		}
	}
	if later && p.Attempt < maxSyncAttempts {
		p.Attempt++
		delay := min(time.Duration(p.Attempt)*30*time.Second, 15*time.Minute)
		if _, err := outbox.Enqueue(ctx, s.q(), &p.WorkspaceID, TopicArticlePosts, p, s.now().Add(delay)); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// syncPost brings one post in line with the current article. waiting means a target is still publishing.
func (s *Service) syncPost(ctx context.Context, q *store.Queries, p postSyncEvent, postID uuid.UUID) (waiting bool, err error) {
	post, err := q.GetPostByIDForUpdate(ctx, postID)
	if db.IsNotFound(err) || (err == nil && post.DeletedAt != nil) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	a, err := q.IntgGetArticle(ctx, store.IntgGetArticleParams{WorkspaceID: p.WorkspaceID, ID: p.ArticleID})
	if err != nil {
		return false, err
	}
	seen, err := q.IntgGetPostSync(ctx, postID)
	if err != nil && !db.IsNotFound(err) {
		return false, err
	}
	if seen.HandledRevision >= a.Revision {
		return false, nil
	}
	removed := a.Status != "published"
	if !removed && bytes.Equal(seen.HandledHash, a.ContentHash) {
		return false, markHandled(ctx, q, a, postID)
	}
	states, err := q.IntgListPostTargetStates(ctx, postID)
	if err != nil {
		return false, err
	}
	set, reason := pausable, reasonChanged
	if removed {
		set, reason = cancellable, reasonRemoved
	}
	var stop []uuid.UUID
	publishing, live := false, false
	for _, t := range states {
		switch {
		case t.Status == "PROCESSING" || (t.Status == "UNKNOWN" && t.HasOpenJob):
			publishing = true
		case t.Status == "PUBLISHED" || t.Status == "UNKNOWN":
			live = true
		case set[t.Status]:
			stop = append(stop, t.ID)
		}
	}
	if len(stop) > 0 {
		if err := s.Engine.CancelTargets(ctx, q, a.WorkspaceID, stop, reason); err != nil {
			return false, err
		}
	}
	if post, err = q.GetPostByIDForUpdate(ctx, postID); err != nil {
		return false, err
	}
	approved := post.ApprovedVersionID != nil
	needsReview := len(stop) > 0 || seen.WaitingRevision != nil || approved || post.Status == "PENDING_REVIEW"
	switch {
	case publishing:
		// Withdraw the approval now: whatever falls back to the queue is stopped by the engine's own recheck.
		if err := s.withdraw(ctx, q, post, post.Status, reason); err != nil {
			return false, err
		}
		if seen.WaitingRevision == nil || *seen.WaitingRevision != a.Revision {
			if err := s.notifyPost(ctx, q, a, post, "source_changed_publishing", reason); err != nil {
				return false, err
			}
		}
		return true, q.IntgMarkPostWaiting(ctx, store.IntgMarkPostWaitingParams{PostID: postID, WorkspaceID: a.WorkspaceID, ArticleID: a.ID, WaitingRevision: a.Revision})
	case live:
		// Partly or fully published: stop the rest and ask a person to look at what is already out.
		if err := s.withdraw(ctx, q, post, post.Status, reason); err != nil {
			return false, err
		}
		err = s.notifyPost(ctx, q, a, post, "source_changed_published", reason)
	case removed:
		err = s.withdraw(ctx, q, post, "CANCELLED", reason)
	case !needsReview && (post.Status == "CANCELLED" || post.Status == "EXPIRED"):
		// Nothing is waiting to go out.
	case needsReview && post.CurrentVersionID != nil:
		if err = s.resubmit(ctx, q, post); err == nil {
			err = s.notifyPost(ctx, q, a, post, "source_changed", reason)
		}
	default: // a draft: warn, so nobody approves it without knowing
		if err = s.Approval.Note(ctx, q, post, reason); err == nil {
			err = s.notifyPost(ctx, q, a, post, "source_changed", reason)
		}
	}
	if err != nil {
		return false, err
	}
	if err := audit.Record(ctx, q, "", audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &a.BrandID, Action: "post.source_sync", TargetType: "post",
		TargetID: postID.String(), Metadata: map[string]any{"article_id": a.ID.String(), "revision": a.Revision, "removed": removed, "stopped_targets": len(stop)}}); err != nil {
		return false, err
	}
	return false, markHandled(ctx, q, a, postID)
}

func (s *Service) withdraw(ctx context.Context, q *store.Queries, post store.Post, status, reason string) error {
	if err := s.Approval.WithdrawApproval(ctx, q, post, reason); err != nil {
		return err
	}
	text, code, raw := locales.Reason(reason, nil)
	return q.SetPostStatus(ctx, store.SetPostStatusParams{Status: status, StatusReason: text, StatusReasonCode: code, StatusReasonParams: raw, ClearApproval: true, ID: post.ID})
}

// resubmit sends the current version back to a person, keeping the original author.
func (s *Service) resubmit(ctx context.Context, q *store.Queries, post store.Post) error {
	actor, err := approval.SourceActor(ctx, q, post)
	if err != nil {
		return err
	}
	if err := s.withdraw(ctx, q, post, post.Status, reasonChanged); err != nil {
		return err
	}
	v, err := q.GetPostVersion(ctx, *post.CurrentVersionID)
	if err != nil {
		return err
	}
	c, err := compose.LoadVersion(ctx, q, post, v)
	if err != nil {
		return err
	}
	post.ApprovedVersionID = nil
	_, err = s.Approval.SubmitVersion(ctx, q, post, v, c, actor, reasonChanged, approval.ForceReview())
	return err
}

func (s *Service) notifyPost(ctx context.Context, q *store.Queries, a store.Article, post store.Post, code, reason string) error {
	if s.Notifier == nil {
		return nil
	}
	users, err := notify.Members(ctx, q, a.WorkspaceID, a.BrandID, rbac.PermPostsApprove)
	if err != nil {
		return err
	}
	brand := a.BrandID
	_, err = s.Notifier.Send(ctx, q, notify.Message{WorkspaceID: a.WorkspaceID, BrandID: &brand, Type: notify.TypeApprovalRequested,
		Severity: notify.SeverityWarning, Code: code, Params: map[string]any{"title": a.Title, "detail": locales.ReasonText(reason), "detail_code": reason}, LinkPath: "/posts/" + post.ID.String(),
		Data: map[string]any{"post_id": post.ID, "article_id": a.ID}}, users)
	return err
}
