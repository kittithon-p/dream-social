package app

import (
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/billing"
	"github.com/kittithon-p/dream-social/internal/config"
	"github.com/kittithon-p/dream-social/internal/notify"
)

// BillingService is nil unless BILLING_PROVIDER is set.
func BillingService(cfg *config.Config, pool *pgxpool.Pool, n *notify.Notifier, log *slog.Logger) *billing.Service {
	if cfg.Billing.Provider != "stripe" {
		return nil
	}
	return &billing.Service{Pool: pool, Notifier: n, AppURL: cfg.AppURL.String(), Grace: time.Duration(cfg.Billing.GraceDays) * 24 * time.Hour, Log: log,
		Provider: &billing.Stripe{SecretKey: cfg.Billing.SecretKey, WebhookSecret: cfg.Billing.WebhookSecret}}
}
