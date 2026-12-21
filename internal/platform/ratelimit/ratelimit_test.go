package ratelimit

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func exercise(t *testing.T, l Limiter) {
	t.Helper()
	ctx := context.Background()
	rule := Rule{Name: "login", Max: 3, Window: time.Minute}
	for i := 0; i < 3; i++ {
		if r, err := l.Allow(ctx, rule, "ip1"); err != nil || !r.Allowed {
			t.Fatalf("attempt %d blocked: %+v %v", i, r, err)
		}
	}
	r, _ := l.Allow(ctx, rule, "ip1")
	if r.Allowed || r.RetryAfter <= 0 {
		t.Fatalf("4th attempt allowed: %+v", r)
	}
	if r, _ := l.Allow(ctx, rule, "ip2"); !r.Allowed {
		t.Fatal("other key must have its own budget")
	}
	_ = l.Reset(ctx, rule, "ip1")
	if r, _ := l.Allow(ctx, rule, "ip1"); !r.Allowed {
		t.Fatal("reset did not clear the window")
	}
}

func TestMemoryLimiter(t *testing.T) { exercise(t, NewMemory()) }

func TestRedisLimiter(t *testing.T) {
	mr := miniredis.RunT(t)
	exercise(t, NewRedis(redis.NewClient(&redis.Options{Addr: mr.Addr()})))
}
