-- +goose Up
-- scripts/ops/backup.sh records each backup it has checked, so the operator's setup page can say when the last one was.
CREATE TABLE backup_runs (
  id          bigserial PRIMARY KEY,
  finished_at timestamptz NOT NULL DEFAULT now(),
  size_bytes  bigint NOT NULL DEFAULT 0 CHECK (size_bytes >= 0),
  offsite     boolean NOT NULL DEFAULT false
);

-- +goose Down
DROP TABLE backup_runs;
