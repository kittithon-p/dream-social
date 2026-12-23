package publishing

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/platformapps"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

const (
	// healthPerProvider limits the checks of one platform per run (one run every five minutes).
	healthPerProvider = 10
	healthTimeout     = 20 * time.Second
	// healthPauseReason marks the queue pause the health check creates and lifts.
	healthPauseReason = "account_health"
	// healthRetry is when a first refusal is asked about again.
	healthRetry = 30 * time.Minute
	// A platform is taken to be at fault, and no account is flagged, when at least outageAccounts of its accounts failed
	// within outageWindow and hardly any worked.
	outageWindow   = 2 * time.Hour
	outageAccounts = 3
)

// CheckAccounts (job "account_health") asks each platform once a day whether an account can still post (FR-SOC-017).
// An account that cannot is flagged, its managers are told and its scheduled posts are held until it works again.
// Platforms that charge for the check are left out (social.HealthCheckCosts).
func (e *Engine) CheckAccounts(ctx context.Context) error {
	if e.creds == nil {
		return nil
	}
	var errs []error
	if err := e.ResumeRecoveredAccounts(ctx); err != nil {
		errs = append(errs, err) // the checks go on
	}
	q := store.New(e.pool)
	now := e.now()
	if _, err := q.PlanNewHealthChecks(ctx, now); err != nil {
		return err
	}
	ids, err := q.ClaimDueHealthChecks(ctx, store.ClaimDueHealthChecksParams{AtTime: now, Excluded: social.HealthCheckCosts, PerProvider: healthPerProvider})
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := e.checkAccount(ctx, id); err != nil {
			errs = append(errs, err) // one broken account must not stop the others
		}
		if ctx.Err() != nil {
			break
		}
	}
	if err := e.ResumeRecoveredAccounts(ctx); err != nil {
		errs = append(errs, err)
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
	token, err := e.tokens.Fresh(ctx, id, expiringNow, nil)
	if err != nil || token.Missing || errors.Is(token.NoApp, platformapps.ErrNotConfigured) {
		return err
	}
	if token.NoApp != nil { // the account's own app cannot be used: only a new connection helps
		if acct.Status == "needs_reconnect" {
			return nil
		}
		return pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error {
			q := store.New(tx)
			if err := MarkNeedsReconnect(ctx, q, acct.ID, CodeAppUnusable); err != nil {
				return err
			}
			return e.announceBroken(ctx, q, acct, "needs_reconnect", social.AuthExpired)
		})
	}
	provider := token.Provider
	if token.NeedsReconnect {
		// Only a person can change that. A refresh refused just now has flagged and held the account: tell them.
		if acct.Status == "needs_reconnect" {
			return nil
		}
		return pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error {
			return e.announceBroken(ctx, store.New(tx), acct, "needs_reconnect", social.AuthExpired)
		})
	}
	failure := token.Failure
	if failure == nil {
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
	return e.recordHealth(ctx, acct, token.Credential.AccessToken, failure)
}

// recordHealth stores the answer about the account as it was checked: an answer about a connection that was replaced
// or deleted meanwhile is dropped.
func (e *Engine) recordHealth(ctx context.Context, checked store.SocialAccount, usedToken string, failure *social.Error) error {
	now := e.now()
	return pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.LockSocialCredential(ctx, checked.ID); err != nil {
			return ignoreNoRows(err)
		}
		acct, err := q.LockSocialAccount(ctx, checked.ID)
		if err != nil {
			return ignoreNoRows(err)
		}
		cred, err := e.creds.LoadCredential(ctx, q, acct.ID)
		if err != nil || cred.AccessToken != usedToken || acct.Status == "needs_reconnect" || acct.Status == "disabled" {
			return err
		}
		if failure != nil && failure.Kind != social.AuthExpired && failure.Kind != social.Permanent {
			if failure.Kind != social.RateLimited {
				return nil // the platform did not answer properly: ask again tomorrow
			}
			var until *time.Time
			if failure.RetryAfter > 0 {
				t := now.Add(failure.RetryAfter)
				until = &t
			}
			return q.UpdateSocialAccountStatus(ctx, store.UpdateSocialAccountStatusParams{Status: "rate_limited", LastErrorCode: &failure.Code,
				RateLimitedUntil: until, LastValidatedAt: &now, ID: acct.ID})
		}
		if failure != nil {
			return e.recordRefusal(ctx, q, acct, failure)
		}
		if err := q.ClearHealthFailures(ctx, acct.ID); err != nil {
			return err
		}
		// A rate limit the publisher set meanwhile stays.
		status, code, until := "active", (*string)(nil), (*time.Time)(nil)
		if acct.RateLimitedUntil != nil && acct.RateLimitedUntil.After(now) {
			status, code, until = acct.Status, acct.LastErrorCode, acct.RateLimitedUntil
		}
		if err := q.UpdateSocialAccountStatus(ctx, store.UpdateSocialAccountStatusParams{Status: status, LastErrorCode: code, RateLimitedUntil: until,
			LastValidatedAt: &now, ID: acct.ID}); err != nil {
			return err
		}
		if acct.Status == "error" && status == "active" {
			return auditHealth(ctx, q, acct, status)
		}
		return nil
	})
}

// recordRefusal acts on the second refusal in a row, and not at all when the whole platform refuses.
func (e *Engine) recordRefusal(ctx context.Context, q *store.Queries, acct store.SocialAccount, failure *social.Error) error {
	now := e.now()
	n, err := q.RecordHealthFailure(ctx, store.RecordHealthFailureParams{AtTime: now, RetryAt: now.Add(healthRetry), ID: acct.ID})
	if err != nil {
		return err
	}
	if n < 2 {
		_, err = q.AskOtherAccountsSoon(ctx, store.AskOtherAccountsSoonParams{AtTime: now, Since: now.Add(-outageWindow), Provider: acct.Provider, ID: acct.ID})
		return err
	}
	platform, err := q.HealthOfProvider(ctx, store.HealthOfProviderParams{Since: now.Add(-outageWindow), Provider: acct.Provider})
	if err != nil {
		return err
	}
	if platform.Failing >= outageAccounts && platform.Failing >= 4*platform.Working {
		if _, told := e.outages.LoadOrStore(acct.Provider+now.Format(time.DateOnly), true); !told {
			e.log.ErrorContext(ctx, "account health: a platform refuses most accounts, none is flagged; check the platform app and API version",
				"provider", acct.Provider, "failing", platform.Failing, "working", platform.Working, "code", failure.Code)
		}
		return nil
	}
	status := "error"
	if failure.Kind == social.AuthExpired {
		status = "needs_reconnect"
	}
	if status == "needs_reconnect" {
		err = MarkNeedsReconnect(ctx, q, acct.ID, failure.Code)
	} else {
		if err = q.UpdateSocialAccountStatus(ctx, store.UpdateSocialAccountStatusParams{Status: status, LastErrorCode: &failure.Code,
			LastValidatedAt: &now, ID: acct.ID}); err == nil {
			err = holdAccount(ctx, q, acct)
		}
	}
	if err != nil || status == acct.Status {
		return err
	}
	return e.announceBroken(ctx, q, acct, status, failure.Kind)
}

// announceBroken tells the account's managers once and records the change.
func (e *Engine) announceBroken(ctx context.Context, q *store.Queries, acct store.SocialAccount, status string, kind social.ErrorKind) error {
	if notes, ok := e.notifier.(tokenNotifier); ok {
		if _, err := notes.AccountDisconnected(ctx, q, acct.WorkspaceID, acct.BrandID, acct.ID, acct.DisplayName, string(kind)); err != nil {
			return err
		}
	}
	return auditHealth(ctx, q, acct, status)
}

func auditHealth(ctx context.Context, q *store.Queries, acct store.SocialAccount, status string) error {
	return audit.Record(ctx, q, "", audit.Entry{WorkspaceID: &acct.WorkspaceID, BrandID: &acct.BrandID, Action: "social_account.health",
		TargetType: "social_account", TargetID: acct.ID.String(), Metadata: map[string]any{"status": status}})
}

func ignoreNoRows(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	return err
}

// ResumeRecoveredAccounts ends the pauses of accounts that work again and reschedules what they held, by the posting
// rules, in one transaction per pause: one that cannot be resumed does not keep the others waiting.
func (e *Engine) ResumeRecoveredAccounts(ctx context.Context) error {
	ids, err := store.New(e.pool).ListRecoveredHealthPauses(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, id := range ids {
		if err := pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error {
			q := store.New(tx)
			p, err := q.EndRecoveredHealthPause(ctx, id)
			if err != nil {
				return ignoreNoRows(err)
			}
			p.ResumedAt = nil // the scope match below ignores pauses that are already over
			_, err = e.applyResume(ctx, q, p, true)
			return err
		}); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// flagRefused marks the account for reconnection when the refused token is still the one it uses: a person may have
// connected it anew while the post was being sent.
func (e *Engine) flagRefused(ctx context.Context, accountID uuid.UUID, refused string) error {
	return pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.LockSocialCredential(ctx, accountID); err != nil {
			return ignoreNoRows(err)
		}
		cred, err := e.creds.LoadCredential(ctx, q, accountID)
		if err != nil || cred.AccessToken != refused {
			return err
		}
		return MarkNeedsReconnect(ctx, q, accountID, CodeAuthExpired)
	})
}

// MarkNeedsReconnect is the one way an account is flagged for reconnection: the flag and the hold on its posts are
// written in the caller's transaction, wherever the refusal was seen.
func MarkNeedsReconnect(ctx context.Context, q *store.Queries, accountID uuid.UUID, code string) error {
	if err := q.UpdateSocialAccountStatus(ctx, store.UpdateSocialAccountStatusParams{Status: "needs_reconnect", LastErrorCode: &code, ID: accountID}); err != nil {
		return err
	}
	acct, err := q.GetSocialAccountByID(ctx, accountID)
	if err != nil {
		return ignoreNoRows(err)
	}
	return holdAccount(ctx, q, acct)
}

// holdAccount pauses the account's queue, so that posts wait instead of failing.
func holdAccount(ctx context.Context, q *store.Queries, acct store.SocialAccount) error {
	held, err := q.HasHealthPause(ctx, acct.ID)
	if err != nil || held {
		return err
	}
	_, err = q.CreateQueuePause(ctx, store.CreateQueuePauseParams{WorkspaceID: acct.WorkspaceID, BrandID: &acct.BrandID, SocialAccountID: &acct.ID,
		Reason: healthPauseReason, PausedByType: "system"})
	return err
}
