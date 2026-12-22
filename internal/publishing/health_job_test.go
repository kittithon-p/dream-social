package publishing

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/social"
)

// checked answers ValidateAccount with what the test says.
type checked struct {
	social.Provider
	err   *error
	calls *int
}

func (c checked) Key() string { return social.Mastodon }
func (c checked) ValidateAccount(context.Context, social.Credential, social.Account) (social.AccountInfo, error) {
	*c.calls++
	return social.AccountInfo{}, *c.err
}

func TestAccountHealthCheck(t *testing.T) {
	var answer error
	calls := 0
	e := newEnv(t, Options{}, checked{err: &answer, calls: &calls})
	acct := e.account(social.Mastodon, "validate_only")
	paid := e.account(social.X, "validate_only")
	for _, a := range []uuid.UUID{acct.ID, paid.ID} {
		if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, a, "oauth2", social.Credential{AccessToken: "t"}); err != nil {
			t.Fatal(err)
		}
	}
	run := func() {
		t.Helper()
		if err := e.eng.CheckAccounts(e.ctx); err != nil {
			t.Fatal(err)
		}
	}
	due := func() {
		e.f.Exec(t, "UPDATE social_accounts SET next_health_check_at = $1", e.eng.now().Add(-time.Minute))
	}
	status := func(id uuid.UUID) string {
		a, err := e.q.GetSocialAccountByID(e.ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return a.Status
	}
	count := func(query string) (n int) {
		if err := e.f.Pool.QueryRow(e.ctx, query).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// A new account is not checked at once: it gets a time within the next day.
	run()
	if calls != 0 || count("SELECT count(*) FROM social_accounts WHERE next_health_check_at IS NOT NULL") != 2 {
		t.Fatalf("planned: %d calls", calls)
	}

	due()
	run()
	run() // checked once a day, also when the job runs again (or after a restart)
	if calls != 1 || status(acct.ID) != "active" {
		t.Fatalf("calls %d, %s", calls, status(acct.ID))
	}

	// A platform that did not answer is not a broken account.
	answer = &social.Error{Kind: social.Retryable, Code: "http_503"}
	due()
	run()
	if status(acct.ID) != "active" || count("SELECT count(*) FROM queue_pauses") != 0 {
		t.Fatal("a temporary failure flagged the account")
	}

	p := e.f.Post(t, e.spec(acct))
	e.publishNow(p) // queued, not yet sent

	// One refusal, then fine: nothing happens.
	answer = &social.Error{Kind: social.AuthExpired, Code: "token_invalid"}
	due()
	run()
	answer = nil
	due()
	run()
	if status(acct.ID) != "active" || count("SELECT count(*) FROM queue_pauses") != 0 || count("SELECT count(*) FROM notifications") != 0 {
		t.Fatal("one refusal flagged the account")
	}

	// The permission is gone: flagged after the second refusal in a row, held, and told once.
	answer = &social.Error{Kind: social.Permanent, Code: "missing_permission"}
	due()
	run()
	if status(acct.ID) != "active" {
		t.Fatal("flagged by the first refusal")
	}
	due()
	run()
	if status(acct.ID) != "error" {
		t.Fatal(status(acct.ID))
	}
	open := "SELECT count(*) FROM queue_pauses WHERE paused_by_type = 'system' AND reason = 'account_health' AND resumed_at IS NULL AND resume_at IS NULL"
	if count(open) != 1 || count("SELECT count(*) FROM audit_logs WHERE action = 'social_account.health'") != 1 {
		t.Fatalf("pauses %d", count(open))
	}

	// New posts cannot be queued, and the one already queued waits instead of failing.
	// (publishNow refuses a paused account: see the rule "account_paused".)
	e.process(p.Targets[0].ID)
	held := e.expectTarget(p.Targets[0].ID, StatusPaused)
	if held.StatusReasonCode == nil || *held.StatusReasonCode != "account_unhealthy" {
		t.Fatalf("reason %v", held.StatusReasonCode)
	}

	// It works again: the pause is lifted for the pause job to reschedule.
	answer = nil
	due()
	run()
	if status(acct.ID) != "active" || count(open) != 0 {
		t.Fatalf("%s, %d pauses open", status(acct.ID), count(open))
	}
	if _, err := e.eng.ResumeExpiredPauses(e.ctx); err != nil {
		t.Fatal(err)
	}
	if count("SELECT count(*) FROM queue_pauses WHERE resumed_at IS NULL") != 0 {
		t.Fatal("still paused")
	}
	if status(paid.ID) != "active" || count("SELECT count(*) FROM social_accounts WHERE provider = 'x' AND last_validated_at IS NOT NULL") != 0 {
		t.Fatal("a paid platform was checked")
	}
}

func TestAPlatformThatRefusesEveryoneFlagsNobody(t *testing.T) {
	var answer error = &social.Error{Kind: social.Permanent, Code: "http_403"}
	calls := 0
	e := newEnv(t, Options{}, checked{err: &answer, calls: &calls})
	for range 5 {
		a := e.account(social.Mastodon, "validate_only")
		if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, a.ID, "oauth2", social.Credential{AccessToken: "t"}); err != nil {
			t.Fatal(err)
		}
	}
	for range 3 {
		e.f.Exec(t, "UPDATE social_accounts SET next_health_check_at = $1", e.eng.now().Add(-time.Minute))
		if err := e.eng.CheckAccounts(e.ctx); err != nil {
			t.Fatal(err)
		}
	}
	var flagged, pauses int
	err := e.f.Pool.QueryRow(e.ctx, "SELECT (SELECT count(*) FROM social_accounts WHERE status <> 'active'), (SELECT count(*) FROM queue_pauses)").Scan(&flagged, &pauses)
	if err != nil || flagged != 0 || pauses != 0 || calls != 15 {
		t.Fatalf("flagged %d, pauses %d, calls %d, %v", flagged, pauses, calls, err)
	}
}

// replaced answers that the token is refused, after the account was connected anew.
type replaced struct {
	checked
	reconnect func()
}

func (r replaced) ValidateAccount(context.Context, social.Credential, social.Account) (social.AccountInfo, error) {
	r.reconnect()
	return social.AccountInfo{}, &social.Error{Kind: social.AuthExpired, Code: "token_invalid"}
}

func TestAnAnswerAboutAReplacedConnectionIsDropped(t *testing.T) {
	var e *env
	var id uuid.UUID
	e = newEnv(t, Options{}, replaced{reconnect: func() {
		if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, id, "oauth2", social.Credential{AccessToken: "new"}); err != nil {
			t.Error(err)
		}
	}})
	id = e.account(social.Mastodon, "validate_only").ID
	for range 2 {
		if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, id, "oauth2", social.Credential{AccessToken: "old"}); err != nil {
			t.Fatal(err)
		}
		e.f.Exec(t, "UPDATE social_accounts SET next_health_check_at = $1", e.eng.now().Add(-time.Minute))
		if err := e.eng.CheckAccounts(e.ctx); err != nil {
			t.Fatal(err)
		}
	}
	var failures int
	if err := e.f.Pool.QueryRow(e.ctx, "SELECT health_failures FROM social_accounts WHERE id = $1", id).Scan(&failures); err != nil || failures != 0 {
		t.Fatalf("an old answer was kept: %d %v", failures, err)
	}
}

// refusedFor refuses the accounts listed by their display of external id; the others work.
type refusedFor struct {
	checked
	bad map[string]bool
	all *bool
}

func (r refusedFor) ValidateAccount(_ context.Context, _ social.Credential, a social.Account) (social.AccountInfo, error) {
	if *r.all || r.bad[a.ID] {
		return social.AccountInfo{}, &social.Error{Kind: social.AuthExpired, Code: "token_invalid"}
	}
	return social.AccountInfo{}, nil
}

// Checks are spread over the day, so the accounts of a platform are not asked together by themselves.
func TestSpreadChecksStillTellAPlatformFaultFromOneBadAccount(t *testing.T) {
	for name, allBad := range map[string]bool{"every account": true, "one account": false} {
		t.Run(name, func(t *testing.T) {
			bad := map[string]bool{}
			all := allBad
			e := newEnv(t, Options{}, refusedFor{bad: bad, all: &all})
			var ids []uuid.UUID
			for i := range 6 {
				a := e.account(social.Mastodon, "validate_only")
				ids = append(ids, a.ID)
				if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, a.ID, "oauth2", social.Credential{AccessToken: "t"}); err != nil {
					t.Fatal(err)
				}
				e.f.Exec(t, "UPDATE social_accounts SET next_health_check_at = $1 WHERE id = $2", e.eng.now().Add(time.Duration(i*4)*time.Hour-time.Minute), a.ID)
			}
			bad[ids[0].String()] = true
			run := func() {
				if err := e.eng.CheckAccounts(e.ctx); err != nil {
					t.Fatal(err)
				}
			}
			run() // the first refusal asks the others soon
			run()
			e.f.Exec(t, "UPDATE social_accounts SET next_health_check_at = $1 WHERE health_failures > 0", e.eng.now().Add(-time.Minute))
			run() // the second refusal, half an hour later
			var flagged, pauses int
			if err := e.f.Pool.QueryRow(e.ctx, "SELECT (SELECT count(*) FROM social_accounts WHERE status <> 'active'), (SELECT count(*) FROM queue_pauses)").Scan(&flagged, &pauses); err != nil {
				t.Fatal(err)
			}
			want := 1
			if allBad {
				want = 0
			}
			if flagged != want || pauses != want {
				t.Fatalf("flagged %d, pauses %d, want %d", flagged, pauses, want)
			}
		})
	}
}
