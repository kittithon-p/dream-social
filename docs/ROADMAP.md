# ROADMAP — แผนการพัฒนา Dream Social

อ้างอิง §17 ของ [MASTER_PROMPT](requirements/MASTER_PROMPT.md) ปรับตามผลการตรวจ Official API ใน [SOCIAL_API_MATRIX.md](SOCIAL_API_MATRIX.md) (2026-12-21)

สัญลักษณ์: ✅ เสร็จและผ่านการทดสอบ · 🟡 กำลังทำ · ⏳ ยังไม่เริ่ม · 🔑 รอ Credential/การอนุมัติจากเจ้าของหรือแพลตฟอร์ม

```mermaid
gantt
    title Dream Social roadmap (ประมาณการสำหรับ Solo developer + AI)
    dateFormat YYYY-MM-DD
    axisFormat %d %b
    section Foundation
    Phase 0 Discovery and planning      :done, p0, 2026-12-21, 1d
    Phase 1 Foundation                  :done, p1, 2026-12-21, 1d
    section Product
    Phase 2 Core publishing (mock)      :p2, 2026-12-22, 21d
    Phase 3 Real social integration     :p3, after p2, 28d
    Phase 4 MCP and CMS                 :p4, after p2, 21d
    Phase 5 AI and automation           :p5, after p4, 21d
    Phase 6 Analytics                   :p6, after p3, 14d
    section Launch
    Phase 7 Production hardening        :p7, after p6, 14d
    Phase 8 SaaS expansion              :p8, after p7, 30d
```

> ระยะเวลาเป็นค่าประมาณ ช่วงที่รอการอนุมัติของแพลตฟอร์ม (Meta App Review, TikTok audit, LinkedIn CMA, GBP API access) อาจนานกว่านี้และอยู่นอกการควบคุม — ควรยื่นขอตั้งแต่ต้น Phase 2

## Phase 0 — Discovery & Planning ✅

- ✅ สำรวจ Workspace: ไม่มี repo เดิมของ Dream Social; มีโปรเจกต์อื่นของเจ้าของ (Go/gin/MySQL และเว็บ Next.js) ที่ใช้เป็นแนวทาง
- ✅ ตรวจ Official API 13 แพลตฟอร์ม + MCP (`docs/research/*`)
- ✅ Capability Matrix, Cost estimation, PRD, FR/NFR, Architecture, ER, User flows, API contract, MCP spec, Security, Test plan

## Phase 1 — Foundation ✅

Repository, Docker Compose, PostgreSQL, Redis, Authentication (password, Google, 2FA, reset, sessions, API keys), Workspace, Brand Management, RBAC + custom roles, Audit, Outbox/Worker/Scheduler, Dashboard layout — รายละเอียดและผลทดสอบใน [PROGRESS.md](../PROGRESS.md)

## Phase 2 — Core Publishing (ใช้ Mock Provider) ⏳

- Social account model + `social_credentials` (token เข้ารหัส) + Mock provider ที่เลือกไม่ได้ใน production
- Posts / versions / targets / media / schedules + state machine 14 สถานะ
- Post Composer (แคปชันกลาง + รายแพลตฟอร์ม, character counter ตาม Capability Matrix, preview)
- Media Library (S3/R2/local, presigned upload, thumbnail, FFmpeg ใน worker, path `posters|reels|images|videos|thumbnails/YYYY-MM/`)
- Calendar (เดือน/สัปดาห์/วัน/list/queue, drag & drop) + Scheduling engine (slots, min interval 2 ชม., Reels lead 45 นาที, blackout, daily limit, pause/emergency stop)
- Publishing engine: publishing_jobs/attempts, lock ต่อบัญชี, retry+backoff, DLQ, UNKNOWN + reconcile, partial success, manual retry
- Approval workflow ผูกกับ version + re-approval เมื่อแก้ไข

## Phase 3 — Real Social Integration 🔑

ลำดับ: Facebook Pages → Instagram → Threads → X → TikTok → YouTube → LINE OA → อื่น ๆ
สิ่งที่เจ้าของต้องทำก่อน (ดูรายละเอียดใน SOCIAL_API_MATRIX): สร้าง Meta App + Business Verification + App Review; ซื้อ X API credits (pay-per-use); ยื่น TikTok app review/audit; สร้าง Google Cloud project + OAuth verification (YouTube); เลือกแพ็กเกจ LINE OA; ขอสิทธิ์ GBP API / LinkedIn Community Management API ถ้าต้องการ

## Phase 4 — MCP & CMS Integration ⏳

MCP Server (Streamable HTTP, protocol 2026-07-28 + รองรับ client รุ่น 2025-11-25), OAuth 2.1 Authorization Server (PKCE, CIMD/DCR), เครื่องมือ 44 ตัวตาม [MCP_SPECIFICATION.md](MCP_SPECIFICATION.md); Ghost Admin API + webhook, WordPress REST, RSS, Google Sheets

## Phase 5 — AI & Automation ⏳

AI provider interface (OpenAI, Claude, Gemini, OpenAI-compatible, local), brand voice, budget/cost tracking, Automation builder (Trigger/Condition/Action), TCAS deadline automation, smart scheduling

## Phase 6 — Analytics ⏳

เก็บ snapshot ตามที่ Official API ให้ (ไม่มีตัวเลขจำลอง; ไม่มีข้อมูล = N/A), Dashboard, Export CSV/Excel/PDF, API usage & cost

## Phase 7 — Production ⏳

Security review, OpenTelemetry + Sentry, Grafana dashboards, backup/restore drill, recovery tests, performance, deploy (ต้องได้รับอนุญาตจากเจ้าของ)

## Phase 8 — SaaS Expansion ⏳

Plans/quotas/feature flags (โครงสร้าง `workspaces.plan_code`, `feature_flags` เตรียมไว้แล้ว), Stripe billing, public API, white label, custom domain, onboarding
