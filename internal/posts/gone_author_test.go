package posts_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Somebody who wrote or sent a post can be gone by the time it is decided. The decision must not fail because of that, and
// nothing may be written to a person who is no longer here.
func TestADecisionDoesNotFailWhenTheAuthorIsGone(t *testing.T) {
	gone := map[string]string{
		"left the workspace": "DELETE FROM workspace_members WHERE user_id = $1",
		"suspended":          "UPDATE workspace_members SET status = 'suspended' WHERE user_id = $1",
		"account disabled":   "UPDATE users SET status = 'disabled' WHERE id = $1",
		"lost the brand":     "UPDATE workspace_members SET all_brands = false WHERE user_id = $1",
	}
	for name, leave := range gone {
		for _, who := range []string{"submitter", "creator"} {
			t.Run(who+" "+name, func(t *testing.T) {
				pe := newPostEnv(t)
				o := pe.NewOwner("owner@example.com", nil)
				acct := pe.account(o.WS, o.BrandA, "mock", "Mock")
				author := pe.User("author@example.com", "Author")
				pe.Member(o.WS, author, apitest.RoleEditor, nil)
				draft := func() string {
					cr := pe.create(pe.As(author), o.WS, map[string]any{"brand_id": o.BrandA, "caption": "ข้อความ", "targets": []map[string]any{{"social_account_id": acct}}})
					p := postPath(o.WS, cr.Post.ID, "")
					if who == "submitter" {
						pe.As(author).Do("POST", p+"/submit", nil).Expect(200)
					} else {
						o.C.Do("POST", p+"/submit", nil).Expect(200)
					}
					return p
				}
				approve, reject, changes := draft(), draft(), draft()
				if _, err := pe.Pool.Exec(context.Background(), leave, author); err != nil {
					t.Fatal(err)
				}
				o.C.Do("POST", approve+"/approve", nil).Expect(200)
				o.C.Do("POST", reject+"/reject", map[string]any{"comment": "ยังไม่พร้อม"}).Expect(200)
				o.C.Do("POST", changes+"/request-changes", map[string]any{"comment": "แก้คำ"}).Expect(200)
				o.C.Do("POST", approve+"/revoke", map[string]any{"comment": "เปลี่ยนใจ"}).Expect(200)
				if n := pe.scan("SELECT count(*) FROM notifications WHERE user_id = $1 AND type = 'approval_decided'", author); n != 0 {
					t.Fatalf("notices to somebody who is gone = %d", n)
				}
			})
		}
	}
}

// The failure notice of a publish goes to everybody who can act on it, even when the author of the post has left.
func TestAPublishNoticeReachesTheTeamWhenTheAuthorIsGone(t *testing.T) {
	pe := newPostEnv(t)
	o := pe.NewOwner("owner@example.com", nil)
	acct := pe.account(o.WS, o.BrandA, "mock", "Mock")
	author := pe.User("author@example.com", "Author")
	pe.Member(o.WS, author, apitest.RoleEditor, nil)
	cr := pe.create(pe.As(author), o.WS, map[string]any{"brand_id": o.BrandA, "caption": "ข้อความ", "targets": []map[string]any{{"social_account_id": acct}}})
	ctx := context.Background()
	if _, err := pe.Pool.Exec(ctx, "DELETE FROM workspace_members WHERE user_id = $1", author); err != nil {
		t.Fatal(err)
	}
	outsider := pe.NewOwner("other@example.com", nil)
	n := notify.New(pe.Pool, pe.Keys, "http://app.test", true)
	if err := n.PublishResult(ctx, store.New(pe.Pool), o.WS, o.BrandA, cr.Post.ID, uuid.New(), "FAILED", "x", "", nil); err != nil {
		t.Fatal(err)
	}
	if err := n.PublishResult(ctx, store.New(pe.Pool), o.WS, o.BrandA, cr.Post.ID, uuid.New(), "PUBLISHED", "", "", nil); err != nil {
		t.Fatal(err)
	}
	if got := pe.scan("SELECT count(*) FROM notifications WHERE user_id = $1 AND data->>'code' = 'post_failed'", o.UserID); got != 1 {
		t.Fatalf("notices to the owner = %d", got)
	}
	sent, err := n.Send(ctx, store.New(pe.Pool), notify.Message{WorkspaceID: o.WS, Type: "system", Title: "t"}, []uuid.UUID{author, outsider.UserID, uuid.New(), o.UserID})
	if err != nil || sent != 1 {
		t.Fatalf("sent = %d, %v", sent, err)
	}
}
