-- name: AutoFireWaiting :one
-- A run of this rule for this event is queued and not yet done.
SELECT EXISTS (SELECT 1 FROM outbox_events WHERE topic = 'automation.fire' AND status IN ('pending', 'dispatched')
  AND payload->>'automation_id' = @automation_id::text AND payload->'event'->>'key' = @dedupe_key::text);
