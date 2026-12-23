-- +goose Up
-- Platform app keys entered in the web app. workspace_id NULL is the app of the whole installation. A row is never
-- deleted while accounts were connected with it: a new client id retires it and makes a new one, because refresh
-- tokens and appsecret_proof belong to the app that issued them. The environment keeps working where no row applies.
CREATE TABLE platform_apps (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id uuid REFERENCES workspaces (id) ON DELETE CASCADE,
  family       text NOT NULL CHECK (family IN ('meta', 'threads', 'x', 'tiktok', 'youtube', 'linkedin', 'pinterest', 'google_business')),
  client_id    text NOT NULL CHECK (client_id <> ''),
  secret_enc   text,                          -- NULL after the keys were removed for good
  version      text NOT NULL DEFAULT '',
  config_id    text NOT NULL DEFAULT '',
  retired_at   timestamptz,
  secret_set_at timestamptz NOT NULL DEFAULT now(),
  created_by   uuid REFERENCES users (id) ON DELETE SET NULL,
  -- Approvals a platform gave to this app; a new app has none.
  tiktok_audited             boolean NOT NULL DEFAULT false,
  youtube_analytics_approved boolean NOT NULL DEFAULT false,
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  UNIQUE NULLS NOT DISTINCT (workspace_id, family, client_id)
);
CREATE UNIQUE INDEX platform_apps_active_key ON platform_apps (workspace_id, family) NULLS NOT DISTINCT WHERE retired_at IS NULL;
CREATE TRIGGER platform_apps_set_updated_at BEFORE UPDATE ON platform_apps FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- The app a token was issued to, next to the token: both change together. NULL = the environment.
ALTER TABLE social_credentials ADD COLUMN platform_app_id uuid REFERENCES platform_apps (id) DEFERRABLE INITIALLY DEFERRED;
CREATE INDEX social_credentials_app_idx ON social_credentials (platform_app_id) WHERE platform_app_id IS NOT NULL;

-- +goose StatementBegin
-- A token can only belong to the installation's app or to one of its own workspace.
CREATE FUNCTION social_credentials_app_scope() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.platform_app_id IS NOT NULL AND NOT EXISTS (
    SELECT 1 FROM platform_apps WHERE id = NEW.platform_app_id AND (workspace_id IS NULL OR workspace_id = NEW.workspace_id)
  ) THEN
    RAISE EXCEPTION 'platform app of another workspace' USING ERRCODE = 'foreign_key_violation';
  END IF;
  RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER social_credentials_app_scope BEFORE INSERT OR UPDATE OF platform_app_id, workspace_id ON social_credentials
  FOR EACH ROW EXECUTE FUNCTION social_credentials_app_scope();

-- +goose Down
DROP TRIGGER social_credentials_app_scope ON social_credentials;
DROP FUNCTION social_credentials_app_scope();
DROP INDEX social_credentials_app_idx;
ALTER TABLE social_credentials DROP COLUMN platform_app_id;
DROP TABLE platform_apps;
