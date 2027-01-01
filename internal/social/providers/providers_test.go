package providers

import (
	"slices"
	"testing"

	"github.com/kittithon-p/dream-social/internal/social"
)

func keys(ps []social.Provider) []string {
	out := make([]string, 0, len(ps))
	for _, p := range ps {
		out = append(out, p.Key())
	}
	return out
}

func TestOnlyConfiguredProviders(t *testing.T) {
	got := keys(FromEnv(map[string]string{"THREADS_APP_ID": "only-id"}, "https://app.example", nil))
	if !slices.Equal(got, []string{social.LineOA, social.Bluesky, social.Mastodon, social.BufferIG}) {
		t.Fatal(got)
	}
}

func TestEveryProviderIsRegistered(t *testing.T) {
	env := map[string]string{"MASTODON_DEFAULT_INSTANCE": "mastodon.example", "META_GRAPH_VERSION": "v27.0"}
	for _, a := range apps {
		env[a.id], env[a.secret] = "id", "secret"
	}
	cfgs := Configs(env, "https://app.example")
	if cfgs[social.Facebook].Version != "v27.0" || cfgs[social.Mastodon].Extra[ExtraDefaultInstance] != "mastodon.example" {
		t.Fatal("settings not read")
	}
	all := All(cfgs, nil)
	if got := keys(all); !slices.Equal(got, social.AllProviders) {
		t.Fatal(got)
	}
	if _, err := social.NewRegistry(false, all...); err != nil {
		t.Fatal(err)
	}
}
