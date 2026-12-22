-- +goose Up
-- grant_scopes records what the user consented to; scopes is what a token pair may use (a refresh can only drop
-- scopes). A grant also has an absolute lifetime, so sliding refresh cannot extend it forever.
ALTER TABLE oauth_tokens ADD COLUMN grant_scopes text[];
ALTER TABLE oauth_tokens ADD COLUMN grant_expires_at timestamptz;
UPDATE oauth_tokens SET grant_scopes = scopes, grant_expires_at = created_at + interval '180 days';
ALTER TABLE oauth_tokens ALTER COLUMN grant_scopes SET NOT NULL;
ALTER TABLE oauth_tokens ALTER COLUMN grant_expires_at SET NOT NULL;
ALTER TABLE oauth_tokens ADD CONSTRAINT oauth_tokens_scopes_within_grant CHECK (scopes <@ grant_scopes AND cardinality(grant_scopes) > 0);

-- +goose Down
ALTER TABLE oauth_tokens DROP CONSTRAINT IF EXISTS oauth_tokens_scopes_within_grant;
ALTER TABLE oauth_tokens DROP COLUMN IF EXISTS grant_expires_at;
ALTER TABLE oauth_tokens DROP COLUMN IF EXISTS grant_scopes;
