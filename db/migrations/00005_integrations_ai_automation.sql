-- +goose Up
-- Phase 4/5: CMS integrations, articles, webhooks, AI providers/usage, automation rules/runs and TCAS deadline data.
-- DDL follows docs/DATABASE_SCHEMA.md §7.1-§7.9 with these deliberate differences (documented in internal/*/README.md):
--   * money is stored as integer micro-units (cost_usd_micros, cost_thb_micros) and is NULL when the price is unknown
--     (shown as N/A) instead of numeric(12,6) DEFAULT 0, so unknown prices are never reported as free;
--   * integrations carry RSS conditional-request state (etag, last_modified, next_poll_at) and a previous webhook
--     secret for rotation; articles carry a revision counter;
--   * tcas_programs carry verification/cancellation metadata and article_published_at; tcas_reminders is new and
--     enforces one reminder per (program, offset, social account) so re-sync never duplicates posts (FR-TCAS-012);
--   * ai_usage.status gains 'reserved' (budget reservation taken before the provider call, settled afterwards).

CREATE TABLE integrations (
  id                      uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id            uuid NOT NULL,
  brand_id                uuid NOT NULL,
  website_id              uuid REFERENCES websites (id) ON DELETE SET NULL,
  type                    text NOT NULL CHECK (type IN ('ghost', 'wordpress', 'custom_cms', 'rss', 'google_sheets', 'generic_webhook')),
  name                    text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
  base_url                text CHECK (base_url IS NULL OR base_url ~ '^https?://'),
  config                  jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(config) = 'object'),
  credentials_enc         text,                 -- AAD integration:<id>:credentials
  webhook_secret_enc      text,                 -- AAD integration:<id>:webhook_secret
  webhook_secret_prev_enc text,                 -- previous secret accepted during rotation
  status                  text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paused', 'error')),
  etag                    text,
  last_modified           text,
  next_poll_at            timestamptz,
  last_synced_at          timestamptz,
  last_error              text,
  created_by              uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at              timestamptz NOT NULL DEFAULT now(),
  updated_at              timestamptz NOT NULL DEFAULT now(),
  deleted_at              timestamptz,
  UNIQUE (id, workspace_id),
  UNIQUE (id, brand_id, workspace_id),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE
);
CREATE INDEX integrations_brand_idx ON integrations (workspace_id, brand_id) WHERE deleted_at IS NULL;
CREATE INDEX integrations_poll_idx ON integrations (next_poll_at) WHERE deleted_at IS NULL AND status = 'active';

CREATE TABLE articles (
  id                uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id      uuid NOT NULL,
  brand_id          uuid NOT NULL,
  integration_id    uuid,                     -- NULL = manual URL import
  external_id       text,                     -- Ghost post id, WordPress post id, RSS guid
  url               text NOT NULL CHECK (url ~ '^https?://'),
  title             text NOT NULL,
  excerpt           text NOT NULL DEFAULT '',
  body_text         text NOT NULL DEFAULT '',
  feature_image_url text,
  tags              text[] NOT NULL DEFAULT '{}',
  status            text NOT NULL CHECK (status IN ('published', 'scheduled', 'draft', 'unpublished', 'deleted')),
  published_at      timestamptz,
  source_updated_at timestamptz,
  expires_at        timestamptz,
  content_hash      bytea NOT NULL,
  revision          integer NOT NULL DEFAULT 1 CHECK (revision >= 1),
  social_status     text NOT NULL DEFAULT 'none' CHECK (social_status IN ('none', 'drafted', 'scheduled', 'published', 'partial', 'failed')),
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now(),
  UNIQUE (id, brand_id, workspace_id),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (integration_id, brand_id, workspace_id) REFERENCES integrations (id, brand_id, workspace_id) ON DELETE SET NULL (integration_id)
);
CREATE UNIQUE INDEX articles_external_key ON articles (integration_id, external_id) WHERE integration_id IS NOT NULL AND external_id IS NOT NULL;
CREATE UNIQUE INDEX articles_url_key ON articles (brand_id, url);
CREATE INDEX articles_brand_idx ON articles (workspace_id, brand_id, published_at DESC);
ALTER TABLE posts ADD CONSTRAINT posts_article_fkey FOREIGN KEY (article_id, brand_id, workspace_id)
  REFERENCES articles (id, brand_id, workspace_id) ON DELETE SET NULL (article_id);

CREATE TABLE webhooks (
  id            uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id  uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  brand_id      uuid,
  name          text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
  url           text NOT NULL CHECK (url ~ '^https://'),
  events        text[] NOT NULL CHECK (cardinality(events) > 0),
  secret_enc    text NOT NULL,               -- AAD webhook:<id>:secret; signs X-DS-Signature
  active        boolean NOT NULL DEFAULT true,
  failure_count integer NOT NULL DEFAULT 0,
  created_by    uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now(),
  deleted_at    timestamptz,
  UNIQUE (id, workspace_id),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE
);

CREATE TABLE webhook_deliveries (
  id              uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id    uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  direction       text NOT NULL CHECK (direction IN ('inbound', 'outbound')),
  integration_id  uuid REFERENCES integrations (id) ON DELETE CASCADE,
  webhook_id      uuid REFERENCES webhooks (id) ON DELETE CASCADE,
  event           text NOT NULL,
  dedupe_key      text NOT NULL,
  signature_valid boolean,
  payload_hash    bytea NOT NULL,
  payload         jsonb,
  status          text NOT NULL CHECK (status IN ('received', 'processed', 'ignored', 'rejected', 'pending', 'delivered', 'failed', 'dead')),
  attempts        integer NOT NULL DEFAULT 0,
  response_status integer,
  error           text,
  next_attempt_at timestamptz,
  received_at     timestamptz NOT NULL DEFAULT now(),
  processed_at    timestamptz,
  CHECK ((direction = 'inbound' AND integration_id IS NOT NULL) OR (direction = 'outbound' AND webhook_id IS NOT NULL))
);
CREATE UNIQUE INDEX webhook_deliveries_inbound_key ON webhook_deliveries (integration_id, dedupe_key) WHERE direction = 'inbound';
CREATE UNIQUE INDEX webhook_deliveries_outbound_key ON webhook_deliveries (webhook_id, dedupe_key) WHERE direction = 'outbound';
CREATE INDEX webhook_deliveries_outbound_due_idx ON webhook_deliveries (next_attempt_at) WHERE direction = 'outbound' AND status = 'pending';
CREATE INDEX webhook_deliveries_received_idx ON webhook_deliveries (received_at);

CREATE TABLE ai_providers (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  provider     text NOT NULL CHECK (provider IN ('openai', 'anthropic', 'gemini', 'openai_compatible', 'local')),
  name         text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
  base_url     text CHECK (base_url IS NULL OR base_url ~ '^https?://'),
  api_key_enc  text,                          -- AAD ai_provider:<id>:api_key
  models       jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(models) = 'array'),
  default_model text NOT NULL DEFAULT '',
  is_default   boolean NOT NULL DEFAULT false,
  enabled      boolean NOT NULL DEFAULT true,
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  deleted_at   timestamptz,
  UNIQUE (id, workspace_id)
);
CREATE UNIQUE INDEX ai_providers_default_key ON ai_providers (workspace_id) WHERE is_default AND deleted_at IS NULL;

CREATE TABLE ai_usage (
  id               uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id     uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  brand_id         uuid,
  ai_provider_id   uuid,
  provider         text NOT NULL DEFAULT '',
  model            text NOT NULL,
  task             text NOT NULL,
  actor_type       text NOT NULL CHECK (actor_type IN ('user', 'api_key', 'mcp_oauth', 'automation', 'system')),
  actor_user_id    uuid REFERENCES users (id) ON DELETE SET NULL,
  input_tokens     integer NOT NULL DEFAULT 0 CHECK (input_tokens >= 0),
  output_tokens    integer NOT NULL DEFAULT 0 CHECK (output_tokens >= 0),
  cost_usd_micros  bigint CHECK (cost_usd_micros IS NULL OR cost_usd_micros >= 0), -- NULL = price unknown (N/A)
  fx_usd_thb       double precision,
  cost_thb_micros  bigint CHECK (cost_thb_micros IS NULL OR cost_thb_micros >= 0),
  usage_month      date NOT NULL,
  status           text NOT NULL CHECK (status IN ('reserved', 'succeeded', 'failed', 'blocked_budget', 'blocked_policy')),
  request_id       text NOT NULL DEFAULT '',
  created_at       timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE SET NULL (brand_id),
  FOREIGN KEY (ai_provider_id, workspace_id) REFERENCES ai_providers (id, workspace_id) ON DELETE SET NULL (ai_provider_id)
);
CREATE INDEX ai_usage_budget_idx ON ai_usage (brand_id, usage_month);
CREATE INDEX ai_usage_workspace_idx ON ai_usage (workspace_id, created_at DESC);

CREATE TABLE automations (
  id                 uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id       uuid NOT NULL,
  brand_id           uuid NOT NULL,
  name               text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
  description        text NOT NULL DEFAULT '',
  trigger_type       text NOT NULL CHECK (trigger_type IN ('article_published', 'article_updated', 'article_unpublished', 'webhook_received',
                       'scheduled_time', 'deadline_approaching', 'post_published', 'post_failed', 'token_expiring', 'engagement_threshold')),
  trigger_config     jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(trigger_config) = 'object'),
  conditions         jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(conditions) = 'array'),
  actions            jsonb NOT NULL CHECK (jsonb_typeof(actions) = 'array' AND jsonb_array_length(actions) > 0),
  status             text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paused', 'error')),
  max_runs_per_hour  integer NOT NULL DEFAULT 60 CHECK (max_runs_per_hour BETWEEN 1 AND 10000),
  version            integer NOT NULL DEFAULT 1,
  created_by_type    text NOT NULL CHECK (created_by_type IN ('user', 'api_key', 'mcp_oauth', 'system')),
  created_by_user_id uuid REFERENCES users (id) ON DELETE SET NULL,
  last_run_at        timestamptz,
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now(),
  deleted_at         timestamptz,
  UNIQUE (id, workspace_id),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE
);
CREATE INDEX automations_trigger_idx ON automations (workspace_id, trigger_type) WHERE status = 'active' AND deleted_at IS NULL;

CREATE TABLE automation_runs (
  id                 uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id       uuid NOT NULL,
  automation_id      uuid NOT NULL,
  automation_version integer NOT NULL,
  trigger_event      text NOT NULL,
  dedupe_key         text NOT NULL,
  chain              uuid[] NOT NULL DEFAULT '{}',
  chain_depth        smallint NOT NULL DEFAULT 0 CHECK (chain_depth BETWEEN 0 AND 10),
  status             text NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'succeeded', 'failed', 'condition_false', 'skipped_loop', 'skipped_rate', 'needs_review')),
  input              jsonb NOT NULL DEFAULT '{}'::jsonb,
  output             jsonb NOT NULL DEFAULT '{}'::jsonb,
  error              text,
  started_at         timestamptz NOT NULL DEFAULT now(),
  finished_at        timestamptz,
  UNIQUE (automation_id, dedupe_key),
  FOREIGN KEY (automation_id, workspace_id) REFERENCES automations (id, workspace_id) ON DELETE CASCADE
);
CREATE INDEX automation_runs_history_idx ON automation_runs (automation_id, started_at DESC);

CREATE TABLE tcas_programs (
  id                   uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id         uuid NOT NULL,
  brand_id             uuid NOT NULL,
  article_id           uuid,
  university           text NOT NULL CHECK (char_length(university) BETWEEN 1 AND 300),
  faculty              text NOT NULL DEFAULT '' CHECK (char_length(faculty) <= 300),
  program              text NOT NULL DEFAULT '' CHECK (char_length(program) <= 300),
  tcas_year            smallint NOT NULL CHECK (tcas_year BETWEEN 2560 AND 2700),
  tcas_round           text NOT NULL CHECK (tcas_round IN ('1', '2', '3', '4', 'other')),
  announcement_url     text NOT NULL CHECK (announcement_url ~ '^https?://'),
  article_url          text CHECK (article_url IS NULL OR article_url ~ '^https?://'),
  article_published_at timestamptz,
  verification_status  text NOT NULL DEFAULT 'unverified' CHECK (verification_status IN ('unverified', 'verified', 'changed', 'cancelled')),
  verified_by          uuid REFERENCES users (id) ON DELETE SET NULL,
  verified_at          timestamptz,
  source_updated_at    timestamptz,
  source_hash          bytea,
  notes                text NOT NULL DEFAULT '',
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now(),
  deleted_at           timestamptz,
  UNIQUE (id, brand_id, workspace_id),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (article_id, brand_id, workspace_id) REFERENCES articles (id, brand_id, workspace_id) ON DELETE SET NULL (article_id)
);
CREATE UNIQUE INDEX tcas_programs_identity_key ON tcas_programs (brand_id, tcas_year, tcas_round, university, faculty, program) WHERE deleted_at IS NULL;
CREATE INDEX tcas_programs_status_idx ON tcas_programs (workspace_id, brand_id, verification_status) WHERE deleted_at IS NULL;

CREATE TABLE tcas_deadlines (
  id              uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id    uuid NOT NULL,
  brand_id        uuid NOT NULL,
  tcas_program_id uuid NOT NULL,
  kind            text NOT NULL CHECK (kind IN ('application', 'payment', 'interview', 'announcement', 'other')),
  starts_on       date,
  start_time      time,
  ends_on         date NOT NULL,
  end_time        time,                     -- NULL = unknown: never guessed, reminders that depend on it go to review
  timezone        text NOT NULL DEFAULT 'Asia/Bangkok',
  ends_at         timestamptz,              -- computed only when end_time is known
  revision        integer NOT NULL DEFAULT 1,
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  CHECK (starts_on IS NULL OR ends_on >= starts_on),
  CHECK (start_time IS NULL OR starts_on IS NOT NULL),
  CHECK ((end_time IS NULL) = (ends_at IS NULL)),
  UNIQUE (tcas_program_id, kind),
  FOREIGN KEY (tcas_program_id, brand_id, workspace_id) REFERENCES tcas_programs (id, brand_id, workspace_id) ON DELETE CASCADE
);
CREATE INDEX tcas_deadlines_upcoming_idx ON tcas_deadlines (ends_on);

CREATE TABLE tcas_reminders (
  id                uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id      uuid NOT NULL,
  brand_id          uuid NOT NULL,
  tcas_program_id   uuid NOT NULL,
  offset_kind       text NOT NULL CHECK (offset_kind IN ('article_published', 'before_open_3d', 'open_day', 'before_close_7d',
                      'before_close_3d', 'before_close_1d', 'last_day')),
  social_account_id uuid NOT NULL,
  dedupe_key        text NOT NULL UNIQUE,     -- tcas:<program>:<offset>:<account>
  deadline_revision integer NOT NULL,
  planned_at        timestamptz,             -- NULL while needs_review
  status            text NOT NULL CHECK (status IN ('planned', 'needs_review', 'paused', 'cancelled')),
  reason            text,
  post_id           uuid,
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tcas_program_id, offset_kind, social_account_id),
  FOREIGN KEY (tcas_program_id, brand_id, workspace_id) REFERENCES tcas_programs (id, brand_id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (social_account_id, brand_id, workspace_id) REFERENCES social_accounts (id, brand_id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (post_id, brand_id, workspace_id) REFERENCES posts (id, brand_id, workspace_id) ON DELETE SET NULL (post_id)
);
CREATE INDEX tcas_reminders_post_idx ON tcas_reminders (post_id) WHERE post_id IS NOT NULL;

CREATE TRIGGER integrations_set_updated_at BEFORE UPDATE ON integrations FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER articles_set_updated_at BEFORE UPDATE ON articles FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER webhooks_set_updated_at BEFORE UPDATE ON webhooks FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER ai_providers_set_updated_at BEFORE UPDATE ON ai_providers FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER automations_set_updated_at BEFORE UPDATE ON automations FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER tcas_programs_set_updated_at BEFORE UPDATE ON tcas_programs FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER tcas_deadlines_set_updated_at BEFORE UPDATE ON tcas_deadlines FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER tcas_reminders_set_updated_at BEFORE UPDATE ON tcas_reminders FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE IF EXISTS tcas_reminders;
DROP TABLE IF EXISTS tcas_deadlines;
DROP TABLE IF EXISTS tcas_programs;
DROP TABLE IF EXISTS automation_runs;
DROP TABLE IF EXISTS automations;
DROP TABLE IF EXISTS ai_usage;
DROP TABLE IF EXISTS ai_providers;
DROP TABLE IF EXISTS webhook_deliveries;
DROP TABLE IF EXISTS webhooks;
ALTER TABLE posts DROP CONSTRAINT IF EXISTS posts_article_fkey;
DROP TABLE IF EXISTS articles;
DROP TABLE IF EXISTS integrations;
