-- +goose Up
-- Phase 6: analytics snapshots (post and account level) and social API usage/cost. DDL follows docs/DATABASE_SCHEMA.md
-- §7.10-§7.11. Metrics the provider does not return are stored as NULL and shown as N/A, never as 0.
-- api_usage.cost_usd_micros is integer micro-USD and NULL when the price is unknown (instead of numeric DEFAULT 0).

CREATE TABLE api_usage (
  id                    uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id          uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  brand_id              uuid,
  social_account_id     uuid REFERENCES social_accounts (id) ON DELETE SET NULL,
  provider              text NOT NULL,
  operation             text NOT NULL,         -- post_create, post_create_with_url, media_upload, read, analytics, delete
  units                 integer NOT NULL DEFAULT 1 CHECK (units >= 0),
  cost_usd_micros       bigint CHECK (cost_usd_micros IS NULL OR cost_usd_micros >= 0), -- NULL = price unknown
  publishing_attempt_id uuid REFERENCES publishing_attempts (id) ON DELETE SET NULL,
  http_status           integer,
  occurred_at           timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE SET NULL (brand_id)
);
CREATE INDEX api_usage_workspace_idx ON api_usage (workspace_id, occurred_at DESC);
CREATE INDEX api_usage_quota_idx ON api_usage (provider, operation, occurred_at);

CREATE TABLE analytics_snapshots (
  id                uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id      uuid NOT NULL,
  brand_id          uuid NOT NULL,
  post_target_id    uuid NOT NULL,
  social_account_id uuid NOT NULL,
  metric_date       date NOT NULL,
  impressions       bigint,
  reach             bigint,
  views             bigint,
  likes             bigint,
  comments          bigint,
  shares            bigint,
  saves             bigint,
  link_clicks       bigint,
  video_views       bigint,
  watch_time_ms     bigint,
  engagements       bigint,
  raw               jsonb NOT NULL DEFAULT '{}'::jsonb,
  fetched_at        timestamptz NOT NULL DEFAULT now(),
  is_simulated      boolean NOT NULL DEFAULT false,
  UNIQUE (post_target_id, metric_date),
  FOREIGN KEY (post_target_id, social_account_id, brand_id, workspace_id)
    REFERENCES post_targets (id, social_account_id, brand_id, workspace_id) ON DELETE CASCADE
);
CREATE INDEX analytics_snapshots_brand_date_idx ON analytics_snapshots (workspace_id, brand_id, metric_date);

CREATE TABLE account_analytics_snapshots (
  id                uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id      uuid NOT NULL,
  brand_id          uuid NOT NULL,
  social_account_id uuid NOT NULL,
  metric_date       date NOT NULL,
  followers         bigint,
  follower_delta    bigint,
  reach             bigint,
  impressions       bigint,
  profile_views     bigint,
  raw               jsonb NOT NULL DEFAULT '{}'::jsonb,
  fetched_at        timestamptz NOT NULL DEFAULT now(),
  is_simulated      boolean NOT NULL DEFAULT false,
  UNIQUE (social_account_id, metric_date),
  FOREIGN KEY (social_account_id, brand_id, workspace_id) REFERENCES social_accounts (id, brand_id, workspace_id) ON DELETE CASCADE
);
CREATE INDEX account_analytics_brand_date_idx ON account_analytics_snapshots (workspace_id, brand_id, metric_date);

-- +goose Down
DROP TABLE IF EXISTS account_analytics_snapshots;
DROP TABLE IF EXISTS analytics_snapshots;
DROP TABLE IF EXISTS api_usage;
