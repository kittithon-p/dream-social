package auth

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
)

type brokenLimiter struct{}

func (brokenLimiter) Allow(context.Context, ratelimit.Rule, string) (ratelimit.Result, error) {
	return ratelimit.Result{Allowed: true}, errors.New("redis is down")
}
func (brokenLimiter) Reset(context.Context, ratelimit.Rule, string) error {
	return errors.New("redis is down")
}

func TestSecondFactorIsStillLimitedWithoutRedis(t *testing.T) {
	start := time.Now()
	s := &Service{Limiter: brokenLimiter{}, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: func() time.Time { return start }}
	ctx := context.Background()
	for i := range 10 {
		if err := s.limitSecondFactor(ctx, rulesMFASignIn, "user"); err != nil {
			t.Fatalf("attempt %d: %v", i+1, err)
		}
	}
	if err := s.limitSecondFactor(ctx, rulesMFASignIn, "user"); err == nil {
		t.Fatal("the 11th code was accepted while Redis is down")
	}
}
