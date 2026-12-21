-- +goose Up
-- Phase 2: social accounts, media, posts (versions, targets, media). DDL follows docs/DATABASE_SCHEMA.md §5-6.
-- Every tenant row carries workspace_id and brand-scoped rows use composite FKs so cross-brand references are impossible.

CREATE TABLE social_accounts (
  id                  uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id        uuid NOT NULL,
  brand_id            uuid NOT NULL,
  provider            text NOT NULL CHECK (provider IN ('facebook', 'instagram', 'threads', 'x', 'tiktok', 'youtube', 'linkedin',
                                                       'pinterest', 'line_oa', 'google_business', 'bluesky', 'mastodon', 'mock')),
  external_account_id text NOT NULL,                 -- page id, ig user id, channel id, DID, acct@instance ...
  instance_url        text CHECK (instance_url IS NULL OR instance_url ~ '^https://'), -- Mastodon instance / Bluesky PDS
  display_name        text NOT NULL CHECK (char_length(display_name) BETWEEN 1 AND 200),
  username            text,
  avatar_url          text,
  account_type        text,                          -- business | creator | page | organization | person (provider specific)
  status              text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'needs_reconnect', 'rate_limited', 'disabled', 'error')),
  publish_mode        text NOT NULL DEFAULT 'validate_only' CHECK (publish_mode IN ('validate_only', 'live')),
  capability_flags    jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(capability_flags) = 'object'), -- e.g. {"tiktok.direct_post_audited": false}
  timezone            text,                          -- optional override of the brand timezone
  rate_limited_until  timestamptz,
  last_validated_at   timestamptz,
  last_error_code     text,
  connected_by        uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at          timestamptz NOT NULL DEFAULT now(),
  updated_at          timestamptz NOT NULL DEFAULT now(),
  deleted_at          timestamptz,
  UNIQUE (id, workspace_id),
  UNIQUE (id, brand_id, workspace_id),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX social_accounts_external_active_key ON social_accounts (workspace_id, provider, external_account_id) WHERE deleted_at IS NULL;
CREATE INDEX social_accounts_brand_idx ON social_accounts (workspace_id, brand_id) WHERE deleted_at IS NULL;

CREATE TABLE social_credentials (
  id                 uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id       uuid NOT NULL,
  social_account_id  uuid NOT NULL UNIQUE,
  auth_type          text NOT NULL CHECK (auth_type IN ('oauth2', 'oauth2_dpop', 'channel_token', 'app_password', 'mock')),
  access_token_enc   text,
  refresh_token_enc  text,
  extra_enc          text,                  -- page token, DPoP private key, LINE channel secret, Mastodon client secret
  scopes             text[] NOT NULL DEFAULT '{}',
  expires_at         timestamptz,           -- access token expiry (NULL = does not expire per provider docs)
  refresh_expires_at timestamptz,
  last_refreshed_at  timestamptz,
  refresh_failures   integer NOT NULL DEFAULT 0 CHECK (refresh_failures >= 0),
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (social_account_id, workspace_id) REFERENCES social_accounts (id, workspace_id) ON DELETE CASCADE
);
CREATE INDEX social_credentials_expiry_idx ON social_credentials (expires_at) WHERE expires_at IS NOT NULL;

CREATE TABLE social_account_locks (
  social_account_id uuid PRIMARY KEY REFERENCES social_accounts (id) ON DELETE CASCADE,
  holder            text NOT NULL,          -- worker id (hostname:pid:uuid)
  fencing_token     bigint NOT NULL DEFAULT 0,
  lease_until       timestamptz NOT NULL,
  acquired_at       timestamptz NOT NULL DEFAULT now()
);
-- acquire: INSERT ... ON CONFLICT (social_account_id) DO UPDATE
--          SET holder = EXCLUDED.holder, fencing_token = social_account_locks.fencing_token + 1, lease_until = now() + interval '2 minutes'
--          WHERE social_account_locks.lease_until < now() RETURNING fencing_token;

CREATE TABLE media_folders (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id uuid NOT NULL,
  brand_id     uuid NOT NULL,
  parent_id    uuid,
  name         text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120 AND name !~ '[/\\]'),
  created_by   uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  deleted_at   timestamptz,
  UNIQUE (id, brand_id, workspace_id),
  CHECK (parent_id IS NULL OR parent_id <> id),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (parent_id, brand_id, workspace_id) REFERENCES media_folders (id, brand_id, workspace_id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX media_folders_name_key ON media_folders (brand_id, parent_id, lower(name)) NULLS NOT DISTINCT WHERE deleted_at IS NULL;
-- cycle prevention (A -> B -> A) is checked in Go before re-parenting

CREATE TABLE media_assets (
  id               uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id     uuid NOT NULL,
  brand_id         uuid NOT NULL,
  folder_id        uuid,
  kind             text NOT NULL CHECK (kind IN ('image', 'video', 'gif')),
  purpose          text NOT NULL DEFAULT 'image' CHECK (purpose IN ('poster', 'reel', 'image', 'video', 'thumbnail')),
  status           text NOT NULL DEFAULT 'uploading' CHECK (status IN ('uploading', 'processing', 'ready', 'failed', 'quarantined')),
  storage_driver   text NOT NULL CHECK (storage_driver IN ('s3', 'r2', 'local')),
  bucket           text NOT NULL,
  storage_key      text NOT NULL,
  original_name    text NOT NULL DEFAULT '',
  mime_type        text NOT NULL,            -- detected from magic bytes, not from the client
  size_bytes       bigint NOT NULL CHECK (size_bytes > 0),
  width            integer CHECK (width IS NULL OR width > 0),
  height           integer CHECK (height IS NULL OR height > 0),
  duration_ms      integer CHECK (duration_ms IS NULL OR duration_ms >= 0),
  sha256           bytea,
  phash            bigint,                   -- perceptual hash for near-duplicate detection
  duplicate_of     uuid,
  alt_text         text NOT NULL DEFAULT '',
  tags             text[] NOT NULL DEFAULT '{}',
  metadata         jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(metadata) = 'object'), -- ffprobe summary, EXIF removed
  variants         jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(variants) = 'object'),
  processing_error text,
  uploaded_by      uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now(),
  deleted_at       timestamptz,
  UNIQUE (id, brand_id, workspace_id),
  UNIQUE (bucket, storage_key),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (folder_id, brand_id, workspace_id) REFERENCES media_folders (id, brand_id, workspace_id) ON DELETE SET NULL (folder_id),
  FOREIGN KEY (duplicate_of, brand_id, workspace_id) REFERENCES media_assets (id, brand_id, workspace_id) ON DELETE SET NULL (duplicate_of)
);
CREATE INDEX media_assets_brand_idx ON media_assets (workspace_id, brand_id, created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX media_assets_sha_idx ON media_assets (brand_id, sha256) WHERE sha256 IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX media_assets_tags_idx ON media_assets USING gin (tags);
CREATE INDEX media_assets_search_idx ON media_assets USING gin (to_tsvector('simple', original_name || ' ' || alt_text));

CREATE TABLE campaigns (
  id            uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id  uuid NOT NULL,
  brand_id      uuid NOT NULL,
  name          text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
  description   text NOT NULL DEFAULT '',
  color         text NOT NULL DEFAULT '#354FCC' CHECK (color ~ '^#[0-9A-Fa-f]{6}$'),
  status        text NOT NULL DEFAULT 'active' CHECK (status IN ('planned', 'active', 'completed', 'archived')),
  starts_on     date,
  ends_on       date,
  utm_campaign  text,
  created_by    uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now(),
  deleted_at    timestamptz,
  CHECK (starts_on IS NULL OR ends_on IS NULL OR ends_on >= starts_on),
  UNIQUE (id, brand_id, workspace_id),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE
);
CREATE INDEX campaigns_brand_idx ON campaigns (workspace_id, brand_id) WHERE deleted_at IS NULL;

CREATE TABLE content_templates (
  id                 uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id       uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  brand_id           uuid,                  -- NULL = shared by every brand of the workspace
  name               text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
  body               text NOT NULL,         -- may contain {{article_title}}, {{deadline_th}} placeholders
  platform_overrides jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(platform_overrides) = 'object'),
  hashtags           text[] NOT NULL DEFAULT '{}',
  created_by         uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now(),
  deleted_at         timestamptz,
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE -- MATCH SIMPLE: skipped when brand_id IS NULL
);
CREATE UNIQUE INDEX content_templates_name_key ON content_templates (workspace_id, brand_id, lower(name)) NULLS NOT DISTINCT WHERE deleted_at IS NULL;

CREATE TABLE posts (
  id                    uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id          uuid NOT NULL,
  brand_id              uuid NOT NULL,
  campaign_id           uuid,
  article_id            uuid,              -- FK added in 00010_integrations
  title                 text NOT NULL DEFAULT '' CHECK (char_length(title) <= 200), -- internal label
  content_kind          text NOT NULL DEFAULT 'feed' CHECK (content_kind IN ('feed', 'reel', 'story', 'poster', 'carousel', 'video', 'text')),
  status                text NOT NULL DEFAULT 'DRAFT' CHECK (status IN ('DRAFT', 'PENDING_REVIEW', 'APPROVED', 'REJECTED', 'SCHEDULED', 'QUEUED',
                          'PROCESSING', 'PUBLISHED', 'PARTIALLY_PUBLISHED', 'FAILED', 'UNKNOWN', 'CANCELLED', 'EXPIRED', 'PAUSED')),
  status_reason         text,
  status_changed_at     timestamptz NOT NULL DEFAULT now(),
  current_version_id    uuid,              -- FK added after post_versions (DEFERRABLE INITIALLY DEFERRED)
  approved_version_id   uuid,
  expires_at            timestamptz,       -- content must not be published after this instant (e.g. application closed)
  source                text NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'duplicate', 'template', 'cms', 'automation', 'mcp', 'api', 'recurring')),
  duplicated_from       uuid,
  created_by_type       text NOT NULL CHECK (created_by_type IN ('user', 'api_key', 'mcp_oauth', 'automation', 'system')),
  created_by_user_id    uuid REFERENCES users (id) ON DELETE SET NULL,
  created_by_api_key_id uuid REFERENCES api_keys (id) ON DELETE SET NULL,
  first_published_at    timestamptz,
  lock_version          integer NOT NULL DEFAULT 0,
  created_at            timestamptz NOT NULL DEFAULT now(),
  updated_at            timestamptz NOT NULL DEFAULT now(),
  deleted_at            timestamptz,
  UNIQUE (id, workspace_id),
  UNIQUE (id, brand_id, workspace_id),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (campaign_id, brand_id, workspace_id) REFERENCES campaigns (id, brand_id, workspace_id) ON DELETE SET NULL (campaign_id),
  FOREIGN KEY (duplicated_from, workspace_id) REFERENCES posts (id, workspace_id) ON DELETE SET NULL (duplicated_from)
);
CREATE INDEX posts_brand_status_idx ON posts (workspace_id, brand_id, status, status_changed_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX posts_campaign_idx ON posts (campaign_id) WHERE campaign_id IS NOT NULL;
CREATE INDEX posts_article_idx ON posts (article_id) WHERE article_id IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX posts_expiring_idx ON posts (expires_at) WHERE expires_at IS NOT NULL AND status IN ('SCHEDULED', 'QUEUED', 'PAUSED');

CREATE TABLE post_versions (
  id                    uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id          uuid NOT NULL,
  brand_id              uuid NOT NULL,
  post_id               uuid NOT NULL,
  version_no            integer NOT NULL CHECK (version_no >= 1),
  caption               text NOT NULL DEFAULT '' CHECK (char_length(caption) <= 70000),
  first_comment         text NOT NULL DEFAULT '',
  link_url              text CHECK (link_url IS NULL OR link_url ~ '^https?://'),
  utm                   jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(utm) = 'object'),
  hashtags              text[] NOT NULL DEFAULT '{}',
  platform_overrides    jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(platform_overrides) = 'object'), -- {"instagram":{"caption":"..."}}
  content_hash          bytea NOT NULL,
  change_note           text NOT NULL DEFAULT '',
  created_by_type       text NOT NULL CHECK (created_by_type IN ('user', 'api_key', 'mcp_oauth', 'automation', 'system')),
  created_by_user_id    uuid REFERENCES users (id) ON DELETE SET NULL,
  created_by_api_key_id uuid REFERENCES api_keys (id) ON DELETE SET NULL,
  created_at            timestamptz NOT NULL DEFAULT now(),
  UNIQUE (post_id, version_no),
  UNIQUE (id, brand_id, workspace_id),
  UNIQUE (id, post_id, brand_id, workspace_id),
  FOREIGN KEY (post_id, brand_id, workspace_id) REFERENCES posts (id, brand_id, workspace_id) ON DELETE CASCADE
);
ALTER TABLE posts ADD FOREIGN KEY (current_version_id, id, brand_id, workspace_id)
  REFERENCES post_versions (id, post_id, brand_id, workspace_id) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE posts ADD FOREIGN KEY (approved_version_id, id, brand_id, workspace_id)
  REFERENCES post_versions (id, post_id, brand_id, workspace_id) DEFERRABLE INITIALLY DEFERRED;

CREATE TABLE post_targets (
  id                     uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id           uuid NOT NULL,
  brand_id               uuid NOT NULL,
  post_id                uuid NOT NULL,
  post_version_id        uuid NOT NULL,
  social_account_id      uuid NOT NULL,
  provider               text NOT NULL,     -- denormalized from social_accounts for filtering
  content_format         text NOT NULL DEFAULT 'feed' CHECK (content_format IN ('feed', 'reel', 'story', 'carousel', 'video', 'short', 'text', 'pin', 'broadcast')),
  caption_override       text,
  first_comment_override text,
  options                jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(options) = 'object'), -- board_id, privacy_level, title ...
  status                 text NOT NULL DEFAULT 'DRAFT' CHECK (status IN ('DRAFT', 'PENDING_REVIEW', 'APPROVED', 'REJECTED', 'SCHEDULED', 'QUEUED',
                           'PROCESSING', 'PUBLISHED', 'FAILED', 'UNKNOWN', 'CANCELLED', 'EXPIRED', 'PAUSED')),
  status_reason          text,
  scheduled_at           timestamptz,
  external_post_id       text,
  external_url           text,
  published_at           timestamptz,
  attempt_count          integer NOT NULL DEFAULT 0 CHECK (attempt_count >= 0),
  last_error_code        text,
  last_error_message     text,              -- platform message, redacted
  created_at             timestamptz NOT NULL DEFAULT now(),
  updated_at             timestamptz NOT NULL DEFAULT now(),
  UNIQUE (post_version_id, social_account_id),
  UNIQUE (id, workspace_id),
  UNIQUE (id, social_account_id, brand_id, workspace_id),
  CHECK (status <> 'PUBLISHED' OR external_post_id IS NOT NULL OR external_url IS NOT NULL),
  FOREIGN KEY (post_version_id, post_id, brand_id, workspace_id) REFERENCES post_versions (id, post_id, brand_id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (social_account_id, brand_id, workspace_id) REFERENCES social_accounts (id, brand_id, workspace_id) ON DELETE RESTRICT
);
CREATE INDEX post_targets_post_idx ON post_targets (post_id);
CREATE INDEX post_targets_account_active_idx ON post_targets (social_account_id, scheduled_at) WHERE status IN ('SCHEDULED', 'QUEUED', 'PROCESSING', 'PAUSED');
CREATE INDEX post_targets_failed_idx ON post_targets (workspace_id, updated_at DESC) WHERE status IN ('FAILED', 'UNKNOWN');
CREATE UNIQUE INDEX post_targets_external_key ON post_targets (social_account_id, external_post_id) WHERE external_post_id IS NOT NULL;

CREATE TABLE post_media (
  id                       uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id             uuid NOT NULL,
  brand_id                 uuid NOT NULL,
  post_version_id          uuid NOT NULL,
  media_asset_id           uuid NOT NULL,
  target_social_account_id uuid,             -- NULL = used by every target of the version
  position                 smallint NOT NULL CHECK (position BETWEEN 0 AND 34),
  alt_text                 text NOT NULL DEFAULT '',
  crop                     jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(crop) = 'object'), -- {"preset":"1080x1350"}
  created_at               timestamptz NOT NULL DEFAULT now(),
  UNIQUE NULLS NOT DISTINCT (post_version_id, target_social_account_id, position),
  FOREIGN KEY (post_version_id, brand_id, workspace_id) REFERENCES post_versions (id, brand_id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (media_asset_id, brand_id, workspace_id) REFERENCES media_assets (id, brand_id, workspace_id) ON DELETE RESTRICT
);
CREATE INDEX post_media_asset_idx ON post_media (media_asset_id); -- media usage history

-- +goose StatementBegin
CREATE FUNCTION post_versions_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'post_versions are immutable (create a new version instead)';
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER post_versions_no_update BEFORE UPDATE ON post_versions FOR EACH ROW EXECUTE FUNCTION post_versions_immutable();

CREATE TRIGGER social_accounts_set_updated_at BEFORE UPDATE ON social_accounts FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER social_credentials_set_updated_at BEFORE UPDATE ON social_credentials FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER media_folders_set_updated_at BEFORE UPDATE ON media_folders FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER media_assets_set_updated_at BEFORE UPDATE ON media_assets FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER campaigns_set_updated_at BEFORE UPDATE ON campaigns FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER content_templates_set_updated_at BEFORE UPDATE ON content_templates FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER posts_set_updated_at BEFORE UPDATE ON posts FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER post_targets_set_updated_at BEFORE UPDATE ON post_targets FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- MCP OAuth clients will act on behalf of users (Phase 4); allow them in the audit trail now.
ALTER TABLE audit_logs DROP CONSTRAINT audit_logs_actor_type_check;
ALTER TABLE audit_logs ADD CONSTRAINT audit_logs_actor_type_check CHECK (actor_type IN ('user', 'api_key', 'mcp_oauth', 'system'));

-- +goose Down
ALTER TABLE audit_logs DROP CONSTRAINT audit_logs_actor_type_check;
DELETE FROM audit_logs WHERE actor_type = 'mcp_oauth';
ALTER TABLE audit_logs ADD CONSTRAINT audit_logs_actor_type_check CHECK (actor_type IN ('user', 'api_key', 'system'));
ALTER TABLE posts DROP CONSTRAINT IF EXISTS posts_current_version_id_id_brand_id_workspace_id_fkey;
ALTER TABLE posts DROP CONSTRAINT IF EXISTS posts_approved_version_id_id_brand_id_workspace_id_fkey;
DROP TABLE IF EXISTS post_media;
DROP TABLE IF EXISTS post_targets;
DROP TABLE IF EXISTS post_versions;
DROP FUNCTION IF EXISTS post_versions_immutable();
DROP TABLE IF EXISTS posts;
DROP TABLE IF EXISTS content_templates;
DROP TABLE IF EXISTS campaigns;
DROP TABLE IF EXISTS media_assets;
DROP TABLE IF EXISTS media_folders;
DROP TABLE IF EXISTS social_account_locks;
DROP TABLE IF EXISTS social_credentials;
DROP TABLE IF EXISTS social_accounts;
