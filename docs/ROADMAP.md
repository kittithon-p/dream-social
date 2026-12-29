# ROADMAP — แผนการพัฒนา Dream Social

อ้างอิง §17 ของ [MASTER_PROMPT](requirements/MASTER_PROMPT.md) ปรับตามผลการตรวจ Official API ใน [SOCIAL_API_MATRIX.md](SOCIAL_API_MATRIX.md) (2026-12-21)

สัญลักษณ์: ✅ เสร็จและผ่านการทดสอบ · 🧪 ทดสอบกับของจำลอง · 🟡 ทำบางส่วน · 🔑 รอ Credential/การอนุมัติจากเจ้าของหรือแพลตฟอร์ม

## Phase 0 — Discovery & Planning ✅

- ✅ สำรวจ Workspace: ไม่มี repo เดิมของ Dream Social; มีโปรเจกต์อื่นของเจ้าของ (Go/gin/MySQL และเว็บ Next.js) ที่ใช้เป็นแนวทาง
- ✅ ตรวจ Official API 13 แพลตฟอร์ม + MCP (`docs/research/*`)
- ✅ Capability Matrix, Cost estimation, PRD, FR/NFR, Architecture, ER, User flows, API contract, MCP spec, Security, Test plan

## Phase 1 — Foundation ✅

Repository, Docker Compose, PostgreSQL, Redis, Authentication (password, Google, 2FA, reset, sessions, API keys), Workspace, Brand Management, RBAC + custom roles, Audit, Outbox/Worker/Scheduler, Dashboard layout — รายละเอียดและผลทดสอบใน [PROGRESS.md](../PROGRESS.md)

## Phase 2 — Core Publishing (กับ Mock Provider) ✅

บัญชีโซเชียลและ token เข้ารหัส, โพสต์/เวอร์ชัน/เป้าหมาย, composer, คลังสื่อ, ปฏิทินและคิว, เวลาโพสต์ประจำ ช่วงงด วันหยุดและกฎรายบัญชี, publishing engine (retry, reconcile, partial success), อนุมัติผูกกับเวอร์ชัน

## Phase 3 — Real Social Integration 🧪 🔑

โค้ด adapter ครบ 12 แพลตฟอร์ม Bluesky ลองกับบัญชีจริงแล้ว ที่เหลือทดสอบกับ stub server เท่านั้น
สิ่งที่เจ้าของการติดตั้งต้องทำก่อนใช้จริง (รายละเอียดใน SOCIAL_API_MATRIX): สร้างแอปของแต่ละแพลตฟอร์ม, ผ่านการตรวจ/อนุมัติ (Meta, TikTok, YouTube ฯลฯ), ซื้อเครดิตของแพลตฟอร์มที่คิดเงิน แล้วจึงตั้ง `ALLOW_REAL_PUBLISHING=true`

## Phase 4 — MCP & CMS Integration 🧪

MCP server (45 tools) และ OAuth 2.1, Ghost/WordPress/RSS/Google Sheets — ยังไม่ได้ลองกับผู้ช่วย AI หรือ CMS จริง

## Phase 5 — AI & Automation 🧪

ผู้ให้บริการ AI หลายราย, budget, automation builder, โมดูลเสริม TCAS — ทดสอบกับ stub เท่านั้น (🔑 API key)

## Phase 6 — Analytics 🧪

สถิติจาก official API (ปิดการเก็บโดยค่าเริ่มต้น), รายงาน CSV/Excel/PDF, ค่าใช้จ่าย API

## Phase 7 — Production 🟡

ตรวจความปลอดภัยและแก้ผลแล้ว, tracing (OpenTelemetry) และ error tracking, Prometheus/Grafana, สคริปต์ backup, ทดสอบ Docker ทั้งชุดในเครื่อง ยังไม่เคย deploy จริง (ต้องได้รับอนุญาตจากเจ้าของ)

## Phase 8 — สำหรับเปิดให้คนอื่นใช้ 🟡

มีแล้ว: แพ็กเกจ/โควตา, การเก็บเงินผ่าน Stripe (🧪 stub), public API ที่ระบุความเสถียร, white label (ชื่อ โลโก้ สี), onboarding, หลายภาษา
ยังไม่มี: custom domain ต่อ workspace, หน้าผู้ดูแล instance

## สิ่งที่ยังขาด

รายการ requirement ที่ยังทำไม่ครบพร้อมลำดับความสำคัญอยู่ใน [REQUIREMENTS_STATUS.md](REQUIREMENTS_STATUS.md)
