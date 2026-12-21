# CHANGELOG

รูปแบบตาม [Keep a Changelog](https://keepachangelog.com/) · เวอร์ชันตาม SemVer (ยังไม่ออก release)

## [Unreleased]

### Added — Phase 0 (เอกสาร)
- Requirement ต้นฉบับ `docs/requirements/MASTER_PROMPT.md` และผลตรวจ Official API ใน `docs/research/` (Meta, X/TikTok/YouTube/LinkedIn/Pinterest, LINE/GBP/Bluesky/Mastodon, MCP) ณ 2026-12-21
- `SOCIAL_API_MATRIX.md` (13 แพลตฟอร์ม × 18 ความสามารถ + YAML สำหรับ UI), `COST_ESTIMATION.md`
- `PROJECT_OVERVIEW`, `PRD`, `BUSINESS_REQUIREMENTS`, `FUNCTIONAL_REQUIREMENTS`, `NON_FUNCTIONAL_REQUIREMENTS`, `requirements/USER_FLOWS`
- `ARCHITECTURE` (Mermaid + ADR), `DATABASE_SCHEMA` (ER), `API_SPECIFICATION` + `api/openapi.yaml` (OpenAPI 3.1), `MCP_SPECIFICATION` (44 tools), `SECURITY`, `TEST_PLAN`, `DEPLOYMENT`, `ROADMAP`, `TASKS`, `PROGRESS`

### Added — Phase 1 (Foundation)
- Go modular monolith: `cmd/api` (serve/migrate/bootstrap/healthcheck), `cmd/worker`, `cmd/scheduler`, `cmd/mcp-server` (stub)
- PostgreSQL 18 schema (UUIDv7) ผ่าน Goose + sqlc: users, sessions, workspaces, members, brands, websites, roles/permissions, invitations, api_keys, audit_logs, idempotency_keys, outbox_events, system_settings
- Auth: password (argon2id), session cookie + HMAC CSRF + Origin check, TOTP 2FA + recovery codes, password reset, Google OIDC, device/session management, rate limiting, security notification e-mails (ไทย/อังกฤษ)
- RBAC: 30 permissions, 9 system roles, custom roles, brand-scoped members, anti-escalation, last-owner guard
- API keys (scope ∩ สิทธิ์ผู้สร้าง, จำกัดแบรนด์, AI agent ห้าม approve/publish)
- Idempotency-Key, transactional outbox → Asynq, advisory-lock scheduler, retention cleanup, Prometheus metrics, health/readiness, slog redaction
- AES-256-GCM keyring with rotation for secrets at rest
- `internal/social` capability matrix loader (validated)
- Next.js 16 dashboard: login/MFA/reset/invite/register, 20 เมนู, Dashboard, Brands, Team (members/invitations/roles), API & MCP, Activity, Settings (profile/security/workspace), Light/Dark, Thai-first i18n
- Docker (distroless), docker-compose (postgres, redis, migrate, api, worker, scheduler, web, caddy), Caddyfile, GitHub Actions CI, Dependabot
- Smoke scripts: `scripts/smoke/recovery.sh`, `scripts/smoke/web-e2e.js`
- `make seed-test-users` (`scripts/dev/seed-test-users.mjs`): ผู้ใช้ทดสอบ 10 คนครบทุกบทบาท + brand-scoped + 2FA + ต่าง Workspace + AI-agent API key ผ่าน flow เชิญจริง

### Fixed (ระหว่างการทดสอบ)
- Outbox ใช้นาฬิกาของ DB สำหรับ event ทันที (แก้ clock skew)
- Timestamp ใน API เป็น UTC เสมอ
- Idempotency store ไม่เก็บ response ที่มี secret (API key token, TOTP secret, recovery codes)
- ตัวอักษรย่อ avatar ของชื่อภาษาไทยข้ามสระนำ (เ แ โ ใ ไ)
- กู้คืน `docs/ARCHITECTURE.md` (1,093 บรรทัด), `docs/TEST_PLAN.md` (513) และ `docs/FUNCTIONAL_REQUIREMENTS.md` (4,685; FR 442 ข้อครบ) ที่ถูกตัดท้ายใน commit แรก — สาเหตุ: การแก้ไขแบบอ่านทั้งไฟล์แล้วเขียนทับ โดยการอ่านถูกจำกัดจำนวนบรรทัด; ตรวจซ้ำด้วย mermaid parser (52 แผนภาพผ่าน) และตรวจลิงก์ภายในทั้งหมด
- `.env.example`: ใส่เครื่องหมายคำพูดให้ค่าที่มีช่องว่าง (`MAIL_FROM`, `BOOTSTRAP_WORKSPACE`) — เดิม `make run-api` ที่ `source .env` จะ error (พบจากการ run จริง)

### Security
- ไม่มี production credential ใน repo/test; integration test ยอมเฉพาะ DB บน loopback
