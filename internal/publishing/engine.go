// Package publishing is the reliable publishing engine (master prompt §6.7, docs/ARCHITECTURE.md §8): durable
// publishing_jobs in PostgreSQL, a dispatcher that hands due jobs to Asynq, and a worker that re-checks brand
// ownership, approval, pauses and expiry, takes a per-account lease, refreshes tokens, writes a publishing attempt
// ahead of the provider call and classifies the outcome (retry with backoff, dead letter, UNKNOWN + reconcile).
//
// See README.md for the state machine and the job lifecycle.
package publishing

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"log/slog"
	"math/big"
	"os"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/platformapps"
	"github.com/kittithon-p/dream-social/internal/scheduling"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/pricing"
	"github.com/kittithon-p/dream-social/internal/store"
)

// TaskType is the Asynq task type that carries a publishing job id.
const TaskType = "publish:job"

// TaskPayload is the Asynq payload: only the job id; the job lives in PostgreSQL.
type TaskPayload struct {
	JobID uuid.UUID `json:"job_id"`
}

// Target and post statuses (posts.status / post_targets.status).
const (
	StatusDraft              = "DRAFT"
	StatusPendingReview      = "PENDING_REVIEW"
	StatusApproved           = "APPROVED"
	StatusRejected           = "REJECTED"
	StatusScheduled          = "SCHEDULED"
	StatusQueued             = "QUEUED"
	StatusProcessing         = "PROCESSING"
	StatusPublished          = "PUBLISHED"
	StatusPartiallyPublished = "PARTIALLY_PUBLISHED"
	StatusFailed             = "FAILED"
	StatusUnknown            = "UNKNOWN"
	StatusCancelled          = "CANCELLED"
	StatusExpired            = "EXPIRED"
	StatusPaused             = "PAUSED"
)

// Job statuses (publishing_jobs.status).
const (
	JobQueued      = "queued"
	JobDispatched  = "dispatched"
	JobRunning     = "running"
	JobRetryWait   = "retry_wait"
	JobReconciling = "reconciling"
	JobSucceeded   = "succeeded"
	JobFailed      = "failed"
	JobDead        = "dead"
	JobCancelled   = "cancelled"
)

// Engine error codes stored in post_targets.last_error_code / publishing_jobs.last_error_code.
const (
	CodeBrandMismatch          = "brand_mismatch"
	CodeRealPublishingDisabled = "real_publishing_disabled"
	CodeAuthExpired            = "auth_expired"
	CodeAppUnusable            = "app_unusable"
	CodeContentExpired         = "content_expired"
	CodeNotApproved            = "not_approved"
	CodeVersionSuperseded      = "version_superseded"
	CodePostNotPublishable     = "post_not_publishable"
	CodeAccountUnavailable     = "account_unavailable"
	CodeBrandInactive          = "brand_inactive"
	CodeProviderUnavailable    = "provider_unavailable"
	CodeCredentialMissing      = "credential_missing" //nolint:gosec // G101: an error code, not a credential
	CodeMediaUnavailable       = "media_unavailable"
	CodeMediaNotReady          = "media_not_ready"
	CodeReconcileInconclusive  = "reconcile_inconclusive"
	CodeNotPublished           = "not_published"
	CodeResolvedNotPublished   = "resolved_not_published"
	CodeFirstCommentFailed     = "first_comment_failed"
)

// Notifier receives publishing results (implemented by content-api's notify package). It runs inside the engine's
// transaction (in a savepoint: an error is logged and does not undo the publishing result). status is the post
// aggregate (PUBLISHED, PARTIALLY_PUBLISHED, FAILED, UNKNOWN) when the post reached it, otherwise the target status
// (FAILED, UNKNOWN) while other targets are still pending. detail is a Thai message.
type Notifier interface {
	PublishResult(ctx context.Context, q *store.Queries, workspaceID, brandID, postID, targetID uuid.UUID, status, detail, detailCode string, detailParams map[string]any) error
}

// CredentialStore loads and saves decrypted account credentials (KeyringCredentials is the default implementation).
// LoadCredential must wrap pgx.ErrNoRows when the account has no credential row.
type CredentialStore interface {
	LoadCredential(ctx context.Context, q *store.Queries, accountID uuid.UUID) (social.Credential, error)
	SaveCredential(ctx context.Context, q *store.Queries, workspaceID, accountID uuid.UUID, authType string, c social.Credential) error
}

// VideoDescriber reads the shape and length of a video that was stored without them; *media.Service implements it.
type VideoDescriber interface {
	DescribeVideo(ctx context.Context, assetID uuid.UUID) (store.MediaAsset, error)
}

// MediaCleaner removes the personal metadata of a stored asset; *media.Service implements it.
type MediaCleaner interface {
	Clean(ctx context.Context, assetID uuid.UUID) (store.MediaAsset, error)
}

// MediaResolver gives providers access to stored media (implemented by content-api's media service).
type MediaResolver interface {
	SignedURL(ctx context.Context, storageKey string, ttl time.Duration) (string, error)
	Open(ctx context.Context, storageKey string) (io.ReadCloser, error)
}

// Options tune the engine. Zero values take the defaults documented on each field.
type Options struct {
	// RealPublishingEnabled (ALLOW_REAL_PUBLISHING) must be true, together with the account publish_mode "live",
	// before a real (non-mock) provider is called. Default false.
	RealPublishingEnabled bool
	Timeout               time.Duration // PUBLISH_TIMEOUT, default 2m
	VideoTimeout          time.Duration // PUBLISH_VIDEO_TIMEOUT, default 10m
	MaxAttempts           int           // PUBLISH_MAX_ATTEMPTS, default 6
	LogRetention          time.Duration // PUBLISHING_LOG_RETENTION, default 90 days
	WorkerID              string        // default hostname:pid:random
	BackoffBase           time.Duration // default 30s
	BackoffCap            time.Duration // default 1h
	JobLease              time.Duration // job + account lease, renewed while the provider runs, default 2m
	LeaseRenew            time.Duration // heartbeat interval, default 30s
	LeaseBusyDelay        time.Duration // account lease held by another job: retry in, default 5s
	PauseRecheckDelay     time.Duration // paused target re-check, default 5m
	// OverdueAfter is how late a post may still go out by itself (PUBLISH_OVERDUE_AFTER).
	OverdueAfter         time.Duration
	RefreshSkew          time.Duration // refresh tokens expiring within, default 5m
	RefreshTimeout       time.Duration // default 15s
	ReconcileTimeout     time.Duration // default 1m
	ReconcileWindow      time.Duration // keep retrying a failing reconcile for, default 24h
	ReconcileSettle      time.Duration // distrust a list-based "not found" for this long after the attempt, default 15m
	ReconcileRecheck     time.Duration // re-check interval inside ReconcileSettle, default 2m
	ReconcileListedLimit time.Duration // a list-based "not found" later than this after the attempt proves nothing, default 2h
	Prices               pricing.Table // API call prices for api_usage, default pricing.Default()
	MediaURLTTL          time.Duration // signed media URL lifetime, default 2h
	DispatchBatch        int32         // jobs claimed per dispatcher tick, default 100
	DispatchLease        time.Duration // dispatched-but-not-started lease, default 5m
	TaskRetries          int           // Asynq retries for infrastructure errors, default 2
	Now                  func() time.Time
}

func (o *Options) defaults() {
	def := func(d *time.Duration, v time.Duration) {
		if *d <= 0 {
			*d = v
		}
	}
	def(&o.Timeout, 2*time.Minute)
	def(&o.VideoTimeout, 10*time.Minute)
	def(&o.LogRetention, 90*24*time.Hour)
	def(&o.BackoffBase, 30*time.Second)
	def(&o.BackoffCap, time.Hour)
	def(&o.JobLease, 2*time.Minute)
	def(&o.LeaseRenew, 30*time.Second)
	def(&o.LeaseBusyDelay, 5*time.Second)
	def(&o.PauseRecheckDelay, 5*time.Minute)
	def(&o.OverdueAfter, 24*time.Hour)
	def(&o.RefreshSkew, 5*time.Minute)
	def(&o.RefreshTimeout, 15*time.Second)
	def(&o.ReconcileTimeout, time.Minute)
	def(&o.ReconcileWindow, 24*time.Hour)
	def(&o.ReconcileSettle, 15*time.Minute)
	def(&o.ReconcileRecheck, 2*time.Minute)
	def(&o.ReconcileListedLimit, 2*time.Hour)
	if o.Prices == nil {
		o.Prices = pricing.Default()
	}
	def(&o.MediaURLTTL, 2*time.Hour)
	def(&o.DispatchLease, 5*time.Minute)
	if o.MaxAttempts <= 0 {
		o.MaxAttempts = 6
	}
	if o.DispatchBatch <= 0 {
		o.DispatchBatch = 100
	}
	if o.TaskRetries <= 0 {
		o.TaskRetries = 2
	}
	if o.WorkerID == "" {
		host, _ := os.Hostname()
		b := make([]byte, 4)
		_, _ = rand.Read(b)
		o.WorkerID = host + ":" + itoa(os.Getpid()) + ":" + hex.EncodeToString(b)
	}
	if o.Now == nil {
		o.Now = time.Now
	}
}

// Deps are the engine's collaborators. Media and Notifier are optional.
type Deps struct {
	Pool     *pgxpool.Pool
	Registry *social.Registry
	// Apps picks the adapter of an account's platform app; nil uses the registry alone.
	Apps        *platformapps.Resolver
	Credentials CredentialStore
	Media       MediaResolver
	Notifier    Notifier
	Log         *slog.Logger
	Scheduling  *scheduling.Service
	// Plans limits how much may be scheduled in a month; nil on a normal installation.
	Plans *plans.Guard
}

// Engine schedules, dispatches and executes publishing jobs.
type Engine struct {
	pool     *pgxpool.Pool
	reg      *social.Registry
	apps     *platformapps.Resolver
	creds    CredentialStore
	tokens   *TokenRefresher
	media    MediaResolver
	notifier Notifier
	// outages remembers which platform refusals were already reported (provider and day).
	outages sync.Map
	log     *slog.Logger
	sched   *scheduling.Service
	plans   *plans.Guard
	opt     Options
	// Test hooks: beforeProvider runs after the attempt is written, afterProvider right after the provider returned
	// (a panic there simulates a worker crash mid-publish).
	beforeProvider func(r *run) error
	afterProvider  func(r *run) error
}

// New builds an engine.
func New(d Deps, opt Options) *Engine {
	opt.defaults()
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.Scheduling == nil {
		d.Scheduling = scheduling.NewService()
		d.Scheduling.Now = opt.Now
	}
	if d.Registry == nil {
		d.Registry, _ = social.NewRegistry(false)
	}
	if d.Apps == nil {
		d.Apps = platformapps.New(d.Registry, nil, "")
	}
	tokens := NewTokenRefresher(d.Pool, d.Credentials, d.Apps, opt.RefreshTimeout)
	tokens.now = opt.Now
	return &Engine{apps: d.Apps, pool: d.Pool, reg: d.Registry, creds: d.Credentials, tokens: tokens, media: d.Media, notifier: d.Notifier, log: d.Log, sched: d.Scheduling, plans: d.Plans, opt: opt}
}

// Tokens returns the shared token refresher; analytics and other callers of platform APIs must use it.
func (e *Engine) Tokens() *TokenRefresher { return e.tokens }

// Scheduling returns the scheduling service (rules, free slots, pauses).
func (e *Engine) Scheduling() *scheduling.Service { return e.sched }

// WorkerID identifies this process in leases and attempts.
func (e *Engine) WorkerID() string { return e.opt.WorkerID }

func (e *Engine) now() time.Time { return e.opt.Now() }

// Backoff is exponential backoff with full jitter: a random delay in [1s, min(cap, base*2^(attempt-1))].
func Backoff(attempt int, base, ceiling time.Duration) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	d := base
	for i := 1; i < attempt && d < ceiling; i++ {
		d *= 2
	}
	d = min(d, ceiling)
	n, err := rand.Int(rand.Reader, big.NewInt(int64(d)+1))
	if err != nil {
		return d
	}
	return max(time.Duration(n.Int64()), time.Second)
}

func (e *Engine) backoff(attempt int) time.Duration {
	return Backoff(attempt, e.opt.BackoffBase, e.opt.BackoffCap)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func ptr[T any](v T) *T { return &v }

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
