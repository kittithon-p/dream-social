-- Queries owned by internal/automation (Phase 5). Names are prefixed with Auto.

-- name: AutoCreate :one
INSERT INTO automations (workspace_id, brand_id, name, description, trigger_type, trigger_config, conditions, actions, status, max_runs_per_hour,
  created_by_type, created_by_user_id)
VALUES (@workspace_id, @brand_id, @name, @description, @trigger_type, @trigger_config, @conditions, @actions, @status, @max_runs_per_hour,
  @created_by_type, sqlc.narg(created_by_user_id))
RETURNING *;

-- name: AutoGet :one
SELECT * FROM automations WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL;

-- name: AutoGetForUpdate :one
SELECT * FROM automations WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL FOR UPDATE;

-- name: AutoList :many
SELECT * FROM automations WHERE workspace_id = @workspace_id AND deleted_at IS NULL
  AND (sqlc.narg(brand_ids)::uuid[] IS NULL OR brand_id = ANY(sqlc.narg(brand_ids)::uuid[]))
  AND (sqlc.narg(brand_id)::uuid IS NULL OR brand_id = sqlc.narg(brand_id)::uuid)
ORDER BY created_at DESC;

-- name: AutoUpdate :one
UPDATE automations SET name = @name, description = @description, trigger_type = @trigger_type, trigger_config = @trigger_config,
  conditions = @conditions, actions = @actions, max_runs_per_hour = @max_runs_per_hour, version = version + 1
WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL
RETURNING *;

-- name: AutoSetStatus :one
UPDATE automations SET status = @status WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL RETURNING *;

-- name: AutoSoftDelete :execrows
UPDATE automations SET deleted_at = now(), status = 'paused' WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL;

-- name: AutoListActiveForTrigger :many
SELECT * FROM automations
WHERE workspace_id = @workspace_id AND brand_id = @brand_id AND trigger_type = @trigger_type AND status = 'active' AND deleted_at IS NULL
ORDER BY created_at;

-- name: AutoListActiveScheduled :many
SELECT a.*, b.timezone AS brand_timezone FROM automations a JOIN brands b ON b.id = a.brand_id
WHERE a.trigger_type = 'scheduled_time' AND a.status = 'active' AND a.deleted_at IS NULL AND b.deleted_at IS NULL
ORDER BY a.id;

-- name: AutoCountRecentRuns :one
SELECT COUNT(*)::bigint FROM automation_runs
WHERE automation_id = @automation_id AND started_at > @since AND status NOT IN ('skipped_rate', 'skipped_loop');

-- name: AutoInsertRun :one
INSERT INTO automation_runs (workspace_id, automation_id, automation_version, trigger_event, dedupe_key, chain, chain_depth, status, input, output, error, finished_at)
VALUES (@workspace_id, @automation_id, @automation_version, @trigger_event, @dedupe_key, @chain::uuid[], @chain_depth, @status, @input, @output,
  sqlc.narg(error), sqlc.narg(finished_at))
ON CONFLICT (automation_id, dedupe_key) DO NOTHING
RETURNING *;

-- name: AutoGetRunByKey :one
SELECT * FROM automation_runs WHERE automation_id = @automation_id AND dedupe_key = @dedupe_key;

-- name: AutoReclaimStaleRun :one
UPDATE automation_runs SET started_at = now() WHERE id = @id AND status = 'running' AND started_at < @stale_before RETURNING *;

-- name: AutoFinishRun :exec
UPDATE automation_runs SET status = @status, output = @output, error = sqlc.narg(error), finished_at = now() WHERE id = @id;

-- name: AutoTouchLastRun :exec
UPDATE automations SET last_run_at = now() WHERE id = @id;

-- name: AutoListRuns :many
SELECT * FROM automation_runs WHERE workspace_id = @workspace_id AND automation_id = @automation_id
  AND (sqlc.narg(cursor_id)::uuid IS NULL OR id < sqlc.narg(cursor_id)::uuid)
ORDER BY id DESC LIMIT @row_limit;
