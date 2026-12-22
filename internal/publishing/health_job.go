package publishing

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

const (
	// healthPerProvider limits the checks of one platform per run (one run every five minutes).
	healthPerProvider = 10
	healthTimeout     = 20 * time.Second
	// healthPauseReason marks the queue pause the health check creates and lifts.
	healthPauseReason = "account_health"
)

// CheckAccounts (job "account_health") asks each platform once a day whether an account can still post (FR-SOC-017).
// An account that cannot is flagged, its managers are told and its scheduled posts are held until it works again.
// Platforms that charge for the check are left out (social.HealthCheckCosts).
func (e *Engine) CheckAccounts(ctx context.Context) error {
	if e.creds == nil {
		return nil
	}
	q := store.New(e.pool)
	if _, err := q.LiftRecoveredHealthPauses(ctx); err != nil {
		return err
	}
	now := e.now()
	if _, err := q.PlanNewHealthChecks(ctx, now); err != nil {
		return err
	}
	ids, err := q.ClaimDueHealthChecks(ctx, store.ClaimDueHealthChecksParams{AtTime: now, Excluded: social.HealthCheckCosts, PerProvider: healthPerProvider})
	if err != nil {
		return err
	}
	var errs []error
	for _, id := range ids {
		if err := e.checkAccount(ctx, id); err != nil {
			errs = append(errs, err) // one broken account must not stop the others
		}
		if ctx.Err() != nil {
			break
		}
	}
	return errors.Join(errs...)
}

func (e *Engine) checkAccount(ctx context.Context, id uuid.UUID) error {
	q := store.New(e.pool)
	acct, err := q.GetSocialAccountByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	provider, ok := e.reg.Get(acct.Provider)
	if !ok {
		return nil
	}
	token, err := e.tokens.Fresh(ctx, provider, id, expiringNow, nil)
	if err != nil || token.Missing {
		return err
	}
	var failure *social.Error
	switch {
	case token.Failure != nil:
		failure = token.Failure
	case token.NeedsReconnect:
		return nil // already flagged; only a person can change that
	default:
		flags := map[string]bool{}
		_ = json.Unmarshal(acct.CapabilityFlags, &flags)
		sa := social.Account{ID: acct.ID.String(), ExternalAccountID: acct.ExternalAccountID, Flags: flags}
		if acct.InstanceUrl != nil {
			sa.InstanceURL = *acct.InstanceUrl
		}
		if acct.Username != nil {
			sa.Username = *acct.Username
		}
		vctx, cancel := context.WithTimeout(ctx, healthTimeout)
		_, verr := provider.ValidateAccount(vctx, token.Credential, sa)
		cancel()
		if verr != nil {
			failure = social.AsError(verr)
		}
	}
	return e.recordHealth(ctx, acct, failure)
}

func (e *Engine) recordHealth(ctx context.Context, acct store.SocialAccount, failure *social.Error) error {
	now := e.now()
	status, code := "active", (*string)(nil)
	var until *time.Time
	if failure != nil {
		switch failure.Kind {
		case social.AuthExpired:
			status = "needs_reconnect"
		case social.Permanent:
			status = "error"
		case social.RateLimited:
			status = "rate_limited"
			if failure.RetryAfter > 0 {
				t := now.Add(failure.RetryAfter)
				until = &t
			}
		default:
			return nil // the platform did not answer properly: ask again tomorrow
		}
		code = &failure.Code
	}
	return pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.UpdateSocialAccountStatus(ctx, store.UpdateSocialAccountStatusParams{Status: status, LastErrorCode: code, RateLimitedUntil: until,
			LastValidatedAt: &now, ID: acct.ID}); err != nil {
			return err
		}
		broken := status == "needs_reconnect" || status == "error"
		if broken {
			if err := e.holdAccount(ctx, q, acct); err != nil {
				return err
			}
		} else if status == "active" {
			if _, err := q.LiftRecoveredHealthPauses(ctx); err != nil {
				return err
			}
		}
		if status == acct.Status || status == "rate_limited" {
			return nil
		}
		if broken {
			if notes, ok := e.notifier.(tokenNotifier); ok {
				if _, err := notes.AccountDisconnected(ctx, q, acct.WorkspaceID, acct.BrandID, acct.ID, acct.DisplayName, string(failure.Kind)); err != nil {
					return err
				}
			}
		}
		return audit.Record(ctx, q, "", audit.Entry{WorkspaceID: &acct.WorkspaceID, BrandID: &acct.BrandID, Action: "social_account.health",
			TargetType: "social_account", TargetID: acct.ID.String(), Metadata: map[string]any{"status": status}})
	})
}

// holdAccount pauses the account's queue, so that posts wait instead of failing.
func (e *Engine) holdAccount(ctx context.Context, q *store.Queries, acct store.SocialAccount) error {
	held, err := q.HasHealthPause(ctx, acct.ID)
	if err != nil || held {
		return err
	}
	_, err = q.CreateQueuePause(ctx, store.CreateQueuePauseParams{WorkspaceID: acct.WorkspaceID, BrandID: &acct.BrandID, SocialAccountID: &acct.ID,
		Reason: healthPauseReason, PausedByType: "system"})
	return err
}
