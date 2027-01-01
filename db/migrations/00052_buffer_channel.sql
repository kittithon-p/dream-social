-- +goose Up
-- Instagram reached through Buffer: its own kind of account, whose credential is an API key a person typed.
ALTER TABLE social_accounts DROP CONSTRAINT social_accounts_provider_check;
ALTER TABLE social_accounts ADD CONSTRAINT social_accounts_provider_check
  CHECK (provider IN ('facebook', 'instagram', 'threads', 'x', 'tiktok', 'youtube', 'linkedin', 'pinterest', 'line_oa',
                      'google_business', 'bluesky', 'mastodon', 'buffer_ig', 'mock'));
ALTER TABLE social_credentials DROP CONSTRAINT social_credentials_auth_type_check;
ALTER TABLE social_credentials ADD CONSTRAINT social_credentials_auth_type_check
  CHECK (auth_type IN ('oauth2', 'oauth2_dpop', 'channel_token', 'app_password', 'api_key', 'mock'));
-- The id of the account at the network itself, where the channel's own id belongs to a relay. It tells that two
-- connected channels reach one account.
ALTER TABLE social_accounts ADD COLUMN network_account_id text;
-- Back again after a Down: see there.
UPDATE social_accounts SET provider = 'buffer_ig',
    deleted_at = CASE WHEN capability_flags ? 'migration00052.removed' THEN NULL ELSE deleted_at END,
    capability_flags = capability_flags - 'migration00052.buffer_ig' - 'migration00052.removed'
  WHERE provider = 'mock' AND capability_flags ? 'migration00052.buffer_ig';
UPDATE social_credentials c SET auth_type = 'api_key' FROM social_accounts a
  WHERE a.id = c.social_account_id AND a.provider = 'buffer_ig' AND c.auth_type = 'app_password';

-- +goose Down
-- The version before this one knows no such accounts. They are kept as removed mock accounts: nothing is sent for a
-- removed account, and never to Instagram directly, whose ids and tokens are other ones. The flags tell them apart for
-- the next Up, which also brings back those that were not removed before.
UPDATE social_accounts SET
    capability_flags = capability_flags || jsonb_build_object('migration00052.buffer_ig', true)
      || CASE WHEN deleted_at IS NULL THEN jsonb_build_object('migration00052.removed', true) ELSE '{}'::jsonb END,
    provider = 'mock', deleted_at = COALESCE(deleted_at, now())
  WHERE provider = 'buffer_ig';
UPDATE social_credentials SET auth_type = 'app_password' WHERE auth_type = 'api_key';
ALTER TABLE social_accounts DROP COLUMN network_account_id;
ALTER TABLE social_credentials DROP CONSTRAINT social_credentials_auth_type_check;
ALTER TABLE social_credentials ADD CONSTRAINT social_credentials_auth_type_check
  CHECK (auth_type IN ('oauth2', 'oauth2_dpop', 'channel_token', 'app_password', 'mock'));
ALTER TABLE social_accounts DROP CONSTRAINT social_accounts_provider_check;
ALTER TABLE social_accounts ADD CONSTRAINT social_accounts_provider_check
  CHECK (provider IN ('facebook', 'instagram', 'threads', 'x', 'tiktok', 'youtube', 'linkedin', 'pinterest', 'line_oa',
                      'google_business', 'bluesky', 'mastodon', 'mock'));
