package analytics

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

// minTokenLifetime is the remaining lifetime a token needs for one fetch.
const minTokenLifetime = 2 * time.Minute

// SharedCredentials gets credentials through the publishing engine's locked refresh, the only place that may renew a
// token: refresh tokens of some platforms are single use. Pass engine.Tokens() and the provider registry.
func SharedCredentials(pool *pgxpool.Pool, tokens *publishing.TokenRefresher, registry *social.Registry) Credentials {
	return func(ctx context.Context, accountID uuid.UUID) (social.Credential, error) {
		acct, err := store.New(pool).GetSocialAccountByID(ctx, accountID)
		if err != nil {
			return social.Credential{}, fmt.Errorf("analytics: load account: %w", err)
		}
		provider, ok := registry.Get(acct.Provider)
		if !ok {
			return social.Credential{}, errors.New("analytics: provider is not registered")
		}
		res, err := tokens.Fresh(ctx, provider, accountID, minTokenLifetime, nil)
		switch {
		case err != nil:
			return social.Credential{}, err
		case res.Missing || res.NeedsReconnect || res.Failure != nil:
			return social.Credential{}, ErrTokenExpired
		}
		return res.Credential, nil
	}
}
