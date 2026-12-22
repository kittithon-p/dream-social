package publishing

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/store"
)

// maxPrepareFailures is about an hour of growing delays.
const maxPrepareFailures = 8

// prepareFailed handles a job that could not be started. Left alone it would come back after its lease as the earliest
// planned job of its account, fail again and keep every later post of that account from going out.
func (e *Engine) prepareFailed(ctx context.Context, jobID uuid.UUID, cause error) error {
	if ctx.Err() != nil || db.IsUnavailable(cause) {
		return cause // nothing about this job: the lease expires and it is taken up again
	}
	q := store.New(e.pool)
	n, err := q.DeferUnpreparedJob(ctx, jobID)
	if errors.Is(err, pgx.ErrNoRows) {
		return cause // taken up by someone else meanwhile
	}
	if err != nil {
		return errors.Join(cause, err)
	}
	e.log.WarnContext(ctx, "publishing job could not be started", "job_id", jobID, "failures", n, "err", cause)
	if n < maxPrepareFailures {
		return nil
	}
	return pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		job, err := q.GetPublishingJob(ctx, jobID)
		if err != nil {
			return err
		}
		t, err := q.GetPostTarget(ctx, job.PostTargetID)
		if err != nil {
			return err
		}
		post, err := q.GetPostByIDForUpdate(ctx, t.PostID)
		if err != nil {
			return err
		}
		if t, err = q.GetPostTargetForUpdate(ctx, t.ID); err != nil {
			return err
		}
		if job, err = q.GetPublishingJobForUpdate(ctx, jobID); err != nil || terminalJob(job.Status) {
			return err
		}
		r := &run{job: job, target: t, post: post}
		// An earlier attempt whose outcome is open keeps the target unknown instead of failed.
		if a, err := q.LatestAttempt(ctx, job.ID); err == nil && (a.Outcome == "in_flight" || a.Outcome == "unknown") {
			r.attempt, r.reconcile = a, true
		} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		f := failTarget("permanent", CodeJobNotStartable, "", "claim")
		f.reason, f.reasonParams = "retries_exhausted", map[string]any{"max": maxPrepareFailures, "detail": "the publishing job could not be started; see the worker log"}
		f.message, f.jobStatus, f.logMsg = statusText(f.reason, f.reasonParams), JobDead, "job could not be started"
		return e.applyFinish(ctx, tx, r, f)
	})
}
