package publishing

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/platformapps"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
	"github.com/kittithon-p/dream-social/internal/store"
)

// appCalls records which app published and refreshed which token.
type appCalls struct {
	mu   sync.Mutex
	list []string
}

func (c *appCalls) add(s string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.list = append(c.list, s)
}

// appAdapter is a platform adapter built for one app: it knows its own client id and secret.
type appAdapter struct {
	social.Provider
	cfg   adapterkit.Config
	calls *appCalls
}

func (a appAdapter) Key() string { return social.Threads }
func (a appAdapter) Publish(_ context.Context, cred social.Credential, _ social.PublishRequest) (social.PublishResult, error) {
	a.calls.add("publish " + a.cfg.ClientID + ":" + a.cfg.ClientSecret + " " + cred.AccessToken)
	return social.PublishResult{ExternalID: uuid.NewString(), URL: "https://threads.invalid/p"}, nil
}
func (a appAdapter) Refresh(_ context.Context, c social.Credential) (social.Credential, error) {
	a.calls.add("refresh " + a.cfg.ClientID + " " + c.RefreshToken)
	exp := time.Now().Add(time.Hour)
	return social.Credential{AccessToken: c.AccessToken + "+new", RefreshToken: c.RefreshToken, ExpiresAt: &exp}, nil
}

type appEnv struct {
	*env
	calls    *appCalls
	resolver *platformapps.Resolver
}

func newAppEnv(t *testing.T) *appEnv {
	e := newEnv(t, Options{RealPublishingEnabled: true})
	calls := &appCalls{}
	r := platformapps.New(e.deps.Registry, e.keys, "https://app.invalid")
	r.Build = func(cfgs map[string]adapterkit.Config, _ *http.Client) []social.Provider {
		return []social.Provider{appAdapter{cfg: cfgs[social.Threads], calls: calls}}
	}
	e.deps.Apps = r
	e.eng = e.restart()
	return &appEnv{env: e, calls: calls, resolver: r}
}

func (e *appEnv) app(workspace *uuid.UUID, clientID string) uuid.UUID {
	e.t.Helper()
	id := uuid.Must(uuid.NewV7())
	enc, err := e.keys.Encrypt([]byte("secret-"+clientID), platformapps.SecretAAD(id))
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.q.InsertPlatformApp(e.ctx, store.InsertPlatformAppParams{ID: id, WorkspaceID: workspace, Family: "threads", ClientID: clientID, SecretEnc: &enc}); err != nil {
		e.t.Fatal(err)
	}
	return id
}

// connected is a live account holding tokens of the given app, about to expire.
func (e *appEnv) connected(app uuid.UUID, token string) store.SocialAccount {
	e.t.Helper()
	a := e.account(social.Threads, "live")
	exp := time.Now().Add(time.Minute)
	if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, a.ID, "oauth2",
		social.Credential{AccessToken: token, RefreshToken: "r-" + token, ExpiresAt: &exp, AppID: &app}); err != nil {
		e.t.Fatal(err)
	}
	return a
}

func TestEveryAccountUsesItsOwnApp(t *testing.T) {
	e := newAppEnv(t)
	installation := e.app(nil, "shared")
	own := e.app(&e.f.WorkspaceID, "ours")
	first, second := e.connected(installation, "one"), e.connected(own, "two")
	for _, a := range []store.SocialAccount{first, second} {
		p := e.f.Post(t, e.spec(a))
		e.publishNow(p)
		e.process(p.Targets[0].ID)
		e.expectTarget(p.Targets[0].ID, StatusPublished)
	}
	got := strings.Join(e.calls.list, "|")
	for _, want := range []string{"refresh shared r-one", "publish shared:secret-shared one+new", "refresh ours r-two", "publish ours:secret-ours two+new"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %s", want, got)
		}
	}
	// The renewed tokens stay with their app.
	for account, app := range map[uuid.UUID]uuid.UUID{first.ID: installation, second.ID: own} {
		var stored uuid.UUID
		if err := e.f.Pool.QueryRow(e.ctx, "SELECT platform_app_id FROM social_credentials WHERE social_account_id = $1", account).Scan(&stored); err != nil || stored != app {
			t.Fatal(stored, err)
		}
	}
	// A retired app keeps serving the accounts connected with it.
	if err := e.q.RetirePlatformApp(e.ctx, own); err != nil {
		t.Fatal(err)
	}
	p := e.f.Post(t, e.spec(second))
	e.publishNow(p)
	e.process(p.Targets[0].ID)
	e.expectTarget(p.Targets[0].ID, StatusPublished)
}

// Keys that cannot be used hold the post and say so; another app is never tried instead.
func TestAnAppThatCannotBeUsedHoldsThePost(t *testing.T) {
	e := newAppEnv(t)
	e.app(nil, "shared")
	own := e.app(&e.f.WorkspaceID, "ours")
	acct := e.connected(own, "t")
	p := e.f.Post(t, e.spec(acct))
	e.publishNow(p)
	if err := e.q.WipePlatformAppSecret(e.ctx, own); err != nil {
		t.Fatal(err)
	}
	e.process(p.Targets[0].ID)
	e.expectTarget(p.Targets[0].ID, StatusPaused)
	a, err := e.q.GetSocialAccountByID(e.ctx, acct.ID)
	if err != nil || a.Status != "needs_reconnect" || len(e.calls.list) != 0 {
		t.Fatal(a.Status, e.calls.list, err)
	}
}

// A lookup that fails is not an answer: the post stays where it is and is tried again.
func TestALookupFailureDoesNotFailThePost(t *testing.T) {
	e := newAppEnv(t)
	app := e.app(nil, "shared")
	acct := e.connected(app, "t")
	p := e.f.Post(t, e.spec(acct))
	e.publishNow(p)
	e.f.Exec(t, "ALTER TABLE platform_apps RENAME TO platform_apps_gone")
	queue := &fakeQueue{}
	if _, err := e.eng.Dispatch(e.ctx, queue); err != nil {
		t.Fatal(err)
	}
	if err := e.eng.ProcessJob(e.ctx, queue.take()[0]); err == nil {
		t.Fatal("the failure was swallowed")
	}
	if got := e.target(p.Targets[0].ID).Status; got == StatusFailed || got == StatusPaused {
		t.Fatal(got)
	}
}

func TestAnAccountCannotPointAtAnotherWorkspacesApp(t *testing.T) {
	e := newAppEnv(t)
	other := uuid.Must(uuid.NewV7())
	e.f.Exec(t, "INSERT INTO workspaces (id, name, slug) VALUES ($1, 'Other', 'other')", other)
	foreign := e.app(&other, "theirs")
	a := e.account(social.Threads, "live")
	err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, a.ID, "oauth2", social.Credential{AccessToken: "t", AppID: &foreign})
	if err == nil {
		t.Fatal("the database accepted another workspace's app")
	}
	if _, err := e.resolver.For(e.ctx, e.q, social.Threads, e.f.WorkspaceID, &foreign); err == nil {
		t.Fatal("the resolver handed out another workspace's app")
	}
}

// A wrong secret is the app's fault, not the person's login: the account is held for the app, and saving the right
// secret brings it back.
func TestARefusedAppSecretHoldsTheAccountForTheApp(t *testing.T) {
	e := newAppEnv(t)
	app := e.app(&e.f.WorkspaceID, "ours")
	acct := e.connected(app, "t")
	e.resolver.Build = func(map[string]adapterkit.Config, *http.Client) []social.Provider {
		return []social.Provider{refused{}}
	}
	res, err := e.eng.Tokens().Fresh(e.ctx, acct.ID, time.Hour, nil)
	if err != nil || !res.NeedsReconnect {
		t.Fatal(res.NeedsReconnect, err)
	}
	a, err := e.q.GetSocialAccountByID(e.ctx, acct.ID)
	if err != nil || a.Status != "needs_reconnect" || a.LastErrorCode == nil || *a.LastErrorCode != CodeAppUnusable {
		t.Fatal(a.Status, a.LastErrorCode, err)
	}
	if n, err := e.q.ReviveAccountsOfApp(e.ctx, app); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}

type refused struct{ appAdapter }

func (refused) Refresh(context.Context, social.Credential) (social.Credential, error) {
	return social.Credential{}, &social.Error{Kind: social.AuthExpired, Code: "invalid_client"}
}
