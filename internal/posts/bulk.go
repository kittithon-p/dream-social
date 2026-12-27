package posts

// Actions on several posts at once. Each post is handled on its own, in its own transaction, by the same rules as the
// action on one post; what cannot be done is reported per post.

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/store"
)

const maxBulk = 100

// bulkMargin is the time left of a request at which no further post is started.
const bulkMargin = 5 * time.Second

// bulkEach runs act on every post. Posts are done one by one and stay done, so an error or a lack of time does not
// discard the answer: what was not handled is reported as such.
func bulkEach(ctx context.Context, ids []uuid.UUID, act func(uuid.UUID) (BulkResult, error)) []BulkResult {
	out := make([]BulkResult, 0, len(ids))
	stopped := false
	for _, id := range ids {
		if end, ok := ctx.Deadline(); ctx.Err() != nil || (ok && time.Until(end) < bulkMargin) {
			stopped = true
		}
		if !stopped {
			res, err := act(id)
			if err == nil {
				out = append(out, res)
				continue
			}
			httpx.Logger(ctx).ErrorContext(ctx, "bulk action stopped", "post_id", id, "err", err)
			stopped = true
		}
		out = append(out, BulkResult{PostID: id, Code: "bulk_not_processed"})
	}
	return out
}

// BulkResult is what happened to one post.
type BulkResult struct {
	PostID     uuid.UUID        `json:"post_id"`
	OK         bool             `json:"ok"`
	PostStatus string           `json:"post_status,omitempty"`
	Targets    []TargetSchedDTO `json:"targets,omitempty"`
	// Code (errors.codes) and Params say why nothing was done.
	Code   string            `json:"code,omitempty"`
	Params map[string]any    `json:"params,omitempty"`
	Fields map[string]string `json:"fields,omitempty"`
}

type bulkRequest struct {
	PostIDs []uuid.UUID `json:"post_ids"`
	Reason  string      `json:"reason"`
	Mode    string      `json:"mode"` // schedule: queue or next_slot
	// Versions is the version of each post the caller looked at (schedule); a post without an approval needs it.
	Versions map[uuid.UUID]uuid.UUID `json:"versions"`
}

func decodeBulk(w http.ResponseWriter, r *http.Request) (bulkRequest, error) {
	var req bulkRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return req, err
	}
	seen := map[uuid.UUID]bool{}
	req.PostIDs = slices.DeleteFunc(req.PostIDs, func(id uuid.UUID) bool { d := seen[id]; seen[id] = true; return d })
	req.Reason = strings.TrimSpace(req.Reason)
	if utf8.RuneCountInString(req.Reason) > 500 {
		return req, httpx.Validation{"reason": "max 500 characters"}.Err()
	}
	if n := len(req.PostIDs); n < 1 || n > maxBulk {
		return req, httpx.Validation{"post_ids": "give 1-100 posts"}.Err()
	}
	return req, nil
}

// onPost runs one action on a locked post of the caller's workspace and brands.
func (s *Service) onPost(ctx context.Context, id uuid.UUID, act func(q *store.Queries, post store.Post, out *BulkResult) error) (BulkResult, error) {
	a := identity.AccessFrom(ctx)
	out := BulkResult{PostID: id}
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		post, err := q.GetPostForUpdate(ctx, store.GetPostForUpdateParams{WorkspaceID: a.WorkspaceID, ID: id})
		if db.IsNotFound(err) || (err == nil && (post.DeletedAt != nil || !a.CanAccessBrand(post.BrandID))) {
			return httpx.NotFound("post not found")
		}
		if err != nil {
			return err
		}
		if err := act(q, post, &out); err != nil {
			return err
		}
		p, err := q.GetPost(ctx, store.GetPostParams{WorkspaceID: a.WorkspaceID, ID: id})
		out.PostStatus = p.Status
		return err
	})
	var he *httpx.Error
	if errors.As(err, &he) {
		return BulkResult{PostID: id, Code: he.Code, Params: he.Params, Fields: he.Details}, nil
	}
	out.OK = err == nil
	return out, err
}

func (s *Service) cancelOne(ctx context.Context, userAgent string, id uuid.UUID, reason string) (BulkResult, error) {
	a := identity.AccessFrom(ctx)
	return s.onPost(ctx, id, func(q *store.Queries, post store.Post, _ *BulkResult) error {
		if post.CurrentVersionID == nil {
			return codedError(http.StatusConflict, "nothing_to_cancel", nil)
		}
		ids, err := q.ListActiveTargetIDsForVersion(ctx, *post.CurrentVersionID)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			return codedError(http.StatusConflict, "nothing_to_cancel", nil)
		}
		if err := s.Engine.CancelTargets(ctx, q, a.WorkspaceID, ids, reason); err != nil {
			return err
		}
		return audit.Record(ctx, q, userAgent, audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &post.BrandID, Action: "post.cancel", TargetType: "post",
			TargetID: post.ID.String(), Metadata: map[string]any{"targets": len(ids), "reason": reason, "bulk": true}})
	})
}

func (s *Service) cancelMany(ctx context.Context, userAgent string, ids []uuid.UUID, reason string) []BulkResult {
	if reason == "" {
		reason = "cancelled_by_user"
	}
	return bulkEach(ctx, ids, func(id uuid.UUID) (BulkResult, error) { return s.cancelOne(ctx, userAgent, id, reason) })
}

func (s *Service) handleBulkCancel(w http.ResponseWriter, r *http.Request) error {
	if s.Engine == nil {
		return errEngine
	}
	req, err := decodeBulk(w, r)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, map[string]any{"results": s.cancelMany(r.Context(), r.UserAgent(), req.PostIDs, req.Reason)})
	return nil
}

// handleBulkSchedule puts posts into the queue, in the order given: approved ones, and any the caller may publish without
// an approval.
func (s *Service) handleBulkSchedule(w http.ResponseWriter, r *http.Request) error {
	if s.Engine == nil {
		return errEngine
	}
	req, err := decodeBulk(w, r)
	if err != nil {
		return err
	}
	if req.Mode != "queue" && req.Mode != "next_slot" {
		return httpx.Validation{"mode": "must be queue or next_slot"}.Err()
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	out := bulkEach(ctx, req.PostIDs, func(id uuid.UUID) (BulkResult, error) {
		return s.onPost(ctx, id, func(q *store.Queries, post store.Post, res *BulkResult) error {
			// Repeating the call must not move what is already on the schedule.
			if post.Status == "SCHEDULED" {
				return codedError(http.StatusConflict, "invalid_status", map[string]any{"status": post.Status})
			}
			var seen *uuid.UUID
			if v, ok := req.Versions[post.ID]; ok {
				seen = &v
			}
			ver, released, err := s.readyToPublish(ctx, q, post, seen)
			if err != nil {
				return err
			}
			in := s.scheduleInput(ctx, post, ver, req.Mode)
			if b, err := q.GetBrand(ctx, store.GetBrandParams{WorkspaceID: a.WorkspaceID, ID: post.BrandID}); err == nil {
				in.Timezone = b.Timezone
			}
			ts, err := s.Engine.Schedule(ctx, q, in)
			if err != nil {
				return err
			}
			res.Targets = toSchedDTO(ts)
			return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &post.BrandID, Action: "post.schedule", TargetType: "post",
				TargetID: post.ID.String(), Metadata: publishMeta(ver, len(ts), released, map[string]any{"mode": req.Mode, "bulk": true})})
		})
	})
	httpx.Data(w, http.StatusOK, map[string]any{"results": out})
	return nil
}

// ArticlePost is one post that cancelling an article's posts would stop.
type ArticlePost struct {
	PostID    uuid.UUID `json:"post_id"`
	Title     string    `json:"title"`
	Caption   string    `json:"caption_excerpt"`
	Status    string    `json:"status"`
	Scheduled int       `json:"scheduled_targets"`
}

func (s *Service) articlePosts(r *http.Request) (uuid.UUID, []ArticlePost, error) {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	id, ok := urlUUID(r, "articleID")
	if !ok {
		return id, nil, httpx.NotFound("article not found")
	}
	article, err := s.q().BulkArticle(ctx, store.BulkArticleParams{WorkspaceID: a.WorkspaceID, ID: id})
	if db.IsNotFound(err) || (err == nil && !a.CanAccessBrand(article.BrandID)) {
		return id, nil, httpx.NotFound("article not found")
	}
	if err != nil {
		return id, nil, err
	}
	rows, err := s.q().BulkArticlePosts(ctx, store.BulkArticlePostsParams{WorkspaceID: a.WorkspaceID, ArticleID: &id})
	out := []ArticlePost{}
	for _, x := range rows {
		if a.CanAccessBrand(x.BrandID) {
			out = append(out, ArticlePost{PostID: x.ID, Title: x.Title, Caption: clip(x.Caption, 140), Status: x.Status, Scheduled: int(x.ScheduledTargets)})
		}
	}
	return id, out, err
}

// handleArticlePosts previews: which posts of the article would be cancelled.
func (s *Service) handleArticlePosts(w http.ResponseWriter, r *http.Request) error {
	_, out, err := s.articlePosts(r)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, map[string]any{"posts": out})
	return nil
}

// handleCancelArticlePosts stops every scheduled post of an article.
func (s *Service) handleCancelArticlePosts(w http.ResponseWriter, r *http.Request) error {
	if s.Engine == nil {
		return errEngine
	}
	reason, err := decodeReason(w, r)
	if err != nil {
		return err
	}
	_, found, err := s.articlePosts(r)
	if err != nil {
		return err
	}
	ids := make([]uuid.UUID, len(found))
	for i, p := range found {
		ids[i] = p.PostID
	}
	httpx.Data(w, http.StatusOK, map[string]any{"results": s.cancelMany(r.Context(), r.UserAgent(), ids, reason)})
	return nil
}
