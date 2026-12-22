-- Made-up data for the performance check. Run by scripts/perf/seed, which creates the workspace and the users and
-- puts their ids in the temporary table cfg. Everything runs in one transaction. Times are relative to now.
BEGIN;
SELECT setseed(0.42);

INSERT INTO workspace_members (workspace_id, user_id, role_id, all_brands)
SELECT c.ws, u.id, r.id, u.id = c.manager_id FROM cfg c, (SELECT manager_id AS id FROM cfg UNION ALL SELECT limited_id FROM cfg) u,
  roles r WHERE r.workspace_id IS NULL AND r.key = 'manager';

-- 50 brands, 4 mock accounts each
CREATE TEMP TABLE b ON COMMIT DROP AS SELECT n, uuidv7() AS id FROM generate_series(0, 49) n;
INSERT INTO brands (id, workspace_id, name, slug, timezone, default_language, publishing_rules, approval_policy)
SELECT b.id, c.ws, 'Brand ' || lpad(b.n::text, 2, '0'), 'brand-' || b.n, 'Asia/Bangkok', 'en', c.rules, c.policy FROM b, cfg c;
INSERT INTO posting_rules (workspace_id, brand_id, timezone) SELECT c.ws, b.id, 'Asia/Bangkok' FROM b, cfg c;
INSERT INTO workspace_member_brands (member_id, brand_id, workspace_id)
SELECT m.id, b.id, c.ws FROM cfg c JOIN workspace_members m ON m.user_id = c.limited_id JOIN b ON b.n < 5;

CREATE TEMP TABLE a ON COMMIT DROP AS SELECT n, n % 50 AS brand_n, n / 50 AS slot, uuidv7() AS id FROM generate_series(0, 199) n;
INSERT INTO social_accounts (id, workspace_id, brand_id, provider, external_account_id, display_name)
SELECT a.id, c.ws, b.id, 'mock', 'perf-' || a.n, 'Mock account ' || a.n FROM a JOIN b ON b.n = a.brand_n, cfg c;

CREATE TEMP TABLE camp ON COMMIT DROP AS SELECT n, n % 50 AS brand_n, n / 50 AS slot, uuidv7() AS id FROM generate_series(0, 199) n;
INSERT INTO campaigns (id, workspace_id, brand_id, name) SELECT camp.id, c.ws, b.id, 'Campaign ' || camp.n FROM camp JOIN b ON b.n = camp.brand_n, cfg c;

-- 2000 media rows
CREATE TEMP TABLE m ON COMMIT DROP AS SELECT n, n % 50 AS brand_n, n / 50 AS slot, uuidv7() AS id FROM generate_series(0, 1999) n;
INSERT INTO media_assets (id, workspace_id, brand_id, kind, status, storage_driver, bucket, storage_key, original_name, mime_type, size_bytes, width, height,
  alt_text, tags, uploaded_by, created_at)
SELECT m.id, c.ws, b.id, 'image', 'ready', 'local', 'local', 'perf/' || m.id, 'picture-' || m.n || '.jpg', 'image/jpeg', 120000 + m.n, 1080, 1080,
  'Picture number ' || m.n, ARRAY['tag' || (m.n % 20)], c.manager_id, now() - (m.n * interval '6 hours')
FROM m JOIN b ON b.n = m.brand_n, cfg c;

-- 10000 posts: publish times spread from 17 months ago to 1 month ahead
CREATE TEMP TABLE p ON COMMIT DROP AS
SELECT g AS n, (g / 7 % 50)::int AS brand_n, uuidv7() AS id, uuidv7() AS version_id,
  date_trunc('minute', now() - interval '510 days' + (g * interval '540 days' / 10000)) AS at,
  random() AS r, 1 + (random() * 2)::int % 3 AS targets, 1 + (g % 3 = 0)::int + (g % 10 = 0)::int AS versions
FROM generate_series(1, 10000) g;
ALTER TABLE p ADD status text, ADD created timestamptz;
UPDATE p SET created = least(at, now()) - interval '3 days', status = CASE
  WHEN at > now() THEN CASE WHEN r < 0.86 THEN 'SCHEDULED' WHEN r < 0.93 THEN 'DRAFT' ELSE 'PENDING_REVIEW' END
  WHEN r < 0.855 THEN 'PUBLISHED' WHEN r < 0.885 THEN 'PARTIALLY_PUBLISHED' WHEN r < 0.925 THEN 'FAILED' WHEN r < 0.93 THEN 'UNKNOWN'
  WHEN r < 0.955 THEN 'DRAFT' WHEN r < 0.985 THEN 'CANCELLED' ELSE 'REJECTED' END;
UPDATE p SET targets = greatest(targets, 2) WHERE status = 'PARTIALLY_PUBLISHED';
CREATE UNIQUE INDEX ON p (n);

INSERT INTO posts (id, workspace_id, brand_id, campaign_id, title, status, status_changed_at, current_version_id, approved_version_id, created_by_type,
  created_by_user_id, first_published_at, created_at, updated_at)
SELECT p.id, c.ws, b.id, camp.id, 'Update ' || p.n || ' ' || (ARRAY['opening hours','new product','weekend event','service notice','team news'])[1 + p.n % 5],
  p.status, least(p.at, now()), p.version_id, CASE WHEN p.status IN ('PUBLISHED', 'PARTIALLY_PUBLISHED', 'SCHEDULED', 'FAILED') THEN p.version_id END,
  'user', c.manager_id, CASE WHEN p.status IN ('PUBLISHED', 'PARTIALLY_PUBLISHED') THEN p.at END, p.created, least(p.at, now())
FROM p JOIN b ON b.n = p.brand_n LEFT JOIN camp ON camp.brand_n = p.brand_n AND camp.slot = p.n % 10, cfg c;

INSERT INTO post_versions (id, workspace_id, brand_id, post_id, version_no, caption, content_hash, created_by_type, created_by_user_id, created_at)
SELECT CASE WHEN v = p.versions THEN p.version_id ELSE uuidv7() END, c.ws, b.id, p.id, v,
  'We are open this weekend. Post ' || p.n || ', revision ' || v || '. ' || repeat('Details for visitors and members. ', 1 + p.n % 8),
  sha256(convert_to(p.n || ':' || v, 'UTF8')), 'user', c.manager_id, p.created + v * interval '1 hour'
FROM p JOIN b ON b.n = p.brand_n CROSS JOIN LATERAL generate_series(1, p.versions) v, cfg c;

CREATE TEMP TABLE t ON COMMIT DROP AS
SELECT uuidv7() AS id, p.n AS post_n, p.id AS post_id, p.version_id, p.brand_n, a.id AS account_id, p.at, p.created, k,
  CASE p.status WHEN 'PARTIALLY_PUBLISHED' THEN CASE WHEN k = 0 THEN 'FAILED' ELSE 'PUBLISHED' END ELSE p.status END AS status
FROM p CROSS JOIN LATERAL generate_series(0, p.targets - 1) k JOIN a ON a.brand_n = p.brand_n AND a.slot = (p.n + k) % 4;
CREATE INDEX ON t (post_n);

INSERT INTO post_targets (id, workspace_id, brand_id, post_id, post_version_id, social_account_id, provider, status, scheduled_at, external_post_id,
  external_url, published_at, attempt_count, last_error_code, created_at, updated_at)
SELECT t.id, c.ws, b.id, t.post_id, t.version_id, t.account_id, 'mock', t.status,
  CASE WHEN t.status NOT IN ('DRAFT', 'PENDING_REVIEW', 'REJECTED') THEN t.at END,
  CASE WHEN t.status = 'PUBLISHED' THEN 'ext-' || t.id END, CASE WHEN t.status = 'PUBLISHED' THEN 'https://social.example.com/' || t.id END,
  CASE WHEN t.status = 'PUBLISHED' THEN t.at END, CASE WHEN t.status IN ('PUBLISHED', 'FAILED', 'UNKNOWN') THEN 1 ELSE 0 END,
  CASE WHEN t.status = 'FAILED' THEN 'mock_failure' END, t.created, least(t.at, now())
FROM t JOIN b ON b.n = t.brand_n, cfg c;

INSERT INTO post_schedules (workspace_id, brand_id, post_id, mode, scheduled_at, timezone, active, created_by, created_at)
SELECT c.ws, b.id, p.id, 'at', p.at, 'Asia/Bangkok', p.status = 'SCHEDULED', c.manager_id, p.created
FROM p JOIN b ON b.n = p.brand_n, cfg c WHERE p.status NOT IN ('DRAFT', 'PENDING_REVIEW', 'REJECTED');

INSERT INTO post_media (workspace_id, brand_id, post_version_id, media_asset_id, position)
SELECT c.ws, b.id, p.version_id, m.id, 0 FROM p JOIN b ON b.n = p.brand_n JOIN m ON m.brand_n = p.brand_n AND m.slot = p.n % 40, cfg c WHERE p.n % 5 < 3;

-- jobs: one for every target that was ever scheduled
CREATE TEMP TABLE j ON COMMIT DROP AS
SELECT uuidv7() AS job_id, t.id AS target_id, t.account_id, t.brand_n, t.at, t.created, CASE t.status WHEN 'SCHEDULED' THEN 'queued'
  WHEN 'PUBLISHED' THEN 'succeeded' WHEN 'FAILED' THEN 'failed' WHEN 'UNKNOWN' THEN 'dead' ELSE 'cancelled' END AS job_status
FROM t WHERE t.status IN ('SCHEDULED', 'PUBLISHED', 'FAILED', 'UNKNOWN', 'CANCELLED');
INSERT INTO publishing_jobs (id, workspace_id, brand_id, post_target_id, social_account_id, status, run_at, attempt_count, provider_idempotency_key,
  finished_at, started_at, created_by_type, created_at)
SELECT j.job_id, c.ws, b.id, j.target_id, j.account_id, j.job_status, j.at, CASE WHEN j.job_status IN ('queued', 'cancelled') THEN 0 ELSE 1 END,
  'perf-' || j.job_id, CASE WHEN j.job_status <> 'queued' THEN least(j.at, now()) END,
  CASE WHEN j.job_status IN ('succeeded', 'failed', 'dead') THEN j.at END, 'user', j.created
FROM j JOIN b ON b.n = j.brand_n, cfg c;

CREATE TEMP TABLE att ON COMMIT DROP AS SELECT uuidv7() AS id, j.job_id, j.at, j.job_status, j.account_id, j.brand_n FROM j
WHERE j.job_status IN ('succeeded', 'failed', 'dead');
INSERT INTO publishing_attempts (id, workspace_id, publishing_job_id, attempt_no, idempotency_key, worker_id, fencing_token, request_hash, outcome,
  started_at, finished_at)
SELECT att.id, c.ws, att.job_id, 1, 'perf-' || att.id, 'worker', 1, sha256(convert_to(att.id::text, 'UTF8')),
  CASE att.job_status WHEN 'succeeded' THEN 'succeeded' WHEN 'failed' THEN 'permanent' ELSE 'unknown' END, att.at, att.at + interval '2 seconds'
FROM att, cfg c;
INSERT INTO publishing_logs (workspace_id, publishing_job_id, publishing_attempt_id, level, step, message, created_at)
SELECT c.ws, att.job_id, att.id, 'info', s.step, 'step ' || s.step, att.at FROM att, unnest(ARRAY['claim', 'publish', 'release']) s(step), cfg c
WHERE att.at > now() - interval '90 days';
INSERT INTO api_usage (workspace_id, brand_id, social_account_id, provider, operation, occurred_at, publishing_attempt_id)
SELECT c.ws, b.id, att.account_id, 'mock', 'post_create', att.at, att.id FROM att JOIN b ON b.n = att.brand_n, cfg c;

-- approvals: waiting ones for posts under review, decided ones for a third of the rest
CREATE TEMP TABLE ar ON COMMIT DROP AS SELECT uuidv7() AS request_id, p.n, p.id AS post_id, p.version_id, p.brand_n, p.versions, p.created,
  CASE WHEN p.status = 'PENDING_REVIEW' THEN 'pending' ELSE 'approved' END AS astatus
FROM p WHERE p.status = 'PENDING_REVIEW' OR (p.status IN ('PUBLISHED', 'SCHEDULED') AND p.n % 3 = 0);
INSERT INTO approval_requests (id, workspace_id, brand_id, post_id, post_version_id, content_hash, policy_snapshot, levels_approved, status,
  submitted_by_type, submitted_by_user_id, submitted_at, decided_at)
SELECT ar.request_id, c.ws, b.id, ar.post_id, ar.version_id, sha256(convert_to(ar.n || ':' || ar.versions, 'UTF8')), c.policy,
  CASE WHEN ar.astatus = 'approved' THEN 1 ELSE 0 END, ar.astatus, 'user', c.manager_id, ar.created, CASE WHEN ar.astatus = 'approved' THEN ar.created END
FROM ar JOIN b ON b.n = ar.brand_n, cfg c;
INSERT INTO approval_history (workspace_id, approval_request_id, action, actor_type, actor_user_id, content_hash, created_at)
SELECT c.ws, ar.request_id, x.action, 'user', c.manager_id, sha256(convert_to(ar.n || ':' || ar.versions, 'UTF8')), ar.created
FROM ar CROSS JOIN LATERAL unnest(CASE WHEN ar.astatus = 'approved' THEN ARRAY['submitted', 'approved'] ELSE ARRAY['submitted'] END) x(action), cfg c;

-- analytics: 14 daily snapshots per published target, 540 days per account (mock data is "simulated")
INSERT INTO analytics_snapshots (workspace_id, brand_id, post_target_id, social_account_id, metric_date, impressions, reach, views, likes, comments, shares,
  engagements, fetched_at, is_simulated)
SELECT c.ws, b.id, t.id, t.account_id, (t.at + d * interval '1 day')::date, 100 * (d + 1) + t.post_n % 997, 80 * (d + 1) + t.post_n % 631,
  60 * (d + 1), 5 * (d + 1) + t.post_n % 37, d + t.post_n % 5, d, 7 * (d + 1) + t.post_n % 41, least(t.at + d * interval '1 day', now()), true
FROM t JOIN b ON b.n = t.brand_n CROSS JOIN generate_series(0, 13) d, cfg c
WHERE t.status = 'PUBLISHED' AND t.at + d * interval '1 day' <= now();
INSERT INTO account_analytics_snapshots (workspace_id, brand_id, social_account_id, metric_date, followers, follower_delta, reach, impressions, is_simulated)
SELECT c.ws, b.id, a.id, (now() - d * interval '1 day')::date, 1000 + a.n + (540 - d), 1, 200 + d % 50, 300 + d % 70, true
FROM a JOIN b ON b.n = a.brand_n CROSS JOIN generate_series(0, 539) d, cfg c;

-- 50000 audit rows
INSERT INTO audit_logs (workspace_id, brand_id, actor_type, actor_user_id, action, target_type, target_id, created_at)
SELECT c.ws, b.id, 'user', CASE WHEN g % 4 = 0 THEN c.owner_id ELSE c.manager_id END,
  (ARRAY['post.create', 'post.update', 'post.submit', 'post.approval.approved', 'post.schedule', 'media.upload_complete', 'auth.login', 'brand.update'])[1 + g % 8],
  'post', g::text, now() - (g * interval '540 days' / 50000)
FROM generate_series(1, 50000) g JOIN b ON b.n = g % 50, cfg c;

-- notifications of both managers, a fifth unread
INSERT INTO notifications (workspace_id, user_id, brand_id, type, title, body, read_at, created_at)
SELECT c.ws, u.id, b.id, 'post_published', 'Published: update ' || g, 'The post was published.',
  CASE WHEN g % 5 <> 0 THEN now() END, now() - (g * interval '17 months' / 5000)
FROM cfg c CROSS JOIN LATERAL (VALUES (c.manager_id), (c.limited_id)) u(id) CROSS JOIN generate_series(1, 5000) g JOIN b ON b.n = g % 50;

-- outbox history and automation rules with their runs
INSERT INTO outbox_events (workspace_id, topic, payload, status, available_at, dispatched_at, processed_at, created_at)
SELECT c.ws, 'notify.email', '{}', 'processed', at, at, at, at FROM cfg c CROSS JOIN LATERAL
  (SELECT now() - (g * interval '7 days' / 20000) AS at FROM generate_series(1, 20000) g) x;
CREATE TEMP TABLE au ON COMMIT DROP AS SELECT uuidv7() AS id, g AS n, g % 50 AS brand_n FROM generate_series(0, 99) g;
INSERT INTO automations (id, workspace_id, brand_id, name, trigger_type, trigger_config, actions, status, created_by_type, created_by_user_id)
SELECT au.id, c.ws, b.id, 'Rule ' || au.n, CASE WHEN au.n % 2 = 0 THEN 'deadline_approaching' ELSE 'post_failed' END, '{"days_before": 3}',
  '[{"type": "send_notification", "message": "check"}]', 'active', 'user', c.manager_id FROM au JOIN b ON b.n = au.brand_n, cfg c;
INSERT INTO automation_runs (workspace_id, automation_id, automation_version, trigger_event, dedupe_key, status, started_at, finished_at)
SELECT c.ws, au.id, 1, 'post_failed', 'perf:' || g, 'succeeded', now() - g * interval '2 days', now() - g * interval '2 days'
FROM au CROSS JOIN generate_series(1, 200) g, cfg c;
INSERT INTO articles (workspace_id, brand_id, url, title, status, content_hash, published_at)
SELECT c.ws, b.id, 'https://news.example.com/' || g, 'Article ' || g, 'published', 'x', now() - g * interval '2 hours'
FROM generate_series(1, 5000) g JOIN b ON b.n = g % 50, cfg c;

COMMIT;
ANALYZE;
