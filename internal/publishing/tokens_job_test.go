package publishing

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

type tokenEnv struct {
	*env
	acct  store.SocialAccount
	stub  *stubProvider
	creds KeyringCredentials
}

func newTokenEnv(t *testing.T, provider social.Provider, stub *stubProvider) *tokenEnv {
	t.Helper()
	e := newEnv(t, Options{RealPublishingEnabled: true}, provider)
	role, err := e.q.GetSystemRoleByKey(e.ctx, "owner")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.q.AddMember(e.ctx, store.AddMemberParams{WorkspaceID: e.f.WorkspaceID, UserID: e.f.UserID, RoleID: role.ID, AllBrands: true}); err != nil {
		t.Fatal(err)
	}
	e.deps.Notifier = notify.New(e.f.Pool, e.keys, "http://app.test", false)
	e.eng = New(e.deps, e.opt)
	return &tokenEnv{env: e, acct: e.account(stub.key, "live"), stub: stub, creds: KeyringCredentials{Keys: e.keys}}
}

// connect stores a credential as if it was last renewed two days ago.
func (e *tokenEnv) connect(c social.Credential) {
	e.t.Helper()
	if err := e.creds.SaveCredential(e.ctx, e.q, e.f.WorkspaceID, e.acct.ID, "oauth2", c); err != nil {
		e.t.Fatal(err)
	}
	e.f.Exec(e.t, "UPDATE social_credentials SET last_refreshed_at = now() - interval '2 days' WHERE social_account_id = $1", e.acct.ID)
}

func (e *tokenEnv) maintain() {
	e.t.Helper()
	if err := e.eng.MaintainTokens(e.ctx); err != nil {
		e.t.Fatal(err)
	}
}

func (e *tokenEnv) notices(kind string) (n int, body string) {
	e.t.Helper()
	if err := e.f.Pool.QueryRow(e.ctx, "SELECT count(*), coalesce(max(body), '') FROM notifications WHERE type = $1", kind).Scan(&n, &body); err != nil {
		e.t.Fatal(err)
	}
	return n, body
}

func in(d time.Duration) *time.Time { t := time.Now().Add(d); return &t }

func TestBackgroundRefreshAndSingleRefresher(t *testing.T) {
	stub := &stubProvider{key: social.Threads}
	stub.refreshFn = func(c social.Credential) (social.Credential, error) {
		time.Sleep(50 * time.Millisecond)
		c.AccessToken, c.ExpiresAt = "access-new-123456", in(60*24*time.Hour)
		return c, nil
	}
	e := newTokenEnv(t, refreshingStub{stub}, stub)
	e.connect(social.Credential{AccessToken: "access-old-123456", ExpiresAt: in(3 * 24 * time.Hour)})

	// Concurrent callers (worker, job, analytics) refresh exactly once.
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := e.eng.Tokens().Fresh(context.Background(), e.acct.ID, 7*24*time.Hour, nil)
			if err != nil || res.Credential.AccessToken != "access-new-123456" {
				t.Errorf("fresh = %v %v", res.Failure, err)
			}
		}()
	}
	wg.Wait()
	e.maintain()
	if _, refreshes := stub.counts(); refreshes != 1 {
		t.Fatalf("refreshes = %d", refreshes)
	}
	if n, _ := e.notices("token_expiring"); n != 0 {
		t.Fatalf("a renewable token was reported: %d", n)
	}

	// The job renews on its own when the token comes close to expiry.
	e.connect(social.Credential{AccessToken: "access-old-123456", ExpiresAt: in(2 * 24 * time.Hour)})
	e.maintain()
	e.maintain()
	if _, refreshes := stub.counts(); refreshes != 2 {
		t.Fatalf("refreshes = %d", refreshes)
	}
}

func TestExpiryWarningsOncePerDateAndLeadTime(t *testing.T) {
	stub := &stubProvider{key: social.LinkedIn}
	stub.refreshFn = func(social.Credential) (social.Credential, error) {
		return social.Credential{}, &social.Error{Kind: social.AuthExpired, Code: "no_refresh_token", Message: "stub"}
	}
	e := newTokenEnv(t, refreshingStub{stub}, stub)
	e.connect(social.Credential{AccessToken: "access-123456", ExpiresAt: in(6 * 24 * time.Hour)})
	e.maintain()
	e.maintain()
	n, body := e.notices("token_expiring")
	if n == 0 {
		t.Fatal("no warning")
	}
	// Stored in English; each reader gets their own language when listing and by e-mail.
	if !strings.HasPrefix(body, "Access to ") {
		t.Fatalf("stored text = %q", body)
	}
	var raw []byte
	if err := e.f.Pool.QueryRow(e.ctx, "SELECT data -> 'params' FROM notifications WHERE type = 'token_expiring' LIMIT 1").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var params map[string]any
	if err := json.Unmarshal(raw, &params); err != nil {
		t.Fatal(err)
	}
	year := time.Now().Add(6*24*time.Hour).Year() + 543
	if thai, ok := locales.T("th", "notify.token_expiring.body", params, "Asia/Bangkok"); !ok || !strings.Contains(thai, " "+strconv.Itoa(year)+" ") {
		t.Fatalf("no Buddhist year: %q", thai)
	}
	if _, refreshes := stub.counts(); refreshes != 0 {
		t.Fatal("called Refresh without a refresh token while still valid: that would flag the account")
	}
	// One day before: one more warning, again only once.
	e.connect(social.Credential{AccessToken: "access-123456", ExpiresAt: in(20 * time.Hour)})
	e.maintain()
	e.maintain()
	if after, _ := e.notices("token_expiring"); after != 2*n {
		t.Fatalf("warnings = %d, want %d", after, 2*n)
	}
}

func TestRejectedBackgroundRefreshFlagsTheAccount(t *testing.T) {
	stub := &stubProvider{key: social.Pinterest}
	stub.refreshFn = func(social.Credential) (social.Credential, error) {
		return social.Credential{}, &social.Error{Kind: social.AuthExpired, Code: "invalid_grant", Message: "stub"}
	}
	e := newTokenEnv(t, refreshingStub{stub}, stub)
	e.connect(social.Credential{AccessToken: "access-123456", RefreshToken: "refresh-123456", ExpiresAt: in(3 * 24 * time.Hour)})
	e.maintain()
	e.maintain()
	acct, err := e.q.GetSocialAccountByID(e.ctx, e.acct.ID)
	if err != nil || acct.Status != "needs_reconnect" {
		t.Fatalf("status = %s %v", acct.Status, err)
	}
	gone, _ := e.notices("account_disconnected")
	warned, _ := e.notices("token_expiring")
	if _, refreshes := stub.counts(); refreshes != 1 || gone == 0 || warned != gone {
		t.Fatalf("refreshes = %d, disconnected = %d, warned = %d", refreshes, gone, warned)
	}
}

func TestInvalidateLeavesANewerTokenAlone(t *testing.T) {
	stub := &stubProvider{key: social.X}
	e := newTokenEnv(t, refreshingStub{stub}, stub)
	e.connect(social.Credential{AccessToken: "access-new-123456", RefreshToken: "refresh-new-123456", ExpiresAt: in(time.Hour)})
	if err := e.eng.Tokens().Invalidate(e.ctx, e.acct.ID, "access-old-123456"); err != nil {
		t.Fatal(err)
	}
	c, err := e.creds.LoadCredential(e.ctx, e.q, e.acct.ID)
	if err != nil || c.NeedsRefresh(time.Now(), 0) {
		t.Fatalf("a newer token was expired: %v", err)
	}
}

// Marking a rejected token as expired renews nothing, so the record of the renewals stays as it was.
func TestInvalidateIsNotARenewal(t *testing.T) {
	stub := &stubProvider{key: social.X}
	e := newTokenEnv(t, refreshingStub{stub}, stub)
	e.connect(social.Credential{AccessToken: "access-123456", RefreshToken: "refresh-123456", ExpiresAt: in(time.Hour)})
	e.f.Exec(e.t, "UPDATE social_credentials SET refresh_failures = 2 WHERE social_account_id = $1", e.acct.ID)
	if err := e.eng.Tokens().Invalidate(e.ctx, e.acct.ID, "access-123456"); err != nil {
		t.Fatal(err)
	}
	c, err := e.creds.LoadCredential(e.ctx, e.q, e.acct.ID)
	if err != nil || !c.NeedsRefresh(time.Now(), 0) || c.AccessToken != "access-123456" || c.RefreshToken != "refresh-123456" {
		t.Fatalf("the rejected token was not only expired: %v", err)
	}
	row, err := e.q.GetSocialCredential(e.ctx, e.acct.ID)
	if err != nil || row.RefreshFailures != 2 || row.LastRefreshedAt == nil || time.Since(*row.LastRefreshedAt) < 24*time.Hour {
		t.Fatalf("failures = %d, last renewed %v, want 2 and two days ago: %v", row.RefreshFailures, row.LastRefreshedAt, err)
	}
}
