package publishing

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/platform/tracing"
	"github.com/kittithon-p/dream-social/internal/platformapps"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

// TokenRefresher is the only code that refreshes platform tokens. Some refresh tokens work once (X, TikTok, Bluesky),
// so every caller goes through the same credential row lock: whoever waits for it sees the new token and does not
// refresh again.
type TokenRefresher struct {
	pool    *pgxpool.Pool
	creds   CredentialStore
	apps    *platformapps.Resolver
	now     func() time.Time
	timeout time.Duration
}

// NewTokenRefresher builds a refresher; timeout bounds the provider call (15s when zero).
func NewTokenRefresher(pool *pgxpool.Pool, creds CredentialStore, apps *platformapps.Resolver, timeout time.Duration) *TokenRefresher {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	return &TokenRefresher{pool: pool, creds: creds, apps: apps, now: time.Now, timeout: timeout}
}

// FreshToken is what Fresh found.
type FreshToken struct {
	Credential social.Credential // the usable credential (the stored one when nothing was refreshed)
	Refreshed  bool
	Missing    bool // the account has no credential
	// NeedsReconnect: the account was already flagged (nothing is refreshed then) or this refresh was rejected.
	NeedsReconnect bool
	// Provider is the adapter of the app the token was issued to: use the two together.
	Provider social.Provider
	// NoApp says why there is no adapter (platformapps.ErrNotConfigured or ErrUnusable).
	NoApp   error
	Failure *social.Error // the refresh was attempted and failed; already recorded
}

// expiringNow is the margin inside which even a token the platform cannot renew by itself is handed to Refresh, so
// that the account is flagged for reconnection.
const expiringNow = 5 * time.Minute

// selfRenewing reports whether Refresh can produce a new token from what is stored.
func selfRenewing(provider string, hasRefreshToken bool) bool {
	// Threads renews the access token itself; LINE issues tokens from the channel secret.
	return hasRefreshToken || provider == social.Threads || provider == social.LineOA
}

// Fresh returns the account's credential, refreshing it first when it expires within minTTL. inTx (optional) runs in
// the same transaction, while the row lock is held. A refresh failure is not an error: it is reported in the result
// after being recorded. The work is not cancelled with ctx, so a rotated token is never lost half way.
func (t *TokenRefresher) Fresh(ctx context.Context, accountID uuid.UUID, minTTL time.Duration,
	inTx func(ctx context.Context, tx pgx.Tx, res FreshToken) error) (FreshToken, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), t.timeout+30*time.Second)
	defer cancel()
	var res FreshToken
	err := pgx.BeginFunc(ctx, t.pool, func(tx pgx.Tx) error {
		res = FreshToken{}
		q := store.New(tx)
		row, err := q.LockSocialCredential(ctx, accountID)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			res.Missing = true
			acct, err := q.GetSocialAccountByID(ctx, accountID)
			if err != nil {
				return err
			}
			if res.Provider, res.NoApp = t.apps.For(ctx, q, acct.Provider, acct.WorkspaceID, nil); res.NoApp != nil && !noApp(res.NoApp) {
				return res.NoApp
			}
		case err != nil:
			return err
		default:
			if err := t.refreshLocked(ctx, q, row, minTTL, &res); err != nil {
				return err
			}
		}
		if inTx != nil {
			return inTx(ctx, tx, res)
		}
		return nil
	})
	return res, err
}

// appRefused says the platform refused the app's keys, not the person's login (RFC 6749 §5.2).
func appRefused(code string) bool { return code == "invalid_client" || code == "unauthorized_client" }

// noApp tells an answer about the app from a failure to find out.
func noApp(err error) bool {
	return errors.Is(err, platformapps.ErrNotConfigured) || errors.Is(err, platformapps.ErrUnusable)
}

func (t *TokenRefresher) refreshLocked(ctx context.Context, q *store.Queries, row store.SocialCredential, minTTL time.Duration, res *FreshToken) error {
	acct, err := q.GetSocialAccountByID(ctx, row.SocialAccountID)
	if err != nil {
		return err
	}
	cred, err := t.creds.LoadCredential(ctx, q, acct.ID)
	if err != nil {
		return err
	}
	res.Credential = cred
	// The adapter is read with the token, under the same lock: a reconnect cannot change one without the other.
	provider, err := t.apps.For(ctx, q, acct.Provider, acct.WorkspaceID, row.PlatformAppID)
	if err != nil {
		if !noApp(err) {
			return err
		}
		res.NoApp = err
		return nil
	}
	res.Provider = provider
	if acct.Status == "needs_reconnect" || acct.Status == "disabled" {
		res.NeedsReconnect = true
		return nil
	}
	ref, ok := provider.(social.Refresher)
	now := t.now()
	if !ok || !cred.NeedsRefresh(now, minTTL) {
		return nil
	}
	if !selfRenewing(provider.Key(), cred.RefreshToken != "") && !cred.NeedsRefresh(now, expiringNow) {
		return nil // still valid and only a person can replace it
	}
	rctx, cancel := context.WithTimeout(ctx, t.timeout)
	rctx, span := tracing.Start(rctx, "provider.refresh")
	next, rerr := ref.Refresh(rctx, cred)
	failStep(span, rerr)
	span.End()
	cancel()
	if rerr == nil {
		next.AppID = cred.AppID
		if err := t.creds.SaveCredential(ctx, q, acct.WorkspaceID, acct.ID, row.AuthType, next); err != nil {
			return err
		}
		res.Credential, res.Refreshed = next, true
		return nil
	}
	res.Failure = social.AsError(rerr)
	if err := q.RecordCredentialRefreshFailure(ctx, acct.ID); err != nil {
		return err
	}
	// The keys of a stored app were refused: the login is fine, and saving the right secret brings the account back.
	if cred.AppID != nil && appRefused(res.Failure.Code) {
		res.NeedsReconnect = true
		return MarkNeedsReconnect(ctx, q, acct.ID, CodeAppUnusable)
	}
	// A refused grant is certain. Another refusal (a wrong app secret, a retired address) is left to the health check,
	// which asks twice and looks at the other accounts of the platform.
	if res.Failure.Kind == social.AuthExpired {
		res.NeedsReconnect = true
		return MarkNeedsReconnect(ctx, q, acct.ID, CodeAuthExpired)
	}
	return nil
}

// Invalidate marks the stored access token as expired after the platform rejected it, so the next Fresh renews it.
// Nothing happens when the stored token is already a different one.
func (t *TokenRefresher) Invalidate(ctx context.Context, accountID uuid.UUID, rejected string) error {
	return pgx.BeginFunc(ctx, t.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		row, err := q.LockSocialCredential(ctx, accountID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		cred, err := t.creds.LoadCredential(ctx, q, accountID)
		if err != nil || cred.AccessToken != rejected {
			return err
		}
		now := t.now()
		cred.ExpiresAt = &now
		return t.creds.SaveCredential(ctx, q, row.WorkspaceID, accountID, row.AuthType, cred)
	})
}
