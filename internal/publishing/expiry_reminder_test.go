package publishing

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/kittithon-p/dream-social/internal/store"
)

// A reminder post ("7 days left") must never go out late, even when the brand publishes expired content.
func TestExpiryOfReminderPostsHoldsWhateverTheBrandRuleSays(t *testing.T) {
	e := newEnv(t, Options{})
	if _, err := e.q.UpsertPostingRule(e.ctx, store.UpsertPostingRuleParams{WorkspaceID: e.f.WorkspaceID, BrandID: e.brand.ID, Timezone: "Asia/Bangkok",
		ReelsMinLeadMinutes: 45, DuplicateWindowDays: 30, BlockExpiredContent: false, Blackouts: json.RawMessage("[]"), Holidays: []pgtype.Date{}}); err != nil {
		t.Fatal(err)
	}
	acct := e.account("mock", "")
	past := time.Now().Add(-time.Hour)
	spec := e.spec(acct)
	spec.ExpiresAt = &past
	ordinary, reminder := e.f.Post(t, spec), e.f.Post(t, spec)
	var program string
	if err := e.f.Pool.QueryRow(e.ctx, `INSERT INTO tcas_programs (workspace_id, brand_id, university, tcas_year, tcas_round, announcement_url)
		VALUES ($1, $2, 'University', 2570, '1', 'https://example.com/a') RETURNING id`, e.f.WorkspaceID, e.brand.ID).Scan(&program); err != nil {
		t.Fatal(err)
	}
	e.f.Exec(t, `INSERT INTO tcas_reminders (workspace_id, brand_id, tcas_program_id, offset_kind, social_account_id, dedupe_key, deadline_revision, status, post_id)
		VALUES ($1, $2, $3, 'before_close_7d', $4, 'test-reminder', 1, 'planned', $5)`, e.f.WorkspaceID, e.brand.ID, program, acct.ID, reminder.Post.ID)
	e.publishNow(ordinary)
	e.publishNow(reminder)
	e.process(ordinary.Targets[0].ID)
	e.process(reminder.Targets[0].ID)
	e.expectTarget(ordinary.Targets[0].ID, StatusPublished)
	e.expectTarget(reminder.Targets[0].ID, StatusExpired)
	if n := e.mock.PublishCalls(ProviderKey(reminder.Targets[0].ID)); n != 0 {
		t.Fatalf("expired reminder was sent %d times", n)
	}
}
