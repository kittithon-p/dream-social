# Performance check

A check of the API, the MCP list tools and the scheduler jobs with a large made-up data set, on a developer laptop. It finds slow spots; it is not a capacity test (one user, one request at a time, no publishing).

## Method

Data set (`scripts/perf/seed`, one workspace): 50 brands, 200 mock accounts, 10,000 posts over 18 months with versions, targets, schedules, jobs and attempts, 2,000 media rows, 50,000 audit rows, 10,000 notifications, 228,000 post snapshots and 108,000 account snapshots, 100 active automation rules.

Machine: Apple M1, PostgreSQL 18 in Docker with default settings (128 MB shared buffers, 4 MB work_mem). **Other work kept the load average between 8 and 23 on 8 cores.** The same request varied several-fold from one run to the next, so the numbers show orders of magnitude, and before/after pairs were taken by alternating between the two builds (each with its own copy of the database).

The users are ordinary members with the Manager role, one with access to all brands and one limited to 5 of them.

```sh
docker run -d --name ds-perf-pg -e POSTGRES_USER=test -e POSTGRES_PASSWORD=test -e POSTGRES_DB=dream_social_perf -p 127.0.0.1:55470:5432 postgres:18-alpine -c shared_preload_libraries=auto_explain,pg_stat_statements
docker run -d --name ds-perf-redis -p 127.0.0.1:55471:6379 redis:8-alpine
go run ./scripts/perf/seed          # refuses any host but this machine, and database names not ending in _perf
scripts/perf/stack.sh start         # api on :18080, mcp-server on :18083
node scripts/perf/measure.mjs       # p50 and p95 of the API and the MCP list tools
scripts/perf/jobs.sh                # scheduler jobs
scripts/perf/stack.sh stop
```

Plans came from `auto_explain` (`log_min_duration`, `log_analyze`, `log_buffers`), switched off again before timing.

## API, baseline (before the changes), 30 requests each

Everything outside analytics was fast enough:

| Request (all 50 brands) | p50 ms | p95 ms | Response |
|---|---:|---:|---:|
| Calendar, month | 29 | 38 | 933 KB |
| Calendar, week | 12 | 17 | 179 KB |
| Queue | 14 | 18 | 88 KB |
| Post lists and filters | 3–5 | 5–6 | 34 KB |
| Post search without a match | 12 | 19 | |
| Approvals | 8 | 25 | |
| Dashboard requests | 3–4 | 7–18 | |
| Media library, search, tag | 3 | 4 | |
| Notifications | 3–4 | 3–14 | |
| MCP list and get tools | 3–16 | 4–32 | |

Analytics was not:

| Request | p50 ms | p95 ms |
|---|---:|---:|
| Overview, 30 days | 1433 | 3402 |
| Overview, 1 year | 5564 | 11906 |
| Top posts, 30 days | 276 | 468 |
| Top posts, 1 year | 2525 | 4256 |
| Compare by brand, 30 days | 367 | 794 |
| Best times | 416 | 573 |
| Account figures, 30 days (1.3 MB) | 42 | 46 |
| CSV export, 30 days | 349 | 1290 |

Under heavier load the one-year overview passed the 30 s request timeout and answered **500**. For the user limited to 5 brands the 30-day overview took 71 ms.

## Causes

1. **No index for the published targets of a period.** Every analytics report starts with them. PostgreSQL read all 20,000 targets and, using a generic plan, expected one row where 2,000 came back, so it joined brands, accounts and campaigns by nested loops:

   ```text
   Nested Loop Left Join  (rows=1) (actual rows=2060)   Join Filter: c.id = p.campaign_id   Rows Removed by Join Filter: 335891
     -> Seq Scan on post_targets pt  (rows=1) (actual rows=2060)  Rows Removed by Filter: 18024
     ...
     SubPlan 2 -> Seq Scan on publishing_attempts t (actual rows=0) Rows Removed by Filter: 17617
   ```
2. **`time.LoadLocation` on every call.** The report code turned each publish time into the brand's calendar day and loaded the time zone database each time (65 µs), more than once per post. This is Go time, not visible in any query plan.
3. **A year of snapshots is read row by row.** 177,000 rows, sorted on disk:

   ```text
   Sort (rows=46) (actual rows=177312)  Sort Method: external merge  Disk: 17024kB
     -> Bitmap Heap Scan on analytics_snapshots (actual rows=177312)  Buffers: shared hit=6977
   ```
4. A related gap: publishing jobs were indexed by target only while open. Listing a target's jobs read the whole table.

## Changes

- Migration `00027_performance_indexes.sql`: published targets by time, jobs by target, and the rare attempts that set a publication time late.
- `internal/analytics`: time zones are loaded once and kept.

Tried and not kept: forcing custom plans (as often slower as faster) and a different snapshot order (no gain under the plan PostgreSQL actually chooses).

## Before and after

In PostgreSQL (median of 5 to 7 runs, same session settings):

| Query | Before | After |
|---|---:|---:|
| Published targets, 63 days | 167 ms | 69 ms |
| Published targets, 398 days | 1384 ms | 669 ms |
| Jobs of one target | 23.7 ms | 0.1 ms |

The report function alone, one-year overview, same database, without and with the time zone cache: 4.8 s and 3.4 s → 1.3 s and 0.7 s (two rounds).

Through the API, builds alternating request by request (10 each, load 9–17):

| Request | Before p50 / p95 ms | After p50 / p95 ms |
|---|---:|---:|
| Overview, 30 days | 593 / 2816 | 142 / 2203 |
| Overview, 1 year | 2604 / 6141 | 672 / 3188 |
| Top posts, 30 days | 232 / 384 | 86 / 106 |
| Top posts, 1 year | 1316 / 1642 | 454 / 979 |
| Compare by brand, 30 days | 252 / 327 | 67 / 93 |
| Best times | 351 / 412 | 101 / 134 |
| Account figures, 30 days | 39 / 44 | 40 / 43 |
| CSV export, 30 days | 263 / 273 | 73 / 87 |

## Scheduler jobs (after, 7 runs)

| Job | Median ms | Max ms |
|---|---:|---:|
| Dispatch, nothing due | 4.7 | 20 |
| Dispatch, 100 jobs due | 1146 | 1552 |
| Outbox relay, 100 events | 112 | 235 |
| Automation tick, 100 rules | 119 | 248 |
| Analytics retention | 58 | 356 |
| All others (recovery, pauses, log and data retention, token refresh, cleanups, polls) | under 6 | under 310 |

The jobs over 100 ms are many short statements, not a slow one (`pg_stat_statements`: the slowest is the snapshot retention delete, 39 ms on average). Dispatch costs about 11 ms per job, one transaction each.

## One-year reports: aggregated in the database

Period reports (overview, compare, top posts, export) need, for each published target and metric, only the last value before the period and the last one up to its end. The database now finds those (one row per target) instead of sending every snapshot to Go; a test compares the result with the computation over the full history on random data with gaps (`TestPostsMatchesTheFullHistory`). Best times still reads the history.

One-year overview over all 50 brands (12,800 targets, 177,000 snapshots):

| Measured | Time | Load average |
|---|---:|---|
| Report function, before this change | 1.3 s and 0.7 s | 9–17 |
| Report function, after | 0.39 s and 0.40 s | 9–16 |
| Through the API, after (p50 / p95 of 12) | 3.7 / 7.3 s | 29–20 |

The last line shows how far a busy machine stretches these numbers; it is not comparable with the others. No roll-up table is used, so there is nothing to keep in step with the snapshots.

## Second round: after the next set of features

Same method and data set, on the build that added publishing times, templates, the setup and plan screens, article pictures and more fields in post lists (migrations up to 00034). Calendar, queue, lists, dashboard, analytics and the dispatcher were measured again.

**Nothing became slower.** Over 200 ms (p50) are only the one-year reports: overview 643 ms and top posts 479 ms (p95 1070 and 621 ms; load average 11–22).

| Also measured (p50) | ms |
|---|---:|
| Calendar month, 50 brands | 23 |
| Queue, post search, dashboard requests, notifications | 2–7 |
| Analytics, 30 days and best times | 45–127 |
| Dispatch, 100 jobs due | 396 (about 4 ms a job) |
| Outbox relay, 100 events | 71 |
| Automation tick, 100 rules | 52 |

**Read load before numbers.** The same build at a load average of 30–40 was 4 to 8 times slower (one-year overview 2.5 s, dispatch of 100 jobs 1.9 s). Alternating requests between the previous and the new build at that load gave the same times for both, which is how to tell a busy machine from a regression.

## Still slow, not changed

- The month calendar of 50 brands is 933 KB, and the MCP `get_calendar` tool refuses it as too large (it asks to narrow the filters).
- Not measured: many users at once, uploads, publishing itself, the AI calls, and analytics collection.
