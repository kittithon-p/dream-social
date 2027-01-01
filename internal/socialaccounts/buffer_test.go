package socialaccounts_test

import (
	"bytes"
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
	"github.com/kittithon-p/dream-social/internal/social/buffer"
	"github.com/kittithon-p/dream-social/internal/social/buffer/buffertest"
	"github.com/kittithon-p/dream-social/internal/socialaccounts"
)

const bufferKey = "bk-personal-SECRET-0123456789"

type bufferCandidates struct {
	Provider        string `json:"provider"`
	ConnectionToken string `json:"connection_token"`
	Candidates      []struct {
		ExternalAccountID string `json:"external_account_id"`
		DisplayName       string `json:"display_name"`
		AlreadyConnected  bool   `json:"already_connected"`
		UnavailableReason string `json:"unavailable_reason"`
	} `json:"candidates"`
}

func newBufferConnectEnv(t *testing.T) (*apitest.Env, *buffertest.Server) {
	fake := buffertest.New(t)
	fake.Key = bufferKey
	env := apitest.New(t, func(e *apitest.Env, m apitest.Mounts) {
		reg, err := social.NewRegistry(false, buffer.New(social.BufferIG, adapterkit.Config{BaseURL: fake.URL, PollInterval: time.Millisecond}, fake.Client))
		if err != nil {
			t.Fatal(err)
		}
		svc := socialaccounts.New(e.Pool, e.Keys, reg, notify.New(e.Pool, e.Keys, "http://app.test", false), "http://app.test", false)
		svc.Routes(m.WS)
		svc.CallbackRoutes(m.API)
	})
	return env, fake
}

// captureLogs collects what the default logger writes while the test runs.
func captureLogs(t *testing.T) *bytes.Buffer {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &buf
}

func TestConnectBufferRefusals(t *testing.T) {
	env, fake := newBufferConnectEnv(t)
	o := env.NewOwner("owner@example.com", nil)
	logs := captureLogs(t)
	path := apitest.WS(o.WS, "/social-accounts/connect/buffer_ig")
	body := func(key string) map[string]any { return map[string]any{"brand_id": o.BrandA, "api_key": key} }

	o.C.Do("POST", path, body("  ")).ExpectErr(422, "validation_failed")
	res := o.C.Do("POST", path, body("another-SECRET"))
	res.ExpectErr(422, "connect_failed")
	noSecrets(t, env, res)

	fake.Lock(func() { fake.Missing = []string{"posts:write", "assets:write"} })
	res = o.C.Do("POST", path, body(bufferKey))
	res.ExpectErr(422, "buffer_key_scope")
	if !strings.Contains(string(res.Body), "posts:write, assets:write") {
		t.Fatalf("the missing permissions are not named: %s", res.Body)
	}
	noSecrets(t, env, res)

	fake.Lock(func() { fake.Missing, fake.Channels[0].Service = nil, "facebook" })
	o.C.Do("POST", path, body(bufferKey)).ExpectErr(422, "no_accounts_found")

	// A member limited to brand B cannot connect for brand A.
	editor := env.User("ed@example.com", "Ed")
	env.Member(o.WS, editor, apitest.RoleManager, []uuid.UUID{o.BrandB})
	env.As(editor).Do("POST", path, body(bufferKey)).ExpectErr(404, "not_found")

	if strings.Contains(logs.String(), "SECRET") {
		t.Fatalf("the key is in a log: %s", logs)
	}
}

// Buffer only sends a reminder to the phone for a personal Instagram profile: it is shown, and refused.
func TestConnectBufferPersonalProfile(t *testing.T) {
	env, fake := newBufferConnectEnv(t)
	o := env.NewOwner("owner@example.com", nil)
	path := apitest.WS(o.WS, "/social-accounts/connect/buffer_ig")
	body := map[string]any{"brand_id": o.BrandA, "api_key": bufferKey}
	personal := buffertest.Instagram("ch2", "org1", "me")
	personal.Type = "profile"
	fake.Channels = append(fake.Channels, personal)
	count := func() (n int) {
		if err := env.Pool.QueryRow(context.Background(), "SELECT count(*) FROM social_accounts WHERE workspace_id = $1", o.WS).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	choose := func(token string, ids ...string) map[string]any {
		return map[string]any{"connection_token": token, "external_account_ids": ids}
	}

	found := apitest.Data[bufferCandidates](o.C.Do("POST", path, body).Expect(200))
	if len(found.Candidates) != 2 || found.Candidates[0].UnavailableReason != "" || found.Candidates[1].UnavailableReason != "buffer_personal_profile" {
		t.Fatalf("candidates = %+v", found.Candidates)
	}
	// Choosing it connects nothing, not even the channel chosen with it.
	o.C.Do("POST", path+"/finish", choose(found.ConnectionToken, "ch1", "ch2")).ExpectErr(422, "buffer_personal_profile")
	if n := count(); n != 0 {
		t.Fatalf("%d accounts were connected", n)
	}
	o.C.Do("POST", path+"/finish", choose(found.ConnectionToken, "ch1")).Expect(201)

	// A connected profile that became a personal one cannot be connected again.
	fake.Lock(func() { fake.Channels, fake.Channels[0].Type = fake.Channels[:1], "profile" })
	again := apitest.Data[bufferCandidates](o.C.Do("POST", path, body).Expect(200))
	if len(again.Candidates) != 1 || !again.Candidates[0].AlreadyConnected || again.Candidates[0].UnavailableReason != "buffer_personal_profile" {
		t.Fatalf("candidates = %+v", again.Candidates)
	}
	o.C.Do("POST", path+"/finish", choose(again.ConnectionToken, "ch1")).ExpectErr(422, "buffer_personal_profile")
}

func TestConnectBufferChannels(t *testing.T) {
	env, fake := newBufferConnectEnv(t)
	o := env.NewOwner("owner@example.com", nil)
	logs := captureLogs(t)
	path := apitest.WS(o.WS, "/social-accounts/connect/buffer_ig")
	fake.Organizations = []string{"org1", "org2"}
	fake.Channels = append(fake.Channels, buffertest.Instagram("ch2", "org2", "cafe"))

	res := o.C.Do("POST", path, map[string]any{"brand_id": o.BrandA, "api_key": " " + bufferKey + "\n"}).Expect(200)
	noSecrets(t, env, res)
	found := apitest.Data[bufferCandidates](res)
	if found.Provider != social.BufferIG || len(found.Candidates) != 2 || found.Candidates[0].ExternalAccountID != "ch1" ||
		found.Candidates[1].ExternalAccountID != "ch2" || found.Candidates[0].AlreadyConnected {
		t.Fatalf("candidates = %+v", found)
	}

	finish := map[string]any{"connection_token": found.ConnectionToken, "accounts": []map[string]any{
		{"external_account_id": "ch1"}, {"external_account_id": "ch2", "brand_id": o.BrandB}}}
	// The token is of the workspace it was read for.
	other := env.NewOwner("other@example.com", nil)
	other.C.Do("POST", apitest.WS(other.WS, "/social-accounts/connect/buffer_ig/finish"), finish).ExpectErr(400, "oauth_state_invalid")
	other.C.Do("POST", apitest.WS(o.WS, "/social-accounts/connect/buffer_ig/finish"), finish).ExpectErr(404, "not_found")
	// Not even for the person who read it, in another workspace of theirs.
	env.Member(other.WS, o.UserID, apitest.RoleManager, nil)
	o.C.Do("POST", apitest.WS(other.WS, "/social-accounts/connect/buffer_ig/finish"), finish).ExpectErr(400, "oauth_state_invalid")

	res = o.C.Do("POST", path+"/finish", finish).Expect(201)
	noSecrets(t, env, res)
	accounts := apitest.Data[[]socialaccounts.AccountDTO](res)
	if len(accounts) != 2 {
		t.Fatalf("accounts = %s", res.Body)
	}
	first := accounts[0]
	if first.Provider != social.BufferIG || first.ExternalAccountID != "ch1" || first.PublishMode != "validate_only" || first.BrandID != o.BrandA ||
		accounts[1].BrandID != o.BrandB || first.NetworkAccountID == nil || *first.NetworkAccountID != "ig-bakery" {
		t.Fatalf("accounts = %s", res.Body)
	}
	var authType, secret string
	if err := env.Pool.QueryRow(context.Background(), "SELECT auth_type, row_to_json(c)::text FROM social_credentials c WHERE social_account_id = $1", first.ID).
		Scan(&authType, &secret); err != nil || authType != socialaccounts.AuthAPIKey || strings.Contains(secret, "SECRET") {
		t.Fatalf("credential = %s %s %v", authType, secret, err)
	}
	cred, err := socialaccounts.LoadCredential(context.Background(), env.Q(), env.Keys, first.ID)
	if err != nil || cred.AccessToken != bufferKey {
		t.Fatalf("stored key: %v", err)
	}

	// A new key: the old one stops working, the same channels are matched by their ids.
	const newKey = "bk-new-SECRET-0123456789"
	fake.Lock(func() { fake.Key = newKey })
	check := apitest.WS(o.WS, "/social-accounts/"+first.ID.String()+"/validate")
	v := o.C.Do("POST", check, nil).Expect(200)
	noSecrets(t, env, v)
	if got := apitest.Data[socialaccounts.ValidationResult](v); got.Valid || got.Account.Status != "needs_reconnect" ||
		got.Account.LastErrorCode == nil || *got.Account.LastErrorCode != buffer.CodeKeyRefused {
		t.Fatalf("validate with a refused key = %s", v.Body)
	}
	found = apitest.Data[bufferCandidates](o.C.Do("POST", path, map[string]any{"brand_id": o.BrandA, "api_key": newKey}).Expect(200))
	if !found.Candidates[0].AlreadyConnected || !found.Candidates[1].AlreadyConnected {
		t.Fatalf("candidates = %+v", found)
	}
	again := apitest.Data[[]socialaccounts.AccountDTO](o.C.Do("POST", path+"/finish", map[string]any{"connection_token": found.ConnectionToken,
		"external_account_ids": []string{"ch1"}}).Expect(201))
	if len(again) != 1 || again[0].ID != first.ID || again[0].Status != "active" || again[0].LastErrorCode != nil {
		t.Fatalf("reconnect = %+v", again)
	}
	if cred, err = socialaccounts.LoadCredential(context.Background(), env.Q(), env.Keys, first.ID); err != nil || cred.AccessToken != newKey {
		t.Fatalf("new key not stored: %v", err)
	}

	// The check of the account reads the channel at Buffer.
	if _, err := env.Pool.Exec(context.Background(), "UPDATE social_accounts SET network_account_id = NULL WHERE id = $1", first.ID); err != nil {
		t.Fatal(err)
	}
	got := apitest.Data[socialaccounts.ValidationResult](o.C.Do("POST", check, nil).Expect(200))
	if !got.Valid || got.Account.NetworkAccountID == nil || *got.Account.NetworkAccountID != "ig-bakery" {
		t.Fatalf("validate = %+v", got)
	}
	fake.Lock(func() { fake.Channels[0].Disconnected = true })
	got = apitest.Data[socialaccounts.ValidationResult](o.C.Do("POST", check, nil).Expect(200))
	if got.Valid || got.Account.Status != "needs_reconnect" || got.Account.LastErrorCode == nil || *got.Account.LastErrorCode != buffer.CodeChannelLost {
		t.Fatalf("validate a disconnected channel = %+v", got)
	}

	var audit []string
	rows, err := env.Pool.Query(context.Background(), "SELECT action FROM audit_logs WHERE workspace_id = $1 AND action LIKE 'social_account.%'", o.WS)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			t.Fatal(err)
		}
		audit = append(audit, a)
	}
	if !slices.Contains(audit, "social_account.connect") || !slices.Contains(audit, "social_account.reconnect") {
		t.Fatalf("audit = %v", audit)
	}
	if strings.Contains(logs.String(), "SECRET") {
		t.Fatalf("the key is in a log: %s", logs)
	}
}
