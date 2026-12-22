-- +goose Up
-- Plans are defined by the operator. A workspace without one is unlimited (only possible without billing).
CREATE TABLE plans (
  code        text PRIMARY KEY CHECK (code ~ '^[a-z0-9][a-z0-9_-]{0,39}$'),
  name        text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
  limits      jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(limits) = 'object'),
  features    jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(features) = 'object'),
  price_id    text UNIQUE,
  archived_at timestamptz,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER plans_set_updated_at BEFORE UPDATE ON plans FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- What the operator decided for one workspace; it wins over any subscription.
CREATE TABLE workspace_plan_overrides (
  workspace_id uuid PRIMARY KEY REFERENCES workspaces (id) ON DELETE CASCADE,
  plan_code    text NOT NULL REFERENCES plans (code),
  set_at       timestamptz NOT NULL DEFAULT now()
);

-- The payment provider's side. A workspace with a subscription cannot be removed: it would be charged for nothing.
CREATE TABLE workspace_subscriptions (
  workspace_id    uuid PRIMARY KEY REFERENCES workspaces (id) ON DELETE RESTRICT,
  customer_id     text NOT NULL UNIQUE,
  subscription_id text UNIQUE,
  plan_code       text REFERENCES plans (code),
  status          text NOT NULL DEFAULT '',
  grace_until     timestamptz,
  updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE billing_events (
  event_id    text PRIMARY KEY,
  received_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE plan_api_calls (
  workspace_id uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  month        date NOT NULL,
  calls        bigint NOT NULL DEFAULT 0,
  PRIMARY KEY (workspace_id, month)
);

-- One notice per limit and month, however often something runs into it.
CREATE TABLE plan_notices (
  workspace_id uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  limit_key    text NOT NULL,
  month        date NOT NULL,
  PRIMARY KEY (workspace_id, limit_key, month)
);

-- +goose Down
DROP TABLE plan_notices;
DROP TABLE plan_api_calls;
DROP TABLE billing_events;
DROP TABLE workspace_subscriptions;
DROP TABLE workspace_plan_overrides;
DROP TABLE plans;
