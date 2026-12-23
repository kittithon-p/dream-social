package posts

import (
	"context"
	"net/http"

	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/store"
)

// returnOverdue turns the posts whose time passed during a pause back into drafts. A post that is partly published or
// on its way keeps its state; its held destinations are cancelled.
func (s *Service) returnOverdue(ctx context.Context, q *store.Queries, userAgent string, pause store.QueuePause) (int, error) {
	// The engine says what is held, by the same matching it resumes with.
	ids, err := s.Engine.OverduePosts(ctx, q, pause)
	if err != nil {
		return 0, err
	}
	a := identity.AccessFrom(ctx)
	n := 0
	for _, id := range ids {
		post, err := q.GetPostByIDForUpdate(ctx, id)
		if err != nil {
			return n, err
		}
		if !a.CanAccessBrand(post.BrandID) {
			continue
		}
		if err := s.Approval.ReturnToDraft(ctx, q, post, "returned_after_pause", approval.ActorFrom(ctx)); err != nil {
			return n, err
		}
		if err := audit.Record(ctx, q, userAgent, audit.Entry{WorkspaceID: &post.WorkspaceID, BrandID: &post.BrandID, Action: "post.return_to_draft", TargetType: "post",
			TargetID: post.ID.String(), Metadata: map[string]any{"pause_id": pause.ID.String()}}); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// handleDeletePublished removes one published destination from the platform.
func (s *Service) handleDeletePublished(w http.ResponseWriter, r *http.Request) error {
	if s.Engine == nil {
		return errEngine
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	postID, ok1 := urlUUID(r, "postID")
	targetID, ok2 := urlUUID(r, "targetID")
	if !ok1 || !ok2 {
		return httpx.NotFound("target not found")
	}
	post, err := s.q().GetPost(ctx, store.GetPostParams{WorkspaceID: a.WorkspaceID, ID: postID})
	if db.IsNotFound(err) || (err == nil && !a.CanAccessBrand(post.BrandID)) {
		return httpx.NotFound("post not found")
	}
	if err != nil {
		return err
	}
	if t, err := s.q().GetPostTarget(ctx, targetID); db.IsNotFound(err) || (err == nil && t.PostID != post.ID) {
		return httpx.NotFound("target not found")
	} else if err != nil {
		return err
	}
	agent := r.UserAgent()
	comment := "" // what became of our first comment
	record := func(ctx context.Context, q *store.Queries, stage, outcome string) error {
		comment = outcome
		action := "post.delete_published"
		switch stage {
		case publishing.DeleteAttempt:
			action = "post.delete_published_attempt"
		case publishing.DeleteKeptPost:
			action = "post.delete_published_comment"
		}
		return audit.Record(ctx, q, agent, audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &post.BrandID, Action: action, TargetType: "post",
			TargetID: post.ID.String(), Metadata: map[string]any{"target_id": targetID.String(), "first_comment": comment}})
	}
	if err := s.Engine.DeletePublished(ctx, a.WorkspaceID, targetID, record); err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, map[string]any{"post_id": post.ID, "target_id": targetID, "removed": true, "first_comment": comment})
	return nil
}
