package analytics

import (
	"context"
	"errors"
	"maps"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/platformapps"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

// minTokenLifetime is the remaining lifetime a token needs for one fetch.
const minTokenLifetime = 2 * time.Minute

// SharedCredentials gets credentials through the publishing engine's locked refresh, the only place that may renew a
// token: refresh tokens of some platforms are single use. Pass engine.Tokens() and the provider registry.
func SharedCredentials(pool *pgxpool.Pool, tokens *publishing.TokenRefresher, apps *platformapps.Resolver) Credentials {
	return func(ctx context.Context, accountID uuid.UUID) (social.Credential, error) {
		res, err := tokens.Fresh(ctx, accountID, minTokenLifetime, nil)
		switch {
		case err != nil:
			return social.Credential{}, err
		case res.NoApp != nil:
			return social.Credential{}, errors.New("analytics: provider is not registered")
		case res.Missing || res.NeedsReconnect || res.Failure != nil:
			return social.Credential{}, ErrTokenExpired
		}
		cred := res.Credential
		if family, _ := platformapps.FamilyOf(res.Provider.Key()); cred.AppID != nil && (family == "meta" || family == "threads") {
			// Graph calls are proved with the secret of the app the token belongs to, not the environment's.
			secret, err := apps.Secret(ctx, store.New(pool), cred.AppID)
			if err != nil {
				return social.Credential{}, err
			}
			extra := maps.Clone(cred.Extra)
			if extra == nil {
				extra = map[string]string{}
			}
			extra[ExtraAppSecret] = secret
			cred.Extra = extra
		}
		return cred, nil
	}
}
