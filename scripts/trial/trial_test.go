package main

// The tool is tested against the stub server only: no real platform is contacted.

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/publishing/pubtest"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/mock"
	pt "github.com/kittithon-p/dream-social/internal/social/providertest"
	"github.com/kittithon-p/dream-social/internal/socialaccounts"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/testutil/testdb"
)

// fake stands in for the adapter: it only records what it is asked to delete.
type fake struct {
	*mock.Provider
	key     string
	deleted []string
}

func (f *fake) Key() string { return f.key }

func (f *fake) Delete(_ context.Context, _ social.Credential, _ social.Account, id string) error {
	f.deleted = append(f.deleted, id)
	return nil
}

type world struct {
	pool  *pgxpool.Pool
	f     *pubtest.Fixture
	brand store.Brand
	acct  store.SocialAccount
	tool  *Trial
	out   *bytes.Buffer
	stub  *pt.Server
	del   *fake
}

func newWorld(t *testing.T, provider, name string) *world {
	t.Helper()
	ctx := context.Background()
	pool := testdb.New(t)
	f := pubtest.New(t, pool)
	brand := f.Brand(t, "trial", "")
	acct := f.Account(t, brand, provider, "live")
	username, external := name, "did:plc:trial"
	if provider == social.Mastodon {
		external = name
		username, _, _ = strings.Cut(name, "@")
	}
	f.Exec(t, "UPDATE social_accounts SET username = $2, external_account_id = $3, instance_url = $4 WHERE id = $1", acct.ID, username, external,
		map[string]any{social.Bluesky: nil, social.Mastodon: "https://social.example"}[provider])
	keys, err := security.NewKeyring(map[string][]byte{"1": bytes.Repeat([]byte{7}, 32)}, "1")
	if err != nil {
		t.Fatal(err)
	}
	if err := socialaccounts.SaveCredential(ctx, f.Q, keys, f.WorkspaceID, acct.ID, "app_password", social.Credential{AccessToken: "secret", Extra: map[string]string{"account_id": "7"}}); err != nil {
		t.Fatal(err)
	}
	del := &fake{Provider: mock.New(), key: provider}
	reg, err := social.NewRegistry(false, del)
	if err != nil {
		t.Fatal(err)
	}
	stub := pt.New(t)
	out := &bytes.Buffer{}
	tool := &Trial{Settings: Settings{Provider: provider, Account: name}, Pool: pool, Keys: keys, Registry: reg, Out: out, RealPublishing: true,
		Token: func(context.Context, social.Provider, Account) (social.Credential, error) {
			return social.Credential{}, nil
		},
		Public: PublicHosts{PDS: stub.URL, AppView: stub.URL, Mastodon: stub.URL, Client: stub.Client}}
	if err := tool.valid(); err != nil {
		t.Fatal(err)
	}
	return &world{pool: pool, f: f, brand: brand, acct: acct, tool: tool, out: out, stub: stub, del: del}
}

// post makes a destination of the trial account; external is its id on the platform, "" when not published.
func (w *world) post(t *testing.T, text, comment, external string) store.PostTarget {
	t.Helper()
	p := w.f.Post(t, pubtest.PostSpec{Brand: w.brand, Accounts: []store.SocialAccount{w.acct}, Caption: text, FirstComment: comment})
	if external != "" {
		w.f.Exec(t, "UPDATE post_targets SET status = 'PUBLISHED', external_post_id = $2 WHERE id = $1", p.Targets[0].ID, external)
	}
	return p.Targets[0]
}

func record(uri, text, replyTo string) map[string]any {
	v := map[string]any{"text": text}
	if replyTo != "" {
		v["reply"] = map[string]any{"parent": map[string]any{"uri": replyTo}}
	}
	return map[string]any{"uri": uri, "value": v}
}

func (w *world) bluesky(records ...map[string]any) {
	w.stub.On("GET", "/xrpc/com.atproto.repo.listRecords", pt.Reply(200, map[string]any{"records": records}))
	var shown []map[string]any
	for _, r := range records {
		shown = append(shown, map[string]any{"uri": r["uri"]})
	}
	w.stub.On("GET", "/xrpc/app.bsky.feed.getPosts", pt.Reply(200, map[string]any{"posts": shown}))
}

func TestOnlyTheNamedAccountAndNoOtherLiveOne(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t, social.Bluesky, "test.bsky.social")
	if err := w.tool.Preflight(ctx); err != nil {
		t.Fatal(err)
	}
	other := w.f.Account(t, w.brand, social.Bluesky, "live")
	if err := w.tool.Preflight(ctx); err == nil || !strings.Contains(err.Error(), "live") {
		t.Fatal("another live account was accepted", err)
	}
	w.f.Exec(t, "UPDATE social_accounts SET publish_mode = 'validate_only', username = 'test.bsky.social' WHERE id = $1", other.ID)
	if err := w.tool.Check(ctx); err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Fatal("two accounts of that name were accepted", err)
	}
	w.tool.Account = "somebody.else"
	for _, do := range []func() error{func() error { return w.tool.Check(ctx) }, func() error { return w.tool.Cleanup(ctx, true) }} {
		if err := do(); err == nil || !strings.Contains(err.Error(), "refusing") {
			t.Fatal("an account that is not named was accepted", err)
		}
	}
	if len(w.stub.All()) != 0 || len(w.del.deleted) != 0 {
		t.Fatal("something was contacted")
	}
	for _, bad := range []Settings{{}, {Provider: "facebook", Account: "a"}, {Provider: "bluesky"}, {Provider: "mastodon", Account: "name"}} {
		if bad.valid() == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestCheckFindsWhatDiffers(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t, social.Bluesky, "test.bsky.social")
	w.post(t, "สวัสดี 🌸 #dstrial", "first!", "at://p/1")
	w.post(t, "planned #dstrial", "", "")
	good := []map[string]any{record("at://p/1", "สวัสดี 🌸 #dstrial", ""), record("at://p/2", "first!", "at://p/1")}
	w.bluesky(good...)
	if err := w.tool.Check(ctx); err != nil {
		t.Fatal(err, w.out)
	}
	for name, c := range map[string]struct {
		records []map[string]any
		want    string
	}{
		"twice":            {append(slices.Clone(good), record("at://p/3", "สวัสดี 🌸 #dstrial", "")), "2 times"},
		"missing":          {nil, "not on the platform"},
		"no first comment": {good[:1], "first comment"},
		"went out early":   {append(slices.Clone(good), record("at://p/4", "planned #dstrial", "")), "is DRAFT here"},
		"unknown":          {append(slices.Clone(good), record("at://p/5", "typed by hand", "")), "does not know"},
	} {
		w.out.Reset()
		w.bluesky(c.records...)
		if name == "went out early" {
			c.want = "but its text is on the platform"
		}
		if err := w.tool.Check(ctx); err == nil || !strings.Contains(w.out.String(), c.want) {
			t.Errorf("%s: %v\n%s", name, err, w.out)
		}
	}
}

func TestCleanupDeletesOnlyTrialPosts(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t, social.Bluesky, "test.bsky.social")
	tg := w.post(t, "one", "c", "at://p/1")
	w.bluesky(record("at://p/1", "one", ""), record("at://p/2", "c", "at://p/1"), record("at://p/3", "sent twice #dstrial", ""), record("at://p/4", "my own words", ""))
	if err := w.tool.Cleanup(ctx, false); err != nil || len(w.del.deleted) != 0 {
		t.Fatal("the dry run deleted", err, w.del.deleted)
	}
	w.tool.RealPublishing = false
	if err := w.tool.Cleanup(ctx, true); err == nil || len(w.del.deleted) != 0 {
		t.Fatal("deleted while real publishing is off")
	}
	w.tool.RealPublishing = true
	if err := w.tool.Cleanup(ctx, true); err != nil {
		t.Fatal(err)
	}
	if want := []string{"at://p/2", "at://p/1", "at://p/3"}; !slices.Equal(w.del.deleted, want) {
		t.Fatal(w.del.deleted)
	}
	got, err := w.f.Q.GetPostTarget(ctx, tg.ID)
	if err != nil || got.RemovedAt == nil {
		t.Fatal("not marked removed", err)
	}
}

func TestMastodonPublicRead(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t, social.Mastodon, "tester@social.example")
	w.post(t, "Hello & welcome\nสวัสดี 🌸", "", "101")
	w.stub.On("GET", "/api/v1/accounts/7", pt.Reply(200, map[string]any{"username": "tester"}))
	w.stub.On("GET", "/api/v1/accounts/7/statuses", func() pt.Handler {
		first := pt.Reply(200, []map[string]any{{"id": "101", "content": "<p>Hello &amp; welcome<br>สวัสดี 🌸</p>", "media_attachments": []map[string]any{{"type": "image", "description": "alt"}}}})
		rest := pt.Reply(200, []map[string]any{})
		return pt.Seq(first, rest)
	}())
	if err := w.tool.Check(ctx); err != nil {
		t.Fatal(err, w.out)
	}
	if !strings.Contains(w.out.String(), "1 image(s), 0 without alt text") {
		t.Fatal(w.out)
	}
	w.stub.On("GET", "/api/v1/accounts/7", pt.Reply(200, map[string]any{"username": "somebody"}))
	if err := w.tool.Check(ctx); err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Fatal("another account on the server was accepted", err)
	}
}

// lose-answer.sql makes the trial's "lost answer": the post is sent once, saving it fails, and recovery finds it on
// the platform instead of sending it again.
func TestLoseAnswerIsRecoveredWithoutSendingTwice(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	f := pubtest.New(t, pool)
	brand := f.Brand(t, "trial", "")
	m := mock.New()
	reg, err := social.NewRegistry(true, m)
	if err != nil {
		t.Fatal(err)
	}
	eng := publishing.New(publishing.Deps{Pool: pool, Registry: reg, Log: slog.New(slog.DiscardHandler)}, publishing.Options{})
	account := f.Account(t, brand, social.Mock, "live")
	p := f.Post(t, pubtest.PostSpec{Brand: brand, Accounts: []store.SocialAccount{account}})
	target := p.Targets[0].ID
	script := func(name string) {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, strings.ReplaceAll(string(raw), ":'target'", "'"+target.String()+"'")); err != nil {
			t.Fatal(name, err)
		}
	}
	status := func() string {
		got, err := f.Q.GetPostTarget(ctx, target)
		if err != nil {
			t.Fatal(err)
		}
		return got.Status
	}
	script("lose-answer.sql")
	f.Exec(t, "INSERT INTO publishing_jobs (workspace_id, brand_id, post_target_id, social_account_id, kind, status, run_at, max_attempts, provider_idempotency_key, created_by_type) VALUES ($1, $2, $3, $4, 'publish', 'dispatched', now() - interval '1 second', 5, $5, 'user')",
		f.WorkspaceID, brand.ID, target, account.ID, publishing.ProviderKey(target))
	f.Exec(t, "UPDATE post_targets SET status = 'QUEUED', scheduled_at = now() WHERE id = $1", target)
	jobs, err := f.Q.ListJobsForTarget(ctx, target)
	if err != nil {
		t.Fatal(err)
	}
	if err := eng.ProcessJob(ctx, jobs[0].ID); err == nil {
		t.Fatal("saving did not fail")
	}
	if status() == "PUBLISHED" || m.PublishCalls(publishing.ProviderKey(target)) != 1 {
		t.Fatal(status(), m.PublishCalls(publishing.ProviderKey(target)))
	}
	script("restore-answer.sql")
	// The lease runs out, as it would two minutes later.
	f.Exec(t, "UPDATE publishing_jobs SET locked_until = now() - interval '1 second'")
	f.Exec(t, "UPDATE social_account_locks SET lease_until = now() - interval '1 second'")
	if _, err := eng.RecoverStale(ctx); err != nil {
		t.Fatal(err)
	}
	time.Sleep(10 * time.Millisecond)
	if err := eng.ProcessJob(ctx, jobs[0].ID); err != nil {
		t.Fatal(err)
	}
	if status() != "PUBLISHED" || m.PublishCalls(publishing.ProviderKey(target)) != 1 {
		t.Fatal(status(), "sent", m.PublishCalls(publishing.ProviderKey(target)), "times")
	}
}
