package posts_test

import (
	"context"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
)

// An emergency stop is reported at once, a long pause once.
func TestQueueAlerts(t *testing.T) {
	var n *notify.Notifier
	e := apitest.New(t, func(env *apitest.Env, m apitest.Mounts) {
		engine := &fakeEngine{}
		n = notify.New(env.Pool, env.Keys, "http://app.test", false)
		ps := posts.New(env.Pool, approval.New(env.Pool, n, engine), engine, nil)
		ps.Notifier = n
		ps.Routes(m.WS)
	})
	o := e.NewOwner("owner@example.com", nil)
	count := func(code string) (c int) {
		if err := e.Pool.QueryRow(context.Background(), "SELECT count(*) FROM notifications WHERE data->>'code' = $1", code).Scan(&c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	o.C.Do("POST", apitest.WS(o.WS, "/queue/pause"), map[string]any{"brand_id": o.BrandA, "reason": "holiday"}).Expect(201)
	o.C.Do("POST", apitest.WS(o.WS, "/queue/pause"), map[string]any{"emergency": true, "reason": "wrong price"}).Expect(201)
	if count("emergency_stop") != 1 {
		t.Fatal("stop not reported")
	}
	alerts := func(at time.Time) {
		for range 2 {
			if err := n.LongPauses(context.Background(), 24*time.Hour, at); err != nil {
				t.Fatal(err)
			}
		}
	}
	alerts(time.Now())
	if count("queue_paused_long") != 0 {
		t.Fatal("too early")
	}
	alerts(time.Now().Add(25 * time.Hour))
	if got := count("queue_paused_long"); got != 2 {
		t.Fatal("once per pause, got", got)
	}
}
