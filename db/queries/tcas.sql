-- Queries owned by internal/tcas (Phase 5). Names are prefixed with Tcas.

-- name: TcasGetProgramByKey :one
SELECT * FROM tcas_programs
WHERE brand_id = @brand_id AND tcas_year = @tcas_year AND tcas_round = @tcas_round AND university = @university AND faculty = @faculty
  AND program = @program AND deleted_at IS NULL
FOR UPDATE;

-- name: TcasInsertProgram :one
INSERT INTO tcas_programs (workspace_id, brand_id, article_id, university, faculty, program, tcas_year, tcas_round, announcement_url, article_url,
  article_published_at, verification_status, source_updated_at, source_hash, notes)
VALUES (@workspace_id, @brand_id, sqlc.narg(article_id), @university, @faculty, @program, @tcas_year, @tcas_round, @announcement_url, sqlc.narg(article_url),
  sqlc.narg(article_published_at), @verification_status, sqlc.narg(source_updated_at), @source_hash, @notes)
RETURNING *;

-- name: TcasUpdateProgramData :one
UPDATE tcas_programs SET article_id = sqlc.narg(article_id), announcement_url = @announcement_url, article_url = sqlc.narg(article_url),
  article_published_at = sqlc.narg(article_published_at), verification_status = @verification_status, source_updated_at = sqlc.narg(source_updated_at),
  source_hash = @source_hash, notes = @notes
WHERE id = @id
RETURNING *;

-- name: TcasSetVerification :one
UPDATE tcas_programs SET verification_status = @verification_status, verified_by = sqlc.narg(verified_by), verified_at = sqlc.narg(verified_at)
WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL
RETURNING *;

-- name: TcasGetProgram :one
SELECT * FROM tcas_programs WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL;

-- name: TcasGetProgramForUpdate :one
SELECT * FROM tcas_programs WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL FOR UPDATE;

-- name: TcasListPrograms :many
SELECT * FROM tcas_programs WHERE workspace_id = @workspace_id AND deleted_at IS NULL
  AND (sqlc.narg(brand_ids)::uuid[] IS NULL OR brand_id = ANY(sqlc.narg(brand_ids)::uuid[]))
  AND (sqlc.narg(brand_id)::uuid IS NULL OR brand_id = sqlc.narg(brand_id)::uuid)
  AND (sqlc.narg(status)::text IS NULL OR verification_status = sqlc.narg(status)::text)
  AND (sqlc.narg(cursor_id)::uuid IS NULL OR id < sqlc.narg(cursor_id)::uuid)
ORDER BY id DESC LIMIT @row_limit;

-- name: TcasListProgramsToSync :many
SELECT p.workspace_id, p.id FROM tcas_programs p JOIN tcas_deadlines d ON d.tcas_program_id = p.id AND d.kind = 'application'
WHERE p.deleted_at IS NULL AND d.ends_on >= @from_date
ORDER BY p.id LIMIT @row_limit;

-- name: TcasGetDeadline :one
SELECT * FROM tcas_deadlines WHERE tcas_program_id = @tcas_program_id AND kind = @kind;

-- name: TcasInsertDeadline :one
INSERT INTO tcas_deadlines (workspace_id, brand_id, tcas_program_id, kind, starts_on, start_time, ends_on, end_time, timezone, ends_at)
VALUES (@workspace_id, @brand_id, @tcas_program_id, @kind, sqlc.narg(starts_on), sqlc.narg(start_time), @ends_on, sqlc.narg(end_time), @timezone, sqlc.narg(ends_at))
RETURNING *;

-- name: TcasUpdateDeadline :one
UPDATE tcas_deadlines SET starts_on = sqlc.narg(starts_on), start_time = sqlc.narg(start_time), ends_on = @ends_on, end_time = sqlc.narg(end_time),
  timezone = @timezone, ends_at = sqlc.narg(ends_at), revision = revision + 1
WHERE id = @id
RETURNING *;

-- name: TcasListReminders :many
SELECT * FROM tcas_reminders WHERE tcas_program_id = @tcas_program_id ORDER BY offset_kind, social_account_id;

-- name: TcasInsertReminder :one
INSERT INTO tcas_reminders (workspace_id, brand_id, tcas_program_id, offset_kind, social_account_id, dedupe_key, deadline_revision, planned_at, status, reason)
VALUES (@workspace_id, @brand_id, @tcas_program_id, @offset_kind, @social_account_id, @dedupe_key, @deadline_revision, sqlc.narg(planned_at), @status, sqlc.narg(reason))
ON CONFLICT (dedupe_key) DO NOTHING
RETURNING *;

-- name: TcasUpdateReminder :exec
UPDATE tcas_reminders SET deadline_revision = @deadline_revision, planned_at = sqlc.narg(planned_at), status = @status, reason = sqlc.narg(reason),
  post_id = sqlc.narg(post_id)
WHERE id = @id;

-- name: TcasListActiveAccountIDs :many
SELECT id FROM social_accounts WHERE workspace_id = @workspace_id AND brand_id = @brand_id AND deleted_at IS NULL AND status = 'active' ORDER BY id;

-- name: TcasRemindersByPost :many
SELECT * FROM tcas_reminders WHERE post_id = @post_id;

-- name: TcasIsReminderPost :one
-- The publishing engine always enforces the expiry of reminder posts, whatever the brand rule says.
SELECT EXISTS (SELECT 1 FROM tcas_reminders WHERE post_id = @post_id::uuid);

-- name: TcasWithdrawReminderApprovals :exec
UPDATE posts SET approved_version_id = NULL
WHERE id IN (SELECT post_id FROM tcas_reminders WHERE tcas_program_id = @tcas_program_id AND post_id IS NOT NULL)
  AND status IN ('APPROVED', 'SCHEDULED', 'QUEUED', 'PAUSED', 'FAILED');
