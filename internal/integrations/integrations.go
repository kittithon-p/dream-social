// Package integrations connects content sources (Ghost, WordPress, custom CMS, RSS, manual URL import) to brands:
// signed inbound webhooks, article upsert with revisions, and the effect of article changes on unpublished posts.
package integrations

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/store"
)

// previousSecretTTL is how long the replaced webhook secret keeps working after a rotation.
const previousSecretTTL = 24 * time.Hour

// Integration types.
const (
	TypeGhost        = "ghost"
	TypeWordPress    = "wordpress"
	TypeCustomCMS    = "custom_cms"
	TypeRSS          = "rss"
	TypeGoogleSheets = "google_sheets"
	TypeGeneric      = "generic_webhook"
)

// Outbox topics.
const (
	TopicWebhook      = "integrations.webhook"
	TopicArticleEvent = "article.event"
)

// Article event names.
const (
	EventPublished   = "published"
	EventUpdated     = "updated"
	EventUnpublished = "unpublished"
	EventDeleted     = "deleted"
)

// ArticleEvent is the payload of TopicArticleEvent.
type ArticleEvent struct {
	WorkspaceID uuid.UUID `json:"workspace_id"`
	BrandID     uuid.UUID `json:"brand_id"`
	ArticleID   uuid.UUID `json:"article_id"`
	Event       string    `json:"event"`
	Revision    int32     `json:"revision"`
}

// Canceller stops publishing of post targets; *publishing.Engine implements it.
type Canceller interface {
	CancelTargets(ctx context.Context, q *store.Queries, workspaceID uuid.UUID, targetIDs []uuid.UUID, reason string) error
}

// Service holds the integration dependencies. Engine and Approval are required to apply article changes to posts.
type Service struct {
	Pool     *pgxpool.Pool
	Keys     *security.Keyring
	Fetcher  *safehttp.Client
	Engine   Canceller
	Approval *approval.Service
	Notifier *notify.Notifier // optional
	// Plans holds the limits of a hosted installation; nil (the normal case) allows everything.
	Plans *plans.Guard
	// AllowInsecureCMS permits sending CMS credentials over http; only for tests against local stubs.
	AllowInsecureCMS bool
	// SheetsURL and GoogleTokenURL replace Google's endpoints in tests; empty uses Google.
	SheetsURL, GoogleTokenURL string

	// consumers receive every article event (the automation engine subscribes here).
	consumers []func(ctx context.Context, ev ArticleEvent) error
	now       func() time.Time
}

// New builds the service. fetcher nil uses the SSRF-safe defaults.
func New(pool *pgxpool.Pool, keys *security.Keyring, fetcher *safehttp.Client, engine Canceller, approvalSvc *approval.Service, notifier *notify.Notifier) *Service {
	if fetcher == nil {
		fetcher = safehttp.New(safehttp.Options{})
	}
	return &Service{Pool: pool, Keys: keys, Fetcher: fetcher, Engine: engine, Approval: approvalSvc, Notifier: notifier, now: time.Now}
}

// OnArticle subscribes fn to article events. Call it during wiring, before workers start.
func (s *Service) OnArticle(fn func(ctx context.Context, ev ArticleEvent) error) {
	s.consumers = append(s.consumers, fn)
}

// RegisterHandlers adds the outbox handlers of this module.
func (s *Service) RegisterHandlers(m map[string]outbox.Handler) {
	m[TopicWebhook] = s.handleWebhookEvent
	m[TopicArticlePosts] = s.handlePostSync
	m[TopicArticleEvent] = func(ctx context.Context, ev store.OutboxEvent) error {
		var a ArticleEvent
		if err := json.Unmarshal(ev.Payload, &a); err != nil {
			return err
		}
		var errs []error
		for _, fn := range s.consumers {
			errs = append(errs, fn(ctx, a))
		}
		return errors.Join(errs...)
	}
}

func credentialsAAD(id uuid.UUID) string   { return "integration:" + id.String() + ":credentials" }
func webhookSecretAAD(id uuid.UUID) string { return "integration:" + id.String() + ":webhook_secret" }

func (s *Service) q() *store.Queries { return store.New(s.Pool) }
