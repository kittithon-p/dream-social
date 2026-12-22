package publishing

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/kittithon-p/dream-social/internal/store"
)

// A post with strict expiry (a "7 days left" reminder) must never go out late, even when the brand publishes expired content.
func TestStrictExpiryHoldsWhateverTheBrandRuleSays(t *testing.T) {
	e := newEnv(t, Options{})
	if _, err := e.q.UpsertPostingRule(e.ctx, store.UpsertPostingRuleParams{WorkspaceID: e.f.WorkspaceID, BrandID: e.brand.ID, Timezone: "Asia/Bangkok",
		ReelsMinLeadMinutes: 45, DuplicateWindowDays: 30, BlockExpiredContent: false, Blackouts: json.RawMessage("[]"), Holidays: []pgtype.Date{}}); err != nil {
		t.Fatal(err)
	}
	acct := e.account("mock", "")
	future := time.Now().Add(time.Hour)
	spec := e.spec(acct)
	spec.ExpiresAt = &future
	ordinary, reminder := e.f.Post(t, spec), e.f.Post(t, spec)
	e.f.Exec(t, "UPDATE posts SET strict_expiry = true WHERE id = $1", reminder.Post.ID)
	e.publishNow(ordinary)
	e.publishNow(reminder)
	// Both expire while they wait in the queue.
	e.f.Exec(t, "UPDATE posts SET expires_at = now() - interval '1 hour' WHERE id IN ($1, $2)", ordinary.Post.ID, reminder.Post.ID)
	e.process(ordinary.Targets[0].ID)
	e.process(reminder.Targets[0].ID)
	e.expectTarget(ordinary.Targets[0].ID, StatusPublished)
	e.expectTarget(reminder.Targets[0].ID, StatusExpired)
	if n := e.mock.PublishCalls(ProviderKey(reminder.Targets[0].ID)); n != 0 {
		t.Fatalf("expired reminder was sent %d times", n)
	}
}
