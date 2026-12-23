package app

import (
	"context"
	"fmt"

	"github.com/kittithon-p/dream-social/internal/ai"
	"github.com/kittithon-p/dream-social/internal/analytics"
	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/automation"
	"github.com/kittithon-p/dream-social/internal/billing"
	"github.com/kittithon-p/dream-social/internal/integrations"
	"github.com/kittithon-p/dream-social/internal/media"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/platform/storage"
	"github.com/kittithon-p/dream-social/internal/platformapps"
	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/series"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/mock"
	"github.com/kittithon-p/dream-social/internal/social/pricing"
	"github.com/kittithon-p/dream-social/internal/social/providers"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/tcas"
)

// Content bundles the Phase 2 services shared by api, worker and scheduler so every binary builds them identically.
type Content struct {
	Storage  storage.Storage
	Registry *social.Registry
	// Apps picks adapters by the platform app of an account; keys entered in the web app take effect at once.
	Apps     *platformapps.Resolver
	Media    *media.Service
	Notifier *notify.Notifier
	Engine   *publishing.Engine
	// Integrations receives CMS webhooks, polls RSS and keeps posts in step with their source articles.
	Integrations *integrations.Service
	TCAS         *tcas.Service // nil unless ENABLE_TCAS=true
	Collector    *analytics.Collector
	AI           *ai.Service
	Automation   *automation.Service
	Series       *series.Service
	Billing      *billing.Service // nil unless BILLING_PROVIDER is set
}

// realProviders builds the platform adapters whose app settings are present. LINE, Bluesky and Mastodon need no app keys, so
// they are always registered. Registration does not allow posting: the publishing engine still requires
// ALLOW_REAL_PUBLISHING=true and publish_mode=live on the account.
func realProviders(rt *Runtime) []social.Provider {
	return providers.FromEnv(rt.Cfg.Providers, rt.Cfg.AppURL.String(), nil)
}

// BuildContent opens media storage and builds the provider registry, notifier, media service and publishing engine.
// The mock provider is registered only when ALLOW_MOCK_PROVIDER is true (never in production: config refuses it).
func (rt *Runtime) BuildContent(ctx context.Context) (*Content, error) {
	st, err := media.OpenStorage(ctx, rt.Cfg.Media, rt.Cfg.AppURL.String(), storage.DeriveSigningKey(rt.Cfg.EncryptionKeys[rt.Cfg.EncryptionActiveKey]))
	if err != nil {
		return nil, fmt.Errorf("media storage: %w", err)
	}
	adapters := realProviders(rt)
	if rt.Cfg.Publishing.AllowMockProvider {
		adapters = append(adapters, mock.New())
	}
	reg, err := social.NewRegistry(rt.Cfg.Publishing.AllowMockProvider, adapters...)
	if err != nil {
		return nil, err
	}
	n := notify.New(rt.Pool, rt.Keys, rt.Cfg.AppURL.String(), true)
	mediaSvc := media.New(rt.Pool, st, media.ConfigFrom(rt.Cfg.Media), nil, rt.Log)
	guard := PlanGuard(rt.Cfg)
	if err := checkPlans(ctx, store.New(rt.Pool), guard); err != nil {
		return nil, err
	}
	mediaSvc.Plans = guard
	p := rt.Cfg.Publishing
	prices, err := pricing.Parse(p.PriceOverrides)
	if err != nil {
		return nil, fmt.Errorf("API_PRICE_OVERRIDES: %w", err)
	}
	apps := platformapps.New(reg, rt.Keys, rt.Cfg.AppURL.String())
	apps.Build = providers.All
	apps.InstallationOnly = !rt.Cfg.PlatformAppsWorkspace
	eng := publishing.New(publishing.Deps{
		Pool: rt.Pool, Registry: reg, Apps: apps, Credentials: publishing.KeyringCredentials{Keys: rt.Keys}, Media: mediaSvc, Notifier: n, Log: rt.Log, Plans: guard,
	}, publishing.Options{
		RealPublishingEnabled: p.AllowRealPublishing, Timeout: p.Timeout, VideoTimeout: p.VideoTimeout, MaxAttempts: p.MaxAttempts,
		LogRetention: p.LogRetention, OverdueAfter: p.OverdueAfter, Prices: prices, MediaURLTTL: rt.Cfg.Media.URLTTL,
	})
	if p.AllowRealPublishing {
		rt.Log.Warn("ALLOW_REAL_PUBLISHING=true: accounts in publish_mode=live will post to real platforms")
	}
	approvals := approval.New(rt.Pool, n, eng)
	c := &Content{Storage: st, Registry: reg, Apps: apps, Media: mediaSvc, Notifier: n, Engine: eng,
		Integrations: integrations.New(rt.Pool, rt.Keys, nil, eng, approvals, n)}
	c.Billing = BillingService(rt.Cfg, rt.Pool, n, rt.Log)
	c.Collector = &analytics.Collector{Pool: rt.Pool, Log: rt.Log, Credentials: analytics.SharedCredentials(rt.Pool, eng.Tokens(), apps),
		Sources: analytics.Sources(analytics.SourceConfig{MetaAppSecret: rt.Cfg.Providers["META_APP_SECRET"], ThreadsAppSecret: rt.Cfg.Providers["THREADS_APP_SECRET"]}),
		Options: analytics.CollectorOptions{Enabled: rt.Cfg.Analytics.Collect, PaidReads: rt.Cfg.Analytics.PaidReads,
			CollectPinterest: rt.Cfg.Analytics.Pinterest, RetentionDays: rt.Cfg.Analytics.RetentionDays}}
	c.AI = ai.NewWithAllowlist(rt.Pool, rt.Keys, n, rt.Cfg.AIAllowedPrivateHosts)
	c.Automation = automation.New(rt.Pool, rt.Keys, eng, approvals, n, c.AI)
	c.AI.Plans, c.Automation.Plans, c.Integrations.Plans = guard, guard, guard
	c.Automation.Media = mediaSvc
	c.Series = series.New(rt.Pool, approvals, posts.FromPublishing(eng), n)
	c.Integrations.OnArticle(c.Automation.OnArticle)
	if rt.Cfg.EnableTCAS {
		c.TCAS = tcas.New(rt.Pool, eng, approvals, n)
	}
	return c, nil
}
