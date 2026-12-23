# Recovery tests

What happens to scheduled and publishing posts when parts of a running installation die, fill up, lose each other or are restored. Run on 2026-12-22 and 23 against the real `docker-compose.yml` stack.

The rule every test has to prove: **no post is sent twice, no post disappears without a visible status, and the system recovers by itself or says what to do.**

## Method

`scripts/recovery/run.py` builds the production images and starts them as the compose project `dsrecover`, with `scripts/recovery/override.yml` on top:

- a stub platform that speaks the Mastodon API and remembers every status it created. It is the record of what was really posted. It has its own certificate authority (`SSL_CERT_FILE`) and is reached through the same SSRF-safe client as a real server
- the application networks are internal, so the worker and the scheduler, which do the publishing, cannot reach the internet. `api` and the stub are also on a second network, only to publish their ports on the loopback address. No real platform is involved
- SeaweedFS as S3, Mailpit as SMTP, PostgreSQL built with `libfaketime`, the data and temporary volumes on size-limited `tmpfs`
- 8 stub accounts; each run publishes a batch (usually 16 posts, half at once, half scheduled within the next two minutes) and injects the fault while it is under way

After every run each post target is compared with the stub. The script exits with an error when a post was sent more than once, is marked published but is not at the stub, is at the stub but says anything other than published or "unknown, check the platform", is still unsettled after several minutes, or failed without a reason. Every batch has a name of its own, so posts of an earlier run on the same stack are never counted with it.

```bash
python3 scripts/recovery/run.py . build up setup all   # about two hours; needs Docker and openssl
python3 scripts/recovery/run.py . worker lost restore  # or single scenarios
python3 scripts/recovery/run.py . down
```

## Results

Final run on 2026-12-23 with images built from commit `5810e3e`.

| Fault | Result |
|---|---|
| `kill -9` of worker, scheduler, api, Redis, PostgreSQL, each down for 2, 20 and 90 s, then started again (15 runs, 16 posts each) | Every post published exactly once. PostgreSQL runs took the longest to settle (up to about 3 minutes) |
| Redis emptied (`FLUSHALL`) with posts queued | All 16 published once, settled in under 2 minutes (before the scheduler noticed an emptied Redis: about 5.5 minutes) |
| The platform creates the post but its answer never arrives, for 45 s | While it lasted the targets said unknown, "the platform's answer was lost, the same request is being sent again". Then all 12 published once; the stub saw 52 repeated requests with the same idempotency key |
| Temporary disk of the transcoder full, then freed | The video waited and was converted once there was room |
| Backup, `restore.sh` on the running installation, restart | Nothing published while paused; the old session was signed out; after Resume the held posts were published once, at the next time the posting rules allowed (about 4 minutes later) |
| Encryption key added, made active, `api keys rotate`, old key removed, with posts scheduled | Everything re-encrypted, nothing left; posts scheduled before and after the change published once |
| Database clock 5 minutes ahead, and 5 minutes behind, with posts due | All published once |

Earlier runs, on images built from `1ac5ca9` and the first fixes on it, also covered a full PostgreSQL data disk for 75 s (all published once after space was freed; the log says "no space left" while `/readyz` stays OK) and network cuts of about 75 s to Redis, PostgreSQL and the platform (all published once). They were not repeated in the final run.

### Two entries in the working files of the earlier runs

Those runs named batches by scenario only, so two runs on one stack were counted together:

- `before`, 12 targets with every name twice: two restore runs (the first stopped by `restore.sh` because the transcoder was still running), two different posts per name, each sent once.
- `clockahead`, 32 targets with 15 `FAILED` although the posts were at the stub: an aborted run and the clean one that followed (16 of 16 published). The 15 were not caused by the clock. An aborted lost-answer scenario had left the stub dropping its answers; those targets lost six answers each and were then reported as not published. That is the first bug below, seen on the real stack.

## Found and fixed

1. **A post that was online could be reported as "not published".** When a platform only promises to recognise a repeated request (Mastodon within 50 minutes, LINE), the engine read that as "the post is not there", repeated at once, and after six lost answers (about one minute) marked the target `FAILED`, inviting a person to send it again. Now the repeats are spread over several minutes, and while an answer is lost the target can only end as published or unknown (`TestRepeatSafeUnknownNeverBecomesNotPublished`, `TestLostAnswerStaysUnknownUntilSettled`).
2. **A full temporary disk used up a video's conversion attempts** within a minute. A shortage no longer counts as an attempt; only one that lasts 15 minutes ends the conversion, with a reason that says to free space and upload again (`TestFullDiskDoesNotUseUpConversionAttempts`).
3. **An emptied Redis** left e-mails, media processing and webhooks waiting up to 30 minutes. The scheduler keeps a marker in Redis; when it is gone, the waiting work is queued again within 10 seconds (`TestEmptiedRedisGetsItsWaitingWorkBack`).
4. **A backlog on one account** went out at about one post per 30 s, in no particular order. Now one job per account is handed out, earliest planned first (`TestBacklogOfOneAccountKeepsItsPlannedOrder`); a job that cannot start steps aside (`TestJobThatCannotStartDoesNotBlockItsAccount`).
5. **The API answered 500 while PostgreSQL was away.** It answers 503 with `Retry-After` (`TestDatabaseOutageAnswers503`).
6. **A full database disk** does not turn `/readyz` red. The monitoring stack measures the server's disks and has an alert rule for less than 10 % free. There is no Alertmanager: the alert shows in Prometheus and nobody is sent a message.

## Still open

- **After a restore, posts that went out after the backup are scheduled again.** A platform may recognise the repeat for a while (Mastodon: one hour) and later will not. The restore pauses publishing and says to compare the queue with what is online before resuming.
- If Redis comes back from its append-only file without its last second of writes, the marker survives; work lost in that second waits for the lease (publishing: 5 minutes) or the stale-task timeout (30 minutes).

## Limits of these tests

- The clock test moves only PostgreSQL's clock: the machine's clock is shared with other containers. Redis and the Go services kept real time.
- Once, in an early clock run, PostgreSQL exited when the offset was written during load and Docker started it again. It has not happened since the offset file is replaced atomically; the cause is assumed to be `libfaketime`, not proven.
- Only the Mastodon adapter and a stub of it; no real platform, no AWS S3 or R2. `web`, `caddy` and `mcp` were not part of the stack.
