// Package providers builds the real platform adapters from the environment (see README.md).
package providers

import (
	"net/http"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
	"github.com/kittithon-p/dream-social/internal/social/bluesky"
	"github.com/kittithon-p/dream-social/internal/social/buffer"
	"github.com/kittithon-p/dream-social/internal/social/facebook"
	"github.com/kittithon-p/dream-social/internal/social/googlebusiness"
	"github.com/kittithon-p/dream-social/internal/social/instagram"
	"github.com/kittithon-p/dream-social/internal/social/lineoa"
	"github.com/kittithon-p/dream-social/internal/social/linkedin"
	"github.com/kittithon-p/dream-social/internal/social/mastodon"
	"github.com/kittithon-p/dream-social/internal/social/pinterest"
	"github.com/kittithon-p/dream-social/internal/social/threads"
	"github.com/kittithon-p/dream-social/internal/social/tiktok"
	"github.com/kittithon-p/dream-social/internal/social/x"
	"github.com/kittithon-p/dream-social/internal/social/youtube"
)

// ExtraDefaultInstance is the Config.Extra key of the Mastodon server suggested when connecting an account.
const ExtraDefaultInstance = "default_instance"

// app names the environment keys of one provider's app credentials.
type app struct{ provider, id, secret, version string }

var apps = []app{
	{social.Facebook, "META_APP_ID", "META_APP_SECRET", "META_GRAPH_VERSION"},
	{social.Instagram, "META_APP_ID", "META_APP_SECRET", "META_GRAPH_VERSION"},
	{social.Threads, "THREADS_APP_ID", "THREADS_APP_SECRET", ""},
	{social.X, "X_CLIENT_ID", "X_CLIENT_SECRET", ""},
	{social.TikTok, "TIKTOK_CLIENT_KEY", "TIKTOK_CLIENT_SECRET", ""},
	{social.YouTube, "YOUTUBE_CLIENT_ID", "YOUTUBE_CLIENT_SECRET", ""},
	{social.LinkedIn, "LINKEDIN_CLIENT_ID", "LINKEDIN_CLIENT_SECRET", "LINKEDIN_VERSION"},
	{social.Pinterest, "PINTEREST_APP_ID", "PINTEREST_APP_SECRET", ""},
	{social.GoogleBusiness, "GBP_CLIENT_ID", "GBP_CLIENT_SECRET", ""},
}

// Configs reads the adapter configuration per provider key. A provider whose app id or secret is missing has no entry,
// except LINE, Bluesky, Mastodon and the Buffer channel, which need no app keys.
func Configs(env map[string]string, appURL string) map[string]adapterkit.Config {
	out := map[string]adapterkit.Config{
		social.LineOA:   {RedirectBase: appURL},
		social.Bluesky:  {RedirectBase: appURL},
		social.Mastodon: {RedirectBase: appURL, Extra: map[string]string{ExtraDefaultInstance: env["MASTODON_DEFAULT_INSTANCE"]}},
		social.BufferIG: {RedirectBase: appURL},
	}
	for _, a := range apps {
		if env[a.id] == "" || env[a.secret] == "" {
			continue
		}
		out[a.provider] = adapterkit.Config{ClientID: env[a.id], ClientSecret: env[a.secret], Version: env[a.version], RedirectBase: appURL}
	}
	return out
}

// All builds one adapter per configuration, in social.AllProviders order. A nil client gives every adapter its own
// default; Bluesky and Mastodon always use the SSRF-safe client because their hosts come from users.
func All(cfgs map[string]adapterkit.Config, client *http.Client) []social.Provider {
	build := map[string]func(adapterkit.Config) social.Provider{
		social.Facebook:       func(c adapterkit.Config) social.Provider { return facebook.New(c, client) },
		social.Instagram:      func(c adapterkit.Config) social.Provider { return instagram.New(c, client) },
		social.Threads:        func(c adapterkit.Config) social.Provider { return threads.New(c, client) },
		social.X:              func(c adapterkit.Config) social.Provider { return x.New(c, client) },
		social.TikTok:         func(c adapterkit.Config) social.Provider { return tiktok.New(c, client) },
		social.YouTube:        func(c adapterkit.Config) social.Provider { return youtube.New(c, client) },
		social.LinkedIn:       func(c adapterkit.Config) social.Provider { return linkedin.New(c, client) },
		social.Pinterest:      func(c adapterkit.Config) social.Provider { return pinterest.New(c, client) },
		social.LineOA:         func(c adapterkit.Config) social.Provider { return lineoa.New(c, client) },
		social.GoogleBusiness: func(c adapterkit.Config) social.Provider { return googlebusiness.New(c, client) },
		social.Bluesky:        func(c adapterkit.Config) social.Provider { return bluesky.New(c) },
		social.Mastodon:       func(c adapterkit.Config) social.Provider { return mastodon.New(c) },
		social.BufferIG:       func(c adapterkit.Config) social.Provider { return buffer.New(social.BufferIG, c, client) },
	}
	var out []social.Provider
	for _, key := range social.AllProviders {
		if cfg, ok := cfgs[key]; ok {
			out = append(out, build[key](cfg))
		}
	}
	return out
}

// FromEnv is All(Configs(env, appURL), client).
func FromEnv(env map[string]string, appURL string, client *http.Client) []social.Provider {
	return All(Configs(env, appURL), client)
}
