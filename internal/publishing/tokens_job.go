package publishing

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/store"
)

const (
	// tokenHorizon is how long before expiry tokens are renewed and people are warned (docs/ARCHITECTURE.md §8).
	tokenHorizon = 7 * 24 * time.Hour
	// tokenRefreshEvery spaces background refreshes of one credential. Short-lived tokens are renewed once a day, which
	// keeps their refresh token alive on accounts that post nothing.
	tokenRefreshEvery = 24 * time.Hour
	// tokenFailuresToWarn is how many failed background refreshes make a temporary problem worth a person's attention.
	tokenFailuresToWarn = 3
)

// tokenNotifier is the part of *notify.Notifier the token job uses.
type tokenNotifier interface {
	TokenExpiring(ctx context.Context, q *store.Queries, workspaceID, brandID, accountID uuid.UUID, accountName, provider string, expiresAt time.Time, daysBefore int) (int, error)
	AccountDisconnected(ctx context.Context, q *store.Queries, workspaceID, brandID, accountID uuid.UUID, accountName, reason string) (int, error)
}

// MaintainTokens (hourly job "token_refresh") renews credentials that expire within seven days and warns account
// managers, 7 days and 1 day ahead, about those only a person can renew.
func (e *Engine) MaintainTokens(ctx context.Context) error {
	if e.creds == nil {
		return nil
	}
	before := e.now().Add(tokenHorizon)
	rows, err := store.New(e.pool).ListExpiringCredentials(ctx, store.ListExpiringCredentialsParams{Before: &before, RowLimit: 1000})
	if err != nil {
		return err
	}
	var errs []error
	for _, row := range rows {
		if err := e.maintainToken(ctx, row.SocialAccountID); err != nil {
			errs = append(errs, err) // one broken account must not stop the others
		}
		if ctx.Err() != nil {
			break
		}
	}
	return errors.Join(errs...)
}

func (e *Engine) maintainToken(ctx context.Context, accountID uuid.UUID) error {
	q := store.New(e.pool)
	acct, err := q.GetSocialAccountByID(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	row, err := q.GetSocialCredential(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	now := e.now()
	renews := e.apps.CanRefresh(acct.Provider) && selfRenewing(acct.Provider, row.RefreshTokenEnc != nil)
	// An app that cannot be used renews nothing: the people are warned that the token ends.
	if renews {
		if _, err := e.apps.For(ctx, q, acct.Provider, acct.WorkspaceID, row.PlatformAppID); noApp(err) {
			renews = false
		} else if err != nil {
			return err
		}
	}
	notes, _ := e.notifier.(tokenNotifier)
	rejected := false
	due := row.ExpiresAt != nil && row.ExpiresAt.Before(now.Add(tokenHorizon)) &&
		(row.LastRefreshedAt == nil || now.Sub(*row.LastRefreshedAt) >= tokenRefreshEvery)
	if renews && due && acct.Status != "needs_reconnect" {
		res, err := e.tokens.Fresh(ctx, accountID, tokenHorizon, func(ctx context.Context, tx pgx.Tx, res FreshToken) error {
			if res.Failure == nil || !res.NeedsReconnect || notes == nil {
				return nil
			}
			_, err := notes.AccountDisconnected(ctx, store.New(tx), acct.WorkspaceID, acct.BrandID, acct.ID, acct.DisplayName, msgAuthExpired)
			return err
		})
		if err != nil {
			return err
		}
		rejected = res.NeedsReconnect
		if row, err = q.GetSocialCredential(ctx, accountID); err != nil {
			return err
		}
	}
	if notes == nil {
		return nil
	}
	soon := func(t *time.Time) bool { return t != nil && t.After(now) && !t.After(now.Add(tokenHorizon)) }
	var deadline *time.Time
	switch {
	case !renews:
		deadline = row.ExpiresAt
	case soon(row.RefreshExpiresAt):
		deadline = row.RefreshExpiresAt // renewing did not extend it: only reconnecting will
	case rejected || acct.Status == "needs_reconnect" || row.RefreshFailures >= tokenFailuresToWarn:
		deadline = row.ExpiresAt
	}
	if !soon(deadline) {
		return nil
	}
	days := 7
	if deadline.Sub(now) <= 24*time.Hour {
		days = 1
	}
	sent, err := q.TokenExpiryNotified(ctx, store.TokenExpiryNotifiedParams{WorkspaceID: acct.WorkspaceID, SocialAccountID: acct.ID.String(),
		ExpiryDate: notify.ExpiryDate(*deadline), DaysBefore: strconv.Itoa(days)})
	if err != nil || sent {
		return err
	}
	return pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error {
		_, err := notes.TokenExpiring(ctx, store.New(tx), acct.WorkspaceID, acct.BrandID, acct.ID, acct.DisplayName, acct.Provider, *deadline, days)
		return err
	})
}
