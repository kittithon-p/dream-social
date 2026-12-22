package app

import (
	"github.com/kittithon-p/dream-social/internal/config"
	"github.com/kittithon-p/dream-social/internal/plans"
)

// PlanGuard is nil unless PLANS_ENABLED is set, so that a normal installation runs no plan queries at all.
func PlanGuard(cfg *config.Config) *plans.Guard {
	if !cfg.Plans.Enabled {
		return nil
	}
	return &plans.Guard{Default: cfg.Plans.Default}
}
