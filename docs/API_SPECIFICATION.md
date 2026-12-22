# API_SPECIFICATION — Dream Social REST API

สัญญาที่เป็นทางการ (source of truth) คือ [`api/openapi.yaml`](../api/openapi.yaml) (OpenAPI 3.1) ซึ่ง API เสิร์ฟที่ `GET /api/openapi.yaml` และมี contract test `TestOpenAPICoversEveryRoute` ตรวจว่า route ใน router กับเอกสารตรงกันทุกตัว เอกสารนี้อธิบายหลักการและสรุป endpoint เป็นภาษาไทย

## หลักการทั่วไป

| หัวข้อ | กติกา |
|---|---|
| Base path | `/api/v1` (เวอร์ชันหลักอยู่ใน path; เปลี่ยนแบบ breaking = `/api/v2`) |
| รูปแบบข้อมูล | JSON UTF-8; request body ต้องเป็น object เดียว, field ที่ไม่รู้จักถูกปฏิเสธ (`400 invalid_json`), ขนาดสูงสุด 1 MiB |
| Response สำเร็จ | `{"data": ...}`; รายการแบบ cursor: `{"data": [...], "next_cursor": "<uuid>"\|null}` |
| Error | `{"error": {"code", "message", "details"?}, "request_id"}` — `code` คงที่ ใช้แปลภาษาฝั่งเว็บ; `details` คือ field → ข้อความ (ชื่อ field ตาม JSON, ซ้อนด้วยจุด เช่น `ai_settings.model`) |
| เวลา | RFC 3339 UTC (`...Z`) เสมอ; ฝั่ง client แปลงตาม IANA timezone ของผู้ใช้ (ไม่มีการสมมติเขตเวลา: ค่าเริ่มต้น `UTC`; เวลาโพสต์ประจำและกฎใช้เขตเวลาของแบรนด์) |
| ID | UUIDv7 (เรียงตามเวลา ใช้เป็น cursor ได้) |
| Request ID | ส่ง `X-Request-ID` มาได้ (รูปแบบ `[A-Za-z0-9._-]{1,64}`) ไม่เช่นนั้นระบบสร้างให้; ตอบกลับใน header และใน error body |
| Idempotency | `Idempotency-Key` (8–255 ตัวอักษร) บน POST/PATCH/PUT/DELETE: ส่งซ้ำด้วย body เดิม → ได้ response เดิม + `Idempotent-Replayed: true`; body ต่าง → `422 idempotency_key_reused`; ขณะคำขอแรกยังทำงาน → `409 idempotency_in_progress`; เก็บ 24 ชม.; 5xx/429 ไม่ถูกจำ |
| Rate limit | `429 rate_limited` + `Retry-After` (วินาที) |
| ไม่พบ/ไม่มีสิทธิ์เห็น | ทรัพยากรของ tenant/แบรนด์อื่นตอบ `404` เหมือนไม่มีอยู่ (ป้องกันการเดา id) |

## Authentication

| วิธี | ใช้กับ | รายละเอียด |
|---|---|---|
| Session cookie | Dashboard | `ds_session` (HttpOnly, SameSite=Lax, Secure ใน production) อายุสูงสุด 30 วัน, idle 7 วัน |
| CSRF | Dashboard | unsafe method ต้องส่ง `X-CSRF-Token` = ค่า cookie `ds_csrf` (HMAC ของ session token) และถ้ามี `Origin` ต้องตรงกับ `APP_URL` |
| API Key | Integration / AI Agent | `Authorization: Bearer dsk_<prefix>_<secret>`; ใช้ได้เฉพาะ Workspace ของ key; สิทธิ์ = scopes ∩ สิทธิ์ปัจจุบันของผู้สร้าง; endpoint จัดการทีม/role/key/ความปลอดภัยบัญชีใช้ไม่ได้ (`403 session_required`) |
| MCP OAuth 2.1 | ผู้ช่วย AI ผ่าน MCP | ✅ authorization server ในตัว (PKCE, consent เลือกแบรนด์และ scope) — ดู [MCP_SPECIFICATION.md](MCP_SPECIFICATION.md) |

## Authorization

ทุก endpoint ใต้ `/workspaces/{workspaceID}` ผ่าน `workspace.Resolve` ซึ่งคำนวณ `Access` (role permissions + ขอบเขตแบรนด์) แล้วตรวจ permission ราย endpoint (ใน OpenAPI ระบุด้วย `x-permission`; endpoint ที่ API key ใช้ไม่ได้ระบุ `x-session-only: true`) รายการ permission 30 ตัวและ 9 system roles อยู่ใน `db/migrations/00002_rbac_seed.sql` และ `internal/rbac/catalog.go` (มี test ตรวจว่าตรงกัน)

## กลุ่มของ endpoint

`api/openapi.yaml` มี 214 operation แบ่งตาม tag ดังนี้ รายละเอียด body และ response อยู่ในไฟล์สัญญา และ `TestQA` เรียกทุก operation ตรวจกับ schema

| Tag | ครอบคลุม |
|---|---|
| system, auth, me | สุขภาพระบบ, เอกสาร API, สมัคร/เข้าสู่ระบบ/2FA, โปรไฟล์และอุปกรณ์ |
| workspaces, team, brands, api-keys, audit | ทีม, role, แบรนด์และเว็บไซต์, API key, activity log |
| social-accounts | เชื่อมบัญชี (OAuth/token), capability ของแต่ละแพลตฟอร์ม, โหมดเผยแพร่ |
| posts, scheduling, approvals, campaigns | โพสต์และเวอร์ชัน, ตั้งเวลา/คิว/ปฏิทิน, เวลาโพสต์ประจำ ช่วงงด วันหยุด กฎรายบัญชี, อนุมัติ, แคมเปญและ template |
| media | คลังสื่อ, อัปโหลด, โฟลเดอร์ |
| notifications, event-webhooks | แจ้งเตือนในแอป และ webhook ขาออกแบบลงนาม |
| integrations, automation, tcas | CMS/RSS/Sheets และ webhook ขาเข้า, กฎอัตโนมัติ, โมดูลเสริม TCAS |
| ai, analytics | ผู้ให้บริการ AI และงบ, สถิติและรายงาน |
| oauth | OAuth 2.1 สำหรับ MCP client |
| plans | แพ็กเกจ โควตา และการเก็บเงิน (ปิดโดยค่าเริ่มต้น) |

### Public API (เสถียร)

operation ที่มี `x-stability: stable` คือส่วนที่โปรแกรมภายนอกพึ่งได้ ดูนโยบายการเปลี่ยนแปลงใน [API_POLICY.md](API_POLICY.md)

### Endpoint หลักของทีมและบัญชี

| Method | Path | สิทธิ์ | คำอธิบาย |
|---|---|---|---|
| GET | `/healthz`, `/readyz` | public | liveness / readiness (postgres, redis) |
| GET | `/metrics` | bearer `METRICS_TOKEN` | Prometheus (ปิดที่ Caddy) |
| GET | `/api/openapi.yaml` | public | สัญญา API |
| GET | `/api/v1/auth/config` | public | `google_enabled`, `signup_enabled` |
| POST | `/api/v1/auth/login` | public | email+password → session หรือ `mfa_required` |
| POST | `/api/v1/auth/mfa/verify` | MFA-pending session | TOTP หรือ recovery code (ใช้ได้ครั้งเดียว, กัน replay) |
| POST | `/api/v1/auth/logout` | session | revoke session |
| POST | `/api/v1/auth/register` | public (`ALLOW_SIGNUP`) | สร้างบัญชี + Workspace |
| POST | `/api/v1/auth/password/forgot` | public | ตอบ 202 เสมอ, ส่งลิงก์ 1 ชม. |
| POST | `/api/v1/auth/password/reset` | public | ใช้ token ครั้งเดียว, revoke ทุก session |
| GET | `/api/v1/auth/google/start`, `/callback` | public | Google OIDC (PKCE + nonce) |
| GET/POST | `/api/v1/invitations/lookup`, `/accept` | token | ดู/ตอบรับคำเชิญ |
| GET/PATCH | `/api/v1/me` | user | โปรไฟล์ + Workspaces |
| POST | `/api/v1/me/password` | session | เปลี่ยนรหัสผ่าน (revoke session อื่น) |
| GET/DELETE/POST | `/api/v1/me/sessions[...]` | session | อุปกรณ์ที่ลงชื่อเข้าใช้, revoke |
| POST | `/api/v1/me/2fa/setup|enable|disable|recovery-codes` | session | จัดการ 2FA |
| GET | `/api/v1/permissions` | user | แคตตาล็อก permission (ไทย/อังกฤษ) |
| GET/POST | `/api/v1/workspaces` | user / session | รายการ / สร้าง Workspace |
| GET/PATCH | `/api/v1/workspaces/{id}` | `workspace.read` / `workspace.manage` | ข้อมูล + สิทธิ์ที่มีจริงของผู้เรียก |
| GET/POST | `/…/brands` | `brands.read` / `brands.manage` | แบรนด์ (กรองตามขอบเขตแบรนด์ของสมาชิก) |
| GET/PATCH/DELETE | `/…/brands/{brandID}` | `brands.read` / `brands.manage` | รวม AI settings, publishing rules, approval policy |
| GET/POST/PATCH/DELETE | `/…/brands/{brandID}/websites[/{websiteID}]` | `brands.read` / `websites.manage` | เว็บไซต์ของแบรนด์ |
| GET/PATCH/DELETE | `/…/members[/{memberID}]` | `members.read` / `members.manage` | สมาชิก, เปลี่ยน role/แบรนด์/ระงับ |
| GET/POST/DELETE | `/…/invitations[/{id}]` | `members.manage` | คำเชิญทางอีเมล (7 วัน) |
| GET/POST/PATCH/DELETE | `/…/roles[/{roleID}]` | `members.read` / `roles.manage` | System + Custom roles |
| GET/POST/DELETE | `/…/api-keys[/{keyID}]` | `api_keys.manage` | API key (แสดง token ครั้งเดียว) |
| GET | `/…/audit-logs` | `audit.read` | Activity log (cursor, กรอง action prefix) |

## Error codes ที่สำคัญ

| HTTP | code | ความหมาย |
|---|---|---|
| 400 | `invalid_json`, `invalid_token`, `invalid_idempotency_key`, `no_password` | คำขอผิดรูปแบบ |
| 401 | `unauthenticated`, `invalid_credentials`, `mfa_required`, `invalid_code`, `invalid_api_key`, `sign_in_required`, `mfa_session_missing` | ยืนยันตัวตนไม่ผ่าน |
| 403 | `forbidden` (details.required_permission), `csrf_failed`, `origin_mismatch`, `session_required`, `role_escalation`, `scope_escalation`, `brand_scope`, `system_role`, `account_disabled`, `signup_disabled` | ไม่มีสิทธิ์ |
| 404 | `not_found` | ไม่พบ หรืออยู่นอกขอบเขต tenant/แบรนด์ |
| 409 | `email_taken`, `already_member`, `invitation_exists`, `last_owner`, `self_change`, `role_in_use`, `totp_*`, `idempotency_in_progress` | สถานะขัดแย้ง |
| 413/415 | `body_too_large`, `unsupported_media_type` | |
| 422 | `validation_failed` (details), `idempotency_key_reused` | ข้อมูลไม่ถูกต้อง |
| 429 | `rate_limited` | เกินโควตา |
| 500 | `internal_error` | ไม่เปิดเผยรายละเอียดภายใน; ดู log ด้วย request_id |

## ตัวอย่าง

```bash
# login (เก็บ cookie)
curl -c jar -H 'Content-Type: application/json' -d '{"email":"owner@example.com","password":"..."}' https://social.example.com/api/v1/auth/login
# สร้างแบรนด์ (ต้องมี CSRF header + Origin)
curl -b jar -H "X-CSRF-Token: $(awk '$6=="ds_csrf"{print $7}' jar)" -H 'Origin: https://social.example.com' \
  -H 'Content-Type: application/json' -H 'Idempotency-Key: brand-2026-12-21-001' \
  -d '{"name":"แบรนด์ B","color":"#16A34A"}' https://social.example.com/api/v1/workspaces/$WS/brands
# ใช้ API key
curl -H "Authorization: Bearer $DS_API_KEY" https://social.example.com/api/v1/workspaces/$WS/brands
```

ทุก endpoint ใหม่ต้องเพิ่มใน `api/openapi.yaml` ในงานเดียวกัน (contract test บังคับ) และ breaking change ของ operation ที่เสถียรต้องทำตาม [API_POLICY.md](API_POLICY.md)
