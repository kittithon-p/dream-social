package oauthserver

import (
	"context"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/store"
)

// RevokeAllForUser revokes every OAuth grant and pending authorization code of a user. Call it inside the transaction of
// a password change or reset, 2FA disable or account disable. It returns the number of token rows revoked; the caller
// records the audit entry.
func RevokeAllForUser(ctx context.Context, q *store.Queries, userID uuid.UUID, reason string) (int64, error) {
	return revokeForUser(ctx, q, userID, nil, reason)
}

// RevokeForMembership revokes the user's grants and pending codes for one workspace. Call it inside the transaction that
// removes or disables the membership.
func RevokeForMembership(ctx context.Context, q *store.Queries, workspaceID, userID uuid.UUID, reason string) (int64, error) {
	return revokeForUser(ctx, q, userID, &workspaceID, reason)
}

func revokeForUser(ctx context.Context, q *store.Queries, userID uuid.UUID, workspaceID *uuid.UUID, reason string) (int64, error) {
	if err := q.LockOAuthUser(ctx, userID); err != nil {
		return 0, err
	}
	if _, err := q.DeletePendingOAuthCodesForUser(ctx, store.DeletePendingOAuthCodesForUserParams{UserID: userID, WorkspaceID: workspaceID}); err != nil {
		return 0, err
	}
	return q.RevokeOAuthTokensForUser(ctx, store.RevokeOAuthTokensForUserParams{UserID: userID, WorkspaceID: workspaceID, Reason: &reason})
}
