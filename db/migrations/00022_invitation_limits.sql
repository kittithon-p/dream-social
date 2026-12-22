-- +goose Up
-- Invitation limits count recent rows by sender, workspace and recipient.
CREATE INDEX invitations_sender_recent_idx ON invitations (invited_by, created_at);
CREATE INDEX invitations_workspace_recent_idx ON invitations (workspace_id, created_at);
CREATE INDEX invitations_recipient_recent_idx ON invitations (email, created_at);

-- +goose Down
DROP INDEX IF EXISTS invitations_recipient_recent_idx;
DROP INDEX IF EXISTS invitations_workspace_recent_idx;
DROP INDEX IF EXISTS invitations_sender_recent_idx;
