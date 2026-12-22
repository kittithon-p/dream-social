-- name: LatestBackupRun :one
SELECT * FROM backup_runs ORDER BY finished_at DESC, id DESC LIMIT 1;
