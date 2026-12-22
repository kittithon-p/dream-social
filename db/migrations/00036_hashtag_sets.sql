-- +goose Up
-- Saved groups of hashtags of a brand (FR-CMP-006).
CREATE TABLE hashtag_sets (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id uuid NOT NULL,
  brand_id     uuid NOT NULL,
  name         text NOT NULL CHECK (name <> '' AND char_length(name) <= 60),
  tags         text[] NOT NULL CHECK (cardinality(tags) BETWEEN 1 AND 60),
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX hashtag_sets_name_key ON hashtag_sets (brand_id, lower(name));
CREATE TRIGGER hashtag_sets_set_updated_at BEFORE UPDATE ON hashtag_sets FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE hashtag_sets;
