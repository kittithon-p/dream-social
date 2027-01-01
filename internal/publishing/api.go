package publishing

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/kittithon-p/dream-social/internal/locales"
	quota "github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/tracing"
	"github.com/kittithon-p/dream-social/internal/scheduling"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Schedule modes.
const (
	ModeAt       = "at"
	ModeQueue    = "queue"
	ModeNextSlot = "next_slot"
)

// ScheduleInput asks the engine to schedule every target of one post version. Callers (content-api) have already
// checked permissions, brand access and that the post is approved for this version.
type ScheduleInput struct {
	WorkspaceID uuid.UUID
	BrandID     uuid.UUID
	PostID      uuid.UUID
	VersionID   uuid.UUID // uuid.Nil = the post's current version
	Mode        string    // at | queue | next_slot
	At          *time.Time
	// LocalDate ("2006-01-02") + LocalTime ("15:04") + Timezone (IANA) are used for mode "at" when At is nil; the pick
	// is stored in post_schedules for DST-safe recomputation.
	LocalDate   string
	LocalTime   string
	Timezone    string
	Priority    int16
	ActorType   string // user | api_key | mcp_oauth | automation | system (default user)
	ActorUserID *uuid.UUID
	// IgnorePeriods keeps a time that was planned before a blackout period or a holiday was set over it. Only a series
	// sets it, for such a time of its own; every other rule still counts.
	IgnorePeriods bool
}

// TargetSchedule is the resolved publish time of one target.
type TargetSchedule struct {
	TargetID    uuid.UUID `json:"target_id"`
	ScheduledAt time.Time `json:"scheduled_at"`
	Status      string    `json:"status"`
}

// Error codes of the engine API (httpx.Error.Code).
const (
	ErrCodeRuleViolation = "schedule_rule_violation"
	ErrCodeNoSlot        = "no_available_slot"
	ErrCodeInvalidState  = "invalid_post_state"
	ErrCodeNotApproved   = "not_approved"
	ErrCodeAccount       = "account_unavailable"
	ErrCodeInvalidTime   = "invalid_schedule_time"
)

var (
	schedulableTarget = map[string]bool{StatusDraft: true, StatusPendingReview: true, StatusApproved: true, StatusScheduled: true,
		StatusQueued: true, StatusPaused: true, StatusCancelled: true, StatusExpired: true, StatusFailed: true}
	blockingTarget  = map[string]bool{StatusProcessing: true, StatusUnknown: true}
	schedulablePost = map[string]bool{StatusApproved: true, StatusScheduled: true, StatusQueued: true, StatusPaused: true,
		StatusCancelled: true, StatusExpired: true, StatusFailed: true}
	openJob   = map[string]bool{JobQueued: true, JobDispatched: true, JobRunning: true, JobRetryWait: true, JobReconciling: true}
	activeJob = map[string]bool{JobDispatched: true, JobRunning: true}
)

type approvalPolicy struct {
	Mode   string `json:"mode"`
	Levels *int   `json:"levels"`
}

// ApprovalRequired reports whether the brand's approval policy requires an approved version before publishing.
func ApprovalRequired(raw json.RawMessage) bool {
	var p approvalPolicy
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &p)
	}
	if p.Mode == "automatic" {
		return false
	}
	return p.Levels == nil || *p.Levels > 0
}

func actorType(s string) string {
	switch s {
	case "user", "api_key", "mcp_oauth", "automation", "system":
		return s
	}
	return "user"
}

type plannedTarget struct {
	row    store.ListTargetsForVersionRow
	at     time.Time
	status string
	reason string // status reason code
}

// Schedule validates the posting rules and schedules every schedulable target of the version (one publishing job per
// target). Rule violations return a 422 *httpx.Error (code schedule_rule_violation, Details target_id → codes) and
// change nothing. Run it in the caller's transaction.
func (e *Engine) Schedule(ctx context.Context, q *store.Queries, in ScheduleInput) ([]TargetSchedule, error) {
	return e.schedule(ctx, q, in, false)
}

// PublishNow queues every schedulable target of the version for immediate publishing (rules are checked except the
// past/lead-time rules; an active pause is an error).
func (e *Engine) PublishNow(ctx context.Context, q *store.Queries, in ScheduleInput) ([]TargetSchedule, error) {
	return e.schedule(ctx, q, in, true)
}

func (e *Engine) schedule(ctx context.Context, q *store.Queries, in ScheduleInput, now bool) ([]TargetSchedule, error) {
	post, version, brand, err := e.loadForSchedule(ctx, q, in)
	if err != nil {
		return nil, err
	}
	// Its files are removed after a while, so a post with deleted media cannot be given a new time.
	if gone, err := q.VersionHasDeletedMedia(ctx, version.ID); err != nil {
		return nil, err
	} else if gone {
		return nil, invalidState("media_deleted")
	}
	rows, err := q.ListTargetsForVersion(ctx, version.ID)
	if err != nil {
		return nil, err
	}
	var targets []store.ListTargetsForVersionRow
	accounts := make([]uuid.UUID, 0, len(rows))
	for _, t := range rows {
		if blockingTarget[t.Status] {
			return nil, invalidState("in_flight")
		}
		if schedulableTarget[t.Status] {
			targets = append(targets, t)
			accounts = append(accounts, t.SocialAccountID)
		}
	}
	if len(targets) == 0 {
		return nil, invalidState("no_targets")
	}
	if err := e.sched.LockAccounts(ctx, q, accounts...); err != nil {
		return nil, err
	}
	nowAt := e.now().UTC()
	var fixed *time.Time
	mode := in.Mode
	switch {
	case now:
		fixed, mode = &nowAt, ModeAt
	case mode == ModeAt:
		at, err := resolveAt(in, brand.Timezone)
		if err != nil {
			return nil, err
		}
		fixed = &at
	case mode == ModeQueue || mode == ModeNextSlot:
	default:
		return nil, unprocessable(ErrCodeInvalidTime, "reason", "mode")
	}
	plans := make([]plannedTarget, 0, len(targets))
	details := map[string]string{}
	var violations []targetViolation
	var msgs []string
	for _, t := range targets {
		acct, err := q.GetSocialAccountByID(ctx, t.SocialAccountID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (acct.Status == "disabled" || acct.WorkspaceID != post.WorkspaceID)) {
			return nil, unprocessable(ErrCodeAccount, "account", t.AccountName)
		}
		if err != nil {
			return nil, err
		}
		if acct.BrandID != post.BrandID {
			return nil, unprocessable(CodeBrandMismatch)
		}
		st := scheduling.Target{WorkspaceID: post.WorkspaceID, BrandID: post.BrandID, AccountID: t.SocialAccountID, PostID: post.ID,
			Format: t.ContentFormat, ContentKind: post.ContentKind, ContentHash: version.ContentHash, ExpiresAt: post.ExpiresAt, StrictExpiry: post.StrictExpiry}
		var at time.Time
		var vs []scheduling.Violation
		if fixed != nil {
			at = *fixed
		} else {
			after := nowAt
			if mode == ModeQueue {
				if after, err = e.queueTail(ctx, q, st, nowAt); err != nil {
					return nil, err
				}
			}
			at, err = e.sched.NextAvailableSlot(ctx, q, st, after)
			switch {
			case errors.Is(err, scheduling.ErrContentWouldExpire):
				vs = append(vs, scheduling.NewViolation("content_expires_before_slot", nil))
			case errors.Is(err, scheduling.ErrNoSlot):
				return nil, unprocessable(ErrCodeNoSlot, "account", t.AccountName)
			case err != nil:
				return nil, err
			}
		}
		if len(vs) == 0 {
			if now {
				vs, err = e.sched.ValidateNow(ctx, q, st)
			} else {
				vs, err = e.sched.Validate(ctx, q, st, at)
			}
			if err != nil {
				return nil, err
			}
		}
		if in.IgnorePeriods {
			vs = scheduling.SparePeriods(vs)
		}
		plan := plannedTarget{row: t, at: at, status: StatusScheduled}
		if now {
			plan.status = StatusQueued
		}
		var blocking []scheduling.Violation
		for _, v := range vs {
			if isPauseCode(v.Code) && !now {
				plan.status, plan.reason = StatusPaused, v.Code
				continue
			}
			blocking = append(blocking, v)
		}
		if len(blocking) > 0 {
			details[t.ID.String()] = scheduling.Codes(blocking)
			msgs = append(msgs, t.AccountName+": "+blocking[0].Message)
			violations = append(violations, targetViolations(t.ID, t.AccountName, blocking)...)
			continue
		}
		plans = append(plans, plan)
	}
	if len(details) > 0 {
		return nil, ruleViolation(msgs, details, violations)
	}
	slots := make([]quota.Slot, 0, len(plans))
	for _, p := range plans {
		slots = append(slots, quota.Slot{TargetID: p.row.ID, PostID: post.ID, At: p.at})
	}
	if err := e.plans.Scheduled(ctx, q, post.WorkspaceID, slots); err != nil {
		return nil, err
	}
	out := make([]TargetSchedule, 0, len(plans))
	for _, p := range plans {
		at := p.at.UTC()
		text, code, raw := reasonColumns(p.reason, nil)
		if err := q.SetTargetStatus(ctx, store.SetTargetStatusParams{Status: p.status, StatusReason: text, StatusReasonCode: code, StatusReasonParams: raw, ScheduledAt: &at, ID: p.row.ID}); err != nil {
			return nil, err
		}
		job, err := e.ensureJob(ctx, q, jobSpec{workspaceID: post.WorkspaceID, brandID: post.BrandID, targetID: p.row.ID, accountID: p.row.SocialAccountID,
			runAt: at, priority: in.Priority, actorType: actorType(in.ActorType), actorUserID: in.ActorUserID})
		if err != nil {
			return nil, err
		}
		e.logStep(ctx, q, job, nil, "info", "claim", "publishing scheduled", map[string]any{"run_at": at, "mode": mode, "status": p.status})
		out = append(out, TargetSchedule{TargetID: p.row.ID, ScheduledAt: at, Status: p.status})
	}
	if err := e.saveSchedule(ctx, q, post, in, mode, fixed); err != nil {
		return nil, err
	}
	if _, err := e.recompute(ctx, q, post.ID, true); err != nil {
		return nil, err
	}
	return out, nil
}

func isPauseCode(c string) bool {
	return c == scheduling.CodeQueuePaused || c == scheduling.CodeAccountPaused || c == scheduling.CodeEmergencyStop
}

func resolveAt(in ScheduleInput, brandTZ string) (time.Time, error) {
	if in.At != nil {
		return in.At.UTC(), nil
	}
	if in.LocalDate == "" || in.LocalTime == "" {
		return time.Time{}, unprocessable(ErrCodeInvalidTime, "reason", "missing")
	}
	tz := in.Timezone
	if tz == "" {
		tz = brandTZ
	}
	if tz == "" {
		tz = scheduling.DefaultTimezone
	}
	at, _, err := scheduling.ResolveLocal(in.LocalDate, in.LocalTime, tz)
	if err != nil {
		return time.Time{}, unprocessable(ErrCodeInvalidTime, "reason", "invalid")
	}
	return at, nil
}

func (e *Engine) loadForSchedule(ctx context.Context, q *store.Queries, in ScheduleInput) (store.Post, store.PostVersion, store.Brand, error) {
	var version store.PostVersion
	var brand store.Brand
	post, err := q.GetPostForUpdate(ctx, store.GetPostForUpdateParams{WorkspaceID: in.WorkspaceID, ID: in.PostID})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && post.BrandID != in.BrandID) {
		return post, version, brand, httpx.NotFound("post not found")
	}
	if err != nil {
		return post, version, brand, err
	}
	vid := in.VersionID
	if vid == uuid.Nil {
		if post.CurrentVersionID == nil {
			return post, version, brand, invalidState("no_content")
		}
		vid = *post.CurrentVersionID
	}
	version, err = q.GetPostVersion(ctx, vid)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && version.PostID != post.ID) {
		return post, version, brand, httpx.NotFound("post version not found")
	}
	if err != nil {
		return post, version, brand, err
	}
	if post.CurrentVersionID == nil || *post.CurrentVersionID != version.ID {
		return post, version, brand, invalidState("not_latest_version")
	}
	brand, err = q.GetBrand(ctx, store.GetBrandParams{WorkspaceID: post.WorkspaceID, ID: post.BrandID})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && brand.Status != "active") {
		return post, version, brand, conflict(CodeBrandInactive)
	}
	if err != nil {
		return post, version, brand, err
	}
	// Under every policy: automatic approval records the approved version as well.
	if post.ApprovedVersionID == nil || *post.ApprovedVersionID != version.ID {
		return post, version, brand, conflict(ErrCodeNotApproved)
	}
	if !schedulablePost[post.Status] {
		return post, version, brand, invalidState("post_status", "status", post.Status)
	}
	return post, version, brand, nil
}

// queueTail is the time after which a "queue" post goes: after the account's last scheduled post.
func (e *Engine) queueTail(ctx context.Context, q *store.Queries, t scheduling.Target, now time.Time) (time.Time, error) {
	rows, err := q.AccountTargetTimes(ctx, store.AccountTargetTimesParams{SocialAccountID: t.AccountID, ExcludePostID: t.PostID, FromAt: now, ToAt: now.AddDate(1, 0, 0)})
	if err != nil || len(rows) == 0 {
		return now, err
	}
	return rows[len(rows)-1].EffectiveAt, nil
}

func (e *Engine) saveSchedule(ctx context.Context, q *store.Queries, post store.Post, in ScheduleInput, mode string, fixed *time.Time) error {
	p := store.UpsertPostScheduleParams{WorkspaceID: post.WorkspaceID, BrandID: post.BrandID, PostID: post.ID, Mode: mode, ScheduledAt: fixed,
		Timezone: in.Timezone, NextRunAt: fixed, Priority: in.Priority, CreatedBy: in.ActorUserID}
	if p.Timezone == "" {
		zone, err := q.BrandZone(ctx, post.BrandID)
		if err != nil {
			return err
		}
		p.Timezone = zone
	}
	if in.LocalDate != "" && in.LocalTime != "" && in.At == nil {
		if d, err := time.Parse(time.DateOnly, in.LocalDate); err == nil {
			p.LocalDate = pgtype.Date{Time: d, Valid: true}
		}
		if m, err := scheduling.ParseClock(in.LocalTime); err == nil {
			p.LocalTime = pgtype.Time{Microseconds: int64(m) * 60_000_000, Valid: true}
		}
	}
	_, err := q.UpsertPostSchedule(ctx, p)
	return err
}

type jobSpec struct {
	workspaceID, brandID, targetID, accountID uuid.UUID
	runAt                                     time.Time
	priority                                  int16
	actorType                                 string
	actorUserID                               *uuid.UUID
}

// ProviderKey is the stable provider idempotency key of a target: retries and re-dispatches of the same target reuse
// it so providers that deduplicate never create a second post.
func ProviderKey(targetID uuid.UUID) string { return "ds-" + targetID.String() }

// ensureJob makes sure the target has exactly one open publish job due at runAt: it moves an idle open job, reopens
// the latest finished job (keeping the provider key) or creates the first one.
func (e *Engine) ensureJob(ctx context.Context, q *store.Queries, s jobSpec) (store.PublishingJob, error) {
	jobs, err := q.ListJobsForTarget(ctx, s.targetID)
	if err != nil {
		return store.PublishingJob{}, err
	}
	var latest *store.PublishingJob
	for i := range jobs {
		j := jobs[i]
		if j.Kind != "publish" {
			continue
		}
		if openJob[j.Status] {
			if (activeJob[j.Status] || j.Status == JobReconciling) && j.LockedUntil != nil && j.LockedUntil.After(e.now()) {
				return j, invalidState("job_running")
			}
			if err := q.RequeueJob(ctx, store.RequeueJobParams{RunAt: s.runAt, ID: j.ID}); err != nil {
				return j, err
			}
			j.Status, j.RunAt = JobQueued, s.runAt
			return j, nil
		}
		if latest == nil {
			latest = &j
		}
	}
	if latest != nil {
		return q.ReopenJob(ctx, store.ReopenJobParams{RunAt: s.runAt, ID: latest.ID, TraceParent: tracing.Traceparent(ctx)})
	}
	return q.CreatePublishingJob(ctx, store.CreatePublishingJobParams{TraceParent: tracing.Traceparent(ctx), WorkspaceID: s.workspaceID, BrandID: s.brandID, PostTargetID: s.targetID,
		SocialAccountID: s.accountID, Kind: "publish", RunAt: s.runAt, Priority: s.priority, MaxAttempts: int32(e.opt.MaxAttempts), //nolint:gosec // G115: MaxAttempts is validated 1-20
		ProviderIdempotencyKey: ProviderKey(s.targetID), CreatedByType: s.actorType, CreatedByUserID: s.actorUserID})
}

// ScheduleTargets creates (or moves) the publishing jobs of the given targets to runAt without evaluating posting
// rules (automation and internal callers that validated already). Targets become SCHEDULED (QUEUED when runAt is not
// in the future).
func (e *Engine) ScheduleTargets(ctx context.Context, q *store.Queries, post store.Post, targetIDs []uuid.UUID, runAt time.Time, actor string, actorUserID *uuid.UUID) ([]TargetSchedule, error) {
	status := StatusScheduled
	if !runAt.After(e.now()) {
		status = StatusQueued
	}
	runAt = runAt.UTC()
	out := make([]TargetSchedule, 0, len(targetIDs))
	for _, id := range targetIDs {
		t, err := q.GetPostTargetForUpdate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (t.PostID != post.ID || t.WorkspaceID != post.WorkspaceID)) {
			return nil, httpx.NotFound("target not found")
		}
		if err != nil {
			return nil, err
		}
		if post.ApprovedVersionID == nil || *post.ApprovedVersionID != t.PostVersionID {
			return nil, conflict(ErrCodeNotApproved)
		}
		if err := q.SetTargetStatus(ctx, store.SetTargetStatusParams{Status: status, ScheduledAt: &runAt, ID: t.ID}); err != nil {
			return nil, err
		}
		if _, err := e.ensureJob(ctx, q, jobSpec{workspaceID: t.WorkspaceID, brandID: t.BrandID, targetID: t.ID, accountID: t.SocialAccountID,
			runAt: runAt, actorType: actorType(actor), actorUserID: actorUserID}); err != nil {
			return nil, err
		}
		out = append(out, TargetSchedule{TargetID: t.ID, ScheduledAt: runAt, Status: status})
	}
	_, err := e.recompute(ctx, q, post.ID, true)
	return out, err
}

// lockTarget locks the target's post and then the target (lock order everywhere: post → target → job).
func (e *Engine) lockTarget(ctx context.Context, q *store.Queries, workspaceID, targetID uuid.UUID) (store.PostTarget, error) {
	t, err := q.GetPostTarget(ctx, targetID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && t.WorkspaceID != workspaceID) {
		return t, httpx.NotFound("target not found")
	}
	if err != nil {
		return t, err
	}
	if _, err := q.GetPostByIDForUpdate(ctx, t.PostID); err != nil {
		return t, err
	}
	return q.GetPostTargetForUpdate(ctx, targetID)
}

// lockPosts locks posts in id order (deadlock-free when several transactions lock overlapping sets).
func lockPosts(ctx context.Context, q *store.Queries, ids []uuid.UUID) error {
	sorted := slices.Clone(ids)
	slices.SortFunc(sorted, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	for _, id := range slices.Compact(sorted) {
		if _, err := q.GetPostByIDForUpdate(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// lockTargetPosts locks the posts of the given targets (workspace-checked) in id order.
func lockTargetPosts(ctx context.Context, q *store.Queries, workspaceID uuid.UUID, targetIDs []uuid.UUID) error {
	posts := make([]uuid.UUID, 0, len(targetIDs))
	for _, id := range targetIDs {
		t, err := q.GetPostTarget(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && t.WorkspaceID != workspaceID) {
			return httpx.NotFound("target not found")
		}
		if err != nil {
			return err
		}
		posts = append(posts, t.PostID)
	}
	return lockPosts(ctx, q, posts)
}

// RescheduleTargets moves scheduled/paused/queued targets to a new time after checking the posting rules.
func (e *Engine) RescheduleTargets(ctx context.Context, q *store.Queries, workspaceID uuid.UUID, targetIDs []uuid.UUID, at time.Time) ([]TargetSchedule, error) {
	at = at.UTC()
	if err := lockTargetPosts(ctx, q, workspaceID, targetIDs); err != nil {
		return nil, err
	}
	targets := make([]store.PostTarget, 0, len(targetIDs))
	accounts := make([]uuid.UUID, 0, len(targetIDs))
	for _, id := range targetIDs {
		t, err := e.lockTarget(ctx, q, workspaceID, id)
		if err != nil {
			return nil, err
		}
		if t.Status != StatusScheduled && t.Status != StatusPaused && t.Status != StatusQueued {
			return nil, invalidState("not_reschedulable")
		}
		targets = append(targets, t)
		accounts = append(accounts, t.SocialAccountID)
	}
	if err := e.sched.LockAccounts(ctx, q, accounts...); err != nil {
		return nil, err
	}
	slots := make([]quota.Slot, 0, len(targets))
	for _, t := range targets {
		slots = append(slots, quota.Slot{TargetID: t.ID, PostID: t.PostID, At: at})
	}
	if err := e.plans.Scheduled(ctx, q, workspaceID, slots); err != nil {
		return nil, err
	}
	details := map[string]string{}
	var violations []targetViolation
	var msgs []string
	posts := map[uuid.UUID]bool{}
	out := make([]TargetSchedule, 0, len(targets))
	for _, t := range targets {
		post, err := q.GetPostByIDForUpdate(ctx, t.PostID)
		if err != nil {
			return nil, err
		}
		version, err := q.GetPostVersion(ctx, t.PostVersionID)
		if err != nil {
			return nil, err
		}
		vs, err := e.sched.Validate(ctx, q, scheduling.Target{WorkspaceID: t.WorkspaceID, BrandID: t.BrandID, AccountID: t.SocialAccountID, PostID: t.PostID,
			Format: t.ContentFormat, ContentKind: post.ContentKind, ContentHash: version.ContentHash, ExpiresAt: post.ExpiresAt, StrictExpiry: post.StrictExpiry}, at)
		if err != nil {
			return nil, err
		}
		status, reason := StatusScheduled, ""
		var blocking []scheduling.Violation
		for _, v := range vs {
			if isPauseCode(v.Code) {
				status, reason = StatusPaused, v.Code
				continue
			}
			blocking = append(blocking, v)
		}
		if len(blocking) > 0 {
			details[t.ID.String()] = scheduling.Codes(blocking)
			msgs = append(msgs, blocking[0].Message)
			violations = append(violations, targetViolations(t.ID, "", blocking)...)
			continue
		}
		text, code, raw := reasonColumns(reason, nil)
		if err := q.SetTargetStatus(ctx, store.SetTargetStatusParams{Status: status, StatusReason: text, StatusReasonCode: code, StatusReasonParams: raw, ScheduledAt: &at, ID: t.ID}); err != nil {
			return nil, err
		}
		if _, err := e.ensureJob(ctx, q, jobSpec{workspaceID: t.WorkspaceID, brandID: t.BrandID, targetID: t.ID, accountID: t.SocialAccountID, runAt: at, actorType: "user"}); err != nil {
			return nil, err
		}
		posts[t.PostID] = true
		out = append(out, TargetSchedule{TargetID: t.ID, ScheduledAt: at, Status: status})
	}
	if len(details) > 0 {
		return nil, ruleViolation(msgs, details, violations)
	}
	for id := range posts {
		if _, err := e.recompute(ctx, q, id, false); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// jobRunning reports whether a worker holds the publishing job of a target.
func (e *Engine) jobRunning(ctx context.Context, q *store.Queries, targetID uuid.UUID) (bool, error) {
	jobs, err := q.ListJobsForTarget(ctx, targetID)
	for _, j := range jobs {
		if j.Kind == "publish" && (activeJob[j.Status] || j.Status == JobReconciling) && j.LockedUntil != nil && j.LockedUntil.After(e.now()) {
			return true, err
		}
	}
	return false, err
}

// CancelTargets cancels targets that are not published yet; their open jobs are cancelled so the provider is never
// called. Published/cancelled/expired targets are left alone; a target being published right now is a 409.
func (e *Engine) CancelTargets(ctx context.Context, q *store.Queries, workspaceID uuid.UUID, targetIDs []uuid.UUID, reason string) error {
	cancelText, cancelCode, cancelParams := reasonColumns(reason, nil) // reason is a status reason code or free text
	if err := lockTargetPosts(ctx, q, workspaceID, targetIDs); err != nil {
		return err
	}
	posts := map[uuid.UUID]bool{}
	var cancel []uuid.UUID
	for _, id := range targetIDs {
		t, err := e.lockTarget(ctx, q, workspaceID, id)
		if err != nil {
			return err
		}
		switch t.Status {
		case StatusPublished, StatusCancelled, StatusExpired:
			continue
		case StatusProcessing:
			return invalidState("cancel_publishing")
		case StatusUnknown:
			return invalidState("cancel_unknown")
		}
		jobs, err := q.ListJobsForTarget(ctx, t.ID)
		if err != nil {
			return err
		}
		for _, j := range jobs {
			if j.Status == JobRunning && j.LockedUntil != nil && j.LockedUntil.After(e.now()) {
				return invalidState("cancel_publishing")
			}
			if openJob[j.Status] {
				if err := q.FinishJob(ctx, store.FinishJobParams{Status: JobCancelled, LastErrorCode: strPtr("cancelled"), LastErrorMessage: cancelText, ID: j.ID}); err != nil {
					return err
				}
				e.logStep(ctx, q, j, nil, "info", "release", "publishing cancelled", map[string]any{"reason": reason})
			}
		}
		if err := q.SetTargetStatus(ctx, store.SetTargetStatusParams{Status: StatusCancelled, StatusReason: cancelText, StatusReasonCode: cancelCode, StatusReasonParams: cancelParams, ID: t.ID}); err != nil {
			return err
		}
		cancel = append(cancel, t.ID)
		posts[t.PostID] = true
	}
	if len(cancel) > 0 {
		if _, err := q.CancelOpenJobsForTargets(ctx, cancel); err != nil {
			return err
		}
	}
	for id := range posts {
		agg, err := e.recompute(ctx, q, id, false)
		if err != nil {
			return err
		}
		if agg == StatusCancelled {
			if err := q.DeactivateSchedule(ctx, id); err != nil {
				return err
			}
		}
	}
	return nil
}

// RetryTarget re-queues one FAILED or UNKNOWN target of the post's current version. It reuses the target's provider
// idempotency key; other targets are untouched (partial success retries only failures). When the latest attempt may
// have published (in flight or unknown), only a person (WithHumanDecision) can have it sent again: anyone else just
// makes the engine check with the platform again, and it is sent only if the platform says definitively that the post
// does not exist.
func (e *Engine) RetryTarget(ctx context.Context, q *store.Queries, workspaceID, targetID uuid.UUID) error {
	_, err := e.retryTarget(ctx, q, workspaceID, targetID)
	return err
}

// retryTarget reports whether the target is only being checked.
func (e *Engine) retryTarget(ctx context.Context, q *store.Queries, workspaceID, targetID uuid.UUID) (checking bool, err error) {
	t, err := e.lockTarget(ctx, q, workspaceID, targetID)
	if err != nil {
		return false, err
	}
	if t.Status != StatusFailed && t.Status != StatusUnknown {
		return false, invalidState("retry_state")
	}
	if b, err := q.GetBrand(ctx, store.GetBrandParams{WorkspaceID: workspaceID, ID: t.BrandID}); err == nil && b.Status != "active" {
		return false, conflict(CodeBrandInactive)
	} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, err
	}
	post, err := q.GetPostByIDForUpdate(ctx, t.PostID)
	if err != nil {
		return false, err
	}
	if post.DeletedAt != nil || post.CurrentVersionID == nil || *post.CurrentVersionID != t.PostVersionID {
		return false, conflict(CodeVersionSuperseded)
	}
	open, err := e.openAttempts(ctx, q, t.ID)
	if err != nil {
		return false, err
	}
	lost, err := q.TargetAnswerLost(ctx, t.ID)
	if err != nil {
		return false, err
	}
	if lost && !HumanDecision(ctx) {
		// The post may be online: only a person who looked may have it sent again. While the same request is still
		// being repeated that is all there is to do; otherwise nothing is going to check it.
		jobs, err := q.ListJobsForTarget(ctx, t.ID)
		if err != nil {
			return false, err
		}
		for _, j := range jobs {
			if openJob[j.Status] {
				return true, nil
			}
		}
		return false, conflict("platform_check_needed")
	}
	if lost {
		if err := q.ClearTargetAnswerLost(ctx, t.ID); err != nil {
			return false, err
		}
	}
	checking = len(open) > 0 && !HumanDecision(ctx)
	status, reason := StatusQueued, "manual_resend"
	if checking {
		// The open attempt stays, so the worker reconciles instead of publishing.
		status, reason = StatusUnknown, "manual_check"
	} else {
		if err := e.abandonAttempts(ctx, q, open); err != nil {
			return false, err
		}
		// A person's retry lets an adapter repeat a request it must never repeat on its own.
		if err := stampResend(ctx, q, t.ID); err != nil {
			return false, err
		}
	}
	now := e.now().UTC()
	text, code, raw := reasonColumns(reason, nil)
	if err := q.SetTargetStatus(ctx, store.SetTargetStatusParams{Status: status, StatusReason: text, StatusReasonCode: code, StatusReasonParams: raw, ScheduledAt: &now, ID: t.ID}); err != nil {
		return false, err
	}
	job, err := e.ensureJob(ctx, q, jobSpec{workspaceID: t.WorkspaceID, brandID: t.BrandID, targetID: t.ID, accountID: t.SocialAccountID, runAt: now, actorType: "user"})
	if err != nil {
		return false, err
	}
	e.logStep(ctx, q, job, nil, "info", "claim", statusText(reason, nil), map[string]any{"previous_status": t.Status, "check_only": checking})
	_, err = e.recompute(ctx, q, t.PostID, true)
	return checking, err
}

// openAttempts lists the attempts of a target that may have published: the latest of each job when it is still in
// flight or unknown.
func (e *Engine) openAttempts(ctx context.Context, q *store.Queries, targetID uuid.UUID) ([]store.PublishingAttempt, error) {
	jobs, err := q.ListJobsForTarget(ctx, targetID)
	if err != nil {
		return nil, err
	}
	var open []store.PublishingAttempt
	for _, j := range jobs {
		a, err := q.LatestAttempt(ctx, j.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if a.Outcome == "in_flight" || a.Outcome == "unknown" {
			open = append(open, a)
		}
	}
	return open, nil
}

// abandonAttempts closes open attempts after a person decided to send again, so the worker publishes instead of
// reconciling.
func (e *Engine) abandonAttempts(ctx context.Context, q *store.Queries, open []store.PublishingAttempt) error {
	for _, a := range open {
		if err := q.FinishAttempt(ctx, store.FinishAttemptParams{Outcome: "abandoned", ErrorCode: a.ErrorCode, ErrorMessage: a.ErrorMessage, ID: a.ID}); err != nil {
			return err
		}
	}
	return nil
}

// RetryFailedTargets retries every FAILED/UNKNOWN target of the post's current version. Nobody looked at each target,
// so those that may have been published are only checked (counted in checking); the others are sent again (retried).
func (e *Engine) RetryFailedTargets(ctx context.Context, q *store.Queries, workspaceID, postID uuid.UUID) (retried, checking int, err error) {
	post, err := q.GetPost(ctx, store.GetPostParams{WorkspaceID: workspaceID, ID: postID})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, httpx.NotFound("post not found")
	}
	if err != nil {
		return 0, 0, err
	}
	if post.CurrentVersionID == nil {
		return 0, 0, nil
	}
	rows, err := q.ListTargetsForVersion(ctx, *post.CurrentVersionID)
	if err != nil {
		return 0, 0, err
	}
	ctx = withoutHumanDecision(ctx)
	for _, t := range rows {
		if t.Status != StatusFailed && t.Status != StatusUnknown {
			continue
		}
		onlyCheck, err := e.retryTarget(ctx, q, workspaceID, t.ID)
		if needsPerson(err) {
			continue // left UNKNOWN, with its reason telling to check the platform
		}
		if err != nil {
			return retried, checking, err
		}
		if onlyCheck {
			checking++
		} else {
			retried++
		}
	}
	return retried, checking, nil
}

// ResolveTarget records a human decision for an UNKNOWN (or FAILED) target: published (with the post URL) or not.
func (e *Engine) ResolveTarget(ctx context.Context, q *store.Queries, workspaceID, targetID uuid.UUID, published bool, externalURL string) error {
	t, err := e.lockTarget(ctx, q, workspaceID, targetID)
	if err != nil {
		return err
	}
	if t.Status != StatusUnknown && t.Status != StatusFailed {
		return invalidState("resolve_state")
	}
	if !published && !HumanDecision(ctx) {
		// Only a person who looked can say a post is not there; anyone else's word would make it look safe to resend.
		return httpx.Forbidden("session_required", locales.English("errors.codes", "session_required", nil))
	}
	externalURL = strings.TrimSpace(externalURL)
	if published && !strings.HasPrefix(externalURL, "https://") && !strings.HasPrefix(externalURL, "http://") {
		return unprocessable("invalid_external_url")
	}
	jobs, err := q.ListJobsForTarget(ctx, t.ID)
	if err != nil {
		return err
	}
	// A person looked: nothing is unknown any more.
	if err := q.ClearTargetAnswerLost(ctx, t.ID); err != nil {
		return err
	}
	jobStatus, outcome := JobFailed, "resolved_manually"
	if published {
		jobStatus = JobSucceeded
	}
	for _, j := range jobs {
		if j.Kind != "publish" {
			continue
		}
		if a, err := q.LatestAttempt(ctx, j.ID); err == nil && (a.Outcome == "in_flight" || a.Outcome == "unknown") {
			if err := q.FinishAttempt(ctx, store.FinishAttemptParams{Outcome: outcome, ExternalUrl: strPtr(externalURL), ID: a.ID}); err != nil {
				return err
			}
		} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if openJob[j.Status] {
			if err := q.FinishJob(ctx, store.FinishJobParams{Status: jobStatus, ID: j.ID}); err != nil {
				return err
			}
		}
		e.logStep(ctx, q, j, nil, "info", "reconcile", "result confirmed by a person", map[string]any{"published": published})
	}
	if published {
		err = q.MarkTargetPublished(ctx, store.MarkTargetPublishedParams{ExternalUrl: &externalURL, ID: t.ID})
	} else {
		// The person states it was not published: scheduling it again may send.
		if err := stampResend(ctx, q, t.ID); err != nil {
			return err
		}
		text, code, raw := reasonColumns(CodeResolvedNotPublished, nil)
		err = q.SetTargetStatus(ctx, store.SetTargetStatusParams{Status: StatusFailed, StatusReason: text, StatusReasonCode: code, StatusReasonParams: raw,
			LastErrorCode: strPtr(CodeResolvedNotPublished), LastErrorMessage: text, ID: t.ID})
	}
	if err != nil {
		return err
	}
	_, err = e.recompute(ctx, q, t.PostID, false)
	return err
}

func pauseFilter(p store.QueuePause) store.ListTargetsInPauseScopeParams {
	return store.ListTargetsInPauseScopeParams{WorkspaceID: p.WorkspaceID, BrandID: p.BrandID, SocialAccountID: p.SocialAccountID}
}

// ApplyPause moves SCHEDULED/QUEUED targets covered by a new queue pause to PAUSED (call after inserting the
// queue_pauses row, in the same transaction). It returns the number of targets paused.
func (e *Engine) ApplyPause(ctx context.Context, q *store.Queries, pause store.QueuePause) (int, error) {
	f := pauseFilter(pause)
	f.Statuses = []string{StatusScheduled, StatusQueued}
	rows, err := q.ListTargetsInPauseScope(ctx, f)
	if err != nil {
		return 0, err
	}
	type match struct {
		row  store.ListTargetsInPauseScopeRow
		code string
	}
	var matched []match
	var postIDs []uuid.UUID
	for _, t := range rows {
		c, _ := scheduling.MatchPause([]store.QueuePause{pause}, scheduling.PauseScope{WorkspaceID: t.WorkspaceID, BrandID: t.BrandID,
			AccountID: t.SocialAccountID, ContentKind: t.PostContentKind, Format: t.ContentFormat})
		if c != "" {
			matched = append(matched, match{t, c})
			postIDs = append(postIDs, t.PostID)
		}
	}
	if err := lockPosts(ctx, q, postIDs); err != nil {
		return 0, err
	}
	posts := map[uuid.UUID]bool{}
	n := 0
	for _, m := range matched {
		t, err := q.GetPostTargetForUpdate(ctx, m.row.ID)
		if err != nil {
			return n, err
		}
		if t.Status != StatusScheduled && t.Status != StatusQueued {
			continue
		}
		text, code, raw := reasonColumns(pauseReason(m.code, pause))
		if err := q.SetTargetStatus(ctx, store.SetTargetStatusParams{Status: StatusPaused, StatusReason: text, StatusReasonCode: code, StatusReasonParams: raw, ID: t.ID}); err != nil {
			return n, err
		}
		posts[t.PostID] = true
		n++
	}
	for id := range posts {
		if _, err := e.recompute(ctx, q, id, false); err != nil {
			return n, err
		}
	}
	return n, nil
}

// heldTargets lists what the pause holds back and no other pause still does.
func (e *Engine) heldTargets(ctx context.Context, q *store.Queries, pause store.QueuePause) ([]store.ListTargetsInPauseScopeRow, error) {
	f := pauseFilter(pause)
	f.Statuses = []string{StatusPaused}
	rows, err := q.ListTargetsInPauseScope(ctx, f)
	if err != nil {
		return nil, err
	}
	active, err := q.ListActivePauses(ctx, pause.WorkspaceID)
	if err != nil {
		return nil, err
	}
	others := active[:0:0]
	for _, p := range active {
		if p.ID != pause.ID {
			others = append(others, p)
		}
	}
	// The caller marks the pause resumed first; what it held is still found by its scope.
	held := pause
	held.ResumedAt = nil
	var out []store.ListTargetsInPauseScopeRow
	for _, t := range rows {
		scope := scheduling.PauseScope{WorkspaceID: t.WorkspaceID, BrandID: t.BrandID, AccountID: t.SocialAccountID, ContentKind: t.PostContentKind, Format: t.ContentFormat}
		if c, _ := scheduling.MatchPause([]store.QueuePause{held}, scope); c == "" {
			continue
		}
		if c, _ := scheduling.MatchPause(others, scope); c != "" {
			continue
		}
		out = append(out, t)
	}
	return out, nil
}

// OverduePosts lists the posts with a destination that the pause holds and whose time has passed, in id order (the
// order posts are locked in).
func (e *Engine) OverduePosts(ctx context.Context, q *store.Queries, pause store.QueuePause) ([]uuid.UUID, error) {
	rows, err := e.heldTargets(ctx, q, pause)
	var ids []uuid.UUID
	for _, t := range rows {
		if t.ScheduledAt != nil && t.ScheduledAt.Before(e.now()) {
			ids = append(ids, t.PostID)
		}
	}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	return slices.Compact(ids), err
}

// ApplyResume returns PAUSED targets covered by a resumed pause to the schedule (call after resuming the
// queue_pauses row, in the same transaction). Targets still covered by another active pause stay PAUSED; targets
// whose time passed during the pause get the next rule-compliant time; expired content becomes EXPIRED.
func (e *Engine) ApplyResume(ctx context.Context, q *store.Queries, pause store.QueuePause, publishNow ...bool) (int, error) {
	// Only a person's resume decides about late posts: an API key or an AI client that resumes the queue does not.
	// "Publish now" is an explicit choice (and needs the permission to publish).
	direct := len(publishNow) > 0 && publishNow[0]
	return e.applyResume(ctx, q, pause, !direct && !HumanDecision(ctx), publishNow...)
}

// LockHeldPosts locks the posts the pause holds, in id order. A caller that changes some of them before ApplyResume
// takes all the locks first, so that two resumes at once cannot wait for each other.
func (e *Engine) LockHeldPosts(ctx context.Context, q *store.Queries, pause store.QueuePause) error {
	held, err := e.heldTargets(ctx, q, pause)
	if err != nil {
		return err
	}
	ids := make([]uuid.UUID, 0, len(held))
	for _, t := range held {
		ids = append(ids, t.PostID)
	}
	return lockPosts(ctx, q, ids)
}

// applyResume is ApplyResume with the kind of resume. automatic resumes (a timed pause, a recovered account) do not
// give an overdue post a new time: that is a person's decision. A post already waiting for that decision is taken along
// only by "publish now".
func (e *Engine) applyResume(ctx context.Context, q *store.Queries, pause store.QueuePause, automatic bool, publishNow ...bool) (int, error) {
	direct0 := len(publishNow) > 0 && publishNow[0]
	resume, err := e.heldTargets(ctx, q, pause)
	if err != nil {
		return 0, err
	}
	now := e.now().UTC()
	var postIDs, accountIDs []uuid.UUID
	for _, t := range resume {
		postIDs = append(postIDs, t.PostID)
		accountIDs = append(accountIDs, t.SocialAccountID)
	}
	if err := lockPosts(ctx, q, postIDs); err != nil {
		return 0, err
	}
	if err := e.sched.LockAccounts(ctx, q, accountIDs...); err != nil {
		return 0, err
	}
	posts := map[uuid.UUID]bool{}
	n := 0
	report := resumeReport(ctx)
	for _, t := range resume {
		post, err := q.GetPostByIDForUpdate(ctx, t.PostID)
		if err != nil {
			return n, err
		}
		cur, err := q.GetPostTargetForUpdate(ctx, t.ID)
		if err != nil {
			return n, err
		}
		if cur.Status != StatusPaused {
			continue
		}
		// Waiting for a decision about being late: only an explicit "publish now" makes it.
		if !direct0 && cur.StatusReasonCode != nil && *cur.StatusReasonCode == reasonOverdue {
			report.WaitsForDecision++
			continue
		}
		// A worker is looking at this one right now; it checks the pauses itself and needs no help here.
		if busy, err := e.jobRunning(ctx, q, t.ID); err != nil {
			return n, err
		} else if busy {
			report.InProgress++
			continue
		}
		at := now
		if t.ScheduledAt != nil {
			at = *t.ScheduledAt
		}
		if post.ExpiresAt != nil && post.ExpiresAt.Before(maxTime(at, now)) {
			if err := e.expireTarget(ctx, q, t.ID); err != nil {
				return n, err
			}
			posts[t.PostID] = true
			n++
			continue
		}
		if automatic && e.overdue(&at) {
			if err := e.holdOverdue(ctx, q, t.ID); err != nil {
				return n, err
			}
			posts[t.PostID] = true
			report.WaitsForDecision++
			continue
		}
		if !at.After(now) {
			version, err := q.GetPostVersion(ctx, t.PostVersionID)
			if err != nil {
				return n, err
			}
			st := scheduling.Target{WorkspaceID: t.WorkspaceID, BrandID: t.BrandID, AccountID: t.SocialAccountID,
				PostID: t.PostID, Format: t.ContentFormat, ContentKind: post.ContentKind, ContentHash: version.ContentHash, ExpiresAt: post.ExpiresAt, StrictExpiry: post.StrictExpiry}
			at = now
			// "Now" keeps the posting rules: what they do not allow at once takes the next time they do.
			direct := direct0
			if direct {
				vs, verr := e.sched.ValidateNow(ctx, q, st)
				if verr != nil {
					e.log.WarnContext(ctx, "a held post could not be checked", "target_id", t.ID, "err", verr)
					report.NoTime++
					continue
				}
				direct = !slices.ContainsFunc(vs, func(v scheduling.Violation) bool { return !isPauseCode(v.Code) })
			}
			if direct0 && !direct {
				report.Delayed++
			}
			if !direct {
				at, err = e.sched.NextCompliantTime(ctx, q, st, now)
			}
			if errors.Is(err, scheduling.ErrContentWouldExpire) {
				if err := e.expireTarget(ctx, q, t.ID); err != nil {
					return n, err
				}
				posts[t.PostID] = true
				n++
				continue
			}
			if err != nil {
				// No time can be found for this one (or it cannot be worked out): the others must not wait for it. Its job
				// stays and looks again by itself.
				e.log.WarnContext(ctx, "a held post could not be given a new time", "target_id", t.ID, "err", err)
				report.NoTime++
				if direct0 {
					report.Delayed--
				}
				continue
			}
		}
		if err := q.SetTargetStatus(ctx, store.SetTargetStatusParams{Status: StatusScheduled, ScheduledAt: &at, ID: t.ID}); err != nil {
			return n, err
		}
		if _, err := e.ensureJob(ctx, q, jobSpec{workspaceID: t.WorkspaceID, brandID: t.BrandID, targetID: t.ID, accountID: t.SocialAccountID, runAt: at, actorType: "system"}); err != nil {
			return n, err
		}
		posts[t.PostID] = true
		n++
	}
	for id := range posts {
		if _, err := e.recompute(ctx, q, id, false); err != nil {
			return n, err
		}
	}
	return n, nil
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func (e *Engine) expireTarget(ctx context.Context, q *store.Queries, targetID uuid.UUID) error {
	jobs, err := q.ListJobsForTarget(ctx, targetID)
	if err != nil {
		return err
	}
	for _, j := range jobs {
		if openJob[j.Status] {
			if err := q.FinishJob(ctx, store.FinishJobParams{Status: JobCancelled, LastErrorCode: strPtr(CodeContentExpired), LastErrorMessage: strPtr(statusText(msgExpired, nil)), ID: j.ID}); err != nil {
				return err
			}
		}
	}
	text, code, raw := reasonColumns(msgExpired, nil)
	return q.SetTargetStatus(ctx, store.SetTargetStatusParams{Status: StatusExpired, StatusReason: text, StatusReasonCode: code, StatusReasonParams: raw, LastErrorCode: strPtr(CodeContentExpired), ID: targetID})
}

// recompute updates the post aggregate. force also overrides approval-phase statuses (used right after scheduling a
// post whose brand needs no approval).
func (e *Engine) recompute(ctx context.Context, q *store.Queries, postID uuid.UUID, force bool) (string, error) {
	if !force {
		agg, _, err := e.RecomputePost(ctx, q, postID)
		return agg, err
	}
	post, err := q.GetPostByIDForUpdate(ctx, postID)
	if err != nil {
		return "", err
	}
	if approvalPhase[post.Status] {
		if err := q.SetPostStatus(ctx, store.SetPostStatusParams{Status: StatusApproved, ID: postID}); err != nil {
			return "", err
		}
	}
	agg, _, err := e.RecomputePost(ctx, q, postID)
	return agg, err
}

// needsPerson reports a refusal to send again that only a person can lift.
func needsPerson(err error) bool {
	var e *httpx.Error
	return errors.As(err, &e) && e.Code == "platform_check_needed"
}
