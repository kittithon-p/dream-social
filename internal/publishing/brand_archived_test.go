package publishing

import (
	"testing"

	"github.com/kittithon-p/dream-social/internal/social"
)

// A job that comes due for an archived brand waits; nothing goes out and nothing fails.
func TestAJobOfAnArchivedBrandWaits(t *testing.T) {
	e := newEnv(t, Options{})
	acct := e.account(social.Mock, "validate_only")
	p := e.f.Post(t, e.spec(acct))
	e.publishNow(p)
	e.f.Exec(t, "UPDATE brands SET status = 'archived' WHERE id = $1", e.brand.ID)
	e.process(p.Targets[0].ID)
	got := e.expectTarget(p.Targets[0].ID, StatusPaused)
	if got.StatusReasonCode == nil || *got.StatusReasonCode != msgBrandInactive {
		t.Fatalf("%v", got.StatusReasonCode)
	}
}
