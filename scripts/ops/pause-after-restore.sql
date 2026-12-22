-- Run by restore.sh on the restored database. A backup is older than what has really happened since.

-- Nothing publishes before a person has looked: posts that look due may already be online.
INSERT INTO queue_pauses (workspace_id, reason, is_emergency, paused_by_type)
SELECT w.id, 'Paused after restoring a backup: check what was published since the backup, then resume', true, 'system'
FROM workspaces w
WHERE NOT EXISTS (SELECT 1 FROM queue_pauses p WHERE p.workspace_id = w.id AND p.resumed_at IS NULL AND p.resume_at IS NULL
  AND p.brand_id IS NULL AND p.content_kind IS NULL);

-- What was signed out, revoked or used up since the backup is alive again in it: end all of it.
UPDATE sessions SET revoked_at = now(), revoked_reason = 'restored_from_backup' WHERE revoked_at IS NULL;
UPDATE oauth_tokens SET revoked_at = now(), revoked_reason = 'restored_from_backup' WHERE revoked_at IS NULL;
DELETE FROM oauth_authorization_codes;
UPDATE password_reset_tokens SET used_at = now() WHERE used_at IS NULL;
UPDATE invitations SET revoked_at = now() WHERE accepted_at IS NULL AND revoked_at IS NULL;
DELETE FROM pending_signups;
