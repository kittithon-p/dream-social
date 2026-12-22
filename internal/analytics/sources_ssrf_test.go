package analytics_test

import (
	"context"
	"errors"
	"testing"

	"github.com/kittithon-p/dream-social/internal/analytics"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
	"github.com/kittithon-p/dream-social/internal/social"
)

// A server address typed by a user must never reach a private or loopback address.
func TestUserSuppliedHostsAreReachedSafely(t *testing.T) {
	sources := analytics.Sources(analytics.SourceConfig{})
	for _, provider := range []string{social.Mastodon, social.Bluesky} {
		acct := social.Account{InstanceURL: "https://127.0.0.1", ExternalAccountID: "1"}
		_, err := sources[provider].Account(context.Background(), social.Credential{AccessToken: "t"}, acct)
		if !errors.Is(err, safehttp.ErrBlocked) {
			t.Errorf("%s: error = %v, want a blocked destination", provider, err)
		}
	}
}
