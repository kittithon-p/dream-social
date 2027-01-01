// Package httpapi lets people read and edit the posting schedule of a brand (FR-SCH-001, 006, 007, 016): posting
// slots, blackout periods, holidays and per-account limits. The rules themselves are applied by package scheduling.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/scheduling"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace"
)

// Limits of what one brand can store.
const (
	maxSlots     = 200
	maxBlackouts = 50
	maxHolidays  = 366
	maxNextSlots = 10
	maxAffected  = 20
)

var contentKinds = []string{"feed", "reel", "story", "poster", "carousel", "video", "text"}

// API serves the posting schedule.
type API struct {
	Pool   *pgxpool.Pool
	Engine *scheduling.Service
}

// New returns the API with the default engine.
func New(pool *pgxpool.Pool) *API { return &API{Pool: pool, Engine: scheduling.NewService()} }

// Routes are mounted under /api/v1/workspaces/{workspaceID}.
func (a *API) Routes(r chi.Router) {
	read := workspace.Require(rbac.PermBrandsRead)
	manage := workspace.Require(rbac.PermBrandsManage)
	r.With(read).Get("/brands/{brandID}/posting-schedule", httpx.Handle(a.handleGet))
	r.With(manage).Put("/brands/{brandID}/posting-schedule", httpx.Handle(a.handlePutBrand))
	r.With(manage).Put("/brands/{brandID}/posting-schedule/accounts/{accountID}", httpx.Handle(a.handlePutAccount))
	r.With(manage).Delete("/brands/{brandID}/posting-schedule/accounts/{accountID}", httpx.Handle(a.handleDeleteAccount))
	r.With(manage).Post("/brands/{brandID}/posting-slots", httpx.Handle(a.handleAddSlots))
	r.With(manage).Delete("/brands/{brandID}/posting-slots/{slotID}", httpx.Handle(a.handleDeleteSlot))
	r.With(workspace.Require(rbac.PermPostsSchedule)).Get("/social-accounts/{accountID}/next-slots", httpx.Handle(a.handleNextSlots))
}

// Rules is what can be set for a brand (blackouts and holidays) and for one account (all fields).
type Rules struct {
	MinIntervalMinutes  int                   `json:"min_interval_minutes"`
	DailyPostLimit      int                   `json:"daily_post_limit"`
	ReelsMinLeadMinutes int                   `json:"reels_min_lead_minutes"`
	DuplicateWindowDays int                   `json:"duplicate_window_days"`
	BlockExpiredContent bool                  `json:"block_expired_content"`
	Blackouts           []scheduling.Blackout `json:"blackouts"`
	Holidays            []string              `json:"holidays"`
}

// AccountRules are the rules an account has of its own.
type AccountRules struct {
	SocialAccountID uuid.UUID `json:"social_account_id"`
	Rules
}

// Slot is a weekly posting time in the brand's time zone.
type Slot struct {
	ID              uuid.UUID  `json:"id"`
	SocialAccountID *uuid.UUID `json:"social_account_id"`
	Weekday         int        `json:"weekday"`
	Time            string     `json:"time"`
	ContentKind     *string    `json:"content_kind"`
}

// Schedule is the posting schedule of a brand.
type Schedule struct {
	Timezone string         `json:"timezone"`
	Brand    Rules          `json:"brand"`
	Accounts []AccountRules `json:"accounts"`
	Slots    []Slot         `json:"slots"`
	Affected Affected       `json:"affected"`
	// NewlyAffected, answered when periods or account rules are saved, is what that change has covered: it includes
	// times of repeating posts that have no copy yet. All of it still goes out at its time.
	NewlyAffected *NewlyAffected `json:"newly_affected,omitempty"`
}

// Affected are the scheduled posts inside a blackout period or on a holiday. Changing the periods neither moves nor
// cancels them: they go out at their time unless a person moves them.
type Affected struct {
	Count int            `json:"count"`
	Posts []AffectedPost `json:"posts"` // the first few; empty without permission to read posts
}

// NewlyAffected is what a change of the periods has newly covered. Count is per post and account, PostCount counts each
// post and each planned time of a repeating post once. Posts has every account of the first maxAffected of these, so that
// what is left out is PostCount less what is listed.
type NewlyAffected struct {
	Affected
	PostCount int `json:"post_count"`
}

// AffectedPost is one post on one account.
type AffectedPost struct {
	PostID          uuid.UUID `json:"post_id"`
	SocialAccountID uuid.UUID `json:"social_account_id"`
	Title           string    `json:"title"`
	ScheduledAt     time.Time `json:"scheduled_at"`
	// The two below are only said in NewlyAffected. SeriesID marks a time that a repeating post has planned and not yet
	// made a post of: PostID is then the source it repeats, which cannot move that one time. State is "paused" when it
	// does not go out as long as it is held, "awaiting_approval" when it goes out only if approved before its time.
	SeriesID *uuid.UUID `json:"series_id,omitempty"`
	State    string     `json:"state,omitempty"`
}

func brandFor(r *http.Request, q *store.Queries) (store.Brand, error) {
	access := identity.AccessFrom(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "brandID"))
	if err != nil || !access.CanAccessBrand(id) {
		return store.Brand{}, httpx.NotFound("brand not found")
	}
	b, err := q.GetBrand(r.Context(), store.GetBrandParams{WorkspaceID: access.WorkspaceID, ID: id})
	if db.IsNotFound(err) {
		return b, httpx.NotFound("brand not found")
	}
	return b, err
}

// accountOf loads an account the caller may see; brandID, when not nil, must be its brand.
func accountOf(r *http.Request, q *store.Queries, raw string, brandID *uuid.UUID) (store.SocialAccount, error) {
	access := identity.AccessFrom(r.Context())
	notFound := httpx.NotFound("social account not found")
	id, err := uuid.Parse(raw)
	if err != nil {
		return store.SocialAccount{}, notFound
	}
	acct, err := q.GetSocialAccount(r.Context(), store.GetSocialAccountParams{WorkspaceID: access.WorkspaceID, ID: id})
	switch {
	case db.IsNotFound(err):
		return acct, notFound
	case err != nil:
		return acct, err
	case !access.CanAccessBrand(acct.BrandID) || (brandID != nil && acct.BrandID != *brandID):
		return store.SocialAccount{}, notFound
	}
	return acct, nil
}

func zoneOf(ctx context.Context, q *store.Queries, brandID uuid.UUID) (string, error) {
	return q.BrandZone(ctx, brandID)
}

func toRules(row store.PostingRule) (Rules, error) {
	out := Rules{MinIntervalMinutes: int(row.MinIntervalMinutes), DailyPostLimit: int(row.DailyPostLimit), ReelsMinLeadMinutes: int(row.ReelsMinLeadMinutes),
		DuplicateWindowDays: int(row.DuplicateWindowDays), BlockExpiredContent: row.BlockExpiredContent, Blackouts: []scheduling.Blackout{}, Holidays: []string{}}
	if len(row.Blackouts) > 0 {
		if err := json.Unmarshal(row.Blackouts, &out.Blackouts); err != nil {
			return out, err
		}
	}
	for i := range out.Blackouts {
		if out.Blackouts[i].Weekdays == nil {
			out.Blackouts[i].Weekdays = []int{}
		}
	}
	for _, d := range row.Holidays {
		if d.Valid {
			out.Holidays = append(out.Holidays, d.Time.Format(time.DateOnly))
		}
	}
	return out, nil
}

// brandRow is the brand-level rule row; a brand without one has the defaults.
func brandRow(ctx context.Context, q *store.Queries, b store.Brand) (store.PostingRule, error) {
	row, err := q.GetPostingRule(ctx, store.GetPostingRuleParams{BrandID: b.ID})
	if !db.IsNotFound(err) {
		return row, err
	}
	zone, err := zoneOf(ctx, q, b.ID)
	if err != nil {
		return row, err
	}
	d := scheduling.DefaultRules()
	return store.PostingRule{WorkspaceID: b.WorkspaceID, BrandID: b.ID, Timezone: zone, MinIntervalMinutes: int32(d.MinInterval / time.Minute), //nolint:gosec // G115: small constant
		ReelsMinLeadMinutes: int32(d.ReelsLead / time.Minute), DuplicateWindowDays: int32(d.DuplicateWindow / (24 * time.Hour)), BlockExpiredContent: d.BlockExpired}, nil //nolint:gosec // G115: small constants
}

func (a *API) load(ctx context.Context, q *store.Queries, access *rbac.Access, b store.Brand) (Schedule, error) {
	out := Schedule{Accounts: []AccountRules{}, Slots: []Slot{}}
	var err error
	if out.Affected, err = a.affected(ctx, q, access, b); err != nil {
		return out, err
	}
	if out.Timezone, err = zoneOf(ctx, q, b.ID); err != nil {
		return out, err
	}
	row, err := brandRow(ctx, q, b)
	if err != nil {
		return out, err
	}
	if out.Brand, err = toRules(row); err != nil {
		return out, err
	}
	rows, err := q.ListPostingRules(ctx, store.ListPostingRulesParams{WorkspaceID: access.WorkspaceID, BrandID: b.ID})
	if err != nil {
		return out, err
	}
	for _, row := range rows {
		if row.SocialAccountID == nil {
			continue
		}
		rules, err := toRules(row)
		if err != nil {
			return out, err
		}
		out.Accounts = append(out.Accounts, AccountRules{SocialAccountID: *row.SocialAccountID, Rules: rules})
	}
	slots, err := q.ListAllPostingSlots(ctx, store.ListAllPostingSlotsParams{WorkspaceID: access.WorkspaceID, BrandID: b.ID})
	if err != nil {
		return out, err
	}
	for _, s := range slots {
		if !s.Enabled {
			continue
		}
		minutes := s.LocalTime.Microseconds / int64(time.Minute/time.Microsecond)
		out.Slots = append(out.Slots, Slot{ID: s.ID, SocialAccountID: s.SocialAccountID, Weekday: int(s.Weekday),
			Time: time.Date(0, 1, 1, 0, int(minutes), 0, 0, time.UTC).Format("15:04"), ContentKind: s.ContentKind})
	}
	return out, nil
}

// affected finds the scheduled posts that the blackouts and holidays in force now cover.
func (a *API) affected(ctx context.Context, q *store.Queries, access *rbac.Access, b store.Brand) (Affected, error) {
	out := Affected{Posts: []AffectedPost{}}
	limit := int32(2000)
	rows, err := q.ListBrandScheduledTargets(ctx, store.ListBrandScheduledTargetsParams{WorkspaceID: access.WorkspaceID, BrandID: b.ID, RowLimit: &limit})
	if err != nil {
		return out, err
	}
	rules := map[uuid.UUID]scheduling.Rules{}
	for _, t := range rows {
		r, ok := rules[t.SocialAccountID]
		if !ok {
			if r, err = a.Engine.Rules(ctx, q, b.ID, t.SocialAccountID); err != nil {
				return out, err
			}
			rules[t.SocialAccountID] = r
		}
		if t.ScheduledAt == nil || !r.Closed(*t.ScheduledAt) {
			continue
		}
		out.Count++
		if len(out.Posts) < maxAffected && access.Has(rbac.PermPostsRead) {
			out.Posts = append(out.Posts, AffectedPost{PostID: t.PostID, SocialAccountID: t.SocialAccountID, Title: t.Title, ScheduledAt: *t.ScheduledAt})
		}
	}
	return out, nil
}

func (a *API) handleGet(w http.ResponseWriter, r *http.Request) error {
	q := store.New(a.Pool)
	b, err := brandFor(r, q)
	if err != nil {
		return err
	}
	out, err := a.load(r.Context(), q, identity.AccessFrom(r.Context()), b)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

// change runs fn in a transaction on the brand of the request, records it and answers with the schedule. periods says
// that fn saves blackouts and holidays, so the answer also names what they newly cover.
func (a *API) change(w http.ResponseWriter, r *http.Request, action string, meta map[string]any, periods bool, fn func(q *store.Queries, b store.Brand) error) error {
	ctx := r.Context()
	access := identity.AccessFrom(ctx)
	var out Schedule
	err := db.InTx(ctx, a.Pool, func(q *store.Queries) error {
		b, err := brandFor(r, q)
		if err != nil {
			return err
		}
		var items []comingPost
		var closed []bool
		if periods {
			if items, closed, err = a.beforePeriods(ctx, q, b); err != nil {
				return err
			}
		}
		if err := fn(q, b); err != nil {
			return err
		}
		var newly *NewlyAffected
		if periods {
			if newly, err = a.newlyCovered(ctx, q, access, b, items, closed); err != nil {
				return err
			}
		}
		if err := audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &access.WorkspaceID, BrandID: &b.ID, Action: action,
			TargetType: "brand", TargetID: b.ID.String(), Metadata: meta}); err != nil {
			return err
		}
		out, err = a.load(ctx, q, access, b)
		out.NewlyAffected = newly
		return err
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

// periods checks blackouts and holidays and returns them as stored.
func periods(v httpx.Validation, blackouts []scheduling.Blackout, holidays []string) (json.RawMessage, []pgtype.Date) {
	v.Check(len(blackouts) <= maxBlackouts, "blackouts", "too many")
	for _, b := range blackouts {
		if err := b.Validate(); err != nil {
			v.Check(false, "blackouts", "weekdays are 0-6 and times are HH:MM")
		}
	}
	v.Check(len(holidays) <= maxHolidays, "holidays", "too many")
	dates := []pgtype.Date{}
	sorted := slices.Clone(holidays)
	slices.Sort(sorted)
	for _, h := range slices.Compact(sorted) {
		d, err := time.Parse(time.DateOnly, h)
		v.Check(err == nil && d.Year() >= 2000 && d.Year() <= 2200, "holidays", "dates are YYYY-MM-DD")
		dates = append(dates, pgtype.Date{Time: d, Valid: true})
	}
	if blackouts == nil {
		blackouts = []scheduling.Blackout{}
	}
	raw, err := json.Marshal(blackouts)
	v.Check(err == nil, "blackouts", "cannot be stored")
	return raw, dates
}

func upsert(ctx context.Context, q *store.Queries, row store.PostingRule) error {
	_, err := q.UpsertPostingRule(ctx, store.UpsertPostingRuleParams{WorkspaceID: row.WorkspaceID, BrandID: row.BrandID, SocialAccountID: row.SocialAccountID,
		Timezone: row.Timezone, MinIntervalMinutes: row.MinIntervalMinutes, DailyPostLimit: row.DailyPostLimit, ReelsMinLeadMinutes: row.ReelsMinLeadMinutes,
		DuplicateWindowDays: row.DuplicateWindowDays, BlockExpiredContent: row.BlockExpiredContent, Blackouts: row.Blackouts, Holidays: row.Holidays})
	return err
}

type brandPeriods struct {
	Blackouts []scheduling.Blackout `json:"blackouts"`
	Holidays  []string              `json:"holidays"`
}

func (a *API) handlePutBrand(w http.ResponseWriter, r *http.Request) error {
	var req brandPeriods
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	v := httpx.Validation{}
	blackouts, holidays := periods(v, req.Blackouts, req.Holidays)
	if err := v.Err(); err != nil {
		return err
	}
	meta := map[string]any{"blackouts": len(req.Blackouts), "holidays": len(holidays)}
	return a.change(w, r, "brand.posting_schedule_update", meta, true, func(q *store.Queries, b store.Brand) error {
		row, err := brandRow(r.Context(), q, b)
		if err != nil {
			return err
		}
		row.Blackouts, row.Holidays = blackouts, holidays
		return upsert(r.Context(), q, row)
	})
}

func (a *API) handlePutAccount(w http.ResponseWriter, r *http.Request) error {
	var req Rules
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	v := httpx.Validation{}
	v.Check(req.MinIntervalMinutes >= 0 && req.MinIntervalMinutes <= 10080, "min_interval_minutes", "0-10080")
	v.Check(req.DailyPostLimit >= 0 && req.DailyPostLimit <= 1000, "daily_post_limit", "0-1000")
	v.Check(req.ReelsMinLeadMinutes >= 0 && req.ReelsMinLeadMinutes <= 10080, "reels_min_lead_minutes", "0-10080")
	v.Check(req.DuplicateWindowDays >= 0 && req.DuplicateWindowDays <= 365, "duplicate_window_days", "0-365")
	blackouts, holidays := periods(v, req.Blackouts, req.Holidays)
	if err := v.Err(); err != nil {
		return err
	}
	raw := chi.URLParam(r, "accountID")
	return a.change(w, r, "brand.posting_schedule_update", map[string]any{"social_account_id": raw}, true, func(q *store.Queries, b store.Brand) error {
		acct, err := accountOf(r, q, raw, &b.ID)
		if err != nil {
			return err
		}
		zone, err := zoneOf(r.Context(), q, b.ID)
		if err != nil {
			return err
		}
		return upsert(r.Context(), q, store.PostingRule{WorkspaceID: b.WorkspaceID, BrandID: b.ID, SocialAccountID: &acct.ID, Timezone: zone,
			MinIntervalMinutes: int32(req.MinIntervalMinutes), DailyPostLimit: int32(req.DailyPostLimit), //nolint:gosec // G115: validated ranges
			ReelsMinLeadMinutes: int32(req.ReelsMinLeadMinutes), DuplicateWindowDays: int32(req.DuplicateWindowDays), //nolint:gosec // G115: validated ranges
			BlockExpiredContent: req.BlockExpiredContent, Blackouts: blackouts, Holidays: holidays})
	})
}

func (a *API) handleDeleteAccount(w http.ResponseWriter, r *http.Request) error {
	raw := chi.URLParam(r, "accountID")
	return a.change(w, r, "brand.posting_schedule_update", map[string]any{"social_account_id": raw, "removed": true}, false, func(q *store.Queries, b store.Brand) error {
		acct, err := accountOf(r, q, raw, &b.ID)
		if err != nil {
			return err
		}
		_, err = q.DeleteAccountPostingRule(r.Context(), store.DeleteAccountPostingRuleParams{WorkspaceID: b.WorkspaceID, BrandID: b.ID, SocialAccountID: acct.ID})
		return err
	})
}

type slotRequest struct {
	SocialAccountID *uuid.UUID `json:"social_account_id"`
	Weekdays        []int      `json:"weekdays"`
	Time            string     `json:"time"`
	ContentKind     *string    `json:"content_kind"`
}

func (a *API) handleAddSlots(w http.ResponseWriter, r *http.Request) error {
	var req slotRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	v := httpx.Validation{}
	minutes, err := scheduling.ParseClock(req.Time)
	v.Check(err == nil, "time", "HH:MM")
	v.Check(len(req.Weekdays) > 0 && len(req.Weekdays) <= 7, "weekdays", "choose at least one day")
	for _, d := range req.Weekdays {
		v.Check(d >= 0 && d <= 6, "weekdays", "0 (Sunday) to 6")
	}
	v.Check(req.ContentKind == nil || slices.Contains(contentKinds, *req.ContentKind), "content_kind", "unknown kind")
	if err := v.Err(); err != nil {
		return err
	}
	meta := map[string]any{"time": req.Time, "weekdays": req.Weekdays}
	return a.change(w, r, "brand.posting_slot_create", meta, false, func(q *store.Queries, b store.Brand) error {
		ctx := r.Context()
		if req.SocialAccountID != nil {
			if _, err := accountOf(r, q, req.SocialAccountID.String(), &b.ID); err != nil {
				return err
			}
		}
		zone, err := zoneOf(ctx, q, b.ID)
		if err != nil {
			return err
		}
		for _, d := range req.Weekdays {
			if _, err := q.InsertPostingSlot(ctx, store.InsertPostingSlotParams{WorkspaceID: b.WorkspaceID, BrandID: b.ID, SocialAccountID: req.SocialAccountID,
				Weekday: int16(d), LocalTime: pgtype.Time{Microseconds: int64(minutes) * int64(time.Minute/time.Microsecond), Valid: true}, //nolint:gosec // G115: 0-6
				Timezone: zone, ContentKind: req.ContentKind}); err != nil {
				return err
			}
		}
		n, err := q.CountPostingSlots(ctx, b.ID)
		if err != nil {
			return err
		}
		if n > maxSlots {
			return httpx.Validation{"weekdays": "a brand can have at most " + strconv.Itoa(maxSlots) + " posting times"}.Err()
		}
		return nil
	})
}

func (a *API) handleDeleteSlot(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(chi.URLParam(r, "slotID"))
	if err != nil {
		return httpx.NotFound("posting time not found")
	}
	return a.change(w, r, "brand.posting_slot_delete", map[string]any{"slot_id": id.String()}, false, func(q *store.Queries, b store.Brand) error {
		n, err := q.DeleteBrandPostingSlot(r.Context(), store.DeleteBrandPostingSlotParams{WorkspaceID: b.WorkspaceID, BrandID: b.ID, ID: id})
		if err == nil && n == 0 {
			return httpx.NotFound("posting time not found")
		}
		return err
	})
}

// NextSlots are the free times of an account, for showing before a post is scheduled. They are not reserved.
type NextSlots struct {
	Timezone string      `json:"timezone"`
	Times    []time.Time `json:"times"`
}

func (a *API) handleNextSlots(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	q := store.New(a.Pool)
	acct, err := accountOf(r, q, chi.URLParam(r, "accountID"), nil)
	if err != nil {
		return err
	}
	query := r.URL.Query()
	count := 1
	v := httpx.Validation{}
	if raw := query.Get("count"); raw != "" {
		count, err = strconv.Atoi(raw)
		v.Check(err == nil && count >= 1 && count <= maxNextSlots, "count", "1-10")
	}
	kind := query.Get("content_kind")
	v.Check(kind == "" || slices.Contains(contentKinds, kind), "content_kind", "unknown kind")
	if err := v.Err(); err != nil {
		return err
	}
	zone, err := zoneOf(ctx, q, acct.BrandID)
	if err != nil {
		return err
	}
	target := scheduling.Target{WorkspaceID: acct.WorkspaceID, BrandID: acct.BrandID, AccountID: acct.ID, ContentKind: kind, Format: kind}
	times, err := a.Engine.AvailableSlots(ctx, q, target, time.Time{}, count)
	switch {
	case errors.Is(err, scheduling.ErrNoSlot):
		times = []time.Time{}
	case err != nil:
		return err
	}
	httpx.Data(w, http.StatusOK, NextSlots{Timezone: zone, Times: times})
	return nil
}
