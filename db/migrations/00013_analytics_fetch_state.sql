-- +goose Up
-- When each published post and account may be asked for metrics again. Snapshots hold real data only; failures and
-- back-off live here.
CREATE TABLE analytics_fetch_state (
  subject_type      text NOT NULL CHECK (subject_type IN ('post', 'account')),
  subject_id        uuid NOT NULL, -- post_targets.id or social_accounts.id
  social_account_id uuid NOT NULL REFERENCES social_accounts (id) ON DELETE CASCADE,
  last_attempt_at   timestamptz NOT NULL,
  next_attempt_at   timestamptz NOT NULL,
  failure_count     integer NOT NULL DEFAULT 0 CHECK (failure_count >= 0),
  last_error_code   text,
  done              boolean NOT NULL DEFAULT false, -- the platform will never answer: stop asking
  PRIMARY KEY (subject_type, subject_id)
);
CREATE INDEX analytics_fetch_state_due_idx ON analytics_fetch_state (next_attempt_at) WHERE NOT done;

-- A platform that answered "too many requests" is left alone until then, so publishing keeps its quota.
CREATE TABLE analytics_provider_pauses (
  provider     text PRIMARY KEY,
  paused_until timestamptz NOT NULL,
  reason       text NOT NULL DEFAULT ''
);

-- +goose Down
DROP TABLE IF EXISTS analytics_provider_pauses;
DROP TABLE IF EXISTS analytics_fetch_state;
