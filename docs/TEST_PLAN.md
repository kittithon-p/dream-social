# TEST_PLAN — แผนการทดสอบ Dream Social

> ในเอกสารนี้ “แบรนด์ A” และ “แบรนด์ B” เป็นชื่อสมมติ Dream Social ใช้ได้กับทุกแบรนด์

> ปรับปรุงล่าสุด 2026-12-22 (Asia/Bangkok) · ผู้รับผิดชอบ: QA Engineer (doc-arch)
> ผลรันล่าสุดดูใน [PROGRESS.md](../PROGRESS.md) และ CI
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
5. [Test ที่มีอยู่](#5-test-ที่มีอยู่)
6. [ประเภท test ตาม §16](#6-ประเภท-test-ตาม-16)
7. [15 สถานการณ์สำคัญ (§16)](#7-15-สถานการณ์สำคัญ-16)
8. [Provider contract tests](#8-provider-contract-tests)
9. [Timezone tests](#timezone-tests)
10. [Concurrency tests](#10-concurrency-tests)
11. [Security และ Tenant isolation tests](#11-security-และ-tenant-isolation-tests)
12. [Release gate checklist](#release-gate-checklist)

---

## 1. กลยุทธ์และ Test pyramid

```mermaid
flowchart TB
    e2e["E2E (Playwright) - few, critical user journeys<br/>scripts/smoke/web-e2e.js, web-open.js (manual)"]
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
5. **Contract test ผูกเอกสารกับโค้ด**: OpenAPI ↔ router, permission catalog ↔ seed migration, capability matrix ↔ กฎของ schema, (MCP tool schema มี test ใน `internal/mcpserver`)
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
| Playwright | E2E บน stack จริง (docker compose + Mailpit + mock provider) | 🟡 สคริปต์รันด้วยมือ |
| MCP Inspector, ChatGPT, Claude | ทดสอบ MCP แบบ manual | 🔑 |
| `scripts/smoke/recovery.sh` | recovery test กับ process จริง (api, worker, scheduler, Postgres, Redis, Mailpit) | ✅ manual, ยังไม่อยู่ใน CI |
| `govulncheck`, `npm audit`, golangci-lint (gosec), `sqlc diff` | gate ใน CI | ✅ |
| k6 หรือ vegeta | load test ของ API และ dispatcher | ⏳ Phase 7 |

---

## 3. Environments

| Environment | ใช้ทำอะไร | ข้อมูล | Social provider | E-mail |
|---|---|---|---|---|
| Local unit/integration | `go test`, `npm test` | ฐานข้อมูลสุ่มต่อ test | mock / stub | `mail.Memory` |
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
## 5. Test ที่มีอยู่

Go มี test function ประมาณ 490 ตัวใน 145 ไฟล์ และ web มี Vitest ใน `apps/web/tests` (32 ไฟล์) จึงไม่แจกแจงรายตัวที่นี่ ให้ค้นจากชื่อ test

| กลุ่ม | ที่อยู่ | พิสูจน์ |
|---|---|---|
| API integration | `internal/server` + `*_test.go` ของแต่ละโมดูล (PostgreSQL จริง + `httptest`) | auth, ทีม/สิทธิ์, โพสต์, อนุมัติ, สื่อ, ตั้งเวลา, webhook, analytics, AI, plans |
| สัญญา | `TestOpenAPICoversEveryRoute`, `TestQA` (เรียกทุก operation ตรวจ response กับ schema), `TestMigrationsRoundTrip`, `TestCatalogMatchesDatabase` | เอกสารกับโค้ดตรงกัน |
| Publishing engine | `internal/publishing` (`TestScenario*`) | retry, lease, reconcile, partial success, pause, expiry |
| Provider adapters | `internal/social/<platform>` กับ stub server + สัญญาร่วม `internal/social/providertest` | ไม่มี network จริง |
| MCP และ OAuth | `internal/mcpserver`, `internal/oauthserver` | scope, confirmation token, token rotation |
| Unit | security, safehttp, rbac, config, scheduling, media, branding ฯลฯ | |
| Web | `apps/web/tests` | API client, schema, i18n (key และ placeholder ครบ), สิทธิ์, เวลา, composer |
| Smoke / ops | `scripts/smoke/recovery.sh`, `scripts/smoke/web-e2e.js`, `scripts/smoke/web-open.js` (Playwright), `scripts/smoke/mcp.mjs`, `scripts/ops/restore-drill.sh`, `scripts/perf` | รันด้วยมือ ยังไม่อยู่ใน CI |

---

## 6. ประเภท test ตาม §16

Unit, Integration, API contract, Provider mock, Queue recovery, Concurrency, Security, Timezone, Permission และ Tenant isolation มี test อัตโนมัติแล้ว ส่วน End-to-End มีสคริปต์ Playwright แบบรันด้วยมือ (⏳ ยังไม่อยู่ใน CI) และยังไม่เคยทดสอบกับบัญชีแพลตฟอร์ม, ผู้ให้บริการ AI, CMS หรือ MCP client จริง (🔑)

---

## 7. 15 สถานการณ์สำคัญ (§16)

| # | สถานการณ์ | Test |
|---|---|---|
| 1 | Worker restart ระหว่างเผยแพร่ | `TestScenario01WorkerCrashMidPublish` |
| 2 | Redis restart / หาย | `TestScenario02RedisLossRecovery`, `TestRelaySurvivesRedisOutage` |
| 3 | Token หมดอายุ | `TestScenario03TokenExpiredRefresh` |
| 4 | Provider timeout | `TestScenario04ProviderTimeoutUnknownReconcile` |
| 5 | Rate limit | `TestScenario05RateLimitRetryAfter` |
| 6 | โพสต์ซ้ำ | `TestScenario06DuplicateDispatch` |
| 7 | แก้หลังอนุมัติ | `TestApprovalReapprovalAfterEdit` |
| 8 | ยกเลิกก่อนถึงเวลา | `TestScenario08CancelBeforeTime` |
| 9 | สำเร็จบางแพลตฟอร์ม | `TestScenario09PartialSuccess` |
| 10 | ข้ามแบรนด์ | `TestScenario10CrossBrand`, `TestTenantIsolation` |
| 11 | หมดเขตระหว่างรอคิว | `TestScenario11ContentExpiredWhileQueued` |
| 12 | Webhook ซ้ำ | `TestWebhookIntakeAndReplay`, `TestWebhookSignatureAndReplay` |
| 13 | Scheduler หลายตัว | `TestScenario13ConcurrentDispatchers`, `TestAdvisoryLockGivesMutualExclusion` |
| 14 | AI agent ใช้สิทธิ์เกิน | `TestAIAgentCannotApprove`, `TestToolScopeAndRoleAreRechecked` |
| 15 | กลับมาหลัง downtime | `TestScenario15DowntimeCatchUp` |

ห้ามใช้บัญชีโซเชียลจริงในทุกข้อ

---

## 8. Provider contract tests

mock และ adapter จริงใช้สัญญาร่วมใน `internal/social/providertest` กับ stub server: capability ตรงกับ `capabilities.yaml`, การจำแนก error (retryable, rate limited, auth expired, permanent, unknown), reconcile และ token ไม่รั่วใน error เมื่อ `ALLOW_REAL_PUBLISHING=false` หรือบัญชีเป็น `validate_only` ต้องไม่มี request เผยแพร่ออกไป (`TestRealPublishingDisabledGuard`)

---

<a id="timezone-tests"></a>
## 9. Timezone tests

ตารางด้านล่างคือกรณีออกแบบ บางข้อมี test แล้วใน `internal/scheduling` (`TestResolveLocal`, `TestSlotTimes`) และ `apps/web/tests/datetime.test.ts`; ปัจจุบัน ✅: `TestLoginSessionLogout` ยืนยันว่า JSON เป็น UTC (`Z`) แม้เครื่องรัน test อยู่ Asia/Bangkok (เครื่องพัฒนาตั้ง `/etc/localtime` เป็น Asia/Bangkok และ pgx scan `timestamptz` เป็น UTC ตาม `internal/platform/db/db.go:34-36`); web `datetime.test.ts` ยืนยันการแสดงผล UTC → Asia/Bangkok และวันที่ข้ามขอบวัน

กรณีอ้างอิง:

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

ทุก Go test รันด้วย `-race` และมี test เฉพาะสำหรับ idempotency พร้อมกัน, outbox relay หลายตัว, advisory lock, การจองเวลาว่าง (`TestConcurrentReservationGetsDistinctSlots`), การ dispatch หลายตัว และการ refresh token พร้อมกัน (`TestConcurrentRefresh`)

---

## 11. Security และ Tenant isolation tests

รายการเต็ม (S1-S30) พร้อมสถานะอยู่ใน [SECURITY.md หัวข้อ 20](SECURITY.md#20-security-test-list) สรุปกฎ:

- ทุก endpoint ใหม่ที่เป็นข้อมูลของ tenant ต้องมี test อย่างน้อย 3 แบบ: (1) ผู้ใช้ workspace อื่น → 404, (2) สมาชิกที่ถูกจำกัดแบรนด์อื่น → 404, (3) role ที่ไม่มีสิทธิ์ → 403 `forbidden`
- ทุกตารางใหม่ที่อ้างอิงแบรนด์ต้องมี test ระดับ SQL ว่า composite FK ปฏิเสธแถวข้ามแบรนด์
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
| G14 | E2E (Playwright) critical journeys และทุกหน้าเปิดมาพร้อมข้อมูล | `scripts/smoke/web-e2e.js`, `scripts/smoke/web-open.js` | ⏳ manual |
| G15 | ไม่มีโพสต์จริงใน test | ตรวจว่า CI ไม่มี `ALLOW_REAL_PUBLISHING=true` และไม่มี secret ของแพลตฟอร์ม | manual |
| G16 | เอกสารอัปเดต | TASKS.md, PROGRESS.md, CHANGELOG.md, เอกสารที่เกี่ยวข้อง (สถานะ ✅/⏳ ตรงกับโค้ด) | manual |
| G17 | Backup ก่อน deploy production + อนุญาตจากเจ้าของ | ตาม DEPLOYMENT.md (กฎข้อ 17) | manual |

ข้อเสนอปรับปรุง CI (ยังไม่ทำ):

1. รัน Go test ซ้ำด้วย `TZ=Asia/Bangkok` และ `TZ=UTC` เพื่อจับ bug ที่ขึ้นกับ timezone ของเครื่อง
2. กัน `apps/web/node_modules` ออกจาก `./...` (เช่น ใช้ `go test ./cmd/... ./internal/... ./db/... ./api/...` หรือเพิ่ม `go.work`/ไฟล์ `go.mod` ว่างใน `apps/web`) เพราะตอนนี้ `go test ./...` เดินเข้า `apps/web/node_modules/flatted/golang/pkg/flatted`
3. เพิ่ม smoke test ใน container ว่า `time.LoadLocation("Asia/Bangkok")` ทำงาน (image `gcr.io/distroless/static` มี tzdata ตาม README ของ distroless แต่ควรมี test กันการเปลี่ยน base image) หรือฝัง `time/tzdata` เป็นตัวสำรอง
4. ย้าย `scripts/smoke/recovery.sh` เข้า CI แบบ nightly ด้วย service container
5. เพิ่ม coverage report (`go test -coverprofile`) เพื่อดูแนวโน้ม ไม่ตั้งเกณฑ์ตายตัว
