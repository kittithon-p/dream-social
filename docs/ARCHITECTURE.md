# ARCHITECTURE — สถาปัตยกรรมระบบ Dream Social

> ปรับปรุงล่าสุด 2026-12-22 (Asia/Bangkok) · ผู้รับผิดชอบเอกสาร: Software Architect (doc-arch)
> แหล่งความจริงของ Requirement: [MASTER_PROMPT.md](requirements/MASTER_PROMPT.md) · ข้อเท็จจริงของ API ภายนอก: [SOCIAL_API_MATRIX.md](SOCIAL_API_MATRIX.md) และ `docs/research/*`
> เอกสารที่เกี่ยวข้อง: [DATABASE_SCHEMA.md](DATABASE_SCHEMA.md) · [MCP_SPECIFICATION.md](MCP_SPECIFICATION.md) · [SECURITY.md](SECURITY.md) · [TEST_PLAN.md](TEST_PLAN.md) · [API_SPECIFICATION.md](API_SPECIFICATION.md) · [DEPLOYMENT.md](DEPLOYMENT.md)

## สัญลักษณ์สถานะ

| สัญลักษณ์ | ความหมาย |
|---|---|
| ✅ Implemented (Phase 1) | มีโค้ดจริงใน repo และมี test ที่ผ่าน |
| 🧪 Mock/Simulated | ทำงานกับตัวจำลองเท่านั้น (เช่น Mock Social Provider) ไม่ใช่ระบบจริง |
| ⏳ Planned (Phase N) | ออกแบบแล้วแต่ยังไม่มีโค้ด ตัวเลขคือ Phase ตาม [ROADMAP.md](ROADMAP.md) |
| 🔑 Waiting for credentials/approval | ต้องรอ credential, App Review หรือการอนุมัติจากเจ้าของ/แพลตฟอร์ม |

ส่วนที่ยังเป็น ⏳ คือแบบที่ยังไม่ได้ทำ รายละเอียดออกแบบบางจุดในหัวข้อ 8–16 เขียนก่อนลงมือ ถ้าขัดกับโค้ดให้ยึดโค้ด

## สารบัญ

1. [ภาพรวมและเหตุผล](#1-ภาพรวมและเหตุผล)
2. [System Context (C4 Level 1)](#2-system-context-c4-level-1)
3. [Containers (C4 Level 2)](#3-containers-c4-level-2)
4. [โครงสร้าง Repository และ Module map](#4-โครงสร้าง-repository-และ-module-map)
5. [Request lifecycle และลำดับ Middleware](#5-request-lifecycle-และลำดับ-middleware)
6. [Login + 2FA](#6-login--2fa)
7. [Transactional Outbox, Worker และการกู้คืนคิว](#7-transactional-outbox-worker-และการกู้คืนคิว)
8. [Publishing Pipeline](#8-publishing-pipeline)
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
| `mcp-server` | `cmd/mcp-server` | MCP Streamable HTTP สำหรับผู้ช่วย AI | 8083 | ✅ |
| `migrate` | `cmd/api migrate up` | one-shot ใน docker compose ก่อนเริ่ม api/worker/scheduler | - | ✅ |
| `web` | `apps/web` (Next.js 16 App Router) | Dashboard ภาษาไทย/อังกฤษ เรียก API ผ่าน origin เดียวกัน | 3000 | กำลังพัฒนาโดยทีม web |
| `postgres` | `postgres:18-alpine` | แหล่งข้อมูลหลัก (source of truth) | 5432 | ✅ |
| `redis` | `redis:8-alpine` (AOF, `noeviction`) | Asynq transport + rate limit counter | 6379 | ✅ |
| `caddy` | `caddy:2-alpine` | TLS, reverse proxy `/api/*` → api, ที่เหลือ → web, ปิด `/metrics` `/readyz` จากภายนอก | 80/443 | ✅ (config ใน `infrastructure/deployment/Caddyfile`) |
| `transcoder` (ส่วนเสริม) | worker ใน image ที่มี FFmpeg | แปลงวิดีโอเมื่อ `VIDEO_TRANSCODING=true` | - | ✅ |

---

## 2. System Context (C4 Level 1)

แผนภาพแสดงผู้ใช้และระบบภายนอกทั้งหมดที่ Dream Social ต้องคุยด้วย เส้นประคือส่วนที่ยังเป็น ⏳ หรือ 🔑

```mermaid
flowchart LR
    owner["Owner / Admin / Editor / Reviewer<br/>(browser)"]
    aiClient["ChatGPT / Claude / MCP clients"]
    cf["Cloudflare (DNS, proxy, WAF)"]
    ds(["Dream Social<br/>social.example.com"])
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
| Social platform APIs | Provider adapter ต่อแพลตฟอร์ม เรียกจาก worker เท่านั้น | 🧪 🔑 โค้ดครบ ทดสอบกับของจำลอง |
| Ghost / WordPress / RSS / Sheets | webhook เข้า + polling + Admin API | 🧪 |
| S3 / R2 | presigned PUT/GET, worker ประมวลผลไฟล์ | 🧪 🔑 โค้ดครบ ทดสอบกับของจำลอง |
| AI providers | AI Provider interface + budget | 🧪 🔑 โค้ดครบ ทดสอบกับของจำลอง |
| ChatGPT / Claude | MCP server + OAuth 2.1 Authorization Server ในตัว | 🧪 🔑 โค้ดครบ ทดสอบกับของจำลอง |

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
2. **มีแค่ worker ที่คุยกับ API ภายนอก** (SMTP ตอนนี้, social/AI/S3 ภายหลัง) เพื่อให้ timeout/retry/rate limit อยู่ที่เดียว และ API process ไม่ต้องถือ token ของแพลตฟอร์ม ✅
3. **PostgreSQL คือความจริง** Redis หายทั้งก้อนได้โดยไม่เสียงาน (หัวข้อ 7) ✅
4. `mcp-server` เป็น binary แยกแต่เรียก application service ชุดเดียวกับ REST (หัวข้อ 16) ✅

---

## 4. โครงสร้าง Repository และ Module map

### 4.1 Layout ที่ใช้จริงเทียบกับ MASTER_PROMPT §5

MASTER_PROMPT เสนอ `/apps/api`, `/apps/worker`, `/apps/scheduler`, `/apps/mcp-server` และ `/packages/*` แต่อนุญาตให้ "ปรับโครงสร้างได้ตามหลักการพัฒนาของแต่ละภาษา" ทีมจึงใช้ Go idiom คือ **module เดียว หลาย binary ใน `cmd/`** ร่วมกันใช้ `internal/` (เหตุผลใน [ADR-001](#adr-001-repository-layout-แบบ-go-idiomatic-แทน-appsapi-appsworker))

| MASTER_PROMPT §5 | ที่อยู่จริง | หมายเหตุ |
|---|---|---|
| `/apps/web` | `apps/web` | Next.js 16 App Router |
| `/apps/api`, `/apps/worker`, `/apps/scheduler`, `/apps/mcp-server` | `cmd/api`, `cmd/worker`, `cmd/scheduler`, `cmd/mcp-server` | image เดียว 4 entrypoint (`Dockerfile`) |
| `/packages/ui`, `/packages/sdk`, `/packages/types` | ยังไม่สร้าง | เลื่อนจนกว่าจะมี consumer ตัวที่สอง; types จะ generate จาก `api/openapi.yaml` |
| `/packages/config` | `internal/config` | config อ่านจาก env ตรวจครบตอน start |
| `/internal/<domain>` | `internal/<domain>` | ดูตารางด้านล่าง |
| `/infrastructure/*` | `infrastructure/deployment/Caddyfile`, `docker-compose*.yml`, `Dockerfile` | `infrastructure/monitoring` (Prometheus, Grafana, alerts) ✅ |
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
| `internal/social` | capability matrix (`capabilities.yaml`, `Load`, `Validate`) ✅; provider registry, adapter interface, mock provider, social accounts + credentials ✅ | ✅ / 🧪 adapter จริงทดสอบกับ stub |
| `internal/publishing` | post/version/target state machine, publishing jobs/attempts, reconcile, lock ต่อบัญชี | ✅ |
| `internal/scheduling` | posting rules/slots, next available slot, blackout, timezone math | ✅ |
| `internal/media` | media assets/folders, presigned upload, validation, FFmpeg jobs | ✅ |
| `internal/approval` | approval requests/history ผูกกับ post version, re-approval policy | ✅ |
| `internal/notify` | in-app + e-mail notifications | ✅ |
| `internal/integrations` (cms) | Ghost/WordPress/RSS/Sheets, webhook verification, articles | 🧪 |
| `internal/mcpserver` + `internal/oauthserver` | MCP tools, OAuth 2.1 Authorization Server | 🧪 |
| `internal/ai` | AI provider interface, usage/cost, budget, guardrails | 🧪 |
| `internal/automation` | trigger/condition/action engine, TCAS planner | 🧪 |
| `internal/analytics` | snapshot collection, aggregates, export | 🧪 |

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
4. การสื่อสารแบบ async ระหว่าง module ใช้ outbox topic เท่านั้น (`publishing.target.due`, `media.process`, `cms.article.changed`, ...)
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

## 8. Publishing Pipeline ✅

> โค้ดอยู่ใน `internal/publishing` ทดสอบกับ mock และ stub (🧪); การเผยแพร่ไปแพลตฟอร์มจริงยังไม่เคยทำ (🔑)

### 8.1 โมเดลข้อมูลหลัก

- `posts` หนึ่งโพสต์เป็นของ **แบรนด์เดียว** และมี `post_versions` ที่ไม่เปลี่ยนแปลง (immutable) ทุกครั้งที่แก้เนื้อหา/สื่อ/บัญชีปลายทาง
- `post_targets` หนึ่งแถวต่อ (version, social account) เก็บแคปชันรายแพลตฟอร์มและ **สถานะแยกตามบัญชี** (MASTER_PROMPT §6.7 "เก็บสถานะแยกตาม Social Account")
- `publishing_jobs` คิวถาวรใน PostgreSQL หนึ่งงานต่อ target ต่อรอบเผยแพร่ ส่วน `publishing_attempts` คือการเรียก provider แต่ละครั้ง (write-ahead ก่อนยิง API) และ `publishing_logs` คือ log รายขั้นตอน
- composite FK `(social_account_id, brand_id, workspace_id)` และ `(post_id, brand_id, workspace_id)` ทำให้ **ฐานข้อมูลปฏิเสธ** target ที่เอาโพสต์ของ แบรนด์ B ไปผูกกับบัญชีของ แบรนด์ A ตั้งแต่ระดับ schema (รายละเอียดใน [DATABASE_SCHEMA.md](DATABASE_SCHEMA.md))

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
        WK->>DB: job back to queued, run_at = now + 30s (account lease busy)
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
| `Retryable` (5xx, network ก่อนส่ง request สำเร็จ, media ยังไม่พร้อม) | retry target เดิม exponential backoff + full jitter | base 30s, ×2, cap 60 นาที, สูงสุด 6 attempts (`PUBLISH_MAX_ATTEMPTS`) ✅ `TestBackoffFullJitter` |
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
   ถ้าไม่พบจากการ list ระบบยังไม่ส่งซ้ำทันที แต่คง `UNKNOWN` แล้วตรวจซ้ำทุก 2 นาทีจนครบ 15 นาทีหลัง attempt (`ReconcileSettle`) เพราะรายการโพสต์อาจอัปเดตช้า ✅ `TestScenario04ProviderTimeoutUnknownReconcile`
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

### 9.1 Interface ✅ (package `internal/social`)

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
| Mock อยู่ package แยก `internal/social/mock` | ไม่มีโค้ด mock ปนใน adapter จริง (กฎข้อ 7) | ✅ |
| Mock เลือกไม่ได้ใน production | registry ไม่ register `mock` เมื่อ `APP_ENV=production`; config validation ล้มถ้าตั้ง `ALLOW_MOCK_PROVIDER=true` ใน production; worker ปฏิเสธ target ที่บัญชีเป็น provider `mock` ใน production และ log error | ✅ |
| ไม่ใช้ build tag | เลือก registry flag แทน เพื่อให้ binary เดียวกันทดสอบได้ทุก environment และ test ไม่ต้อง build หลายแบบ (เหตุผลใน ADR-016) | ✅ |
| Mock scenario ที่กำหนดได้ | `success`, `fail_retryable_n`, `rate_limited`, `auth_expired`, `permanent`, `timeout_after_send` (ใช้ทดสอบ UNKNOWN), `slow` และกำหนดผล reconcile ได้ ใช้ใน contract test ร่วมกับ adapter จริง | ✅ |
| Gate การโพสต์จริงชั้นที่ 1 | env `ALLOW_REAL_PUBLISHING` ค่าเริ่มต้น `false` ทุก environment | ✅ |
| Gate ชั้นที่ 2 | `social_accounts.publish_mode` = `validate_only` เป็นค่าเริ่มต้นของบัญชีที่เชื่อมต่อนอก production เจ้าของต้องเปลี่ยนเป็น `live` เอง (มี audit) | ✅ |

---

## 10. Capability Matrix

| เรื่อง | รายละเอียด | สถานะ |
|---|---|---|
| แหล่งความจริงสำหรับคนอ่าน | [SOCIAL_API_MATRIX.md](SOCIAL_API_MATRIX.md) (ตรวจจาก official docs 2026-12-21) | ✅ |
| แหล่งสำหรับเครื่อง | `internal/social/capabilities.yaml` คัดลอกจากหัวข้อ 4 ของ SOCIAL_API_MATRIX แล้ว embed เข้า binary (`//go:embed`) อ่านด้วย `social.Load()` | ✅ Phase 1 (`internal/social/capabilities.go`) |
| โครงสร้าง | `schema_version`, `verified_at`, `capability_keys` 18 ตัว (`oauth`, `token_refresh`, `token_lifetime`, `account_validation`, `text`, `image`, `video`, `carousel`, `reels_short`, `stories`, `first_comment`, `analytics`, `delete`, `edit`, `native_schedule`, `sandbox_test_mode`, `app_review`, `pricing`) ครบทุก platform 13 ตัว (`facebook`, `instagram`, `threads`, `x`, `tiktok`, `youtube`, `youtube_shorts`, `linkedin`, `pinterest`, `line_oa`, `google_business`, `bluesky`, `mastodon`) | ✅ |
| การตรวจ | `Matrix.Validate`: ทุก platform มีครบทุก key, status เป็น `supported`/`partial`/`not_supported`/`unverified`, ถ้าไม่ใช่ `supported` ต้องมี `reason_th`, `source` ต้องเป็น https | ✅ `TestEmbeddedMatrixIsValid`, `TestKnownPlatformLimits`, `TestValidateRejectsMissingReason` |
| ฟิลด์เสริม | `media_delivery`, `idempotency`, `enable_when` (feature flag / flag ระดับบัญชี), `ui_hint` (ตอนนี้ Go struct ยังไม่ map ฟิลด์เหล่านี้ ใช้แค่ `status`, `reason_th`, `source`, `note`) | ✅ ข้อมูล / ⏳ การใช้งาน Phase 2 |
| การซิงก์กับเอกสาร | ตอนนี้คัดลอกด้วยมือ (คอมเมนต์ในไฟล์ระบุ "Edit the matrix, then re-extract") ควรเพิ่มสคริปต์ extract และ CI `git diff --exit-code` แบบเดียวกับ `sqlc diff` | ⏳ |

กติกาการใช้งาน:

- ความสามารถที่ใช้จริง = matrix ∩ flag ระดับบัญชี (เช่น `tiktok.direct_post_audited`, `x.premium`, ประเภทบัญชี Instagram, `linkedin.cm_tier`) ∩ `publish_mode`
- `unverified` และ `partial` ถือว่า **ปิด** จนกว่าเงื่อนไขใน `enable_when` เป็นจริง (`Capability.Enabled()` คืน true เฉพาะ `supported`) UI ต้องปิดปุ่มพร้อม `reason_th` (§6.3) และ API/MCP ตอบ `capability_not_supported` แทนการพยายามเรียก
- backend validator (ก่อนสร้างคิว) และ UI ใช้ข้อมูลชุดเดียวกัน endpoint `GET /api/v1/capabilities` และ MCP `get_account_status` คืนข้อมูลชุดนี้ ✅
- ชื่อใน matrix (`facebook`, `youtube_shorts`) เป็นชื่อ "ช่องทาง" ส่วน `social_accounts.provider` ใน DATABASE_SCHEMA ใช้ `facebook_page` และ YouTube Shorts เป็นบัญชี `youtube` ที่ `content_format = short`; Phase 2 ต้องมีตาราง map หรือรวมชื่อให้เป็นชุดเดียว

---

## 11. Media Pipeline

> ✅ เก็บใน local disk หรือ S3 ที่เข้ากันได้ (`MEDIA_DRIVER`) ค่า env อยู่ใน `.env.example`

```mermaid
sequenceDiagram
    autonumber
    actor U as Editor
    participant API as api
    participant S3 as S3 / R2 (private bucket)
    participant DB as PostgreSQL
    participant MW as media-worker (FFmpeg)
    participant SP as Social platform
    U->>API: POST /media/uploads {filename, size, content_type, brand_id}
    API->>DB: check media.manage + brand, size and type limits, INSERT media_assets(status=uploading)
    API-->>U: presigned PUT URL (15 min), object key
    U->>S3: PUT file
    U->>API: POST /media/{id}/complete
    API->>DB: tx: status=processing + outbox media.process
    MW->>S3: GET original
    MW->>MW: magic bytes, ffprobe, re-encode image, transcode video, thumbnail, sha256 + perceptual hash
    MW->>S3: PUT derivatives (images/, videos/, reels/, posters/, thumbnails/ by YYYY-MM)
    MW->>DB: status=ready, metadata, variants, duplicate_of
    Note over SP,S3: At publish time the worker signs a GET URL with TTL  at least  provider fetch window
    SP->>S3: fetch media by URL (Instagram, Threads, LINE, TikTok PULL_FROM_URL)
```

| เรื่อง | การออกแบบ |
|---|---|
| Storage adapter | interface `media.Store` มี implementation S3 (AWS S3 และ S3-compatible เช่น Cloudflare R2 ผ่าน `S3_ENDPOINT`) และ local filesystem สำหรับ development เท่านั้น (config ปฏิเสธ local ใน production) |
| Object key | `{kind}/{YYYY-MM}/{workspace_slug}/{brand_slug}/{media_uuid}/{variant}.{ext}` โดย `kind` ∈ `posters`, `reels`, `images`, `videos`, `thumbnails` ตามโครงสร้างเดิมของเจ้าของ (§6.8) `YYYY-MM` คิดตามเวลา **Asia/Bangkok ของแบรนด์** ตอนอัปโหลด ไฟล์เดิมที่อยู่ใน bucket แล้ว import เข้าระบบได้โดยเก็บ key เดิม (`media_assets.storage_key`) |
| Bucket | private ทั้งหมด ไม่มี public ACL ทุกการอ่านผ่าน presigned GET |
| TTL ของ signed URL | `max(MEDIA_SIGNED_URL_TTL, provider.fetch_window)` เช่น Instagram/Threads poll container ได้นานถึง 5 นาทีและ container อยู่ 24 ชั่วโมง จึงใช้ ≥ 6 ชั่วโมงตอนสร้าง container และสร้าง URL ใหม่ทุกครั้งที่สร้าง container ใหม่ (signature V4 ของ AWS มีอายุสูงสุด 7 วัน) URL ไม่ถูกเก็บถาวรใน DB |
| ขนาดที่รองรับ | preset 1080×1350, 1080×1080, 1080×1920, 1600×900 และ custom (§6.8) เก็บเป็น `media_variants` |
| FFmpeg | รันใน `media-worker` image แยก (image หลักเป็น distroless static) ด้วย argument array (ไม่ผ่าน shell), จำกัด CPU/เวลา/ขนาด output, ไม่อนุญาต protocol ภายนอก (`-protocol_whitelist file,pipe`) |
| Validation | ดู [SECURITY.md](SECURITY.md#upload-validation) (magic bytes, ขนาด, re-encode รูป, ffprobe) |
| Duplicate detection | SHA-256 ของไฟล์ (ซ้ำตรง) + perceptual hash ของรูป/เฟรมแรกของวิดีโอ (ซ้ำใกล้เคียง) แสดงคำเตือน ไม่บล็อก |
| Usage history | `post_media` เชื่อม version กับ media ทำให้รู้ว่าไฟล์ถูกใช้ในโพสต์ไหน ลบไฟล์ที่ถูกใช้ในโพสต์ที่ยังไม่เผยแพร่ไม่ได้ |

---

## 12. Scheduling Engine

> ✅ กฎ เวลาโพสต์ประจำ ช่วงงด วันหยุด (ตั้งได้ผ่าน API และหน้าแบรนด์; กฎรายบัญชีแทนตัวเลขของแบรนด์ ส่วนช่วงงดและวันหยุดบวกรวม) และเวลาที่ดีที่สุดจากสถิติ / ค่าเริ่มต้นของแบรนด์ถูกเก็บแล้วใน `brands.publishing_rules` ✅ (`min_interval_minutes=120`, `reels_min_lead_minutes=45`, `duplicate_check`, `block_expired_content` จาก `workspace.DefaultPublishingRules`)

### 12.1 หลักการเวลา

- เก็บเวลาใน DB เป็น `timestamptz` (UTC) เสมอ connection ของ pgx ตั้ง `timezone=UTC` และ scan เป็น UTC ทำให้ JSON ทุกตัวเป็น RFC 3339 ลงท้าย `Z` ✅ (`internal/platform/db/db.go:28-36`, ตรวจโดย `TestLoginSessionLogout`)
- กฎที่เป็น "เวลาบนนาฬิกา" (slot 09:00, blackout 22:00-07:00, วันหยุด) เก็บเป็น `time`/`date` + IANA zone ของแบรนด์หรือบัญชี (`brands.timezone` ค่าเริ่มต้น `UTC`) แล้วแปลงเป็น UTC ตอนคำนวณด้วย `time.LoadLocation` ของ Go (image `gcr.io/distroless/static` มี tzdata อยู่แล้ว; จะเพิ่ม smoke test ใน container และอาจฝัง `time/tzdata` เป็นตัวสำรอง) ⏳
- Asia/Bangkok ไม่มี DST (UTC+7 ตลอด) แต่ระบบรองรับแบรนด์ในโซนที่มี DST:
  - เวลาที่ **ไม่มีอยู่จริง** (spring forward เช่น 02:30 ของ America/New_York วันที่ 2027-03-14) → เลื่อนไปเวลาที่ถูกต้องถัดไป (03:00) และแสดงคำเตือน
  - เวลาที่ **เกิดสองครั้ง** (fall back เช่น 01:30 ของวันที่ 2027-11-07) → ใช้ครั้งแรก (offset ก่อนเปลี่ยน) และบันทึก offset ที่เลือก
  - recurring schedule คำนวณจาก "วันที่ + เวลาในโซน" ทุกครั้ง ไม่ใช่บวก 24 ชั่วโมง เพื่อให้ 09:00 ยังเป็น 09:00 หลังเปลี่ยนเวลา
- Go `time.Date` จะ normalize เวลาที่ไม่มีอยู่จริงเอง จึงต้องตรวจซ้ำด้วยการแปลงกลับ (round-trip) และเขียน test ตาม [TEST_PLAN.md](TEST_PLAN.md#timezone-tests)

### 12.2 การคำนวณ slot ถัดไป

```mermaid
flowchart TD
    start(["get_next_available_slot(account, after, kind)"]) --> cand["generate candidate slots from posting_slots<br/>(weekday + local time + zone) and rules"]
    cand --> lead{"kind = reel?<br/>slot  at least  now + reels_min_lead (45m)"}
    lead -->|no| next["next candidate"]
    lead -->|yes| black{"inside blackout / holiday?"}
    black -->|yes| next
    black -->|no| gap{"min interval to other posts<br/>of this account  at least  120m?"}
    gap -->|no| next
    gap -->|yes| cap{"daily limit in local day reached?"}
    cap -->|yes| next
    cap -->|no| exp{"content deadline / expires_at<br/>after slot?"}
    exp -->|no| reject["no slot: content would expire, send to review"]
    exp -->|yes| ok(["return slot in UTC + local display"])
    next --> cand
```

| กฎ | ที่เก็บ | หมายเหตุ |
|---|---|---|
| Custom posting schedule | `posting_slots` (ต่อแบรนด์หรือต่อบัญชี) | slot ระดับบัญชี override แบรนด์ |
| Minimum interval, daily limit, Reels lead time | `posting_rules` (หรือ `brands.publishing_rules` เป็นค่าเริ่มต้น) | ตรวจอีกครั้งตอน worker จะส่ง เพราะคิวอาจเปลี่ยนระหว่างรอ |
| Blackout / holiday | `posting_rules.blackouts` (ช่วงเวลาซ้ำ + วันที่เฉพาะ) | |
| Pause / resume / emergency stop | `queue_pauses` (scope: workspace, brand, account, kind เช่น reel/poster, article) | §6.6 "หยุดเฉพาะ Reel / โปสเตอร์ / Social Media" |
| Duplicate check | hash ของแคปชันที่ normalize + media fingerprint ภายใน N วันต่อบัญชี | |
| Content expiry | `posts.expires_at` และ `tcas_deadlines` | ห้ามเผยแพร่ข่าวรับสมัครที่พ้นกำหนด, re-check ก่อนส่ง |
| Queue / next slot / shuffle / priority | `post_schedules.mode` = `at`, `queue`, `next_slot`, `recurring` และ `priority` | |

เมื่อแหล่งข้อมูลต้นฉบับเปลี่ยน (เช่นประกาศ TCAS เลื่อนวันปิดรับ) automation จะ `PAUSED` คิวที่เกี่ยวข้องและคำนวณเวลาใหม่ ถ้าถูกยกเลิกจะ `CANCELLED` ทันที (§6.6, §9)

---

## 13. AI Provider, ต้นทุน และ Fact Guardrails

> 🧪 ทำแล้ว ทดสอบกับ stub (🔑 ต้องมี API key ของผู้ให้บริการ) ค่าตั้งต่อแบรนด์ถูกเก็บแล้วใน `brands.ai_settings` ✅ (system prompt, tone, audience, forbidden words, hashtag/CTA/logo rules, model, `monthly_budget_thb`)

```go
package ai

type Provider interface {
	Key() string // openai, anthropic, gemini, openai_compatible, local
	Generate(ctx context.Context, req Request) (Response, error)
	EstimateCost(model string, inputTokens, outputTokens int) (usd decimal.Decimal, ok bool)
}

type Request struct {
	WorkspaceID, BrandID uuid.UUID
	Task      Task     // caption, rewrite, hashtags, cta, first_comment, image_prompt, reel_script, repurpose_article, ...
	Model     string
	System    string   // brand system prompt + guardrail instructions
	Messages  []Message
	Sources   []Source // facts the output may use (article body, TCAS record); nothing else counts as evidence
	MaxTokens int
}
```

| เรื่อง | การออกแบบ |
|---|---|
| เปลี่ยน model ได้ | registry ตาม `ai_providers` (ต่อ workspace, API key เข้ารหัสด้วย keyring) และ model ต่อแบรนด์ |
| Cost tracking | ทุก call เขียน `ai_usage` (tokens, ราคา USD ตามตารางราคาที่ config ไว้ + อัตราแลกเปลี่ยนเป็น THB ณ วันที่, request id, task) แสดงใน Dashboard |
| Budget enforcement | ก่อนเรียก: รวม `ai_usage.cost_thb` ของเดือน (Asia/Bangkok) + ค่าประมาณของ request ต้อง ≤ `monthly_budget_thb` ถ้าเกินตอบ error `ai_budget_exceeded` ใช้ `SELECT ... FOR UPDATE` บนแถว budget ของแบรนด์เพื่อกันการเรียกพร้อมกันทะลุงบ |
| Fact guardrails | ห้ามสร้างข้อเท็จจริงที่ไม่มีหลักฐาน (§7) ข้อมูลสำคัญ (วันที่, จำนวนรับ, คุณสมบัติ, ค่าใช้จ่าย, รายละเอียดการสมัคร) ต้องมาจาก `Sources` เท่านั้น หลังได้ผลลัพธ์ระบบดึงวันที่/ตัวเลข/จำนวนเงินจากข้อความ แล้วตรวจว่าพบใน source ถ้าไม่พบ ติดธง `unverified_facts` และบังคับให้ผ่าน approval แบบ manual |
| Forbidden words | ตรวจหลัง generate และก่อน submit ทุกครั้ง (ไม่พึ่งให้ model ทำตาม prompt) |
| Prompt injection | เนื้อหาบทความ/คอมเมนต์ถูกส่งในฐานะข้อมูล (delimited) ไม่ใช่คำสั่ง ไม่ให้ model เรียก tool ใน Phase 5 |
| Retention | เก็บ prompt/response ย่อ (hash + ตัวอย่าง) ไม่เก็บ API key ไม่ส่งข้อมูลส่วนบุคคลของสมาชิกทีมไปยัง model |

---

## 14. CMS Integration และ Webhook

> 🧪 ทำแล้ว (`internal/integrations`) ตาราง `websites` (`cms_type` = none/ghost/wordpress/custom/rss) มีแล้ว ✅

```mermaid
sequenceDiagram
    autonumber
    participant G as Ghost (แบรนด์ A)
    participant API as api /hooks/cms/{integration_id}
    participant DB as PostgreSQL
    participant WK as worker
    participant AI as AI provider
    G->>API: POST post.published (X-Ghost-Signature)
    API->>API: read raw body (max 1 MiB), verify HMAC-SHA256, timestamp tolerance 5 min
    API->>DB: INSERT webhook_deliveries (integration_id, dedupe_key) ON CONFLICT DO NOTHING
    alt duplicate delivery
        API-->>G: 200 (already received)
    else new
        API->>DB: tx: outbox cms.article.changed
        API-->>G: 200 within 2s
    end
    WK->>G: Ghost Admin API: fetch post by id (do not trust webhook body)
    WK->>DB: upsert articles (brand from integration, content_hash)
    WK->>WK: duplicate check, expiry check (TCAS deadlines)
    WK->>AI: per-platform captions (sources = article)
    WK->>DB: create post DRAFT + version + targets, submit for approval per brand policy
    Note over WK,DB: After publish: store post id/url, update article social_status (optional write-back to CMS)
```

| เรื่อง | การออกแบบ |
|---|---|
| Ghost signature | Ghost ส่ง header `X-Ghost-Signature: sha256=<hex>, t=<ms>` เมื่อ webhook มี secret โดย `<hex>` = HMAC-SHA256(secret, `rawBody + t`) และ `t` เป็นมิลลิวินาที (`Date.now()`) **ไม่มีในเอกสารทางการของ Ghost** (หน้า [docs.ghost.org/webhooks](https://docs.ghost.org/webhooks) ไม่กล่าวถึง) แต่ยืนยันจาก source code ทางการ [`ghost/core/server/services/webhooks/webhook-trigger.js`](https://github.com/TryGhost/Ghost/blob/main/ghost/core/server/services/webhooks/webhook-trigger.js) branch `main` เมื่อ 2026-12-21 รูปแบบเคยเปลี่ยนใน Ghost 5.87.1 (ก่อนหน้านั้นไม่รวม `t` ใน HMAC) จึงต้องทดสอบกับเวอร์ชัน Ghost ที่ใช้จริงก่อนเปิด (ดูรายละเอียดใน [SECURITY.md](SECURITY.md#webhook-signature-verification)) |
| Ghost delivery | timeout ฝั่ง Ghost 2 วินาที และ retry ได้ จึงต้องตอบเร็วและ dedupe ด้วย `(integration_id, event, post.id, post.updated_at)` เพราะ payload ของ Ghost ไม่มี delivery id ทางการ |
| WordPress | ไม่มี webhook ในตัว ใช้ polling `GET /wp-json/wp/v2/posts?modified_after=` ทุก 5 นาที (หรือ plugin ที่ส่ง HMAC header ที่เรากำหนด) |
| RSS / Google Sheets / Manual URL import | polling ด้วย ETag/Last-Modified; URL import ผ่าน SSRF guard ([SECURITY.md](SECURITY.md#ssrf-protection)) |
| Custom CMS / generic webhook | HMAC-SHA256 header `X-DS-Signature: t=<unix>,v1=<hex>` ของ `t + "." + body` + tolerance 5 นาที + secret ต่อ integration (เข้ารหัสด้วย keyring) |
| Article update | คำนวณ `content_hash` ใหม่ ถ้าข้อมูลสำคัญเปลี่ยน (หัวข้อ, วันที่, ลิงก์) โพสต์ที่ยังไม่เผยแพร่ของบทความนั้น → `PAUSED` + แจ้ง reviewer (§6.6) |
| Article unpublish / delete | โพสต์ที่ยังไม่เผยแพร่ของบทความนั้น → `CANCELLED` ทั้งหมด (§6.6 "ยกเลิกโพสต์ทั้งหมดของบทความเดียวกัน") |

---

## 15. Automation Engine

> 🧪 ทำแล้ว (`internal/automation`)

```mermaid
flowchart LR
    ev["trigger event<br/>(outbox topic or schedule tick)"] --> match["find enabled automations<br/>for workspace + brand + trigger"]
    match --> dedupe{"automation_runs<br/>UNIQUE(automation_id, dedupe_key)?"}
    dedupe -->|exists| skip["skip (duplicate execution)"]
    dedupe -->|new| depth{"chain_depth  not after  3 and<br/>origin automation not in chain?"}
    depth -->|no| stop["stop: loop prevented, run = skipped_loop"]
    depth -->|yes| cond["evaluate conditions"]
    cond -->|false| noop["run = condition_false"]
    cond -->|true| act["execute actions in one tx<br/>(create draft, schedule, notify, ...)"]
    act --> emit["emit events with chain metadata"]
```

- **Duplicate prevention**: ทุก run มี `dedupe_key` ที่คำนวณจาก trigger เช่น `article:{id}:{content_hash}`, `tcas:{program_id}:{milestone}:{deadline_at}`, `schedule:{automation_id}:{tick_utc}` และ unique constraint ใน `automation_runs` ทำให้ sync ข้อมูลซ้ำไม่สร้างโพสต์ซ้ำ (§9)
- **Loop prevention**: event ที่เกิดจาก action ของ automation พก `automation_chain` (รายการ automation id) และ `chain_depth` ถ้า automation เดิมอยู่ใน chain หรือ depth เกิน 3 จะหยุดและบันทึก run แบบ `skipped_loop` (§11)
- **TCAS planner**: สร้าง milestone ตาม §9 (วันเผยแพร่บทความ, ก่อนเปิด 3 วัน, วันเปิด, ก่อนปิด 7/3/1 วัน, วันสุดท้าย) เฉพาะ milestone ที่ยังไม่พ้นเวลา (Asia/Bangkok) ถ้าไม่ทราบเวลาปิดรับ **ไม่เดาเวลา** แต่ส่งเข้า review (`needs_review`)
- **Budget/approval**: action ที่ใช้ AI ตรวจงบก่อน, โพสต์ที่สร้างโดย automation ต้องผ่าน approval policy ของแบรนด์เสมอ AI agent อนุมัติงานตัวเองไม่ได้ (§6.9)

---

## 16. MCP Server

> ✅ รายละเอียดครบใน [MCP_SPECIFICATION.md](MCP_SPECIFICATION.md)

```mermaid
flowchart LR
    client["ChatGPT / Claude"] -->|"POST /mcp + Bearer"| caddy["Caddy"]
    caddy --> mcp["mcp-server<br/>RequireBearerToken, scopeGate,<br/>Streamable HTTP stateless"]
    mcp --> svc["application services<br/>(same packages as REST:<br/>posts, scheduling, approval, media, analytics)"]
    svc --> pg[("PostgreSQL")]
    client -->|"OAuth 2.1 + PKCE S256"| as["api: OAuth Authorization Server<br/>/oauth/authorize, /oauth/token,<br/>consent (workspace, brands, scopes)"]
    as --> pg
```

- `cmd/mcp-server` เป็น binary แยกเพื่อจำกัด blast radius และ scale/ปิดแยกได้ แต่เรียก **service layer ชุดเดียวกับ REST** (ไม่เรียก REST API ผ่าน HTTP) ดังนั้นกฎ RBAC, brand isolation, idempotency และ audit เป็นโค้ดชุดเดียวกัน
- MCP server เป็น OAuth 2.1 **resource server** ตรวจ signature/iss/aud/exp ของ access token และไม่ส่ง token ต่อ (no passthrough) ส่วน **Authorization Server อยู่ใน `api`** เพราะต้องใช้ session login, 2FA และหน้า consent ของ Dream Social
- สิทธิ์ที่ใช้ได้จริง = scope ใน token ∩ RBAC ของผู้ใช้ใน workspace ∩ แบรนด์ที่เลือกตอน consent

---

## 17. Observability

| สัญญาณ | สิ่งที่มี | สถานะ |
|---|---|---|
| Health | `/healthz` (liveness), `/readyz` (postgres, redis) ในทุก process; Docker healthcheck ใช้ `/app/api healthcheck <url>` | ✅ |
| Metrics | Prometheus `/metrics` ป้องกันด้วย `METRICS_TOKEN` และ Caddy บล็อกจากภายนอก; HTTP count/latency ต่อ route + Go/process collectors | ✅ |
| Logs | slog JSON, `request_id`, `service`, redaction ตามชื่อ key, access log ไม่มี query string | ✅ |
| Metrics ของคิว | outbox ต่อสถานะ (`CountOutboxByStatus` มี query แล้ว), publishing jobs due/dead, เวลาค้างของ dispatched, Asynq queue size | ✅ |
| Tracing / error tracking | OpenTelemetry (OTLP) + Sentry (`SENTRY_DSN`, `OTEL_EXPORTER_OTLP_ENDPOINT`) | ✅ |
| Dashboard / alert | Grafana + alert: outbox dead > 0, dispatched ค้าง > 30 นาที, `/readyz` ล้ม, token ใกล้หมดอายุ, AI budget 80% | ✅ `infrastructure/monitoring` |

---

## 18. เส้นทางการขยายระบบ

| ระดับ | ทำเมื่อ | สิ่งที่เปลี่ยน |
|---|---|---|
| 0 (ปัจจุบัน) | 1 VPS, 2 แบรนด์ | docker compose ทุก process เครื่องเดียว |
| 1 | worker ทำงานไม่ทัน / วิดีโอเยอะ | เพิ่มจำนวน `worker` และ `media-worker` (stateless) ปรับ `WORKER_CONCURRENCY`; scheduler หลายตัวปลอดภัยแล้วด้วย advisory lock |
| 2 | DB เป็นคอขวด | แยก PostgreSQL ไป managed service / replica สำหรับ analytics read, partition `audit_logs`, `publishing_logs`, `analytics_snapshots` รายเดือน |
| 3 | SaaS หลายลูกค้า | เปิด PostgreSQL RLS เป็นชั้นป้องกันที่สอง, quota/feature flag ต่อ `workspaces.plan_code`, rate limit ต่อ workspace, แยก Redis สำหรับ rate limit กับคิว |
| 4 | ทีมใหญ่ขึ้น / ภาระต่างกันมาก | ดึง module ที่มีขอบเขตชัดออกเป็น service ตามลำดับ: `media` (CPU หนัก) → `publishing` (เรียก API ภายนอก) → `analytics` (อ่านหนัก) โดยเปลี่ยน outbox relay จาก Asynq เป็น broker (เช่น NATS) และเปลี่ยน interface ภายในเป็น gRPC/HTTP ข้อมูลของแต่ละ module อยู่ใน schema ของตัวเองแล้วจึงย้ายได้ |

---

## Architecture Decision Records

ADR บันทึกการตัดสินใจที่ย้อนกลับยากหรือแตกต่างจาก MASTER_PROMPT ถ้าเปลี่ยนการตัดสินใจให้เพิ่ม ADR ใหม่ที่ "Supersedes" ของเดิม ห้ามแก้ของเดิมทิ้ง

| ADR | เรื่อง | สถานะ |
|---|---|---|
| [ADR-001](#adr-001-repository-layout-แบบ-go-idiomatic-แทน-appsapi-appsworker) | Repository layout แบบ Go idiomatic | Accepted ✅ |
| [ADR-002](#adr-002-modular-monolith-แยก-process-ตามบทบาท) | Modular monolith แยก process | Accepted ✅ |
| [ADR-003](#adr-003-postgresql-18-และ-uuidv7-จากฐานข้อมูล) | PostgreSQL 18 + `uuidv7()` | Accepted ✅ |
| [ADR-004](#adr-004-opaque-session-token-แทน-jwt) | Opaque session token แทน JWT | Accepted ✅ |
| [ADR-005](#adr-005-csrf-แบบ-hmac-ของ-session-token--origin-check) | CSRF แบบ HMAC + Origin check | Accepted ✅ |
| [ADR-006](#adr-006-argon2id-สำหรับรหัสผ่านและ-recovery-code) | argon2id | Accepted ✅ |
| [ADR-007](#adr-007-aes-256-gcm-keyring-พร้อม-key-id-และ-aad) | AES-256-GCM keyring + AAD | Accepted ✅ |
| [ADR-008](#adr-008-transactional-outbox--asynq-redis-เป็นแค่-transport) | Transactional outbox + Asynq | Accepted ✅ |
| [ADR-009](#adr-009-scheduler-หลาย-instance-ด้วย-postgresql-advisory-lock) | Scheduler + advisory lock | Accepted ✅ |
| [ADR-010](#adr-010-idempotency-store-ใน-postgresql) | Idempotency store ใน PostgreSQL | Accepted ✅ |
| [ADR-011](#adr-011-ไม่รับประกัน-exactly-once-ใช้-at-least-once--unknown--reconcile) | ไม่รับประกัน exactly-once | Accepted (บังคับใช้ใน outbox ✅, publishing ✅) |
| [ADR-012](#adr-012-super-admin-ไม่มีสิทธิ์เข้าถึงข้อมูล-tenant-โดยอัตโนมัติ) | Super admin ไม่มีสิทธิ์ tenant อัตโนมัติ | Accepted ✅ |
| [ADR-013](#adr-013-tenant-isolation-ด้วย-workspace_id--composite-fk--404) | Tenant isolation ด้วย composite FK + 404 | Accepted ✅ |
| [ADR-014](#adr-014-api-key--scopes--สิทธิ์สดของผู้สร้าง-และข้อจำกัด-ai-agent) | API key = scopes ∩ ผู้สร้าง, ข้อจำกัด AI agent | Accepted ✅ |
| [ADR-015](#adr-015-เวลาเก็บเป็น-utc-กฎเวลาใช้-iana-zone-ของแบรนด์) | UTC + IANA zone ของแบรนด์ | Accepted ✅ (กฎ scheduling ✅) |
| [ADR-016](#adr-016-mock-provider-ใช้-registry-flag-ไม่ใช่-build-tag) | Mock provider ด้วย registry flag | Accepted ✅ |
| [ADR-017](#adr-017-lock-ต่อ-social-account-ด้วย-lease-ใน-postgresql) | Lease lock ต่อ social account | Accepted ✅ |
| [ADR-018](#adr-018-oauth-21-authorization-server-ในตัวสำหรับ-mcp) | OAuth 2.1 AS ในตัวสำหรับ MCP | Accepted ✅ |
| [ADR-019](#adr-019-sqlc--goose-แบบ-embed-migration-ต้องย้อนกลับได้) | sqlc + goose embed | Accepted ✅ |
| [ADR-020](#adr-020-rate-limiter-แบบ-fail-open) | Rate limiter fail-open | Accepted ✅ |
| [ADR-021](#adr-021-oauth-access-token-แบบ-opaque) | OAuth access token แบบ opaque และกติกา refresh ที่เข้มกว่ามาตรฐาน | Accepted ✅ |
| [ADR-022](#adr-022-ผู้มีสิทธิ์เผยแพร่ไม่ต้องขออนุมัติ) | ผู้มีสิทธิ์เผยแพร่ไม่ต้องขออนุมัติ | Accepted ✅ |
| [ADR-023](#adr-023-โพสต์ที่โปรแกรมส่งด้วย-api-key-ธรรมดา-แบรนด์เลือกเองว่าอนุมัติไปเลยหรือรอคน) | โพสต์ที่โปรแกรมส่งด้วย API key: แบรนด์เลือกว่าอนุมัติไปเลยหรือรอคน | Accepted ✅ |
| [ADR-024](#adr-024-instagram-ผ่าน-buffer-เป็นช่องทางแยก) | Instagram ผ่าน Buffer เป็นช่องทางแยก (`buffer_ig`) | Accepted 🧪 |

### ADR-001: Repository layout แบบ Go idiomatic แทน /apps/api, /apps/worker

**สถานะ:** Accepted ✅ (2026-12-21)

- **Context:** MASTER_PROMPT §5 เสนอ `/apps/api`, `/apps/worker`, `/apps/scheduler`, `/apps/mcp-server` และ `/packages/{ui,sdk,types,config}` แต่อนุญาตให้ปรับตามหลักภาษา backend เป็น Go ซึ่งนิยม module เดียวที่มีหลาย binary ใน `cmd/` และ `internal/` ที่ compiler บังคับไม่ให้ภายนอก import
- **Decision:** ใช้ Go module เดียวที่ root (`go.mod`) มี `cmd/api`, `cmd/worker`, `cmd/scheduler`, `cmd/mcp-server` ใช้ `internal/` ร่วมกัน; `apps/web` คงเดิม; เลื่อน `/packages/*` จนกว่าจะมี consumer ตัวที่สอง (types สำหรับ web จะ generate จาก `api/openapi.yaml`)
- **Consequences:** build ครั้งเดียวได้ทุก binary และ Docker image เดียว 4 entrypoint, refactor ข้าม process ง่าย, ไม่ต้องดูแล `go.work`; แต่ CI ของ Go กับ web ต้องแยก job (ทำแล้วใน `.github/workflows/ci.yml`) และต้องอธิบายความต่างนี้ในเอกสาร (ตารางหัวข้อ 4.1)

### ADR-002: Modular monolith แยก process ตามบทบาท

**สถานะ:** Accepted ✅

- **Context:** MASTER_PROMPT §5 กำหนดให้เริ่มด้วย modular monolith และแยก worker/scheduler ออกจาก API เจ้าของเป็น solo developer มี VPS เครื่องเดียว
- **Decision:** โค้ดชุดเดียว แยก process api/worker/scheduler/(mcp-server) ตามบทบาท สื่อสารแบบ async ผ่าน outbox; module ภายในแยกตาม domain และมีกฎ dependency (หัวข้อ 4.3)
- **Consequences:** deploy/ดูแลง่าย, transaction ข้าม module ได้, ต้นทุนต่ำ; ต้องมีวินัยไม่ให้ module เรียกตารางของกันตรง ๆ (ยังมีข้อยกเว้น `workspace → auth` ที่ต้องแก้ก่อน Phase 2) และการแยกเป็น microservice ในอนาคตต้องทำตามเส้นทางในหัวข้อ 18

### ADR-003: PostgreSQL 18 และ uuidv7() จากฐานข้อมูล

**สถานะ:** Accepted ✅

- **Context:** MASTER_PROMPT §13 ให้ใช้ UUID หรือ UUIDv7 UUIDv7 เรียงตามเวลา ช่วยให้ B-tree index ไม่กระจัดกระจายและใช้เป็น cursor ได้ PostgreSQL 18 มี `uuidv7()` ในตัว
- **Decision:** ทุกตารางใช้ `uuid PRIMARY KEY DEFAULT uuidv7()` และ pin image `postgres:18-alpine`; ID ที่สร้างฝั่ง Go (เช่น request id) ใช้ `uuid.NewV7()`
- **Consequences:** ไม่ต้องใช้ extension, insert เรียงตามเวลา, audit log ใช้ `id < cursor` ทำ pagination ได้ (`internal/workspace/auditlog.go`); ต้องใช้ PostgreSQL ≥ 18 (managed DB บางเจ้าอาจยังไม่มี) และ UUIDv7 เปิดเผยเวลาสร้างโดยประมาณ ซึ่งยอมรับได้เพราะ ID ไม่ใช่ความลับ

### ADR-004: Opaque session token แทน JWT

**สถานะ:** Accepted ✅

- **Context:** ต้องมี device management, revoke ทันที, idle timeout และ "ออกจากระบบทุกอุปกรณ์" หลังเปลี่ยนรหัสผ่าน (§6.1)
- **Decision:** session token สุ่ม 32 bytes ใน cookie `ds_session` (HttpOnly, SameSite=Lax, Secure ใน production) เก็บใน DB เฉพาะ SHA-256; idle 7 วัน, absolute 30 วัน, touch ทุก 5 นาที; token ถูกหมุนหลังผ่าน MFA
- **Consequences:** revoke มีผลทันทีและแสดงรายการอุปกรณ์ได้, DB หลุดก็ใช้ token ไม่ได้; มี DB lookup ทุก request (index unique บน `token_hash`) ซึ่งรับได้ในขนาดระบบนี้ JWT จะใช้เฉพาะ access token ของ OAuth/MCP (ADR-018)

### ADR-005: CSRF แบบ HMAC ของ session token + Origin check

**สถานะ:** Accepted ✅

- **Context:** web กับ API อยู่ origin เดียวกันหลัง Caddy และใช้ cookie auth จึงต้องกัน CSRF โดยไม่อยากเก็บ state เพิ่ม
- **Decision:** CSRF token = base64url(HMAC-SHA256(key = session token, "dream-social csrf v1")) ส่งใน cookie `ds_csrf` ที่ JS อ่านได้ และต้อง echo ใน `X-CSRF-Token` สำหรับ POST/PATCH/PUT/DELETE; นอกจากนี้ถ้ามี header `Origin` ต้องตรงกับ `APP_URL` ไม่งั้น 403 `origin_mismatch`; request ที่ใช้ `Authorization: Bearer` (API key) ไม่ต้องใช้ CSRF
- **Consequences:** ไม่มี state เพิ่ม, token ผูกกับ session และหมุนตาม session, ปลอมไม่ได้ถ้าไม่มี HttpOnly cookie; ต้องให้ web ส่ง header ทุกครั้ง และ client ที่ไม่ส่ง `Origin` ยังต้องผ่านการตรวจ CSRF header (มี test `TestCSRFAndOriginProtection`)

### ADR-006: argon2id สำหรับรหัสผ่านและ recovery code

**สถานะ:** Accepted ✅

- **Context:** ต้องเก็บรหัสผ่านอย่างปลอดภัยบน VPS ขนาดเล็ก
- **Decision:** argon2id m=19 MiB, t=2, p=1, key 32 bytes, salt 16 bytes (ค่าขั้นต่ำของ OWASP) รูปแบบ PHC string; รหัสผ่าน 12-128 ตัวอักษร (นับ rune รองรับภาษาไทย) ห้ามเท่ากับ e-mail; rehash อัตโนมัติเมื่อพารามิเตอร์เก่ากว่า; ผู้ใช้ที่ไม่มีอยู่ก็เสียเวลาเท่ากัน (`BurnPasswordCheck`)
- **Consequences:** ต้านการ brute force ด้วย GPU ได้ดี, ปรับพารามิเตอร์ภายหลังได้; ใช้ RAM ~19 MiB ต่อการตรวจ จึงต้องมี rate limit ที่ login (มีแล้ว)

### ADR-007: AES-256-GCM keyring พร้อม key id และ AAD

**สถานะ:** Accepted ✅

- **Context:** ต้องเข้ารหัส social access token at rest (§14), TOTP secret, OAuth state และ e-mail ใน outbox และต้อง rotate key ได้
- **Decision:** `security.Keyring` อ่าน `ENCRYPTION_KEYS=v1:<b64>,v2:<b64>` และ `ENCRYPTION_ACTIVE_KEY`; ciphertext รูปแบบ `<keyID>:<base64(nonce|ct)>`; AAD ผูกกับเจ้าของ เช่น `user:<id>:totp`, `oauth:google`, `outbox:email.send` และ (Phase 3) `social_credential:<id>`
- **Consequences:** rotate ได้โดยไม่ downtime (key เก่ายังถอดได้, `NeedsRotation` บอกว่าต้อง re-encrypt), ciphertext ที่ถูกย้ายไปแถวอื่นถอดไม่ได้; key ต้องเก็บนอก DB และ backup แยก (ถ้าหาย ข้อมูลที่เข้ารหัสกู้ไม่ได้) ขั้นตอน rotate อยู่ใน [SECURITY.md](SECURITY.md#key-rotation)

### ADR-008: Transactional outbox + Asynq (Redis เป็นแค่ transport)

**สถานะ:** Accepted ✅

- **Context:** §6.7 ต้องมี persistent queue, transactional outbox และ "PostgreSQL เป็นแหล่งข้อมูลหลักของสถานะงาน ระบบต้องกู้คืนคิวได้เมื่อ Redis หรือ Worker restart"
- **Decision:** handler เขียน `outbox_events` ใน transaction เดียวกับข้อมูล; scheduler relay ด้วย `FOR UPDATE SKIP LOCKED` ไป Asynq โดยใช้ `TaskID = event id`; worker โหลด event จาก Postgres, ข้ามถ้า processed/dead, mark processed/dead; event ที่ dispatched ค้างเกิน 30 นาทีถูก re-queue
- **Consequences:** ไม่มี "dual write" ระหว่าง DB กับ Redis, Redis หายก็กู้ได้ (มี test และ smoke test), Asynq ให้ retry/scheduling/queue priority; latency เพิ่มสูงสุด ~2 วินาที (รอบ relay) และ handler ต้อง idempotent

### ADR-009: Scheduler หลาย instance ด้วย PostgreSQL advisory lock

**สถานะ:** Accepted ✅

- **Context:** ต้องรัน scheduler มากกว่าหนึ่งตัวเพื่อ availability โดยงานไม่ซ้ำ (critical scenario #13)
- **Decision:** ทุก tick ของแต่ละงานเรียก `pg_try_advisory_lock(fnv64("dream-social:"+name))` บน connection ที่ถือไว้ตลอดงาน ถ้าไม่ได้ lock ก็ข้าม; timeout ของงาน = 5 เท่าของ interval (อย่างน้อย 30 วินาที)
- **Consequences:** ไม่ต้องมี leader election หรือ Redis lock, lock หลุดเองเมื่อ connection ตาย; ใช้ connection 1 ตัวต่องานที่กำลังรัน และไม่เหมาะกับงานยาวหลายนาที (งานแบบนั้นใช้ lease ตาม ADR-017)

### ADR-010: Idempotency store ใน PostgreSQL

**สถานะ:** Accepted ✅

- **Context:** คำสั่งที่เปลี่ยนข้อมูลจาก UI/AI อาจถูกส่งซ้ำ (network retry, ผู้ใช้กดซ้ำ, MCP client ส่ง request ใหม่) §10 กำหนด idempotency
- **Decision:** middleware อ่าน `Idempotency-Key` (8-255 ตัว) บน POST/PATCH/PUT/DELETE ที่มี principal, scope ต่อ principal (`user:<id>` หรือ `key:<id>`), เก็บ SHA-256 ของ method+path+body, TTL 24 ชั่วโมง; replay = ผลเดิม + `Idempotent-Replayed: true`; body ต่าง = 422 `idempotency_key_reused`; ระหว่างทำ = 409 `idempotency_in_progress`; 5xx/429 ไม่ cache; response ที่ handler เรียก `idempotency.MarkSensitive` (API key token, TOTP secret, recovery codes) **ไม่ถูกเก็บ** และ replay ได้ 409 `idempotency_secret_not_replayable`
- **Consequences:** ทำงานถูกต้องแม้มีหลาย api instance และ Redis ล่ม, ไม่มี secret ค้างในตาราง; เพิ่ม write 2 ครั้งต่อ request ที่มี key; MCP จะใช้ตารางเดียวกันโดย scope `mcp:<client>:<user>` และ key จาก argument `idempotency_key`

### ADR-011: ไม่รับประกัน exactly-once ใช้ at-least-once + UNKNOWN + reconcile

**สถานะ:** Accepted (outbox ✅, publishing ✅)

- **Context:** §6.7 "ห้ามรับประกัน Exactly-once หาก Provider ไม่รองรับ" research พบว่ามีเพียง Threads (container id), X/Mastodon/LINE (idempotency header) ที่ dedupe ได้ แพลตฟอร์มอื่นไม่มี
- **Decision:** pipeline ภายในเป็น at-least-once และ handler idempotent; การโพสต์จริงใช้ write-ahead attempt, timeout หลังส่ง = `UNKNOWN`, reconcile ก่อน retry ทุกครั้ง, ใช้ idempotency key ของแพลตฟอร์มเมื่อมี
- **Consequences:** โอกาสโพสต์ซ้ำต่ำแต่ไม่เป็นศูนย์ UI ต้องสื่อสารตรงไปตรงมา และบางแพลตฟอร์มต้องให้คนยืนยันผล (TikTok `SELF_ONLY`, LinkedIn โพสต์ในนามบุคคล)

### ADR-012: Super admin ไม่มีสิทธิ์เข้าถึงข้อมูล tenant โดยอัตโนมัติ

**สถานะ:** Accepted ✅

- **Context:** §6.1 มี role Super Admin แต่ระบบต้องพร้อมเป็น SaaS (§15) และ least privilege (§14)
- **Decision:** `users.is_super_admin` ใช้กับงานระดับระบบเท่านั้น `workspace.Resolve` ไม่สนใจ flag นี้; ถ้าต้องเข้า workspace ของลูกค้าต้องเป็นสมาชิกแบบ explicit (break-glass ที่ถูก audit) ส่วนหน้าจัดการระดับระบบ (รายการ workspace, system settings) จะเพิ่มใน Phase 7/8 พร้อม audit
- **Consequences:** บัญชี super admin ที่ถูกขโมยไม่ได้สิทธิ์อ่านโพสต์/token ของทุกแบรนด์ทันที; ต้องมีขั้นตอน break-glass ที่เขียนไว้ (Phase 7) ตอนนี้ `ListAllWorkspaces` มีใน sqlc แต่ยังไม่มี endpoint ใช้

### ADR-013: Tenant isolation ด้วย workspace_id + composite FK + 404

**สถานะ:** Accepted ✅

- **Context:** §6.2 ทุกข้อมูลต้องแยกตาม workspace และ brand และห้ามเอาเนื้อหาของ แบรนด์ B ไปลง แบรนด์ A
- **Decision:** ทุกตาราง tenant มี `workspace_id`; ตารางที่ผูกแบรนด์อ้างอิง `brands (id, workspace_id)` แบบ composite FK; ทุก query ระบุ `workspace_id`; ทรัพยากรที่มองไม่เห็นตอบ 404 (ไม่ใช่ 403) เพื่อไม่ให้เดา id ได้; RLS เป็นทางเลือกในอนาคต
- **Consequences:** ข้อมูลข้าม tenant ผิดพลาดถูก DB ปฏิเสธแม้โค้ดมี bug, ทดสอบด้วย `TestTenantIsolation` และ `TestRBACAndBrandScopedMembers`; ต้องเพิ่ม `UNIQUE (id, workspace_id)` หรือ `(id, brand_id, workspace_id)` ในตารางแม่ที่ถูกอ้างอิง

### ADR-014: API key = scopes ∩ สิทธิ์สดของผู้สร้าง และข้อจำกัด AI agent

**สถานะ:** Accepted ✅

- **Context:** ต้องมี API key (§6.1) และ AI agent ห้ามอนุมัติงานตัวเองโดยค่าเริ่มต้น (§6.9)
- **Decision:** token `dsk_<prefix>_<secret>` เก็บแค่ SHA-256(secret); สิทธิ์จริงคำนวณทุก request = scopes ∩ สิทธิ์ปัจจุบันของผู้สร้าง และแบรนด์ = แบรนด์ของ key ∩ แบรนด์ของผู้สร้าง; key ตายเมื่อผู้สร้างถูกปิด; key ใช้ endpoint ทีม/role/API key/ความปลอดภัยบัญชีไม่ได้; key ที่ `is_ai_agent` ขอ scope `posts.approve`, `posts.publish`, `members.manage`, `roles.manage`, `api_keys.manage`, `workspace.delete`, `billing.manage` ไม่ได้
- **Consequences:** key ไม่มีวันมีสิทธิ์เกินคนสร้าง แม้คนสร้างถูกลดสิทธิ์ภายหลัง; ChatGPT ใช้ API key ไม่ได้ (ต้อง OAuth ตาม ADR-018) API key จึงใช้กับ REST API เท่านั้น MCP server ไม่รับ

### ADR-015: เวลาเก็บเป็น UTC กฎเวลาใช้ IANA zone ของแบรนด์

**สถานะ:** Accepted ✅ (scheduling rules ✅)

- **Context:** §6.5 เก็บ timestamp เป็น UTC แปลงตาม IANA เมื่อแสดงผล ผู้ใช้หลักอยู่ Asia/Bangkok แต่ต้องรองรับแบรนด์ในโซนอื่น
- **Decision:** คอลัมน์เวลาเป็น `timestamptz`, connection `timezone=UTC`, pgx scan เป็น UTC, API ส่ง RFC 3339 ลงท้าย `Z`; workspace/brand/user มีคอลัมน์ `timezone` (IANA ตรวจด้วย `time.LoadLocation`); กฎแบบนาฬิกาเก็บเป็นเวลาท้องถิ่น + zone และแปลงตอนคำนวณ
- **Consequences:** ไม่มีความกำกวมในฐานข้อมูล, client แสดงผลตามโซนผู้ใช้; ต้องฝัง tzdata ใน binary และมี test DST (TEST_PLAN)

### ADR-016: Mock provider ใช้ registry flag ไม่ใช่ build tag

**สถานะ:** Accepted ✅

- **Context:** กฎข้อ 6-7, 18: ห้าม mock data ใน production, แยก mock ออกจาก real ชัดเจน และห้ามโพสต์จริงโดยไม่ได้รับอนุญาต
- **Decision:** mock อยู่ `internal/social/mock`; registry จะไม่ register mock เมื่อ `APP_ENV=production` และ config ล้มถ้าเปิด mock ใน production; real adapter ส่งจริงได้เฉพาะเมื่อ `ALLOW_REAL_PUBLISHING=true` และบัญชีอยู่ `publish_mode=live`
- **Consequences:** binary เดียวทดสอบได้ทุก environment, ตรวจด้วย test ได้ว่า production เลือก mock ไม่ได้; build tag ถูกปฏิเสธเพราะทำให้ CI ต้อง build หลายแบบและพลาดง่าย

### ADR-017: Lock ต่อ social account ด้วย lease ใน PostgreSQL

**สถานะ:** Accepted ✅

- **Context:** §6.7 ต้องมี distributed lock; การโพสต์วิดีโออาจใช้เวลาหลายนาที advisory lock ต้องถือ connection ตลอด
- **Decision:** ตาราง `social_account_locks` (lease_until, holder, fencing_token) ต่ออายุทุก 30 วินาที หมดอายุใน 2 นาที; token refresh ใช้ `SELECT ... FOR UPDATE` บนแถว credential
- **Consequences:** ไม่ผูก connection, worker ตายแล้ว lock หลุดเอง, fencing token กันผลจาก worker เก่า; มี write เพิ่มเล็กน้อยระหว่างโพสต์

### ADR-018: OAuth 2.1 Authorization Server ในตัวสำหรับ MCP

**สถานะ:** Accepted ✅

- **Context:** ChatGPT ต้องใช้ OAuth 2.1 + PKCE S256 สำหรับข้อมูลผู้ใช้และ write tool และใช้ API key ไม่ได้ (docs/research/mcp.md)
- **Decision:** ทำ AS ใน `api` (ใช้ session login + 2FA เดิม) รองรับ CIMD เป็นหลัก DCR เป็นทางสำรอง, consent เลือก workspace/แบรนด์/scope, access token อายุสั้นแบบ JWT (ES256) มี `aud` = URL ของ MCP, refresh token แบบหมุน; MCP server เป็น resource server
- **Consequences:** ไม่ต้องพึ่ง IdP ภายนอกหรือบริการเสียเงิน, ควบคุม consent ได้เอง; ต้องดูแลความปลอดภัยของ AS เอง (PKCE, redirect URI exact match, `iss` parameter, rotation) ดู [MCP_SPECIFICATION.md](MCP_SPECIFICATION.md)

### ADR-019: sqlc + goose แบบ embed, migration ต้องย้อนกลับได้

**สถานะ:** Accepted ✅

- **Context:** MASTER_PROMPT กำหนด SQLC, pgx และ Goose; กฎข้อ 9 ทุก database change ต้องมี migration
- **Decision:** migration อยู่ `db/migrations` embed เข้า binary (`api migrate up|down|status`), ทุกไฟล์มี `-- +goose Down`; sqlc generate `internal/store` จาก `db/queries`; CI รัน `sqlc diff`
- **Consequences:** binary migrate ตัวเองได้ใน compose (`migrate` service), test `TestMigrationsRoundTrip` บังคับ down/up; ห้ามแก้ migration ที่ deploy แล้ว

### ADR-020: Rate limiter แบบ fail-open

**สถานะ:** Accepted ✅

- **Context:** rate limit เก็บใน Redis ถ้า Redis ล่มแล้ว fail-closed ทุกคนจะ login ไม่ได้
- **Decision:** ถ้า Redis error การตรวจ rate limit จะปล่อยผ่านและ log warning (`internal/auth/service.go:243`)
- **Consequences:** ระบบยังใช้งานได้ระหว่าง Redis ล่ม แต่ช่วงนั้นไม่มีการจำกัด brute force (argon2id ยังทำให้ช้า) ต้องมี alert เมื่อ Redis down (Phase 7)

### ADR-021: OAuth access token แบบ opaque

**สถานะ:** Accepted ✅ (แทนที่แบบ JWT ES256/JWKS และ `private_key_jwt` ที่ร่างไว้ใน [MCP_SPECIFICATION.md](MCP_SPECIFICATION.md))

- **Context:** ผู้ออก token และผู้ตรวจ token ใช้ฐานข้อมูลเดียวกัน และการถอนสิทธิ์แอป AI ต้องมีผลทันที JWT จะใช้ได้จนหมดอายุแม้ถอนสิทธิ์แล้ว และต้องดูแล signing key เพิ่ม
- **Decision:**
  - access/refresh token เป็นค่าสุ่ม เก็บเฉพาะ hash และตรวจกับฐานข้อมูลทุกครั้ง access token อายุ 1 ชั่วโมง refresh token เลื่อนได้ครั้งละ 30 วัน แต่ grant หนึ่งอยู่ได้ไม่เกิน 180 วันนับจากวันที่ผู้ใช้ยินยอม
  - client เป็นแบบ public (`none` + PKCE S256) เท่านั้น
  - ใช้ refresh token ซ้ำ รวมถึงการ refresh พร้อมกันสองครั้ง จะยกเลิกทั้ง grant
  - การขอ scope แคบลงตอน refresh มีผลถาวร ต่างจาก RFC 6749 §6 ที่ให้ขอกลับมาได้ภายในขอบเขตเดิม โดยยังเก็บ scope ที่ผู้ใช้ยินยอมไว้ใน `grant_scopes`
  - เปลี่ยนหรือรีเซ็ตรหัสผ่าน ปิด 2FA ระงับหรือลบสมาชิก จะยกเลิก grant ที่เกี่ยวข้องใน transaction เดียวกัน
- **Consequences:** ถอนสิทธิ์ได้ทันทีและไม่มี signing key ให้หมุน แลกกับการอ่านฐานข้อมูลหนึ่งครั้งต่อคำขอ client ที่ refresh ซ้อนกันต้องให้ผู้ใช้เชื่อมต่อใหม่ `/oauth/token` จำกัดอัตราตาม IP อย่างเดียว เพราะ `client_id` ผู้เรียกปลอมได้

### ADR-022: ผู้มีสิทธิ์เผยแพร่ไม่ต้องขออนุมัติ

**สถานะ:** Accepted ✅ (2026-12-28, เจ้าของโครงการกำหนด)

- **Context:** เดิมทุกโพสต์ต้องมีเวอร์ชันที่อนุมัติแล้วก่อนตั้งเวลาหรือเผยแพร่ ไม่ว่าใครเป็นคนกด คนที่มี `posts.publish` จึงต้องส่งขออนุมัติก่อนเสมอ และในแบรนด์ที่ตั้งให้คนอื่นเป็นผู้อนุมัติก็เผยแพร่งานของตัวเองไม่ได้
- **Decision:**
  - ผู้ที่มี `posts.publish` และเข้าถึงแบรนด์นั้นได้ ตั้งเวลาหรือเผยแพร่ได้ทันที คนอื่นทำตามนโยบายอนุมัติของแบรนด์เหมือนเดิม เซิร์ฟเวอร์เป็นผู้ตัดสิน (`approval.MayPublishDirectly`) หน้าเว็บแสดงตามสิทธิ์เดียวกัน
  - ปล่อยได้เฉพาะเวอร์ชันที่คนนั้นเห็น: คำขอต้องระบุ `version_id` ที่อยู่บนหน้าจอ ถ้ามีเวอร์ชันใหม่กว่าได้ 409 `version_conflict` ถ้าไม่ระบุก็ยังต้องมีการอนุมัติเหมือนเดิม (สคริปต์เดิมที่ใช้ API จึงไม่เริ่มเผยแพร่เองหลังอัปเดต)
  - ตัวส่งโพสต์ยังตรวจว่าเวอร์ชันถูกปล่อยแล้ว (`approved_version_id`) เหมือนเดิม การเผยแพร่โดยไม่ขออนุมัติจึงบันทึกเป็น `released` ในประวัติ พร้อมชื่อคน และ `without_approval` ใน audit log
  - AI agent และแอปที่ต่อผ่าน MCP ไม่ได้สิทธิ์นี้ แม้ผู้ใช้ให้ scope เผยแพร่ งานของ AI agent และ MCP client ต้องมีคนอนุมัติก่อน API key ธรรมดาทำได้เหมือนคน ยกเว้นในแบรนด์ที่เลือกให้สิ่งที่ key ส่งรอคน (ADR-023) และกฎอัตโนมัติยังทำตามนโยบายของแบรนด์
  - ชุดโพสต์ซ้ำจำสิทธิ์ของคนที่สั่งไว้ (`post_series.skips_approval`) เมื่อเขาระบุเวอร์ชันที่เห็น และตรวจซ้ำทุกครั้งที่สร้างสำเนา นี่คือการตัดสินใจของคนแบบเดียวกับการกดเผยแพร่ครั้งเดียว จึงใช้ได้กับข้อความที่ AI เขียนด้วยถ้าคนนั้นอ่านแล้วสั่งเอง ชุดที่ AI สั่งหรือเปลี่ยนเนื้อหายังขออนุมัติทุกครั้ง คนที่รับช่วงชุดต่อไม่ทำให้ชุดที่เคยขออนุมัติเลิกขอ บัญชีที่ถูกยกเลิกการเชื่อมต่อไปแล้วถูกตัดออกจากสำเนาถัดไปพร้อมรูปที่ทำไว้ให้บัญชีนั้น โดยไม่ขออนุมัติใหม่ เพราะบัญชีที่เหลือได้เนื้อหาตามที่คนสั่งอ่านแล้วทุกตัวอักษร เหมือนโพสต์เดี่ยวที่ตั้งเวลาไว้ และสำเนาใช้คำบรรยายรูปและค่า `utm_campaign` ของเวอร์ชันต้นทาง ไม่ใช่ของคลังสื่อหรือแคมเปญในวันนั้
  - ค่า `utm_campaign` ของแคมเปญเก็บไว้กับเวอร์ชัน (`post_versions.campaign_utm`) ลิงก์ที่ส่งจึงเป็นลิงก์ที่คนอ่านแล้ว แม้แก้แคมเปญหลังตั้งเวลา ค่าใหม่ใช้กับเนื้อหาที่บันทึกหลังจากนั้น ถ้าแคมเปญหรือวันหมดอายุของโพสต์ต้นทางเปลี่ยนหลังจากที่เขาสั่งไว้ สำเนาถัดไปขออนุมัติตามนโยบายของแบรนด์ ชุดที่มีอยู่ก่อน migration 00048 ยังขออนุมัติเหมือนเดิม
- **Consequences:** `require_different_approver` ไม่กั้นคนที่มี `posts.publish` ทีมที่ต้องการให้ทุกโพสต์มีคนที่สองตรวจ ต้องให้บทบาทที่ไม่มีสิทธิ์นี้ (เช่น Editor) โพสต์ที่ถูกปฏิเสธก็เผยแพร่ได้โดยผู้มีสิทธิ์ โดยหน้าเว็บเตือนก่อน

### ADR-023: โพสต์ที่โปรแกรมส่งด้วย API key ธรรมดา แบรนด์เลือกเองว่าอนุมัติไปเลยหรือรอคน

**สถานะ:** Accepted ✅ (2027-01-01, เจ้าของโครงการกำหนด) · ต่างจาก §6.9 ของ [master prompt](requirements/MASTER_PROMPT.md) ซึ่งไม่ได้แก้ไฟล์นั้น

- **Context:** เจ้าของโครงการเลือกว่าทีมที่ให้โปรแกรมส่งโพสต์ด้วย API key ต้องตัดสินได้เองต่อแบรนด์ ว่าให้ออกได้ทันที หรือให้ค้างไว้จนกว่าคนจะกดอนุมัติในระบบ และเมื่อเลือกรอ ต้องรอทุกโพสต์ที่ key ธรรมดาส่ง ไม่ว่าใครเป็นคนเขียน เพราะระบบบอกไม่ได้ว่าโปรแกรมใช้ AI เขียนหรือไม่ และ key ต้องข้ามหรืออนุมัติเองไม่ได้ (เดิม ADR-022 ให้ key ธรรมดาเผยแพร่ได้เฉพาะข้อความที่ AI ไม่ได้แตะ แต่ key ที่มี `posts.approve` กดอนุมัติข้อความนั้นเองได้)
- **Decision:**
  - นโยบายอนุมัติของแบรนด์มี `via_api_key`: `approve` (ค่าเริ่มต้น รวมถึงแบรนด์ที่ยังไม่เคยเลือก) หรือ `wait` เก็บใน `brands.approval_policy` คำขอแก้นโยบายที่ไม่ส่งค่านี้คงค่าเดิมไว้ เปลี่ยนได้เฉพาะคนที่ลงชื่อเข้าใช้ และบันทึกใน audit log
  - "API key ธรรมดา" คือ key ที่ไม่ได้ทำเครื่องหมายว่าเป็น AI agent ใช้ค่าของแบรนด์ ณ ตอนที่ทำ ไม่ใช่ค่าใน `policy_snapshot`
  - `approve`: key ที่มี `posts.publish` ตั้งเวลาหรือเผยแพร่ด้วย `version_id` ได้ คำขอส่งอนุมัติตามโหมดของแบรนด์ ยกเว้นข้อความของ AI (ที่ `PostTouchedByAI` พบ: AI agent, MCP client หรือกฎอัตโนมัติเขียน แก้ หรือส่ง รวมถึงสำเนาของโพสต์นั้น) ซึ่ง key แบบนี้ส่งโดยระบุ `version_id` หรือ `content_hash` แล้วได้รับอนุมัติทันที (`auto_approved` ไม่ใช่โดยคน) ไม่ว่าแบรนด์ใช้โหมดใด คำขอที่ไม่ระบุ และการแก้โพสต์แล้วระบบส่งใหม่เอง ตามโหมดของแบรนด์ (สคริปต์เดิมจึงไม่เริ่มปล่อยโพสต์เอง)
  - ผลที่ตามมาโดยตั้งใจของ `approve`: ในแบรนด์โหมด `manual` key เดียวกันส่งโพสต์ที่คนเขียนจะเข้า `PENDING_REVIEW` แต่ส่งข้อความของ AI จะได้อนุมัติทันที
  - `wait`: ไม่มีอะไรที่ key ทำแล้วปล่อยโพสต์ได้ การตั้งเวลา เข้าคิว ทำเป็นชุด เผยแพร่ และลองใหม่ต้องมีการอนุมัติ (409 `approval_required`) การส่งหรือแก้โดย key เข้า `PENDING_REVIEW` ทุกโหมด อย่างน้อย 1 ระดับ และ key อนุมัติโพสต์ใดของแบรนด์ไม่ได้ (403 `person_approval_required`) แม้คนเป็นผู้เขียนและส่ง AI agent และ MCP client ก็อนุมัติสิ่งที่ key สร้าง แก้ หรือส่ง (รวมถึงสำเนา) ไม่ได้ และการส่งซ้ำของ AI ไม่ทำให้โหมด `automatic` ปล่อยให้ การปฏิเสธและขอให้แก้ไม่เปลี่ยน เมื่อคนอนุมัติเวอร์ชันแล้ว key ตั้งเวลาหรือเผยแพร่เวอร์ชันนั้นได้ตามเดิม
  - ชุดโพสต์ซ้ำที่ key ธรรมดาสั่ง รับช่วง หรือเปลี่ยนเนื้อหา (`post_series.by_api_key`) ถามค่าของแบรนด์ทุกครั้งที่สร้างสำเนา สำเนาที่รออยู่ไม่ถูกปล่อยเมื่อเปลี่ยนกลับเป็น `approve`
  - กฎอัตโนมัติที่ key ธรรมดาสร้างหรือแก้ล่าสุด (`automations.by_api_key`) ขออนุมัติเมื่อแบรนด์เป็น `wait` และโพสต์ที่กฎแบบนั้นสร้างหรือแก้ (`posts.by_key_rule`) นับเป็นสิ่งที่ key ส่ง
  - คนในหน้าเว็บใช้กติกาเดิม กฎอัตโนมัติที่คนตั้ง TCAS และ key แบบ AI agent ใช้กติกาเดิม (ยกเว้นที่ AI agent อนุมัติสิ่งที่ key ธรรมดาส่งไม่ได้ขณะเป็น `wait`)
  - Migration 00051 เติม `by_api_key` ของชุดโพสต์ซ้ำและกฎอัตโนมัติจาก audit log และ `posts.by_key_rule` จากประวัติการรันของกฎ
- **Consequences (ข้อจำกัดที่ต้องรู้):**
  - ในแบรนด์ที่เป็น `approve` key ที่มีสิทธิ์เผยแพร่ส่งโพสต์ที่คนเคยปฏิเสธหรือยังรอตรวจออกได้ด้วย เหมือนที่ ADR-022 ยอมให้ทำ
  - เวอร์ชันที่อนุมัติไปแล้ว (รวมถึงโพสต์ที่ตั้งเวลาไว้) ยังถือว่าอนุมัติหลังเปลี่ยนเป็น `wait` และ key ยังตั้งเวลาหรือเผยแพร่เวอร์ชันนั้นได้ ไม่ว่าใครเป็นคนอนุมัติ
  - ชุดโพสต์ซ้ำที่ key สร้างจากข้อความของ AI ก่อนอัปเดตนี้ถูกบันทึกเป็น `made_by_ai` และยังขออนุมัติต่อไป แม้แบรนด์เป็น `approve`
  - ข้อมูลก่อนอัปเดตที่บันทึกถูกลบไปแล้ว (audit log ตามระยะเก็บรักษา) บอกไม่ได้ว่า key สร้าง ชุดโพสต์ซ้ำและกฎอัตโนมัตินั้นจึงถูกนับว่าคนสร้าง ควรให้คนเปิดแก้และบันทึกใหม่ หรือตรวจรายการเมื่อเปลี่ยนแบรนด์เป็น `wait`
  - กฎอัตโนมัติที่คนตั้งยังทำตามนโยบายของแบรนด์ แม้สิ่งที่จุดกฎเป็นบทความที่ key ธรรมดานำเข้า (`/articles/import`) ในแบรนด์ที่กฎนั้นอนุมัติเอง โพสต์จึงออกได้โดยไม่มีคนอนุมัติ

### ADR-024: Instagram ผ่าน Buffer เป็นช่องทางแยก

**สถานะ:** Accepted 🧪 (2027-01-01, ทดสอบกับ fake server เท่านั้น ยังไม่เคยลองกับ key จริง)

- **Context:** บางคนใช้แอป Meta ของตัวเองไม่ได้ แต่มี Buffer ที่เชื่อม Instagram ไว้แล้ว Buffer มี API ที่ใช้ personal API key และอัปโหลดไฟล์ได้ แต่ไม่มี idempotency key และไม่บอกว่า key มีสิทธิ์อะไร
- **Decision:**
  - `buffer_ig` เป็น provider ของตัวเอง ไม่ใช่ตัวเลือกของ `instagram` กฎที่เป็นของเครือข่าย (ความยาว สื่อ hashtag รูปแบบ `utm_source` ข้อความเตือน AI) ใช้ `social.Network(provider)`; สิ่งที่เป็นของช่องทาง (credential, capability, ข้อความเฉพาะแพลตฟอร์ม, กฎอัตโนมัติ) ใช้ชื่อ provider
  - เชื่อมด้วย API key ที่ผู้ใช้พิมพ์เอง เก็บเข้ารหัส (`auth_type = api_key`) ไม่มี app key ของระบบ
  - ตรวจสิทธิ์ของ key ด้วยคำขอที่สร้างอะไรไม่ได้ และปฏิเสธเฉพาะเมื่อได้ `INSUFFICIENT_SCOPE` ชัดเจน เพราะเอกสารไม่บอกลำดับการตรวจของ Buffer คำตอบอื่นปล่อยผ่าน สิทธิ์ที่ขาดจะแสดงตอนโพสต์ครั้งแรก
  - ผู้เผยแพร่ตามเวลายังเป็น Dream Social (`createPost` แบบ `shareNow`) เพื่อให้การหยุดคิว การอนุมัติ และสถานะอยู่ที่เดียว
  - กันโพสต์ซ้ำ: อัปโหลดไฟล์ใหม่สำหรับ `createPost` แต่ละครั้ง ถ้าคำตอบหาย โพสต์จะนับว่าเป็นของเราเมื่อ channel, รายการ asset id และข้อความที่ส่งตรงกันครบ สร้างห่างจากเวลาที่ส่งไม่เกิน 5 นาที และพบโพสต์เดียว ถ้า id ของโพสต์นั้นเป็นของ target อื่นแล้ว หรือมี target อื่นใน workspace ที่เคยส่งคำขอเดียวกัน (แม้ target นั้นจะมีโพสต์ของตัวเองแล้ว) engine จะตั้งเป็น `unknown` ให้คนตัดสิน (ยังไม่มีใครพิสูจน์ว่า Buffer ให้ asset id ต่างกันทุกครั้ง) `Publish` ค้นก่อนเสมอ คำตอบที่พิสูจน์ว่าไม่ได้สร้างอะไรเป็นรายการปิด ที่เหลือเป็น `unknown` และการส่งอีกครั้งต้องมีคนสั่ง `Reconcile` ไม่เคยตอบว่า "ไม่มีโพสต์" เมื่อไม่มี post id
  - `draft`, `needs_approval` และ reminder เป็น `unknown` ไม่ใช่ `failed` เพราะยังออกได้ ถ้าบอกว่าล้มเหลวคนจะแก้แล้วส่งใหม่จนออกสองชิ้น
  - `INSUFFICIENT_SCOPE` จาก `createPost` นับว่าไม่ได้สร้างอะไร; `UnauthorizedError` แปลว่า key ถูกปฏิเสธ; ครบ daily limit หรือ `LimitReachedError` เป็น `failed` ไม่ลองใหม่เอง
  - ไม่มี first comment ในรุ่นนี้ (เจ้าของตัดสินใจ: แพ็กเกจ Free ของ Buffer ไม่มี และ API ไม่บอกว่าคอมเมนต์ขึ้นแล้วหรือไม่) โพสต์ที่มีคอมเมนต์แรกถูกปฏิเสธก่อนเผยแพร่ ไม่ตัดทิ้งเงียบ ๆ; ไม่มี analytics, แก้ไข หรือลบ (แสดงเหตุผลใน capability matrix)
  - บัญชี Instagram ส่วนตัวแสดงในรายการตอนเชื่อมแต่เลือกไม่ได้ พร้อมเหตุผล (Buffer ส่งได้แค่การแจ้งเตือนไปที่โทรศัพท์) server ปฏิเสธทั้งตอนเชื่อม (`buffer_personal_profile`) และตอนเผยแพร่ ถ้าบัญชีที่เชื่อมแล้วเปลี่ยนเป็นส่วนตัว
  - เก็บ id ของบัญชีบนเครือข่าย (`social_accounts.network_account_id`) เพื่อเตือนเมื่อบัญชีเดียวกันถูกเลือกทั้งแบบตรงและผ่าน Buffer
- **Consequences:** เนื้อหาและสื่อผ่านและค้างอยู่บนเซิร์ฟเวอร์ของ Buffer; โควตาของแพ็กเกจ Free (600 คำขอต่อวัน) จำกัดจำนวนโพสต์ จึงถามสถานะห่าง ๆ; บางกรณีต้องให้คนยืนยันผลแทนการลองใหม่เอง
