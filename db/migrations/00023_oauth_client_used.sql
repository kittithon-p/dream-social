-- +goose Up
-- Dynamic registration is open to anyone. A registration that no person ever approved is deleted after 30 days, so
-- remember which were approved: their codes and tokens are purged long before the client may be.
ALTER TABLE oauth_clients ADD COLUMN used_at timestamptz;
UPDATE oauth_clients c SET used_at = now()
WHERE EXISTS (SELECT 1 FROM oauth_authorization_codes a WHERE a.client_id = c.client_id)
   OR EXISTS (SELECT 1 FROM oauth_tokens t WHERE t.client_id = c.client_id)
   OR EXISTS (SELECT 1 FROM audit_logs l WHERE l.action = 'oauth.grant' AND l.target_id = c.client_id);

-- +goose Down
ALTER TABLE oauth_clients DROP COLUMN IF EXISTS used_at;
