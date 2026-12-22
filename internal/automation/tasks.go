package automation

// Background tasks of runs: retried runs and cancelling posts.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Outbox topics of this module.
const (
	TopicRun    = "automation.run"
	TopicCancel = "automation.cancel_post"
)

type runTask struct {
	WorkspaceID uuid.UUID `json:"workspace_id"`
	RunID       uuid.UUID `json:"run_id"`
}

func (s *Service) handleRun(ctx context.Context, ev store.OutboxEvent) error {
	var t runTask
	if err := json.Unmarshal(ev.Payload, &t); err != nil {
		return err
	}
	q := s.q()
	run, err := q.AutoGetRun(ctx, store.AutoGetRunParams{WorkspaceID: t.WorkspaceID, ID: t.RunID})
	if db.IsNotFound(err) || (err == nil && run.Status != "running") {
		return nil
	}
	if err != nil {
		return err
	}
	a, err := q.AutoGet(ctx, store.AutoGetParams{WorkspaceID: t.WorkspaceID, ID: run.AutomationID})
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var event Event
	if err := json.Unmarshal(run.Input, &event); err != nil {
		return err
	}
	return s.execute(ctx, a, run, event)
}

type cancelTask struct {
	WorkspaceID uuid.UUID `json:"workspace_id"`
	BrandID     uuid.UUID `json:"brand_id"`
	PostID      uuid.UUID `json:"post_id"`
	Reason      string    `json:"reason"`
}

// queueCancel queues one cancellation per post of the event's article (or the event's post), so a post that is being
// published right now only delays itself.
func (s *Service) queueCancel(ctx context.Context, q *store.Queries, a store.Automation, sit situation) (string, error) {
	var ids []uuid.UUID
	switch {
	case sit.article != nil:
		list, err := q.IntgListArticlePosts(ctx, store.IntgListArticlePostsParams{WorkspaceID: a.WorkspaceID, ArticleID: &sit.article.ID})
		if err != nil {
			return "", err
		}
		ids = list
	case sit.post != nil:
		ids = []uuid.UUID{sit.post.ID}
	}
	for _, id := range ids {
		if _, err := outbox.Enqueue(ctx, q, &a.WorkspaceID, TopicCancel, cancelTask{WorkspaceID: a.WorkspaceID, BrandID: a.BrandID, PostID: id,
			Reason: "automation: " + a.Name}, time.Time{}); err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("%d post(s) queued for cancellation", len(ids)), nil
}

var errStillPublishing = errors.New("automation: the post is being published, cancelling again later")

func (s *Service) handleCancel(ctx context.Context, ev store.OutboxEvent) error {
	var t cancelTask
	if err := json.Unmarshal(ev.Payload, &t); err != nil {
		return err
	}
	publishing := false
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		publishing = false
		post, err := q.GetPostByIDForUpdate(ctx, t.PostID)
		if db.IsNotFound(err) || (err == nil && (post.BrandID != t.BrandID || post.WorkspaceID != t.WorkspaceID || post.DeletedAt != nil)) {
			return nil
		}
		if err != nil {
			return err
		}
		states, err := q.IntgListPostTargetStates(ctx, post.ID)
		if err != nil {
			return err
		}
		var stop []uuid.UUID
		live := false
		for _, target := range states {
			switch {
			case target.Status == "PROCESSING" || (target.Status == "UNKNOWN" && target.HasOpenJob):
				publishing = true
			case target.Status == "PUBLISHED" || target.Status == "UNKNOWN":
				live = true
			case target.Status != "CANCELLED" && target.Status != "EXPIRED":
				stop = append(stop, target.ID)
			}
		}
		if len(stop) > 0 {
			if err := s.Engine.CancelTargets(ctx, q, t.WorkspaceID, stop, t.Reason); err != nil {
				return err
			}
		}
		if post, err = q.GetPostByIDForUpdate(ctx, post.ID); err != nil {
			return err
		}
		// Without an approval the engine publishes nothing more of this post.
		if err := s.Approval.WithdrawApproval(ctx, q, post, t.Reason); err != nil {
			return err
		}
		status := post.Status
		if !live && !publishing {
			status = "CANCELLED"
		}
		return q.SetPostStatus(ctx, store.SetPostStatusParams{Status: status, ClearApproval: true, ID: post.ID})
	})
	if err == nil && publishing {
		return errStillPublishing // the outbox retries with backoff
	}
	return err
}
