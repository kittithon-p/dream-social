-- +goose Up
-- When each connected account is checked next (FR-SOC-017). NULL until the health job first sees the account.
ALTER TABLE social_accounts ADD COLUMN next_health_check_at timestamptz;
CREATE INDEX social_accounts_health_idx ON social_accounts (next_health_check_at) WHERE deleted_at IS NULL;

-- +goose Down
DROP INDEX social_accounts_health_idx;
ALTER TABLE social_accounts DROP COLUMN next_health_check_at;
