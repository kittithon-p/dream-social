-- +goose Up
-- Whether an ordinary API key set a series or an automation up or last changed what it says. Where the brand waits for a
-- person for what such a key sends, the posts of both wait too (ADR-023).
ALTER TABLE post_series ADD COLUMN by_api_key boolean NOT NULL DEFAULT false;
ALTER TABLE automations ADD COLUMN by_api_key boolean NOT NULL DEFAULT false;
-- A rule of that kind made or rewrote this post. It stays so however the rule is changed afterwards.
ALTER TABLE posts ADD COLUMN by_key_rule boolean NOT NULL DEFAULT false;

-- What was there before is read from the audit trail. Entries older than the audit retention are gone, and a key that took
-- over a series of the person behind it cannot be told from that person continuing it: those stay false.
WITH entry AS (
  SELECT a.id, a.created_at, a.action, a.actor_type, a.actor_user_id, a.metadata->>'series_id' AS series_id,
    a.actor_type = 'api_key' AND k.is_ai_agent IS NOT TRUE AS by_key
  FROM audit_logs a LEFT JOIN api_keys k ON k.id = a.actor_api_key_id
  WHERE a.action IN ('post.series_create', 'post.series_update', 'post.series_resume')
), written AS ( -- who last wrote what the series says
  SELECT DISTINCT ON (series_id) series_id, actor_user_id, by_key FROM entry
  WHERE action <> 'post.series_resume' ORDER BY series_id, created_at DESC, id DESC
), resumed AS ( -- how its present owner, if somebody else, last continued it: that is how a series is taken over
  SELECT DISTINCT ON (e.series_id) e.series_id, e.by_key FROM entry e
  JOIN post_series s ON s.id::text = e.series_id AND s.created_by = e.actor_user_id
  WHERE e.action = 'post.series_resume' ORDER BY e.series_id, e.created_at DESC, e.id DESC
)
UPDATE post_series s SET by_api_key = true
FROM written w LEFT JOIN resumed r ON r.series_id = w.series_id
WHERE w.series_id = s.id::text AND (w.by_key OR (r.by_key AND w.actor_user_id IS DISTINCT FROM s.created_by));

WITH written AS (
  SELECT DISTINCT ON (a.target_id) a.target_id, a.actor_type = 'api_key' AND k.is_ai_agent IS NOT TRUE AS by_key
  FROM audit_logs a LEFT JOIN api_keys k ON k.id = a.actor_api_key_id
  WHERE a.action IN ('automation.create', 'automation.update') ORDER BY a.target_id, a.created_at DESC, a.id DESC
)
UPDATE automations m SET by_api_key = true FROM written w WHERE w.target_id = m.id::text AND w.by_key;

UPDATE posts p SET by_key_rule = true
FROM automation_runs r JOIN automations m ON m.id = r.automation_id AND m.by_api_key
WHERE p.id::text = r.output ->> 'post_id' AND p.workspace_id = r.workspace_id AND p.source = 'automation';

-- +goose Down
ALTER TABLE post_series DROP COLUMN by_api_key;
ALTER TABLE automations DROP COLUMN by_api_key;
ALTER TABLE posts DROP COLUMN by_key_rule;
