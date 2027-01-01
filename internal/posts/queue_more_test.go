package posts_test

import (
	"strings"
	"testing"
	"time"
)

// The queue cuts its list at the limit. It has to say so, or the number of rows reads as the number of scheduled posts.
func TestQueueSaysThatItWasCut(t *testing.T) {
	pe := newPostEnv(t)
	o := pe.NewOwner("owner@example.com", nil)
	targets := []map[string]any{{"social_account_id": pe.account(o.WS, o.BrandA, "mock", "One")}, {"social_account_id": pe.account(o.WS, o.BrandA, "mock", "Two")}}
	post := pe.create(o.C, o.WS, map[string]any{"brand_id": o.BrandA, "caption": "Hello", "targets": targets})
	o.C.Do("POST", postPath(o.WS, post.Post.ID, "/schedule"), map[string]any{"mode": "at", "at": time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339), "version_id": post.Version.ID}).Expect(200)
	for limit, more := range map[string]string{"1": `"has_more":true`, "2": `"has_more":false`} {
		res := o.C.Do("GET", "/api/v1/workspaces/"+o.WS.String()+"/queue?limit="+limit, nil).Expect(200)
		if !strings.Contains(string(res.Body), more) || strings.Count(string(res.Body), `"target_id"`) != int(limit[0]-'0') {
			t.Errorf("two destinations are scheduled, limit %s, want %s rows and %s: %s", limit, limit, more, res.Body)
		}
	}
}
