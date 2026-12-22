package publishing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5"

	"github.com/kittithon-p/dream-social/internal/platform/tracing"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Enqueuer is the subset of *asynq.Client the dispatcher needs.
type Enqueuer interface {
	EnqueueContext(ctx context.Context, task *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error)
}

// QueueName is the Asynq queue publishing tasks use.
const QueueName = "critical"

// Dispatch claims due jobs (FOR UPDATE SKIP LOCKED, so concurrent schedulers never claim the same job), moves their
// targets from SCHEDULED to QUEUED and hands each job id to Asynq. A job whose enqueue fails goes back to the queue.
// It also re-dispatches jobs left in "reconciling" by RecoverStale. It returns the number of tasks enqueued.
func (e *Engine) Dispatch(ctx context.Context, queue Enqueuer) (int, error) {
	var jobs []store.PublishingJob
	holder := e.opt.WorkerID + ":dispatch"
	err := pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		due, err := q.ClaimDueJobs(ctx, store.ClaimDueJobsParams{LockedBy: &holder, LeaseSeconds: e.opt.DispatchLease.Seconds(), RowLimit: e.opt.DispatchBatch})
		if err != nil {
			return err
		}
		rec, err := q.ClaimReconcilingJobs(ctx, store.ClaimReconcilingJobsParams{LockedBy: &holder, LeaseSeconds: e.opt.DispatchLease.Seconds(), RowLimit: e.opt.DispatchBatch})
		if err != nil {
			return err
		}
		jobs = append(due, rec...)
		return nil
	})
	if err != nil {
		return 0, err
	}
	n := 0
	for _, j := range jobs {
		jctx, span := tracing.Resume(ctx, j.TraceParent, j.CreatedAt, "publishing.dispatch", jobAttrs(j)...)
		if err := e.markQueued(jctx, j); err != nil {
			e.log.WarnContext(ctx, "mark target queued", "job_id", j.ID, "err", err)
		}
		if err := e.enqueue(jctx, queue, j); err != nil {
			span.Fail(err)
			span.End()
			e.log.WarnContext(ctx, "enqueue publishing job failed, returning it to the queue", "job_id", j.ID, "err", err)
			dbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			rerr := e.requeueAfterEnqueueFailure(dbCtx, j)
			cancel()
			if rerr != nil {
				return n, errors.Join(err, rerr)
			}
			continue
		}
		span.End()
		n++
	}
	return n, nil
}

// markQueued moves a due target from SCHEDULED to QUEUED in its own transaction (lock order post → target, the same
// as every other writer, so the dispatcher never deadlocks with the API or the worker).
func (e *Engine) markQueued(ctx context.Context, j store.PublishingJob) error {
	return pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		t, err := q.GetPostTarget(ctx, j.PostTargetID)
		if err != nil {
			return err
		}
		if t.Status != StatusScheduled {
			return nil
		}
		if _, err := q.GetPostByIDForUpdate(ctx, t.PostID); err != nil {
			return err
		}
		if t, err = q.GetPostTargetForUpdate(ctx, t.ID); err != nil || t.Status != StatusScheduled {
			return err
		}
		if err := q.SetTargetStatus(ctx, store.SetTargetStatusParams{Status: StatusQueued, ID: t.ID}); err != nil {
			return err
		}
		_, _, err = e.RecomputePost(ctx, q, t.PostID)
		return err
	})
}

func (e *Engine) requeueAfterEnqueueFailure(ctx context.Context, j store.PublishingJob) error {
	q := store.New(e.pool)
	if j.Status == JobDispatched && j.AttemptCount > 0 {
		if a, err := q.LatestAttempt(ctx, j.ID); err == nil && (a.Outcome == "in_flight" || a.Outcome == "unknown") {
			// keep reconciling semantics: an unknown attempt must be reconciled, not re-sent
			return q.FinishJob(ctx, store.FinishJobParams{Status: JobRetryWait, RunAt: ptr(e.now().Add(10 * time.Second)), ID: j.ID,
				LastErrorKind: j.LastErrorKind, LastErrorCode: j.LastErrorCode, LastErrorMessage: j.LastErrorMessage})
		}
	}
	return q.RequeueJob(ctx, store.RequeueJobParams{RunAt: e.now().Add(10 * time.Second), ID: j.ID})
}

// enqueue hands the job to Asynq with TaskID = job id (dedupe while the task is pending). When an older task with the
// same id still exists (e.g. archived after infrastructure errors) the claim time is appended so the job can never be
// blocked; duplicate deliveries are harmless because ProcessJob claims the job row under a lock.
func (e *Engine) enqueue(ctx context.Context, queue Enqueuer, j store.PublishingJob) error {
	payload, err := json.Marshal(TaskPayload{JobID: j.ID})
	if err != nil {
		return err
	}
	opts := []asynq.Option{asynq.Queue(QueueName), asynq.MaxRetry(e.opt.TaskRetries), asynq.Timeout(e.opt.VideoTimeout + e.opt.ReconcileTimeout + 5*time.Minute)}
	_, err = queue.EnqueueContext(ctx, asynq.NewTask(TaskType, payload), append(opts, asynq.TaskID(j.ID.String()))...)
	if errors.Is(err, asynq.ErrTaskIDConflict) {
		claimed := time.Now()
		if j.DispatchedAt != nil {
			claimed = *j.DispatchedAt
		}
		_, err = queue.EnqueueContext(ctx, asynq.NewTask(TaskType, payload), append(opts, asynq.TaskID(fmt.Sprintf("%s:%d", j.ID, claimed.UnixMilli())))...)
		if errors.Is(err, asynq.ErrTaskIDConflict) {
			return nil // this exact claim is already enqueued
		}
	}
	return err
}

// RecoverStale returns jobs whose lease expired (worker crash, restart, task lost with Redis): dispatched jobs go back
// to the queue, running jobs become "reconciling" because the provider may already have published.
func (e *Engine) RecoverStale(ctx context.Context) (int, error) {
	q := store.New(e.pool)
	rows, err := q.RecoverStaleJobs(ctx)
	if err != nil {
		return 0, err
	}
	for _, r := range rows {
		j, err := q.GetPublishingJob(ctx, r.ID)
		if err != nil {
			continue
		}
		e.logStep(ctx, q, j, nil, "warn", "release", "recovered job with an expired lease", map[string]any{"status": r.Status})
	}
	if len(rows) > 0 {
		e.log.WarnContext(ctx, "recovered stale publishing jobs", "count", len(rows))
	}
	return len(rows), nil
}

// RequeueDispatched puts jobs that are waiting in the task queue back, for when the queue has lost them.
func (e *Engine) RequeueDispatched(ctx context.Context) (int64, error) {
	return store.New(e.pool).RequeueDispatchedJobs(ctx)
}

// ResumeExpiredPauses ends queue pauses whose resume_at passed and reschedules the targets they held.
func (e *Engine) ResumeExpiredPauses(ctx context.Context) (int, error) {
	total := 0
	skip := []uuid.UUID{}
	var errs []error
	// Each pause in a transaction of its own: one that fails must not hold back those of other workspaces.
	for ctx.Err() == nil {
		var pause store.QueuePause
		n := 0
		err := pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error {
			q := store.New(tx)
			var err error
			if pause, err = q.ResumeOneExpiredPause(ctx, skip); err != nil {
				return err
			}
			n, err = e.applyResume(ctx, q, pause, true)
			return err
		})
		if errors.Is(err, pgx.ErrNoRows) {
			break
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("resume pause %s: %w", pause.ID, err))
			if pause.ID == uuid.Nil {
				break // the database itself is in trouble
			}
			skip = append(skip, pause.ID)
			continue
		}
		skip = append(skip, pause.ID)
		total += n
	}
	return total, errors.Join(errs...)
}

// CleanupLogs deletes publishing logs older than the retention (PUBLISHING_LOG_RETENTION).
func (e *Engine) CleanupLogs(ctx context.Context) (int64, error) {
	return store.New(e.pool).DeletePublishingLogsBefore(ctx, e.now().Add(-e.opt.LogRetention))
}
