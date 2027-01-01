// Package posts implements the composer and post lifecycle API: drafts with immutable versions, per-platform
// overrides, UTM links, previews with capability validation, duplication, scheduling/publish-now/cancel/retry through
// the publishing engine, the calendar and queue views, queue pause/resume, campaigns, templates and link previews.
package posts

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace"
)

// ScheduleInput mirrors publishing.ScheduleInput (agreed with the publishing engine).
type ScheduleInput struct {
	WorkspaceID, BrandID, PostID, VersionID uuid.UUID
	Mode                                    string // at | queue | next_slot
	At                                      *time.Time
	LocalDate, LocalTime, Timezone          string
	ActorType                               string
	ActorUserID                             *uuid.UUID
	IgnorePeriods                           bool
}

// TargetSchedule mirrors publishing.TargetSchedule.
type TargetSchedule struct {
	TargetID    uuid.UUID
	ScheduledAt time.Time
}

// Engine is the part of the publishing engine the posts API uses. Every method runs inside the caller's transaction
// and owns target/post status changes. Rule violations come back as *httpx.Error (422 schedule_rule_violation), bad
// state as 409 and unknown targets as 404. Wire it with posts.FromPublishing(engine) or an adapter.
type Engine interface {
	Schedule(ctx context.Context, q *store.Queries, in ScheduleInput) ([]TargetSchedule, error)
	PublishNow(ctx context.Context, q *store.Queries, in ScheduleInput) ([]TargetSchedule, error)
	CancelTargets(ctx context.Context, q *store.Queries, workspaceID uuid.UUID, targetIDs []uuid.UUID, reason string) error
	RetryTarget(ctx context.Context, q *store.Queries, workspaceID, targetID uuid.UUID) error
	// RetryFailedTargets returns how many targets are sent again and how many, possibly published, are only checked.
	RetryFailedTargets(ctx context.Context, q *store.Queries, workspaceID, postID uuid.UUID) (retried, checking int, err error)
	ResolveTarget(ctx context.Context, q *store.Queries, workspaceID, targetID uuid.UUID, published bool, externalURL string) error
	ApplyPause(ctx context.Context, q *store.Queries, pause store.QueuePause) (int, error)
	// ApplyResume moves held destinations on; with now, what is overdue goes out at once where the rules allow.
	ApplyResume(ctx context.Context, q *store.Queries, p store.QueuePause, now ...bool) (int, error)
	LockHeldPosts(ctx context.Context, q *store.Queries, p store.QueuePause) error
	DeletePublished(ctx context.Context, workspaceID, targetID uuid.UUID, record func(context.Context, *store.Queries, string, string) error) error
	// FirstCommentPlan says what deleting a destination would do with its first comment.
	FirstCommentPlan(ctx context.Context, q *store.Queries, provider string, targetID uuid.UUID) (string, error)
	// OverduePosts lists the posts a pause holds whose time has passed.
	OverduePosts(ctx context.Context, q *store.Queries, p store.QueuePause) ([]uuid.UUID, error)
	CountResume(ctx context.Context, q *store.Queries, p store.QueuePause) (publishing.ResumeCounts, error)
	// CanDelete reports whether the platform's API can delete a published post.
	CanDelete(provider string) bool
}

// MediaSigner signs media URLs for post detail views (media.Service implements it).
type MediaSigner interface {
	SignedURL(ctx context.Context, storageKey string, ttl time.Duration) (string, error)
}

// Service holds the posts API dependencies. Engine and Media are optional (scheduling endpoints answer 503 without
// an engine).
type Service struct {
	Pool     *pgxpool.Pool
	Approval *approval.Service
	Engine   Engine
	Media    MediaSigner
	Fetcher  *safehttp.Client
	// Notifier reports emergency stops; optional.
	Notifier *notify.Notifier
	now      func() time.Time
}

// New builds the service. approvalSvc is required (posts and approvals share the version/approval invariants).
func New(pool *pgxpool.Pool, approvalSvc *approval.Service, engine Engine, media MediaSigner) *Service {
	return &Service{Pool: pool, Approval: approvalSvc, Engine: engine, Media: media, Fetcher: safehttp.New(safehttp.Options{}), now: time.Now}
}

// Routes mounts the workspace-scoped routes. Routes are flat (no sub-router for /posts/{postID}) so approval.Routes
// can share the same router.
func (s *Service) Routes(r chi.Router) {
	read := workspace.Require(rbac.PermPostsRead)
	draft := workspace.Require(rbac.PermPostsDraft)
	sched := workspace.Require(rbac.PermPostsSchedule)
	publish := workspace.Require(rbac.PermPostsPublish)
	r.With(read).Get("/posts", httpx.Handle(s.handleList))
	r.With(draft).Post("/posts", httpx.Handle(s.handleCreate))
	r.With(draft).Post("/posts/preview", httpx.Handle(s.handlePreviewDraft))
	r.With(read).Get("/posts/{postID}", httpx.Handle(s.handleGet))
	r.With(draft).Patch("/posts/{postID}", httpx.Handle(s.handleUpdate))
	r.With(workspace.Require(rbac.PermPostsDelete)).Delete("/posts/{postID}", httpx.Handle(s.handleDelete))
	r.With(draft).Post("/posts/{postID}/duplicate", httpx.Handle(s.handleDuplicate))
	r.With(read).Get("/posts/{postID}/preview", httpx.Handle(s.handlePreview))
	r.With(read).Get("/posts/{postID}/versions/{versionID}", httpx.Handle(s.handleGetVersion))
	r.With(sched).Post("/posts/{postID}/schedule", httpx.Handle(s.handleSchedule))
	r.With(publish).Post("/posts/{postID}/publish-now", httpx.Handle(s.handlePublishNow))
	r.With(sched).Post("/posts/{postID}/cancel", httpx.Handle(s.handleCancel))
	r.With(sched, workspace.Require(rbac.PermPostsDelete)).Post("/posts/bulk/cancel", httpx.Handle(s.handleBulkCancel))
	r.With(sched).Post("/posts/bulk/schedule", httpx.Handle(s.handleBulkSchedule))
	r.With(read).Get("/articles/{articleID}/scheduled-posts", httpx.Handle(s.handleArticlePosts))
	r.With(sched, workspace.Require(rbac.PermPostsDelete)).Post("/articles/{articleID}/cancel-posts", httpx.Handle(s.handleCancelArticlePosts))
	// Deleting a public post cannot be undone: a signed-in person only.
	r.With(workspace.RequireSession, publish, workspace.Require(rbac.PermPostsDelete)).Post("/posts/{postID}/targets/{targetID}/mark-removed", httpx.Handle(s.handleMarkRemoved))
	r.With(workspace.RequireSession, publish, workspace.Require(rbac.PermPostsDelete)).Post("/posts/{postID}/targets/{targetID}/delete-published", httpx.Handle(s.handleDeletePublished))
	r.With(publish).Post("/posts/{postID}/retry-failed", httpx.Handle(s.handleRetryFailed))
	r.With(publish).Post("/posts/{postID}/targets/{targetID}/retry", httpx.Handle(s.handleRetryTarget))
	r.With(publish).Post("/posts/{postID}/targets/{targetID}/resolve", httpx.Handle(s.handleResolveTarget))
	r.With(read).Get("/calendar", httpx.Handle(s.handleCalendar))
	r.With(read).Get("/queue", httpx.Handle(s.handleQueue))
	r.With(workspace.Require(rbac.PermQueueControl)).Post("/queue/pause", httpx.Handle(s.handlePause))
	r.With(workspace.Require(rbac.PermQueueControl)).Post("/queue/resume", httpx.Handle(s.handleResume))
	r.With(workspace.Require(rbac.PermQueueControl)).Get("/queue/resume-preview", httpx.Handle(s.handleResumePreview))
	r.With(read).Get("/campaigns", httpx.Handle(s.handleListCampaigns))
	r.With(workspace.Require(rbac.PermCampaignsManage)).Post("/campaigns", httpx.Handle(s.handleCreateCampaign))
	r.With(read).Get("/campaigns/{campaignID}", httpx.Handle(s.handleGetCampaign))
	r.With(workspace.Require(rbac.PermCampaignsManage)).Patch("/campaigns/{campaignID}", httpx.Handle(s.handleUpdateCampaign))
	r.With(workspace.Require(rbac.PermCampaignsManage)).Delete("/campaigns/{campaignID}", httpx.Handle(s.handleDeleteCampaign))
	r.With(read).Get("/templates", httpx.Handle(s.handleListTemplates))
	r.With(workspace.Require(rbac.PermCampaignsManage)).Post("/templates", httpx.Handle(s.handleCreateTemplate))
	r.With(read).Get("/templates/{templateID}", httpx.Handle(s.handleGetTemplate))
	r.With(workspace.Require(rbac.PermCampaignsManage)).Patch("/templates/{templateID}", httpx.Handle(s.handleUpdateTemplate))
	r.With(workspace.Require(rbac.PermCampaignsManage)).Delete("/templates/{templateID}", httpx.Handle(s.handleDeleteTemplate))
	r.With(draft).Get("/link-preview", httpx.Handle(s.handleLinkPreview))
}

func (s *Service) q() *store.Queries { return store.New(s.Pool) }

var errEngine = &httpx.Error{Status: http.StatusServiceUnavailable, Code: "engine_unavailable", Message: "the publishing engine is not configured"}

func urlUUID(r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	return id, err == nil
}

// opt distinguishes "absent" from "null" in PATCH bodies.
type opt[T any] struct {
	Set  bool
	Null bool
	V    T
}

func (o *opt[T]) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Null = true
		return nil
	}
	return json.Unmarshal(b, &o.V)
}

func parseLimit(r *http.Request, def, maxN int, v httpx.Validation) int {
	if s := r.URL.Query().Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > maxN {
			v.Add("limit", "must be 1-"+strconv.Itoa(maxN))
			return def
		}
		return n
	}
	return def
}

func trimmed(ss []string) []string {
	out := make([]string, 0, len(ss))
	for _, x := range ss {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

var postStatuses = []string{"DRAFT", "PENDING_REVIEW", "APPROVED", "REJECTED", "SCHEDULED", "QUEUED", "PROCESSING", "PUBLISHED", "PARTIALLY_PUBLISHED",
	"FAILED", "UNKNOWN", "CANCELLED", "EXPIRED", "PAUSED"}

func validStatuses(ss []string) bool {
	for _, x := range ss {
		if !slices.Contains(postStatuses, x) {
			return false
		}
	}
	return true
}
