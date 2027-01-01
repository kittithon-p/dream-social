package scheduling

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/kittithon-p/dream-social/internal/store"
)

// Target is what is being scheduled: one post on one social account.
type Target struct {
	WorkspaceID  uuid.UUID
	BrandID      uuid.UUID
	AccountID    uuid.UUID
	PostID       uuid.UUID // uuid.Nil when asking for free slots without a post
	Format       string    // post_targets.content_format
	ContentKind  string    // posts.content_kind
	ContentHash  []byte    // post_versions.content_hash (nil skips the duplicate check)
	ExpiresAt    *time.Time
	StrictExpiry bool
}

// Service is the DB-backed scheduling engine. All methods take the caller's Queries so they run in its transaction.
type Service struct {
	// Now is the clock (tests override it).
	Now func() time.Time
	// SlotHorizonDays limits the posting-slot search (default 60 local days).
	SlotHorizonDays int
	// GridStep and GridHorizon drive the fallback search when no slots are configured (default every 15 minutes for 30 days).
	GridStep    time.Duration
	GridHorizon time.Duration
}

// NewService returns a service with defaults.
func NewService() *Service {
	return &Service{Now: time.Now, SlotHorizonDays: 60, GridStep: 15 * time.Minute, GridHorizon: 30 * 24 * time.Hour}
}

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

// Rules resolves the effective rules of an account. Its own row overrides the brand's limits; blackouts and holidays
// add up, so that a day the brand does not post stays free on every account. Without rows DefaultRules apply.
func (s *Service) Rules(ctx context.Context, q *store.Queries, brandID, accountID uuid.UUID) (Rules, error) {
	base, err := s.brandRules(ctx, q, brandID)
	if err != nil {
		return Rules{}, err
	}
	row, err := q.GetPostingRule(ctx, store.GetPostingRuleParams{BrandID: brandID, SocialAccountID: &accountID})
	if errors.Is(err, pgx.ErrNoRows) {
		return base, nil
	}
	if err != nil {
		return Rules{}, err
	}
	own, err := RulesFromRow(row)
	if err != nil {
		return Rules{}, err
	}
	own.Blackouts = append(own.Blackouts, base.Blackouts...)
	maps.Copy(own.Holidays, base.Holidays)
	return own, nil
}

func (s *Service) brandRules(ctx context.Context, q *store.Queries, brandID uuid.UUID) (Rules, error) {
	row, err := q.GetPostingRule(ctx, store.GetPostingRuleParams{BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return defaultRulesFor(ctx, q, brandID)
	}
	if err != nil {
		return Rules{}, err
	}
	return RulesFromRow(row)
}

// defaultRulesFor is DefaultRules in the brand's (else the workspace's) time zone.
func defaultRulesFor(ctx context.Context, q *store.Queries, brandID uuid.UUID) (Rules, error) {
	r := DefaultRules()
	tz, err := q.BrandZone(ctx, brandID)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, nil
	}
	if err != nil {
		return Rules{}, err
	}
	if loc, lerr := time.LoadLocation(tz); lerr == nil {
		r.Timezone, r.Location = tz, loc
	}
	return r, nil
}

// LockAccounts serialises scheduling per account for the rest of the caller's transaction (pg_advisory_xact_lock),
// in a stable order so two transactions never deadlock.
func (s *Service) LockAccounts(ctx context.Context, q *store.Queries, ids ...uuid.UUID) error {
	sorted := slices.Clone(ids)
	slices.SortFunc(sorted, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	sorted = slices.Compact(sorted)
	for _, id := range sorted {
		if err := q.LockAccountSchedule(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) existing(ctx context.Context, q *store.Queries, t Target, from, to time.Time) ([]time.Time, error) {
	rows, err := q.AccountTargetTimes(ctx, store.AccountTargetTimesParams{SocialAccountID: t.AccountID, ExcludePostID: t.PostID, FromAt: from, ToAt: to})
	if err != nil {
		return nil, err
	}
	out := make([]time.Time, len(rows))
	for i, r := range rows {
		out[i] = r.EffectiveAt
	}
	return out, nil
}

// duplicate tells whether the account has the same content within the window around at, the time t would go out.
func (s *Service) duplicate(ctx context.Context, q *store.Queries, r Rules, t Target, at time.Time) (bool, error) {
	if len(t.ContentHash) == 0 || r.DuplicateWindow <= 0 {
		return false, nil
	}
	rows, err := q.RecentPublishedHashes(ctx, store.RecentPublishedHashesParams{AccountIds: []uuid.UUID{t.AccountID}, ExcludePostID: t.PostID,
		FromAt: at.Add(-r.DuplicateWindow), ToAt: at.Add(r.DuplicateWindow)})
	if err != nil {
		return false, err
	}
	for _, row := range rows {
		if bytes.Equal(row.ContentHash, t.ContentHash) {
			return true, nil
		}
	}
	return false, nil
}

// PauseCode returns the active pause code covering the target ("" when not paused).
func (s *Service) PauseCode(ctx context.Context, q *store.Queries, sc PauseScope) (string, error) {
	pauses, err := q.ListActivePauses(ctx, sc.WorkspaceID)
	if err != nil {
		return "", err
	}
	code, _ := MatchPause(pauses, sc)
	return code, nil
}

// IsPaused reports whether dispatch of the target is blocked by a queue pause or emergency stop.
func (s *Service) IsPaused(ctx context.Context, q *store.Queries, t Target) (bool, string, error) {
	code, err := s.PauseCode(ctx, q, PauseScope{WorkspaceID: t.WorkspaceID, BrandID: t.BrandID, AccountID: t.AccountID, ContentKind: t.ContentKind, Format: t.Format})
	return code != "", code, err
}

func window(r Rules, at time.Time) (time.Time, time.Time) {
	pad := max(r.MinInterval, 48*time.Hour)
	return at.Add(-pad), at.Add(pad)
}

// Validate checks every rule for publishing t at at. Pauses are reported too (account_paused, queue_paused,
// emergency_stop) because scheduling into a paused queue must be visible to the user.
func (s *Service) Validate(ctx context.Context, q *store.Queries, t Target, at time.Time) ([]Violation, error) {
	return s.validate(ctx, q, t, at, false)
}

// ValidateNow checks the rules for publishing immediately (no past/lead-time checks).
func (s *Service) ValidateNow(ctx context.Context, q *store.Queries, t Target) ([]Violation, error) {
	return s.validate(ctx, q, t, s.now(), true)
}

func (s *Service) validate(ctx context.Context, q *store.Queries, t Target, at time.Time, immediate bool) ([]Violation, error) {
	now := s.now()
	r, err := s.Rules(ctx, q, t.BrandID, t.AccountID)
	if err != nil {
		return nil, err
	}
	from, to := window(r, at)
	existing, err := s.existing(ctx, q, t, from, to)
	if err != nil {
		return nil, err
	}
	dup, err := s.duplicate(ctx, q, r, t, at)
	if err != nil {
		return nil, err
	}
	_, code, err := s.IsPaused(ctx, q, t)
	if err != nil {
		return nil, err
	}
	return Evaluate(r, Check{At: at, Now: now, Format: t.Format, ContentKind: t.ContentKind, ExpiresAt: t.ExpiresAt, StrictExpiry: t.StrictExpiry,
		Existing: existing, Duplicate: dup, PauseCode: code, Immediate: immediate}), nil
}

// NextAvailableSlot returns the first rule-compliant posting slot at or after after.
func (s *Service) NextAvailableSlot(ctx context.Context, q *store.Queries, t Target, after time.Time) (time.Time, error) {
	out, err := s.AvailableSlots(ctx, q, t, after, 1)
	if err != nil {
		return time.Time{}, err
	}
	return out[0], nil
}

// AvailableSlots returns up to n rule-compliant slots ("หาเวลาว่างสำหรับโพสต์อีก 5 เรื่อง"). Configured posting slots
// are used when present; otherwise compliant times on a 15-minute grid starting at now + lead time.
func (s *Service) AvailableSlots(ctx context.Context, q *store.Queries, t Target, after time.Time, n int) ([]time.Time, error) {
	rows, err := q.ListPostingSlots(ctx, store.ListPostingSlotsParams{WorkspaceID: t.WorkspaceID, BrandID: t.BrandID, SocialAccountID: &t.AccountID})
	if err != nil {
		return nil, err
	}
	slots, err := SlotsFromRows(rows, t.AccountID, t.ContentKind)
	if err != nil {
		return nil, err
	}
	return s.search(ctx, q, t, after, n, slots)
}

// NextCompliantTime ignores posting slots and returns the first compliant time on the fallback grid (used to resume
// posts that became due while their queue was paused).
func (s *Service) NextCompliantTime(ctx context.Context, q *store.Queries, t Target, after time.Time) (time.Time, error) {
	out, err := s.search(ctx, q, t, after, 1, nil)
	if err != nil {
		return time.Time{}, err
	}
	return out[0], nil
}

// ReserveNextSlot locks the account schedule for the caller's transaction and returns the next free slot. The caller
// must persist the target time in the same transaction so concurrent reservations see it.
func (s *Service) ReserveNextSlot(ctx context.Context, q *store.Queries, t Target, after time.Time) (time.Time, error) {
	if err := s.LockAccounts(ctx, q, t.AccountID); err != nil {
		return time.Time{}, err
	}
	return s.NextAvailableSlot(ctx, q, t, after)
}

func (s *Service) search(ctx context.Context, q *store.Queries, t Target, after time.Time, n int, slots []Slot) ([]time.Time, error) {
	if n < 1 {
		n = 1
	}
	now := s.now()
	r, err := s.Rules(ctx, q, t.BrandID, t.AccountID)
	if err != nil {
		return nil, err
	}
	start := after
	if start.Before(now) {
		start = now
	}
	var cands []time.Time
	if len(slots) > 0 {
		days := s.SlotHorizonDays
		if days <= 0 {
			days = 60
		}
		cands = SlotTimes(slots, start, days)
	} else {
		step, horizon := s.GridStep, s.GridHorizon
		if step <= 0 {
			step = 15 * time.Minute
		}
		if horizon <= 0 {
			horizon = 30 * 24 * time.Hour
		}
		if IsShortVideo(t.Format, t.ContentKind) && start.Before(now.Add(r.ReelsLead)) {
			start = now.Add(r.ReelsLead)
		}
		cands = GridTimes(start, step, int(horizon/step))
	}
	if len(cands) == 0 {
		return nil, ErrNoSlot
	}
	from, _ := window(r, cands[0])
	_, to := window(r, cands[len(cands)-1])
	existing, err := s.existing(ctx, q, t, from, to)
	if err != nil {
		return nil, err
	}
	out, err := FindSlots(r, cands, Check{Now: now, Format: t.Format, ContentKind: t.ContentKind, ExpiresAt: t.ExpiresAt, StrictExpiry: t.StrictExpiry, Existing: existing}, n)
	if err != nil {
		return nil, fmt.Errorf("%w (account %s)", err, t.AccountID)
	}
	return out, nil
}
