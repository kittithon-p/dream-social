package publishing

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/config"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/scheduler"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

// OptionsFrom maps the application config: ALLOW_REAL_PUBLISHING, PUBLISH_TIMEOUT, PUBLISH_VIDEO_TIMEOUT,
// PUBLISH_MAX_ATTEMPTS and PUBLISHING_LOG_RETENTION.
func OptionsFrom(c config.PublishingConfig) Options {
	return Options{RealPublishingEnabled: c.AllowRealPublishing, Timeout: c.Timeout, VideoTimeout: c.VideoTimeout, MaxAttempts: c.MaxAttempts,
		LogRetention: c.LogRetention, OverdueAfter: c.OverdueAfter}
}

// CredentialFuncs adapts package-level credential functions such as socialaccounts.LoadCredential/SaveCredential.
type CredentialFuncs struct {
	Keys *security.Keyring
	Load func(ctx context.Context, q *store.Queries, keys *security.Keyring, accountID uuid.UUID) (social.Credential, error)
	Save func(ctx context.Context, q *store.Queries, keys *security.Keyring, workspaceID, accountID uuid.UUID, authType string, c social.Credential) error
}

// LoadCredential implements CredentialStore.
func (c CredentialFuncs) LoadCredential(ctx context.Context, q *store.Queries, accountID uuid.UUID) (social.Credential, error) {
	return c.Load(ctx, q, c.Keys, accountID)
}

// SaveCredential implements CredentialStore.
func (c CredentialFuncs) SaveCredential(ctx context.Context, q *store.Queries, workspaceID, accountID uuid.UUID, authType string, cred social.Credential) error {
	return c.Save(ctx, q, c.Keys, workspaceID, accountID, authType, cred)
}

// Periodic registers the engine's scheduler jobs, each under its own advisory lock: dispatch every second, stale-job
// recovery every 30s, expired queue-pause resume every minute and publishing-log retention hourly.
func (e *Engine) Periodic(s *scheduler.Scheduler, queue Enqueuer) {
	// Renews tokens before they expire and warns about those only a person can renew.
	s.Every("token_refresh", time.Hour, e.MaintainTokens)
	s.Every("account_health", 5*time.Minute, e.CheckAccounts)
	s.Every("overdue_notice", 5*time.Minute, e.NotifyOverdue)
	// Each account has one job out at a time (ClaimDueJobs), so this interval is also how soon the next post of a
	// backlog follows the one before.
	s.Every("publishing_dispatch", time.Second, func(ctx context.Context) error {
		_, err := e.Dispatch(ctx, queue)
		return err
	})
	s.Every("publishing_recover_stale", 30*time.Second, func(ctx context.Context) error {
		_, err := e.RecoverStale(ctx)
		return err
	})
	s.Every("queue_pause_resume", time.Minute, func(ctx context.Context) error {
		n, err := e.ResumeExpiredPauses(ctx)
		if n > 0 {
			e.log.InfoContext(ctx, "resumed expired queue pauses", "targets", n)
		}
		return err
	})
	s.Every("publishing_log_retention", time.Hour, func(ctx context.Context) error {
		n, err := e.CleanupLogs(ctx)
		if n > 0 {
			e.log.InfoContext(ctx, "publishing log retention", "deleted", n)
		}
		return err
	})
}
