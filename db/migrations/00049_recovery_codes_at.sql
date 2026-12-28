-- +goose Up
-- When the recovery codes that count now were made. A page that still shows older ones can tell and takes them away.
ALTER TABLE users ADD COLUMN recovery_codes_at timestamptz;
UPDATE users u SET recovery_codes_at = c.at
  FROM (SELECT user_id, max(created_at) AS at FROM user_recovery_codes GROUP BY user_id) c
  WHERE c.user_id = u.id AND u.totp_enabled_at IS NOT NULL;

-- +goose Down
ALTER TABLE users DROP COLUMN recovery_codes_at;
