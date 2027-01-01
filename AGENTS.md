# AGENTS.md — คู่มือสำหรับ AI Agent ที่ทำงานใน Repository นี้

อ่านไฟล์นี้และ [PROGRESS.md](PROGRESS.md) ก่อนเริ่มทุก Session (กฎข้อ 21) จากนั้นเปิด [TASKS.md](TASKS.md) เพื่อเลือกงานถัดไป
Requirement ต้นฉบับอยู่ที่ [docs/requirements/MASTER_PROMPT.md](docs/requirements/MASTER_PROMPT.md) — ถ้าเอกสารอื่นขัดกับไฟล์นั้น ให้ยึดไฟล์นั้นและบันทึกความต่างไว้ใน ADR ของ [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)

## ภาษา

- เอกสารอธิบาย: ภาษาไทย
- Source code, identifier, commit message, technical comment: ภาษาอังกฤษ

## โครงสร้าง

| Path | หน้าที่ |
|---|---|
| `cmd/api` | REST API + `migrate` + `bootstrap` + `users` + `keys rotate` + `plans` + `healthcheck` |
| `cmd/worker` | ประมวลผลงานจาก Asynq (Redis) |
| `cmd/scheduler` | Outbox relay, งานตามรอบ, retention (ใช้ advisory lock) |
| `cmd/mcp-server` | MCP Server (Streamable HTTP, OAuth 2.1 เท่านั้น ไม่รับ API key) |
| `internal/<module>` | Domain module เช่น `auth`, `workspace`, `posts`, `publishing`, `scheduling`, `social`, `media`, `mcpserver`, `events`, `branding`, `plans` |
| `internal/platform/*` | Infrastructure ที่ใช้ร่วม: db, httpx, security, safehttp, storage, ratelimit, mail, idempotency, metrics, tracing, health, logging |
| `internal/store` | **Generated** โดย sqlc จาก `db/queries` — ห้ามแก้มือ |
| `db/migrations` | Goose migrations (embed เข้า binary) |
| `api/openapi.yaml` | สัญญา REST API (OpenAPI 3.1) — มี contract test ผูกกับ router |
| `apps/web` | Next.js dashboard |
| `docs/` | เอกสารทั้งหมด (ดูแผนที่ใน [docs/PROJECT_OVERVIEW.md](docs/PROJECT_OVERVIEW.md)) |

ระบบเป็นของกลางสำหรับใครก็ได้: ห้ามสมมติแบรนด์ ประเทศ หรือภาษา ข้อความที่ผู้ใช้เห็นต้องเป็น code ที่มีคำแปลใน `apps/web/i18n` ([docs/TRANSLATING.md](docs/TRANSLATING.md)) และชื่อผลิตภัณฑ์เขียนเป็น `{app}` ([docs/WHITE_LABEL.md](docs/WHITE_LABEL.md))

## คำสั่งที่ต้องรู้

```bash
make test          # Go tests ทั้งหมด (สร้าง PostgreSQL ชั่วคราวที่ 127.0.0.1:55432 ให้อัตโนมัติ)
make lint          # go vet + golangci-lint
make sqlc          # สร้าง internal/store ใหม่หลังแก้ db/queries หรือ migration
make web-check     # lint + typecheck + test + build ของ apps/web
make dev-up        # postgres + redis + mailpit สำหรับพัฒนา
```

## กฎการทำงาน (บังคับ)

1. ทุก Database change ต้องเป็น migration ใหม่ใน `db/migrations` (ห้ามแก้ migration ที่ deploy แล้ว) และต้องมี `-- +goose Down` ที่ย้อนกลับได้ (`TestMigrationsRoundTrip` ตรวจ)
2. ทุก endpoint ใหม่ต้องเพิ่มใน `api/openapi.yaml` — `TestOpenAPICoversEveryRoute` จะ fail ถ้าไม่ตรงกัน
3. ทุก handler ใน workspace ต้องผ่าน `workspace.Resolve` + `Require(perm)` และ query ต้องมี `workspace_id` เสมอ; ข้อมูลของแบรนด์ต้องผ่าน `Access.CanAccessBrand` (ตอบ 404 ไม่ใช่ 403)
4. ห้ามให้ใครมอบสิทธิ์ที่ตัวเองไม่มี (`Access.Covers`) และ AI Agent ห้ามได้ `posts.approve` / `posts.publish` โดยค่าเริ่มต้น; คนที่มี `posts.publish` และ API key ที่ไม่ใช่ AI agent เผยแพร่ได้โดยไม่ต้องขออนุมัติ (ยกเว้นในแบรนด์ที่ตั้ง `via_api_key = wait` ซึ่ง key ปล่อยโพสต์เองไม่ได้เลย) ตรวจที่ `approval.MayPublishDirectly` เท่านั้น (ADR-022, ADR-023)
5. การเปลี่ยนข้อมูลต้องอยู่ใน transaction เดียวกับ `audit.Record(...)`; งานเบื้องหลังต้องผ่าน `outbox.Enqueue` ใน transaction เดียวกัน (ห้ามเรียก Redis ตรงจาก handler)
6. Secret ที่ต้องเก็บ (token, TOTP, credential) ต้องเข้ารหัสด้วย `security.Keyring` พร้อม AAD ที่ผูกกับเจ้าของ; ห้าม log ค่า secret (logger redact ตามชื่อ key แต่ห้ามพึ่งอย่างเดียว)
7. ห้ามใช้ Production credential ใน test; integration test ใช้ `testdb.New(t)` ซึ่งยอมเฉพาะ loopback
8. ห้ามโพสต์ลง Social Media จริง, ห้าม deploy production, ห้ามเปิดบริการเสียเงิน โดยไม่ได้รับอนุญาตจากเจ้าของ
9. ห้ามสร้าง endpoint ของ third-party ขึ้นเอง — ข้อมูล API ต้องอ้างอิง [docs/SOCIAL_API_MATRIX.md](docs/SOCIAL_API_MATRIX.md) และ `docs/research/*` (ตรวจสอบจาก official docs)
10. ก่อนรายงานว่าเสร็จ: `make lint test web-check` ต้องผ่าน และอัปเดต [TASKS.md](TASKS.md) + [PROGRESS.md](PROGRESS.md) + [CHANGELOG.md](CHANGELOG.md)
11. แยกสถานะให้ชัด: ✅ ทำเสร็จและมี test, 🧪 Mock/จำลอง, ⏳ วางแผน, 🔑 รอ Credential/การอนุมัติ

## graphify

Workspace แม่ (`../`) มี knowledge graph ที่ `graphify-out/` ของ repo อื่น ๆ ของเจ้าของ ถ้าต้องสำรวจโค้ด repo เหล่านั้น ให้เรียก `graphify query "<question>"` ก่อน grep (ดู `../AGENTS.md`) หลังแก้โค้ดใน workspace แม่ให้รัน `graphify update .`
