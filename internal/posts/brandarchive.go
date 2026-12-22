package posts

import (
	"context"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/store"
)

// brandArchivedReason marks the queue pause that holds the posts of an archived brand.
const brandArchivedReason = "brand_archived"

// errIfArchived refuses new work for an archived brand.
func errIfArchived(b store.Brand) error {
	if b.Status == "active" {
		return nil
	}
	return httpx.Coded(409, "brand_inactive", nil)
}

// BrandArchive holds the scheduled posts of a brand when it is archived, and tells the people who run the queue. When
// the brand is active again they get new times; those more than a day late wait for a person. Call it in the
// transaction that changes the status.
func BrandArchive(engine Engine, n *notify.Notifier) func(ctx context.Context, q *store.Queries, workspaceID, brandID uuid.UUID, archived bool) error {
	return func(ctx context.Context, q *store.Queries, workspaceID, brandID uuid.UUID, archived bool) error {
		if engine == nil {
			return nil
		}
		if archived {
			pause, err := q.CreateQueuePause(ctx, store.CreateQueuePauseParams{WorkspaceID: workspaceID, BrandID: &brandID, Reason: brandArchivedReason, PausedByType: "system"})
			if err != nil {
				return err
			}
			held, err := engine.ApplyPause(ctx, q, pause)
			if err != nil || held == 0 {
				return err
			}
			return n.BrandArchived(ctx, q, workspaceID, brandID, held)
		}
		pauses, err := q.ListBrandArchivePauses(ctx, brandID)
		if err != nil {
			return err
		}
		for _, p := range pauses {
			if _, err := q.ResumeQueuePause(ctx, store.ResumeQueuePauseParams{WorkspaceID: workspaceID, ID: p.ID}); err != nil {
				return err
			}
			if _, err := engine.ApplyResume(ctx, q, p); err != nil {
				return err
			}
		}
		return nil
	}
}
