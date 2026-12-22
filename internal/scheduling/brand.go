package scheduling

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/kittithon-p/dream-social/internal/store"
)

// defaultDuplicateDays is the look-back of a brand's duplicate-content check.
const defaultDuplicateDays = 30

// BrandRules are the scheduling settings a user saves on a brand.
type BrandRules struct {
	Timezone            string
	MinIntervalMinutes  int
	DailyPostLimit      int
	ReelsMinLeadMinutes int
	DuplicateCheck      bool
	BlockExpiredContent bool
}

// SaveBrandRules writes the brand-level posting rules, which is what scheduling and publishing read. Call it in the
// transaction that changes the brand. Blackouts, holidays and account-level rows are kept.
func SaveBrandRules(ctx context.Context, q *store.Queries, workspaceID, brandID uuid.UUID, b BrandRules) error {
	p := store.UpsertPostingRuleParams{WorkspaceID: workspaceID, BrandID: brandID, Timezone: b.Timezone,
		MinIntervalMinutes: int32(b.MinIntervalMinutes), DailyPostLimit: int32(b.DailyPostLimit), //nolint:gosec // G115: validated ranges
		ReelsMinLeadMinutes: int32(b.ReelsMinLeadMinutes), BlockExpiredContent: b.BlockExpiredContent, //nolint:gosec // G115: validated range
		Blackouts: json.RawMessage("[]"), Holidays: []pgtype.Date{}}
	cur, err := q.GetPostingRule(ctx, store.GetPostingRuleParams{BrandID: brandID})
	switch {
	case err == nil:
		p.Blackouts, p.Holidays, p.DuplicateWindowDays = cur.Blackouts, cur.Holidays, cur.DuplicateWindowDays
	case !errors.Is(err, pgx.ErrNoRows):
		return err
	}
	if !b.DuplicateCheck {
		p.DuplicateWindowDays = 0
	} else if p.DuplicateWindowDays <= 0 {
		p.DuplicateWindowDays = defaultDuplicateDays
	}
	if _, err = q.UpsertPostingRule(ctx, p); err != nil {
		return err
	}
	if err = q.SetAccountRuleZone(ctx, store.SetAccountRuleZoneParams{BrandID: brandID, Timezone: b.Timezone}); err != nil {
		return err
	}
	return q.SetPostingSlotZone(ctx, store.SetPostingSlotZoneParams{BrandID: brandID, Timezone: b.Timezone})
}
