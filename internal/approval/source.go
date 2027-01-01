package approval

// Helpers for content whose source changed outside the application (CMS article updated, unpublished or deleted).

import (
	"context"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/store"
)

// SubmitOption changes how one submission is handled.
type SubmitOption func(*submitOptions)

type submitOptions struct{ forceReview, onlyAutomatic, namesVersion bool }

// ForceReview requires a person to decide this submission whatever the brand policy says.
func ForceReview() SubmitOption { return func(o *submitOptions) { o.forceReview = true } }

// OnlyAutomatic approves the version when the policy does so by itself and otherwise asks nobody: the post stays as it is
// and the Result is empty.
func OnlyAutomatic() SubmitOption { return func(o *submitOptions) { o.onlyAutomatic = true } }

// NamesVersion says that this is a request to submit which names the version or the content it means. Only such a request
// of an ordinary API key has the text of an AI approved at once (ADR-023), as publishing it directly needs the version.
func NamesVersion() SubmitOption { return func(o *submitOptions) { o.namesVersion = true } }

func systemActor() Actor { return Actor{Type: "system", Via: "automation"} }

// SourceActor is the system acting for the original author: the submitter of the latest request, or else the post
// creator. Keeping the person means require_different_approver still applies to a resubmission.
func SourceActor(ctx context.Context, q *store.Queries, post store.Post) (Actor, error) {
	a := systemActor()
	list, err := q.ListApprovalsForPost(ctx, post.ID)
	if err != nil {
		return a, err
	}
	var user, key *uuid.UUID
	if len(list) > 0 {
		user, key = list[0].SubmittedByUserID, list[0].SubmittedByApiKeyID
	}
	if user == nil && key == nil {
		user, key = post.CreatedByUserID, post.CreatedByApiKeyID
	}
	a.Person, a.APIKeyID = user, key
	return a, nil
}

// WithdrawApproval revokes the approval of the current version and closes any pending request. The caller holds the
// post lock and sets the post status.
func (s *Service) WithdrawApproval(ctx context.Context, q *store.Queries, post store.Post, reason string) error {
	if _, err := s.Supersede(ctx, q, post, reason); err != nil {
		return err
	}
	if post.ApprovedVersionID == nil {
		return nil
	}
	req, err := q.LatestApprovedRequestForVersion(ctx, store.LatestApprovedRequestForVersionParams{PostID: post.ID, PostVersionID: *post.ApprovedVersionID})
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.history(ctx, q, req, clampLevel(int(req.LevelsApproved)), "revoked", locales.ReasonText(reason), systemActor()); err != nil {
		return err
	}
	return q.UpdateApprovalRequest(ctx, store.UpdateApprovalRequestParams{Status: "revoked", LevelsApproved: req.LevelsApproved, ID: req.ID})
}

// Note adds a system comment to the latest approval request of a post, if it has one.
func (s *Service) Note(ctx context.Context, q *store.Queries, post store.Post, comment string) error {
	list, err := q.ListApprovalsForPost(ctx, post.ID)
	if err != nil || len(list) == 0 {
		return err
	}
	return s.history(ctx, q, list[0], clampLevel(int(list[0].LevelsApproved)+1), "commented", locales.ReasonText(comment), systemActor())
}
