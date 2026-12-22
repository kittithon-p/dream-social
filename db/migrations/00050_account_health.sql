-- +goose Up
-- When each connected account is checked next (FR-SOC-017). NULL until the health job first sees the account.
ALTER TABLE social_accounts ADD COLUMN next_health_check_at timestamptz;
-- One refusal can be a passing fault of the platform: an account is flagged after two in a row.
ALTER TABLE social_accounts ADD COLUMN health_failures smallint NOT NULL DEFAULT 0;
ALTER TABLE social_accounts ADD COLUMN health_failed_at timestamptz;
CREATE INDEX social_accounts_health_idx ON social_accounts (next_health_check_at) WHERE deleted_at IS NULL;

-- +goose Down
DROP INDEX social_accounts_health_idx;
ALTER TABLE social_accounts DROP COLUMN health_failed_at;
ALTER TABLE social_accounts DROP COLUMN health_failures;
ALTER TABLE social_accounts DROP COLUMN next_health_check_at;
