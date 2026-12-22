-- +goose Up
-- An article an AI client imported has not been announced to automation rules yet. The first import by a person or an
-- integration announces it, even when nothing changed.
ALTER TABLE articles ADD COLUMN unannounced_event text CHECK (unannounced_event IN ('published', 'updated'));

-- +goose Down
ALTER TABLE articles DROP COLUMN IF EXISTS unannounced_event;
