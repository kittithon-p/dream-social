package automation_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/posts/apitest"
)

// The sweep takes 200 publications at a time. The ones it has already run must not stay in front of the others.
func TestMorePublicationsThanOneSweepAllRunTheRule(t *testing.T) {
	f := setup(t, nil)
	a := f.rule("post_published", map[string]any{"max_runs_per_hour": 1000}, map[string]any{"type": "send_notification", "message": "เผยแพร่แล้ว"})
	post := f.o.C.Do("POST", apitest.WS(f.o.WS, "/posts"), map[string]any{"brand_id": f.o.BrandA, "title": "t", "caption": "c",
		"targets": []any{map[string]any{"social_account_id": f.acct}}}).Expect(201)
	type created struct {
		Post struct {
			ID uuid.UUID `json:"id"`
		} `json:"post"`
	}
	id := apitest.Data[created](post).Post.ID
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := f.env.Pool.Exec(context.Background(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	// 201 accounts with the same post on each, all published.
	exec(`INSERT INTO social_accounts SELECT (jsonb_populate_record(a, jsonb_build_object('id', uuidv7(), 'external_account_id', 'copy-' || i))).*
		FROM social_accounts a, generate_series(1, 200) i WHERE a.id = $1`, f.acct)
	exec(`INSERT INTO post_targets (workspace_id, brand_id, post_id, post_version_id, social_account_id, provider)
		SELECT t.workspace_id, t.brand_id, t.post_id, t.post_version_id, a.id, t.provider FROM post_targets t, social_accounts a
		WHERE t.post_id = $1 AND a.id <> t.social_account_id`, id)
	exec(`UPDATE post_targets SET status = 'PUBLISHED', external_url = 'https://example.com/p', published_at = now() WHERE post_id = $1`, id)
	for range 2 {
		if err := f.svc.Tick(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.scalar("SELECT count(*) FROM automation_runs WHERE automation_id = $1", a.ID); got != "201" {
		t.Fatalf("runs = %s, want one for each of the 201 publications", got)
	}
}
