# Non-Functional Requirements — Dream Social

> ความต้องการที่ไม่ใช่ฟังก์ชัน · อัปเดต 2026-12-21 · ที่มา [MASTER_PROMPT.md](requirements/MASTER_PROMPT.md) §2, §5, §6.5, §6.7, §12, §13, §14, §15, §16, §19 · เกี่ยวข้อง: [FUNCTIONAL_REQUIREMENTS.md](FUNCTIONAL_REQUIREMENTS.md), [SECURITY.md](SECURITY.md), [DEPLOYMENT.md](DEPLOYMENT.md), [TEST_PLAN.md](TEST_PLAN.md)
>
> ป้ายสถานะ: ✅ Implemented (Phase 1) · 🧪 Mock/Simulated · ⏳ Planned (Phase N) · 🔑 Waiting for credentials/approval
>
> ตัวเลขเป้าหมายเป็นค่าที่ **เสนอ** สำหรับ single VPS และโหลดที่คาดไว้ใน §1 ต้องวัดจริงก่อนอ้างว่าผ่าน (ยังไม่มี load test ใน Phase 1)

## 1. Assumed Load Profile (ใช้กำหนดเป้าหมาย)

| ตัวแปร | ค่าที่สมมติ (MVP) | ค่าที่ต้องรองรับก่อนต้องเปลี่ยนสถาปัตยกรรม |
| - | - | - |
| Workspaces | 1 | 50 |
| Brands | 2 | 200 |
| Social accounts | 10-20 | 1,000 |
| ผู้ใช้พร้อมกัน (active sessions) | ≤ 10 | 200 |
| โพสต์ (post targets) ต่อวัน | 20-50 | 5,000 |
| โพสต์ที่ตั้งเวลาตรงนาทีเดียวกัน (burst) | ≤ 10 | 200 |
| API requests (ไม่นับ static) | < 5 req/s เฉลี่ย, burst 50 req/s | 200 req/s |
| VPS | 2-4 vCPU, 4-8 GB RAM, SSD (เจ้าของมีอยู่แล้ว ต้องยืนยันสเปก) | - |

## 2. Performance (NFR-PERF)

| ID | Requirement | Target | วิธีวัด | Phase | สถานะ |
| - | - | - | - | - | - |
| NFR-PERF-01 | Latency ของ REST API แบบ CRUD (อ่าน/เขียนรายการเดียว, list หน้าละ ≤ 50) | p95 < 300 ms, p99 < 800 ms ที่โหลด §1 (วัดที่ API ไม่รวม network ของผู้ใช้) | Prometheus histogram ของ HTTP + k6 load test | 1 (วัด) / 7 (load test) | ✅ มี metrics endpoint · ⏳ ยังไม่ได้วัด/ไม่มี load test |
| NFR-PERF-02 | Scheduler drift: เวลาจริงที่ scheduler ตรวจพบงานถึงกำหนด เทียบกับเวลาที่ตั้ง | < 60 วินาที (p99), เป้าหมายปกติ < 10 วินาที | metric `schedule_lag_seconds` | 2 | ⏳ (outbox relay ทำงานทุก 2 วินาที ✅) |
| NFR-PERF-03 | Publish dispatch: เวลาตั้งแต่ `scheduled_at` ถึง worker เริ่มเรียก provider | p95 ≤ 60 วินาที (ไม่นับเวลาประมวลผลฝั่ง provider และกรณี rate limit/pause) | `publishing_attempts.started_at - scheduled_at` | 2-3 | ⏳ |
| NFR-PERF-04 | Dashboard/หน้าหลักของ web โหลดครั้งแรก | LCP < 2.5 s, INP < 200 ms, CLS < 0.1 บน 4G/mid-range mobile | Lighthouse/Web Vitals | 1-7 | ⏳ |
| NFR-PERF-05 | Calendar เดือนที่มี 500 โพสต์ | render < 1 s หลังได้ข้อมูล, API < 500 ms p95 | Playwright + metrics | 2 | ⏳ |
| NFR-PERF-06 | Webhook ขาเข้า (CMS) ตอบกลับ | < 2 วินาที (ประมวลผลต่อแบบ async ผ่าน outbox) | metrics | 4 | ⏳ |
| NFR-PERF-07 | MCP tool call แบบอ่าน | p95 < 1 s; tool ที่ใช้เวลานาน (publish) คืน `QUEUED` ทันทีและไม่บล็อก (claude.ai timeout 240 วินาที) | metrics | 4 | ⏳ |
| NFR-PERF-08 | ประมวลผลสื่อ | resize รูป < 5 วินาที/รูป; transcode วิดีโอ ≤ 2× ความยาววิดีโอ (1080p) โดยไม่กระทบ API (คิวแยก, concurrency จำกัด) | job metrics | 2-5 | ⏳ |

## 3. Availability, Backup & Recovery (NFR-AVL)

สภาพแวดล้อมเป้าหมายคือ **VPS เครื่องเดียว** + Cloudflare + AWS S3 จึงไม่ตั้งเป้า high availability แบบหลายเครื่อง แต่ต้องกู้คืนได้เร็วและไม่เสียข้อมูลสำคัญ

| ID | Requirement | Target | Phase | สถานะ |
| - | - | - | - | - |
| NFR-AVL-01 | Availability ของ API/web (รายเดือน ไม่นับ maintenance ที่ประกาศ) | ≥ 99.5% (downtime ≤ ~3.6 ชม./เดือน) | 7 | ⏳ (วัดด้วย uptime monitor ภายนอก) |
| NFR-AVL-02 | การเผยแพร่ตามเวลาไม่ขึ้นกับ web/UI | ถ้า web ล่ม scheduler/worker ยังเผยแพร่ได้ (process แยก) | 1 | ✅ โครงสร้าง (api/worker/scheduler แยก binary) |
| NFR-AVL-03 | **RPO** (ข้อมูลที่ยอมเสียได้) ของ PostgreSQL | ขั้นต่ำ: `pg_dump` รายวัน + ก่อน deploy = RPO ≤ 24 ชม. (ก่อน MVP go-live) · เป้าหมาย: ≤ 15 นาที ด้วย WAL archiving/PITR ไป S3 เมื่อเจ้าของอนุมัติค่า storage (PRD Q15) | 7 (ขั้นต่ำต้องเสร็จก่อน MVP go-live) | ⏳ |
| NFR-AVL-04 | **RTO** (เวลากู้ระบบ) | ≤ 4 ชม. เมื่อ VPS เสีย (provision ใหม่ + restore + DNS) และ ≤ 30 นาทีเมื่อ process/container ล่ม (restart อัตโนมัติ) | 7 | ⏳ (docker compose `restart` policy ตาม [DEPLOYMENT.md](DEPLOYMENT.md)) |
| NFR-AVL-05 | Backup | PostgreSQL backup อัตโนมัติ เข้ารหัส เก็บนอก VPS (S3 คนละ prefix/bucket), ทดสอบ restore อย่างน้อยเดือนละครั้ง และก่อน go-live | 7 | ⏳ |
| NFR-AVL-06 | Redis เป็นข้อมูลที่สร้างใหม่ได้ | Redis หายทั้งหมดต้องไม่ทำให้งานหาย (สร้างคิวจาก PostgreSQL ได้) | 1 | ✅ outbox requeue · `TestRelaySurvivesRedisOutage`, `TestRequeueLostTasksAndIdempotentProcessing` · Redis ตั้ง AOF + `noeviction` ใน `docker-compose.yml` |
| NFR-AVL-07 | Graceful shutdown | worker หยุดรับงานใหม่และรอ job ปัจจุบัน ≤ 25 วินาที ก่อนปิด | 1 | ✅ `ShutdownTimeout: 25s` ใน `cmd/worker` (ยังไม่มี test) |
| NFR-AVL-08 | Health checks | `/healthz`, `/readyz` (PostgreSQL, Redis) สำหรับ api/worker/scheduler ใช้กับ container healthcheck และ uptime monitor | 1 | ✅ `TestHealthAndOpenAPI` (ฝั่ง api) |
| NFR-AVL-09 | Media บน S3 | ใช้ความทนทานของ S3; เปิด versioning หรือ lifecycle ตามที่เจ้าของอนุมัติ (มีค่าใช้จ่าย) | 2 | ⏳ 🔑 |

## 4. Reliability & Correctness (NFR-REL)

| ID | Requirement | Target / กติกา | Phase | สถานะ |
| - | - | - | - | - |
| NFR-REL-01 | Delivery semantics | at-least-once สำหรับ event/job ทุกตัว + idempotent handler; ห้ามอ้าง exactly-once กับ provider ที่ไม่รองรับ | 1-3 | ✅ outbox/processor · ⏳ provider |
| NFR-REL-02 | สถานะ `UNKNOWN` | timeout หลังส่งคำขอเผยแพร่ → `UNKNOWN` 100% ของกรณี, ไม่มี auto-retry ก่อน reconcile | 2-3 | ⏳ |
| NFR-REL-03 | Duplicate publish | 0 ครั้งที่ระบบส่งซ้ำบน provider ที่มี dedupe (Threads `creation_id`, X/Mastodon `Idempotency-Key`, LINE `X-Line-Retry-Key`, Bluesky `rkey`); provider อื่นต้อง reconcile ก่อนส่งซ้ำทุกครั้ง | 3 | ⏳ |
| NFR-REL-04 | Recovery หลัง downtime | หลัง VPS/worker/Redis กลับมา ระบบกู้คิวเองภายใน 5 นาทีโดยไม่ต้องมีคนสั่ง; โพสต์ที่เลยเวลาจัดการตามนโยบาย catch-up (FR-PUB-012) | 1-2 | ✅ outbox (requeue stale 30 นาที, รอบตรวจ 5 นาที) · ⏳ publishing |
| NFR-REL-05 | Multiple scheduler instances | ปลอดภัยเมื่อรันหลาย instance (advisory lock + `SKIP LOCKED`) | 1 | ✅ `TestAdvisoryLockGivesMutualExclusion`, `TestConcurrentRelaysDoNotDoubleDispatch` |
| NFR-REL-06 | Retry policy | exponential backoff + full jitter, เพดาน 1 ชม., จำนวนครั้งจำกัด แล้วเป็น dead/FAILED | 1 | ✅ outbox · `TestFailedEventGoesDeadAfterMaxRetries` |
| NFR-REL-07 | Timezone correctness | เก็บ UTC (`timestamptz`), คำนวณ "วัน" ตาม IANA timezone ของแบรนด์/ผู้ใช้, test ครอบคลุมขอบวัน/DST ของ timezone อื่น | 1-2 | ✅ schema Phase 1 · ⏳ timezone tests (§16) |
| NFR-REL-08 | Data integrity | FK, composite FK `(brand_id, workspace_id)`, unique, check constraint ใน DB; migration ทุกตัวมี Down ที่ทดสอบ round-trip | 1 | ✅ `TestMigrationsRoundTrip` |
| NFR-REL-09 | Concurrency ของคำขอซ้ำ | คำขอซ้ำพร้อมกันด้วย Idempotency-Key เดียวสร้างผลเพียงครั้งเดียว | 1 | ✅ `TestIdempotencyConcurrent` |
| NFR-REL-10 | สถานการณ์ทดสอบ 15 ข้อของ §16 | ทุกข้อมี automated test (provider ใช้ Mock) ก่อน MVP go-live | 2-4 | ⏳ (ข้อ 2, 13 ✅ ระดับ outbox) |

## 5. Security (NFR-SEC) — map กับ §14

รายละเอียด threat model และการควบคุมอยู่ใน [SECURITY.md](SECURITY.md)

| ID | §14 requirement | การควบคุม | สถานะ |
| - | - | - | - |
| NFR-SEC-01 | Encrypt Social Access Token at Rest | AES-256-GCM keyring (key id + rotation, AAD ผูกกับแถวเจ้าของ) ใช้กับ `social_credentials` | ✅ keyring (`TestKeyringRotationAndAAD`, ใช้กับ TOTP/OAuth state/outbox e-mail) · ⏳ Phase 3 ตาราง social_credentials |
| NFR-SEC-02 | ใช้ Secret Management | secret มาจาก env/secret file ของ deployment (`ENCRYPTION_KEYS`, `ENCRYPTION_ACTIVE_KEY`, DB/Redis/SMTP), ไม่มีใน repo; อนาคตรองรับ Docker secrets/SOPS | ✅ config จาก env · ⏳ secret store |
| NFR-SEC-03 | ห้าม Hardcode Credentials | ตรวจใน code review + CI (gitleaks/secret scan ที่จะเพิ่ม) | ✅ ไม่มี credential ใน repo · ⏳ secret scan ใน CI |
| NFR-SEC-04 | ห้ามบันทึก Token ลง Log | slog redaction ตามชื่อ key (password/token/secret/cookie/authorization) + ห้าม log payload ของ provider ดิบ | ✅ `TestRedactsSensitiveAttributes` |
| NFR-SEC-05 | HTTPS | Caddy/Cloudflare TLS, HSTS, `APP_URL` ต้องเป็น https ใน production (config validation) | ✅ `TestLoadRejectsInsecureProduction` + Caddyfile |
| NFR-SEC-06 | Secure Cookies | `ds_session` HttpOnly + Secure + SameSite=Lax; `COOKIE_SECURE=false` ถูกปฏิเสธใน production | ✅ `TestLoginSessionLogout`, `TestLoadRejectsInsecureProduction` |
| NFR-SEC-07 | CSRF Protection | HMAC CSRF token (`ds_csrf` + `X-CSRF-Token`) + Origin check สำหรับ unsafe methods | ✅ `TestCSRFAndOriginProtection` |
| NFR-SEC-08 | XSS Protection | React escaping, ห้าม `dangerouslySetInnerHTML` กับ content ผู้ใช้, CSP, `nosniff`, ไม่ยอมรับ SVG upload | ✅ security headers ของ API (`TestHealthAndOpenAPI` ตรวจ `nosniff`) · ⏳ CSP ของ web |
| NFR-SEC-09 | SQL Injection Prevention | sqlc + pgx parameterized queries เท่านั้น | ✅ (โค้ด generate ทั้งหมด, CI ตรวจ `sqlc diff`) |
| NFR-SEC-10 | SSRF Protection สำหรับ URL Import | fetcher กลาง: allow http(s) เท่านั้น, resolve DNS แล้วปฏิเสธ private/loopback/link-local/metadata IP (ตรวจซ้ำหลัง redirect), จำกัด redirect/ขนาด/เวลา | ⏳ Phase 2 (URL preview) / 4 |
| NFR-SEC-11 | Rate Limiting | Redis fixed window ต่อ IP/อีเมล/API key (fail-open), Cloudflare ชั้นนอก, rate limit ต่อ MCP client | ✅ auth/API key (`TestLoginRateLimit`, `TestRedisLimiter`) · ⏳ MCP |
| NFR-SEC-12 | Webhook Signature Verification | ตรวจ HMAC/secret + timestamp tolerance ≤ 5 นาที + replay guard ต่อ delivery id | ⏳ Phase 4 |
| NFR-SEC-13 | File Type Validation | ตรวจ magic bytes, allowlist ชนิดไฟล์ | ⏳ Phase 2 |
| NFR-SEC-14 | Upload Size Limits | JSON body ≤ 1 MiB ✅ (`httpx.MaxBodyBytes`); สื่อ: รูป ≤ 20 MB, วิดีโอ ≤ 1 GB (ค่าเริ่มต้นปรับได้) | ✅ JSON · ⏳ media |
| NFR-SEC-15 | Tenant Isolation | `workspace_id` ทุก query, composite FK, 404 สำหรับข้อมูลนอกสิทธิ์, brand check ก่อนเข้าคิวและก่อนส่ง | ✅ `TestTenantIsolation`, `TestRBACAndBrandScopedMembers` · ⏳ publishing checks |
| NFR-SEC-16 | Least Privilege | RBAC 30 permissions, API key = scopes ∩ สิทธิ์ผู้สร้าง, AI agent ไม่มี approve/publish, MCP scope ∩ RBAC ∩ brand, IAM ของ S3 จำกัด bucket | ✅ RBAC/API key · ⏳ MCP/S3 |
| NFR-SEC-17 | Audit Trail | `audit_logs` ใน transaction เดียวกับการเปลี่ยนแปลง, append-only ในทางปฏิบัติ (ไม่มี API ลบ), retention 365 วัน | ✅ `TestBrandCRUDAndValidation`, `TestLoginRateLimit` |
| NFR-SEC-18 | Token Rotation | keyring หลาย key + `ENCRYPTION_ACTIVE_KEY` (re-encrypt แบบ lazy/งาน rotate), refresh token rotation ของ provider/MCP, session ใหม่เมื่อ login/MFA | ✅ keyring rotation · ⏳ provider/MCP |
| NFR-SEC-19 | Backup and Recovery | ดู NFR-AVL-03..05 (backup เข้ารหัส, restore test) | ⏳ Phase 7 |
| NFR-SEC-20 | Dependency Scanning | `govulncheck` + `npm audit --audit-level=high` ใน CI, Dependabot | ✅ `.github/workflows/ci.yml`, `.github/dependabot.yml` |
| NFR-SEC-21 | ห้ามใช้ Production Credentials ใน Automated Tests | `testdb` บังคับ loopback, `MAIL_DRIVER=memory` ห้ามใน production, provider tests ใช้ mock/fixture | ✅ `internal/testutil/testdb` · ⏳ provider |
| NFR-SEC-22 | ห้ามเผยแพร่โพสต์จริงระหว่าง Development/Testing โดยไม่ได้รับอนุญาต | Mock Provider เป็นค่าเริ่มต้นนอก production, real provider ต้องเปิดด้วย flag ต่อ workspace + บันทึกการอนุญาตของเจ้าของ, YouTube ทดสอบ `private` เสมอ | ⏳ Phase 2-3 |
| NFR-SEC-23 | Authentication strength | argon2id (m=19MiB, t=2, p=1), รหัสผ่าน ≥ 12 ตัว, TOTP 2FA + recovery codes, session idle 7 วัน/absolute 30 วัน | ✅ `TestTwoFactorFlow`, `TestPasswordHashRoundTrip` |
| NFR-SEC-24 | MCP security | OAuth 2.1 + PKCE, audience check (RFC 8707), ห้าม token passthrough, Origin validation, confused-deputy protection | ⏳ Phase 4 ([MCP_SPECIFICATION.md](MCP_SPECIFICATION.md)) |

## 6. Privacy & PDPA (NFR-PRIV)

ระบบอยู่ภายใต้ พ.ร.บ. คุ้มครองข้อมูลส่วนบุคคล พ.ศ. 2562 (PDPA) ในฐานะที่เจ้าของเป็น **ผู้ควบคุมข้อมูลส่วนบุคคล** ของข้อมูลผู้ใช้ทีม และอาจเป็น **ผู้ประมวลผลข้อมูล** ให้ลูกค้าเมื่อเป็น SaaS ข้อกำหนดนี้เป็นหลักการทางวิศวกรรม ไม่ใช่คำแนะนำทางกฎหมาย (ควรให้ผู้เชี่ยวชาญตรวจก่อนเปิด SaaS)

| ID | Requirement | รายละเอียด | Phase | สถานะ |
| - | - | - | - | - |
| NFR-PRIV-01 | Data minimization | เก็บเฉพาะข้อมูลที่จำเป็น: ผู้ใช้ (อีเมล ชื่อ ภาษา timezone), session (user agent, IP), audit (IP, user agent); ไม่เก็บรายชื่อผู้ติดตามหรือข้อความส่วนตัวจากแพลตฟอร์ม; analytics เก็บเป็นตัวเลขรวม | 1-6 | ✅ schema Phase 1 · ⏳ ต่อเนื่อง |
| NFR-PRIV-02 | Purpose limitation & scopes | ขอ OAuth scope ของแพลตฟอร์มเท่าที่ใช้จริง (publish/insights) ไม่ขอ scope อ่านข้อความ/inbox | 3 | ⏳ |
| NFR-PRIV-03 | Retention | ลบ/ทำให้ไม่ระบุตัวตนตามตาราง §13 อัตโนมัติ (job `retention_cleanup` ทุกชั่วโมง) | 1+ | ✅ บางส่วน (sessions, reset tokens, idempotency, outbox, audit) |
| NFR-PRIV-04 | Right of access / export | ผู้ใช้ export ข้อมูลส่วนตัว (profile, sessions, memberships, audit ที่ตนเป็น actor) เป็น JSON; owner export ข้อมูลทั้ง workspace (โพสต์ สื่อ metadata) | 7 | ⏳ |
| NFR-PRIV-05 | Right to erasure | ลบบัญชีผู้ใช้: soft delete ทันที (`users.deleted_at`) แล้วลบถาวร/ทำ pseudonymize ภายใน 30 วัน; audit log คงไว้แต่แทน actor ด้วย id ที่ไม่ระบุตัวตนเมื่อพ้น retention; ลบ workspace ลบ credential ของแพลตฟอร์มทันทีและ revoke token ที่ provider ถ้ามี API | 7 | ⏳ (soft delete column ✅) |
| NFR-PRIV-06 | Platform data-deletion callbacks | รองรับ data deletion callback/URL ตามที่ Meta และแพลตฟอร์มอื่นกำหนดสำหรับ App Review | 3 | ⏳ 🔑 |
| NFR-PRIV-07 | Security of processing | encryption at rest ของ secret, TLS, least privilege, audit (ดู NFR-SEC) | 1+ | ✅ บางส่วน |
| NFR-PRIV-08 | Breach notification readiness | มีขั้นตอน incident response: ตรวจจับ (alert), ประเมิน, แจ้ง สคส. ภายใน 72 ชม. เมื่อเข้าเกณฑ์ และแจ้งผู้ที่ได้รับผลกระทบ | 7 | ⏳ |
| NFR-PRIV-09 | Privacy notice & data processing | มี privacy policy URL (จำเป็นสำหรับ Meta/TikTok/Google review), ระบุ AI providers ที่ส่งข้อมูลไป และให้ปิด AI ต่อแบรนด์ได้ | 3-5 | ⏳ |
| NFR-PRIV-10 | Cross-border transfer | AI provider และ S3 region อาจอยู่นอกประเทศไทย ต้องระบุใน privacy notice และเลือก region/provider ได้ (Local LLM เป็นทางเลือก) | 5 | ⏳ |
| NFR-PRIV-11 | ข้อมูลผู้ติดตาม LINE OA | ไม่เก็บ user ID ของเพื่อน OA เว้นแต่ใช้ narrowcast audience และต้องมีเหตุผล; ถ้าเก็บต้องเข้ารหัสและมี retention | 3 | ⏳ |

## 7. Internationalization & Localization (NFR-I18N)

| ID | Requirement | รายละเอียด | สถานะ |
| - | - | - | - |
| NFR-I18N-01 | ภาษาไทยเป็นหลัก ภาษาอังกฤษเป็นรอง | ข้อความ UI ทั้งหมดผ่าน message catalog (`th`, `en`), ค่าเริ่มต้น `th` ที่ระดับ user/workspace/brand; อีเมลตาม locale ผู้ใช้ | ✅ backend locale + อีเมลไทย (`TestRenderEncodesThaiSubject`, `TestPasswordResetFlow`) · ⏳ web |
| NFR-I18N-02 | IANA timezones | เก็บ UTC, แสดงตาม `users.timezone` (ค่าเริ่มต้น `Asia/Bangkok`) และ timezone ของแบรนด์; ตัวเลือก timezone เป็นรายการ IANA | ✅ schema · ⏳ UI |
| NFR-I18N-03 | รูปแบบวันที่/เวลา | ภาษาไทย: `21 ธ.ค. 2026 09:00 น.` (ค.ศ.) เป็นค่าเริ่มต้น; ตัวเลือกแสดง **พุทธศักราช** (`21 ธ.ค. 2569`) ต่อผู้ใช้ (รอเจ้าของตัดสิน PRD Q16); API ใช้ ISO 8601/RFC 3339 เสมอ ไม่ใช้ พ.ศ. ใน API | ⏳ |
| NFR-I18N-04 | ปีการศึกษา/ปี TCAS | ฟิลด์ `tcas_year` ระบุชัดว่าเป็น พ.ศ. (เช่น TCAS70 = 2570) และแสดงตามรูปแบบที่คนไทยคุ้นเคย | ⏳ Phase 5 |
| NFR-I18N-05 | สกุลเงิน | THB เป็นค่าเริ่มต้น (`workspaces.currency`), ค่าใช้จ่ายจาก provider ที่เป็น USD แสดงทั้ง USD และ THB พร้อมอัตราที่ใช้และวันที่ | ✅ column · ⏳ cost UI |
| NFR-I18N-06 | ข้อความภาษาไทยในแพลตฟอร์ม | character counter และ facet offset ต้องถูกต้องกับสระ/วรรณยุกต์ไทย (grapheme vs UTF-8 bytes vs UTF-16) มี unit test | ⏳ Phase 2-3 |
| NFR-I18N-07 | ฟอนต์และการตัดคำ | ฟอนต์ไทยที่อ่านง่าย (เช่น IBM Plex Sans Thai/Noto Sans Thai), line-height เหมาะกับไทย, ไม่ตัดคำกลางพยางค์ใน UI สำคัญ, PDF export ฝังฟอนต์ไทย | ⏳ |
| NFR-I18N-08 | ค้นหาภาษาไทย | ค้นหาโพสต์/สื่อภาษาไทยได้ (PostgreSQL `ILIKE`/trigram ใน MVP; full-text ภาษาไทยเมื่อจำเป็น) | ⏳ Phase 2 |

## 8. Accessibility (NFR-A11Y)

| ID | Requirement | รายละเอียด | สถานะ |
| - | - | - | - |
| NFR-A11Y-01 | มาตรฐาน | WCAG 2.2 ระดับ AA สำหรับทุกหน้า | ⏳ |
| NFR-A11Y-02 | Keyboard | ทุก action ทำได้ด้วยคีย์บอร์ด focus มองเห็นชัด (SC 2.4.11 Focus Not Obscured), ลำดับ focus สมเหตุสมผล | ⏳ |
| NFR-A11Y-03 | Dragging alternatives | drag & drop ในปฏิทิน/เรียงรูปต้องมีทางเลือกที่ไม่ต้องลาก (SC 2.5.7) | ⏳ (FR-CAL-006) |
| NFR-A11Y-04 | Target size | ปุ่ม/ลิงก์อย่างน้อย 24×24 CSS px (SC 2.5.8) | ⏳ |
| NFR-A11Y-05 | Contrast & color | ข้อความ ≥ 4.5:1 ทั้ง light/dark mode; สถานะไม่สื่อด้วยสีอย่างเดียว (ไอคอน+ข้อความ) | ⏳ |
| NFR-A11Y-06 | Forms & errors | label ทุก input, error ผูกกับ field (`aria-describedby`), ข้อความ error ภาษาไทยที่บอกวิธีแก้; authentication ไม่บังคับ cognitive test (SC 3.3.8) — รองรับ password manager/วาง OTP | ⏳ |
| NFR-A11Y-07 | Live regions | toast/success feedback และสถานะ auto save ประกาศผ่าน `aria-live` | ⏳ |
| NFR-A11Y-08 | Alt text ของ content | composer สนับสนุนการใส่ alt text ให้สื่อที่เผยแพร่ (FR-CMP-017) | ⏳ |
| NFR-A11Y-09 | Reduced motion | เคารพ `prefers-reduced-motion` | ⏳ |
| NFR-A11Y-10 | การทดสอบ | axe-core อัตโนมัติใน CI สำหรับหน้าหลัก + ตรวจด้วย screen reader (VoiceOver/NVDA) ก่อน release | ⏳ |

## 9. Maintainability (NFR-MNT) — สำหรับ solo developer + AI

| ID | Requirement | รายละเอียด | สถานะ |
| - | - | - | - |
| NFR-MNT-01 | Modular monolith | Go module เดียว หลาย binary (`cmd/api`, `cmd/worker`, `cmd/scheduler`, `cmd/mcp-server`) ใช้ `internal/` ร่วมกัน; แยกเป็น service เมื่อมีเหตุผลด้านโหลดเท่านั้น | ✅ |
| NFR-MNT-02 | Contract first | `api/openapi.yaml` (OpenAPI 3.1) ต้องตรงกับ router ทุก route; TypeScript types ของ web generate จาก OpenAPI | ✅ `TestOpenAPICoversEveryRoute` · ⏳ type generation |
| NFR-MNT-03 | Generated data access | sqlc จาก `db/queries`, CI ตรวจว่า generated code ตรง (`sqlc diff`) | ✅ CI |
| NFR-MNT-04 | Migrations | Goose embedded, ทุก migration มี Down และผ่าน round-trip test; ห้ามแก้ migration ที่ deploy แล้ว | ✅ `TestMigrationsRoundTrip` |
| NFR-MNT-05 | Quality gates | `make check` = vet + test (race) + web-check; CI รัน gofmt, vet, golangci-lint, test -race, govulncheck, web lint/typecheck/test/build, docker build | ✅ `.github/workflows/ci.yml` |
| NFR-MNT-06 | Test coverage ที่มีความหมาย | ทุก FR ที่ implement ต้องมี test ที่ชี้ได้ใน FUNCTIONAL_REQUIREMENTS; เป้า coverage ของ package domain ≥ 70% (ไม่ไล่ตัวเลขใน adapter/generated) | ✅ traceability · ⏳ วัด coverage |
| NFR-MNT-07 | เอกสารสำหรับ agent | AGENTS.md, PROGRESS.md, TASKS.md อัปเดตทุกงานสำคัญ; ADR ใน [ARCHITECTURE.md](ARCHITECTURE.md#architecture-decision-records) | ✅ |
| NFR-MNT-08 | Provider isolation | แต่ละ provider adapter เป็น package แยก ปิดได้ด้วย feature flag โดยไม่กระทบตัวอื่น, Mock Provider แยกจาก Real Provider | ⏳ Phase 2-3 |
| NFR-MNT-09 | Dependencies | ใช้เวอร์ชัน stable ที่ยังได้รับการสนับสนุน (ตรวจ 2026-12-21: Go 1.27, PostgreSQL 18, Redis 8, Next.js 16.5 ฯลฯ), Dependabot, จำนวน dependency น้อย | ✅ |
| NFR-MNT-10 | Configuration | ทุก config มาจาก env พร้อม validation ตอนเริ่ม (fail fast) และมีใน `.env.example` | ✅ `TestLoadDefaults`, `TestLoadRejectsBadKeyring` |

## 10. Observability (NFR-OBS)

| ID | Requirement | รายละเอียด | สถานะ |
| - | - | - | - |
| NFR-OBS-01 | Structured logging | JSON slog, request id ทุก request (`X-Request-ID`), redaction ของ secret | ✅ `TestRedactsSensitiveAttributes`, `TestHealthAndOpenAPI` |
| NFR-OBS-02 | Metrics | Prometheus `/metrics` (bearer `METRICS_TOKEN`) ของ api/worker/scheduler: HTTP latency/status, outbox pending/dead, queue depth, publish success/failure ต่อ provider, schedule lag, token expiring, AI/API cost | ✅ endpoint + HTTP metrics · ⏳ metric ของ publishing |
| NFR-OBS-03 | Tracing | OpenTelemetry traces ข้าม api → outbox → worker → provider | ⏳ Phase 7 |
| NFR-OBS-04 | Error tracking | Sentry (หรือ self-hosted GlitchTip) สำหรับ backend/web โดยไม่ส่ง PII/secret | ⏳ Phase 7 🔑 |
| NFR-OBS-05 | Dashboards & alerts | Grafana dashboard + alert: API 5xx > 2% 5 นาที, outbox dead > 0, schedule lag > 60 วินาที, publish failure rate > 5%/ชม., `UNKNOWN` > 0 นานกว่า 30 นาที, token หมดอายุใน 3 วัน, disk > 80%, backup ล้มเหลว | ⏳ Phase 7 |
| NFR-OBS-06 | Business observability | หน้า Activity Logs และ publishing history ให้เจ้าของตรวจย้อนหลังได้โดยไม่ต้องเข้า server | ✅ audit API · ⏳ publishing history |

## 11. Cost (NFR-COST)

รายละเอียดตัวเลขอยู่ใน [COST_ESTIMATION.md](COST_ESTIMATION.md)

| ID | Requirement | รายละเอียด | สถานะ |
| - | - | - | - |
| NFR-COST-01 | ใช้ทรัพยากรที่มีอยู่ | รันบน VPS ที่มีอยู่และ S3 bucket เดิม ไม่เพิ่มบริการเสียเงินโดยไม่ได้รับอนุญาต | ✅ หลักการ |
| NFR-COST-02 | Resource footprint | ทุก service (api, worker, scheduler, web, postgres, redis, caddy) รวมกันใช้ RAM ≤ 2 GB ที่โหลด §1 (ไม่รวมงาน transcode) | ⏳ วัด Phase 7 |
| NFR-COST-03 | Pay-per-use guard | ค่าใช้จ่ายของ provider ที่คิดเงิน (X, LINE) และ AI ต้องมีงบต่อแบรนด์/เดือน, แสดงก่อนยืนยัน, หยุดเมื่อถึงงบ | ⏳ Phase 3/5 |
| NFR-COST-04 | Storage cost | lifecycle ของไฟล์ชั่วคราว (export, preview) ≤ 7 วัน; สื่อต้นฉบับเก็บตามนโยบายเจ้าของ | ⏳ |
| NFR-COST-05 | Cost visibility | Dashboard แสดง API Usage และค่าใช้จ่าย (THB) | ⏳ Phase 6 |

## 12. Scalability Path (NFR-SCL)

| ID | Requirement | แนวทาง | สถานะ |
| - | - | - | - |
| NFR-SCL-01 | Horizontal workers | เพิ่ม worker instance ได้ทันที (Asynq + SKIP LOCKED + idempotent handler) | ✅ โครงสร้าง |
| NFR-SCL-02 | Multiple schedulers | รันหลาย scheduler ได้อย่างปลอดภัย (advisory lock) | ✅ |
| NFR-SCL-03 | Stateless API | API ไม่มี state ในหน่วยความจำ (session ใน PostgreSQL, rate limit ใน Redis) → scale หลัง load balancer ได้ | ✅ |
| NFR-SCL-04 | Database growth | partition ตารางที่โตเร็ว (`audit_logs`, `publishing_attempts`, `analytics_snapshots`) ตามเวลาเมื่อเกิน ~10 ล้านแถว; index ตาม workspace + เวลา | ⏳ |
| NFR-SCL-05 | Media processing | แยก worker สำหรับ FFmpeg (คิวและเครื่องแยก) เมื่อ transcode รบกวนงานอื่น | ⏳ |
| NFR-SCL-06 | Provider quotas | quota-aware scheduling ต่อ app/provider (เช่น YouTube 100 uploads/วัน/project) และรองรับ app credentials ต่อ tenant เพื่อกระจายโควตา | ⏳ Phase 3 |
| NFR-SCL-07 | ทางไป SaaS | managed PostgreSQL/Redis, หลาย VPS หลัง load balancer, แยก MCP server; ไม่ต้องเปลี่ยน schema เพราะ multi-tenant ตั้งแต่ Phase 1 | ⏳ Phase 8 |

```mermaid
flowchart LR
  s1["Stage 1: single VPS - all services in Docker Compose"] --> s2["Stage 2: add worker replicas + dedicated FFmpeg worker"]
  s2 --> s3["Stage 3: managed PostgreSQL + Redis, 2+ API nodes behind LB"]
  s3 --> s4["Stage 4: split mcp-server and analytics collectors, partition big tables"]
```

## 13. Data Retention Policy (NFR-RET)

ค่าที่เป็น ✅ คือค่าที่โค้ดใช้จริง (`internal/scheduler/scheduler.go` งาน `retention_cleanup` ทุก 1 ชั่วโมงภายใต้ advisory lock) ค่าที่เป็น ⏳ สอดคล้องกับ [DATABASE_SCHEMA.md §9](DATABASE_SCHEMA.md#9-data-retention-policy) ซึ่งเป็นแหล่งอ้างอิงหลักของ retention ระดับตาราง ทุกค่าต้องปรับได้ผ่าน env หรือ `system_settings` ก่อนเปิด SaaS

| ข้อมูล | ตาราง | Retention | กลไก | สถานะ |
| - | - | - | - | - |
| Sessions ที่หมดอายุ/ถูก revoke | `sessions` | ลบ 7 วันหลังหมดอายุ | `scheduler.Retention` ทุกชั่วโมง | ✅ |
| Password reset tokens | `password_reset_tokens` | ลบ 24 ชม. หลังหมดอายุ (อายุ token 1 ชม.) | `scheduler.Retention` | ✅ |
| Idempotency keys (API) | `idempotency_keys` | 24 ชม. | `scheduler.Retention` | ✅ |
| Outbox events ที่ processed | `outbox_events` | 7 วัน (dead events เก็บจนกว่าคนจัดการ) | `scheduler.Retention` | ✅ |
| Audit logs | `audit_logs` | 365 วัน (ปรับด้วย `AUDIT_RETENTION`) | `scheduler.Retention` | ✅ |
| Invitations | `invitations` | อายุลิงก์ 7 วัน; ลบคำเชิญที่ accepted/revoked/expired หลัง 90 วัน | ⏳ retention job | ⏳ Phase 2 |
| Recovery codes ที่ใช้แล้ว | `user_recovery_codes` | ลบเมื่อสร้างชุดใหม่ | ตอน regenerate | ✅ (ตาม flow regenerate) |
| Users / workspaces / brands ที่ soft delete | `users`, `workspaces`, `brands`, `websites` | ลบถาวร/pseudonymize 30 วันหลัง soft delete (manual ใน Phase 7, อัตโนมัติก่อนเปิด SaaS) | manual → purge job | ⏳ Phase 7 |
| Social credentials | `social_credentials` | ลบ ciphertext ทันทีเมื่อ disconnect (แถวบัญชีเป็น soft delete) | โค้ด disconnect | ⏳ Phase 3 |
| Posts, versions, targets | `posts`, `post_versions`, `post_targets` | ตลอดอายุ workspace (เป็นประวัติธุรกิจ); draft ที่ถูกลบ soft delete 30 วัน (ข้อเสนอ) | - | ⏳ Phase 2 |
| Publishing attempts / jobs ที่จบแล้ว | `publishing_attempts`, `publishing_jobs` | 400 วัน (ใช้ทำ publishing history และตรวจข้อพิพาท; สรุปผลคงไว้ที่ `post_targets`) | batch delete | ⏳ Phase 2 |
| Publishing logs | `publishing_logs` | 90 วัน | batch delete / partition | ⏳ Phase 2 |
| Approval history | `approval_history` | ตลอดอายุโพสต์ (append-only) | - | ⏳ Phase 2 |
| Automation runs | `automation_runs` | 180 วัน (คงแถวที่ `dedupe_key` ยังจำเป็น เช่น TCAS ปีปัจจุบัน) | batch delete | ⏳ Phase 5 |
| Analytics snapshots | `analytics_snapshots` | รายวัน 25 เดือน แล้ว rollup เป็นรายเดือน; ปฏิบัติตาม policy ของแพลตฟอร์ม (เช่น GBP cache content ≤ 30 วัน) | batch + rollup | ⏳ Phase 6 |
| AI usage / API usage | `ai_usage`, `api_usage` | 25 เดือน (เทียบปีต่อปี) แล้วสรุปเป็นยอดรายเดือน | batch + rollup | ⏳ Phase 3/5 |
| Notifications | `notifications` | 90 วันหลังอ่าน / 180 วันถ้าไม่อ่าน | batch delete | ⏳ Phase 2 |
| Webhook deliveries | `webhook_deliveries` | payload 30 วัน / แถว 90 วัน | batch | ⏳ Phase 4 |
| OAuth (MCP) codes / refresh tokens | `oauth_authorization_codes`, `oauth_refresh_tokens` | code: 1 วันหลังหมดอายุ; refresh token ที่หมุนแล้ว/หมดอายุ: 30 วัน (ตรวจ reuse) | batch delete | ⏳ Phase 4 |
| Media assets | `media_assets` + S3 | ตลอดอายุ workspace; ที่ soft delete เก็บ 30 วันแล้วลบ object ใน S3 และแถว (ถ้ายังถูกอ้างอิงในโพสต์ที่เผยแพร่แล้ว เก็บ metadata ลบเฉพาะ derivative) | worker job | ⏳ Phase 2 |
| Export files | S3 prefix ชั่วคราว | 7 วัน (S3 lifecycle) | S3 lifecycle | ⏳ Phase 6 |
| Backups | S3 bucket แยกจาก media | `pg_dump` รายวัน + ก่อน deploy เก็บ 30 วัน; PITR (WAL) 14 วันเป็นทางเลือก (ต้องให้เจ้าของยืนยันค่าใช้จ่าย PRD Q15) | DEPLOYMENT.md | ⏳ Phase 7 🔑 |

## 14. Browser & Device Support (NFR-BRW)

| ID | Requirement | รายละเอียด | สถานะ |
| - | - | - | - |
| NFR-BRW-01 | Desktop browsers | Chrome, Edge, Firefox, Safari — 2 major versions ล่าสุด (evergreen) | ⏳ |
| NFR-BRW-02 | Mobile browsers | Safari iOS 2 เวอร์ชันล่าสุด, Chrome Android ล่าสุด | ⏳ |
| NFR-BRW-03 | Viewport | ใช้งานได้ตั้งแต่กว้าง 360 px (mobile), tablet 768 px, desktop ≥ 1280 px | ⏳ |
| NFR-BRW-04 | ไม่รองรับ | Internet Explorer และ browser ที่ปิด JavaScript (แสดงข้อความแจ้ง) | - |
| NFR-BRW-05 | Cookies | ต้องเปิด first-party cookies (session + CSRF); ไม่ใช้ third-party cookies | ✅ backend |

## 15. Compliance with Platform Policies (NFR-PLAT)

| ID | Requirement | รายละเอียด | สถานะ |
| - | - | - | - |
| NFR-PLAT-01 | Official APIs only | ห้าม browser automation/unofficial API (FR-SOC-021) | ✅ หลักการ · ⏳ CI check |
| NFR-PLAT-02 | Platform terms | ปฏิบัติตาม Meta Platform Terms, X Developer Policy, TikTok content sharing guidelines, Google API Services User Data Policy, LINE guidelines, Bluesky developer guidelines — เก็บลิงก์และวันที่ตรวจใน [SOCIAL_API_MATRIX.md](SOCIAL_API_MATRIX.md) | ⏳ |
| NFR-PLAT-03 | Attribution & branding | แสดงชื่อ/โลโก้แพลตฟอร์มตาม guideline และไม่เลียนแบบ UI ของแพลตฟอร์ม (เช่น GBP policy) | ⏳ |
| NFR-PLAT-04 | API version hygiene | pin API version ต่อ adapter และติดตาม deprecation (เช่น LinkedIn รายเดือน, Graph API, OAuth 1.0a ของ X retire 2027-03-31) ตรวจทุกไตรมาส | ⏳ |
