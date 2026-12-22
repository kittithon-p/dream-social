# Recovery tests

What happens to scheduled and publishing posts when parts of a running installation die, fill up, lose each other or are restored. Run on 2026-12-22 against the real `docker-compose.yml` stack.

The rule every test has to prove: **no post is sent twice, no post disappears without a visible status, and the system recovers by itself or says what to do.**

## Method

`scripts/recovery/run.py` builds the production images and starts them as the compose project `dsrecover`, with `scripts/recovery/override.yml` on top:

- a stub platform that speaks the Mastodon API and remembers every status it created. It is the record of what was really posted. It has its own certificate authority (`SSL_CERT_FILE`) and is reached through the same SSRF-safe client as a real server
- the application networks are internal, so the worker and the scheduler, which do the publishing, cannot reach the internet. `api` and the stub are also on a second network, only to publish their ports on the loopback address. No real platform is involved
- SeaweedFS as S3, Mailpit as SMTP, PostgreSQL built with `libfaketime`, the data and temporary volumes on size-limited `tmpfs`
- 8 stub accounts; each run publishes a batch (usually 16 posts, half at once, half scheduled within the next two minutes) and injects the fault while it is under way

After every run each post target is compared with the stub: posted more than once, published but not at the stub, at the stub but not published, still unsettled after several minutes, or failed without a reason.

```bash
python3 scripts/recovery/run.py . build up setup all   # about two hours; needs Docker and openssl
python3 scripts/recovery/run.py . worker lost restore  # or single scenarios
python3 scripts/recovery/run.py . down
```

## Results

| Fault | Result |
|---|---|
| `kill -9` of worker, scheduler, api, Redis, PostgreSQL, each down for 2, 20 and 90 s, then started again (15 runs) | Every post published exactly once. PostgreSQL runs took the longest to settle (up to about 4 minutes) |
| Redis emptied (`FLUSHALL`) with posts queued | All published once, after about 5.5 minutes (the publishing jobs are handed out again after their 5 minute dispatch lease) |
| PostgreSQL data disk full for 75 s | All published once after space was freed. The logs say "no space left"; `/readyz` kept answering OK, so monitor the disk itself |
| Temporary disk of the transcoder full | **Fixed**, see below. Space freed in time: converted. Space never freed: after 15 minutes the video is kept as uploaded with the reason "ran out of disk space" |
| Database clock 5 minutes ahead, and 5 minutes behind, with posts due | All published once |
| Network to Redis, PostgreSQL or the platform cut for about 75 s | All published once |
| The platform creates the post but its answer never arrives, for 45 s | All published once; the stub saw 28 repeated requests with the same idempotency key. **Fixed** for longer outages, see below |
| Backup, `restore.sh` on the running installation, restart | Nothing published while paused; the old session was signed out; after Resume the held posts were published once |
| Encryption key added, made active, `api keys rotate`, old key removed, with posts scheduled | Everything re-encrypted, nothing left; posts scheduled before and after the change published once |

## Found and fixed

1. **A post that was online could be reported as "not published".** When a platform only promises to recognise a repeated request (Mastodon within 50 minutes, LINE), the engine read that as "the post is not there", repeated at once, and after six lost answers (about one minute) marked the target `FAILED`, inviting a person to send it again. Now the repeats are spread over several minutes, and when they run out the target is `UNKNOWN` ("check the platform"). Test: `TestRepeatSafeUnknownNeverBecomesNotPublished`.
2. **A full temporary disk used up a video's conversion attempts** within a minute and ended as "could not be converted". A shortage no longer counts as an attempt; only one that lasts 15 minutes ends the conversion, with a reason that says to free space and upload again. Test: `TestFullDiskDoesNotUseUpConversionAttempts`.

## Found afterwards and fixed

These came out of the runs above and were fixed with tests; the stack runs below have not been repeated with them yet.

- **An emptied Redis** left e-mails, media processing and webhooks waiting up to 30 minutes. The scheduler now keeps a marker in Redis; when it is gone, the waiting work is queued again within 10 seconds (`TestEmptiedRedisGetsItsWaitingWorkBack`, `TestDispatchedJobsCanBeTakenBack`).
- **A backlog on one account** went out at about one post per 30 s, in no particular order. All due jobs of the account were handed out together and collided. Now one job per account is handed out, earliest planned first, every second (`TestBacklogOfOneAccountKeepsItsPlannedOrder`). A job that fails before it can start waits longer each time and is given up after about an hour, so it cannot hold the account back (`TestJobThatCannotStartDoesNotBlockItsAccount`).
- **The API answered 500 while PostgreSQL was away.** It answers 503 with `Retry-After`; the OAuth token endpoint answers `temporarily_unavailable` (`TestDatabaseOutageAnswers503`).
- **A full database disk** does not turn `/readyz` red. The monitoring stack now measures the server's disks (node-exporter) and has an alert rule for less than 10 % free. There is no Alertmanager in the stack: the alert shows in Prometheus and nobody is sent a message, so connect one or look there.

## Still open

- **After a restore, posts that went out after the backup are scheduled again.** A platform may recognise the repeat for a while (Mastodon: one hour) and later will not. The restore pauses publishing and says to compare the queue with what is online before resuming.
- If Redis comes back from its append-only file without its last second of writes, the marker survives; work lost in that second waits for the lease (publishing: 5 minutes) or the stale-task timeout (30 minutes).

## Limits of these tests

- The clock test moves only PostgreSQL's clock: the machine's clock is shared with other containers. Redis and the Go services kept real time.
- In the first clock run PostgreSQL exited when the offset was written during load and Docker started it again. It did not happen again once the offset file was replaced atomically; the cause is assumed to be `libfaketime`, not proven.
- Only the Mastodon adapter and a stub of it; no real platform, no AWS S3 or R2. `web`, `caddy` and `mcp` were not part of the stack.
- The kill runs used images built before the two fixes; the later scenarios were run with them.
