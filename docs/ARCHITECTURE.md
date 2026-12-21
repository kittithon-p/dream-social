# ARCHITECTURE — สถาปัตยกรรมระบบ Dream Social

> ปรับปรุงล่าสุด 2026-12-21 (Asia/Bangkok) · ผู้รับผิดชอบเอกสาร: Software Architect (doc-arch)
> แหล่งความจริงของ Requirement: [MASTER_PROMPT.md](requirements/MASTER_PROMPT.md) · ข้อเท็จจริงของ API ภายนอก: [SOCIAL_API_MATRIX.md](SOCIAL_API_MATRIX.md) และ `docs/research/*`
> เอกสารที่เกี่ยวข้อง: [DATABASE_SCHEMA.md](DATABASE_SCHEMA.md) · [MCP_SPECIFICATION.md](MCP_SPECIFICATION.md) · [SECURITY.md](SECURITY.md) · [TEST_PLAN.md](TEST_PLAN.md) · [API_SPECIFICATION.md](API_SPECIFICATION.md) · [DEPLOYMENT.md](DEPLOYMENT.md)

## สัญลักษณ์สถานะ

| สัญลักษณ์ | ความหมาย |
|---|---|
| ✅ Implemented (Phase 1) | มีโค้ดจริงใน repo และมี test ที่ผ่าน |
| 🧪 Mock/Simulated | ทำงานกับตัวจำลองเท่านั้น (เช่น Mock Social Provider) ไม่ใช่ระบบจริง |
| ⏳ Planned (Phase N) | ออกแบบแล้วแต่ยังไม่มีโค้ด ตัวเลขคือ Phase ตาม [ROADMAP.md](ROADMAP.md) |
| 🔑 Waiting for credentials/approval | ต้องรอ credential, App Review หรือการอนุมัติจากเจ้าของ/แพลตฟอร์ม |

ทุกส่วนที่เป็น ⏳ ในเอกสารนี้คือ **แบบที่ออกแบบไว้** ไม่ใช่ความสามารถที่ใช้งานได้แล้ว

## สารบัญ

1. [ภาพรวมและเหตุผล](#1-ภาพรวมและเหตุผล)
2. [System Context (C4 Level 1)](#2-system-context-c4-level-1)
3. [Containers (C4 Level 2)](#3-containers-c4-level-2)
4. [โครงสร้าง Repository และ Module map](#4-โครงสร้าง-repository-และ-module-map)
5. [Request lifecycle และลำดับ Middleware](#5-request-lifecycle-และลำดับ-middleware)
6. [Login + 2FA](#6-login--2fa)
7. [Transactional Outbox, Worker และการกู้คืนคิว](#7-transactional-outbox-worker-และการกู้คืนคิว)
8. [Publishing Pipeline (⏳ Phase 2/3)](#8-publishing-pipeline--phase-23)
9. [Provider Adapter และ Mock Provider](#9-provider-adapter-และ-mock-provider)
10. [Capability Matrix](#10-capability-matrix)
11. [Media Pipeline](#11-media-pipeline)
12. [Scheduling Engine](#12-scheduling-engine)
13. [AI Provider, ต้นทุน และ Fact Guardrails](#13-ai-provider-ต้นทุน-และ-fact-guardrails)
14. [CMS Integration และ Webhook](#14-cms-integration-และ-webhook)
15. [Automation Engine](#15-automation-engine)
16. [MCP Server](#16-mcp-server)
17. [Observability](#17-observability)
18. [เส้นทางการขยายระบบ](#18-เส้นทางการขยายระบบ)
19. [Architecture Decision Records](#architecture-decision-records)

---

## 1. ภาพรวมและเหตุผล

Dream Social เป็น **Modular Monolith** เขียนด้วย Go หนึ่ง module (`github.com/kittithon-p/dream-social`) ที่ build ออกมาเป็นหลาย binary จาก `cmd/` แต่ใช้ package ใน `internal/` ร่วมกัน ฝั่งหน้าเว็บเป็น Next.js แยกอยู่ที่ `apps/web` ทุก process อ่าน config ชุดเดียวกันจาก environment (`internal/config`) และใช้ PostgreSQL เป็นแหล่งข้อมูลหลัก ส่วน Redis ใช้เป็นแค่ transport ของคิว (Asynq) และ rate limiter

เหตุผลที่เลือกแบบนี้ (ดู [ADR-002](#adr-002-modular-monolith-แยก-process-ตามบทบาท)):

- เจ้าของเป็น Solo Developer มี VPS เครื่องเดียว การมีโค้ดชุดเดียว deploy ครั้งเดียว และ transaction ข้าม module ได้ ทำให้ดูแลง่ายและถูกกว่า microservices มาก (MASTER_PROMPT §5, กฎข้อ 13-14)
- แยก **process** ตามบทบาท (api / worker / scheduler / mcp-server) ตั้งแต่ต้น เพื่อให้งานเบื้องหลังที่ช้า (อัปโหลดวิดีโอ, เรียก API โซเชียล, FFmpeg) ไม่กระทบเวลาตอบสนองของ API และ scale แยกกันได้
- ขอบเขตของ module ถูกออกแบบให้แยกเป็น service ได้ในอนาคต (หัวข้อ 18) โดยสื่อสารผ่าน outbox event ซึ่งเป็นรูปแบบเดียวกับที่จะใช้กับ message broker

### Process ที่รันจริง

| Process | Binary / Image | หน้าที่ | Port (ภายใน) | สถานะ |
|---|---|---|---|---|
| `api` | `cmd/api` (`/app/api serve`) | REST API `/api/v1`, OpenAPI, health, metrics และคำสั่ง `migrate`, `bootstrap`, `healthcheck` | 8080 | ✅ |
| `worker` | `cmd/worker` | รับงานจาก Asynq แล้วประมวลผล outbox event (ตอนนี้มี topic `email.send`) | 8081 (health/metrics) | ✅ |
| `scheduler` | `cmd/scheduler` | relay outbox → Asynq ทุก 2 วินาที, re-queue งานที่หายจาก Redis ทุก 5 นาที, retention ทุก 1 ชั่วโมง ทุกงานถือ advisory lock | 8082 (health/metrics) | ✅ |
| `mcp-server` | `cmd/mcp-server` | MCP Streamable HTTP สำหรับ ChatGPT/Claude ตอนนี้เป็น stub ที่พิมพ์ข้อความแล้ว exit code 2 | 8083 (วางแผน) | ⏳ Phase 4 |
| `migrate` | `cmd/api migrate up` | one-shot ใน docker compose ก่อนเริ่ม api/worker/scheduler | - | ✅ |
| `web` | `apps/web` (Next.js 16 App Router) | Dashboard ภาษาไทย/อังกฤษ เรียก API ผ่าน origin เดียวกัน | 3000 | กำลังพัฒนาโดยทีม web |
| `postgres` | `postgres:18-alpine` | แหล่งข้อมูลหลัก (source of truth) | 5432 | ✅ |
| `redis` | `redis:8-alpine` (AOF, `noeviction`) | Asynq transport + rate limit counter | 6379 | ✅ |
| `caddy` | `caddy:2-alpine` | TLS, reverse proxy `/api/*` → api, ที่เหลือ → web, ปิด `/metrics` `/readyz` จากภายนอก | 80/443 | ✅ (config ใน `infrastructure/deployment/Caddyfile`) |
| `media-worker` | image แยกที่มี FFmpeg | transcode/thumbnail (image หลักเป็น distroless static ไม่มี FFmpeg) | - | ⏳ Phase 2 |

---

## 2. System Context (C4 Level 1)

แผนภาพแสดงผู้ใช้และระบบภายนอกทั้งหมดที่ Dream Social ต้องคุยด้วย เส้นประคือส่วนที่ยังเป็น ⏳ หรือ 🔑

```mermaid
flowchart LR
    owner["Owner / Admin / Editor / Reviewer<br/>(browser)"]
    aiClient["ChatGPT / Claude / MCP clients"]
    cf["Cloudflare (DNS, proxy, WAF)"]
    ds(["Dream Social<br/>social.sunnybooks.com"])
    google["Google OIDC (sign-in)"]
    smtp["SMTP relay / Amazon SES"]
    social["Social platform APIs<br/>Meta, X, TikTok, YouTube, LinkedIn,<br/>Pinterest, LINE OA, GBP, Bluesky, Mastodon"]
    cms["Ghost Admin API / WordPress REST /<br/>RSS / Google Sheets"]
    s3["AWS S3 / Cloudflare R2<br/>bucket dream-social-media"]
    llm["AI providers<br/>OpenAI, Claude, Gemini,<br/>OpenAI-compatible, local LLM"]

    owner -->|HTTPS| cf --> ds
    aiClient -.->|MCP Streamable HTTP + OAuth 2.1| cf
    ds -->|OIDC + PKCE| google
    ds -->|transactional e-mail| smtp
    ds -.->|official APIs only| social
    cms -.->|webhooks| cf
    ds -.->|Admin/REST API| cms
    ds -.->|presigned URLs| s3
    social -.->|fetch media by URL| s3
    ds -.->|completions| llm
```

| ระบบภายนอก | การเชื่อมต่อ | สถานะ |
|---|---|---|
| Browser ผู้ใช้ | HTTPS ผ่าน Cloudflare → Caddy, cookie session + CSRF | ✅ |
| Google OIDC | Authorization Code + PKCE + nonce (`internal/auth/google.go`) | ✅ (ต้องตั้ง `GOOGLE_CLIENT_ID/SECRET` 🔑) |
| SMTP / SES | ส่ง e-mail ผ่าน outbox → worker (`internal/platform/mail`) | ✅ (dev ใช้ Mailpit, production ต้องมี SMTP credential 🔑) |
| Social platform APIs | Provider adapter ต่อแพลตฟอร์ม เรียกจาก worker เท่านั้น | ⏳ Phase 2 (mock 🧪) / Phase 3 (จริง 🔑 App Review/credits) |
| Ghost / WordPress / RSS / Sheets | webhook เข้า + polling + Admin API | ⏳ Phase 4 |
| S3 / R2 | presigned PUT/GET, worker ประมวลผลไฟล์ | ⏳ Phase 2 (🔑 ต้องมี IAM key ของ bucket) |
| AI providers | AI Provider interface + budget | ⏳ Phase 5 (🔑 API key) |
| ChatGPT / Claude | MCP server + OAuth 2.1 Authorization Server ในตัว | ⏳ Phase 4 |

---

## 3. Containers (C4 Level 2)

```mermaid
flowchart TB
    subgraph edge["Edge"]
        cf["Cloudflare"]
        caddy["Caddy 2<br/>TLS + reverse proxy"]
    end
    subgraph app["Docker Compose on one VPS"]
        web["web<br/>Next.js 16"]
        api["api<br/>Go chi REST /api/v1<br/>+ OAuth AS (planned)"]
        mcp["mcp-server<br/>Go MCP Streamable HTTP<br/>(planned Phase 4)"]
        worker["worker<br/>Asynq consumer"]
        mworker["media-worker<br/>FFmpeg (planned)"]
        sched["scheduler<br/>outbox relay, periodic jobs"]
        pg[("PostgreSQL 18<br/>source of truth")]
        redis[("Redis 8<br/>Asynq transport + rate limits")]
    end
    ext["Social APIs / CMS / AI / SMTP / S3"]

    cf --> caddy
    caddy -->|"/"| web
    caddy -->|"/api/*"| api
    caddy -.->|"/mcp, /.well-known/oauth-*"| mcp
    web -->|"server-side fetch API_ORIGIN"| api
    api --> pg
    api -->|rate limit| redis
    mcp -.-> pg
    sched -->|"SELECT ... FOR UPDATE SKIP LOCKED"| pg
    sched -->|enqueue task id| redis
    worker -->|dequeue| redis
    worker --> pg
    worker -->|SMTP now, APIs later| ext
    mworker -.-> redis
    mworker -.-> ext
```

กติกาสำคัญที่แผนภาพนี้บังคับ:

1. **API ไม่เรียก Redis queue ตรง** handler เขียน `outbox_events` ใน transaction เดียวกับข้อมูลธุรกิจ แล้ว scheduler เป็นผู้ส่งต่อ (กฎข้อ 5 ใน [AGENTS.md](../AGENTS.md)) ✅
2. **มีแค่ worker ที่คุยกับ API ภายนอก** (SMTP ตอนนี้, social/AI/S3 ภายหลัง) เพื่อให้ timeout/retry/rate limit อยู่ที่เดียว และ API process ไม่ต้องถือ token ของแพลตฟอร์ม ✅ (SMTP) / ⏳
3. **PostgreSQL คือความจริง** Redis หายทั้งก้อนได้โดยไม่เสียงาน (หัวข้อ 7) ✅
4. `mcp-server` เป็น binary แยกแต่เรียก application service ชุดเดียวกับ REST (หัวข้อ 16) ⏳

---

## 4. โครงสร้าง Repository และ Module map

### 4.1 Layout ที่ใช้จริงเทียบกับ MASTER_PROMPT §5

MASTER_PROMPT เสนอ `/apps/api`, `/apps/worker`, `/apps/scheduler`, `/apps/mcp-server` และ `/packages/*` แต่อนุญาตให้ "ปรับโครงสร้างได้ตามหลักการพัฒนาของแต่ละภาษา" ทีมจึงใช้ Go idiom คือ **module เดียว หลาย binary ใน `cmd/`** ร่วมกันใช้ `internal/` (เหตุผลใน [ADR-001](#adr-001-repository-layout-แบบ-go-idiomatic-แทน-appsapi-appsworker))

| MASTER_PROMPT §5 | ที่อยู่จริง | หมายเหตุ |
|---|---|---|
| `/apps/web` | `apps/web` | Next.js 16 App Router |
| `/apps/api`, `/apps/worker`, `/apps/scheduler`, `/apps/mcp-server` | `cmd/api`, `cmd/worker`, `cmd/scheduler`, `cmd/mcp-server` | image เดียว 4 entrypoint (`Dockerfile`) |
| `/packages/ui`, `/packages/sdk`, `/packages/types` | ยังไม่สร้าง | เลื่อนจนกว่าจะมี consumer ตัวที่สอง; types จะ generate จาก `api/openapi.yaml` ⏳ |
| `/packages/config` | `internal/config` | config อ่านจาก env ตรวจครบตอน start |
| `/internal/<domain>` | `internal/<domain>` | ดูตารางด้านล่าง |
| `/infrastructure/*` | `infrastructure/deployment/Caddyfile`, `docker-compose*.yml`, `Dockerfile` | `infrastructure/monitoring` ยังว่าง ⏳ Phase 7 |
| `/docs/*` | `docs/*.md` + `docs/research/*` | ตาม §18 |

### 4.2 Module map

| Package | หน้าที่ | สถานะ |
|---|---|---|
| `internal/app` | bootstrap ร่วมของทุก binary: config, logger, pgx pool, Redis, keyring, mailer, graceful HTTP server | ✅ |
| `internal/config` | อ่านและตรวจ env (`APP_ENV`, keyring, cookie, production guard) | ✅ |
| `internal/auth` | login, MFA, session + CSRF, password reset, Google OIDC, invitation accept, `/me`, API key authentication | ✅ |
| `internal/workspace` | workspace, brand, website, member, invitation, custom role, API key management, activity log และ middleware `Resolve`/`Require`/`RequireSession` | ✅ |
| `internal/rbac` | permission catalog (30 keys), system roles (9), `Access` model, `Covers`/`Intersect`/`CanAccessBrand` | ✅ |
| `internal/identity` | `Principal` (user/API key) และ `Access` ใน request context | ✅ |
| `internal/audit` | `audit.Record` เขียน `audit_logs` ใน transaction เดียวกับการเปลี่ยนแปลง พร้อม redact metadata | ✅ |
| `internal/outbox` | `Enqueue`, `EnqueueEmail` (เข้ารหัส), `Relay`, `Processor` | ✅ |
| `internal/jobs` | map topic → handler ของ worker, `RetryDelay` (exponential + full jitter) | ✅ |
| `internal/scheduler` | periodic jobs + `RunLocked` (advisory lock) + retention | ✅ |
| `internal/server` | ประกอบ router chi, ลำดับ middleware, เสิร์ฟ OpenAPI | ✅ |
| `internal/store` | โค้ดที่ sqlc generate จาก `db/queries` (ห้ามแก้มือ) | ✅ |
| `internal/platform/db` | pgx pool (session UTC, scan timestamptz เป็น UTC), goose migrations, `InTx` | ✅ |
| `internal/platform/httpx` | JSON envelope, typed error, strict JSON decode, request id, client IP, access log, security headers | ✅ |
| `internal/platform/security` | argon2id, AES-256-GCM keyring, TOTP, random token, SHA-256 token hash | ✅ |
| `internal/platform/idempotency` | middleware `Idempotency-Key` (Postgres) + `MarkSensitive` | ✅ |
| `internal/platform/ratelimit` | fixed window บน Redis (และ memory สำหรับ test) | ✅ |
| `internal/platform/{mail,metrics,health,logging}` | SMTP/Memory sender, Prometheus, `/healthz` `/readyz`, slog + redaction | ✅ |
| `internal/social` | capability matrix (`capabilities.yaml`, `Load`, `Validate`) ✅; provider registry, adapter interface, mock provider, social accounts + credentials ⏳ | ✅ บางส่วน / ⏳ Phase 2 (mock 🧪) / Phase 3 |
| `internal/publishing` | post/version/target state machine, publishing jobs/attempts, reconcile, lock ต่อบัญชี | ⏳ Phase 2 |
| `internal/scheduling` | posting rules/slots, next available slot, blackout, timezone math | ⏳ Phase 2 |
| `internal/media` | media assets/folders, presigned upload, validation, FFmpeg jobs | ⏳ Phase 2 |
| `internal/approval` | approval requests/history ผูกกับ post version, re-approval policy | ⏳ Phase 2 |
| `internal/notification` | in-app + e-mail notifications | ⏳ Phase 2 |
| `internal/integrations` (cms) | Ghost/WordPress/RSS/Sheets, webhook verification, articles | ⏳ Phase 4 |
| `internal/mcp` + `internal/oauth` | MCP tools, OAuth 2.1 Authorization Server | ⏳ Phase 4 |
| `internal/ai` | AI provider interface, usage/cost, budget, guardrails | ⏳ Phase 5 |
| `internal/automation` | trigger/condition/action engine, TCAS planner | ⏳ Phase 5 |
| `internal/analytics` | snapshot collection, aggregates, export | ⏳ Phase 6 |

### 4.3 กฎการพึ่งพา (dependency rules)

```mermaid
flowchart TB
    cmd["cmd/* (composition root)"]
    server["internal/server"]
    domain["domain modules<br/>auth, workspace, (social, publishing, media, ...)"]
    shared["shared kernel<br/>identity, rbac, audit, outbox"]
    store["internal/store (sqlc)"]
    platform["internal/platform/*"]
    cmd --> server --> domain
    cmd --> domain
    domain --> shared
    domain --> store
    domain --> platform
    shared --> store
    shared --> platform
```

1. `internal/platform/*` ห้าม import domain module ใด ๆ (ยกเว้น `idempotency` ที่ใช้ `identity` เพื่อหา scope) ✅ ตรวจได้ด้วย `go list` ปัจจุบันเป็นจริง
2. `internal/rbac`, `internal/config`, `internal/store` ไม่พึ่ง package อื่นของโปรเจกต์ ✅
3. Domain module ห้ามอ่านหรือเขียนตารางของ module อื่นด้วย query ของตัวเอง ให้เรียกผ่าน **interface ที่ module เจ้าของ export** (เช่น publishing ต้องถาม `social.AccountReader` ไม่ใช่ `SELECT FROM social_accounts` เอง) ⏳ บังคับตั้งแต่ Phase 2 เมื่อมี module ที่สาม
4. การสื่อสารแบบ async ระหว่าง module ใช้ outbox topic เท่านั้น (`publishing.target.due`, `media.process`, `cms.article.changed`, ...) ⏳
5. ทุก query ของข้อมูลระดับ tenant มี `workspace_id` ใน `WHERE` เสมอ และข้อมูลแบรนด์ต้องผ่าน `Access.CanAccessBrand` (AGENTS.md กฎข้อ 3) ✅
6. ข้อยกเว้นที่มีอยู่ตอนนี้ (บันทึกไว้เพื่อแก้): `internal/workspace` import helper ของ `internal/auth` (`NewAPIKeyToken`, `NormalizeEmail`, `ValidTimezone`, `InvitationTTL`) และ `auth` import `workspace/slug` ควรย้าย helper กลุ่มนี้ไป `internal/platform/validate` หรือ `internal/identity` ก่อนเพิ่ม module ใหม่ ⏳

สถานะการ import จริง (จาก `go list`, 2026-12-21):

| Package | import ภายในโปรเจกต์ |
|---|---|
| `internal/auth` | audit, config, identity, outbox, platform/{db,httpx,idempotency,mail,ratelimit,security}, rbac, store, workspace/slug |
| `internal/workspace` | audit, **auth**, identity, outbox, platform/{db,httpx,idempotency,mail,security}, rbac, store, workspace/slug |
| `internal/outbox` | platform/{mail,security}, store |
| `internal/scheduler` | store |
| `internal/server` | api, auth, config, platform/{health,httpx,idempotency,metrics,ratelimit,security}, workspace |
| `internal/rbac`, `internal/config`, `internal/store`, `internal/platform/{httpx,security,logging,mail,metrics,ratelimit}` | ไม่มี |

---

## 5. Request lifecycle และลำดับ Middleware

ลำดับนี้ตรงกับ `internal/server/server.go:44-73` และ `internal/workspace/routes.go` ✅

```mermaid
flowchart LR
    req(["HTTP request"]) --> rc["RequestContext<br/>request id, client IP via TRUSTED_PROXIES, logger"]
    rc --> rec["Recoverer<br/>panic to 500 internal_error"]
    rec --> al["AccessLog<br/>no query string"]
    al --> met["Metrics<br/>chi route pattern labels"]
    met --> sh["SecurityHeaders<br/>nosniff, DENY, CSP none, no-store, HSTS in prod"]
    sh --> to["Timeout 30s"]
    to --> authn["Authenticate<br/>Bearer API key or session cookie,<br/>Origin + CSRF for unsafe methods"]
    authn --> idem["Idempotency<br/>Idempotency-Key on POST/PATCH/PUT/DELETE"]
    idem --> ru["RequireUser<br/>401 unauthenticated / mfa_required"]
    ru --> wr["workspace.Resolve<br/>membership or API key access, 404 if not visible"]
    wr --> perm["Require(perm)<br/>403 forbidden + required_permission"]
    perm --> h["Handler<br/>validate, tx { change + audit + outbox }"]
```

| ขั้น | ไฟล์ | สิ่งที่รับประกัน |
|---|---|---|
| `RequestContext` | `internal/platform/httpx/middleware.go:21` | `X-Request-ID` (รับจาก client เฉพาะรูปแบบปลอดภัย ไม่งั้นสร้าง UUIDv7), IP จริงผ่าน proxy ที่ trust เท่านั้น |
| `Recoverer` | `httpx/middleware.go:136` | panic ไม่หลุดรายละเอียดภายใน |
| `AccessLog` | `httpx/middleware.go:118` | log หนึ่งบรรทัดต่อ request ไม่ log query string (อาจมี token) |
| `Metrics` | `internal/platform/metrics/metrics.go:60` | `ds_http_requests_total`, `ds_http_request_duration_seconds` label ด้วย route pattern |
| `SecurityHeaders` | `httpx/middleware.go:152` | header ป้องกัน sniffing/framing/caching, HSTS เมื่อ `APP_ENV=production` |
| `Timeout` | chi `middleware.Timeout(30s)` | request ที่ค้างถูกตัด |
| `Authenticate` | `internal/auth/service.go:140` | API key (`Authorization: Bearer dsk_...`) หรือ cookie `ds_session`; unsafe method ต้องมี `Origin` ที่ตรง `APP_URL` (ถ้าส่งมา) และ `X-CSRF-Token` = HMAC(session token) |
| `Idempotency` | `internal/platform/idempotency/idempotency.go:67` | replay ด้วย key+body เดิมได้ผลเดิม, body ต่าง → 422, ระหว่างทำ → 409, 5xx/429 ไม่ cache, response ที่มี secret ไม่ถูกเก็บ (replay → 409 `idempotency_secret_not_replayable`) |
| `RequireUser` | `auth/service.go:215` | ไม่มี principal → 401; session ที่รอ MFA → 401 `mfa_required` |
| `workspace.Resolve` | `internal/workspace/middleware.go:38` | คำนวณ `rbac.Access` จาก role + brand restriction; API key = scopes ∩ สิทธิ์สดของผู้สร้าง; super admin ไม่มีสิทธิ์อัตโนมัติ |
| `Require(perm)` | `workspace/middleware.go:105` | ขาดสิทธิ์ → 403 `forbidden` พร้อม `details.required_permission` |
| `RequireSession` | `workspace/middleware.go:119`, `auth.RequireSessionUser` | endpoint ทีม/role/API key/ความปลอดภัยบัญชีห้ามใช้ API key |

Handler ทุกตัวที่เปลี่ยนข้อมูลทำงานใน `db.InTx` แล้วเรียก `audit.Record` (และ `outbox.Enqueue` ถ้ามีงานเบื้องหลัง) ใน transaction เดียวกัน จึงไม่มีกรณีที่ข้อมูลเปลี่ยนแต่ไม่มี audit หรือ event ✅

---

## 6. Login + 2FA

```mermaid
sequenceDiagram
    autonumber
    actor U as User (browser)
    participant W as web (Next.js)
    participant A as api /api/v1/auth
    participant RL as Redis rate limiter
    participant DB as PostgreSQL
    participant OB as outbox_events
    U->>W: e-mail + password
    W->>A: POST /auth/login
    A->>RL: login_ip (30/15m), login_email (10/15m)
    A->>DB: GetUserByEmail
    alt unknown user or wrong password
        A->>A: BurnPasswordCheck (same argon2id cost)
        A->>DB: audit auth.login_failed (best effort)
        A-->>W: 401 invalid_credentials (same error for both)
    else password ok, TOTP enabled
        A->>DB: tx: INSERT sessions(mfa_pending=true, expires 10m) + audit auth.mfa_challenge
        A-->>W: 200 {mfa_required:true} + ds_session/ds_csrf cookies
        U->>W: 6-digit TOTP or recovery code
        W->>A: POST /auth/mfa/verify (X-CSRF-Token)
        A->>RL: mfa (5/10m per session) - over limit revokes the pending session
        A->>DB: decrypt totp_secret_enc (AAD user:{id}:totp), verify +-1 step
        A->>DB: AdvanceTOTPStep (only if step > totp_last_step) = replay guard
        A->>DB: tx: CompleteSessionMFA (new token hash, expires 30d) + touch last_login + audit auth.login
        A-->>W: 200 {user} + rotated cookies
    else password ok, no 2FA
        A->>DB: tx: INSERT sessions + touch last_login + audit auth.login
        A-->>W: 200 {mfa_required:false, user}
    end
    Note over A,DB: Every later request: SHA-256(cookie) lookup, idle 7d / absolute 30d, touch every 5 min
    Note over A,OB: Security events (password change, 2FA on/off, reset) enqueue an encrypted e-mail in the same tx
```

จุดสำคัญ (✅ ทั้งหมด มี test ใน `internal/server/api_test.go`):

- token ของ session เป็นค่าสุ่ม 32 bytes เก็บใน DB เป็น SHA-256 เท่านั้น ([ADR-004](#adr-004-opaque-session-token-แทน-jwt))
- หลังผ่าน MFA ระบบ **หมุน token ใหม่** (`CompleteSessionMFA`) เพื่อกัน session fixation
- recovery code 10 ชุด hash ด้วย argon2id ใช้ได้ครั้งเดียว (`MarkRecoveryCodeUsed` เช็ค `used_at IS NULL`)
- Google sign-in ใช้ flow เดียวกันหลังได้ identity: ถ้ามี TOTP จะสร้าง session แบบ `mfa_pending` แล้ว redirect ไป `/login/mfa`

---

## 7. Transactional Outbox, Worker และการกู้คืนคิว

### 7.1 Flow ปกติ ✅

```mermaid
sequenceDiagram
    autonumber
    participant H as api handler
    participant DB as PostgreSQL
    participant S as scheduler (outbox_relay, every 2s)
    participant R as Redis (Asynq)
    participant WK as worker (Processor)
    participant X as External (SMTP now, social APIs later)
    H->>DB: BEGIN, business change, INSERT outbox_events(status=pending), INSERT audit_logs, COMMIT
    S->>DB: pg_try_advisory_lock(outbox_relay)
    S->>DB: SELECT ... WHERE status=pending AND available_at not after now() FOR UPDATE SKIP LOCKED LIMIT 100
    S->>R: Enqueue(task outbox:event {event_id}, TaskID = event id, queue by topic)
    alt enqueue ok or TaskIDConflict
        S->>DB: status=dispatched, dispatched_at=now(), attempts+1
    else Redis down
        S->>DB: attempts+1, available_at = now + 2^attempts s (dead after 20)
    end
    R->>WK: deliver task (at-least-once)
    WK->>DB: GetOutboxEvent(id)
    alt status processed or dead
        WK-->>R: ack (skip duplicate)
    else pending/dispatched
        WK->>X: topic handler (e.g. decrypt + send e-mail)
        alt success
            WK->>DB: status=processed
        else failure, retries left
            WK->>DB: last_error
            WK-->>R: error, Asynq retry after RetryDelay (10s..1h, full jitter)
        else failure, last retry
            WK->>DB: status=dead (dead-letter view)
        end
    end
```

### 7.2 การกู้คืน ✅

```mermaid
sequenceDiagram
    autonumber
    participant S as scheduler (outbox_requeue_stale, every 5m)
    participant DB as PostgreSQL
    participant R as Redis (empty after restart/FLUSHALL)
    participant WK as worker
    Note over R: Redis restarted and lost queued tasks, or worker was SIGKILLed
    S->>DB: UPDATE outbox_events SET status=pending WHERE status=dispatched AND dispatched_at older than 30m
    S->>R: outbox_relay re-enqueues with the SAME TaskID (event id)
    R->>WK: deliver
    WK->>DB: check status, run handler once, mark processed
    Note over WK,DB: A duplicate delivery finds status=processed and is skipped
```

หลักฐาน:

| สถานการณ์ | หลักฐาน | สถานะ |
|---|---|---|
| Redis ล่มระหว่าง relay → event ค้าง pending แล้วส่งได้เมื่อกลับมา | `TestRelaySurvivesRedisOutage` | ✅ |
| Redis สูญเสีย task → re-queue ด้วย event id เดิม และ handler ทำงานครั้งเดียว | `TestRequeueLostTasksAndIdempotentProcessing` | ✅ |
| relay หลายตัวพร้อมกันไม่ dispatch ซ้ำ | `TestConcurrentRelaysDoNotDoubleDispatch` | ✅ |
| scheduler หลาย instance ทำงานพร้อมกัน งานรันครั้งเดียว | `TestAdvisoryLockGivesMutualExclusion` | ✅ |
| process จริง: Redis `FLUSHALL` ขณะ worker ดับ → ส่ง e-mail ครบ 2/2 ไม่ซ้ำ; worker ถูก `SIGKILL` → event ที่เกิดระหว่างดับถูกส่งหลัง restart (3/3) | `scripts/smoke/recovery.sh` รันผ่านเมื่อ 2026-12-21 | ✅ (smoke test แบบ manual ยังไม่อยู่ใน CI) |

ข้อจำกัดที่ต้องรู้: งานที่ถูก dispatch แล้ว worker ตายกลางทาง จะถูก Asynq retry เอง (task ยังอยู่ใน Redis) หรือถ้า Redis หายด้วย จะถูก re-queue หลังผ่าน 30 นาที ดังนั้น handler ทุกตัว **ต้อง idempotent** (ดู ADR-011) สำหรับ e-mail การส่งซ้ำเป็นไปได้ในกรณีที่ SMTP รับแล้วแต่ worker ตายก่อน mark processed ซึ่งยอมรับได้ สำหรับการโพสต์โซเชียล Publishing Engine จะไม่ใช้ handler แบบนี้ตรง ๆ แต่ใช้ state machine + reconcile ในหัวข้อ 8

---

## 8. Publishing Pipeline (⏳ Phase 2/3)

> ทั้งหัวข้อนี้เป็น **⏳ Planned** Phase 2 ทำงานกับ Mock Provider (🧪) และ Phase 3 ต่อแพลตฟอร์มจริง (🔑 ต้องผ่าน App Review / ซื้อ credits / ได้ credential) ข้อเท็จจริงของแต่ละแพลตฟอร์มอ้างอิง `docs/research/*` และ [SOCIAL_API_MATRIX.md](SOCIAL_API_MATRIX.md)

### 8.1 โมเดลข้อมูลหลัก

- `posts` หนึ่งโพสต์เป็นของ **แบรนด์เดียว** และมี `post_versions` ที่ไม่เปลี่ยนแปลง (immutable) ทุกครั้งที่แก้เนื้อหา/สื่อ/บัญชีปลายทาง
- `post_targets` หนึ่งแถวต่อ (version, social account) เก็บแคปชันรายแพลตฟอร์มและ **สถานะแยกตามบัญชี** (MASTER_PROMPT §6.7 "เก็บสถานะแยกตาม Social Account")
- `publishing_jobs` คิวถาวรใน PostgreSQL หนึ่งงานต่อ target ต่อรอบเผยแพร่ ส่วน `publishing_attempts` คือการเรียก provider แต่ละครั้ง (write-ahead ก่อนยิง API) และ `publishing_logs` คือ log รายขั้นตอน
- composite FK `(social_account_id, brand_id, workspace_id)` และ `(post_id, brand_id, workspace_id)` ทำให้ **ฐานข้อมูลปฏิเสธ** target ที่เอาโพสต์ของ Green4Living ไปผูกกับบัญชีของ SunnyBooks ตั้งแต่ระดับ schema (รายละเอียดใน [DATABASE_SCHEMA.md](DATABASE_SCHEMA.md))

### 8.2 State machine ของโพสต์ (14 สถานะตาม §6.7)

`posts.status` คือสถานะรวม ส่วน `post_targets.status` ใช้ชุดเดียวกันยกเว้น `PARTIALLY_PUBLISHED` (มีความหมายเฉพาะระดับโพสต์)

```mermaid
stateDiagram-v2
    [*] --> DRAFT
    DRAFT --> PENDING_REVIEW: submit for approval
    DRAFT --> APPROVED: auto approval policy
    PENDING_REVIEW --> APPROVED: approve (bound to version)
    PENDING_REVIEW --> REJECTED: reject
    PENDING_REVIEW --> DRAFT: request changes
    REJECTED --> DRAFT: edit creates new version
    APPROVED --> DRAFT: material edit, approval revoked
    APPROVED --> SCHEDULED: schedule, queue or next slot
    APPROVED --> QUEUED: publish now
    SCHEDULED --> QUEUED: due time reached
    SCHEDULED --> PAUSED: pause queue, emergency stop, source changed
    QUEUED --> PAUSED: pause before processing
    PAUSED --> SCHEDULED: resume and recompute time
    SCHEDULED --> CANCELLED: cancel
    QUEUED --> CANCELLED: cancel before processing
    PAUSED --> CANCELLED: cancel
    SCHEDULED --> EXPIRED: content or deadline expired
    PAUSED --> EXPIRED: expired while paused
    QUEUED --> EXPIRED: expired re-check before call
    QUEUED --> PROCESSING: worker holds account lock
    PROCESSING --> QUEUED: retryable or rate limited, backoff
    PROCESSING --> PUBLISHED: all targets published
    PROCESSING --> PARTIALLY_PUBLISHED: some targets failed
    PROCESSING --> FAILED: permanent error or retries exhausted
    PROCESSING --> UNKNOWN: timeout after request sent
    UNKNOWN --> PUBLISHED: reconcile found post
    UNKNOWN --> QUEUED: reconcile confirms not published
    UNKNOWN --> FAILED: resolved manually
    PARTIALLY_PUBLISHED --> QUEUED: retry failed targets only
    FAILED --> QUEUED: manual retry
    PUBLISHED --> [*]
    CANCELLED --> [*]
    EXPIRED --> [*]
```

กติกาการคำนวณสถานะรวมจาก target (ทำใน transaction เดียวกับการเปลี่ยน target):

| เงื่อนไขของ target ทั้งหมด (ไม่นับ CANCELLED) | `posts.status` |
|---|---|
| มีอย่างน้อยหนึ่ง `PROCESSING` | `PROCESSING` |
| มี `UNKNOWN` และไม่มี `PROCESSING` | `UNKNOWN` |
| ทุกตัว `PUBLISHED` | `PUBLISHED` |
| มี `PUBLISHED` อย่างน้อยหนึ่ง และมี `FAILED`/`EXPIRED` | `PARTIALLY_PUBLISHED` |
| ทุกตัว `FAILED` | `FAILED` |
| ทุกตัว `CANCELLED` | `CANCELLED` |

### 8.3 ลำดับการเผยแพร่ต่อ target

```mermaid
sequenceDiagram
    autonumber
    participant API as api (schedule)
    participant DB as PostgreSQL
    participant SC as scheduler (publishing_dispatch)
    participant Q as Redis (Asynq)
    participant WK as worker (publisher)
    participant P as Provider adapter
    participant SP as Social platform API
    API->>DB: tx: check brand ownership + rules + capability, INSERT publishing_jobs(run_at), post SCHEDULED, audit
    SC->>DB: advisory lock, claim due jobs FOR UPDATE SKIP LOCKED
    SC->>Q: enqueue publishing:run (TaskID = job_id:attempt_no)
    Q->>WK: deliver
    WK->>DB: acquire lease on social_account_locks (fencing token)
    alt lock held by another worker
        WK->>DB: job back to queued, run_at = now + 15-60s jitter
    end
    WK->>DB: RE-CHECK: post.brand_id = account.brand_id, same workspace, account active, brand active,<br/>version approved (hash match), not expired, no queue pause, ALLOW_REAL_PUBLISHING for real providers
    alt re-check fails
        WK->>DB: target CANCELLED / EXPIRED / PAUSED with reason, audit, release lock
    end
    WK->>DB: token near expiry? refresh under row lock (FOR UPDATE on social_credentials)
    WK->>DB: rate budget ok? (provider quota counters / Retry-After stored on account)
    WK->>DB: INSERT publishing_attempts(idempotency_key, request_hash, started_at) then target PROCESSING (write-ahead)
    WK->>P: Publish(ctx with timeout, target)
    P->>SP: upload media / create container / create post (+ Idempotency-Key where supported)
    alt success
        P-->>WK: externalID, url
        WK->>DB: attempt succeeded, target PUBLISHED, store external_post_id/url, recompute post, outbox post.published
    else RateLimited(retryAfter)
        WK->>DB: target QUEUED, run_at = now + max(retryAfter, backoff), account rate_limited_until
    else Retryable
        WK->>DB: target QUEUED, run_at = now + backoff (exp + full jitter), dead after max attempts
    else AuthExpired
        WK->>DB: one refresh attempt, if refresh fails: account needs_reconnect, target FAILED(auth_expired), notify
    else Permanent
        WK->>DB: target FAILED(code, message), no retry
    else Unknown (timeout after send)
        WK->>DB: target UNKNOWN, schedule reconcile at +2m, +5m, +15m
    end
    WK->>DB: release lease (only if fencing token still matches)
```

### 8.4 นโยบาย retry, backoff, DLQ

| ประเภท error | การจัดการ | ค่าเริ่มต้น (ปรับต่อ provider ได้) |
|---|---|---|
| `Retryable` (5xx, network ก่อนส่ง request สำเร็จ, media ยังไม่พร้อม) | retry target เดิม exponential backoff + full jitter | base 60s, ×2, cap 60 นาที, สูงสุด 6 attempts |
| `RateLimited(retryAfter)` | ไม่นับเป็นความผิดพลาดของเนื้อหา, เลื่อน run_at ตาม `Retry-After`/header usage ของแพลตฟอร์ม, ตั้ง `rate_limited_until` ที่บัญชี เพื่อให้ target อื่นของบัญชีเดียวกันรอด้วย | ไม่นับรวม max attempts จนกว่าจะเกิน 24 ชั่วโมง |
| `AuthExpired` | refresh token ครั้งเดียวภายใต้ lock ถ้าไม่ได้ → `needs_reconnect` + แจ้งเตือน, target `FAILED` (retry ด้วยมือหลังเชื่อมต่อใหม่) | - |
| `Permanent` (validation ของแพลตฟอร์ม, policy reject, เนื้อหาผิดสเปก) | `FAILED` ทันที แสดงข้อความแพลตฟอร์มใน Failed Posts | - |
| `Unknown` (timeout/connection reset หลังส่ง create) | `UNKNOWN` แล้ว reconcile ก่อนเสมอ **ห้ามส่งซ้ำแบบ blind retry** (§6.7) | reconcile window ต่อ provider ดู 8.5 |
| เกิน max attempts | `publishing_jobs.status = dead` (Dead Letter Queue ที่หน้า Failed Posts) target `FAILED` | Manual Retry สร้าง job ใหม่ ประวัติ attempt เดิมยังอยู่ |

Partial success: ถ้า Facebook สำเร็จแต่ Instagram ล้มเหลว จะ retry เฉพาะ target ของ Instagram เพราะแต่ละ target มี job ของตัวเอง (§6.7)

### 8.5 Reconciliation หลัง UNKNOWN

ระบบ **ไม่รับประกัน exactly-once** (ADR-011) แต่ลดโอกาสโพสต์ซ้ำด้วย 2 กลไก:

| กลไก | แพลตฟอร์ม (ตาม research 2026-12-21) |
|---|---|
| ส่งซ้ำด้วย key/ID เดิมได้อย่างปลอดภัย | Threads (`threads_publish` ด้วย `creation_id` เดิมคืนโพสต์เดิม), X (`Idempotency-Key` 24h เมื่อแอปเปิดฟีเจอร์ ต้องตรวจ header `idempotency-replayed`), Mastodon (`Idempotency-Key` 1h), LINE (`X-Line-Retry-Key` 24h), Bluesky (`rkey` ที่ client กำหนด, พฤติกรรมเมื่อซ้ำ UNVERIFIED) |
| ไม่มี dedupe ต้อง list + match | Facebook Pages, Instagram, YouTube, LinkedIn, Pinterest, GBP, TikTok (หลังได้ `publish_id` ใช้ status/fetch ได้; ก่อนได้ `publish_id` reconcile ได้จำกัด) |

ขั้นตอน reconcile (`Reconcile(ctx, target)`):

1. ใช้ identifier ที่บันทึกไว้แล้วใน `publishing_attempts.provider_state` (container id, upload session URI, publish_id, rkey) ถ้ามี ให้ query สถานะตรง
2. ถ้าไม่มี ให้ list โพสต์ล่าสุดของบัญชีในช่วง `started_at − 2 นาที` ถึง `started_at + 15 นาที` แล้ว match จาก caption hash ที่ normalize แล้ว, media fingerprint และ `application` ของแอปเรา
3. พบ → `PUBLISHED` (บันทึก external id/url) · ไม่พบ และ provider รองรับการค้นหาที่เชื่อถือได้ และพ้น window แล้ว → `QUEUED` (นับเป็น attempt ใหม่) · ตรวจไม่ได้ (เช่น TikTok `SELF_ONLY`, LinkedIn โพสต์ในนามบุคคล) → คง `UNKNOWN` และแจ้งให้คนตรวจในแอปแล้วกด "ยืนยันว่าเผยแพร่แล้ว" (ใส่ URL) / "ส่งใหม่" / "ทำเครื่องหมายล้มเหลว" ทุกการตัดสินใจบันทึก audit

### 8.6 Lock ต่อบัญชีและ token refresh

- **Distributed lock ต่อ social account**: ใช้ lease ใน PostgreSQL (`social_account_locks`: `lease_until`, `holder`, `fencing_token`) แทน advisory lock ที่ต้องถือ connection ค้างระหว่างอัปโหลดวิดีโอหลายนาที worker ต่ออายุ lease ทุก 30 วินาที ถ้า worker ตาย lease หมดอายุเองภายใน 2 นาที attempt ทุกตัวบันทึก `fencing_token` เพื่อให้ผลจาก worker เก่าที่ฟื้นกลับมาเขียนทับไม่ได้ (เหตุผล: ทำให้โพสต์ของบัญชีเดียวกันออกตามลำดับ, คุม min interval, และกันสอง worker refresh token พร้อมกัน)
- **Token refresh lock**: refresh ทำใน transaction สั้นที่ `SELECT ... FROM social_credentials WHERE id = $1 FOR UPDATE` อ่านค่าใหม่อีกครั้ง ถ้ายังใกล้หมดอายุจึงเรียก provider (timeout 15 วินาที) แล้วเขียน token ใหม่ที่เข้ารหัสก่อน commit worker อื่นที่รอจะเห็น token ใหม่และไม่ refresh ซ้ำ จำเป็นมากสำหรับ refresh token แบบใช้ครั้งเดียว (X, TikTok)
- **Proactive refresh**: scheduler job `token_refresh` ทุก 1 ชั่วโมงหา credential ที่จะหมดอายุภายใน 7 วัน (IG/Threads long-lived 60 วัน ต้องอายุ ≥24h ก่อน refresh) และ job `account_health` ตรวจ `ValidateAccount` วันละครั้ง ผลแสดงที่ Dashboard (Social Account Health, Token Expiration)

### 8.7 Brand ownership check สองจุด

MASTER_PROMPT §6.2 กำหนดให้ตรวจ "ก่อนสร้างคิวและก่อนส่งโพสต์จริงทุกครั้ง" จึงมี 3 ชั้น:

1. **Schema**: composite FK ทำให้ target ข้ามแบรนด์สร้างไม่ได้
2. **ตอน schedule/enqueue (api)**: ตรวจ `Access.CanAccessBrand`, แบรนด์ของโพสต์ = แบรนด์ของบัญชี, บัญชี active, capability รองรับ
3. **ทันทีก่อนเรียก provider (worker)**: อ่านใหม่จาก DB ภายใต้ lock (เผื่อบัญชีถูกย้าย/ปิด, แบรนด์ถูก archive, ผู้ใช้ถูกถอดสิทธิ์ หรือมีการแก้โพสต์หลังอนุมัติ) ถ้าไม่ผ่านจะไม่เรียก provider เด็ดขาด

---

## 9. Provider Adapter และ Mock Provider

### 9.1 Interface (⏳ Phase 2, package `internal/social`)

```go
package social

// Provider is implemented once per platform (facebook_page, instagram, threads, x, tiktok, youtube,
// linkedin, pinterest, line_oa, google_business, bluesky, mastodon) plus the mock provider.
type Provider interface {
	Key() ProviderKey
	// Capabilities returns the static matrix entry; AccountCapabilities narrows it per connected account.
	Capabilities() Capabilities
	// Validate checks a post against platform limits without network calls (length, media count, aspect, duration).
	Validate(post PostSpec) []ValidationIssue
	// Publish performs every platform step (upload, container, publish). It must persist provider-side ids
	// through target.Checkpoint before each irreversible step so Reconcile can resume after a crash.
	Publish(ctx context.Context, target Target) (externalID string, url string, err error)
	// Reconcile answers whether an attempt whose outcome is unknown actually produced a post.
	Reconcile(ctx context.Context, target Target) (found bool, externalID string, url string, err error)
}

// Optional capabilities are separate interfaces, discovered with type assertions.
type TokenRefresher interface {
	Refresh(ctx context.Context, cred Credentials) (Credentials, error) // caller holds the credential row lock
}
type AccountValidator interface {
	ValidateAccount(ctx context.Context, cred Credentials) (RemoteIdentity, error)
}
type Deleter interface {
	Delete(ctx context.Context, target Target, externalID string) error
}
type AnalyticsFetcher interface {
	FetchPostMetrics(ctx context.Context, target Target, externalID string) (Metrics, error) // missing metric = nil, shown as N/A
}

// Error classification drives the state machine in section 8.4.
type ErrorKind uint8

const (
	KindRetryable ErrorKind = iota + 1
	KindRateLimited
	KindAuthExpired
	KindPermanent
	KindUnknown // request may have reached the platform: reconcile before any retry
)

type Error struct {
	Kind       ErrorKind
	Code       string        // stable code shown in the UI, e.g. "ig_publish_quota", "media_invalid"
	RetryAfter time.Duration // only for KindRateLimited
	Message    string        // platform message, already redacted of tokens
	Err        error
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }
func (e *Error) Unwrap() error { return e.Err }

func Retryable(code string, err error) error                       { return &Error{Kind: KindRetryable, Code: code, Err: err} }
func RateLimited(retryAfter time.Duration, code string, err error) error { return &Error{Kind: KindRateLimited, Code: code, RetryAfter: retryAfter, Err: err} }
func AuthExpired(code string, err error) error                     { return &Error{Kind: KindAuthExpired, Code: code, Err: err} }
func Permanent(code string, err error) error                       { return &Error{Kind: KindPermanent, Code: code, Err: err} }
func Unknown(code string, err error) error                         { return &Error{Kind: KindUnknown, Code: code, Err: err} }

// Classify maps any error (including context deadline after the request was written) to a kind.
func Classify(err error) ErrorKind
```

แนวทางการ implement adapter:

- adapter ห้าม log/return token; HTTP client ร่วม (`internal/social/httpclient`) ใส่ timeout, ตัด body ที่ยาวเกิน, redact header `Authorization`
- ทุกครั้งที่ได้ id จากแพลตฟอร์ม (container id, media id, upload session URI, publish_id) ต้องเรียก `target.Checkpoint(...)` ซึ่งเขียน `publishing_attempts.provider_state` ทันที (write-ahead) ก่อนก้าวถัดไป
- อ่าน rate-limit header ของแพลตฟอร์ม (เช่น `X-App-Usage`, `X-Business-Use-Case-Usage` ของ Meta, `x-rate-limit-*` และ `retry-after` ของ X) แล้วคืน `RateLimited` พร้อมเวลาที่เหมาะสม
- ใช้ endpoint ทางการเท่านั้น ห้าม browser automation (§6.3) และห้ามสร้าง endpoint ของ third-party ขึ้นเอง (กฎข้อ 3)

### 9.2 Registry, Mock Provider และ guard การโพสต์จริง

```mermaid
flowchart LR
    cfg["config<br/>APP_ENV, ALLOW_REAL_PUBLISHING,<br/>ENABLE_MOCK_PROVIDER"] --> reg["social.Registry"]
    reg -->|"APP_ENV != production"| mock["mock provider<br/>deterministic scenarios"]
    reg -->|"always registered"| real["real adapters"]
    real --> guard{"ALLOW_REAL_PUBLISHING = true<br/>and account publish_mode = live?"}
    guard -->|no| blocked["Publish returns Permanent<br/>real_publishing_disabled"]
    guard -->|yes| sp["platform API"]
```

| กติกา | รายละเอียด | สถานะ |
|---|---|---|
| Mock อยู่ package แยก `internal/social/mock` | ไม่มีโค้ด mock ปนใน adapter จริง (กฎข้อ 7) | ⏳ Phase 2 |
