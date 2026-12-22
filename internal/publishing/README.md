# internal/publishing — Publishing Engine

เครื่องยนต์เผยแพร่โพสต์แบบ Reliable Background Jobs ตาม MASTER_PROMPT §6.7 และ [ARCHITECTURE §8](../../docs/ARCHITECTURE.md)
สถานะ: ✅ ทำเสร็จและมี test (ทดสอบกับ Mock Provider 🧪 และ stub provider ที่ไม่ออกเน็ต — ไม่มีการโพสต์จริง)

- **PostgreSQL เป็นแหล่งความจริง**: `publishing_jobs` (คิวถาวร), `publishing_attempts` (write-ahead ก่อนเรียก provider), `publishing_logs` (log รายขั้นตอน ไม่มี secret)
- **Redis/Asynq เป็นแค่ตัวขนส่ง** job id (task type `publish:job`, TaskID = job id) ถ้า Redis หายหรือ worker ตาย `RecoverStale` กู้คืนจาก lease ที่หมดอายุ
- **ไม่รับประกัน exactly-once** (ADR-011): ใช้ idempotency key คงที่ต่อ target (`ds-<target_id>`) + สถานะ `UNKNOWN` + `Reconcile` ห้าม blind retry

package นี้ไม่มี HTTP handler: content-api (`internal/posts`, `internal/approval`) เรียกเมธอดของ `*Engine` ภายใน transaction ของตัวเอง (ผ่าน `posts.FromPublishing(engine)`)

## ตรวจสุขภาพบัญชี (`health_job.go`)

ตรวจวันละครั้งต่อบัญชี (ยกเว้น X ที่คิดเงินต่อการอ่าน) ถูกปฏิเสธสองครั้งติดจึงตั้งสถานะและพักคิวของบัญชี ถ้าบัญชีของแพลตฟอร์มเดียวกันล้มพร้อมกันตั้งแต่ 3 บัญชีและแทบไม่มีบัญชีใดใช้ได้ จะถือว่าแพลตฟอร์มหรือแอปมีปัญหา ไม่ตั้งสถานะใคร และ log แจ้งผู้ติดตั้งวันละครั้ง
**ข้อจำกัด:** ถ้าคนเดียวเปลี่ยนรหัสผ่านจนบัญชี 3 บัญชีขึ้นไปใช้ไม่ได้พร้อมกันและไม่มีบัญชีอื่นที่ใช้ได้ จะดูเหมือนแพลตฟอร์มมีปัญหา จึงไม่มีใครได้รับแจ้งจนถึงเวลาโพสต์

## Exported API (content-api / lead ใช้)

```go
// สร้าง (internal/app.BuildContent ทำให้แล้ว)
func New(d Deps, opt Options) *Engine
type Deps struct { Pool *pgxpool.Pool; Registry *social.Registry; Credentials CredentialStore; Media MediaResolver; Notifier Notifier; Log *slog.Logger; Scheduling *scheduling.Service }
func OptionsFrom(c config.PublishingConfig) Options
type KeyringCredentials struct{ Keys *security.Keyring }           // CredentialStore ค่าเริ่มต้น (AAD "social_credential:<account_id>")
type CredentialFuncs struct{ Keys; Load; Save }                     // adapter ของ socialaccounts.LoadCredential/SaveCredential

// interface ที่ engine ต้องการ (เล็กที่สุด ไม่ import package ของ content-api)
type Notifier interface { PublishResult(ctx context.Context, q *store.Queries, workspaceID, brandID, postID, targetID uuid.UUID, status, detail string) error }
type CredentialStore interface {
	LoadCredential(ctx context.Context, q *store.Queries, accountID uuid.UUID) (social.Credential, error) // ไม่มีแถว → wrap pgx.ErrNoRows
	SaveCredential(ctx context.Context, q *store.Queries, workspaceID, accountID uuid.UUID, authType string, c social.Credential) error
}
type MediaResolver interface {
	SignedURL(ctx context.Context, storageKey string, ttl time.Duration) (string, error)
	Open(ctx context.Context, storageKey string) (io.ReadCloser, error)
}

// เรียกภายใน transaction ของผู้เรียก (q จาก WithTx) — ผู้เรียกตรวจสิทธิ์ / CanAccessBrand / audit.Record เอง
func (e *Engine) Schedule(ctx context.Context, q *store.Queries, in ScheduleInput) ([]TargetSchedule, error)    // mode at | queue | next_slot
func (e *Engine) PublishNow(ctx context.Context, q *store.Queries, in ScheduleInput) ([]TargetSchedule, error)
func (e *Engine) ScheduleTargets(ctx context.Context, q *store.Queries, post store.Post, targetIDs []uuid.UUID, runAt time.Time, actor string, actorUserID *uuid.UUID) ([]TargetSchedule, error) // ไม่ตรวจกฎ (automation)
func (e *Engine) RescheduleTargets(ctx context.Context, q *store.Queries, workspaceID uuid.UUID, targetIDs []uuid.UUID, at time.Time) ([]TargetSchedule, error)
func (e *Engine) CancelTargets(ctx context.Context, q *store.Queries, workspaceID uuid.UUID, targetIDs []uuid.UUID, reason string) error
func (e *Engine) RetryTarget(ctx context.Context, q *store.Queries, workspaceID, targetID uuid.UUID) error         // เฉพาะ FAILED/UNKNOWN
func (e *Engine) RetryFailedTargets(ctx context.Context, q *store.Queries, workspaceID, postID uuid.UUID) (retried, checking int, err error) // partial success; ตัวที่อาจโพสต์ไปแล้วจะถูกตรวจสอบเท่านั้น ไม่ส่งซ้ำ
func (e *Engine) ResolveTarget(ctx context.Context, q *store.Queries, workspaceID, targetID uuid.UUID, published bool, externalURL string) error // คนยืนยันผล UNKNOWN
func (e *Engine) ApplyPause(ctx context.Context, q *store.Queries, pause store.QueuePause) (int, error)   // หลัง INSERT queue_pauses
func (e *Engine) ApplyResume(ctx context.Context, q *store.Queries, pause store.QueuePause) (int, error)  // หลัง resume queue_pauses
func (e *Engine) RecomputePost(ctx context.Context, q *store.Queries, postID uuid.UUID) (string, bool, error)
func (e *Engine) Scheduling() *scheduling.Service                                                       // AvailableSlots, Validate, IsPaused

type ScheduleInput struct {
	WorkspaceID, BrandID, PostID, VersionID uuid.UUID // VersionID = uuid.Nil → current version
	Mode string; At *time.Time                        // at: At (UTC) หรือ LocalDate+LocalTime+Timezone
	LocalDate, LocalTime, Timezone string             // "2006-01-02", "15:04", IANA (DST-safe, เวลาที่ไม่มีอยู่จริงเลื่อนไปเวลาถัดไป)
	Priority int16; ActorType string; ActorUserID *uuid.UUID
}
type TargetSchedule struct { TargetID uuid.UUID `json:"target_id"`; ScheduledAt time.Time `json:"scheduled_at"`; Status string `json:"status"` }

// worker / scheduler
func (e *Engine) ProcessTask(ctx context.Context, t *asynq.Task) error   // Asynq handler ของ TaskType = "publish:job"
func (e *Engine) ProcessJob(ctx context.Context, jobID uuid.UUID) error
func (e *Engine) Dispatch(ctx context.Context, queue Enqueuer) (int, error)   // ทุก 5 วินาที
func (e *Engine) RecoverStale(ctx context.Context) (int, error)               // ทุก 30 วินาที
func (e *Engine) ResumeExpiredPauses(ctx context.Context) (int, error)        // ทุก 1 นาที
func (e *Engine) CleanupLogs(ctx context.Context) (int64, error)              // ทุก 1 ชั่วโมง (PUBLISHING_LOG_RETENTION)
func (e *Engine) Periodic(s *scheduler.Scheduler, queue Enqueuer)             // ลงทะเบียน 4 งานข้างบนพร้อม advisory lock
```

### Error ที่คืนให้ content-api

| กรณี | `*httpx.Error` |
|---|---|
| ผิดกฎการโพสต์ | 422 `schedule_rule_violation` ข้อความภาษาไทย, `Details`: `"<target_id>": "min_interval,daily_limit"` (code คงที่: `min_interval, daily_limit, reels_lead_time, duplicate_content, content_expired, blackout, holiday, in_past, account_paused, queue_paused, emergency_stop`) |
| ไม่มีเวลาว่างตามกฎ | 422 `no_available_slot` |
| เวลา/โหมดไม่ถูกต้อง | 422 `invalid_schedule_time` |
| บัญชีถูกปิด/ลบ, บัญชีคนละแบรนด์ | 422 `account_unavailable` / `brand_mismatch` |
| ยังไม่อนุมัติเวอร์ชันนี้ (นโยบายต้องอนุมัติ) | 409 `not_approved` |
| สถานะไม่ถูกต้อง (กำลังเผยแพร่, ส่งใหม่ตัวที่สำเร็จแล้ว ฯลฯ) | 409 `invalid_post_state` / `version_superseded` / `brand_inactive` |
| ไม่พบ / คนละ workspace | 404 `not_found` |

เมื่อ Schedule ตรงกับ queue pause ที่ active อยู่ จะไม่ error: target ได้สถานะ `PAUSED` พร้อมเหตุผล และถูกตั้งเวลาใหม่เมื่อ resume ส่วน PublishNow ระหว่าง pause จะได้ 422 (`queue_paused` / `emergency_stop`)

## ค่า config (env)

| Env | Options | ค่าเริ่มต้น |
|---|---|---|
| `ALLOW_REAL_PUBLISHING` | `RealPublishingEnabled` | `false` — provider จริงถูกเรียกเฉพาะเมื่อเป็น `true` **และ** บัญชี `publish_mode = 'live'` |
| `PUBLISH_TIMEOUT` | `Timeout` | 2m |
| `PUBLISH_VIDEO_TIMEOUT` | `VideoTimeout` | 10m (reel/short/video/story หรือมีไฟล์วิดีโอ) |
| `PUBLISH_MAX_ATTEMPTS` | `MaxAttempts` | 6 |
| `PUBLISHING_LOG_RETENTION` | `LogRetention` | 2160h (90 วัน) |
| `MEDIA_URL_TTL` | `MediaURLTTL` | อายุ signed URL ของสื่อที่ส่งให้ provider |

ค่าภายใน (ไม่มี env): backoff base 30s / cap 1h (full jitter), job+account lease 2m ต่ออายุทุก 30s, lease ไม่ว่างแล้วรอ 30s, pause re-check 5m, refresh skew 5m, refresh timeout 15s, reconcile timeout 1m, reconcile window 24h, dispatch batch 100

## State machine

`posts.status` = สถานะรวม คำนวณจาก target ของ **current version** (`AggregateStatus`, ใน transaction เดียวกับการเปลี่ยน target) ส่วน `post_targets.status` คือสถานะแยกตามบัญชี

```mermaid
stateDiagram-v2
    APPROVED --> SCHEDULED: Schedule (at / queue / next_slot)
    APPROVED --> QUEUED: PublishNow
    SCHEDULED --> QUEUED: Dispatch (ถึงเวลา)
    SCHEDULED --> PAUSED: ApplyPause / worker เจอ pause
    QUEUED --> PAUSED: worker เจอ pause (job กลับคิว +5m)
    PAUSED --> SCHEDULED: ApplyResume / ResumeExpiredPauses (เวลาเลยแล้ว → เวลาถัดไปที่ผ่านกฎ)
    SCHEDULED --> CANCELLED: CancelTargets
    QUEUED --> CANCELLED: CancelTargets / version ใหม่ / ถูกถอนอนุมัติ
    QUEUED --> EXPIRED: expires_at ผ่านแล้ว (re-check ก่อนเรียก provider)
    QUEUED --> PROCESSING: worker ถือ lease + เขียน attempt (write-ahead)
    PROCESSING --> PUBLISHED: สำเร็จ
    PROCESSING --> QUEUED: Retryable / RateLimited (retry_wait + backoff หรือ Retry-After)
    PROCESSING --> FAILED: Permanent / AuthExpired / brand_mismatch / real_publishing_disabled / ครบ max_attempts (dead)
    PROCESSING --> UNKNOWN: timeout หลังส่ง request
    UNKNOWN --> PUBLISHED: Reconcile พบโพสต์ (reconciled_published)
    UNKNOWN --> QUEUED: Reconcile ยืนยันว่าไม่มี (definitive) → ส่งใหม่อย่างปลอดภัย
    UNKNOWN --> UNKNOWN: Reconcile ตอบไม่ได้ → รอคนยืนยัน (ResolveTarget) ห้าม blind retry
    FAILED --> QUEUED: RetryTarget (คนกด)
    UNKNOWN --> FAILED: ResolveTarget(published=false)
```

สถานะรวมของโพสต์ (ไม่นับ CANCELLED เว้นแต่ทุกตัว CANCELLED): มี PROCESSING → `PROCESSING` · มี QUEUED/SCHEDULED/PAUSED → `QUEUED`/`SCHEDULED`/`PAUSED` · PUBLISHED ทั้งหมด → `PUBLISHED` · PUBLISHED บางตัว + FAILED/UNKNOWN/EXPIRED → `PARTIALLY_PUBLISHED` · ไม่มี PUBLISHED และมี UNKNOWN → `UNKNOWN` · FAILED ทั้งหมด → `FAILED` · EXPIRED ทั้งหมด → `EXPIRED` · ตั้ง `posts.first_published_at` เมื่อมี target แรกที่ PUBLISHED · engine ไม่แตะสถานะ DRAFT/PENDING_REVIEW/REJECTED (ของ approval workflow)

## Job lifecycle (`publishing_jobs.status`)

```
queued ──Dispatch (FOR UPDATE SKIP LOCKED)──► dispatched ──worker StartJob──► running ──► succeeded | failed | dead
   ▲            │ enqueue error → queued              │ lease หมด (worker ตาย) → RecoverStale → reconciling
   │            │ lease หมด (task หายจาก Redis) → RecoverStale → queued                            │
   └── retry_wait ◄── Retryable/RateLimited ───────────┘                      reconciling ──Dispatch──► worker Reconcile
cancelled ◄── CancelTargets / version ใหม่ / ถูกถอนอนุมัติ / content expired
```

- **หนึ่ง job เปิดต่อ target+kind** (unique index `publishing_jobs_open_key`) และ `provider_idempotency_key = ds-<target_id>` คงที่ตลอดชีวิต target: RetryTarget / reschedule หลัง cancel ใช้ `ReopenJob` เปิด job เดิมใหม่ (attempt ใหม่ได้ `idempotency_key = ds-<target_id>-a<n>`)
- **Dispatcher** (cmd/scheduler ทุก 5s ภายใต้ advisory lock): `ClaimDueJobs` + `ClaimReconcilingJobs` → target SCHEDULED→QUEUED → enqueue Asynq `publish:job` (TaskID = job id, queue `critical`) → enqueue ล้มเหลว → `RequeueJob` +10s
- **RecoverStale** (ทุก 30s): lease หมดอายุ — `dispatched` → `queued`, `running` → `reconciling` (เพราะ provider อาจโพสต์ไปแล้ว)
- **Worker `ProcessJob`** ทำตามลำดับ:
  1. claim ใต้ row lock (ลำดับ lock ทุกที่: post → target → job) — job ที่ไม่ runnable/จบแล้วข้าม (duplicate delivery ไม่มีผล)
  2. (a) re-check แบรนด์: `target.brand_id = account.brand_id = post.brand_id` + workspace ตรงกัน ไม่ตรง → FAILED `brand_mismatch` ไม่เรียก provider
  3. (b) โพสต์ยังเผยแพร่ได้, target เป็น current version, เป็น approved version เมื่อนโยบายแบรนด์ต้องอนุมัติ (`ApprovalRequired`) ไม่ผ่าน → CANCELLED
  4. (d) `expires_at` ผ่านแล้ว → EXPIRED · (c) queue pause / emergency stop → PAUSED + job กลับคิว 5 นาที · บัญชี `needs_reconnect` → FAILED `auth_expired`
  5. guard โพสต์จริง: provider ที่ไม่ใช่ mock ต้อง `RealPublishingEnabled` **และ** `publish_mode = live` ไม่งั้น FAILED `real_publishing_disabled` (ข้อความไทยชัดเจน)
  6. (g) `rate_limited_until` ยังไม่หมด → retry_wait ถึงเวลานั้น
  7. (e) `AcquireAccountLease` (fencing token) ถ้ามีคนถืออยู่ → queued +30s · `StartJob` (attempt_count+1) หรือ `StartReconcile` (ไม่นับ attempt)
  8. (f) token ใกล้หมดอายุ + provider เป็น `social.Refresher` → refresh ใต้ `LockSocialCredential` (FOR UPDATE) แล้วบันทึก token ใหม่ที่เข้ารหัส · refresh ถูกปฏิเสธ → บัญชี `needs_reconnect`, target FAILED `auth_expired`, แจ้งเตือน
  9. (h) สร้าง `publishing_attempts` (request_hash = sha256 ของ payload ที่ normalize, provider_state จาก `LatestProviderState`) + target PROCESSING ใน transaction เดียว แล้วจึงเรียก provider (`Checkpoint` บันทึก provider_state ระหว่างทาง)
  10. (i) `Publish` ด้วย timeout (2m / วิดีโอ 10m) ระหว่างนั้นต่ออายุ job + account lease ทุก 30s
  11. (j) ผลลัพธ์: success → PUBLISHED (คอมเมนต์แรกล้มเหลวบันทึก `first_comment_failed` แต่โพสต์ยัง PUBLISHED) · Retryable/RateLimited → retry_wait (Retry-After หรือ exp backoff + full jitter base 30s cap 1h; RateLimited ตั้ง `rate_limited_until`) · ครบ max_attempts → job `dead` + target FAILED (dead letter) · Permanent → FAILED · AuthExpired → ถ้า refresh ได้และยังไม่ได้ refresh ในรอบนี้ ทำ token หมดอายุแล้ว retry ทันที (refresh 1 ครั้ง) ไม่งั้น `needs_reconnect` · Unknown → target UNKNOWN, job reconciling แล้ว `Reconcile` ทันที
  12. (k) คำนวณสถานะรวมของโพสต์ · (l) `publishing_logs` ทุกขั้น (claim, lock, recheck, token_refresh, rate_check, upload, publish, reconcile, release) ไม่มี token · (m) `Notifier.PublishResult` ใน savepoint (error ของ notifier ไม่ทำให้ผลการเผยแพร่หาย)
  13. ปล่อย account lease (เฉพาะเมื่อ fencing token ยังตรง) — ผลลัพธ์ทุกครั้งเขียนเฉพาะเมื่อ job ยังเป็นของ worker นี้ (`locked_by`) worker เก่าที่ฟื้นกลับมาเขียนทับไม่ได้

## Tests

`TEST_DATABASE_URL=... go test -race ./internal/publishing/ ./internal/scheduling/`

| Test | สิ่งที่พิสูจน์ (§16) |
|---|---|
| `TestScenario01WorkerCrashMidPublish` | worker ตายหลัง provider โพสต์แล้ว → lease หมด → reconciling → Reconcile พบโพสต์, publish ถูกเรียก 1 ครั้ง |
| `TestScenario02RedisLossRecovery` | enqueue ล้มเหลว → กลับคิว; task หายจาก Redis → RecoverStale → เผยแพร่ครั้งเดียว |
| `TestDispatchThroughAsynq` | Dispatch ผ่าน asynq client จริง (miniredis), TaskID = job id, ProcessTask เผยแพร่ |
| `TestScenario03TokenExpiredRefresh` | refresh ก่อนโพสต์ (token ใหม่เข้ารหัส, log ไม่มี secret), refresh ถูกปฏิเสธ → needs_reconnect + auth_expired, 401 → refresh 1 ครั้ง |
| `TestScenario04ProviderTimeoutUnknownReconcile` | timeout → UNKNOWN → พบโพสต์; request หาย → ไม่พบแบบ definitive → ส่งใหม่; ตอบไม่ได้ → คง UNKNOWN ไม่ dispatch ซ้ำ จนคนยืนยัน |
| `TestScenario05RateLimitRetryAfter` | Retry-After 60s, `rate_limited_until` บล็อกโพสต์อื่นของบัญชีเดียวกัน |
| `TestScenario06DuplicateDispatch` | 3 worker ได้ job เดียวกัน → provider ถูกเรียก 1 ครั้ง, idempotency key เดิม |
| `TestScenario08CancelBeforeTime` | ยกเลิกก่อนเวลา → job cancelled, provider ไม่ถูกเรียก, ตั้งเวลาใหม่ใช้ job เดิม |
| `TestScenario09PartialSuccess` | 1 สำเร็จ 1 ล้มเหลว → PARTIALLY_PUBLISHED, RetryFailedTargets ส่งใหม่เฉพาะตัวที่ล้มเหลว |
| `TestScenario10CrossBrand` | บัญชีถูกย้ายไปแบรนด์อื่น → brand_mismatch, provider ไม่ถูกเรียก |
| `TestScenario11ContentExpiredWhileQueued` | หมดอายุระหว่างรอ → EXPIRED |
| `TestScenario13ConcurrentDispatchers` | 4 dispatcher พร้อมกัน 30 jobs → ไม่มี job ถูก claim ซ้ำ |
| `TestScenario15DowntimeCatchUp` | ระบบล่ม 3 วัน → job ค้างถูกเผยแพร่ครั้งเดียว, ตัวที่หมดอายุแล้วเป็น EXPIRED |
| `TestRealPublishingDisabledGuard` | provider จริงถูกเรียกเฉพาะ ALLOW_REAL_PUBLISHING=true + live |
| `TestDeadLetterAfterMaxAttempts` | backoff + full jitter, ครบ max_attempts → dead + FAILED |
| `TestQueuePauseAndResume` | emergency stop → PAUSED (worker re-check), resume → ตั้งเวลาใหม่แล้วเผยแพร่ |
| `TestScheduleRejectsRuleViolations` | 422 + code ต่อ target, next_slot หาเวลาที่ผ่านกฎ, not_approved, 404 ข้าม workspace |
| `TestLeaseHeartbeatDuringLongPublish` | provider ช้ากว่า lease → heartbeat ต่ออายุ, RecoverStale ไม่แย่ง job |
| `TestFirstCommentFailureKeepsPostPublished`, `TestAggregateStatus`, `TestBackoffFullJitter`, `TestApprovalRequired` | กติกาย่อย |

ผลการทดสอบของ scheduling อยู่ใน [../scheduling/README.md](../scheduling/README.md)
