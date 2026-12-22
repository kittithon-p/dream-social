-- +goose Up
-- Set by "api plans assign-unassigned": such a workspace has a plan, but nobody pays or vouches for it in particular.
ALTER TABLE workspace_plan_overrides ADD COLUMN bulk boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE workspace_plan_overrides DROP COLUMN bulk;
