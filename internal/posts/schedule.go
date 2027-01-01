package posts

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
	"github.com/kittithon-p/dream-social/internal/posts/compose"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/scheduling"
	"github.com/kittithon-p/dream-social/internal/store"
)

type scheduleRequest struct {
	Mode      string     `json:"mode"`       // at | queue | next_slot
	At        *time.Time `json:"at"`         // RFC 3339 instant (mode=at)
	LocalDate string     `json:"local_date"` // or YYYY-MM-DD + HH:MM + IANA zone (mode=at), DST-safe
	LocalTime string     `json:"local_time"`
	Timezone  string     `json:"timezone"`
	versionRequest
}

// versionRequest names the version the caller looked at; another current version is refused with version_conflict, and
// nothing is published without an approval unless it is named.
type versionRequest struct {
	VersionID *uuid.UUID `json:"version_id"`
}

// ScheduleResponse lists the resolved time of each target.
type ScheduleResponse struct {
	PostID     uuid.UUID        `json:"post_id"`
	PostStatus string           `json:"post_status"`
	Targets    []TargetSchedDTO `json:"targets"`
}

// TargetSchedDTO is one scheduled target.
type TargetSchedDTO struct {
	TargetID    uuid.UUID `json:"target_id"`
	ScheduledAt time.Time `json:"scheduled_at"`
}

// schedulable statuses (the engine re-checks the exact transition).
var schedulable = []string{"APPROVED", "SCHEDULED", "PAUSED", "CANCELLED", "FAILED", "EXPIRED"}

// releasable statuses: a caller with the permission to publish needs no approval for them.
var releasable = []string{"DRAFT", "PENDING_REVIEW", "REJECTED", "CANCELLED", "FAILED", "EXPIRED"}

// readyToPublish checks the approval gate and re-validates content. The current version must be approved, unless the caller
// may publish without an approval and names the version they looked at (seen): then it is released in their name, which
// released reports. A request that names none asks for an approval as before, so that no client publishes a text unread.
func (s *Service) readyToPublish(ctx context.Context, q *store.Queries, post store.Post, seen *uuid.UUID) (v store.PostVersion, released bool, err error) {
	if err := approval.CheckSeen(post, seen); err != nil {
		return v, false, err
	}
	if post.CurrentVersionID == nil || post.ApprovedVersionID == nil || *post.ApprovedVersionID != *post.CurrentVersionID {
		if post.CurrentVersionID != nil && slices.Contains(releasable, post.Status) {
			if released, err = approval.MayPublishDirectly(ctx, q, post); err != nil {
				return v, false, err
			}
		}
		if !released || seen == nil {
			e := codedError(http.StatusConflict, "approval_required", nil)
			e.Details = map[string]string{"status": post.Status}
			if released {
				e.Details["version_id"] = "name the version to publish it without an approval"
			}
			return v, false, e
		}
	} else if !slices.Contains(schedulable, post.Status) {
		return v, false, codedError(http.StatusConflict, "invalid_status", map[string]any{"status": post.Status})
	}
	if v, err = q.GetPostVersion(ctx, *post.CurrentVersionID); err != nil {
		return v, false, err
	}
	c, err := compose.LoadVersion(ctx, q, post, v)
	if err != nil {
		return v, false, err
	}
	if _, issues := compose.Check(c, v.CampaignUtm, true); compose.HasErrors(issues) {
		return v, false, approval.ValidationError(issues)
	}
	if released {
		err = s.Approval.Release(ctx, q, post, v, c, approval.ActorFrom(ctx))
	}
	return v, released, err
}

// publishMeta is the audit record of a version sent on its way; it says when nobody approved it.
func publishMeta(v store.PostVersion, targets int, released bool, more map[string]any) map[string]any {
	m := map[string]any{"version_id": v.ID.String(), "targets": targets}
	if released {
		m["without_approval"] = true
	}
	maps.Copy(m, more)
	return m
}

func (s *Service) scheduleInput(ctx context.Context, post store.Post, v store.PostVersion, mode string) ScheduleInput {
	typ, uid, _ := actorFields(ctx)
	return ScheduleInput{WorkspaceID: post.WorkspaceID, BrandID: post.BrandID, PostID: post.ID, VersionID: v.ID, Mode: mode, ActorType: typ, ActorUserID: uid}
}

func toSchedDTO(ts []TargetSchedule) []TargetSchedDTO {
	out := make([]TargetSchedDTO, 0, len(ts))
	for _, t := range ts {
		out = append(out, TargetSchedDTO{TargetID: t.TargetID, ScheduledAt: t.ScheduledAt.UTC()})
	}
	return out
}

func (s *Service) handleSchedule(w http.ResponseWriter, r *http.Request) error {
	if s.Engine == nil {
		return errEngine
	}
	var req scheduleRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	v := httpx.Validation{}
	switch req.Mode {
	case "at":
		hasLocal := req.LocalDate != "" || req.LocalTime != ""
		v.Check(req.At != nil || hasLocal, "at", "required for mode at (or local_date + local_time + timezone)")
		v.Check(req.At == nil || !hasLocal, "at", "give either at or local_date/local_time, not both")
		if hasLocal {
			_, derr := time.Parse("2006-01-02", req.LocalDate)
			v.Check(derr == nil, "local_date", "must be YYYY-MM-DD")
			_, terr := time.Parse("15:04", req.LocalTime)
			v.Check(terr == nil, "local_time", "must be HH:MM")
		}
	case "queue", "next_slot":
		v.Check(req.At == nil && req.LocalDate == "", "at", "only for mode at")
	default:
		v.Add("mode", "must be at, queue or next_slot")
	}
	if req.Timezone != "" {
		_, err := time.LoadLocation(req.Timezone)
		v.Check(err == nil && req.Timezone != "Local", "timezone", "must be an IANA time zone")
	}
	if err := v.Err(); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	var out ScheduleResponse
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		post, err := approval.LoadPost(r, q, true)
		if err != nil {
			return err
		}
		ver, released, err := s.readyToPublish(ctx, q, post, req.VersionID)
		if err != nil {
			return err
		}
		in := s.scheduleInput(ctx, post, ver, req.Mode)
		if req.At != nil {
			at := req.At.UTC()
			in.At = &at
		}
		in.LocalDate, in.LocalTime, in.Timezone = req.LocalDate, req.LocalTime, req.Timezone
		if in.Timezone == "" {
			if b, err := q.GetBrand(ctx, store.GetBrandParams{WorkspaceID: a.WorkspaceID, ID: post.BrandID}); err == nil {
				in.Timezone = b.Timezone
			}
		}
		res, err := s.Engine.Schedule(ctx, q, in)
		if err != nil {
			return err
		}
		out = ScheduleResponse{PostID: post.ID, Targets: toSchedDTO(res)}
		if p, err := q.GetPost(ctx, store.GetPostParams{WorkspaceID: a.WorkspaceID, ID: post.ID}); err == nil {
			out.PostStatus = p.Status
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &post.BrandID, Action: "post.schedule", TargetType: "post",
			TargetID: post.ID.String(), Metadata: publishMeta(ver, len(res), released, map[string]any{"mode": req.Mode})})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func (s *Service) handlePublishNow(w http.ResponseWriter, r *http.Request) error {
	if s.Engine == nil {
		return errEngine
	}
	var req versionRequest
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &req); err != nil {
			return err
		}
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	var out ScheduleResponse
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		post, err := approval.LoadPost(r, q, true)
		if err != nil {
			return err
		}
		ver, released, err := s.readyToPublish(ctx, q, post, req.VersionID)
		if err != nil {
			return err
		}
		res, err := s.Engine.PublishNow(ctx, q, s.scheduleInput(ctx, post, ver, "now"))
		if err != nil {
			return err
		}
		out = ScheduleResponse{PostID: post.ID, Targets: toSchedDTO(res)}
		if p, err := q.GetPost(ctx, store.GetPostParams{WorkspaceID: a.WorkspaceID, ID: post.ID}); err == nil {
			out.PostStatus = p.Status
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &post.BrandID, Action: "post.publish_now", TargetType: "post",
			TargetID: post.ID.String(), Metadata: publishMeta(ver, len(res), released, nil)})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

type reasonRequest struct {
	Reason string `json:"reason"`
}

func decodeReason(w http.ResponseWriter, r *http.Request) (string, error) {
	var req reasonRequest
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &req); err != nil {
			return "", err
		}
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if utf8.RuneCountInString(req.Reason) > 500 {
		return "", httpx.Validation{"reason": "max 500 characters"}.Err()
	}
	return req.Reason, nil
}

func (s *Service) handleCancel(w http.ResponseWriter, r *http.Request) error {
	if s.Engine == nil {
		return errEngine
	}
	reason, err := decodeReason(w, r)
	if err != nil {
		return err
	}
	if reason == "" {
		reason = "cancelled_by_user"
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	var out map[string]any
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		post, err := approval.LoadPost(r, q, true)
		if err != nil {
			return err
		}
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
		p, err := q.GetPost(ctx, store.GetPostParams{WorkspaceID: a.WorkspaceID, ID: post.ID})
		if err != nil {
			return err
		}
		out = map[string]any{"post_id": post.ID, "post_status": p.Status, "cancelled_targets": len(ids)}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &post.BrandID, Action: "post.cancel", TargetType: "post",
			TargetID: post.ID.String(), Metadata: map[string]any{"targets": len(ids), "reason": reason}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func (s *Service) handleRetryFailed(w http.ResponseWriter, r *http.Request) error {
	if s.Engine == nil {
		return errEngine
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	var out map[string]any
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		post, err := approval.LoadPost(r, q, true)
		if err != nil {
			return err
		}
		n, checking, err := s.Engine.RetryFailedTargets(ctx, q, a.WorkspaceID, post.ID)
		if err != nil {
			return err
		}
		out = map[string]any{"post_id": post.ID, "retried_targets": n, "checking_targets": checking}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &post.BrandID, Action: "post.retry_failed", TargetType: "post",
			TargetID: post.ID.String(), Metadata: map[string]any{"targets": n, "checking": checking}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

// loadTarget loads a target of the post in the URL (404 when it belongs to another post/brand/workspace).
func loadTarget(r *http.Request, q *store.Queries, post store.Post) (store.PostTarget, error) {
	id, ok := urlUUID(r, "targetID")
	if !ok {
		return store.PostTarget{}, httpx.NotFound("target not found")
	}
	t, err := q.GetPostTargetForUpdate(r.Context(), id)
	if db.IsNotFound(err) || (err == nil && (t.PostID != post.ID || t.WorkspaceID != post.WorkspaceID)) {
		return store.PostTarget{}, httpx.NotFound("target not found")
	}
	return t, err
}

// humanDecision marks only a signed-in browser session: scripts, AI agents and MCP clients can never authorise the
// repeat of a request whose outcome nobody checked.
func humanDecision(ctx context.Context) context.Context {
	if identity.PrincipalFrom(ctx).IsSessionUser() {
		return publishing.WithHumanDecision(ctx)
	}
	return ctx
}

func (s *Service) handleRetryTarget(w http.ResponseWriter, r *http.Request) error {
	if s.Engine == nil {
		return errEngine
	}
	ctx := r.Context()
	ctx = humanDecision(ctx)
	a := identity.AccessFrom(ctx)
	var out store.PostTarget
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		post, err := approval.LoadPost(r, q, true)
		if err != nil {
			return err
		}
		t, err := loadTarget(r, q, post)
		if err != nil {
			return err
		}
		if err := s.Engine.RetryTarget(ctx, q, a.WorkspaceID, t.ID); err != nil {
			return err
		}
		if out, err = q.GetPostTarget(ctx, t.ID); err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &post.BrandID, Action: "post.target_retry", TargetType: "post_target",
			TargetID: t.ID.String(), Metadata: map[string]any{"post_id": post.ID.String(), "previous_status": t.Status}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, map[string]any{"target_id": out.ID, "status": out.Status, "scheduled_at": out.ScheduledAt})
	return nil
}

type resolveRequest struct {
	Published   *bool  `json:"published"`
	ExternalURL string `json:"external_url"`
}

// handleResolveTarget lets a person settle an UNKNOWN target after checking the platform by hand.
func (s *Service) handleResolveTarget(w http.ResponseWriter, r *http.Request) error {
	if s.Engine == nil {
		return errEngine
	}
	var req resolveRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	v := httpx.Validation{}
	v.Check(req.Published != nil, "published", "required")
	req.ExternalURL = strings.TrimSpace(req.ExternalURL)
	if req.Published != nil && *req.Published {
		u, err := url.Parse(req.ExternalURL)
		v.Check(err == nil && u.Scheme == "https" && u.Host != "" && len(req.ExternalURL) <= 2048, "external_url", "required https URL of the published post")
	}
	if err := v.Err(); err != nil {
		return err
	}
	if identity.PrincipalFrom(r.Context()).IsAIAgent {
		return codedError(http.StatusForbidden, "ai_agent_forbidden", nil)
	}
	if !*req.Published && !identity.PrincipalFrom(r.Context()).IsSessionUser() {
		return codedError(http.StatusForbidden, "session_required", nil)
	}
	ctx := humanDecision(r.Context()) // an API key may mark as published, but never authorises a resend
	a := identity.AccessFrom(ctx)
	var out store.PostTarget
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		post, err := approval.LoadPost(r, q, true)
		if err != nil {
			return err
		}
		t, err := loadTarget(r, q, post)
		if err != nil {
			return err
		}
		if err := s.Engine.ResolveTarget(ctx, q, a.WorkspaceID, t.ID, *req.Published, req.ExternalURL); err != nil {
			return err
		}
		if out, err = q.GetPostTarget(ctx, t.ID); err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &post.BrandID, Action: "post.target_resolve", TargetType: "post_target",
			TargetID: t.ID.String(), Metadata: map[string]any{"post_id": post.ID.String(), "published": *req.Published, "external_url": req.ExternalURL}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, map[string]any{"target_id": out.ID, "status": out.Status, "external_url": out.ExternalUrl})
	return nil
}

// --- calendar & queue -------------------------------------------------------------------------------------------

// CalendarItem is one target in the calendar.
type CalendarItem struct {
	SeriesID        *uuid.UUID `json:"series_id"`
	TargetID        uuid.UUID  `json:"target_id"`
	PostID          uuid.UUID  `json:"post_id"`
	BrandID         uuid.UUID  `json:"brand_id"`
	CampaignID      *uuid.UUID `json:"campaign_id"`
	SocialAccountID uuid.UUID  `json:"social_account_id"`
	AccountName     string     `json:"account_name"`
	Provider        string     `json:"provider"`
	ContentFormat   string     `json:"content_format"`
	ContentKind     string     `json:"content_kind"`
	Status          string     `json:"status"`
	Title           string     `json:"title"`
	CaptionExcerpt  string     `json:"caption_excerpt"`
	At              time.Time  `json:"at"`
	ScheduledAt     *time.Time `json:"scheduled_at"`
	PublishedAt     *time.Time `json:"published_at"`
	ExternalURL     *string    `json:"external_url"`
}

func parseInstant(s string, loc *time.Location) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	return time.ParseInLocation("2006-01-02", s, loc)
}

func brandFilter(r *http.Request, v httpx.Validation) ([]uuid.UUID, error) {
	a := identity.AccessFrom(r.Context())
	if s := r.URL.Query().Get("brand_id"); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			v.Add("brand_id", "invalid id")
			return nil, nil
		}
		if !a.CanAccessBrand(id) {
			return nil, httpx.NotFound("brand not found")
		}
		return []uuid.UUID{id}, nil
	}
	return a.BrandFilter(), nil
}

// calendarZone is the zone of the one brand being viewed, else the workspace's, else UTC.
func (s *Service) calendarZone(ctx context.Context, brand string, a *rbac.Access) (string, error) {
	if id, err := uuid.Parse(brand); err == nil && a.CanAccessBrand(id) {
		b, err := s.q().GetBrand(ctx, store.GetBrandParams{WorkspaceID: a.WorkspaceID, ID: id})
		if err == nil && b.Timezone != "" {
			return b.Timezone, nil
		}
		if err != nil && !db.IsNotFound(err) {
			return "", err
		}
	}
	ws, err := s.q().GetWorkspace(ctx, a.WorkspaceID)
	if err != nil {
		return "", err
	}
	if ws.Timezone == "" {
		return scheduling.DefaultTimezone, nil
	}
	return ws.Timezone, nil
}

func (s *Service) handleCalendar(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	qs := r.URL.Query()
	v := httpx.Validation{}
	tz := qs.Get("timezone")
	if tz == "" {
		var err error
		if tz, err = s.calendarZone(ctx, qs.Get("brand_id"), a); err != nil {
			return err
		}
	}
	loc, err := time.LoadLocation(tz)
	if err != nil || tz == "Local" {
		v.Add("timezone", "must be an IANA time zone")
		loc = time.UTC
	}
	from, ferr := parseInstant(qs.Get("from"), loc)
	to, terr := parseInstant(qs.Get("to"), loc)
	v.Check(ferr == nil, "from", "required: RFC 3339 or YYYY-MM-DD")
	v.Check(terr == nil, "to", "required: RFC 3339 or YYYY-MM-DD")
	if ferr == nil && terr == nil {
		if len(qs.Get("to")) == 10 {
			to = to.AddDate(0, 0, 1) // inclusive end date
		}
		v.Check(to.After(from), "to", "must be after from")
		v.Check(to.Sub(from) <= 100*24*time.Hour, "to", "range must be at most 100 days")
	}
	brands, err := brandFilter(r, v)
	if err != nil {
		return err
	}
	if err := v.Err(); err != nil {
		return err
	}
	rows, err := s.q().CalendarTargets(ctx, store.CalendarTargetsParams{WorkspaceID: a.WorkspaceID, BrandIds: brands, FromAt: &from, ToAt: &to})
	if err != nil {
		return err
	}
	postIDs := make([]uuid.UUID, 0, len(rows))
	for _, x := range rows {
		postIDs = append(postIDs, x.PostID)
	}
	series, err := seriesOf(ctx, s.q(), postIDs)
	if err != nil {
		return err
	}
	out := make([]CalendarItem, 0, len(rows))
	for _, x := range rows {
		at := x.ScheduledAt
		if x.PublishedAt != nil {
			at = x.PublishedAt
		}
		item := CalendarItem{TargetID: x.ID, PostID: x.PostID, BrandID: x.BrandID, CampaignID: x.CampaignID, SocialAccountID: x.SocialAccountID, AccountName: x.AccountName,
			Provider: x.Provider, ContentFormat: x.ContentFormat, ContentKind: x.ContentKind, Status: x.Status, Title: x.Title, CaptionExcerpt: clip(x.Caption, 140),
			ScheduledAt: x.ScheduledAt, PublishedAt: x.PublishedAt, ExternalURL: x.ExternalUrl, SeriesID: series[x.PostID]}
		if at != nil {
			item.At = at.UTC()
		}
		out = append(out, item)
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

// PauseDTO is an active queue pause.
type PauseDTO struct {
	ID              uuid.UUID  `json:"id"`
	BrandID         *uuid.UUID `json:"brand_id"`
	SocialAccountID *uuid.UUID `json:"social_account_id"`
	ContentKind     *string    `json:"content_kind"`
	Reason          string     `json:"reason"`
	IsEmergency     bool       `json:"is_emergency"`
	PausedByType    string     `json:"paused_by_type"`
	PausedByUserID  *uuid.UUID `json:"paused_by_user_id"`
	PausedAt        time.Time  `json:"paused_at"`
	ResumeAt        *time.Time `json:"resume_at"`
	ResumedAt       *time.Time `json:"resumed_at"`
}

func toPauseDTO(p store.QueuePause) PauseDTO {
	return PauseDTO{ID: p.ID, BrandID: p.BrandID, SocialAccountID: p.SocialAccountID, ContentKind: p.ContentKind, Reason: p.Reason, IsEmergency: p.IsEmergency,
		PausedByType: p.PausedByType, PausedByUserID: p.PausedByUserID, PausedAt: p.PausedAt, ResumeAt: p.ResumeAt, ResumedAt: p.ResumedAt}
}

// QueueItem is one pending target.
type QueueItem struct {
	TargetID           uuid.UUID       `json:"target_id"`
	PostID             uuid.UUID       `json:"post_id"`
	BrandID            uuid.UUID       `json:"brand_id"`
	SocialAccountID    uuid.UUID       `json:"social_account_id"`
	AccountName        string          `json:"account_name"`
	Provider           string          `json:"provider"`
	ContentFormat      string          `json:"content_format"`
	ContentKind        string          `json:"content_kind"`
	Status             string          `json:"status"`
	StatusReason       *string         `json:"status_reason"`
	StatusReasonCode   *string         `json:"status_reason_code"`
	StatusReasonParams json.RawMessage `json:"status_reason_params,omitempty"`
	Title              string          `json:"title"`
	CaptionExcerpt     string          `json:"caption_excerpt"`
	ScheduledAt        *time.Time      `json:"scheduled_at"`
}

func (s *Service) handleQueue(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	v := httpx.Validation{}
	limit := parseLimit(r, 200, 500, v)
	brands, err := brandFilter(r, v)
	if err != nil {
		return err
	}
	if err := v.Err(); err != nil {
		return err
	}
	q := s.q()
	rows, err := q.ListQueueTargets(ctx, store.ListQueueTargetsParams{WorkspaceID: a.WorkspaceID, BrandIds: brands, RowLimit: int32(limit + 1)}) //nolint:gosec // G115: ≤ 501
	if err != nil {
		return err
	}
	// One row more than asked for tells whether the list was cut.
	more := len(rows) > limit
	rows = rows[:min(len(rows), limit)]
	items := make([]QueueItem, 0, len(rows))
	for _, x := range rows {
		items = append(items, QueueItem{TargetID: x.ID, PostID: x.PostID, BrandID: x.BrandID, SocialAccountID: x.SocialAccountID, AccountName: x.AccountName, Provider: x.Provider,
			ContentFormat: x.ContentFormat, ContentKind: x.ContentKind, Status: x.Status, StatusReason: x.StatusReason, StatusReasonCode: x.StatusReasonCode, StatusReasonParams: x.StatusReasonParams, Title: x.Title, CaptionExcerpt: clip(x.Caption, 140), ScheduledAt: x.ScheduledAt})
	}
	pauses, err := q.ListActivePauses(ctx, a.WorkspaceID)
	if err != nil {
		return err
	}
	pd := make([]PauseDTO, 0, len(pauses))
	for _, p := range pauses {
		if p.BrandID != nil && !a.CanAccessBrand(*p.BrandID) {
			continue
		}
		if brands != nil && p.BrandID != nil && !slices.Contains(brands, *p.BrandID) {
			continue
		}
		pd = append(pd, toPauseDTO(p))
	}
	httpx.Data(w, http.StatusOK, map[string]any{"items": items, "pauses": pd, "has_more": more})
	return nil
}

type pauseRequest struct {
	BrandID         *uuid.UUID `json:"brand_id"`
	SocialAccountID *uuid.UUID `json:"social_account_id"`
	ContentKind     *string    `json:"content_kind"`
	Emergency       bool       `json:"emergency"`
	Reason          string     `json:"reason"`
	ResumeAt        *time.Time `json:"resume_at"`
}

// handlePause stops dispatching for a scope: the whole workspace (emergency stop, needs access to every brand), a
// brand, one account, or one content kind (reel/poster ...) within them.
func (s *Service) handlePause(w http.ResponseWriter, r *http.Request) error {
	var req pauseRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	v := httpx.Validation{}
	req.Reason = strings.TrimSpace(req.Reason)
	v.Check(req.Reason != "" && utf8.RuneCountInString(req.Reason) <= 500, "reason", "required, max 500 characters")
	if req.ContentKind != nil {
		v.Check(slices.Contains(contentKinds, *req.ContentKind), "content_kind", "must be one of "+strings.Join(contentKinds, ", "))
	}
	if req.ResumeAt != nil {
		v.Check(req.ResumeAt.After(s.now()), "resume_at", "must be in the future")
	}
	if err := v.Err(); err != nil {
		return err
	}
	var out map[string]any
	var stopID uuid.UUID
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		if req.SocialAccountID != nil {
			acct, err := q.GetSocialAccount(ctx, store.GetSocialAccountParams{WorkspaceID: a.WorkspaceID, ID: *req.SocialAccountID})
			if db.IsNotFound(err) || (err == nil && !a.CanAccessBrand(acct.BrandID)) {
				return httpx.NotFound("social account not found")
			}
			if err != nil {
				return err
			}
			if req.BrandID != nil && *req.BrandID != acct.BrandID {
				return httpx.Validation{"social_account_id": "belongs to another brand"}.Err()
			}
			req.BrandID = &acct.BrandID
		}
		if req.BrandID != nil {
			if _, err := loadBrand(ctx, q, *req.BrandID); err != nil {
				return err
			}
		} else if !a.AllBrands {
			return httpx.Forbidden("brand_scope", "members limited to specific brands must choose a brand to pause")
		}
		typ, uid, _ := actorFields(ctx)
		pause, err := q.CreateQueuePause(ctx, store.CreateQueuePauseParams{WorkspaceID: a.WorkspaceID, BrandID: req.BrandID, SocialAccountID: req.SocialAccountID,
			ContentKind: req.ContentKind, Reason: req.Reason, IsEmergency: req.Emergency, PausedByType: typ, PausedByUserID: uid, ResumeAt: req.ResumeAt})
		if err != nil {
			return err
		}
		stopID = pause.ID
		affected := 0
		if s.Engine != nil {
			if affected, err = s.Engine.ApplyPause(ctx, q, pause); err != nil {
				return err
			}
		}
		out = map[string]any{"pause": toPauseDTO(pause), "affected_targets": affected}
		action := "queue.pause"
		if req.Emergency {
			action = "queue.emergency_stop"
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: req.BrandID, Action: action, TargetType: "queue_pause",
			TargetID: pause.ID.String(), Metadata: map[string]any{"reason": req.Reason, "affected": affected, "content_kind": req.ContentKind}})
	})
	if err != nil {
		return err
	}
	// Only once the stop is in place: an alert that fails must never undo it.
	if req.Emergency {
		s.tellStop(ctx, a.WorkspaceID, req.BrandID, stopID, req.Reason)
	}
	httpx.Data(w, http.StatusCreated, out)
	return nil
}

type resumeRequest struct {
	PauseID uuid.UUID `json:"pause_id"`
	// Overdue says what happens to posts whose time passed during the pause: spread (the default: the next times the
	// rules allow), publish_now, or draft (back to drafts, to be checked and approved again).
	Overdue string `json:"overdue"`
}

func (s *Service) handleResume(w http.ResponseWriter, r *http.Request) error {
	var req resumeRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	switch req.Overdue {
	case "", "spread":
	case "draft": // withdraws approvals and takes posts off the schedule
		if !a.Has(rbac.PermPostsSchedule) {
			return httpx.Forbidden("forbidden", "you do not have permission for this action")
		}
	case "publish_now":
		if !a.Has(rbac.PermPostsPublish) {
			return httpx.Forbidden("forbidden", "you do not have permission for this action")
		}
	default:
		return httpx.Validation{"overdue": "must be spread, publish_now or draft"}.Err()
	}
	var out map[string]any
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		pause, err := q.GetQueuePause(ctx, store.GetQueuePauseParams{WorkspaceID: a.WorkspaceID, ID: req.PauseID})
		if db.IsNotFound(err) || (err == nil && pause.BrandID != nil && !a.CanAccessBrand(*pause.BrandID)) {
			return httpx.NotFound("pause not found")
		}
		if err != nil {
			return err
		}
		if pause.BrandID == nil && !a.AllBrands {
			return httpx.NotFound("pause not found")
		}
		if pause.ResumedAt != nil {
			return codedError(http.StatusConflict, "already_resumed", nil)
		}
		// The hold of an archived brand ends by making the brand active again, which gives the posts new times.
		if pause.PausedByType == "system" && pause.Reason == brandArchivedReason && pause.BrandID != nil {
			if b, err := q.GetBrand(ctx, store.GetBrandParams{WorkspaceID: a.WorkspaceID, ID: *pause.BrandID}); err == nil && b.Status != "active" {
				return codedError(http.StatusConflict, "brand_inactive", nil)
			}
		}
		_, uid, _ := actorFields(ctx)
		if _, err := q.ResumeQueuePause(ctx, store.ResumeQueuePauseParams{ResumedBy: uid, WorkspaceID: a.WorkspaceID, ID: pause.ID}); err != nil {
			return err
		}
		if pause, err = q.GetQueuePause(ctx, store.GetQueuePauseParams{WorkspaceID: a.WorkspaceID, ID: pause.ID}); err != nil {
			return err
		}
		affected, returned := 0, 0
		var report publishing.ResumeReport
		if s.Engine != nil {
			if req.Overdue == "draft" {
				// All locks at once: the drafts first and the rest later would break the id order.
				if err = s.Engine.LockHeldPosts(ctx, q, pause); err != nil {
					return err
				}
				if returned, err = s.returnOverdue(ctx, q, r.UserAgent(), pause); err != nil {
					return err
				}
			}
			if affected, err = s.Engine.ApplyResume(publishing.WithResumeReport(humanDecision(ctx), &report), q, pause, req.Overdue == "publish_now"); err != nil {
				return err
			}
		}
		out = map[string]any{"pause": toPauseDTO(pause), "affected_targets": affected, "returned_to_draft": returned,
			"not_moved": map[string]int{"in_progress": report.InProgress, "no_time": report.NoTime, "waits_for_decision": report.WaitsForDecision}, "delayed_by_rules": report.Delayed}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: pause.BrandID, Action: "queue.resume", TargetType: "queue_pause",
			TargetID: pause.ID.String(), Metadata: map[string]any{"affected": affected}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

// handleResumePreview says how many destinations each way of resuming would touch.
func (s *Service) handleResumePreview(w http.ResponseWriter, r *http.Request) error {
	if s.Engine == nil {
		return errEngine
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	id, err := uuid.Parse(r.URL.Query().Get("pause_id"))
	if err != nil {
		return httpx.Validation{"pause_id": "required"}.Err()
	}
	q := s.q()
	pause, err := q.GetQueuePause(ctx, store.GetQueuePauseParams{WorkspaceID: a.WorkspaceID, ID: id})
	if db.IsNotFound(err) || (err == nil && (pause.BrandID != nil && !a.CanAccessBrand(*pause.BrandID) || pause.BrandID == nil && !a.AllBrands)) {
		return httpx.NotFound("pause not found")
	}
	if err != nil {
		return err
	}
	if pause.ResumedAt != nil {
		return codedError(http.StatusConflict, "already_resumed", nil)
	}
	counts, err := s.Engine.CountResume(ctx, q, pause)
	if err != nil {
		return err
	}
	returned, err := s.Engine.OverduePosts(ctx, q, pause)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, map[string]any{"on_time": counts.OnTime, "late": counts.Late, "waiting": counts.Waiting, "expired": counts.Expired,
		"draft_posts": len(returned)})
	return nil
}

// --- link preview -----------------------------------------------------------------------------------------------

func (s *Service) handleLinkPreview(w http.ResponseWriter, r *http.Request) error {
	raw := strings.TrimSpace(r.URL.Query().Get("url"))
	if raw == "" {
		return httpx.Validation{"url": "required"}.Err()
	}
	p, err := s.Fetcher.Preview(r.Context(), raw)
	if errors.Is(err, safehttp.ErrBlocked) {
		e := codedError(http.StatusUnprocessableEntity, "url_blocked", nil)
		e.Details = map[string]string{"url": "blocked"}
		return e
	}
	if err != nil {
		return codedError(http.StatusUnprocessableEntity, "preview_failed", nil)
	}
	httpx.Data(w, http.StatusOK, p)
	return nil
}

// tellStop reports an emergency stop to the queue controllers. Stops of the same scope within a quarter of an hour, or
// while one is still in force, are not reported again.
func (s *Service) tellStop(ctx context.Context, workspaceID uuid.UUID, brandID *uuid.UUID, pauseID uuid.UUID, note string) {
	if s.Notifier == nil {
		return
	}
	ctx = context.WithoutCancel(ctx)
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		stops, err := q.AlertEarlierStops(ctx, pauseID)
		if err != nil || stops > 0 {
			return err
		}
		return s.Notifier.EmergencyStop(ctx, q, workspaceID, brandID, identity.PrincipalFrom(ctx).DisplayName, note)
	})
	if err != nil {
		httpx.Logger(ctx).ErrorContext(ctx, "the emergency stop could not be reported", "err", err)
	}
}
