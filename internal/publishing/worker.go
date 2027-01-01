package publishing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5"

	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/tracing"
	"github.com/kittithon-p/dream-social/internal/platformapps"
	"github.com/kittithon-p/dream-social/internal/posts/compose"
	"github.com/kittithon-p/dream-social/internal/scheduling"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Status reason codes (statusReasons in the web dictionary). Wherever a finish carries one of them, the stored text is
// rendered from the dictionary; anything else is free text.
const (
	msgExpired          = "content_expired"
	msgBrandMismatch    = "brand_mismatch"
	msgRealDisabled     = "real_publishing_disabled"
	msgAuthExpired      = "auth_expired"
	msgNotApproved      = "not_approved"
	msgSuperseded       = "version_superseded"
	msgNotPublishable   = "post_not_publishable"
	msgAccountGone      = "account_unavailable"
	msgBrandInactive    = "brand_inactive"
	msgNoProvider       = "provider_unavailable"
	msgNoCredential     = "credential_missing" //nolint:gosec // G101: a message code
	msgInconclusive     = "reconcile_inconclusive"
	msgReconcileMissing = "not_published_resending"
	CodeJobNotStartable = "job_not_startable"
	msgFirstComment     = "first_comment_failed"
)

// run is the state of one job execution.
type run struct {
	job       store.PublishingJob
	target    store.PostTarget
	post      store.Post
	version   store.PostVersion
	account   store.SocialAccount
	brand     store.Brand
	rules     scheduling.Rules
	provider  social.Provider
	holder    string
	token     int64
	reconcile bool // the latest attempt may have reached the provider: reconcile, never re-send
	refreshed bool
	attempt   store.PublishingAttempt
	cred      social.Credential
	req       social.PublishRequest
	media     []string // media kinds
	assets    []string // the pictures and videos that belong to the request, also when they cannot be loaded
	// failReason names why the request could not be built, when the cause is ours and has its own status reason.
	failReason string
	failParams map[string]any
}

// finish describes the end state of an execution step.
type finish struct {
	targetStatus   string
	reason         string // a statusReasons code, or free text
	reasonParams   map[string]any
	code           string
	message        string
	jobStatus      string
	runAt          *time.Time
	errKind        string
	attemptOutcome string
	httpStatus     int
	retryAfter     time.Duration
	externalID     string
	externalURL    string
	publishedAt    *time.Time
	level          string
	step           string
	logMsg         string
	data           map[string]any
	notify         bool
	searched       bool // the adapter recognised the post by its content

	// answerLost: a request may have been acted on and nothing was learned. answerSettled: the platform said the post
	// does not exist.
	answerLost, answerSettled bool
}

// ProcessTask is the Asynq handler for TaskType.
func (e *Engine) ProcessTask(ctx context.Context, t *asynq.Task) error {
	var p TaskPayload
	if err := json.Unmarshal(t.Payload(), &p); err != nil || p.JobID == uuid.Nil {
		return fmt.Errorf("publishing: bad task payload: %w", asynq.SkipRetry)
	}
	return e.ProcessJob(ctx, p.JobID)
}

// ProcessJob executes one publishing job. It is safe to call concurrently and repeatedly for the same job: the job
// row is claimed under a row lock, so the provider is called at most once per claim. Provider outcomes are stored in
// PostgreSQL; a returned error means an infrastructure failure (the task is retried, the job lease recovers it).
func (e *Engine) ProcessJob(ctx context.Context, jobID uuid.UUID) error {
	r, err := e.prepare(ctx, jobID)
	if err != nil {
		return e.prepareFailed(ctx, jobID, err)
	}
	if r == nil {
		return nil
	}
	defer e.releaseLease(ctx, r)
	ctx, span := tracing.Resume(ctx, r.job.TraceParent, r.job.CreatedAt, "publishing.job",
		append(jobAttrs(r.job), tracing.PostID(r.post.ID), tracing.Attempt(int(r.job.AttemptCount)))...)
	defer span.End()
	ok, err := e.prepareCredential(ctx, r)
	if err != nil || !ok {
		return err
	}
	if err := e.buildRequest(ctx, r); err != nil {
		var se *social.Error
		if !errors.As(err, &se) {
			return err // infrastructure: the job lease expires and RecoverStale retries it
		}
		return e.finishTx(ctx, r, buildFailure(r, se, e.now().Add(e.backoff(int(r.job.AttemptCount)))))
	}
	if r.reconcile {
		return e.reconcile(ctx, r)
	}
	if err := e.writeAttempt(ctx, r); err != nil {
		if errors.Is(err, errLeaseLost) {
			return nil
		}
		return err
	}
	if e.beforeProvider != nil {
		if err := e.beforeProvider(r); err != nil {
			r.token = 0 // simulated crash: the lease is not released
			return err
		}
	}
	res, perr := e.callPublish(ctx, r)
	if e.afterProvider != nil {
		if err := e.afterProvider(r); err != nil {
			r.token = 0
			return err
		}
	}
	return e.handleOutcome(ctx, r, res, perr)
}

func terminalJob(s string) bool {
	return s == JobSucceeded || s == JobFailed || s == JobDead || s == JobCancelled
}

func (e *Engine) runnable(j store.PublishingJob) bool {
	now := e.now()
	switch j.Status {
	case JobQueued, JobRetryWait:
		return !j.RunAt.After(now.Add(time.Second))
	case JobDispatched:
		return true
	case JobReconciling:
		return j.LockedUntil == nil || j.LockedUntil.Before(now)
	}
	return false // running (held or awaiting recovery) or terminal
}

func (e *Engine) leaseSeconds() float64 { return e.opt.JobLease.Seconds() }

// heartbeat renews the job and account leases while a long provider call runs; stop it with the returned func.
func (e *Engine) heartbeat(ctx context.Context, r *run) func() {
	hctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	done := make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(e.opt.LeaseRenew)
		defer t.Stop()
		for {
			select {
			case <-hctx.Done():
				return
			case <-t.C:
				q := store.New(e.pool)
				n, err := q.RenewJobLease(hctx, store.RenewJobLeaseParams{LeaseSeconds: e.leaseSeconds(), ID: r.job.ID, LockedBy: &r.holder, FencingToken: &r.token})
				if err == nil && n == 0 {
					e.log.WarnContext(hctx, "publishing job lease lost during provider call", "job_id", r.job.ID)
					return
				}
				if _, err := q.RenewAccountLease(hctx, store.RenewAccountLeaseParams{LeaseSeconds: e.leaseSeconds(), SocialAccountID: r.account.ID,
					Holder: r.holder, FencingToken: r.token}); err != nil && hctx.Err() == nil {
					e.log.WarnContext(hctx, "renew account lease", "job_id", r.job.ID, "err", err)
				}
			}
		}
	}()
	return func() { cancel(); <-done }
}

// prepare claims the job and performs every check that must pass right before calling the provider.
func (e *Engine) prepare(ctx context.Context, jobID uuid.UUID) (*run, error) {
	q0 := store.New(e.pool)
	job, err := q0.GetPublishingJob(ctx, jobID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if terminalJob(job.Status) || !e.runnable(job) {
		return nil, nil
	}
	var out *run
	err = pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error {
		out = nil
		q := store.New(tx)
		t0, err := q.GetPostTarget(ctx, job.PostTargetID)
		if err != nil {
			return err
		}
		post, err := q.GetPostByIDForUpdate(ctx, t0.PostID)
		if err != nil {
			return err
		}
		target, err := q.GetPostTargetForUpdate(ctx, t0.ID)
		if err != nil {
			return err
		}
		job, err := q.GetPublishingJobForUpdate(ctx, jobID)
		if err != nil {
			return err
		}
		if terminalJob(job.Status) || !e.runnable(job) {
			return nil
		}
		r := &run{job: job, target: target, post: post, holder: e.opt.WorkerID + ":" + job.ID.String()}
		if job.Kind != "publish" {
			return e.applyFinish(ctx, tx, r, finish{jobStatus: JobFailed, errKind: "permanent", code: "unsupported_kind", message: "job kind " + job.Kind + " is not handled yet",
				level: "error", step: "claim", logMsg: "unsupported job kind"})
		}
		if target.Status == StatusPublished {
			return e.applyFinish(ctx, tx, r, finish{jobStatus: JobSucceeded, level: "info", step: "claim", logMsg: "target already published"})
		}
		if target.Status == StatusCancelled || target.Status == StatusExpired {
			return e.applyFinish(ctx, tx, r, finish{jobStatus: JobCancelled, level: "info", step: "claim", logMsg: "target is " + target.Status})
		}
		if a, err := q.LatestAttempt(ctx, job.ID); err == nil {
			if a.Outcome == "in_flight" || a.Outcome == "unknown" {
				r.attempt, r.reconcile = a, true
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if done, err := e.recheck(ctx, tx, r); err != nil || done {
			return err
		}
		// (e) per-account lease with fencing token
		token, err := q.AcquireAccountLease(ctx, store.AcquireAccountLeaseParams{SocialAccountID: r.account.ID, Holder: r.holder, LeaseSeconds: e.leaseSeconds()})
		if errors.Is(err, pgx.ErrNoRows) {
			runAt := e.now().Add(e.opt.LeaseBusyDelay)
			return e.applyFinish(ctx, tx, r, finish{jobStatus: JobQueued, runAt: &runAt, level: "info", step: "lock", logMsg: "account busy, retry later"})
		}
		if err != nil {
			return err
		}
		r.token = token
		params := store.StartJobParams{LockedBy: &r.holder, LeaseSeconds: e.leaseSeconds(), FencingToken: &token, ID: job.ID}
		if r.reconcile {
			job, err = q.StartReconcile(ctx, store.StartReconcileParams(params))
		} else {
			job, err = q.StartJob(ctx, params)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return errSkip // roll back the lease taken above
		}
		if err != nil {
			return err
		}
		r.job = job
		e.logStep(ctx, q, job, nil, "info", "lock", "claimed job", map[string]any{"fencing_token": token, "attempt": job.AttemptCount, "reconcile": r.reconcile})
		out = r
		return nil
	})
	if errors.Is(err, errSkip) {
		return nil, nil
	}
	return out, err
}

var errSkip = errors.New("publishing: job no longer runnable")

// recheck re-reads ownership, approval, expiry, pauses, the real-publishing guard and rate limits. done reports that
// the execution ended (the outcome is already written in tx).
func (e *Engine) recheck(ctx context.Context, tx pgx.Tx, r *run) (bool, error) {
	q := store.New(tx)
	t, post, job := r.target, r.post, r.job
	acct, err := q.GetSocialAccountByID(ctx, t.SocialAccountID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && acct.Status == "disabled") {
		return true, e.applyFinish(ctx, tx, r, failTarget("permanent", CodeAccountUnavailable, msgAccountGone, "recheck"))
	}
	if err != nil {
		return false, err
	}
	r.account = acct
	// (a) brand ownership right before the provider call (defence in depth behind the composite foreign keys)
	if t.BrandID != acct.BrandID || t.BrandID != post.BrandID || job.BrandID != post.BrandID || job.SocialAccountID != acct.ID ||
		t.WorkspaceID != acct.WorkspaceID || t.WorkspaceID != post.WorkspaceID || job.WorkspaceID != post.WorkspaceID {
		f := failTarget("permanent", CodeBrandMismatch, msgBrandMismatch, "recheck")
		f.level, f.data = "error", map[string]any{"post_brand_id": post.BrandID, "account_brand_id": acct.BrandID, "target_brand_id": t.BrandID}
		return true, e.applyFinish(ctx, tx, r, f)
	}
	brand, err := q.GetBrand(ctx, store.GetBrandParams{WorkspaceID: post.WorkspaceID, ID: post.BrandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return true, e.applyFinish(ctx, tx, r, failTarget("permanent", CodeBrandInactive, msgBrandInactive, "recheck"))
	}
	if err != nil {
		return false, err
	}
	r.brand = brand
	if r.reconcile && (t.Status == StatusProcessing || t.Status == StatusUnknown || t.Status == StatusQueued) {
		// The previous attempt may have published already: only ask the provider, never re-check expiry/pauses here.
		// This holds for an archived brand too: "paused" would say that nothing went out.
		return e.recheckProvider(ctx, tx, r)
	}
	// An archived brand can come back: its post waits like one of a paused queue.
	if brand.Status != "active" {
		runAt := e.now().Add(e.opt.PauseRecheckDelay)
		return true, e.applyFinish(ctx, tx, r, finish{targetStatus: StatusPaused, reason: msgBrandInactive, jobStatus: JobQueued, runAt: &runAt,
			level: "info", step: "recheck", logMsg: "brand archived"})
	}
	// (b) publishable state and approved version
	if post.DeletedAt != nil {
		return true, e.applyFinish(ctx, tx, r, notPublishable(post.Status))
	}
	if post.CurrentVersionID == nil || *post.CurrentVersionID != t.PostVersionID {
		return true, e.applyFinish(ctx, tx, r, cancelTarget(CodeVersionSuperseded, msgSuperseded))
	}
	// Every policy: automatic approval records the version too, so a missing one means the approval was withdrawn.
	if post.ApprovedVersionID == nil || *post.ApprovedVersionID != t.PostVersionID {
		return true, e.applyFinish(ctx, tx, r, cancelTarget(CodeNotApproved, msgNotApproved))
	}
	switch post.Status {
	case StatusDraft, StatusPendingReview, StatusRejected, StatusCancelled:
		return true, e.applyFinish(ctx, tx, r, notPublishable(post.Status))
	}
	switch t.Status {
	case StatusScheduled, StatusQueued, StatusPaused, StatusProcessing, StatusFailed, StatusUnknown, StatusApproved:
	default:
		return true, e.applyFinish(ctx, tx, r, notPublishable(t.Status))
	}
	rules, err := e.sched.Rules(ctx, q, post.BrandID, acct.ID)
	if err != nil {
		return false, err
	}
	r.rules = rules
	// (d) content expiry
	expired := post.ExpiresAt != nil && post.ExpiresAt.Before(e.now())
	// Posts such as reminders say "today" or "7 days left": their expiry holds whatever the brand rule says.
	if expired && (rules.BlockExpired || post.StrictExpiry) {
		f := finish{targetStatus: StatusExpired, reason: msgExpired, code: CodeContentExpired, message: msgExpired, jobStatus: JobCancelled,
			level: "warn", step: "recheck", logMsg: "content expired", notify: false}
		return true, e.applyFinish(ctx, tx, r, f)
	}
	// (c) queue pause / emergency stop
	pauses, err := q.ListActivePauses(ctx, post.WorkspaceID)
	if err != nil {
		return false, err
	}
	if code, p := scheduling.MatchPause(pauses, scheduling.PauseScope{WorkspaceID: post.WorkspaceID, BrandID: post.BrandID, AccountID: acct.ID,
		ContentKind: post.ContentKind, Format: t.ContentFormat}); code != "" {
		runAt := e.now().Add(e.opt.PauseRecheckDelay)
		reason, params := pauseReason(code, *p)
		return true, e.applyFinish(ctx, tx, r, finish{targetStatus: StatusPaused, reason: reason, reasonParams: params, jobStatus: JobQueued, runAt: &runAt,
			level: "info", step: "recheck", logMsg: "queue paused", data: map[string]any{"pause_id": p.ID, "code": code}})
	}
	// (c2) too late to go out by itself. A check of an earlier request (reconcile) sends nothing and is not held.
	if !r.reconcile && e.overdue(t.ScheduledAt) {
		if err := e.applyFinish(ctx, tx, r, finish{targetStatus: StatusPaused, reason: reasonOverdue, reasonParams: e.overdueParams(), jobStatus: JobCancelled,
			level: "warn", step: "recheck", logMsg: "overdue, waits for a person"}); err != nil {
			return true, err
		}
		return true, q.ResetOverdueNotice(ctx, t.ID)
	}
	if acct.Status == "needs_reconnect" {
		return true, e.applyFinish(ctx, tx, r, failTarget("auth_expired", CodeAuthExpired, msgAuthExpired, "recheck"))
	}
	return e.recheckProvider(ctx, tx, r)
}

// recheckProvider applies the real-publishing guard and the account rate limit.
func (e *Engine) recheckProvider(ctx context.Context, tx pgx.Tx, r *run) (bool, error) {
	// The adapter itself is chosen with the token, in prepareCredential: it depends on the app the token belongs to.
	name := r.account.Provider
	if name != social.Mock && (!e.opt.RealPublishingEnabled || r.account.PublishMode != "live") {
		f := failTarget("permanent", CodeRealPublishingDisabled, msgRealDisabled, "recheck")
		if r.reconcile { // an earlier attempt may have published; without network access a human has to decide
			f.targetStatus, f.reason, f.reasonParams = StatusUnknown, "reconcile_blocked", map[string]any{"cause": CodeRealPublishingDisabled}
		}
		f.data = map[string]any{"provider": name, "publish_mode": r.account.PublishMode, "allow_real_publishing": e.opt.RealPublishingEnabled}
		return true, e.applyFinish(ctx, tx, r, f)
	}
	// (g) honour the account's rate limit window
	if until := r.account.RateLimitedUntil; until != nil && until.After(e.now()) {
		runAt := *until
		return true, e.applyFinish(ctx, tx, r, finish{jobStatus: JobRetryWait, runAt: &runAt, level: "info", step: "rate_check",
			logMsg: "account rate limited", data: map[string]any{"rate_limited_until": until}})
	}
	return false, nil
}

// buildFailure handles media problems found while building the request (before any provider call).
func buildFailure(r *run, se *social.Error, retryAt time.Time) finish {
	reason, params := r.failReason, r.failParams
	if se.Kind == social.Retryable && r.job.AttemptCount < r.job.MaxAttempts {
		if reason == "" {
			reason, params = "retrying_later", map[string]any{"detail": se.Message}
		}
		return finish{targetStatus: StatusQueued, reason: reason, reasonParams: params, code: se.Code, message: se.Message, jobStatus: JobRetryWait, runAt: &retryAt,
			errKind: string(se.Kind), level: "warn", step: "upload", logMsg: "request not ready, retrying"}
	}
	f := failTarget(string(social.Permanent), se.Code, se.Message, "upload")
	if reason != "" {
		f.reason, f.reasonParams = reason, params
	}
	if se.Kind == social.Retryable {
		// "Still being processed" or "trying later" alone would read as if something were still coming.
		f.jobStatus = JobDead
		f.reason, f.reasonParams = "retries_exhausted", map[string]any{"max": int(r.job.MaxAttempts), "detail": se.Message}
	}
	return f
}

// notPublishable cancels a target whose post (or itself) is in a status that cannot be published.
func notPublishable(status string) finish {
	f := cancelTarget(CodePostNotPublishable, msgNotPublishable)
	f.reasonParams = map[string]any{"status": status}
	f.message = statusText(msgNotPublishable, f.reasonParams)
	return f
}

func failTarget(kind, code, msg, step string) finish {
	return finish{targetStatus: StatusFailed, reason: msg, code: code, message: msg, jobStatus: JobFailed, errKind: kind,
		attemptOutcome: kind, level: "error", step: step, logMsg: code, notify: true}
}

func cancelTarget(code, msg string) finish {
	return finish{targetStatus: StatusCancelled, reason: msg, code: code, message: msg, jobStatus: JobCancelled, level: "warn", step: "recheck", logMsg: code}
}

// prepareCredential loads the credential, refreshing it through TokenRefresher when it is about to expire.
func (e *Engine) prepareCredential(ctx context.Context, r *run) (bool, error) {
	isMock := r.account.Provider == social.Mock
	if e.creds == nil {
		p, err := e.apps.For(ctx, store.New(e.pool), r.account.Provider, r.account.WorkspaceID, nil)
		if err != nil {
			if !noApp(err) {
				return false, err
			}
			return false, e.finishTx(ctx, r, failTarget("permanent", CodeProviderUnavailable, msgNoProvider, "recheck"))
		}
		r.provider = p
		if isMock {
			return true, nil
		}
		return false, e.finishTx(ctx, r, failTarget("permanent", CodeCredentialMissing, msgNoCredential, "token_refresh"))
	}
	res, err := e.tokens.Fresh(ctx, r.account.ID, e.opt.RefreshSkew, func(ctx context.Context, tx pgx.Tx, res FreshToken) error {
		q := store.New(tx)
		switch {
		case errors.Is(res.NoApp, platformapps.ErrNotConfigured):
			return e.applyLocked(ctx, tx, r, failTarget("permanent", CodeProviderUnavailable, msgNoProvider, "recheck"))
		case res.NoApp != nil:
			// The account's own app cannot be used: the post waits, the account is flagged and its people are told.
			return e.holdForApp(ctx, tx, r)
		case res.Missing && !isMock:
			return e.applyLocked(ctx, tx, r, failTarget("permanent", CodeCredentialMissing, msgNoCredential, "token_refresh"))
		case res.Failure != nil && res.NeedsReconnect && res.Credential.AppID != nil && appRefused(res.Failure.Code):
			return e.holdForApp(ctx, tx, r)
		case res.Failure != nil:
			r.refreshed = true
			if res.NeedsReconnect {
				f := failTarget("auth_expired", CodeAuthExpired, msgAuthExpired, "token_refresh")
				f.data = map[string]any{"refresh_error": res.Failure.Code}
				return e.applyLocked(ctx, tx, r, f)
			}
			if r.job.AttemptCount >= r.job.MaxAttempts {
				f := failTarget(string(res.Failure.Kind), res.Failure.Code, res.Failure.Message, "token_refresh")
				f.reason, f.reasonParams = "retries_exhausted", map[string]any{"max": int(r.job.MaxAttempts), "detail": res.Failure.Message}
				f.jobStatus = JobDead
				return e.applyLocked(ctx, tx, r, f)
			}
			runAt := e.now().Add(e.backoff(int(r.job.AttemptCount)))
			return e.applyLocked(ctx, tx, r, finish{targetStatus: StatusQueued, reason: "token_refresh_retry", code: res.Failure.Code, message: res.Failure.Message,
				jobStatus: JobRetryWait, runAt: &runAt, errKind: string(res.Failure.Kind), level: "warn", step: "token_refresh", logMsg: "token refresh failed, retrying"})
		case res.Refreshed:
			r.refreshed = true
			e.logStep(ctx, q, r.job, nil, "info", "token_refresh", "access token refreshed", map[string]any{"expires_at": res.Credential.ExpiresAt})
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	r.cred, r.provider = res.Credential, res.Provider
	return res.Failure == nil && res.NoApp == nil && (!res.Missing || isMock), nil
}

// holdForApp keeps a post whose account's app cannot be used: nothing is sent with another app.
func (e *Engine) holdForApp(ctx context.Context, tx pgx.Tx, r *run) error {
	q := store.New(tx)
	if err := MarkNeedsReconnect(ctx, q, r.account.ID, CodeAppUnusable); err != nil {
		return err
	}
	if err := e.announceBroken(ctx, q, r.account, "needs_reconnect", social.AuthExpired); err != nil {
		return err
	}
	runAt := e.now().Add(e.opt.PauseRecheckDelay)
	f := finish{targetStatus: StatusPaused, reason: "account_unhealthy", jobStatus: JobQueued, runAt: &runAt, level: "error", step: "token_refresh", logMsg: "platform app unusable"}
	if r.reconcile { // an earlier attempt may have published
		f.targetStatus, f.reason, f.reasonParams, f.jobStatus, f.runAt = StatusUnknown, "reconcile_blocked", map[string]any{"cause": CodeAuthExpired}, JobFailed, nil
	}
	return e.applyLocked(ctx, tx, r, f)
}

// applyLocked writes a finish inside a transaction that does not hold the post/target/job locks yet.
func (e *Engine) applyLocked(ctx context.Context, tx pgx.Tx, r *run, f finish) error {
	q := store.New(tx)
	if _, err := q.GetPostByIDForUpdate(ctx, r.post.ID); err != nil {
		return err
	}
	if _, err := q.GetPostTargetForUpdate(ctx, r.target.ID); err != nil {
		return err
	}
	job, err := q.GetPublishingJobForUpdate(ctx, r.job.ID)
	if err != nil {
		return err
	}
	if !e.owns(job, r) {
		e.logStep(ctx, q, job, nil, "warn", f.step, "lease lost, result not written", nil)
		return nil
	}
	return e.applyFinish(ctx, tx, r, f)
}

func (e *Engine) owns(job store.PublishingJob, r *run) bool {
	return (job.Status == JobRunning || job.Status == JobReconciling) && job.LockedBy != nil && *job.LockedBy == r.holder
}

// finishTx runs applyLocked in its own transaction (independent of the caller's cancellation).
func (e *Engine) finishTx(ctx context.Context, r *run, f finish) error {
	dbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	write := func() error {
		return pgx.BeginFunc(dbCtx, e.pool, func(tx pgx.Tx) error { return e.applyLocked(dbCtx, tx, r, f) })
	}
	attempt, job := r.attempt, r.job // what a rolled back write may have changed
	err := write()
	if f.targetStatus == StatusPublished && db.IsUniqueViolation(err, "post_targets_external_key") {
		// Another target recorded the post after we looked: this time the check sees it.
		r.attempt, r.job = attempt, job
		err = write()
	}
	return err
}

func (e *Engine) releaseLease(ctx context.Context, r *run) {
	if r.token == 0 {
		return
	}
	dbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := store.New(e.pool).ReleaseAccountLease(dbCtx, store.ReleaseAccountLeaseParams{SocialAccountID: r.account.ID, Holder: r.holder, FencingToken: r.token}); err != nil {
		e.log.WarnContext(ctx, "release account lease", "job_id", r.job.ID, "err", err)
	}
}

func isVideoFormat(f string) bool { return f == "reel" || f == "short" || f == "video" || f == "story" }

// buildRequest assembles the provider request. Media problems come back as *social.Error.
func (e *Engine) buildRequest(ctx context.Context, r *run) error {
	q := store.New(e.pool)
	v, err := q.GetPostVersion(ctx, r.target.PostVersionID)
	if err != nil {
		return err
	}
	r.version = v
	opts := map[string]any{}
	if len(r.target.Options) > 0 {
		_ = json.Unmarshal(r.target.Options, &opts)
	}
	// A Business Profile post is labelled with a language: without a choice it is the brand's content language.
	if code, _ := opts["language_code"].(string); r.target.Provider == social.GoogleBusiness && code == "" && r.brand.DefaultLanguage != "" {
		opts["language_code"] = r.brand.DefaultLanguage
	}
	// The same rendering as the preview somebody read before this version was released.
	c := compose.Content{Caption: v.Caption, FirstComment: v.FirstComment, Hashtags: v.Hashtags}
	if v.LinkUrl != nil {
		c.LinkURL = *v.LinkUrl
	}
	_ = json.Unmarshal(v.Utm, &c.UTM)
	_ = json.Unmarshal(v.PlatformOverrides, &c.Overrides)
	text := compose.RenderTarget(c, compose.Target{SocialAccountID: r.target.SocialAccountID, Provider: r.target.Provider, Format: r.target.ContentFormat,
		Caption: r.target.CaptionOverride, FirstComment: r.target.FirstCommentOverride}, v.CampaignUtm)
	acct := socialAccount(r.account)
	media, merr := e.loadMedia(ctx, q, r)
	if merr != nil && !r.reconcile { // reconciling only asks whether the post exists
		return merr
	}
	prior := map[string]any{}
	if raw, err := q.LatestProviderState(ctx, r.target.ID); err == nil {
		_ = json.Unmarshal(raw, &prior)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	r.req = social.PublishRequest{Account: acct, Format: r.target.ContentFormat, Caption: text.Caption, FirstComment: text.FirstComment, LinkURL: text.LinkURL, Media: media,
		Options: opts, IdempotencyKey: r.job.ProviderIdempotencyKey, PriorState: prior}
	return nil
}

func (e *Engine) loadMedia(ctx context.Context, q *store.Queries, r *run) ([]social.Media, error) {
	rows, err := q.ListPostMedia(ctx, r.target.PostVersionID)
	if err != nil {
		return nil, err
	}
	var own, shared []store.ListPostMediaRow
	for _, m := range rows {
		switch {
		case m.TargetSocialAccountID == nil:
			shared = append(shared, m)
		case *m.TargetSocialAccountID == r.account.ID:
			own = append(own, m)
		}
	}
	if len(own) > 0 {
		shared = own
	}
	r.assets = make([]string, len(shared))
	for i, m := range shared {
		r.assets[i] = m.MediaAssetID.String()
	}
	out := make([]social.Media, 0, len(shared))
	for _, m := range shared {
		switch m.AssetStatus {
		case "ready":
		case "uploading", "processing":
			return nil, r.mediaError(social.Retryable, CodeMediaNotReady, CodeMediaNotReady, nil, nil)
		default:
			return nil, r.mediaError(social.Permanent, CodeMediaUnavailable, "media_unavailable_status", map[string]any{"status": m.AssetStatus}, nil)
		}
		if e.media == nil {
			return nil, r.mediaError(social.Permanent, CodeMediaUnavailable, "media_storage_missing", nil, nil)
		}
		// Nothing leaves with personal metadata in it: a file from before that was done on upload is cleaned now.
		if m.MetadataCleanedAt == nil {
			asset, err := e.cleanMedia(ctx, m.MediaAssetID)
			if err != nil {
				var p interface{ Permanent() bool }
				if errors.As(err, &p) && p.Permanent() {
					return nil, r.mediaError(social.Permanent, CodeMediaUnavailable, "media_metadata", nil, err)
				}
				return nil, r.mediaError(social.Retryable, CodeMediaUnavailable, CodeMediaUnavailable, nil, err)
			}
			m.StorageKey, m.MimeType, m.SizeBytes, m.Width, m.Height = asset.StorageKey, asset.MimeType, asset.SizeBytes, asset.Width, asset.Height
		}
		// A video stored without its shape would be cropped by some platforms: read it from the file now.
		if d, ok := e.media.(VideoDescriber); ok && m.Kind == "video" && m.Width == nil {
			asset, err := d.DescribeVideo(ctx, m.MediaAssetID)
			if err != nil {
				return nil, r.mediaError(social.Retryable, CodeMediaUnavailable, CodeMediaUnavailable, nil, err)
			}
			m.Width, m.Height, m.DurationMs = asset.Width, asset.Height, asset.DurationMs
		}
		signed, err := e.media.SignedURL(ctx, m.StorageKey, e.opt.MediaURLTTL)
		if err != nil {
			return nil, r.mediaError(social.Retryable, CodeMediaUnavailable, CodeMediaUnavailable, nil, err)
		}
		key, resolver := m.StorageKey, e.media
		md := social.Media{AssetID: m.MediaAssetID.String(), Kind: m.Kind, MimeType: m.MimeType, URL: signed, SizeBytes: m.SizeBytes, AltText: m.AltText}
		md.Open = func(ctx context.Context) (io.ReadCloser, error) { return resolver.Open(ctx, key) }
		if md.PreviewURL, err = e.previewURL(ctx, q, m.MediaAssetID); err != nil {
			return nil, r.mediaError(social.Retryable, CodeMediaUnavailable, CodeMediaUnavailable, nil, err)
		}
		if m.Width != nil {
			md.Width = int(*m.Width)
		}
		if m.Height != nil {
			md.Height = int(*m.Height)
		}
		if m.DurationMs != nil {
			md.DurationMs = int(*m.DurationMs)
		}
		r.media = append(r.media, m.Kind)
		out = append(out, md)
	}
	return out, nil
}

// previewURL signs the thumbnail variant of an asset (the poster of a video); "" when it has none.
func (e *Engine) previewURL(ctx context.Context, q *store.Queries, assetID uuid.UUID) (string, error) {
	raw, err := q.GetMediaVariants(ctx, assetID)
	if err != nil {
		return "", err
	}
	var variants map[string]struct {
		Key string `json:"key"`
	}
	if json.Unmarshal(raw, &variants) != nil || variants["thumbnail"].Key == "" {
		return "", nil
	}
	// Only a few platforms use a preview, so a signing failure must not stop the post.
	u, err := e.media.SignedURL(ctx, variants["thumbnail"].Key, e.opt.MediaURLTTL)
	if err != nil {
		e.log.WarnContext(ctx, "could not sign the media preview", "asset_id", assetID, "err", err)
		return "", nil
	}
	return u, nil
}

// requestHash is the sha256 of the normalized provider payload (stored on the attempt to detect content drift).
func (r *run) requestHash() []byte {
	req := r.req
	raw, _ := json.Marshal(map[string]any{"provider": r.provider.Key(), "account": req.Account.ExternalAccountID, "format": req.Format, "caption": req.Caption,
		"first_comment": req.FirstComment, "link": req.LinkURL, "media": append([]string{}, r.assets...), "options": req.Options})
	sum := sha256.Sum256(raw)
	return sum[:]
}

// writeAttempt records the attempt (write-ahead) and moves the target to PROCESSING before the provider call.
func (e *Engine) writeAttempt(ctx context.Context, r *run) error {
	return pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.GetPostByIDForUpdate(ctx, r.post.ID); err != nil {
			return err
		}
		if _, err := q.GetPostTargetForUpdate(ctx, r.target.ID); err != nil {
			return err
		}
		job, err := q.GetPublishingJobForUpdate(ctx, r.job.ID)
		if err != nil {
			return err
		}
		if !e.owns(job, r) {
			return errLeaseLost
		}
		no := int32(1)
		if prev, err := q.LatestAttempt(ctx, job.ID); err == nil {
			no = prev.AttemptNo + 1
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		state, _ := json.Marshal(r.req.PriorState)
		a, err := q.CreateAttempt(ctx, store.CreateAttemptParams{WorkspaceID: job.WorkspaceID, PublishingJobID: job.ID, AttemptNo: no,
			IdempotencyKey: fmt.Sprintf("%s-a%d", job.ProviderIdempotencyKey, no), WorkerID: e.opt.WorkerID, FencingToken: r.token,
			RequestHash: r.requestHash(), ProviderState: state})
		if err != nil {
			return err
		}
		r.attempt = a
		if err := q.SetTargetStatus(ctx, store.SetTargetStatusParams{Status: StatusProcessing, ID: r.target.ID}); err != nil {
			return err
		}
		if err := q.IncrementTargetAttempts(ctx, r.target.ID); err != nil {
			return err
		}
		if _, _, err := e.RecomputePost(ctx, q, r.post.ID); err != nil {
			return err
		}
		e.logStep(ctx, q, job, &a.ID, "info", "publish", "calling provider", map[string]any{"provider": r.provider.Key(), "attempt_no": no, "format": r.req.Format})
		return nil
	})
}

var errLeaseLost = errors.New("publishing: job lease lost before the provider call")

func (e *Engine) callPublish(ctx context.Context, r *run) (social.PublishResult, error) {
	timeout := e.opt.Timeout
	if isVideoFormat(r.target.ContentFormat) {
		timeout = e.opt.VideoTimeout
	}
	for _, k := range r.media {
		if k == "video" {
			timeout = e.opt.VideoTimeout
		}
	}
	attemptID := r.attempt.ID
	pool := e.pool
	req := r.req
	req.Checkpoint = func(ctx context.Context, state map[string]any) error {
		raw, err := json.Marshal(state)
		if err != nil {
			return err
		}
		n, err := store.New(pool).CheckpointAttempt(ctx, store.CheckpointAttemptParams{ProviderState: raw, ID: attemptID})
		if err == nil && n == 0 {
			// The attempt was closed by someone else: nothing is saved, so the adapter must not send the next request.
			err = errAttemptClosed
		}
		if err != nil {
			return err
		}
		// A check in this same run has to see what was just saved, as a later run reads it from the database: with the
		// state from before the attempt an adapter answers that nothing was ever sent, and the post goes out again.
		saved := map[string]any{}
		if err := json.Unmarshal(raw, &saved); err != nil {
			return err
		}
		r.req.PriorState = saved
		return nil
	}
	stop := e.heartbeat(ctx, r)
	defer stop()
	pctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	pctx, span := tracing.Start(pctx, "provider.publish", tracing.Provider(r.provider.Key()))
	defer span.End()
	res, err := r.provider.Publish(e.recordUsage(pctx, r), r.cred, req)
	failStep(span, err)
	if err == nil && res.ExternalID == "" && res.URL == "" {
		err = &social.Error{Kind: social.Unknown, Code: "empty_result", Message: "provider returned no post id"}
	}
	return res, err
}

// handleOutcome classifies the provider result and writes it (only while this execution still owns the job).
func (e *Engine) handleOutcome(ctx context.Context, r *run, res social.PublishResult, perr error) error {
	now := e.now()
	if perr == nil {
		f := finish{targetStatus: StatusPublished, jobStatus: JobSucceeded, attemptOutcome: "succeeded", externalID: res.ExternalID, externalURL: res.URL,
			level: "info", step: "publish", logMsg: "published", notify: true, data: map[string]any{"external_post_id": res.ExternalID}, searched: res.Searched}
		if !res.PublishedAt.IsZero() {
			f.publishedAt = &res.PublishedAt
		}
		// Kept so that the comment can be removed with the post.
		if res.FirstCommentID != "" {
			if err := store.New(e.pool).AttemptSetFirstComment(context.WithoutCancel(ctx), store.AttemptSetFirstCommentParams{CommentID: res.FirstCommentID, ID: r.attempt.ID}); err != nil {
				e.log.WarnContext(ctx, "the id of a first comment could not be kept", "target_id", r.target.ID, "err", err)
			}
		}
		if res.FirstCommentErr != nil {
			f.code, f.message, f.reason = CodeFirstCommentFailed, res.FirstCommentErr.Message, msgFirstComment
			f.data["first_comment_error"] = res.FirstCommentErr.Code
		}
		return e.finishTx(ctx, r, f)
	}
	se := social.AsError(perr)
	base := finish{code: se.Code, message: se.Message, errKind: string(se.Kind), attemptOutcome: string(se.Kind), httpStatus: se.HTTPStatus,
		retryAfter: se.RetryAfter, step: "publish", data: map[string]any{"error_kind": se.Kind, "error_code": se.Code, "http_status": se.HTTPStatus}}
	attempts, maxAttempts := int(r.job.AttemptCount), int(r.job.MaxAttempts)
	switch se.Kind {
	case social.Retryable, social.RateLimited:
		delay := se.RetryAfter
		if delay <= 0 {
			delay = e.backoff(attempts)
		}
		if se.Kind == social.RateLimited {
			until := now.Add(max(delay, time.Minute))
			if err := store.New(e.pool).UpdateSocialAccountStatus(context.WithoutCancel(ctx), store.UpdateSocialAccountStatusParams{Status: "rate_limited",
				LastErrorCode: strPtr(se.Code), RateLimitedUntil: &until, ID: r.account.ID}); err != nil {
				return err
			}
		}
		if attempts >= maxAttempts {
			f := base
			f.targetStatus, f.jobStatus, f.level, f.notify = StatusFailed, JobDead, "error", true
			f.reason, f.reasonParams = "retries_exhausted", map[string]any{"max": maxAttempts, "detail": se.Message}
			f.logMsg = "retries exhausted (dead letter)"
			return e.finishTx(ctx, r, f)
		}
		runAt := now.Add(delay)
		f := base
		f.targetStatus, f.jobStatus, f.runAt, f.level = StatusQueued, JobRetryWait, &runAt, "warn"
		f.reason, f.reasonParams = "retrying", map[string]any{"attempt": attempts, "max": maxAttempts}
		f.logMsg = "retry scheduled"
		f.data["retry_at"] = runAt
		return e.finishTx(ctx, r, f)
	case social.Permanent:
		f := base
		f.targetStatus, f.jobStatus, f.level, f.notify, f.reason, f.logMsg = StatusFailed, JobFailed, "error", true, "publish_failed", "permanent failure"
		f.reasonParams = map[string]any{"detail": se.Message}
		if adapterReasons[se.Code] {
			f.reason, f.reasonParams = se.Code, nil
		}
		if detailReasons[se.Code] {
			f.reason = se.Code
		}
		return e.finishTx(ctx, r, f)
	case social.AuthExpired:
		_, canRefresh := r.provider.(social.Refresher)
		dbCtx := context.WithoutCancel(ctx)
		_, cerr := store.New(e.pool).GetSocialCredential(dbCtx, r.account.ID)
		if cerr != nil && !errors.Is(cerr, pgx.ErrNoRows) {
			return cerr
		}
		if canRefresh && cerr == nil && !r.refreshed && attempts < maxAttempts && e.creds != nil {
			// The provider rejected a token we believed valid: mark it expired so the next run refreshes it first.
			if err := e.tokens.Invalidate(dbCtx, r.account.ID, r.cred.AccessToken); err != nil {
				return err
			}
			f := base
			f.targetStatus, f.jobStatus, f.runAt, f.level, f.logMsg = StatusQueued, JobRetryWait, &now, "warn", "token rejected, refreshing before retry"
			f.reason = "token_rejected_refreshing"
			return e.finishTx(ctx, r, f)
		}
		code, reason := CodeAuthExpired, msgAuthExpired
		if accountReasons[se.Code] {
			code, reason = se.Code, se.Code
		}
		if err := e.flagRefused(context.WithoutCancel(ctx), r.account.ID, r.cred.AccessToken, code); err != nil {
			return err
		}
		f := base
		f.targetStatus, f.jobStatus, f.level, f.notify, f.code, f.message, f.reason = StatusFailed, JobFailed, "error", true, code, reason, reason
		f.logMsg = "auth expired, account needs reconnect"
		return e.finishTx(ctx, r, f)
	default: // Unknown: the request may have been applied. Reconcile before anything else.
		f := base
		f.targetStatus, f.jobStatus, f.level, f.logMsg = StatusUnknown, JobReconciling, "warn", "outcome unknown, reconciling"
		f.reason = "publish_checking"
		if err := e.finishTx(ctx, r, f); err != nil {
			return err
		}
		return e.reconcile(ctx, r)
	}
}

// checkPause is the shortest time between two checks that cost something: a platform still processing a post takes
// part of its quota for every look, and reading posts on X is paid for.
const checkPause = 5 * time.Minute

// checkDelay is when to try a failed check again. A check does not raise the attempt count, so the usual backoff stays
// within the first minute for as long as the checks go on.
func (e *Engine) checkDelay(provider, code string, attempt int) time.Duration {
	// Buffer allows a free account 600 requests a day, so every look there is worth waiting for as well.
	if code == "processing_timeout" || provider == social.X || provider == social.BufferIG {
		return checkPause + Backoff(1, checkPause, checkPause) // 5 to 10 minutes
	}
	return e.backoff(attempt)
}

// settledAt is when a list-based "not found" may be trusted: ReconcileSettle after the attempt ended (or started, when the
// worker died before recording the end).
func (e *Engine) settledAt(r *run) time.Time {
	if r.attempt.ID == uuid.Nil {
		return time.Time{}
	}
	t := r.attempt.StartedAt
	if r.attempt.FinishedAt != nil && r.attempt.FinishedAt.After(t) {
		t = *r.attempt.FinishedAt
	}
	return t.Add(e.opt.ReconcileSettle)
}

const msgResendNeedsConfirmation = social.CodeResendNeedsConfirmation

// reconcile asks the provider whether the post of an unknown/in-flight attempt exists. It never re-publishes.
func (e *Engine) reconcile(ctx context.Context, r *run) error {
	stop := e.heartbeat(ctx, r)
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), e.opt.ReconcileTimeout)
	rctx, span := tracing.Start(rctx, "provider.reconcile", tracing.Provider(r.provider.Key()))
	res, err := r.provider.Reconcile(e.recordUsage(rctx, r), r.cred, r.req)
	failStep(span, err)
	span.End()
	cancel()
	stop()
	now := e.now()
	attempts, maxAttempts := int(r.job.AttemptCount), int(r.job.MaxAttempts)
	// Recent-post lists are short: long after the attempt a missing post may simply have dropped off (or been deleted
	// by a person), so it is no reason to send again.
	if err == nil && !res.Found && res.Listed && now.Sub(r.attempt.StartedAt) > e.opt.ReconcileListedLimit {
		res = social.ReconcileResult{}
	}
	// The list was searched for the text as it is put together now. When that is not what the attempt sent (an update
	// changed how a link or a hashtag is added), a missing post proves nothing.
	if err == nil && !res.Found && res.Listed && len(r.attempt.RequestHash) > 0 && !bytes.Equal(r.attempt.RequestHash, r.requestHash()) {
		res = social.ReconcileResult{}
	}
	switch {
	case err != nil:
		se := social.AsError(err)
		if r.attempt.ID != uuid.Nil && now.Sub(r.attempt.StartedAt) > e.opt.ReconcileWindow {
			return e.finishTx(ctx, r, finish{targetStatus: StatusUnknown, reason: msgInconclusive, code: CodeReconcileInconclusive, message: msgInconclusive,
				jobStatus: JobFailed, errKind: "unknown", attemptOutcome: "unknown", level: "error", step: "reconcile", logMsg: "reconcile window exhausted", notify: true})
		}
		runAt := now.Add(e.checkDelay(r.provider.Key(), se.Code, attempts+1))
		return e.finishTx(ctx, r, finish{targetStatus: StatusUnknown, reason: "check_failed_retry", code: se.Code, message: se.Message,
			jobStatus: JobRetryWait, runAt: &runAt, errKind: "unknown", attemptOutcome: "unknown", level: "warn", step: "reconcile", logMsg: "reconcile failed, will retry",
			data: map[string]any{"error_code": se.Code}})
	case res.Found:
		// When it went out, not when we found out: the platform's time, else the start of the attempt that sent it.
		at := res.PublishedAt
		if at.IsZero() || at.After(now) || at.Before(r.attempt.StartedAt.Add(-time.Hour)) {
			at = r.attempt.StartedAt
		}
		f := finish{targetStatus: StatusPublished, jobStatus: JobSucceeded, attemptOutcome: "reconciled_published", externalID: res.ExternalID, publishedAt: &at,
			externalURL: res.URL, level: "info", step: "reconcile", logMsg: "reconcile found the post", notify: true, data: map[string]any{"external_post_id": res.ExternalID},
			searched: res.Searched}
		// A check only reads. A first comment that the attempt never got to is missing, and the person has to learn that.
		if id, _ := r.req.PriorState[adapterkit.KeyFirstCommentID].(string); id == "" && r.req.FirstComment != "" && r.req.Format != social.FormatStory {
			f.code, f.message, f.reason = CodeFirstCommentFailed, msgFirstComment, msgFirstComment
		}
		return e.finishTx(ctx, r, f)
	case res.Definitive && res.Listed && now.Before(e.settledAt(r)):
		// The list of recent posts may not show the post yet; publishing again now could duplicate it.
		runAt := now.Add(e.opt.ReconcileRecheck)
		if settled := e.settledAt(r); settled.Before(runAt) {
			runAt = settled
		}
		return e.finishTx(ctx, r, finish{targetStatus: StatusUnknown, reason: "not_listed_recheck", jobStatus: JobRetryWait, runAt: &runAt,
			errKind: "unknown", level: "info", step: "reconcile", logMsg: "not listed yet, checking again before any retry", data: map[string]any{"recheck_at": runAt}})
	case res.RepeatSafe && attempts < maxAttempts:
		// Spread the repeats out, with a floor under the jitter: a platform whose answers are lost for a minute must not
		// use up every attempt.
		half := min(e.opt.BackoffBase<<min(attempts-1, 10), e.opt.BackoffCap) / 2
		runAt := now.Add(half + e.backoff(attempts)/2)
		return e.finishTx(ctx, r, finish{targetStatus: StatusQueued, reason: "retrying", reasonParams: map[string]any{"attempt": attempts, "max": maxAttempts},
			jobStatus: JobRetryWait, runAt: &runAt, errKind: "unknown", attemptOutcome: "reconciled_not_found", level: "warn", step: "reconcile",
			logMsg: "outcome unknown, sending the same request again later", data: map[string]any{"retry_at": runAt}, answerLost: true})
	case res.Definitive && !res.RepeatSafe:
		if attempts >= maxAttempts {
			return e.finishTx(ctx, r, finish{targetStatus: StatusFailed, reason: "attempts_exhausted", reasonParams: map[string]any{"max": maxAttempts}, code: CodeNotPublished,
				// No automatic attempt follows, so nothing may say that one does.
				message: statusText("attempts_exhausted", map[string]any{"max": maxAttempts}), jobStatus: JobDead, errKind: "unknown", attemptOutcome: "reconciled_not_found", level: "error", step: "reconcile",
				logMsg: "not published and retries exhausted (dead letter)", notify: true, answerSettled: true})
		}
		return e.finishTx(ctx, r, finish{targetStatus: StatusQueued, reason: msgReconcileMissing, code: CodeNotPublished, message: msgReconcileMissing,
			jobStatus: JobQueued, runAt: &now, errKind: "unknown", attemptOutcome: "reconciled_not_found", level: "warn", step: "reconcile",
			logMsg: "reconcile: definitively not published, safe to retry", answerSettled: true})
	default:
		code, message := CodeReconcileInconclusive, msgInconclusive
		switch {
		case res.Reason != "": // the adapter saw the post and says what it waits for
			code, message = res.Reason, res.Reason
		case r.attempt.ErrorCode != nil && *r.attempt.ErrorCode == social.CodeResendNeedsConfirmation:
			// Keep the code that tells the UI to offer a retry of this one target.
			code, message = social.CodeResendNeedsConfirmation, msgResendNeedsConfirmation
		}
		return e.finishTx(ctx, r, finish{targetStatus: StatusUnknown, reason: message, code: code, message: message,
			jobStatus: JobFailed, errKind: "unknown", attemptOutcome: "unknown", level: "warn", step: "reconcile", logMsg: "reconcile inconclusive, needs a human", notify: true, answerLost: res.RepeatSafe})
	}
}

// holdUnknown keeps a target unknown while the answer to one of its requests is lost. The post may be online: anything
// but "published" would read as "it is not", and let it be edited, cancelled or sent again.
func (e *Engine) holdUnknown(ctx context.Context, q *store.Queries, r *run, f *finish) error {
	lost := r.job.AnswerLost
	switch {
	case f.answerSettled:
		lost = false
	case f.answerLost:
		lost = true
	}
	if lost != r.job.AnswerLost {
		if err := q.SetJobAnswerLost(ctx, store.SetJobAnswerLostParams{AnswerLost: lost, ID: r.job.ID}); err != nil {
			return err
		}
		r.job.AnswerLost = lost
	}
	if !lost || f.targetStatus == "" || f.targetStatus == StatusPublished || f.targetStatus == StatusProcessing {
		return nil
	}
	f.targetStatus = StatusUnknown
	if openJob[f.jobStatus] {
		f.reason, f.reasonParams = "answer_lost_repeating", nil
		return nil
	}
	f.reason, f.reasonParams = msgInconclusive, nil
	f.code, f.message = CodeReconcileInconclusive, statusText(msgInconclusive, nil)
	f.notify = true
	if f.attemptOutcome != "" {
		f.attemptOutcome = "unknown"
	}
	return nil
}

// applyFinish writes target, attempt, job, log, post aggregate and notification in tx (locks already held).
func (e *Engine) applyFinish(ctx context.Context, tx pgx.Tx, r *run, f finish) error {
	q := store.New(tx)
	var attemptID *uuid.UUID
	// Codes become text here: status_reason and the error message keep the English text next to the code.
	if statusKnown(f.message) {
		f.message = statusText(f.message, nil)
	}
	// A platform's text goes into the database: a byte it cannot hold must not stop the outcome from being recorded.
	f.code, f.message = httpx.CleanText(f.code, 200), httpx.CleanText(f.message, 2000)
	// A check that fails for another reason (credentials, media, provider) says nothing about the earlier request: the
	// target must not look FAILED, which invites a person to send again without checking the platform.
	if r.reconcile && f.step != "reconcile" && f.targetStatus == StatusFailed && (r.attempt.Outcome == "in_flight" || r.attempt.Outcome == "unknown") {
		f.targetStatus, f.reason, f.reasonParams = StatusUnknown, "reconcile_blocked", map[string]any{"cause": f.code}
	}
	if err := e.refuseClaimed(ctx, q, r, &f); err != nil {
		return err
	}
	if err := e.holdUnknown(ctx, q, r, &f); err != nil {
		return err
	}
	if r.attempt.ID != uuid.Nil {
		attemptID = &r.attempt.ID
		// A reconcile run that fails for another reason (credentials, media, provider) is no verdict on the earlier
		// request: its attempt stays open.
		if f.attemptOutcome != "" && (!r.reconcile || f.step == "reconcile") && (r.attempt.Outcome == "in_flight" || r.attempt.Outcome == "unknown") {
			p := store.FinishAttemptParams{Outcome: f.attemptOutcome, ErrorCode: strPtr(f.code), ErrorMessage: strPtr(f.message),
				ExternalPostID: strPtr(f.externalID), ExternalUrl: strPtr(f.externalURL), ID: r.attempt.ID}
			if p.ErrorCode == nil { // keep the original failure (e.g. timeout) when a reconcile resolves it
				p.ErrorCode, p.ErrorMessage = r.attempt.ErrorCode, r.attempt.ErrorMessage
			}
			if f.httpStatus != 0 {
				p.HttpStatus = ptr(int32(f.httpStatus)) //nolint:gosec // G115: HTTP status codes fit in int32
			}
			if f.retryAfter > 0 {
				p.RetryAfterSeconds = ptr(int32(f.retryAfter / time.Second)) //nolint:gosec // G115: bounded by provider Retry-After
			}
			if err := q.FinishAttempt(ctx, p); err != nil {
				return err
			}
			r.attempt.Outcome, r.attempt.ErrorCode, r.attempt.ErrorMessage = f.attemptOutcome, p.ErrorCode, p.ErrorMessage
		}
	}
	if f.jobStatus == JobReconciling {
		if err := q.MarkJobReconciling(ctx, store.MarkJobReconcilingParams{LastErrorCode: strPtr(f.code), LastErrorMessage: strPtr(f.message), ID: r.job.ID}); err != nil {
			return err
		}
	} else if f.jobStatus != "" {
		if err := q.FinishJob(ctx, store.FinishJobParams{Status: f.jobStatus, RunAt: f.runAt, LastErrorKind: strPtr(f.errKind), LastErrorCode: strPtr(f.code),
			LastErrorMessage: strPtr(f.message), ID: r.job.ID}); err != nil {
			return err
		}
	}
	switch f.targetStatus {
	case "":
	case StatusPublished:
		if err := q.MarkTargetPublished(ctx, store.MarkTargetPublishedParams{ExternalPostID: strPtr(f.externalID), ExternalUrl: strPtr(f.externalURL),
			PublishedAt: f.publishedAt, ID: r.target.ID}); err != nil {
			return err
		}
		if f.code != "" { // published, but e.g. the first comment failed
			text, code, params := reasonColumns(f.reason, f.reasonParams)
			if err := q.SetTargetStatus(ctx, store.SetTargetStatusParams{Status: StatusPublished, StatusReason: text, StatusReasonCode: code, StatusReasonParams: params, LastErrorCode: strPtr(f.code),
				LastErrorMessage: strPtr(f.message), ID: r.target.ID}); err != nil {
				return err
			}
		}
		if r.account.Status == "rate_limited" || r.account.Status == "error" {
			if err := q.UpdateSocialAccountStatus(ctx, store.UpdateSocialAccountStatusParams{Status: "active", ID: r.account.ID}); err != nil {
				return err
			}
		}
	default:
		text, code, params := reasonColumns(f.reason, f.reasonParams)
		if err := q.SetTargetStatus(ctx, store.SetTargetStatusParams{Status: f.targetStatus, StatusReason: text, StatusReasonCode: code, StatusReasonParams: params, LastErrorCode: strPtr(f.code),
			LastErrorMessage: strPtr(f.message), ID: r.target.ID}); err != nil {
			return err
		}
	}
	level := f.level
	if level == "" {
		level = "info"
	}
	step := f.step
	if step == "" {
		step = "release"
	}
	data := f.data
	if data == nil {
		data = map[string]any{}
	}
	if f.targetStatus != "" {
		data["target_status"] = f.targetStatus
	}
	data["job_status"] = f.jobStatus
	e.logStep(ctx, q, r.job, attemptID, level, step, f.logMsg, data)
	agg, changed, err := e.RecomputePost(ctx, q, r.post.ID)
	if err != nil {
		return err
	}
	if e.notifier == nil {
		return nil
	}
	status, detail := "", f.reason
	switch {
	case changed && (agg == StatusPublished || agg == StatusPartiallyPublished || agg == StatusFailed || agg == StatusUnknown):
		status = agg
	case f.notify && (f.targetStatus == StatusFailed || f.targetStatus == StatusUnknown):
		status = f.targetStatus
	}
	if status == "" {
		return nil
	}
	params := f.reasonParams
	if detail == "" {
		detail, params = notifyDetail(status), nil
	}
	// The code goes along with the text so that every reader gets the reason in their language.
	detailCode := ""
	if text, code, _ := reasonColumns(detail, params); text != nil {
		detail = *text
		if code != nil {
			detailCode = *code
		}
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	if nerr := e.notifier.PublishResult(ctx, store.New(sp), r.post.WorkspaceID, r.post.BrandID, r.post.ID, r.target.ID, status, detail, detailCode, params); nerr != nil {
		e.log.WarnContext(ctx, "publish notification failed", "post_id", r.post.ID, "err", nerr)
		return sp.Rollback(ctx)
	}
	return sp.Commit(ctx)
}

func notifyDetail(status string) string {
	switch status {
	case StatusPublished:
		return "post_published"
	case StatusPartiallyPublished:
		return "post_partially_published"
	case StatusFailed:
		return "post_failed"
	case StatusUnknown:
		return msgInconclusive
	}
	return status
}

// logStep writes a publishing log row. Data must never contain secrets.
func (e *Engine) logStep(ctx context.Context, q *store.Queries, job store.PublishingJob, attemptID *uuid.UUID, level, step, msg string, data map[string]any) {
	if data == nil {
		data = map[string]any{}
	}
	raw, err := json.Marshal(data)
	if err != nil {
		raw = []byte("{}")
	}
	if msg == "" {
		msg = step
	}
	if err := q.InsertPublishingLog(ctx, store.InsertPublishingLogParams{WorkspaceID: job.WorkspaceID, PublishingJobID: job.ID, PublishingAttemptID: attemptID,
		Level: level, Step: step, Message: msg, Data: raw}); err != nil {
		e.log.WarnContext(ctx, "write publishing log", "job_id", job.ID, "err", err)
	}
}

// cleanMedia returns the asset once its file carries no personal metadata, and an error in every other case.
func (e *Engine) cleanMedia(ctx context.Context, id uuid.UUID) (store.MediaAsset, error) {
	c, ok := e.media.(MediaCleaner)
	if !ok {
		return store.MediaAsset{}, errors.New("publishing: the media store cannot remove metadata")
	}
	asset, err := c.Clean(ctx, id)
	if err == nil && asset.MetadataCleanedAt == nil {
		err = fmt.Errorf("publishing: asset %s could not be cleaned (status %s)", id, asset.Status)
	}
	return asset, err
}

// socialAccount is the account as an adapter sees it.
func socialAccount(a store.SocialAccount) social.Account {
	flags := map[string]bool{}
	_ = json.Unmarshal(a.CapabilityFlags, &flags)
	out := social.Account{ID: a.ID.String(), ExternalAccountID: a.ExternalAccountID, Flags: flags}
	if a.InstanceUrl != nil {
		out.InstanceURL = *a.InstanceUrl
	}
	if a.Username != nil {
		out.Username = *a.Username
	}
	return out
}
