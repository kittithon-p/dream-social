-- +goose Up
-- Phase 2: scheduling rules and slots, queue pauses, publishing jobs/attempts/logs, approvals, notifications.

CREATE TABLE posting_rules (
  id                     uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id           uuid NOT NULL,
  brand_id               uuid NOT NULL,
  social_account_id      uuid,               -- NULL = brand default
  timezone               text NOT NULL DEFAULT 'Asia/Bangkok', -- IANA, validated in Go
  min_interval_minutes   integer NOT NULL DEFAULT 120 CHECK (min_interval_minutes BETWEEN 0 AND 10080),
  daily_post_limit       integer NOT NULL DEFAULT 0 CHECK (daily_post_limit BETWEEN 0 AND 1000), -- 0 = unlimited
  reels_min_lead_minutes integer NOT NULL DEFAULT 45 CHECK (reels_min_lead_minutes BETWEEN 0 AND 10080),
  duplicate_window_days  integer NOT NULL DEFAULT 30 CHECK (duplicate_window_days BETWEEN 0 AND 365),
  block_expired_content  boolean NOT NULL DEFAULT true,
  blackouts              jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(blackouts) = 'array'),  -- [{"weekday":[0,6],"from":"22:00","to":"07:00"}]
  holidays               date[] NOT NULL DEFAULT '{}',
  created_at             timestamptz NOT NULL DEFAULT now(),
  updated_at             timestamptz NOT NULL DEFAULT now(),
  UNIQUE NULLS NOT DISTINCT (brand_id, social_account_id),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (social_account_id, brand_id, workspace_id) REFERENCES social_accounts (id, brand_id, workspace_id) ON DELETE CASCADE
);

CREATE TABLE posting_slots (
  id                uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id      uuid NOT NULL,
  brand_id          uuid NOT NULL,
  social_account_id uuid,                    -- NULL = applies to every account of the brand
  weekday           smallint NOT NULL CHECK (weekday BETWEEN 0 AND 6), -- 0 = Sunday (Go time.Weekday)
  local_time        time NOT NULL,
  timezone          text NOT NULL DEFAULT 'Asia/Bangkok',
  content_kind      text CHECK (content_kind IS NULL OR content_kind IN ('feed', 'reel', 'story', 'poster', 'carousel', 'video', 'text')),
  source            text NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'best_time')),
  enabled           boolean NOT NULL DEFAULT true,
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now(),
  UNIQUE NULLS NOT DISTINCT (brand_id, social_account_id, weekday, local_time, content_kind),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (social_account_id, brand_id, workspace_id) REFERENCES social_accounts (id, brand_id, workspace_id) ON DELETE CASCADE
);

CREATE TABLE post_schedules (
  id               uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id     uuid NOT NULL,
  brand_id         uuid NOT NULL,
  post_id          uuid NOT NULL,
  mode             text NOT NULL CHECK (mode IN ('at', 'queue', 'next_slot', 'recurring')),
  scheduled_at     timestamptz,             -- resolved UTC instant
  local_date       date,                    -- what the user picked, kept for DST-safe recomputation
  local_time       time,
  timezone         text NOT NULL DEFAULT 'Asia/Bangkok',
  recurrence_rule  text,                    -- RFC 5545 RRULE subset, only for mode = recurring
  recurrence_until timestamptz,
  next_run_at      timestamptz,
  priority         smallint NOT NULL DEFAULT 0 CHECK (priority BETWEEN -10 AND 10),
  active           boolean NOT NULL DEFAULT true,
  created_by       uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now(),
  CHECK (mode <> 'at' OR scheduled_at IS NOT NULL),
  CHECK (mode <> 'recurring' OR recurrence_rule IS NOT NULL),
  FOREIGN KEY (post_id, brand_id, workspace_id) REFERENCES posts (id, brand_id, workspace_id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX post_schedules_active_key ON post_schedules (post_id) WHERE active;
CREATE INDEX post_schedules_due_idx ON post_schedules (next_run_at) WHERE active AND next_run_at IS NOT NULL;

CREATE TABLE queue_pauses (
  id                uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id      uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  brand_id          uuid,                    -- NULL = whole workspace (emergency stop)
  social_account_id uuid,
  content_kind      text CHECK (content_kind IS NULL OR content_kind IN ('feed', 'reel', 'story', 'poster', 'carousel', 'video', 'text')),
  reason            text NOT NULL DEFAULT '',
  is_emergency      boolean NOT NULL DEFAULT false,
  paused_by_type    text NOT NULL CHECK (paused_by_type IN ('user', 'api_key', 'mcp_oauth', 'automation', 'system')),
  paused_by_user_id uuid REFERENCES users (id) ON DELETE SET NULL,
  paused_at         timestamptz NOT NULL DEFAULT now(),
  resume_at         timestamptz,             -- optional automatic resume
  resumed_at        timestamptz,
  resumed_by        uuid REFERENCES users (id) ON DELETE SET NULL,
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (social_account_id, brand_id, workspace_id) REFERENCES social_accounts (id, brand_id, workspace_id) ON DELETE CASCADE,
  CHECK (social_account_id IS NULL OR brand_id IS NOT NULL)
);
CREATE INDEX queue_pauses_active_idx ON queue_pauses (workspace_id, brand_id) WHERE resumed_at IS NULL;

CREATE TABLE publishing_jobs (
  id                       uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id             uuid NOT NULL,
  brand_id                 uuid NOT NULL,
  post_target_id           uuid NOT NULL,
  social_account_id        uuid NOT NULL,
  kind                     text NOT NULL DEFAULT 'publish' CHECK (kind IN ('publish', 'first_comment', 'delete', 'reconcile', 'metrics')),
  status                   text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'dispatched', 'running', 'retry_wait', 'reconciling',
                             'succeeded', 'failed', 'dead', 'cancelled')),
  run_at                   timestamptz NOT NULL,
  priority                 smallint NOT NULL DEFAULT 0 CHECK (priority BETWEEN -10 AND 10),
  attempt_count            integer NOT NULL DEFAULT 0 CHECK (attempt_count >= 0),
  max_attempts             integer NOT NULL DEFAULT 6 CHECK (max_attempts >= 1),
  provider_idempotency_key text NOT NULL,
  locked_by                text,
  locked_until             timestamptz,
  fencing_token            bigint,
  dispatched_at            timestamptz,
  started_at               timestamptz,
  finished_at              timestamptz,
  last_error_kind          text CHECK (last_error_kind IN ('retryable', 'rate_limited', 'auth_expired', 'permanent', 'unknown')),
  last_error_code          text,
  last_error_message       text,
  created_by_type          text NOT NULL CHECK (created_by_type IN ('user', 'api_key', 'mcp_oauth', 'automation', 'system')),
  created_by_user_id       uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at               timestamptz NOT NULL DEFAULT now(),
  updated_at               timestamptz NOT NULL DEFAULT now(),
  UNIQUE (id, workspace_id),
  FOREIGN KEY (post_target_id, social_account_id, brand_id, workspace_id)
    REFERENCES post_targets (id, social_account_id, brand_id, workspace_id) ON DELETE CASCADE
);
-- due jobs (the dispatcher claims with FOR UPDATE SKIP LOCKED)
CREATE INDEX publishing_jobs_due_idx ON publishing_jobs (run_at, priority DESC) WHERE status IN ('queued', 'retry_wait');
-- recovery of jobs whose worker died (lease expired)
CREATE INDEX publishing_jobs_stale_idx ON publishing_jobs (locked_until) WHERE status IN ('dispatched', 'running', 'reconciling');
-- at most one open job per target and kind
CREATE UNIQUE INDEX publishing_jobs_open_key ON publishing_jobs (post_target_id, kind)
  WHERE status NOT IN ('succeeded', 'failed', 'dead', 'cancelled');
CREATE UNIQUE INDEX publishing_jobs_provider_key ON publishing_jobs (social_account_id, provider_idempotency_key);
-- dead letter view
CREATE INDEX publishing_jobs_dead_idx ON publishing_jobs (workspace_id, finished_at DESC) WHERE status = 'dead';

CREATE TABLE publishing_attempts (
  id                  uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id        uuid NOT NULL,
  publishing_job_id   uuid NOT NULL,
  attempt_no          integer NOT NULL CHECK (attempt_no >= 1),
  idempotency_key     text NOT NULL UNIQUE,
  worker_id           text NOT NULL,
  fencing_token       bigint NOT NULL,
  request_hash        bytea NOT NULL,          -- sha256 of the normalized payload sent to the provider
  provider_state      jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(provider_state) = 'object'),
  outcome             text NOT NULL DEFAULT 'in_flight' CHECK (outcome IN ('in_flight', 'succeeded', 'retryable', 'rate_limited', 'auth_expired',
                        'permanent', 'unknown', 'reconciled_published', 'reconciled_not_found', 'resolved_manually', 'abandoned')),
  http_status         integer,
  error_code          text,
  error_message       text,                    -- redacted, never contains tokens
  retry_after_seconds integer CHECK (retry_after_seconds IS NULL OR retry_after_seconds >= 0),
  external_post_id    text,
  external_url        text,
  started_at          timestamptz NOT NULL DEFAULT now(),
  finished_at         timestamptz,
  UNIQUE (publishing_job_id, attempt_no),
  FOREIGN KEY (publishing_job_id, workspace_id) REFERENCES publishing_jobs (id, workspace_id) ON DELETE CASCADE
);
CREATE INDEX publishing_attempts_open_idx ON publishing_attempts (started_at) WHERE outcome IN ('in_flight', 'unknown');

CREATE TABLE publishing_logs (
  id                    uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id          uuid NOT NULL,
  publishing_job_id     uuid NOT NULL,
  publishing_attempt_id uuid REFERENCES publishing_attempts (id) ON DELETE CASCADE,
  level                 text NOT NULL CHECK (level IN ('debug', 'info', 'warn', 'error')),
  step                  text NOT NULL CHECK (step IN ('claim', 'lock', 'recheck', 'token_refresh', 'rate_check', 'upload', 'container',
                          'publish', 'first_comment', 'reconcile', 'release')),
  message               text NOT NULL,
  data                  jsonb NOT NULL DEFAULT '{}'::jsonb,  -- redacted; tokens are never written here
  created_at            timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (publishing_job_id, workspace_id) REFERENCES publishing_jobs (id, workspace_id) ON DELETE CASCADE
);
CREATE INDEX publishing_logs_job_idx ON publishing_logs (publishing_job_id, created_at);
CREATE INDEX publishing_logs_created_idx ON publishing_logs (created_at); -- retention

CREATE TABLE approval_requests (
  id                      uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id            uuid NOT NULL,
  brand_id                uuid NOT NULL,
  post_id                 uuid NOT NULL,
  post_version_id         uuid NOT NULL,
  content_hash            bytea NOT NULL,
  policy_snapshot         jsonb NOT NULL CHECK (jsonb_typeof(policy_snapshot) = 'object'), -- brands.approval_policy at submit time
  risk_level              text NOT NULL DEFAULT 'normal' CHECK (risk_level IN ('low', 'normal', 'high')),
  levels_required         smallint NOT NULL DEFAULT 1 CHECK (levels_required BETWEEN 0 AND 5),
  levels_approved         smallint NOT NULL DEFAULT 0 CHECK (levels_approved >= 0),
  status                  text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected', 'changes_requested', 'superseded', 'revoked', 'cancelled')),
  submitted_by_type       text NOT NULL CHECK (submitted_by_type IN ('user', 'api_key', 'mcp_oauth', 'automation', 'system')),
  submitted_by_user_id    uuid REFERENCES users (id) ON DELETE SET NULL,
  submitted_by_api_key_id uuid REFERENCES api_keys (id) ON DELETE SET NULL,
  submitted_at            timestamptz NOT NULL DEFAULT now(),
  due_at                  timestamptz,
  decided_at              timestamptz,
  created_at              timestamptz NOT NULL DEFAULT now(),
  updated_at              timestamptz NOT NULL DEFAULT now(),
  UNIQUE (id, workspace_id),
  CHECK (levels_approved <= levels_required),
  FOREIGN KEY (post_version_id, post_id, brand_id, workspace_id) REFERENCES post_versions (id, post_id, brand_id, workspace_id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX approval_requests_open_key ON approval_requests (post_id) WHERE status = 'pending';
CREATE INDEX approval_requests_pending_idx ON approval_requests (workspace_id, brand_id, submitted_at) WHERE status = 'pending';

CREATE TABLE approval_history (
  id                  uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id        uuid NOT NULL,
  approval_request_id uuid NOT NULL,
  level               smallint NOT NULL DEFAULT 1 CHECK (level BETWEEN 1 AND 5),
  action              text NOT NULL CHECK (action IN ('submitted', 'approved', 'rejected', 'changes_requested', 'commented', 'revoked', 'auto_approved', 'superseded')),
  comment             text NOT NULL DEFAULT '' CHECK (char_length(comment) <= 4000),
  actor_type          text NOT NULL CHECK (actor_type IN ('user', 'api_key', 'mcp_oauth', 'automation', 'system')),
  actor_user_id       uuid REFERENCES users (id) ON DELETE SET NULL,
  actor_api_key_id    uuid REFERENCES api_keys (id) ON DELETE SET NULL,
  via                 text NOT NULL DEFAULT 'web' CHECK (via IN ('web', 'api', 'mcp', 'automation')), -- "Approval via ChatGPT" = mcp
  content_hash        bytea NOT NULL,      -- the exact content the actor saw
  created_at          timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (approval_request_id, workspace_id) REFERENCES approval_requests (id, workspace_id) ON DELETE CASCADE
);
CREATE INDEX approval_history_request_idx ON approval_history (approval_request_id, created_at);
-- One actor cannot approve the same level twice: enforced in Go; a self-approval check rejects
-- approved_by = submitted_by when submitted_by_type is api_key/mcp_oauth flagged as AI agent (policy allow_ai_self_approval=false by default).

CREATE TABLE notifications (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  brand_id     uuid,                          -- filtered by the recipient's brand access when listed
  type         text NOT NULL CHECK (type IN ('approval_requested', 'approval_decided', 'post_published', 'post_failed', 'post_unknown',
                 'token_expiring', 'account_disconnected', 'automation_failed', 'ai_budget', 'security', 'system')),
  severity     text NOT NULL DEFAULT 'info' CHECK (severity IN ('info', 'warning', 'critical')),
  title        text NOT NULL,
  body         text NOT NULL DEFAULT '',
  link_path    text CHECK (link_path IS NULL OR link_path ~ '^/'), -- same-site path only
  data         jsonb NOT NULL DEFAULT '{}'::jsonb,
  channels     text[] NOT NULL DEFAULT '{in_app}',
  read_at      timestamptz,
  emailed_at   timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (workspace_id, user_id) REFERENCES workspace_members (workspace_id, user_id) ON DELETE CASCADE
);
CREATE INDEX notifications_unread_idx ON notifications (user_id, created_at DESC) WHERE read_at IS NULL;
CREATE INDEX notifications_created_idx ON notifications (created_at); -- retention

CREATE TRIGGER posting_rules_set_updated_at BEFORE UPDATE ON posting_rules FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER posting_slots_set_updated_at BEFORE UPDATE ON posting_slots FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER post_schedules_set_updated_at BEFORE UPDATE ON post_schedules FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER publishing_jobs_set_updated_at BEFORE UPDATE ON publishing_jobs FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER approval_requests_set_updated_at BEFORE UPDATE ON approval_requests FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Brand default posting rules from brands.publishing_rules (Phase 1 stored them as JSON).
INSERT INTO posting_rules (workspace_id, brand_id, timezone, min_interval_minutes, daily_post_limit, reels_min_lead_minutes, block_expired_content)
SELECT b.workspace_id, b.id, b.timezone,
  COALESCE((b.publishing_rules->>'min_interval_minutes')::int, 120),
  COALESCE((b.publishing_rules->>'daily_post_limit')::int, 0),
  COALESCE((b.publishing_rules->>'reels_min_lead_minutes')::int, 45),
  COALESCE((b.publishing_rules->>'block_expired_content')::boolean, true)
FROM brands b WHERE b.deleted_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS notifications;
DROP TABLE IF EXISTS approval_history;
DROP TABLE IF EXISTS approval_requests;
DROP TABLE IF EXISTS publishing_logs;
DROP TABLE IF EXISTS publishing_attempts;
DROP TABLE IF EXISTS publishing_jobs;
DROP TABLE IF EXISTS queue_pauses;
DROP TABLE IF EXISTS post_schedules;
DROP TABLE IF EXISTS posting_slots;
DROP TABLE IF EXISTS posting_rules;
