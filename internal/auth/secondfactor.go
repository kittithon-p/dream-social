package auth

import (
	"context"
	"math"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Guessing budgets for one-time and recovery codes. They are counted per user, so that signing in again does not
// refill them. The sign-in budget can only be spent by someone who got past the first factor. Actions of a signed-in
// person have their own budget, so that a stolen session cannot keep the owner from signing in.
var (
	rulesMFASignIn = []ratelimit.Rule{{Name: "mfa_user", Max: 10, Window: 15 * time.Minute}, {Name: "mfa_user_day", Max: 30, Window: 24 * time.Hour}}
	rulesMFAAction = []ratelimit.Rule{{Name: "mfa_action", Max: 10, Window: 15 * time.Minute}, {Name: "mfa_action_day", Max: 30, Window: 24 * time.Hour}}
	ruleMFAAlert   = ratelimit.Rule{Name: "mfa_alert", Max: 1, Window: 24 * time.Hour}
)

// limitSecondFactor counts one guess. Unlike other limits it does not fail open: without Redis the guesses are counted
// in this process.
func (s *Service) limitSecondFactor(ctx context.Context, rules []ratelimit.Rule, key string) error {
	for _, rule := range rules {
		res, err := s.Limiter.Allow(ctx, rule, key)
		if err != nil {
			s.Log.WarnContext(ctx, "rate limiter unavailable, counting second-factor attempts in this process", "rule", rule.Name, "err", err)
			if res, err = s.localLimiter().Allow(ctx, rule, key); err != nil {
				return err
			}
		}
		if !res.Allowed {
			e := httpx.TooManyRequests("too many attempts, try again later")
			e.RetryAfter = int(math.Ceil(res.RetryAfter.Seconds()))
			return e
		}
	}
	return nil
}

func (s *Service) localLimiter() *ratelimit.Memory {
	s.localOnce.Do(func() { s.local = ratelimit.NewMemoryAt(s.now) })
	return s.local
}

func (s *Service) resetLimits(ctx context.Context, rules []ratelimit.Rule, key string) {
	for _, rule := range rules {
		_ = s.Limiter.Reset(ctx, rule, key)
		_ = s.localLimiter().Reset(ctx, rule, key)
	}
}

// alertSecondFactor tells the owner, at most once a day, that someone who passed the first factor is guessing codes.
func (s *Service) alertSecondFactor(ctx context.Context, r *http.Request, userID uuid.UUID) {
	res, err := s.Limiter.Allow(ctx, ruleMFAAlert, userID.String())
	if err != nil {
		res, err = s.localLimiter().Allow(ctx, ruleMFAAlert, userID.String())
	}
	if err == nil && !res.Allowed {
		return
	}
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		u, err := q.GetUserByID(ctx, userID)
		if err != nil {
			return err
		}
		return s.securityNotice(ctx, q, u, "two_factor_attempts")
	})
	if err != nil {
		s.Log.ErrorContext(r.Context(), "second-factor alert failed", "err", err)
	}
}
