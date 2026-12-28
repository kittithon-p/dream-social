package series

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/scheduling"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace"
)

// previewShown is how many times the preview lists.
const previewShown = 5

// Routes are mounted under /api/v1/workspaces/{workspaceID}.
func (s *Service) Routes(r chi.Router) {
	read := workspace.Require(rbac.PermPostsRead)
	schedule := workspace.Require(rbac.PermPostsSchedule)
	r.With(schedule).Post("/posts/{postID}/series/preview", httpx.Handle(s.handlePreview))
	r.With(schedule).Post("/posts/{postID}/series", httpx.Handle(s.handleCreate))
	r.With(read).Get("/series", httpx.Handle(s.handleList))
	r.With(read).Get("/series/{seriesID}", httpx.Handle(s.handleGet))
	r.With(schedule).Post("/series/{seriesID}/pause", httpx.Handle(s.stateChange("paused", "post.series_pause")))
	r.With(schedule).Post("/series/{seriesID}/resume", httpx.Handle(s.stateChange("active", "post.series_resume")))
	r.With(schedule).Post("/series/{seriesID}/stop", httpx.Handle(s.stateChange("stopped", "post.series_stop")))
	r.With(schedule).Post("/series/{seriesID}/update-content", httpx.Handle(s.handleUpdateContent))
}

// Preview tells how many posts a rule makes and when the first go out, before anything is saved.
type Preview struct {
	Timezone string          `json:"timezone"`
	Count    int             `json:"count"`
	First    []PreviewedTime `json:"first"`
	// Warnings are codes about the rule as a whole; nothing is refused for them.
	Warnings []string `json:"warnings"`
}

// PreviewedTime is one of the first times, with the posting rules it would break today.
type PreviewedTime struct {
	Occurrence
	Refused []string `json:"refused"`
}

// DTO is the API view of a series.
type DTO struct {
	ID           uuid.UUID      `json:"id"`
	BrandID      uuid.UUID      `json:"brand_id"`
	SourcePostID uuid.UUID      `json:"source_post_id"`
	Timezone     string         `json:"timezone"`
	Rule         Rule           `json:"rule"`
	State        string         `json:"state"`
	PauseReason  string         `json:"pause_reason"`
	Counts       map[string]int `json:"counts"`
	// ContentChanged: the source was edited since; "update content" uses the new text for posts not yet created.
	ContentChanged bool `json:"content_changed"`
	// SkipsApproval: copies go out without an approval, because a person who may publish decided about this text.
	SkipsApproval bool `json:"skips_approval"`
	// MadeByAI: an AI set the series up or changed it once; its copies always follow the approval policy.
	MadeByAI    bool      `json:"made_by_ai"`
	CreatedAt   time.Time `json:"created_at"`
	Occurrences []Entry   `json:"occurrences,omitempty"`
}

// Entry is one time of a series and what became of it.
type Entry struct {
	Local      string     `json:"local"`
	At         time.Time  `json:"at"`
	State      string     `json:"state"`
	ReasonCode string     `json:"reason_code"`
	PostID     *uuid.UUID `json:"post_id"`
}

var errNotFound = httpx.NotFound("series not found")

// source loads the post to repeat and checks that it can be.
func (s *Service) source(r *http.Request, q *store.Queries) (store.Post, store.PostVersion, string, error) {
	var v store.PostVersion
	post, err := approval.LoadPost(r, q, false)
	if err != nil {
		return post, v, "", err
	}
	if b, err := q.GetBrand(r.Context(), store.GetBrandParams{WorkspaceID: post.WorkspaceID, ID: post.BrandID}); err != nil {
		return post, v, "", err
	} else if b.Status != "active" {
		return post, v, "", httpx.Coded(http.StatusConflict, "brand_inactive", nil)
	}
	if post.CurrentVersionID == nil {
		return post, v, "", httpx.Conflict("no_content", "post has no content")
	}
	if v, err = q.GetPostVersion(r.Context(), *post.CurrentVersionID); err != nil {
		return post, v, "", err
	}
	targets, err := q.ListTargetsForVersion(r.Context(), v.ID)
	if err != nil {
		return post, v, "", err
	}
	if len(targets) == 0 {
		return post, v, "", httpx.Validation{"targets": "choose the accounts of the post first"}.Err()
	}
	zone, err := q.BrandZone(r.Context(), post.BrandID)
	return post, v, zone, err
}

func (s *Service) times(rule Rule, zone string) ([]Occurrence, error) {
	out, err := rule.Times(zone, s.Now())
	if err != nil {
		return nil, httpx.Validation{"rule": err.Error()}.Err()
	}
	return out, nil
}

func (s *Service) handlePreview(w http.ResponseWriter, r *http.Request) error {
	var rule Rule
	if err := httpx.DecodeJSON(w, r, &rule); err != nil {
		return err
	}
	ctx := r.Context()
	q := store.New(s.Pool)
	post, v, zone, err := s.source(r, q)
	if err != nil {
		return err
	}
	all, err := s.times(rule, zone)
	if err != nil {
		return err
	}
	targets, err := q.ListTargetsForVersion(ctx, v.ID)
	if err != nil {
		return err
	}
	out := Preview{Timezone: zone, Count: len(all), First: []PreviewedTime{}, Warnings: []string{}}
	// X refuses, or limits the reach of, texts posted again word for word.
	if len(all) > 1 {
		for _, t := range targets {
			a, err := q.GetSocialAccountByID(ctx, t.SocialAccountID)
			if err != nil {
				return err
			}
			if a.Provider == social.X {
				out.Warnings = append(out.Warnings, "x_identical_text")
				break
			}
		}
	}
	for _, o := range all[:min(len(all), previewShown)] {
		p := PreviewedTime{Occurrence: o, Refused: []string{}}
		for _, t := range targets {
			vs, err := s.Sched.Validate(ctx, q, scheduling.Target{WorkspaceID: post.WorkspaceID, BrandID: post.BrandID, AccountID: t.SocialAccountID,
				Format: t.ContentFormat, ContentKind: post.ContentKind, ExpiresAt: post.ExpiresAt, StrictExpiry: post.StrictExpiry}, o.At)
			if err != nil {
				return err
			}
			for _, x := range vs {
				p.Refused = append(p.Refused, x.Code)
			}
		}
		out.First = append(out.First, p)
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

// maxSeriesPerBrand bounds how many recurring posts of one brand still have posts to make: each is work for the
// scheduler and posts for the approvers every week.
const maxSeriesPerBrand = 50

// createRequest is a rule and the version of the post the caller looked at.
type createRequest struct {
	Rule
	versionRequest
}

// versionRequest names the version the caller looked at. Only a named version may go out without an approval.
type versionRequest struct {
	VersionID *uuid.UUID `json:"version_id"`
}

func (s *Service) handleCreate(w http.ResponseWriter, r *http.Request) error {
	var req createRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	rule := req.Rule
	ctx := r.Context()
	access := identity.AccessFrom(ctx)
	p := identity.PrincipalFrom(ctx)
	if p == nil {
		return httpx.Forbidden("forbidden", "sign in")
	}
	var ser store.PostSeries
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		post, v, zone, err := s.source(r, q)
		if err != nil {
			return err
		}
		if err := approval.CheckSeen(post, req.VersionID); err != nil {
			return err
		}
		all, err := s.times(rule, zone)
		if err != nil {
			return err
		}
		if err := q.LockSeriesCreation(ctx, post.BrandID.String()); err != nil {
			return err
		}
		if n, err := q.CountLiveSeries(ctx, post.BrandID); err != nil {
			return err
		} else if n >= maxSeriesPerBrand {
			return httpx.Coded(http.StatusConflict, "series_limit", map[string]any{"max": maxSeriesPerBrand})
		}
		direct, err := approval.MayPublishDirectly(ctx, q, post)
		if err != nil {
			return err
		}
		byAI, err := approval.ActsForAI(ctx, q, post)
		if err != nil {
			return err
		}
		ser, err = q.CreateSeries(ctx, store.CreateSeriesParams{WorkspaceID: access.WorkspaceID, BrandID: post.BrandID, SourcePostID: post.ID, SourceVersionID: v.ID,
			Timezone: zone, Rule: marshalRule(rule), CreatedBy: p.UserID, MadeByAi: byAI, SkipsApproval: direct && req.VersionID != nil})
		if err != nil {
			return err
		}
		for _, o := range all {
			if err := q.CreateOccurrence(ctx, store.CreateOccurrenceParams{SeriesID: ser.ID, WorkspaceID: access.WorkspaceID, LocalAt: o.Local, DueAt: o.At}); err != nil {
				return err
			}
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &access.WorkspaceID, BrandID: &post.BrandID, Action: "post.series_create",
			TargetType: "post", TargetID: post.ID.String(), Metadata: map[string]any{"series_id": ser.ID.String(), "posts": len(all)}})
	})
	if err != nil {
		return err
	}
	// The posts of the next weeks appear at once; the scheduler makes them if this fails.
	if err := s.materialize(context.WithoutCancel(ctx), ser.ID); err != nil {
		slog.WarnContext(ctx, "series: posts not created yet", "series_id", ser.ID, "err", err)
	}
	return s.answer(w, r, ser.ID, http.StatusCreated)
}

// load returns a series the caller may see.
func load(r *http.Request, q *store.Queries) (store.PostSeries, error) {
	access := identity.AccessFrom(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "seriesID"))
	if err != nil {
		return store.PostSeries{}, errNotFound
	}
	ser, err := q.GetSeries(r.Context(), store.GetSeriesParams{WorkspaceID: access.WorkspaceID, ID: id})
	if db.IsNotFound(err) || (err == nil && !access.CanAccessBrand(ser.BrandID)) {
		return ser, errNotFound
	}
	return ser, err
}

func toDTOs(ctx context.Context, q *store.Queries, rows []store.PostSeries) ([]DTO, error) {
	out := make([]DTO, 0, len(rows))
	ids := make([]uuid.UUID, 0, len(rows))
	for _, s := range rows {
		var rule Rule
		if err := json.Unmarshal(s.Rule, &rule); err != nil {
			return nil, err
		}
		src, err := q.GetPost(ctx, store.GetPostParams{WorkspaceID: s.WorkspaceID, ID: s.SourcePostID})
		if err != nil && !db.IsNotFound(err) {
			return nil, err
		}
		out = append(out, DTO{ID: s.ID, BrandID: s.BrandID, SourcePostID: s.SourcePostID, Timezone: s.Timezone, Rule: rule, State: s.State,
			PauseReason: s.PauseReason, Counts: map[string]int{}, CreatedAt: s.CreatedAt,
			ContentChanged: src.CurrentVersionID != nil && *src.CurrentVersionID != s.SourceVersionID, SkipsApproval: s.SkipsApproval && !s.MadeByAi, MadeByAI: s.MadeByAi})
		ids = append(ids, s.ID)
	}
	counts, err := q.CountOccurrences(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, c := range counts {
		for i := range out {
			if out[i].ID == c.SeriesID {
				out[i].Counts[c.State] = int(c.N)
			}
		}
	}
	return out, nil
}

func (s *Service) answer(w http.ResponseWriter, r *http.Request, id uuid.UUID, status int) error {
	ctx := r.Context()
	q := store.New(s.Pool)
	ser, err := q.GetSeries(ctx, store.GetSeriesParams{WorkspaceID: identity.AccessFrom(ctx).WorkspaceID, ID: id})
	if err != nil {
		return err
	}
	out, err := toDTOs(ctx, q, []store.PostSeries{ser})
	if err != nil {
		return err
	}
	occ, err := q.ListOccurrences(ctx, id)
	if err != nil {
		return err
	}
	out[0].Occurrences = make([]Entry, 0, len(occ))
	for _, o := range occ {
		out[0].Occurrences = append(out[0].Occurrences, Entry{Local: o.LocalAt, At: o.DueAt, State: o.State, ReasonCode: o.ReasonCode, PostID: o.PostID})
	}
	httpx.Data(w, status, out[0])
	return nil
}

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) error {
	ser, err := load(r, store.New(s.Pool))
	if err != nil {
		return err
	}
	return s.answer(w, r, ser.ID, http.StatusOK)
}

func (s *Service) handleList(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	access := identity.AccessFrom(ctx)
	q := store.New(s.Pool)
	arg := store.ListSeriesParams{WorkspaceID: access.WorkspaceID, BrandIds: access.BrandFilter()}
	if raw := r.URL.Query().Get("post_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return httpx.Validation{"post_id": "invalid id"}.Err()
		}
		arg.PostID = &id
	}
	rows, err := q.ListSeries(ctx, arg)
	if err != nil {
		return err
	}
	out, err := toDTOs(ctx, q, rows)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

type stopRequest struct {
	CancelPosts bool `json:"cancel_posts"`
}

// stateChange pauses, resumes or stops a series. Pausing and stopping can cancel the posts that have not gone out.
func (s *Service) stateChange(state, action string) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		var req stopRequest
		if r.ContentLength != 0 {
			if err := httpx.DecodeJSON(w, r, &req); err != nil {
				return err
			}
		}
		ctx := r.Context()
		var id uuid.UUID
		err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
			ser, err := load(r, q)
			if err != nil {
				return err
			}
			if ser, err = q.LockSeries(ctx, ser.ID); err != nil {
				return err
			}
			id = ser.ID
			if ser.State == "stopped" {
				return httpx.Conflict("series_stopped", "a stopped series cannot be changed")
			}
			// Continuing a series whose creator lost the right to schedule makes the caller responsible for it. The text is not
			// shown to them, so it still waits for an approval if it did before.
			if p := identity.PrincipalFrom(ctx); state == "active" && ser.PauseReason == "creator_lost_access" && p != nil {
				direct, byAI, err := takesOver(ctx, q, ser)
				if err != nil {
					return err
				}
				if err := q.SetSeriesOwner(ctx, store.SetSeriesOwnerParams{CreatedBy: p.UserID, SkipsApproval: direct && ser.SkipsApproval, ByAi: byAI, ID: ser.ID}); err != nil {
					return err
				}
			}
			// Pausing a series that is paused already keeps the reason: continuing depends on it.
			reason := ""
			if state == "paused" && ser.State == "paused" {
				reason = ser.PauseReason
			}
			if err := q.SetSeriesState(ctx, store.SetSeriesStateParams{State: state, PauseReason: reason, ID: ser.ID}); err != nil {
				return err
			}
			if state == "stopped" {
				if err := q.CancelPlannedOccurrences(ctx, ser.ID); err != nil {
					return err
				}
			}
			if req.CancelPosts && state != "active" {
				if err := s.cancelPosts(ctx, q, ser); err != nil {
					return err
				}
			}
			return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &ser.WorkspaceID, BrandID: &ser.BrandID, Action: action, TargetType: "post",
				TargetID: ser.SourcePostID.String(), Metadata: map[string]any{"series_id": ser.ID.String(), "cancel_posts": req.CancelPosts}})
		})
		if err != nil {
			return err
		}
		return s.answer(w, r, id, http.StatusOK)
	}
}

// takesOver reports what a caller who continues the series of somebody else brings along: whether they may publish its
// source without an approval, and whether an AI is behind them.
func takesOver(ctx context.Context, q *store.Queries, ser store.PostSeries) (direct, byAI bool, err error) {
	src, err := q.GetPost(ctx, store.GetPostParams{WorkspaceID: ser.WorkspaceID, ID: ser.SourcePostID})
	if err != nil {
		return false, false, ignoreNoRows(err)
	}
	if direct, err = approval.MayPublishDirectly(ctx, q, src); err != nil {
		return false, false, err
	}
	byAI, err = approval.ActsForAI(ctx, q, src)
	return direct, byAI, err
}

// cancelPosts stops the posts of the series that have not gone out: scheduled ones are cancelled, copies still waiting
// for approval are withdrawn.
func (s *Service) cancelPosts(ctx context.Context, q *store.Queries, ser store.PostSeries) error {
	open, err := q.OpenOccurrencePosts(ctx, ser.ID)
	if err != nil {
		return err
	}
	for _, o := range open {
		post, err := q.GetPostByIDForUpdate(ctx, *o.PostID)
		if err != nil {
			return ignoreNoRows(err)
		}
		if err := s.Approval.StopScheduled(ctx, q, post, "cancelled_by_user"); err != nil {
			return err
		}
		// A copy that was never scheduled is withdrawn; the others keep their record.
		switch post.Status {
		case "DRAFT", "PENDING_REVIEW", "APPROVED", "REJECTED":
			if _, err := s.Approval.Supersede(ctx, q, post, "cancelled_by_user"); err != nil {
				return err
			}
			if err := q.SoftDeletePost(ctx, post.ID); err != nil {
				return err
			}
		}
		if err := q.SetOccurrence(ctx, store.SetOccurrenceParams{State: stateCancelled, ID: o.ID}); err != nil {
			return err
		}
	}
	return nil
}

// handleUpdateContent makes posts not yet created use the source as it is now.
func (s *Service) handleUpdateContent(w http.ResponseWriter, r *http.Request) error {
	var req versionRequest
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &req); err != nil {
			return err
		}
	}
	ctx := r.Context()
	var id uuid.UUID
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		ser, err := load(r, q)
		if err != nil {
			return err
		}
		if ser, err = q.LockSeries(ctx, ser.ID); err != nil {
			return err
		}
		id = ser.ID
		if ser.State == "stopped" {
			return httpx.Conflict("series_stopped", "a stopped series cannot be changed")
		}
		p := identity.PrincipalFrom(ctx)
		if p == nil {
			return httpx.Forbidden("forbidden", "sign in")
		}
		src, err := q.GetPost(ctx, store.GetPostParams{WorkspaceID: ser.WorkspaceID, ID: ser.SourcePostID})
		if err != nil || src.CurrentVersionID == nil {
			return errNotFound
		}
		if err := approval.CheckSeen(src, req.VersionID); err != nil {
			return err
		}
		direct, err := approval.MayPublishDirectly(ctx, q, src)
		if err != nil {
			return err
		}
		byAI, err := approval.ActsForAI(ctx, q, src)
		if err != nil {
			return err
		}
		if err := q.SetSeriesSource(ctx, store.SetSeriesSourceParams{SourceVersionID: *src.CurrentVersionID, CreatedBy: p.UserID, SkipsApproval: direct && req.VersionID != nil, ByAi: byAI, ID: ser.ID}); err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &ser.WorkspaceID, BrandID: &ser.BrandID, Action: "post.series_update",
			TargetType: "post", TargetID: ser.SourcePostID.String(), Metadata: map[string]any{"series_id": ser.ID.String()}})
	})
	if err != nil {
		return err
	}
	return s.answer(w, r, id, http.StatusOK)
}
