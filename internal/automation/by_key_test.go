package automation_test

import (
	"context"
	"testing"

	"github.com/kittithon-p/dream-social/internal/automation"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
)

// Where the brand waits for a person for what an ordinary API key sends, a rule such a key wrote or last changed asks for
// one too, and no key releases its posts. The rules of people and the brands that approve at once go on as before.
func TestARuleOfAnOrdinaryKeyWaitsForAPerson(t *testing.T) {
	const person, key = "a person", "a key"
	for name, tc := range map[string]struct {
		creates, updates, brand string
		wait                    bool
	}{
		"written by a key":                      {creates: key, brand: "wait", wait: true},
		"written by a person, changed by a key": {creates: person, updates: key, brand: "wait", wait: true},
		"written by a person":                   {creates: person, brand: "wait"},
		"written by a key, taken over":          {creates: key, updates: person, brand: "wait"},
		"written by a key, brand approves":      {creates: key, brand: "approve"},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t, map[string]any{"mode": "automatic", "via_api_key": tc.brand})
			scopes := []string{"automation.read", "automation.manage", "posts.read", "posts.draft", "posts.schedule", "posts.approve"}
			clients := map[string]*apitest.Client{person: f.o.C, key: f.env.AsKey(f.o.WS, f.o.UserID, scopes, false)}
			body := map[string]any{"brand_id": f.o.BrandA, "name": "r", "trigger_type": "article_published", "actions": []any{draft, request, schedule}}
			rule := apitest.Data[automation.DTO](clients[tc.creates].Do("POST", apitest.WS(f.o.WS, "/automations"), body).Expect(201))
			if tc.updates != "" {
				clients[tc.updates].Do("PUT", apitest.WS(f.o.WS, "/automations/"+rule.ID.String()), body).Expect(200)
			}
			if err := f.svc.OnArticle(context.Background(), f.article("news")); err != nil {
				t.Fatal(err)
			}
			post := f.scalar("SELECT id FROM posts")
			if !tc.wait {
				if got := f.scalar("SELECT status FROM posts"); got != "SCHEDULED" {
					t.Fatalf("post = %s", got)
				}
				return
			}
			if got := f.scalar("SELECT status FROM posts"); got != "PENDING_REVIEW" {
				t.Fatalf("post = %s", got)
			}
			approve := apitest.WS(f.o.WS, "/posts/"+post+"/approve")
			clients[key].Do("POST", approve, nil).ExpectErr(403, "person_approval_required")
			// Also where AI may approve its own work, and after a person rewrote the rule.
			f.exec("UPDATE approval_requests SET policy_snapshot = policy_snapshot || '{\"allow_ai_self_approval\": true}'")
			f.o.C.Do("PUT", apitest.WS(f.o.WS, "/automations/"+rule.ID.String()), body).Expect(200)
			f.env.AsKey(f.o.WS, f.o.UserID, scopes, true).Do("POST", approve, nil).ExpectErr(403, "person_approval_required")
			f.o.C.Do("POST", approve, nil).Expect(200)
			if err := f.svc.Tick(context.Background()); err != nil {
				t.Fatal(err)
			}
			if got := f.scalar("SELECT status FROM posts"); got != "SCHEDULED" {
				t.Fatalf("once a person approved: %s", got)
			}
		})
	}
}

// A key's rule that rewrites the post of a person's rule has a hand in that post: its text is what a key sends.
func TestTheRuleOfAKeyThatRewritesAPostMakesItWaitForAPerson(t *testing.T) {
	f := setup(t, map[string]any{"mode": "automatic", "via_api_key": "wait"})
	scopes := []string{"automation.read", "automation.manage", "posts.read", "posts.draft", "posts.schedule", "posts.approve"}
	key := f.env.AsKey(f.o.WS, f.o.UserID, scopes, false)
	f.rule("article_published", nil, draft, request, schedule)
	key.Do("POST", apitest.WS(f.o.WS, "/automations"), map[string]any{"brand_id": f.o.BrandA, "name": "r", "trigger_type": "article_updated",
		"actions": []any{map[string]any{"type": "update_post", "template": "ใหม่ {{title}}"}}}).Expect(201)
	ev := f.article("news")
	if err := f.svc.OnArticle(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	if got := f.scalar("SELECT status FROM posts"); got != "SCHEDULED" {
		t.Fatalf("the post of the person's rule = %s", got)
	}
	ev.Event, ev.Revision = "updated", ev.Revision+1
	if err := f.svc.OnArticle(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	for f.drain(automation.TopicUpdate) {
	}
	if got := f.scalar("SELECT status FROM posts"); got != "PENDING_REVIEW" {
		t.Fatalf("rewritten post = %s", got)
	}
	// Also where AI may approve its own work.
	f.exec("UPDATE approval_requests SET policy_snapshot = policy_snapshot || '{\"allow_ai_self_approval\": true}'")
	approve := apitest.WS(f.o.WS, "/posts/"+f.scalar("SELECT id FROM posts")+"/approve")
	f.env.AsKey(f.o.WS, f.o.UserID, scopes, true).Do("POST", approve, nil).ExpectErr(403, "person_approval_required")
	f.o.C.Do("POST", approve, nil).Expect(200)
}

// Migration 00051 reads from the audit log which rules a key has a hand in, and from their runs which posts they made.
func TestTheMigrationSaysWhichRulesAKeyHasAHandIn(t *testing.T) {
	f := setup(t, map[string]any{"mode": "manual", "levels": 1})
	scopes := []string{"automation.read", "automation.manage", "posts.read", "posts.draft"}
	key := f.env.AsKey(f.o.WS, f.o.UserID, scopes, false)
	for name, c := range map[string]*apitest.Client{"of a key": key, "of a person": f.o.C} {
		c.Do("POST", apitest.WS(f.o.WS, "/automations"), map[string]any{"brand_id": f.o.BrandA, "name": name, "trigger_type": "article_published", "actions": []any{draft}}).Expect(201)
	}
	if err := f.svc.OnArticle(context.Background(), f.article("news")); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for {
		v, err := db.MigrateDown(ctx, f.env.Pool)
		if err != nil {
			t.Fatal(err)
		}
		if v < 51 {
			break
		}
	}
	if _, err := db.MigrateUp(ctx, f.env.Pool); err != nil {
		t.Fatal(err)
	}
	if got := f.scalar("SELECT string_agg(name, ',') FROM automations WHERE by_api_key"); got != "of a key" {
		t.Errorf("rules of a key = %q", got)
	}
	if got := f.scalar(`SELECT string_agg(a.name, ',') FROM posts p JOIN automation_runs r ON r.output->>'post_id' = p.id::text
		JOIN automations a ON a.id = r.automation_id WHERE p.by_key_rule`); got != "of a key" {
		t.Errorf("posts of rules of a key = %q", got)
	}
}
