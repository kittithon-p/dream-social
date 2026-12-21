# PROGRESS — ความคืบหน้าโครงการ Dream Social

อ่านไฟล์นี้ต่อจาก [AGENTS.md](AGENTS.md) ทุกครั้งที่เริ่ม Session ใหม่ · อัปเดตล่าสุด: 2026-12-21 (Asia/Bangkok)

## สถานะปัจจุบัน

| Phase | สถานะ | หมายเหตุ |
|---|---|---|
| Phase 0 — Discovery & Planning | ✅ เสร็จ | เอกสารครบตาม §18 + research จาก Official docs |
| Phase 1 — Foundation | ✅ เสร็จ | Backend + Dashboard ผ่าน build/lint/test + E2E จริง |
| Phase 2 — Core Publishing | ⏳ ถัดไป | ดู [TASKS.md](TASKS.md) P2-01… |

## ผลการทดสอบจริง (2026-12-21)

| ชุดทดสอบ | คำสั่ง | ผล |
|---|---|---|
| Go unit + PostgreSQL integration (race detector) | `make test` | ✅ 55 test functions ใน 15 packages ผ่านทั้งหมด |
| Go lint | `go vet ./...` + `golangci-lint run` (gosec, errorlint, noctx, …) | ✅ 0 issues |
| API contract | `TestOpenAPICoversEveryRoute` | ✅ 53 operations ใน OpenAPI 3.1 ตรงกับ router |
| Migration ย้อนกลับได้ | `TestMigrationsRoundTrip` | ✅ |
| Web lint / typecheck / unit / build | `npm run lint && npm run typecheck && npm test && npm run build` | ✅ 76 tests, build 31 routes (standalone) |
| Docker image (Go) | `docker build .` | ✅ distroless non-root ~78 MB |
| Docker image (web) | `docker build --build-arg API_ORIGIN=http://api:8080 apps/web` | ✅ node:24-alpine standalone non-root (296 MB) |
| Compose config | `docker compose config` | ✅ |
| Smoke: binaries จริง + Postgres + Redis + Mailpit | migrate → bootstrap → login → invite → forgot | ✅ อีเมลภาษาไทยถึง Mailpit ผ่าน outbox → worker |
| Recovery: Redis FLUSHALL ขณะ worker ดับ + worker SIGKILL | `scripts/smoke/recovery.sh` | ✅ PASS ส่งครบ ไม่ซ้ำ (2/2, 3/3) |
| Browser E2E (Chromium) web standalone + API จริง | `scripts/smoke/web-e2e.js` | ✅ redirect→login→brands→สร้างแบรนด์ (ภาษาไทย)→roles→activity→logout, ไม่มี JS error |

## Acceptance criteria Phase 1 ที่ผ่านจริง

นับจาก [TASKS.md](TASKS.md) P1-01 ถึง P1-20: **19/20 ผ่าน (95%)** — P1-10 Google OAuth เขียนโค้ดและผ่าน unit-level แล้วแต่ 🔑 ยังไม่ได้ทดสอบกับ Google จริงเพราะต้องมี `GOOGLE_CLIENT_ID/SECRET`

| กลุ่ม | ผ่าน |
|---|---|
| Authentication (password, session, CSRF, 2FA, reset, devices, rate limit) | 7/7 |
| Google OAuth | 0/1 🔑 |
| Workspace/Brand/Website + tenant & brand isolation | 3/3 |
| RBAC + custom roles + invitations + API keys + audit | 4/4 |
| Infrastructure (repo/CI/Docker, config, DB, Redis, idempotency, outbox/worker/scheduler, observability) | 4/4 |
| Dashboard layout + Phase 1 pages | 1/1 |

## ความคืบหน้าทั้งโครงการ

วัดจากงานใน TASKS.md ที่มี acceptance criteria: Phase 0 9/9, Phase 1 19/20, Phase 2–8 0/~40 → **ประมาณ 40% ของงานที่วางแผนไว้ (28/69)** — ส่วนที่เหลือคือฟีเจอร์หลักของผลิตภัณฑ์ (โพสต์, เผยแพร่จริง, MCP, AI, Analytics)

## แยกสถานะ: เสร็จจริง / จำลอง / รอ Credential

| ประเภท | รายการ |
|---|---|
| ✅ เสร็จและทดสอบแล้ว | Auth ทั้งหมดยกเว้น Google, Workspace/Brand/Team/Roles/API keys/Audit, Outbox/Worker/Scheduler, Dashboard Phase 1, Capability matrix (`internal/social`) |
| 🧪 จำลอง | Mailpit แทน SMTP จริงในการทดสอบ; ยังไม่มี Mock social provider (มาใน Phase 2) |
| 🔑 รอ Credential/การอนุมัติ | Google OAuth client, SMTP production (Amazon SES), Meta App + App Review, X API credits, TikTok audit, YouTube OAuth verification, LINE OA plan, GBP/LinkedIn API access, AI API keys, S3 credentials ของ bucket `dream-social-media` |
| ⏳ ยังไม่เริ่ม | Phase 2–8 |

## Blockers / สิ่งที่ต้องให้เจ้าของตัดสินใจ

1. แพลตฟอร์มที่ต้องมีตอน Launch (แนะนำ FB Pages + IG + Threads ก่อน เพราะฟรีและครอบคลุม) — TikTok อาจไม่ผ่าน audit สำหรับเครื่องมือใช้ภายในทีม
2. ซื้อ X API credits หรือไม่ (pay-per-use: $0.015/โพสต์, $0.20 ถ้ามีลิงก์)
3. แพ็กเกจ LINE OA (คิดตามจำนวนผู้รับต่อข้อความ)
4. ใช้ Meta App ของตัวเองต่อการติดตั้ง (แนะนำ) และเริ่ม Business Verification
5. ผู้ให้บริการอีเมล production (Amazon SES / SMTP เดิม) และ S3 region ของ bucket

## Session log

### 2026-12-21 — Phase 0 + Phase 1

- สร้าง repo `dream-social` ใหม่, บันทึก Requirement ต้นฉบับ, research Official API 13 แพลตฟอร์ม + MCP
- Backend Go (chi, pgx, sqlc, goose, asynq) + Next.js dashboard + เอกสาร §18 ครบ
- Bug ที่พบและแก้ระหว่างทดสอบ: clock skew ระหว่างแอปกับ DB ทำให้ outbox event ถูกหน่วง (ใช้ `now()` ของ DB), timestamp ออกเป็น +07:00 (บังคับ UTC), idempotency store เก็บ API key token (ไม่เก็บ secret อีกต่อไป), ตัวอักษรย่อชื่อภาษาไทยแสดงสระนำ (ใช้ Intl.Segmenter), invitation accept ของผู้ใช้เดิมที่ไม่ได้ login
- Architecture review พบและแก้: สมาชิกที่จำกัดแบรนด์ยังลบสมาชิกได้ (แก้ + test), Caddy ไม่เชื่อ Cloudflare ranges (แก้ + `caddy validate`), `go test ./...` เดินเข้า node_modules (แก้ Makefile/CI), test advisory lock เปราะ (เขียนใหม่ให้ deterministic, รัน 10 รอบผ่าน), เพิ่ม test ที่ขาด 4 ชุด
- ถัดไป: Phase 2 เริ่มที่ P2-01 (migration posts/targets/social_accounts) และ P2-02 (provider interface + mock)
