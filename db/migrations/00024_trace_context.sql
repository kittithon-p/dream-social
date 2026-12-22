-- +goose Up
-- The W3C traceparent of the request that queued the work, so that the process running it continues the trace.
-- NULL while tracing is off. It holds random identifiers only.
ALTER TABLE publishing_jobs ADD COLUMN trace_parent text;
ALTER TABLE outbox_events ADD COLUMN trace_parent text;

-- +goose Down
ALTER TABLE outbox_events DROP COLUMN trace_parent;
ALTER TABLE publishing_jobs DROP COLUMN trace_parent;
