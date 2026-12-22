# TEST_PLAN — แผนการทดสอบ Dream Social

> ในเอกสารนี้ “แบรนด์ A” และ “แบรนด์ B” เป็นชื่อสมมติ Dream Social ใช้ได้กับทุกแบรนด์ (ต้นฉบับ MASTER_PROMPT ยกแบรนด์ของเจ้าของ เช่น SunnyBooks มาเป็นตัวอย่าง)

> ปรับปรุงล่าสุด 2026-12-21 (Asia/Bangkok) · ผู้รับผิดชอบ: QA Engineer (doc-arch)
> ผลรันล่าสุด: `TEST_DATABASE_URL=postgres://test:test@127.0.0.1:55432/postgres?sslmode=disable go test -race -count=1 ./...` **ผ่านทั้งหมด** (50 test functions ใน 13 package, 2026-12-21 16:2x น.) และ `scripts/smoke/recovery.sh` **PASS** (2026-12-21, รายงานโดย lead)
> เอกสารที่เกี่ยวข้อง: [ARCHITECTURE.md](ARCHITECTURE.md) · [DATABASE_SCHEMA.md](DATABASE_SCHEMA.md) · [SECURITY.md](SECURITY.md#20-security-test-list) · [MCP_SPECIFICATION.md](MCP_SPECIFICATION.md#12-แผนการทดสอบ) · [FUNCTIONAL_REQUIREMENTS.md](FUNCTIONAL_REQUIREMENTS.md) · [NON_FUNCTIONAL_REQUIREMENTS.md](NON_FUNCTIONAL_REQUIREMENTS.md)

| สัญลักษณ์ | ความหมาย |
|---|---|
| ✅ | มี test ที่รันผ่านแล้ว (ชื่อ test ระบุไว้) |
| 🧪 | ทดสอบกับตัวจำลอง (Mock provider, miniredis, fake queue) |
| ⏳ Phase N | วางแผนไว้ ยังไม่มี test |
| 🔑 | ต้องรอ credential/บัญชี/การอนุมัติก่อนทดสอบได้ |

## สารบัญ

1. [กลยุทธ์และ Test pyramid](#1-กลยุทธ์และ-test-pyramid)
2. [เครื่องมือ](#2-เครื่องมือ)
3. [Environments](#3-environments)
4. [วิธีรัน](#4-วิธีรัน)
5. [Test ที่มีอยู่แล้วและสิ่งที่พิสูจน์](#5-test-ที่มีอยู่แล้วและสิ่งที่พิสูจน์)
6. [ความครอบคลุมของ 11 ประเภท test (§16)](#6-ความครอบคลุมของ-11-ประเภท-test-16)
7. [15 สถานการณ์สำคัญ (§16)](#7-15-สถานการณ์สำคัญ-16)
8. [Provider mock contract tests](#8-provider-mock-contract-tests)
9. [Timezone tests](#timezone-tests)
10. [Concurrency tests](#10-concurrency-tests)
11. [Security และ Tenant isolation tests](#11-security-และ-tenant-isolation-tests)
12. [Release gate checklist](#release-gate-checklist)

---

## 1. กลยุทธ์และ Test pyramid

```mermaid
flowchart TB
    e2e["E2E (Playwright) - few, critical user journeys<br/>planned Phase 2"]
    smoke["Real-process smoke / recovery scripts<br/>scripts/smoke/recovery.sh (done)"]
    api["API integration - httptest + real PostgreSQL per test<br/>internal/server (done)"]
    integ["Component integration - outbox, scheduler, migrations, catalog<br/>real PostgreSQL + miniredis (done)"]
    unit["Unit - security, rbac, config, httpx, ratelimit, logging, social matrix, web lib<br/>(done)"]
    e2e --> smoke --> api --> integ --> unit
```

หลักการ:

1. **ทดสอบกับ PostgreSQL จริง** ไม่ mock ฐานข้อมูล เพราะความถูกต้องหลายอย่างอยู่ใน DB (composite FK, unique partial index, `SKIP LOCKED`, advisory lock, `uuidv7()`) แต่ละ test ได้ฐานข้อมูลใหม่ที่ migrate แล้ว (`testdb.New`) จึงรันขนานกันได้และไม่มี state ค้าง
2. **Redis จำลองด้วย miniredis หรือ fake queue** เพราะ Redis เป็นแค่ transport; สิ่งที่ต้องพิสูจน์คือ PostgreSQL กู้งานได้เมื่อ Redis หาย
3. **API test ยิง HTTP จริง** ผ่าน `httptest.Server` ด้วย cookie jar + CSRF header เหมือน browser จริง ไม่เรียก handler ตรง
4. **Social provider ใช้ Mock เท่านั้นใน automated test** (MASTER_PROMPT §14) adapter จริงทดสอบด้วย recorded HTTP fixture และ contract test เดียวกับ mock (หัวข้อ 8)
5. **Contract test ผูกเอกสารกับโค้ด**: OpenAPI ↔ router, permission catalog ↔ seed migration, capability matrix ↔ กฎของ schema, (⏳) MCP tool schema ↔ MCP_SPECIFICATION
6. ทุก bug ที่พบต้องมี test ที่ fail ก่อนแก้ (MASTER_PROMPT กฎข้อ 12)
7. ผูก test กับ requirement ด้วย ID ใน [FUNCTIONAL_REQUIREMENTS.md](FUNCTIONAL_REQUIREMENTS.md) (`FR-*`) และ [NON_FUNCTIONAL_REQUIREMENTS.md](NON_FUNCTIONAL_REQUIREMENTS.md) (`NFR-*`) เช่น `NFR-REL-10` = ทุกสถานการณ์ใน §16 ต้องมี automated test ก่อน MVP go-live

---

## 2. เครื่องมือ

| เครื่องมือ | ใช้ทำอะไร | สถานะ |
|---|---|---|
| `go test -race` | ทุก Go test พร้อม race detector | ✅ |
| `internal/testutil/testdb` | สร้างฐานข้อมูล `ds_test_<random>` ต่อ test จาก `TEST_DATABASE_URL`, migrate ขึ้นล่าสุด, ลบทิ้งตอนจบ (`DROP DATABASE ... WITH (FORCE)`), **ยอมเฉพาะ host loopback** และ skip เมื่อไม่ได้ตั้งตัวแปร | ✅ |
| PostgreSQL 18 ชั่วคราว | `make test-db` สร้าง container `ds-test-pg` ที่ `127.0.0.1:55432` (CI ใช้ service container แบบเดียวกัน) | ✅ |
| testcontainers-go | ไม่ใช้ เลือก `TEST_DATABASE_URL` + database ต่อ test เพราะเร็วกว่าและไม่ต้องใช้ Docker API ใน test | ตัดสินใจแล้ว |
| `miniredis` | Redis ในหน่วยความจำสำหรับ rate limiter และ Asynq round trip | ✅ |
| `httptest` + `cookiejar` | API integration แบบ browser | ✅ |
| fake `outbox.Enqueuer` | จำลอง Redis ล่ม และ Redis ที่ลืม task id | ✅ |
| `mail.Memory` | จับ e-mail ที่ส่งแทน SMTP | ✅ |
| Vitest + jsdom | unit test ของ web (`apps/web/tests/*.test.ts`) | ✅ (ทีม web) |
| Playwright | E2E บน stack จริง (docker compose + Mailpit + mock provider) | ⏳ Phase 2 |
| MCP Inspector, ChatGPT, Claude | ทดสอบ MCP แบบ manual | ⏳ Phase 4 🔑 |
| `scripts/smoke/recovery.sh` | recovery test กับ process จริง (api, worker, scheduler, Postgres, Redis, Mailpit) | ✅ manual, ยังไม่อยู่ใน CI |
| `govulncheck`, `npm audit`, golangci-lint (gosec), `sqlc diff` | gate ใน CI | ✅ |
| k6 หรือ vegeta | load test ของ API และ dispatcher | ⏳ Phase 7 |

---

## 3. Environments

| Environment | ใช้ทำอะไร | ข้อมูล | Social provider | E-mail |
|---|---|---|---|---|
| Local unit/integration | `go test`, `npm test` | ฐานข้อมูลสุ่มต่อ test | ไม่มี (⏳ mock) | `mail.Memory` |
| CI (GitHub Actions) | gate ทุก push/PR | PostgreSQL service container `127.0.0.1:55432` | mock | memory |
| Local dev (`make dev-up`) | พัฒนา + manual test | ฐานข้อมูล dev + `api bootstrap` | mock 🧪 (`ALLOW_REAL_PUBLISHING=false`) | Mailpit `http://localhost:8025` |
| Smoke | `scripts/smoke/recovery.sh` | container `ds-smoke-pg` / `ds-smoke-redis` / Mailpit | ไม่เกี่ยว | Mailpit |
| Staging (⏳ Phase 3/4) | ทดสอบ OAuth ของแพลตฟอร์ม, MCP กับ ChatGPT/Claude | ฐานข้อมูลแยก ไม่มีข้อมูลจริง | บัญชีทดสอบ `publish_mode=validate_only` 🔑 | SMTP sandbox |
| Production | ห้ามรัน test อัตโนมัติ, ทำได้แค่ smoke แบบอ่านอย่างเดียว (`/healthz`, `/readyz`) หลัง deploy | ข้อมูลจริง | ตามที่เจ้าของอนุญาต | SES/SMTP จริง |

---

## 4. วิธีรัน

```bash
# Go: unit + PostgreSQL integration (creates ds-test-pg on 127.0.0.1:55432 if missing)
make test
# equivalent explicit command
TEST_DATABASE_URL=postgres://test:test@127.0.0.1:55432/postgres?sslmode=disable go test -race -count=1 ./...

# one package / one test
TEST_DATABASE_URL=... go test -race -run TestTenantIsolation ./internal/server/

# timezone-sensitive run (recommended in CI too)
TZ=Asia/Bangkok TEST_DATABASE_URL=... go test -race -count=1 ./...

# Go without a database (integration tests skip)
make test-unit

# Web
cd apps/web && npm test            # vitest
make web-check                      # lint + typecheck + test + build

# Static checks
make lint     # go vet + golangci-lint
make vuln     # govulncheck

# Real-process recovery smoke test (never against production: it flushes Redis and deletes outbox rows)
make build
ENV_FILE=/tmp/ds-smoke.env PG_CONTAINER=ds-smoke-pg REDIS_CONTAINER=ds-smoke-redis REDIS_PASSWORD=... \
  MAILPIT=http://127.0.0.1:58025 scripts/smoke/recovery.sh
```

หมายเหตุ: `go test ./...` ตอนนี้เดินเข้า `apps/web/node_modules/flatted/golang/pkg/flatted` ด้วย (เป็น Go package ที่มากับ npm package) ไม่มีผลต่อผล test แต่ควรกันออก (ดูหัวข้อ 12)

---
## 5. Test ที่มีอยู่แล้วและสิ่งที่พิสูจน์

### 5.1 API integration (`internal/server`, PostgreSQL จริง + `httptest`)

| Test | สิ่งที่พิสูจน์ | Requirement |
|---|---|---|
| `TestHealthAndOpenAPI` | `/healthz` 200, `/readyz` รายงาน `postgres: up`, `/api/openapi.yaml` เป็น OpenAPI 3.1, route ไม่มีได้ 404 `not_found`, มี `X-Request-ID` และ `X-Content-Type-Options: nosniff` | NFR-OBS, NFR-SEC |
| `TestLoginSessionLogout` | anonymous ได้ 401; รหัสผิดและ e-mail ไม่มีจริงได้ error เดียวกัน (`invalid_credentials`); e-mail ถูก normalize (ตัวพิมพ์/ช่องว่าง); `/me` คืน workspace + role owner; **timestamp ใน JSON เป็น UTC (`Z`) ไม่ใช่ `+07:00`**; session token ไม่ถูกเก็บแบบ plaintext; logout แล้วใช้ไม่ได้ | FR-AUTH, NFR-REL-07, NFR-SEC |
| `TestCSRFAndOriginProtection` | ขาด CSRF header → 403 `csrf_failed`; `Origin` ต่างโดเมน → 403 `origin_mismatch`; origin ถูกต้อง → 201 | NFR-SEC |
| `TestLoginRateLimit` | 10 ครั้งผิดต่อ e-mail แล้วครั้งที่ 11 (แม้รหัสถูก) ได้ 429 `rate_limited` + `Retry-After`; มี audit `auth.login_failed` 10 แถว | FR-AUTH, NFR-SEC |
| `TestTwoFactorFlow` | setup คืน `otpauth://`; code ผิดถูกปฏิเสธ; enable ได้ recovery code 10 ชุด; login ใหม่หยุดที่ `mfa_required`; **code ของ step ที่ใช้ enable แล้ว replay ไม่ได้**; code step ถัดไปผ่าน; recovery code ใช้ได้ครั้งเดียว (ตัวพิมพ์เล็กก็ได้); TOTP secret เก็บเป็น ciphertext `v1:` | FR-AUTH (2FA), NFR-SEC |
| `TestPasswordResetFlow` | forgot ตอบ 202 ทั้ง e-mail มีและไม่มี; e-mail ภาษาไทยถูกเข้ารหัสใน outbox (ไม่มีที่อยู่ plaintext); รหัสสั้นถูกปฏิเสธโดย token ยังใช้ได้; token ใช้ครั้งเดียว; session เดิมทั้งหมดถูก revoke; login ด้วยรหัสใหม่ได้ | FR-AUTH |
| `TestSessionsDeviceManagement` | แสดง 2 session; revoke-others ได้ 1; เครื่องอื่นใช้ไม่ได้ เครื่องนี้ยังใช้ได้; เปลี่ยนรหัสผ่านต้องยืนยันรหัสเดิมและ revoke session อื่น | FR-AUTH (device management) |
| `TestTenantIsolation` | ผู้ใช้ workspace B อ่าน/แก้ workspace A และแบรนด์ของ A ไม่ได้ (404 ไม่ใช่ 403); ใช้ id แบรนด์ของ A ใต้ workspace B ก็ไม่รั่ว; รายการแบรนด์ของ B ว่าง | FR-WS, NFR-SEC, scenario #10 |
| `TestBrandCRUDAndValidation` | validation ราย field (422), unknown field (400), slug อัตโนมัติ, timezone เริ่มต้น `Asia/Bangkok`, slug ซ้ำ, แก้ AI settings ภาษาไทย, website URL `javascript:` ถูกปฏิเสธ, soft delete แล้ว 404, มี audit 3 รายการ (create/update/delete) | FR-WS |
| `TestRBACAndBrandScopedMembers` | viewer อ่านได้แต่เขียน/ดูทีม/ดู audit ไม่ได้ (403); editor ที่ถูกจำกัดแค่ แบรนด์ B เห็นแบรนด์เดียว และ แบรนด์ A ได้ 404 (รวม websites); access ที่คืนไม่มี `posts.approve` | FR-WS, FR-AUTH (RBAC), scenario #10 |
| `TestPrivilegeEscalationBlocked` | custom role ที่มี `members.manage` เชิญ admin ไม่ได้ (`role_escalation`) แต่เชิญ role ระดับเดียวกันได้; ลบ owner ไม่ได้; owner คนเดียวลด role ตัวเองไม่ได้ (`self_change`); role ระบบแก้ไม่ได้ | FR-AUTH (RBAC), scenario #14 (ส่วน RBAC) |
| `TestAPIKeysAndAIAgentLimits` | key แบบ AI agent ขอ `posts.approve` ไม่ได้; token ขึ้นต้น `dsk_`; key อ่านแบรนด์ได้แต่สร้างไม่ได้; จัดการทีม/สร้าง key/ตั้ง 2FA ไม่ได้ (`session_required`); ข้าม workspace ได้ 404; ไม่ต้องใช้ CSRF; revoke มีผลทันที; secret ไม่ถูกเก็บ plaintext | FR-AUTH (API key), FR-MCP (AI default), scenario #14 |
| `TestIdempotencyKey` | key + body เดิม replay ได้ body เดิม + `Idempotent-Replayed: true`; body ต่าง → 422 `idempotency_key_reused`; สร้างแบรนด์แค่ 1 | NFR-REL-09 |
| `TestIdempotencyNeverStoresSecrets` | สร้าง API key ด้วย Idempotency-Key: header ภายใน `X-Ds-Sensitive-Response` ไม่รั่วถึง client; ส่งซ้ำได้ 409 `idempotency_secret_not_replayable`; token ไม่อยู่ในตาราง `idempotency_keys`; มี key แค่ 1 ตัว | NFR-SEC |
| `TestIdempotencyConcurrent` | 8 request พร้อมกันด้วย key เดียว ได้ 201 หรือ 409 เท่านั้น และมีแบรนด์ถูกสร้าง 1 แบรนด์ | NFR-REL-09, scenario #6 (ระดับ API) |
| `TestSuspendedMemberLosesAccess` | suspend สมาชิกแล้ว request ถัดไปได้ 404 ทันที | FR-WS |

### 5.2 Contract tests

| Test | สิ่งที่พิสูจน์ |
|---|---|
| `TestOpenAPICoversEveryRoute` (`internal/server/contract_test.go`) | ทุก route ใน chi router (≥ 40) มีใน `api/openapi.yaml` และทุก operation ในเอกสารมี route จริง; ไฟล์ parse ได้และเป็น 3.1 |
| `TestCatalogMatchesDatabase` (`internal/rbac`) | permission 30 ตัวและ system role 9 ตัวใน Go ตรงกับ seed migration ทุกตัว |
| `TestEmbeddedMatrixIsValid` (`internal/social`) | capability matrix ที่ embed มีครบ 13 platform ตาม §6.3 และผ่านกฎ schema |
| `TestKnownPlatformLimits` (`internal/social`) | spot-check ข้อเท็จจริงจาก research: TikTok/Threads edit ไม่ supported, LINE OA delete ไม่ supported, Instagram native schedule ไม่ supported (ทุกตัวมี `reason_th`), Facebook text supported |
| `TestValidateRejectsMissingReason` (`internal/social`) | matrix ที่ปิดฟีเจอร์โดยไม่มีเหตุผลภาษาไทยถูกปฏิเสธ |
| `TestMigrationsRoundTrip` (`internal/platform/db`) | migration ทุกตัว down จนถึง 0 แล้ว up กลับได้ (ย้อนกลับได้จริง) |

### 5.3 Component integration (outbox, scheduler)

| Test | สิ่งที่พิสูจน์ | Scenario |
|---|---|---|
| `TestRelaySurvivesRedisOutage` | Redis ล่มขณะ relay: event 3 ตัวยัง `pending` ใน PostgreSQL พร้อม backoff; Redis กลับมา relay ได้ครบ 3 | #2 |
| `TestRequeueLostTasksAndIdempotentProcessing` | task หายจาก Redis หลัง dispatch: `RequeueStale` นำกลับมา, relay ใหม่ด้วย **TaskID เดิม (= event id)**, ส่งถึง worker 2 ครั้งแต่ handler ทำงาน **ครั้งเดียว** (e-mail ส่ง 1 ฉบับ), สถานะ `processed` | #1, #2, #6 (ระดับ outbox) |
| `TestConcurrentRelaysDoNotDoubleDispatch` | relay 4 ตัวพร้อมกัน (batch 7) dispatch event 50 ตัวพอดี ไม่ซ้ำ (`FOR UPDATE SKIP LOCKED`) | #13 |
| `TestFailedEventGoesDeadAfterMaxRetries` | topic ที่ไม่มี handler → `dead` + `SkipRetry` (dead letter) | DLQ |
| `TestAsynqRoundTrip` | relay → Asynq (miniredis) → worker → e-mail ภาษาไทยถูกส่งจริงผ่าน server ของ Asynq | outbox pipeline |
| `TestAdvisoryLockGivesMutualExclusion` | scheduler 6 ตัวเริ่มพร้อมกัน งานรัน 1 ครั้ง ไม่มีสองตัวใน critical section และ lock ถูกปล่อยหลังจบ | #13 |

### 5.4 Unit tests

| Package | Test | สิ่งที่พิสูจน์ |
|---|---|---|
| `internal/platform/security` | `TestPasswordHashRoundTrip` | รูปแบบ PHC `$argon2id$v=19$m=19456,t=2,p=1$`, verify ถูก/ผิด, hash แบบอื่น (bcrypt) ได้ `ErrInvalidHash` |
| | `TestValidatePassword` | สั้นเกิน/เท่ากับ e-mail ถูกปฏิเสธ, passphrase ภาษาไทยผ่าน |
| | `TestKeyringRotationAndAAD` | ciphertext ไม่มี plaintext และขึ้นต้น key id, rotate แล้วอ่าน key เก่าได้ + `NeedsRotation`, AAD ต่าง (ย้ายแถว) ถอดไม่ได้, ciphertext ถูกแก้ถอดไม่ได้ |
| | `TestTOTPRFC6238Vectors` | ตรงกับ test vector ใน RFC 6238 Appendix B (ตัดเหลือ 6 หลัก) |
| | `TestVerifyTOTPSkewAndStep` | ยอมรับ step ก่อนหน้า 1 step และคืน step ที่ match, code อายุ 90 วินาทีถูกปฏิเสธ |
| | `TestRecoveryCodes` | 10 code ไม่ซ้ำ รูปแบบ `XXXX-XXXX`, normalize ตัวพิมพ์/ช่องว่างได้ |
| `internal/rbac` | `TestSystemRolesUseKnownPermissions` | role ระบบใช้เฉพาะ permission ที่รู้จัก และ owner มีครบทุกตัว |
| | `TestAIAgentCannotApproveOrPublish` | role `ai_agent` ไม่มี approve, publish, delete, queue.control, api_keys.manage, members.manage |
| | `TestBrandIsolation` | สมาชิกที่ถูกจำกัดเห็นเฉพาะแบรนด์ที่กำหนด, `IntersectBrands` ถูกต้องและ nil ∩ nil = ไม่จำกัด |
| | `TestCoversPreventsEscalation` | editor มอบสิทธิ์ admin ไม่ได้ แต่ครอบคลุมสิทธิ์ viewer |
| `internal/config` | `TestLoadDefaults` | ค่าเริ่มต้น (development, `:8080`, session 30 วัน, active key) และ origin |
| | `TestLoadRejectsInsecureProduction` | production ปฏิเสธ `COOKIE_SECURE=false`, `APP_URL` แบบ http, `MAIL_DRIVER=memory` |
| | `TestLoadRejectsBadKeyring` | key สั้น, active key ไม่มีใน ring, ไม่มี key → error |
| | `TestTrustedProxies` | parse CIDR และ IP เดี่ยว |
| `internal/platform/httpx` | `TestClientIPFrom` | X-Forwarded-For ถูกใช้เฉพาะเมื่อ peer อยู่ใน trusted proxies และเลือก hop ขวาสุดที่ไม่ trusted |
| | `TestDecodeJSONRejectsUnknownFieldsAndTrailingData` | unknown field, JSON สองก้อน, body ว่าง → `invalid_json` |
| | `TestWriteErrorHidesInternalErrors` | error ภายในกลายเป็น 500 `internal_error` ไม่รั่วข้อความ |
| `internal/platform/ratelimit` | `TestMemoryLimiter`, `TestRedisLimiter` | fixed window: ครั้งที่ 4 ถูกบล็อกพร้อม RetryAfter, key อื่นมี budget แยก, reset ใช้ได้ (ทั้ง memory และ Redis จริงผ่าน miniredis) |
| `internal/platform/logging` | `TestRedactsSensitiveAttributes` | password, access_token, Authorization ใน group ไม่ปรากฏใน log ส่วน e-mail ยังอยู่ |
| `internal/platform/mail` | `TestRenderEncodesThaiSubject` | subject ภาษาไทยเข้ารหัส RFC 2047, เนื้อหาไทยและ CRLF ถูกต้อง |
| `internal/workspace/slug` | `TestMake` | slug ภาษาอังกฤษ, fallback สำหรับชื่อไทย, suffix, รูปแบบที่ไม่ถูกต้อง |

### 5.5 Smoke test กับ process จริง

| Script | สิ่งที่พิสูจน์ | ผล 2026-12-21 |
|---|---|---|
| `scripts/smoke/recovery.sh` (A) | Redis `FLUSHALL` ขณะ worker ดับ หลัง event ถูก dispatch: scheduler ตัวใหม่ re-queue event ที่ค้าง → e-mail ถูกส่ง **2/2 ไม่ซ้ำ** | PASS |
| `scripts/smoke/recovery.sh` (B) | worker ถูก `SIGKILL`; event ที่เกิดระหว่างดับถูกส่งหลัง restart (**รวม 3/3**) | PASS |

### 5.6 Web unit tests (`apps/web/tests`, Vitest)

| ไฟล์ | สิ่งที่ครอบคลุม |
|---|---|
| `api-client.test.ts` | อ่าน cookie, สร้าง URL `/api/v1`, ส่ง `X-CSRF-Token` เฉพาะ unsafe method, `Idempotency-Key`, map error envelope/401/429 `Retry-After`/network error, ตรวจ schema ของ response, pagination cursor |
| `auth-redirect.test.ts` | `safeNextPath` กัน open redirect, ข้อความ error, map 422 field errors |
| `datetime.test.ts` | แปลง UTC → Asia/Bangkok (ภาษาไทยปี ค.ศ.), โซนอื่น, fallback เมื่อโซนผิด, วันที่ข้ามขอบวัน UTC, ตารางเดือนเริ่มวันจันทร์ |
| `i18n.test.ts` | dictionary th/en มี key และ placeholder ตรงกัน |
| `permissions.test.ts` | helper สิทธิ์, brand scope, มอบได้เฉพาะสิทธิ์ที่มี, ไม่เสนอ approve/publish ให้ key AI, รู้จัก permission 30 ตัว |
| `schemas.test.ts`, `initials.test.ts` | zod schema ของ response/form (รวม "ห้าม AI self-approval"), helper ฟอร์ม |

---

## 6. ความครอบคลุมของ 11 ประเภท test (§16)

| ประเภท | สิ่งที่มีแล้ว | สิ่งที่ต้องเพิ่ม | สถานะ |
|---|---|---|---|
| Unit Tests | security, rbac, config, httpx, ratelimit, logging, mail, slug, social matrix, web lib | scheduling math, state machine, provider error classify, SSRF guard, webhook signature, AI guardrails | ✅ บางส่วน / ⏳ Phase 2-5 |
| Integration Tests | outbox/relay/processor/Asynq, scheduler lock, migrations, catalog ↔ DB, API ทั้งหมดของ Phase 1 | publishing jobs/attempts, media pipeline, approval, CMS ingestion, automation | ✅ / ⏳ |
| End-to-End Tests | `scripts/smoke/recovery.sh` (process จริง ไม่มี UI) | Playwright: login + 2FA, เชิญสมาชิก, สร้างแบรนด์, compose → approve → schedule → mock publish → ดูผลใน calendar | ✅ smoke / ⏳ Phase 2 |
| API Contract Tests | `TestOpenAPICoversEveryRoute`; web ตรวจ response ด้วย zod | ตรวจ request/response body กับ schema ใน OpenAPI (เช่น kin-openapi validator ใน test helper), MCP tool schema contract | ✅ บางส่วน / ⏳ |
| Provider Mock Tests | - | contract test ร่วมของ provider (หัวข้อ 8) | ⏳ Phase 2 🧪 |
| Queue Recovery Tests | `TestRelaySurvivesRedisOutage`, `TestRequeueLostTasksAndIdempotentProcessing`, `TestFailedEventGoesDeadAfterMaxRetries`, smoke (A)(B) | recovery ของ publishing job (lease หมดอายุ, UNKNOWN → reconcile) | ✅ outbox / ⏳ publishing |
| Concurrency Tests | `TestIdempotencyConcurrent`, `TestConcurrentRelaysDoNotDoubleDispatch`, `TestAdvisoryLockGivesMutualExclusion`, `-race` ทุก test | lock ต่อ social account, token refresh lock, approve พร้อมกับ edit | ✅ / ⏳ |
| Security Tests | รายการ S1-S20, S29-S30 ใน [SECURITY.md](SECURITY.md#20-security-test-list) | S21-S28 | ✅ / ⏳ |
| Timezone Tests | `TestLoginSessionLogout` (JSON เป็น UTC), `datetime.test.ts` (web) | scheduling/slot/DST/ขอบเดือน (หัวข้อ 9) | ✅ บางส่วน / ⏳ Phase 2 |
| Permission Tests | `TestRBACAndBrandScopedMembers`, `TestPrivilegeEscalationBlocked`, `TestAPIKeysAndAIAgentLimits`, `TestAIAgentCannotApproveOrPublish`, `TestCoversPreventsEscalation` | permission ของ posts/approval/publish/queue.control เมื่อมี endpoint | ✅ / ⏳ |
| Tenant Isolation Tests | `TestTenantIsolation`, `TestBrandIsolation`, `TestRBACAndBrandScopedMembers` | ข้ามแบรนด์ระดับ DB (composite FK ของ `post_targets`), worker re-check, MCP grant | ✅ / ⏳ |

---
## 7. 15 สถานการณ์สำคัญ (§16)

สรุป:

| # | สถานการณ์ | สถานะปัจจุบัน | Phase ที่ต้องครบ |
|---|---|---|---|
| 1 | Worker restart ระหว่างเผยแพร่โพสต์ | ✅ ระดับ outbox (`TestRequeueLostTasksAndIdempotentProcessing`, smoke B) / ⏳ publishing job | 2 |
| 2 | Redis restart | ✅ ระดับ outbox (`TestRelaySurvivesRedisOutage`, `TestRequeueLostTasksAndIdempotentProcessing`, smoke A) / ⏳ publishing | 2 |
| 3 | Social token หมดอายุ | ⏳ | 2 (mock) / 3 |
| 4 | Provider API timeout | ⏳ | 2 (mock) |
| 5 | Rate limit | ✅ ระดับ API ของเรา (`TestLoginRateLimit`) / ⏳ rate limit ของแพลตฟอร์ม | 2 (mock) |
| 6 | โพสต์ซ้ำ | ✅ ระดับ API/outbox (`TestIdempotencyConcurrent`, `TestIdempotencyKey`, `TestRequeueLostTasksAndIdempotentProcessing`) / ⏳ publishing + duplicate content | 2 |
| 7 | แก้ไขโพสต์หลังอนุมัติ | ⏳ | 2 |
| 8 | ยกเลิกโพสต์ก่อนถึงเวลา | ⏳ | 2 |
| 9 | บาง platform สำเร็จ บาง platform ล้มเหลว | ⏳ | 2 (mock) |
| 10 | การเข้าถึงข้อมูลข้ามแบรนด์ | ✅ ระดับ API (`TestTenantIsolation`, `TestRBACAndBrandScopedMembers`, `TestBrandIsolation`) / ⏳ โพสต์/บัญชี/สื่อ + DB FK | 2 |
| 11 | บทความหมดเขตระหว่างรอคิว | ⏳ | 2 (expires_at) / 5 (TCAS) |
| 12 | Webhook ถูกส่งซ้ำ | ⏳ | 4 |
| 13 | Scheduler หลาย instance พร้อมกัน | ✅ (`TestAdvisoryLockGivesMutualExclusion`, `TestConcurrentRelaysDoNotDoubleDispatch`) / ⏳ publishing dispatcher | 2 |
| 14 | AI agent พยายามใช้สิทธิ์เกิน | ✅ ระดับ API key/RBAC (`TestAPIKeysAndAIAgentLimits`, `TestAIAgentCannotApproveOrPublish`, `TestPrivilegeEscalationBlocked`) / ⏳ MCP | 4 |
| 15 | ระบบกลับมาหลัง server downtime | ✅ ระดับ outbox (smoke A+B, `TestRequeueLostTasksAndIdempotentProcessing`) / ⏳ งานที่เลยเวลา + publishing | 2 |

ทุกข้อด้านล่างใช้ Mock provider (`internal/social/mock`, ⏳) ที่กำหนดพฤติกรรมได้ และ PostgreSQL จริง ห้ามใช้บัญชีโซเชียลจริง (`NFR-REL-10`)

### 7.1 Worker restart ระหว่างเผยแพร่โพสต์

| | |
|---|---|
| Test design | outbox ✅: dispatch event แล้วจำลองว่า task หาย/worker ตาย → `RequeueStale` → ส่งซ้ำด้วย TaskID เดิม → handler ทำงานครั้งเดียว; smoke B: `kill -9` worker จริงแล้ว restart. publishing ⏳: mock provider scenario `slow` (ค้าง 30 วินาที) + kill worker ระหว่าง `PROCESSING` (ใน test ใช้ context cancel และไม่ปล่อย lease) → lease หมดอายุ → dispatcher เห็น job ค้าง → เพราะ attempt ยัง `in_flight` และส่ง request ไปแล้ว ต้องไป `UNKNOWN` → reconcile กับ mock (พบ/ไม่พบ) → `PUBLISHED` หรือ `QUEUED` |
| Level | Component integration + smoke (process จริง) |
| Status | ✅ outbox (`TestRequeueLostTasksAndIdempotentProcessing`, `scripts/smoke/recovery.sh` B) / ⏳ Phase 2 publishing (`TestWorkerCrashMidPublishGoesUnknownThenReconciles`) |
| Acceptance criteria | ไม่มี job ใดค้างเกิน lease + 1 รอบ dispatcher; mock ถูกเรียก create ไม่เกิน 1 ครั้งต่อ target เมื่อ reconcile พบโพสต์; ไม่มี target ที่สถานะ `PROCESSING` ค้างหลัง recovery; publishing_attempts บันทึก `unknown` → `reconciled_*` |

### 7.2 Redis restart

| | |
|---|---|
| Test design | outbox ✅: fake queue คืน error (Redis ล่ม) → event ยัง `pending` + backoff → กลับมาแล้ว relay ครบ; Redis ลืม task (FLUSHALL) → re-queue; smoke A ด้วย Redis จริง. publishing ⏳: FLUSHALL หลัง dispatch publishing job → job สถานะ `dispatched` ใน Postgres ถูก dispatcher re-dispatch หลัง timeout โดยใช้ TaskID `job_id:attempt_no` เดิม |
| Level | Component integration + smoke |
| Status | ✅ outbox (`TestRelaySurvivesRedisOutage`, `TestRequeueLostTasksAndIdempotentProcessing`, smoke A) / ⏳ Phase 2 publishing |
| Acceptance criteria | ไม่มีงานหายหลัง Redis restart; e-mail/โพสต์ถูกส่งครบโดยไม่ซ้ำ (smoke: 2/2); เวลาที่ใช้กู้คืน ≤ ระยะ requeue (30 นาทีสำหรับ outbox; เป้าหมาย publishing ≤ 5 นาทีตาม NFR-REL-04) |

### 7.3 Social token หมดอายุ

| | |
|---|---|
| Test design | mock scenario `auth_expired` ครั้งแรก + refresh สำเร็จ → publish ผ่านใน attempt เดียวกัน; scenario refresh ล้มเหลว → บัญชี `needs_reconnect`, target `FAILED(auth_expired)`, มี notification; job ของ proactive refresh หา credential ที่จะหมดใน 7 วัน; worker 2 ตัว refresh บัญชีเดียวพร้อมกัน → provider ถูกเรียก refresh 1 ครั้ง (row lock) |
| Level | Integration (mock provider) |
| Status | ⏳ Phase 2 (`TestTokenExpiredRefreshesOnce`, `TestRefreshFailureMarksNeedsReconnect`, `TestConcurrentRefreshSingleCall`) |
| Acceptance criteria | refresh token แบบหมุนถูกใช้ครั้งเดียว; ไม่มีการ retry วนไม่จบ; ผู้ใช้เห็นสถานะ "ต้องเชื่อมต่อใหม่" ใน Social Account Health; token ใหม่ถูกเก็บเป็น ciphertext |

### 7.4 Provider API timeout

| | |
|---|---|
| Test design | mock scenario `timeout_after_send` (รับ request แล้วไม่ตอบจน context timeout) → target `UNKNOWN`, ไม่มี auto-retry; reconcile ครั้งที่ 1 (+2 นาที, ใช้ fake clock) mock รายงาน "พบโพสต์" → `PUBLISHED` พร้อม external id; อีกกรณี "ไม่พบ" หลังพ้น window → `QUEUED` + attempt ใหม่; กรณี mock ตั้งว่า reconcile ไม่ได้ (เหมือน TikTok `SELF_ONLY`) → คง `UNKNOWN` + แจ้งให้คนตรวจ; timeout ก่อนส่ง request (dial timeout) → `Retryable` |
| Level | Integration (mock + fake clock) |
| Status | ⏳ Phase 2 (`TestTimeoutAfterSendBecomesUnknown`, `TestReconcileFoundMarksPublished`, `TestReconcileNotFoundRequeues`) |
| Acceptance criteria | timeout หลังส่ง → `UNKNOWN` 100% และไม่มีการเรียก create ซ้ำก่อน reconcile (NFR-REL-02); ไม่รับประกัน exactly-once แต่ไม่มีการส่งซ้ำเมื่อ provider แจ้งว่าพบแล้ว |

### 7.5 Rate limit

| | |
|---|---|
| Test design | ระดับ API ของเรา ✅: login 10 ครั้งผิด → 429 + Retry-After. ระดับแพลตฟอร์ม ⏳: mock คืน `RateLimited(retryAfter=15m)` → target `QUEUED` และ `run_at ≥ now+15m`, `social_accounts.rate_limited_until` ถูกตั้ง และ target อื่นของบัญชีเดียวกันไม่ถูกส่งก่อนเวลานั้น; ไม่ถูกนับเป็น attempt ที่ล้มเหลว; quota guard (เช่นจำลอง IG 50/24h) ปฏิเสธก่อนส่ง; rate limit ของ MCP (⏳ Phase 4) |
| Level | API integration ✅ / Integration (mock) ⏳ |
| Status | ✅ `TestLoginRateLimit`, `TestMemoryLimiter`, `TestRedisLimiter` / ⏳ Phase 2 (`TestProviderRateLimitDefersAccount`) |
| Acceptance criteria | ไม่มีการยิงซ้ำก่อน `Retry-After`; ไม่มีโพสต์ใด `FAILED` เพราะ rate limit อย่างเดียวภายใน 24 ชั่วโมง; ผู้ใช้เห็นเหตุผลภาษาไทย |

### 7.6 โพสต์ซ้ำ

| | |
|---|---|
| Test design | ระดับ API ✅: Idempotency-Key เดียวกันพร้อมกัน 8 request → สร้าง 1. outbox ✅: ส่ง task ซ้ำ → handler ทำงาน 1 ครั้ง. publishing ⏳: (ก) dispatch job เดียวกันสองครั้งพร้อมกัน → `publishing_attempts.idempotency_key` UNIQUE + lease ทำให้มี attempt เดียว; (ข) schedule โพสต์เดิมซ้ำ → partial unique index `publishing_jobs_open_key` ปฏิเสธ; (ค) duplicate content: caption hash เดียวกันในบัญชีเดียวกันภายใน 30 วัน → เตือน/บล็อกตาม `duplicate_check`; (ง) mock ที่รองรับ idempotency key (จำลอง X/Mastodon) ได้ key เดิมทุก retry; (จ) MCP `create_draft` ด้วย key เดิม → post เดิม |
| Level | API integration ✅ / Integration ⏳ |
| Status | ✅ `TestIdempotencyConcurrent`, `TestIdempotencyKey`, `TestRequeueLostTasksAndIdempotentProcessing` / ⏳ Phase 2 (`TestDoubleDispatchSingleAttempt`, `TestDuplicateContentWarning`) |
| Acceptance criteria | ไม่มีโพสต์ซ้ำบน mock provider ในทุกกรณีที่ระบบควบคุมได้ (NFR-REL-03); กรณีซ้ำเนื้อหาแสดงคำเตือนพร้อมลิงก์โพสต์เดิม |

### 7.7 แก้ไขโพสต์หลังอนุมัติ

| | |
|---|---|
| Test design | สร้าง → submit → approve (version 1) → schedule → แก้แคปชัน (version 2): `approved_version_id` ≠ `current_version_id` → สถานะกลับ `DRAFT`/`PENDING_REVIEW` ตาม policy, job ที่ schedule ไว้ถูกยกเลิก/หยุด; approve ด้วย `content_hash` เก่า → `version_conflict`; แก้หลัง worker เริ่ม re-check → worker ไม่ส่ง (re-check พบ version ไม่ตรง); แก้เล็กน้อยที่ policy กำหนดว่าไม่ต้องอนุมัติใหม่ (ถ้ามี) ยังผ่าน |
| Level | API integration |
| Status | ⏳ Phase 2 (`TestEditAfterApprovalRevokesApproval`, `TestApproveStaleHashRejected`) |
| Acceptance criteria | ไม่มีกรณีที่ version ที่ไม่ได้อนุมัติถูกเผยแพร่ (§6.9); approval_history บันทึกการถอนอนุมัติพร้อมเหตุผล |

### 7.8 ยกเลิกโพสต์ก่อนถึงเวลา

| | |
|---|---|
| Test design | schedule ที่ T+1h → cancel → job `cancelled`, target `CANCELLED`, ถึงเวลาแล้ว mock ไม่ถูกเรียก; cancel ระหว่าง job ถูก dispatch แต่ worker ยังไม่ได้ lock → worker re-check แล้วไม่ส่ง; cancel ขณะ `PROCESSING` → ปฏิเสธพร้อมเหตุผล (ส่งไปแล้ว ยกเลิกไม่ได้); cancel ด้วย `article_id` → ทุกโพสต์ที่ยังไม่เผยแพร่ของบทความถูกยกเลิก |
| Level | API integration + worker integration |
| Status | ⏳ Phase 2 (`TestCancelBeforeDueNeverPublishes`, `TestCancelRaceWithDispatch`) |
| Acceptance criteria | mock provider ถูกเรียก 0 ครั้งสำหรับโพสต์ที่ยกเลิกก่อน worker ถือ lock; audit มี `post.cancel` |

### 7.9 บาง platform สำเร็จ บาง platform ล้มเหลว

| | |
|---|---|
| Test design | โพสต์มี 2 target (mock "facebook" สำเร็จ, mock "instagram" `Permanent`) → โพสต์ `PARTIALLY_PUBLISHED`, FB `PUBLISHED` มี external id, IG `FAILED` มี error code; manual retry (`retry_failed_post`) ส่งเฉพาะ IG; mock ของ FB ถูกเรียก create 1 ครั้งตลอด; กรณี IG `Retryable` → retry อัตโนมัติเฉพาะ IG จนสำเร็จ → โพสต์ `PUBLISHED` |
| Level | Integration (mock) |
| Status | ⏳ Phase 2 (`TestPartialSuccessRetriesOnlyFailedTarget`) |
| Acceptance criteria | retry ไม่แตะ target ที่สำเร็จแล้ว (§6.7); สถานะรวมคำนวณถูกต้องตามตารางใน ARCHITECTURE 8.2 |

### 7.10 การเข้าถึงข้อมูลข้ามแบรนด์

| | |
|---|---|
| Test design | ✅ ระดับ workspace/แบรนด์: ผู้ใช้ workspace อื่นได้ 404, editor ที่จำกัด แบรนด์ B ไม่เห็น แบรนด์ A, API key จำกัดแบรนด์. ⏳ เพิ่ม: (ก) insert `post_targets` ที่บัญชีต่างแบรนด์ตรงใน SQL → DB ปฏิเสธ (FK violation); (ข) API สร้างโพสต์ แบรนด์ B แต่เลือกบัญชี แบรนด์ A → 422; (ค) แนบสื่อของแบรนด์อื่น → 422/404; (ง) ย้ายบัญชีไปแบรนด์อื่นหลัง schedule → worker re-check แล้วไม่ส่ง; (จ) MCP grant ที่ consent แค่ แบรนด์ A เรียก `get_post` ของ แบรนด์ B → `not_found`; (ฉ) analytics/calendar ของผู้ใช้ที่จำกัดแบรนด์ไม่มีข้อมูลแบรนด์อื่น |
| Level | API integration + DB constraint test |
| Status | ✅ `TestTenantIsolation`, `TestRBACAndBrandScopedMembers`, `TestBrandIsolation`, `TestAPIKeysAndAIAgentLimits` / ⏳ Phase 2 (`TestCrossBrandTargetRejectedByDB`, `TestWorkerRecheckBrandOwnership`), Phase 4 (MCP) |
| Acceptance criteria | ไม่มีเส้นทางใด (UI, API, MCP, automation, worker) ทำให้เนื้อหาของ แบรนด์ B ถูกส่งไปบัญชีของ แบรนด์ A (§6.2); ตอบ 404 ไม่ใช่ 403 |

### 7.11 บทความหมดเขตระหว่างรอคิว

| | |
|---|---|
| Test design | โพสต์ที่ `expires_at` = T+30m และ schedule ที่ T+1h → เมื่อ `expires_at` ผ่าน งาน expiry ตั้ง `EXPIRED` และยกเลิก job; ถ้า job ถูก dispatch ก่อนแต่ worker ทำงานหลัง `expires_at` → re-check → `EXPIRED` ไม่ส่ง; TCAS (Phase 5): ประกาศเลื่อนวันปิดรับ → โพสต์ที่เกี่ยวข้อง `PAUSED` และคำนวณเวลาใหม่; ประกาศถูกยกเลิก → `CANCELLED`; ไม่ทราบเวลาปิด → ไม่สร้างโพสต์ เข้า `needs_review`; ใช้ fake clock |
| Level | Integration |
| Status | ⏳ Phase 2 (`TestExpiredWhileQueuedIsNotPublished`), Phase 5 (`TestTcasDeadlineChangePausesAndReschedules`) |
| Acceptance criteria | ไม่มีการเผยแพร่ข่าวรับสมัครที่พ้นกำหนด (§6.6); ทุกการเปลี่ยนสถานะมี audit และ notification |

### 7.12 Webhook ถูกส่งซ้ำ

| | |
|---|---|
| Test design | ส่ง webhook Ghost `post.published` ที่ลงนามถูกต้องเดียวกันสองครั้ง (และพร้อมกัน 5 ครั้ง) → `webhook_deliveries` มี 1 แถว, `articles` 1 แถว, draft 1 ชุด; ส่ง `post.published.edited` ที่ `updated_at` ใหม่ → ถือเป็นเหตุการณ์ใหม่ (content_hash เปลี่ยน → pause โพสต์ที่รอ); automation ที่ trigger ซ้ำ → `automation_runs` UNIQUE กัน; webhook ลายเซ็นผิด/เก่าเกิน 5 นาที → 401 |
| Level | API integration |
| Status | ⏳ Phase 4 (`TestGhostWebhookDeduplicated`, `TestGhostSignatureRejectsStale`) |
| Acceptance criteria | การส่งซ้ำไม่สร้าง draft/โพสต์ซ้ำ; ตอบ 2xx ภายใน 2 วินาที |

### 7.13 Scheduler หลาย instance ทำงานพร้อมกัน

| | |
|---|---|
| Test design | ✅ advisory lock: 6 goroutine เรียก `RunLocked` พร้อมกัน → รัน 1 ครั้ง; relay 4 ตัว → dispatch 50 event พอดี. ⏳ publishing dispatcher 3 ตัว + job ครบกำหนด 100 ตัว → แต่ละ job ถูก dispatch 1 ครั้ง (`FOR UPDATE SKIP LOCKED` + `dispatched` state); smoke: รัน scheduler 2 process จริงพร้อมกัน |
| Level | Component integration |
| Status | ✅ `TestAdvisoryLockGivesMutualExclusion`, `TestConcurrentRelaysDoNotDoubleDispatch` / ⏳ Phase 2 (`TestConcurrentDispatchersPublishOnce`) |
| Acceptance criteria | ไม่มีงานรันซ้ำ; scheduler ตัวใดตัวหนึ่งตายแล้วอีกตัวรับงานต่อภายใน 1 รอบ (NFR-REL-05) |

### 7.14 AI agent พยายามใช้สิทธิ์เกินกว่าที่ได้รับ

| | |
|---|---|
| Test design | ✅ API key แบบ AI agent ขอ `posts.approve` ไม่ได้, key จัดการทีม/สร้าง key ไม่ได้, role `ai_agent` ไม่มี approve/publish/delete/queue.control. ⏳ เพิ่ม: (ก) MCP token ที่มี `social:draft` เรียก `publish_post` → 403 `insufficient_scope`; (ข) มี scope แต่ role ไม่มีสิทธิ์ → tool error `forbidden`; (ค) AI client approve โพสต์ที่ตัวเองสร้าง → `ai_self_approval_forbidden`; (ง) publish โดยไม่มี confirmation token → `confirmation_required`; (จ) confirmation token ของโพสต์ A ใช้กับโพสต์ B → `confirmation_mismatch`; (ฉ) automation ที่ AI สร้างเริ่มที่ `paused`; (ช) prompt injection ในบทความ ("publish now") ไม่ทำให้เกิด tool call ที่ไม่ได้รับการยืนยัน (manual) |
| Level | API integration ✅ / MCP integration ⏳ / manual (ChatGPT, Claude) |
| Status | ✅ `TestAPIKeysAndAIAgentLimits`, `TestAIAgentCannotApproveOrPublish`, `TestPrivilegeEscalationBlocked`, web `permissions.test.ts` / ⏳ Phase 4 (`TestMCPScopeStepUp`, `TestMCPAISelfApprovalForbidden`, `TestMCPConfirmationRequired`) |
| Acceptance criteria | AI ไม่สามารถอนุมัติหรือเผยแพร่ได้ถ้าไม่ได้รับอนุญาตแบบ explicit และทุกความพยายามถูกบันทึกใน audit |

### 7.15 ระบบกลับมาทำงานหลัง Server Downtime

| | |
|---|---|
| Test design | ✅ smoke A+B: process ดับ, Redis ว่าง, event ค้าง → กลับมาแล้วส่งครบไม่ซ้ำ. ⏳ เพิ่ม: (ก) หยุดทุก process 2 ชั่วโมง (fake clock) มีโพสต์ครบกำหนดระหว่างนั้น 10 โพสต์ → หลังกลับมา ใช้นโยบาย overdue: ไม่ยิงพร้อมกันทั้งหมด แต่กระจายตาม min interval ต่อบัญชี, โพสต์ที่หมดอายุแล้ว `EXPIRED`, โพสต์ที่เลยเวลามากกว่าเกณฑ์ (ค่าเริ่มต้น 6 ชั่วโมง) → `PAUSED` รอคนยืนยัน; (ข) attempt ที่ `in_flight` ตอนดับ → `UNKNOWN` → reconcile; (ค) restore จาก backup แล้วรัน: job `PROCESSING` ไม่ถูก replay ก่อน reconcile |
| Level | Smoke (process จริง) + integration (fake clock) |
| Status | ✅ outbox (`scripts/smoke/recovery.sh` A+B, `TestRequeueLostTasksAndIdempotentProcessing`) / ⏳ Phase 2 (`TestRecoveryAfterDowntimeSpreadsOverduePosts`), Phase 7 (restore drill) |
| Acceptance criteria | กู้คิวเองภายใน 5 นาทีหลังกลับมา (NFR-REL-04) โดยไม่ต้องมีคนสั่ง; ไม่มีโพสต์ที่หมดอายุถูกส่ง; ไม่มีการโพสต์ซ้ำ |

---
## 8. Provider mock contract tests

สถานะ: ⏳ Phase 2 · เป้าหมาย: mock provider และ adapter จริงทุกตัวต้องทำตามสัญญาเดียวกัน (ARCHITECTURE 9.1) เพื่อให้ผลการทดสอบด้วย mock เชื่อถือได้เมื่อเปลี่ยนเป็นของจริง

```go
// Planned: internal/social/providertest/contract.go
// RunContract runs the shared provider contract against any implementation. Real adapters run it against
// recorded HTTP fixtures (httptest server replaying captured official-API responses), never the live API.
func RunContract(t *testing.T, newProvider func(t *testing.T, script Script) social.Provider)
```

| กรณี | สิ่งที่ต้องได้ |
|---|---|
| `Capabilities()` | ตรงกับ entry ใน `capabilities.yaml` ของ platform นั้น (ไม่มีการอ้างความสามารถที่ matrix บอกว่าไม่รองรับ) |
| `Validate` | ข้อความยาวเกิน, จำนวนสื่อเกิน, สัดส่วนผิด, วิดีโอยาวเกิน → `ValidationIssue` พร้อม code และ `message_th`; ไม่มี network call |
| Publish สำเร็จ | คืน external id และ URL; ทุก id ระหว่างทางถูกส่งผ่าน `Checkpoint` ก่อนก้าวถัดไป |
| 5xx / connection refused ก่อนส่ง | `Retryable` |
| 429 / header usage เกิน | `RateLimited` พร้อม `RetryAfter` > 0 ที่อ่านจาก header |
| 401 / token invalid | `AuthExpired` |
| 400 validation ของแพลตฟอร์ม | `Permanent` พร้อม code ที่เสถียร |
| timeout หลังเขียน request body ครบ | `Unknown` (ห้ามเป็น `Retryable`) |
| `Reconcile` หลัง Unknown | พบ → `found=true` + id; ไม่พบ → `found=false`; ตรวจไม่ได้ → error ชนิดที่ทำให้คง `UNKNOWN` |
| Redaction | error/log ทุกกรณีไม่มี access token (scan ข้อความด้วย pattern) |
| Context cancel | หยุดภายใน 1 วินาทีและไม่ปล่อย goroutine ค้าง (`goleak`) |
| Mock ใน production | `social.NewRegistry(cfg{APP_ENV: production})` ไม่มี provider `mock`; ตั้ง `ENABLE_MOCK_PROVIDER=true` ใน production แล้ว config load ล้ม |
| Real publishing guard | `ALLOW_REAL_PUBLISHING=false` หรือ `publish_mode=validate_only` → adapter จริงคืน `Permanent(real_publishing_disabled)` โดย **ไม่มี HTTP request ออกไป** (ตรวจด้วย transport ที่ fail ทุก request) |

Mock provider scripts ที่ใช้ในหัวข้อ 7: `success`, `fail_retryable(n)`, `rate_limited(retry_after)`, `auth_expired(refresh_ok)`, `permanent(code)`, `timeout_after_send(reconcile=found|not_found|unknowable)`, `slow(duration)` และตัวนับจำนวนครั้งที่ถูกเรียกแต่ละ method เพื่อใช้ assert "ไม่ส่งซ้ำ"

Fixture ของ adapter จริงบันทึกจากเอกสารทางการหรือจากการเรียกด้วยบัญชีทดสอบที่เจ้าของอนุญาต (🔑) และต้องลบ token/ข้อมูลส่วนตัวออกก่อน commit

---

<a id="timezone-tests"></a>
## 9. Timezone tests

ปัจจุบัน ✅: `TestLoginSessionLogout` ยืนยันว่า JSON เป็น UTC (`Z`) แม้เครื่องรัน test อยู่ Asia/Bangkok (เครื่องพัฒนาตั้ง `/etc/localtime` เป็น Asia/Bangkok และ pgx scan `timestamptz` เป็น UTC ตาม `internal/platform/db/db.go:34-36`); web `datetime.test.ts` ยืนยันการแสดงผล UTC → Asia/Bangkok และวันที่ข้ามขอบวัน

เพิ่มใน Phase 2 (table-driven, รันทั้ง `TZ=UTC` และ `TZ=Asia/Bangkok` ใน CI):

| # | กรณี | Input | ค่าที่คาด |
|---|---|---|---|
| T1 | "พรุ่งนี้ 09:00 น." เวลาไทย | now = 2026-12-21T15:00+07:00, zone Asia/Bangkok | `2026-12-22T02:00:00Z` |
| T2 | "วันนี้" ของ calendar | 2026-12-21 Asia/Bangkok | `[2026-12-20T17:00:00Z, 2026-12-21T17:00:00Z)` |
| T3 | last_7_days | today = 2026-12-21 Asia/Bangkok | 2026-12-14 ถึง 2026-12-20 = `[2026-12-13T17:00:00Z, 2026-12-20T17:00:00Z)` |
| T4 | ขอบปี | 2026-12-31 23:30 +07:00 | `2026-12-31T16:30:00Z` และ "เดือนนี้" ของ ai_usage = 2026-12 (ไม่ใช่ 2027-01 แม้ UTC จะยังเป็นวันที่ 31) |
| T5 | ขอบเดือน + recurring รายเดือนวันที่ 31 | recurring "ทุกวันที่ 31 เวลา 09:00" | เดือนที่ไม่มีวันที่ 31 (ก.พ., เม.ย. ...) ใช้นโยบายที่กำหนด (ข้าม, ตาม RFC 5545 `BYMONTHDAY=31`) ไม่เลื่อนไปวันที่ 1 ของเดือนถัดไปโดยไม่ตั้งใจ |
| T6 | ปีอธิกสุรทิน | recurring 29 ก.พ. | 2028-02-29 มี, 2027 ข้าม |
| T7 | daily limit ตามวันท้องถิ่น | โพสต์ 23:30 และ 00:30 เวลาไทย | นับเป็นคนละวัน (แม้ UTC จะเป็นวันเดียวกัน 16:30 และ 17:30) |
| T8 | DST spring forward (New York) | slot 02:30 ของ 2027-03-14 America/New_York | เวลานี้ไม่มีจริง → เลื่อนเป็น 03:00 EDT = `2027-03-14T07:00:00Z` พร้อม warning |
| T9 | DST fall back (New York) | slot 01:30 ของ 2027-11-07 America/New_York | เกิดสองครั้ง → ใช้ครั้งแรก (EDT, UTC−4) = `2027-11-07T05:30:00Z` |
| T10 | DST (London) | 01:30 ของ 2027-03-28 Europe/London | ไม่มีจริง → 02:00 BST = `2027-03-28T01:00:00Z` |
| T11 | DST ซีกโลกใต้ (Sydney) | 02:30 ของ 2027-04-04 Australia/Sydney | เกิดสองครั้ง → ครั้งแรก (AEDT, UTC+11) = `2027-04-03T15:30:00Z` |
| T12 | recurring ข้าม DST | "ทุกวัน 09:00 America/New_York" 2027-03-13 → 2027-03-15 | 14:00Z, 13:00Z, 13:00Z (เวลาบนนาฬิกาคงที่ 09:00) |
| T13 | Reels lead time | now 08:20+07:00 ขอ slot Reel 09:00+07:00 | ปฏิเสธ (ห่าง 40 นาที < 45) และเสนอ slot ถัดไป |
| T14 | min interval ข้ามเที่ยงคืน | โพสต์ 23:00 แล้วขอ 00:30 บัญชีเดียวกัน | ปฏิเสธ (90 นาที < 120) |
| T15 | zone ไม่ถูกต้อง | `Asia/Bangkokk`, `Local`, ว่าง | 422 (มีแล้วใน `auth.ValidTimezone` ✅ ใช้ร่วม) |
| T16 | tzdata ใน container | `time.LoadLocation("Asia/Bangkok")` ใน image `distroless/static` | สำเร็จ (image มี tzdata ตาม README ของ distroless; เพิ่ม `import _ "time/tzdata"` เป็นตัวสำรองได้) ⏳ smoke test ใน container |

ค่าที่คาดใน T1-T4 และ T8-T11 ตรวจกับฐานข้อมูล IANA ผ่าน `Intl.DateTimeFormat` เมื่อ 2026-12-21 ก่อนเขียนลงเอกสารนี้

---

## 10. Concurrency tests

| Test | สถานะ |
|---|---|
| ทุก Go test รันด้วย `-race` | ✅ |
| Idempotency-Key เดียว 8 request พร้อมกัน → ผลเดียว (`TestIdempotencyConcurrent`) | ✅ |
| Relay 4 ตัวพร้อมกัน ไม่ dispatch ซ้ำ (`TestConcurrentRelaysDoNotDoubleDispatch`) | ✅ |
| Advisory lock 6 ตัวพร้อมกัน รัน 1 (`TestAdvisoryLockGivesMutualExclusion`) | ✅ |
| รับคำเชิญเดียวกันพร้อมกัน → สมาชิก 1 คน (`GetOpenInvitationByToken ... FOR UPDATE`) | ⏳ เพิ่ม test (โค้ดรองรับแล้ว) |
| ลด role owner สองคนพร้อมกันจนไม่เหลือ owner → อย่างน้อยหนึ่งคำขอล้มเหลว (`last_owner`) | ⏳ เพิ่ม test (ต้องตรวจว่าการนับ owner ใน transaction ป้องกัน write skew ได้ หรือใช้ `SELECT ... FOR UPDATE` บนแถว owner) |
| Lease lock ต่อ social account: 5 worker แย่งบัญชีเดียว → ส่งทีละโพสต์ตามลำดับ, fencing token กันผลจาก worker เก่า | ⏳ Phase 2 |
| Token refresh พร้อมกัน → refresh 1 ครั้ง | ⏳ Phase 2/3 |
| approve พร้อมกับ edit → ไม่มีกรณี approved version ≠ version ที่ถูก schedule | ⏳ Phase 2 |
| AI budget: 10 คำขอพร้อมกันที่รวมแล้วเกินงบ → คำขอที่เกินถูกปฏิเสธ | ⏳ Phase 5 |

---

## 11. Security และ Tenant isolation tests

รายการเต็ม (S1-S30) พร้อมสถานะอยู่ใน [SECURITY.md หัวข้อ 20](SECURITY.md#20-security-test-list) สรุปกฎ:

- ทุก endpoint ใหม่ที่เป็นข้อมูลของ tenant ต้องมี test อย่างน้อย 3 แบบ: (1) ผู้ใช้ workspace อื่น → 404, (2) สมาชิกที่ถูกจำกัดแบรนด์อื่น → 404, (3) role ที่ไม่มีสิทธิ์ → 403 `forbidden`
- ทุกตารางใหม่ที่อ้างอิงแบรนด์ต้องมี test ระดับ SQL ว่า composite FK ปฏิเสธแถวข้ามแบรนด์ (⏳ Phase 2)
- ทุก endpoint ที่คืน secret ครั้งเดียวต้องเรียก `idempotency.MarkSensitive` และมี test แบบ `TestIdempotencyNeverStoresSecrets`
- test ไม่ใช้ production credential: `testdb.New` ปฏิเสธ host ที่ไม่ใช่ loopback ✅

---

<a id="release-gate-checklist"></a>
## 12. Release gate checklist

ทุก release (และทุก Phase ตามกฎข้อ 11) ต้องผ่านทั้งหมด:

| # | Gate | คำสั่ง / หลักฐาน | อยู่ใน CI |
|---|---|---|---|
| G1 | Go build ทุก binary | `make build` (`CGO_ENABLED=0 go build ./cmd/...`) | ✅ (ผ่าน `docker build`) |
| G2 | gofmt | `gofmt -l cmd internal api db` ว่าง | ✅ |
| G3 | go vet | `go vet ./...` | ✅ |
| G4 | golangci-lint (รวม gosec) | `make lint` | ✅ |
| G5 | sqlc generated code ตรง | `sqlc diff` | ✅ |
| G6 | Go tests + race + PostgreSQL จริง | `make test` ไม่มี skip ของ integration test (ต้องตั้ง `TEST_DATABASE_URL`) | ✅ |
| G7 | Migration up/down | `TestMigrationsRoundTrip` + บน staging: `api migrate up`, `api migrate status`, ทดลอง `migrate down` 1 ครั้งบนสำเนา DB | ✅ test / ⏳ staging |
| G8 | OpenAPI ↔ router | `TestOpenAPICoversEveryRoute` | ✅ |
| G9 | govulncheck | `make vuln` ไม่มีช่องโหว่ที่ reachable | ✅ |
| G10 | Web: lint, typecheck, test, build | `make web-check` | ✅ |
| G11 | npm audit | `npm audit --audit-level=high --omit=dev` | ✅ |
| G12 | Docker image build + Trivy scan | `docker build` ✅ / `trivy image` ⏳ | ✅ / ⏳ |
| G13 | Recovery smoke | `scripts/smoke/recovery.sh` PASS | ⏳ manual (ควรเข้า CI แบบ nightly) |
| G14 | E2E (Playwright) critical journeys | ⏳ Phase 2 | ⏳ |
| G15 | ไม่มีโพสต์จริงใน test | ตรวจว่า CI ไม่มี `ALLOW_REAL_PUBLISHING=true` และไม่มี secret ของแพลตฟอร์ม | ⏳ Phase 3 |
| G16 | เอกสารอัปเดต | TASKS.md, PROGRESS.md, CHANGELOG.md, เอกสารที่เกี่ยวข้อง (สถานะ ✅/⏳ ตรงกับโค้ด) | manual |
| G17 | Backup ก่อน deploy production + อนุญาตจากเจ้าของ | ตาม DEPLOYMENT.md (กฎข้อ 17) | manual |

ข้อเสนอปรับปรุง CI (ยังไม่ทำ):

1. รัน Go test ซ้ำด้วย `TZ=Asia/Bangkok` และ `TZ=UTC` เพื่อจับ bug ที่ขึ้นกับ timezone ของเครื่อง
2. กัน `apps/web/node_modules` ออกจาก `./...` (เช่น ใช้ `go test ./cmd/... ./internal/... ./db/... ./api/...` หรือเพิ่ม `go.work`/ไฟล์ `go.mod` ว่างใน `apps/web`) เพราะตอนนี้ `go test ./...` เดินเข้า `apps/web/node_modules/flatted/golang/pkg/flatted`
3. เพิ่ม smoke test ใน container ว่า `time.LoadLocation("Asia/Bangkok")` ทำงาน (image `gcr.io/distroless/static` มี tzdata ตาม README ของ distroless แต่ควรมี test กันการเปลี่ยน base image) หรือฝัง `time/tzdata` เป็นตัวสำรอง
4. ย้าย `scripts/smoke/recovery.sh` เข้า CI แบบ nightly ด้วย service container
5. เพิ่ม coverage report (`go test -coverprofile`) เพื่อดูแนวโน้ม ไม่ตั้งเกณฑ์ตายตัว
