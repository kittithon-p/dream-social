package mcpserver_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/posts/apitest"
)

// Instagram chosen directly and through Buffer is one network: one paid call writes the text for both.
func TestGenerateOnceForInstagramAndInstagramThroughBuffer(t *testing.T) {
	f := newMCP(t)
	f.owner.C.Do(http.MethodPost, apitest.WS(f.owner.WS, "/ai/providers"), map[string]any{"provider": "openai", "name": "stub", "api_key": "test-key",
		"default_model": "m", "is_default": true, "models": []any{map[string]any{"name": "m", "input_usd_per_mtok": 1.0, "output_usd_per_mtok": 2.0}}}).
		Expect(http.StatusCreated)
	f.exec("UPDATE brands SET ai_settings = jsonb_set(ai_settings, '{monthly_budget_usd}', '1') WHERE id = $1", f.owner.BrandA)
	var ids []any
	for _, provider := range []string{"instagram", "buffer_ig"} {
		id := uuid.New()
		f.exec(`INSERT INTO social_accounts (id, workspace_id, brand_id, provider, external_account_id, display_name)
			SELECT $3, workspace_id, id, $2, $2 || '-1', $2 FROM brands WHERE id = $1`, f.owner.BrandA, provider, id)
		ids = append(ids, id)
	}
	token, _ := f.token(allScopes, nil)
	s := f.connect(token, "")
	args := map[string]any{"brand_id": f.owner.BrandA, "social_account_ids": ids, "text": "We open at nine."}
	dry := s.ok("generate_social_posts", with(args, "dry_run", true))
	s.ok("generate_social_posts", with(args, "idempotency_key", key(), "confirmation_token", dry.Meta.ConfirmationToken))
	if n := f.ai.calls.Load(); n != 1 {
		t.Fatalf("%d paid calls for one network", n)
	}
	if got := f.scalar("SELECT count(*) FROM post_targets WHERE caption_override LIKE '%Come and see us%'"); got != "2" {
		t.Fatalf("targets with the text = %s", got)
	}
}
