-- +goose Up
-- brands.publishing_rules and brands.timezone are what a user saves; the engine reads posting_rules. Until now only
-- migration 00004 copied one into the other, so brands created or edited since were ignored. The application now writes
-- the brand-level row with every brand change; this brings existing brands up to date. Account-level rows, blackouts and
-- holidays stay as they are.
INSERT INTO posting_rules (workspace_id, brand_id, timezone, min_interval_minutes, daily_post_limit, reels_min_lead_minutes, duplicate_window_days, block_expired_content)
SELECT b.workspace_id, b.id, COALESCE(NULLIF(b.timezone, ''), NULLIF(w.timezone, ''), 'UTC'),
  LEAST(GREATEST(COALESCE((b.publishing_rules->>'min_interval_minutes')::int, 120), 0), 10080),
  LEAST(GREATEST(COALESCE((b.publishing_rules->>'daily_post_limit')::int, 0), 0), 1000),
  LEAST(GREATEST(COALESCE((b.publishing_rules->>'reels_min_lead_minutes')::int, 45), 0), 10080),
  CASE WHEN COALESCE((b.publishing_rules->>'duplicate_check')::boolean, true) THEN 30 ELSE 0 END,
  COALESCE((b.publishing_rules->>'block_expired_content')::boolean, true)
FROM brands b JOIN workspaces w ON w.id = b.workspace_id WHERE b.deleted_at IS NULL
ON CONFLICT (brand_id, social_account_id) DO UPDATE SET timezone = EXCLUDED.timezone, min_interval_minutes = EXCLUDED.min_interval_minutes,
  daily_post_limit = EXCLUDED.daily_post_limit, reels_min_lead_minutes = EXCLUDED.reels_min_lead_minutes,
  duplicate_window_days = CASE WHEN EXCLUDED.duplicate_window_days > 0 AND posting_rules.duplicate_window_days > 0 THEN posting_rules.duplicate_window_days ELSE EXCLUDED.duplicate_window_days END,
  block_expired_content = EXCLUDED.block_expired_content;

-- No time zone is assumed anywhere: the application always sends one, and UTC is the neutral default.
ALTER TABLE users ALTER COLUMN timezone SET DEFAULT 'UTC';
ALTER TABLE workspaces ALTER COLUMN timezone SET DEFAULT 'UTC';
ALTER TABLE brands ALTER COLUMN timezone SET DEFAULT 'UTC';
ALTER TABLE posting_rules ALTER COLUMN timezone SET DEFAULT 'UTC';
ALTER TABLE posting_slots ALTER COLUMN timezone SET DEFAULT 'UTC';
ALTER TABLE post_schedules ALTER COLUMN timezone SET DEFAULT 'UTC';
ALTER TABLE tcas_deadlines ALTER COLUMN timezone SET DEFAULT 'UTC';

-- +goose Down
-- The re-synced rules are what the brands say and are kept.
ALTER TABLE users ALTER COLUMN timezone SET DEFAULT 'Asia/Bangkok';
ALTER TABLE workspaces ALTER COLUMN timezone SET DEFAULT 'Asia/Bangkok';
ALTER TABLE brands ALTER COLUMN timezone SET DEFAULT 'Asia/Bangkok';
ALTER TABLE posting_rules ALTER COLUMN timezone SET DEFAULT 'Asia/Bangkok';
ALTER TABLE posting_slots ALTER COLUMN timezone SET DEFAULT 'Asia/Bangkok';
ALTER TABLE post_schedules ALTER COLUMN timezone SET DEFAULT 'Asia/Bangkok';
ALTER TABLE tcas_deadlines ALTER COLUMN timezone SET DEFAULT 'Asia/Bangkok';
