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

// A report that cannot be written never undoes the stop, and repeated stops are reported once.
func TestEmergencyStopSurvivesAFailingAlert(t *testing.T) {
	e := apitest.New(t, func(env *apitest.Env, m apitest.Mounts) {
		engine := &fakeEngine{}
		n := notify.New(env.Pool, env.Keys, "http://app.test", false)
		ps := posts.New(env.Pool, approval.New(env.Pool, n, engine), engine, nil)
		ps.Notifier = n
		ps.Routes(m.WS)
	})
	o := e.NewOwner("owner@example.com", nil)
	exec := func(sql string) {
		if _, err := e.Pool.Exec(context.Background(), sql); err != nil {
			t.Fatal(err)
		}
	}
	count := func(sql string) (c int) {
		if err := e.Pool.QueryRow(context.Background(), sql).Scan(&c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	stop := func() {
		o.C.Do("POST", apitest.WS(o.WS, "/queue/pause"), map[string]any{"emergency": true, "reason": "x"}).Expect(201)
	}
	exec(`CREATE FUNCTION refuse() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN RAISE EXCEPTION $$down$$; END'`)
	exec("CREATE TRIGGER refuse BEFORE INSERT ON notifications FOR EACH ROW EXECUTE FUNCTION refuse()")
	stop()
	if count("SELECT count(*) FROM queue_pauses WHERE is_emergency AND resumed_at IS NULL") != 1 {
		t.Fatal("the stop was undone")
	}
	exec("DROP TRIGGER refuse ON notifications")
	exec("UPDATE queue_pauses SET resumed_at = now(), paused_at = now() - interval '1 hour'")
	stop()
	stop()
	if got := count("SELECT count(*) FROM notifications WHERE data->>'code' = 'emergency_stop'"); got != 1 {
		t.Fatal("reports", got)
	}
}

// A stop of one account does not silence a later stop of the whole brand.
func TestAccountStopDoesNotHideABrandStop(t *testing.T) {
	e := apitest.New(t, func(env *apitest.Env, m apitest.Mounts) {
		engine := &fakeEngine{}
		n := notify.New(env.Pool, env.Keys, "http://app.test", false)
		ps := posts.New(env.Pool, approval.New(env.Pool, n, engine), engine, nil)
		ps.Notifier = n
		ps.Routes(m.WS)
	})
	o := e.NewOwner("owner@example.com", nil)
	var account string
	if err := e.Pool.QueryRow(context.Background(), "INSERT INTO social_accounts (workspace_id, brand_id, provider, external_account_id, display_name) VALUES ($1, $2, 'mock', 'x', 'x') RETURNING id::text", o.WS, o.BrandA).Scan(&account); err != nil {
		t.Fatal(err)
	}
	for _, extra := range []map[string]any{{"social_account_id": account}, {}} {
		body := map[string]any{"emergency": true, "reason": "x", "brand_id": o.BrandA}
		for k, v := range extra {
			body[k] = v
		}
		o.C.Do("POST", apitest.WS(o.WS, "/queue/pause"), body).Expect(201)
	}
	var got int
	if err := e.Pool.QueryRow(context.Background(), "SELECT count(*) FROM notifications WHERE data->>'code' = 'emergency_stop'").Scan(&got); err != nil || got != 2 {
		t.Fatal("reports", got, err)
	}
}
