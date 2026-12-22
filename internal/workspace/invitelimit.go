package workspace

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Every invitation sends an e-mail to an address of the inviter's choosing, so they are limited per sender, workspace
// and recipient. Revoked and accepted invitations count: the mail was sent.
const (
	invitesPerSenderHour   = 20
	invitesPerSenderDay    = 50
	invitesPerWorkspaceDay = 100
	invitesPerRecipientDay = 3
)

// reserveInvitation refuses an invitation over one of the limits. The locks last until the transaction of q ends.
func reserveInvitation(ctx context.Context, q *store.Queries, userID, workspaceID uuid.UUID, email string) error {
	for _, key := range []string{"sender:" + userID.String(), "workspace:" + workspaceID.String(), "recipient:" + email} {
		if err := q.LockInvitationQuota(ctx, key); err != nil {
			return err
		}
	}
	now := time.Now()
	n, err := q.CountRecentInvitations(ctx, store.CountRecentInvitationsParams{UserID: userID, WorkspaceID: workspaceID, Email: email, HourAgo: now.Add(-time.Hour), DayAgo: now.Add(-24 * time.Hour)})
	if err != nil {
		return err
	}
	if n.BySenderHour >= invitesPerSenderHour || n.BySenderDay >= invitesPerSenderDay || n.ByWorkspaceDay >= invitesPerWorkspaceDay || n.ToRecipientDay >= invitesPerRecipientDay {
		return httpx.TooManyRequests("too many invitations, try again later")
	}
	return nil
}
