package buffer

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/buffer/buffertest"
)

func (r *run) connect() (social.Credential, []social.AccountInfo, error) {
	return r.p.Connect(context.Background(), r.s.Key)
}

func TestConnectOffersInstagramChannels(t *testing.T) {
	r := newRun(t)
	personal, other := buffertest.Instagram("ch3", "org1", "me"), buffertest.Instagram("ch4", "org1", "page")
	personal.Type, other.Service = "profile", "facebook"
	r.s.Organizations = []string{"org1", "org2"}
	r.s.Channels = append(r.s.Channels, buffertest.Instagram("ch2", "org2", "cafe"), personal, other)
	cred, accounts, err := r.connect()
	if err != nil || cred.AccessToken != r.s.Key {
		t.Fatal(err)
	}
	// A personal profile is listed, with the reason it cannot be chosen; a channel of another network is not.
	var got []string
	for _, a := range accounts {
		got = append(got, a.ExternalAccountID+" "+a.Unavailable)
	}
	if !slices.Equal(got, []string{"ch1 ", "ch3 " + CodePersonalProfile, "ch2 "}) {
		t.Fatalf("accounts %q", got)
	}
	if accounts[0].Username != "bakery" || accounts[0].NetworkAccountID != "ig-bakery" {
		t.Fatalf("accounts %+v", accounts)
	}
	// The permission checks change nothing and send no file.
	if len(r.s.Posts) != 0 || slices.ContainsFunc(r.s.Uploads, func(u *buffertest.Upload) bool { return len(u.Bytes) > 0 }) || len(r.s.Uploads) != 0 {
		t.Fatalf("connecting created something: %v", r.s.Requests())
	}
}

func TestConnectWithoutInstagramChannel(t *testing.T) {
	r := newRun(t)
	r.s.Channels[0].Service = "facebook"
	_, accounts, err := r.connect()
	if err != nil || len(accounts) != 0 {
		t.Fatal(accounts, err)
	}
}

func TestConnectRefusedKey(t *testing.T) {
	r := newRun(t)
	_, _, err := r.p.Connect(context.Background(), "a wrong key 1234567890")
	wantErr(t, err, social.AuthExpired, CodeKeyRefused)
	if strings.Contains(err.Error(), "a wrong key") {
		t.Fatal("the key is in the error", err)
	}
}

// TestConnectNamesMissingPermissions: Buffer has no query for the permissions of a key, so each one is tried.
func TestConnectNamesMissingPermissions(t *testing.T) {
	for _, missing := range [][]string{
		{"account:read"}, {"posts:read"}, {"posts:write"}, {"assets:read"}, {"assets:write"}, {"posts:write", "assets:write"},
	} {
		r := newRun(t)
		r.s.Missing = missing
		_, _, err := r.connect()
		wantErr(t, err, social.AuthExpired, CodeKeyScope)
		var named interface{ MissingScopes() []string }
		if !errors.As(err, &named) || !slices.Equal(named.MissingScopes(), missing) {
			t.Fatal(missing, err)
		}
		if len(r.s.Posts)+len(r.s.Uploads) != 0 {
			t.Fatal("connecting created something", r.s.Requests())
		}
	}
}

// TestConnectIgnoresOtherAnswersOfTheChecks: only a clear "insufficient scope" refuses a key.
func TestConnectIgnoresOtherAnswersOfTheChecks(t *testing.T) {
	for name, reply := range map[string]buffertest.Reply{
		"unexpected": buffertest.GraphQLError(200, "UNEXPECTED"), "429": {Status: 429}, "400": {Status: 400},
		"500": {Status: 500}, "cut off": {Drop: true}, "forbidden": {Status: 403, Body: `{}`},
	} {
		r := newRun(t)
		r.s.Override = func(op string, _ int) (*buffertest.Reply, bool) {
			switch op {
			case "posts", "assets", "createPost", "upload":
				return &reply, false
			}
			return nil, false
		}
		if _, accounts, err := r.connect(); err != nil || len(accounts) != 1 {
			t.Fatal(name, accounts, err)
		}
	}
}

func TestValidateAccount(t *testing.T) {
	r := newRun(t)
	info, err := r.p.ValidateAccount(context.Background(), r.cred, r.req.Account)
	if err != nil || info.NetworkAccountID != "ig-bakery" || info.Username != "bakery" {
		t.Fatal(info, err)
	}
	for name, change := range map[string]func(){
		"disconnected": func() { r.s.Channels[0].Disconnected = true },
		"locked":       func() { r.s.Channels[0].Disconnected, r.s.Channels[0].Locked = false, true },
		"removed":      func() { r.s.Channels = nil },
	} {
		r.s.Channels = []*buffertest.Channel{buffertest.Instagram("ch1", "org1", "bakery")}
		change()
		_, err := r.p.ValidateAccount(context.Background(), r.cred, r.req.Account)
		if err == nil {
			t.Fatal(name)
		}
		wantErr(t, err, social.AuthExpired, CodeChannelLost)
	}
	r.cred.AccessToken = "another key"
	_, err = r.p.ValidateAccount(context.Background(), r.cred, r.req.Account)
	wantErr(t, err, social.AuthExpired, CodeKeyRefused)
}
