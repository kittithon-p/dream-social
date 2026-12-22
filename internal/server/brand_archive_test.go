package server_test

import (
	"context"
	"testing"
	"time"
)

// An archived brand takes no new work, and what was scheduled is held instead of going out, until it is active again.
func TestArchivedBrandHoldsItsPostsAndRefusesNewOnes(t *testing.T) {
	e := newPublishingEnv(t)
	_, ws := e.createUser("owner@example.com", "Owner", "WS")
	c := e.login("owner@example.com", testPassword)
	brand := data[map[string]any](t, c.do("POST", wsPath(ws, "/brands"), map[string]any{"name": "Example", "timezone": "UTC", "approval_policy": map[string]any{"mode": "automatic"}}).expect(t, 201))["id"].(string)
	account := data[map[string]any](t, c.do("POST", wsPath(ws, "/social-accounts/mock"), map[string]any{"brand_id": brand, "display_name": "Mock"}).expect(t, 201))["id"].(string)
	body := func() map[string]any {
		return map[string]any{"brand_id": brand, "caption": "hello", "targets": []map[string]any{{"social_account_id": account}}}
	}
	post := data[map[string]any](t, c.do("POST", wsPath(ws, "/posts"), body()).expect(t, 201))["post"].(map[string]any)["id"].(string)
	draft := data[map[string]any](t, c.do("POST", wsPath(ws, "/posts"), body()).expect(t, 201))["post"].(map[string]any)["id"].(string)
	c.do("POST", wsPath(ws, "/posts/"+post+"/submit"), nil).expect(t, 200)
	c.do("POST", wsPath(ws, "/posts/"+post+"/schedule"), map[string]any{"mode": "at", "at": time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)}).expect(t, 200)
	status := func() string {
		var s string
		if err := e.pool.QueryRow(context.Background(), "SELECT status || ' ' || COALESCE(status_reason_code, '') FROM post_targets WHERE post_id = $1", post).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	c.do("PATCH", wsPath(ws, "/brands/"+brand), map[string]any{"status": "archived"}).expect(t, 200)
	if got := status(); got != "PAUSED brand_inactive" {
		t.Fatal(got)
	}
	var notices int
	if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM notifications WHERE data->>'code' = 'brand_archived'").Scan(&notices); err != nil || notices != 1 {
		t.Fatal("notices", notices, err)
	}
	c.do("POST", wsPath(ws, "/posts"), body()).expectErr(t, 409, "brand_inactive")
	c.do("POST", wsPath(ws, "/posts/"+draft+"/submit"), nil).expectErr(t, 409, "brand_inactive")
	c.do("POST", wsPath(ws, "/posts/"+draft+"/duplicate"), nil).expectErr(t, 409, "brand_inactive")
	c.do("POST", wsPath(ws, "/posts/"+post+"/schedule"), map[string]any{"mode": "next_slot"}).expectErr(t, 409, "brand_inactive")
	c.do("POST", wsPath(ws, "/posts/"+post+"/publish-now"), nil).expectErr(t, 409, "brand_inactive")

	var pause string
	if err := e.pool.QueryRow(context.Background(), "SELECT id FROM queue_pauses WHERE reason = 'brand_archived'").Scan(&pause); err != nil {
		t.Fatal(err)
	}
	c.do("POST", wsPath(ws, "/queue/resume"), map[string]any{"pause_id": pause}).expectErr(t, 409, "brand_inactive")
	c.do("PATCH", wsPath(ws, "/brands/"+brand), map[string]any{"status": "active"}).expect(t, 200)
	if got := status(); got != "SCHEDULED " {
		t.Fatal(got)
	}
}
