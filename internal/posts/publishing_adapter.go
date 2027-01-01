package posts

import (
	"context"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/store"
)

// FromPublishing adapts the publishing engine to the Engine interface (the engine never imports this package).
func FromPublishing(e *publishing.Engine) Engine { return publishingAdapter{e} }

type publishingAdapter struct{ e *publishing.Engine }

func toPub(in ScheduleInput) publishing.ScheduleInput {
	return publishing.ScheduleInput{WorkspaceID: in.WorkspaceID, BrandID: in.BrandID, PostID: in.PostID, VersionID: in.VersionID, Mode: in.Mode, At: in.At,
		LocalDate: in.LocalDate, LocalTime: in.LocalTime, Timezone: in.Timezone, ActorType: in.ActorType, ActorUserID: in.ActorUserID,
		IgnorePeriods: in.IgnorePeriods}
}

func fromPub(ts []publishing.TargetSchedule) []TargetSchedule {
	out := make([]TargetSchedule, 0, len(ts))
	for _, t := range ts {
		out = append(out, TargetSchedule{TargetID: t.TargetID, ScheduledAt: t.ScheduledAt})
	}
	return out
}

func (a publishingAdapter) Schedule(ctx context.Context, q *store.Queries, in ScheduleInput) ([]TargetSchedule, error) {
	ts, err := a.e.Schedule(ctx, q, toPub(in))
	return fromPub(ts), err
}

func (a publishingAdapter) PublishNow(ctx context.Context, q *store.Queries, in ScheduleInput) ([]TargetSchedule, error) {
	ts, err := a.e.PublishNow(ctx, q, toPub(in))
	return fromPub(ts), err
}

func (a publishingAdapter) CancelTargets(ctx context.Context, q *store.Queries, workspaceID uuid.UUID, ids []uuid.UUID, reason string) error {
	return a.e.CancelTargets(ctx, q, workspaceID, ids, reason)
}

func (a publishingAdapter) RetryTarget(ctx context.Context, q *store.Queries, workspaceID, targetID uuid.UUID) error {
	return a.e.RetryTarget(ctx, q, workspaceID, targetID)
}

func (a publishingAdapter) RetryFailedTargets(ctx context.Context, q *store.Queries, workspaceID, postID uuid.UUID) (int, int, error) {
	return a.e.RetryFailedTargets(ctx, q, workspaceID, postID)
}

func (a publishingAdapter) ResolveTarget(ctx context.Context, q *store.Queries, workspaceID, targetID uuid.UUID, published bool, externalURL string) error {
	return a.e.ResolveTarget(ctx, q, workspaceID, targetID, published, externalURL)
}

func (a publishingAdapter) ApplyPause(ctx context.Context, q *store.Queries, p store.QueuePause) (int, error) {
	return a.e.ApplyPause(ctx, q, p)
}

func (a publishingAdapter) LockHeldPosts(ctx context.Context, q *store.Queries, p store.QueuePause) error {
	return a.e.LockHeldPosts(ctx, q, p)
}

func (a publishingAdapter) ApplyResume(ctx context.Context, q *store.Queries, p store.QueuePause, now ...bool) (int, error) {
	return a.e.ApplyResume(ctx, q, p, now...)
}

func (a publishingAdapter) DeletePublished(ctx context.Context, workspaceID, targetID uuid.UUID, record func(context.Context, *store.Queries, string, string) error) error {
	return a.e.DeletePublished(ctx, workspaceID, targetID, record)
}

func (a publishingAdapter) CountResume(ctx context.Context, q *store.Queries, p store.QueuePause) (publishing.ResumeCounts, error) {
	return a.e.CountResume(ctx, q, p)
}

func (a publishingAdapter) OverduePosts(ctx context.Context, q *store.Queries, p store.QueuePause) ([]uuid.UUID, error) {
	return a.e.OverduePosts(ctx, q, p)
}

func (a publishingAdapter) CanDelete(provider string) bool { return a.e.CanDelete(provider) }

func (a publishingAdapter) FirstCommentPlan(ctx context.Context, q *store.Queries, provider string, targetID uuid.UUID) (string, error) {
	return a.e.FirstCommentPlan(ctx, q, provider, targetID)
}
