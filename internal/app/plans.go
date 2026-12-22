package app

import (
	"context"
	"fmt"

	"github.com/kittithon-p/dream-social/internal/config"
	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/store"
)

// PlanGuard is nil unless PLANS_ENABLED is set, so that a normal installation runs no plan queries at all.
func PlanGuard(cfg *config.Config) *plans.Guard {
	if !cfg.Plans.Enabled {
		return nil
	}
	g := &plans.Guard{Default: cfg.Plans.Default}
	if cfg.Billing.Provider != "" {
		g.Fallback = cfg.Billing.FallbackPlan
	}
	return g
}

// checkPlans refuses to start with a configured plan that does not exist: every limited action would fail.
func checkPlans(ctx context.Context, q *store.Queries, g *plans.Guard) error {
	if g == nil {
		return nil
	}
	for name, code := range map[string]string{"PLAN_DEFAULT": g.Default, "BILLING_FALLBACK_PLAN": g.Fallback} {
		if code == "" {
			continue
		}
		if _, err := q.PlanGet(ctx, code); db.IsNotFound(err) {
			return fmt.Errorf("%s=%s is not a defined plan: run `api plans set %s --file plan.json` first", name, code, code)
		} else if err != nil {
			return err
		}
	}
	return nil
}
