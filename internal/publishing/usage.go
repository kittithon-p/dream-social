package publishing

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

// recordUsage makes the adapter calls of this run land in api_usage, one row per call, as they happen.
func (e *Engine) recordUsage(ctx context.Context, r *run) context.Context {
	params := store.InsertPublishingAPIUsageParams{WorkspaceID: r.job.WorkspaceID, BrandID: &r.job.BrandID, SocialAccountID: &r.account.ID,
		Provider: r.provider.Key()}
	if r.attempt.ID != uuid.Nil {
		id := r.attempt.ID
		params.PublishingAttemptID = &id
	}
	return social.WithUsageRecorder(ctx, func(u social.Usage) {
		p := params
		p.Operation, p.Units = u.Operation, int32(min(max(u.Units, 0), 1<<20)) //nolint:gosec // G115: bounded
		if u.HTTPStatus != 0 {
			p.HttpStatus = ptr(int32(u.HTTPStatus)) //nolint:gosec // G115: HTTP status
		}
		// A refused request may or may not be billed; without an answer assume it was.
		if u.HTTPStatus < 300 {
			p.CostUsdMicros = e.opt.Prices.Cost(p.Provider, u.Operation, u.Units)
		}
		dbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := store.New(e.pool).InsertPublishingAPIUsage(dbCtx, p); err != nil {
			e.log.WarnContext(dbCtx, "api usage not recorded", "provider", p.Provider, "operation", p.Operation, "err", err)
		}
	})
}
