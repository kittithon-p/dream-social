-- LockInvitationQuota makes counting and inserting invitations one step for everyone who shares a key. Callers take the
-- keys in the order sender, workspace, recipient.
-- name: LockInvitationQuota :exec
SELECT pg_advisory_xact_lock(hashtextextended('invitation:' || @key::text, 0));

-- name: CountRecentInvitations :one
SELECT
  count(*) FILTER (WHERE invited_by = @user_id::uuid AND created_at > @hour_ago::timestamptz)::int AS by_sender_hour,
  count(*) FILTER (WHERE invited_by = @user_id::uuid)::int AS by_sender_day,
  count(*) FILTER (WHERE workspace_id = @workspace_id::uuid)::int AS by_workspace_day,
  count(*) FILTER (WHERE email = @email::text)::int AS to_recipient_day
FROM invitations
WHERE created_at > @day_ago::timestamptz AND (invited_by = @user_id::uuid OR workspace_id = @workspace_id::uuid OR email = @email::text);
