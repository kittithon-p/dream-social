# internal/mcpserver

MCP server ของ Dream Social (`cmd/mcp-server`): Streamable HTTP แบบ stateless (protocol `2026-07-28` และ `2025-11-25`),
ยืนยันตัวด้วย access token จาก `internal/oauthserver`. ทดสอบกับ Go SDK client และ HTTP stub เท่านั้น
**ยังไม่ได้ทดสอบกับ ChatGPT หรือ Claude จริง** (🔑 ต้องมีโดเมน HTTPS สาธารณะ)

## การรัน

| Env | ความหมาย |
|---|---|
| ค่าเดียวกับ api (`DATABASE_URL`, `REDIS_URL`, `ENCRYPTION_KEYS`, `APP_URL`, media, publishing) | |
| `MCP_ADDR` | ค่าเริ่มต้น `:8083` |
| `MCP_ALLOWED_ORIGINS` | origin เพิ่มเติมคั่นด้วย comma; request ที่ไม่มี `Origin` ผ่านเสมอ |

`mcp-server healthcheck` ตรวจ `/healthz`; มี `/readyz` (PostgreSQL, Redis) และ `/metrics` (`METRICS_TOKEN`). Reverse proxy ส่ง `/mcp` และ `/.well-known/oauth-protected-resource*` มาที่นี่
ส่วน `/oauth/token|register|revoke|authorize` อยู่ที่ api

## เชื่อมต่อ

- **Claude**: Settings → Connectors → Add custom connector → URL `https://<โดเมน>/mcp`
- **ChatGPT** (workspace ที่รองรับ custom MCP): Settings → Apps & Connectors → Developer mode → เพิ่ม server URL เดียวกัน เลือก OAuth

ทั้งสองจะพาไปหน้า login + consent: เลือก workspace, แบรนด์ และ scope (ค่าเริ่มต้น `social:read` + `social:draft`)
ชื่อเมนูของผู้ให้บริการอาจเปลี่ยน ให้ยึดเอกสารทางการ

## Scope

| Tool | ต้องมี |
|---|---|
| อ่านข้อมูล | `social:read` |
| create/update/duplicate/submit/upload | `social:draft` |
| schedule/reschedule | `social:schedule` + `social:read` |
| pause/resume queue | `social:schedule` |
| approve/reject/request_changes | `social:approve` + `social:read` |
| publish/retry | `social:publish` + `social:read` |
| cancel_post | `social:delete` + `social:schedule` + `social:read` |

scope เป็นเพดาน: ทุก call ตรวจสิทธิ์จริงของผู้ใช้และแบรนด์ของ grant อีกครั้ง

## Idempotency, dry_run, การยืนยัน

- tool ที่เปลี่ยนข้อมูลต้องส่ง `idempotency_key` (8–128 ตัว) จำ 24 ชั่วโมง
- ต้องมี `confirmation_token` (จาก `dry_run=true`, อายุ 5 นาที, ใช้ครั้งเดียว): `publish_post`, `retry_failed_post`,
  `cancel_post`, `pause_queue`, `resume_queue`, `approve_post`, `update_draft` ของโพสต์ที่ไม่ใช่ DRAFT/REJECTED (การแก้จะยกเลิกคิวและการอนุมัติ)
  และ `schedule_post`/`reschedule_post` เมื่อเวลาน้อยกว่า 15 นาที หรือใช้ `queue`/`next_slot` (เวลา local ที่ไม่ระบุ timezone ใช้ของแบรนด์)
- rate limit: 120 call/นาที และการเปลี่ยนข้อมูล 30/นาที ต่อ grant; publish + retry 10/ชั่วโมง ต่อผู้ใช้+workspace; upload 30/ชั่วโมง
- audit: การเปลี่ยนข้อมูลบันทึกโดย REST handler (`actor_type=mcp_oauth`); dry_run, tool ที่ถูกปฏิเสธ, 401/403 บันทึกเพิ่ม (request ที่ไม่มี token ไม่บันทึก)
- **token พิสูจน์แค่ว่ามีการ preview แล้ว ไม่ได้พิสูจน์ว่าคนตกลง** model เรียก dry_run แล้วยืนยันเองได้
  สิ่งที่คนควบคุมจริงคือ scope ที่ consent และ approval policy ของแบรนด์
- `dry_run` ตรวจสิทธิ์ แบรนด์ และสถานะโพสต์ แต่**ไม่ได้**จำลองกฎตารางเวลา/แพลตฟอร์ม การเรียกจริงยังอาจถูกปฏิเสธ
- เมื่อ brand ตั้ง `allow_ai_self_approval=false` AI อนุมัติ/ปฏิเสธได้เฉพาะเนื้อหาที่ไม่มี AI หรือ automation สร้าง แก้ หรือส่งตรวจ

## ยังใช้ไม่ได้ (คืน `not_available` ไม่แต่งข้อมูล)

analytics ทั้ง 7 (`get_api_costs` ด้วย),
automation ทั้ง 4, `import_article`, `generate_social_posts`

`validate_media` ตรวจความพร้อมของไฟล์ รูปแบบที่แพลตฟอร์มรองรับ และจำนวนไฟล์ ยังไม่ตรวจขนาด สัดส่วน ความยาว codec

ข้อจำกัดอื่น: `upload_media` ยังดึงจาก URL ไม่ได้; `cancel_post`/`retry_failed_post` ทำทั้งโพสต์ (เลือกราย target ไม่ได้);
`retry_failed_post` ไม่ส่งซ้ำ target ที่ผลลัพธ์ยังไม่ทราบ แค่ตรวจกับแพลตฟอร์ม (`checking_targets`) การส่งซ้ำต้องให้คนสั่งใน dashboard

## โครงสร้าง

`server.go` (HTTP, auth, step-up) → `call.go` (scope, idempotency, ยืนยัน) → `tools*.go` → `bridge.go`
ซึ่งเรียก REST handler เดิมในโปรเซส (posts, approval, media, social accounts) ด้วย principal ชนิด `mcp_oauth`
จึงใช้ RBAC, brand isolation, validation, transaction และ audit ชุดเดียวกับ dashboard
