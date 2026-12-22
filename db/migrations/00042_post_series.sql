-- +goose Up
-- Recurring posts and several dates for one post (FR-CMP-033, FR-CMP-034). The times of a series are written down when
-- it is made; each becomes a post of its own, shortly before it is due.
CREATE TABLE post_series (
  id                uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id      uuid NOT NULL,
  brand_id          uuid NOT NULL,
  source_post_id    uuid NOT NULL,
  source_version_id uuid NOT NULL,
  timezone          text NOT NULL,
  rule              jsonb NOT NULL,
  state             text NOT NULL DEFAULT 'active' CHECK (state IN ('active', 'paused', 'stopped')),
  pause_reason      text NOT NULL DEFAULT '',
  created_by        uuid NOT NULL REFERENCES users (id),
  made_by_ai        boolean NOT NULL DEFAULT false, -- set up by an AI agent: the approval rules keep applying
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now(),
  UNIQUE (id, workspace_id),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (source_post_id, workspace_id) REFERENCES posts (id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (source_version_id) REFERENCES post_versions (id) ON DELETE CASCADE
);
CREATE INDEX post_series_brand_idx ON post_series (workspace_id, brand_id);
CREATE TRIGGER post_series_set_updated_at BEFORE UPDATE ON post_series FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE post_occurrences (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  series_id    uuid NOT NULL,
  workspace_id uuid NOT NULL,
  local_at     text NOT NULL,       -- YYYY-MM-DD HH:MM in the series' time zone
  due_at       timestamptz NOT NULL,
  state        text NOT NULL DEFAULT 'planned'
               CHECK (state IN ('planned', 'waiting', 'scheduled', 'skipped', 'missed', 'cancelled')),
  reason_code  text NOT NULL DEFAULT '',
  post_id      uuid,
  notified_at  timestamptz,
  -- never twice, whatever restarts in between
  UNIQUE (series_id, local_at),
  FOREIGN KEY (series_id, workspace_id) REFERENCES post_series (id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (post_id, workspace_id) REFERENCES posts (id, workspace_id) ON DELETE SET NULL (post_id)
);
CREATE INDEX post_occurrences_due_idx ON post_occurrences (state, due_at);
CREATE INDEX post_occurrences_post_idx ON post_occurrences (post_id) WHERE post_id IS NOT NULL;

-- +goose Down
DROP TABLE post_occurrences;
DROP TABLE post_series;
