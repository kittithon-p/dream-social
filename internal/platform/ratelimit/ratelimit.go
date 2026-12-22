// Package ratelimit implements fixed-window counters backed by Redis (production) or memory (tests).
package ratelimit

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// Rule is a limit of Max events per Window for one bucket name.
type Rule struct {
	Name   string
	Max    int
	Window time.Duration
}

// Result describes the outcome of one Allow call.
type Result struct {
	Allowed    bool
	Remaining  int
	RetryAfter time.Duration
	Reset      time.Duration // until the window starts again
}

// Limiter counts events per (rule, key).
type Limiter interface {
	Allow(ctx context.Context, rule Rule, key string) (Result, error)
	Reset(ctx context.Context, rule Rule, key string) error
}

// Redis is a fixed-window limiter using INCR + PEXPIRE in one pipeline.
type Redis struct{ client redis.UniversalClient }

// NewRedis returns a Redis-backed limiter.
func NewRedis(c redis.UniversalClient) *Redis { return &Redis{client: c} }

func windowKey(rule Rule, key string, now time.Time) (string, time.Duration) {
	win := now.UnixMilli() / rule.Window.Milliseconds()
	end := time.UnixMilli((win + 1) * rule.Window.Milliseconds())
	return "rl:" + rule.Name + ":" + key + ":" + strconv.FormatInt(win, 10), end.Sub(now)
}

// Allow increments the counter and reports whether the event is within the limit.
func (l *Redis) Allow(ctx context.Context, rule Rule, key string) (Result, error) {
	k, ttl := windowKey(rule, key, time.Now())
	pipe := l.client.TxPipeline()
	incr := pipe.Incr(ctx, k)
	pipe.PExpire(ctx, k, ttl+time.Second)
	if _, err := pipe.Exec(ctx); err != nil {
		return Result{Allowed: true}, err
	}
	return result(rule, int(incr.Val()), ttl), nil
}

// Reset clears the current window (e.g. after a successful login).
func (l *Redis) Reset(ctx context.Context, rule Rule, key string) error {
	k, _ := windowKey(rule, key, time.Now())
	return l.client.Del(ctx, k).Err()
}

func result(rule Rule, n int, ttl time.Duration) Result {
	if n > rule.Max {
		return Result{Allowed: false, Remaining: 0, RetryAfter: ttl, Reset: ttl}
	}
	return Result{Allowed: true, Remaining: rule.Max - n, Reset: ttl}
}

// Memory is an in-process limiter for tests and single-process development.
type Memory struct {
	mu     sync.Mutex
	counts map[string]counter
	prune  int // size at which ended windows are dropped
	now    func() time.Time
}

type counter struct {
	n   int
	end time.Time
}

const pruneAt = 4096

// NewMemory returns an empty in-memory limiter.
func NewMemory() *Memory { return NewMemoryAt(time.Now) }

// NewMemoryAt is NewMemory with its own clock, so a slow test cannot cross a window boundary.
func NewMemoryAt(now func() time.Time) *Memory {
	return &Memory{counts: map[string]counter{}, prune: pruneAt, now: now}
}

// Allow implements Limiter.
func (m *Memory) Allow(_ context.Context, rule Rule, key string) (Result, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	k, ttl := windowKey(rule, key, now)
	if len(m.counts) >= m.prune {
		for old, c := range m.counts {
			if !c.end.After(now) {
				delete(m.counts, old)
			}
		}
		m.prune = max(pruneAt, 2*len(m.counts))
	}
	c := m.counts[k]
	c.n, c.end = c.n+1, now.Add(ttl)
	m.counts[k] = c
	return result(rule, c.n, ttl), nil
}

// Reset implements Limiter.
func (m *Memory) Reset(_ context.Context, rule Rule, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k, _ := windowKey(rule, key, m.now())
	delete(m.counts, k)
	return nil
}
