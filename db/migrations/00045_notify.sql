-- +goose Up
-- Notification preferences and the daily digest.
-- kind is what preferences are set for. The channels column (there since the table) now says where a notice goes:
-- in_app (the list), digest (the daily mail), email (mailed at once).
ALTER TABLE notifications ADD COLUMN kind text NOT NULL DEFAULT 'automation';
UPDATE notifications SET kind = CASE
  WHEN type = 'approval_requested' THEN 'approval_waiting'
  WHEN type = 'approval_decided' THEN 'approval_decided'
  WHEN type = 'post_published' THEN 'post_published'
  WHEN type IN ('post_failed', 'post_unknown') THEN 'post_problem'
  WHEN type IN ('token_expiring', 'account_disconnected') THEN 'account'
  WHEN type = 'ai_budget' THEN 'budget'
  WHEN type = 'security' THEN 'security'
  WHEN data ->> 'code' = 'emergency_stop' THEN 'emergency_stop'
  WHEN data ->> 'code' IN ('posts_overdue', 'series_paused', 'series_stopped') THEN 'decision_needed'
  WHEN data ->> 'code' IN ('tcas_missed', 'series_missed') THEN 'post_problem'
  WHEN data ->> 'code' IN ('queue_paused_long', 'brand_archived') THEN 'queue'
  WHEN data ->> 'code' LIKE 'billing%' THEN 'billing'
  ELSE 'automation' END;
CREATE INDEX notifications_list_idx ON notifications (user_id, workspace_id, created_at DESC, id DESC);

CREATE TABLE notification_preferences (
  workspace_id uuid NOT NULL,
  user_id      uuid NOT NULL,
  kind         text NOT NULL,
  in_app       boolean NOT NULL,
  email        text NOT NULL CHECK (email IN ('now', 'digest', 'off')),
  PRIMARY KEY (workspace_id, user_id, kind),
  FOREIGN KEY (workspace_id, user_id) REFERENCES workspace_members (workspace_id, user_id) ON DELETE CASCADE
);

CREATE TABLE digest_settings (
  workspace_id uuid NOT NULL,
  user_id      uuid NOT NULL,
  enabled      boolean NOT NULL,
  hour         smallint NOT NULL CHECK (hour BETWEEN 0 AND 23),
  PRIMARY KEY (workspace_id, user_id),
  FOREIGN KEY (workspace_id, user_id) REFERENCES workspace_members (workspace_id, user_id) ON DELETE CASCADE
);

-- One row per person, workspace and local day that has been looked at, with or without a mail: the key makes a second
-- digest of the same day impossible.
CREATE TABLE digest_runs (
  workspace_id uuid NOT NULL,
  user_id      uuid NOT NULL,
  local_date   date NOT NULL,
  sent         boolean NOT NULL DEFAULT false,
  created_at   timestamptz NOT NULL,
  PRIMARY KEY (workspace_id, user_id, local_date),
  FOREIGN KEY (workspace_id, user_id) REFERENCES workspace_members (workspace_id, user_id) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE digest_runs;
DROP TABLE digest_settings;
DROP TABLE notification_preferences;
DROP INDEX notifications_list_idx;
ALTER TABLE notifications DROP COLUMN kind;
