# Dream Social — Project Overview

> ในเอกสารนี้ “แบรนด์ A” และ “แบรนด์ B” เป็นชื่อสมมติ Dream Social ใช้ได้กับทุกแบรนด์

> เอกสารภาพรวมโครงการ (Product/BA) · อัปเดตล่าสุด 2026-12-21 (Asia/Bangkok) · ที่มาของ requirement: [MASTER_PROMPT.md](requirements/MASTER_PROMPT.md)
>
> **ป้ายสถานะที่ใช้ทุกเอกสาร:** ✅ Implemented (Phase 1) · 🧪 Mock/Simulated · ⏳ Planned (Phase N) · 🔑 Waiting for credentials/approval

## 1. Vision

Dream Social คือระบบจัดการ Social Media แบบ self-hosted ที่ติดตั้งบน VPS ของเจ้าของเอง ใช้แทน Buffer ได้จริง เชื่อมกับ CMS และให้ AI Agent (ChatGPT/Claude ผ่าน MCP) ช่วยสร้างและจัดคิวโพสต์ โดยมนุษย์ยังเป็นผู้อนุมัติขั้นสุดท้าย และออกแบบให้ขยายเป็น SaaS แบบ multi-tenant ได้ภายหลังโดยไม่ต้องรื้อโครงสร้าง

**Vision statement:** "เขียนครั้งเดียว ตรวจครั้งเดียว เผยแพร่ถูกที่ ถูกเวลา ทุกแบรนด์ จากหน้าเดียวหรือจากแชท"

## 2. Problem Statement

| # | ปัญหาปัจจุบัน | ผลกระทบ | สิ่งที่ Dream Social แก้ |
| - | - | - | - |
| P1 | พึ่ง Buffer (SaaS รายเดือน) และข้อจำกัดของแพ็กเกจ | ต้นทุนต่อเนื่อง ปรับแต่ง workflow ไม่ได้ | ระบบของตัวเองบน VPS + S3 ที่มีอยู่แล้ว |
| P2 | ข่าว TCAS มีวันหมดเขตชัดเจน โพสต์ผิดเวลา/โพสต์ข่าวที่หมดเขตแล้วทำให้เสียความน่าเชื่อถือ | ความเสี่ยงด้านชื่อเสียง | กฎตรวจวันหมดอายุ, แผนโพสต์เตือนตาม deadline, ยกเลิกอัตโนมัติเมื่อประกาศเปลี่ยน |
| P3 | บทความใหม่ใน Ghost ต้องคัดลอกไปเขียนแคปชันทีละแพลตฟอร์มด้วยมือ | เสียเวลา 30-60 นาทีต่อบทความ | Ghost webhook → draft รายแพลตฟอร์มอัตโนมัติ → อนุมัติ → ตั้งเวลา |
| P4 | มีหลายแบรนด์ (แบรนด์ A, แบรนด์ B) เสี่ยงโพสต์ผิดแบรนด์ | ความเสียหายร้ายแรงต่อแบรนด์ | แยกข้อมูลตาม Workspace/Brand และตรวจ Brand Ownership ที่ backend ก่อนเข้าคิวและก่อนส่งจริง |
| P5 | อยากสั่งงานผ่าน ChatGPT แต่ต้องไม่ให้ AI เผยแพร่เองโดยไม่มีคนตรวจ | ความเสี่ยงด้านความปลอดภัย | MCP Server พร้อม scope แยก Read/Draft/Schedule/Approve/Publish/Delete, dry-run และ audit log |
| P6 | ไม่รู้ว่าโพสต์ไหนได้ผล ตัวเลขกระจายอยู่หลายแพลตฟอร์ม | ตัดสินใจด้าน content ยาก | Analytics รวมศูนย์จาก Official API (แสดง N/A เมื่อ API ไม่ให้ข้อมูล) |

## 3. Brands เริ่มต้น

| Brand | ลักษณะ | เว็บไซต์ / CMS | แพลตฟอร์มที่คาดว่าใช้ (ต้องยืนยันกับเจ้าของ) | กฎพิเศษ |
| - | - | - | - | - |
| แบรนด์ A (ตัวอย่าง) | เว็บข่าวการรับสมัครมหาวิทยาลัย / TCAS | Ghost CMS (example.com) | Facebook Page, Instagram, Threads (MVP) แล้วตามด้วย X, TikTok, YouTube Shorts, LINE OA | เว้นระยะ ≥ 2 ชม./บัญชี, Reels ล่วงหน้า ≥ 45 นาที, ห้ามโพสต์ข่าวรับสมัครที่พ้นกำหนด, ระบบ TCAS reminder |
| แบรนด์ B (ตัวอย่าง) | แบรนด์สุขภาพ | ยังไม่ระบุ (ถามเจ้าของ) | ยังไม่ระบุ | ห้ามนำ content ไปโพสต์ในบัญชีของ แบรนด์ A (และกลับกัน) |

แบรนด์เริ่มต้น (ถ้าต้องการ) สร้างด้วยคำสั่ง `api bootstrap` ผ่านตัวแปร `BOOTSTRAP_BRANDS` (ค่าเริ่มต้นว่าง) หรือสร้างในหน้าเว็บ พร้อม `publishing_rules` = `min_interval_minutes: 120`, `reels_min_lead_minutes: 45`, `duplicate_check: true`, `block_expired_content: true` และ `approval_policy` = `manual`, 1 level ✅ (การ *เก็บ* ค่าทำแล้วใน Phase 1 ส่วนการ *บังคับใช้* กฎตอนตั้งเวลาเป็น ⏳ Phase 2) แบรนด์ เว็บไซต์ และบัญชีที่เพิ่มภายหลังสร้างจาก Dashboard ได้โดยไม่ต้องแก้ source code

## 4. Scope

### 4.1 In scope (ทั้งโครงการ Phase 0-8)

- Authentication, RBAC, Workspace/Brand/Team, API keys, Audit log (✅ Phase 1)
- Post Composer, Media Library, Calendar, Scheduling Engine, Publishing Engine, Approval Workflow, Mock Provider (⏳ Phase 2)
- Provider adapters ผ่าน Official API: Facebook Pages, Instagram, Threads, X, TikTok, YouTube/Shorts, LINE OA แล้วตามด้วย LinkedIn, Pinterest, Google Business Profile, Bluesky, Mastodon (⏳ Phase 3, 🔑 ทุกตัวต้องมี developer app/credential ของผู้ติดตั้ง)
- MCP Server สำหรับ ChatGPT/Claude และ CMS integration: Ghost, WordPress, Webhook, Google Sheets, RSS, Manual URL import (⏳ Phase 4)
- AI Content Generator, Brand Voice, Automation Builder, TCAS Deadline Automation, Smart Scheduling (⏳ Phase 5)
- Analytics, Reports, Export, Cost tracking (⏳ Phase 6)
- Production hardening: monitoring, backup, recovery testing (⏳ Phase 7)
- SaaS: billing, subscription, public API, white label (⏳ Phase 8 — เตรียมโครงสร้างไว้ตั้งแต่ Phase 1)

### 4.2 Out of scope (ตลอดโครงการ)

- Browser automation / scraping / unofficial API เพื่อเลี่ยงข้อจำกัดของแพลตฟอร์ม (ห้ามตาม §6.3)
- การโพสต์ LINE VOOM (บริการยุติแล้วเมื่อ ก.ย. 2026 และไม่มี API) — LINE OA ทำได้เฉพาะ broadcast/narrowcast ข้อความแชท
- Social inbox / ตอบคอมเมนต์ / CRM, การยิงโฆษณา (Ads API), social listening — ไม่ได้อยู่ใน master prompt
- การรับประกัน exactly-once กับแพลตฟอร์มที่ไม่มี idempotency (ระบบใช้ at-least-once + reconciliation + สถานะ `UNKNOWN`)

รายการที่ไม่อยู่ใน MVP ดู [BUSINESS_REQUIREMENTS.md §8](BUSINESS_REQUIREMENTS.md#8-out-of-scope-สำหรับ-mvp) และ [PRD.md §6](PRD.md#6-mvp-definition)

## 5. System Context

```mermaid
flowchart LR
  owner["Owner / Solo Developer"] --> web["web - Next.js 16"]
  creator["Content Creator"] --> web
  reviewer["Reviewer"] --> web
  ai["ChatGPT / Claude - MCP client"] -->|"Streamable HTTP + OAuth 2.1 - Phase 4"| mcp["mcp-server"]
  web -->|"REST /api/v1 + cookie session"| api["api - Go chi"]
  mcp --> api
  ghost["Ghost CMS - แบรนด์ A"] -->|"webhook - Phase 4"| api
  api --> pg[("PostgreSQL 18 - source of truth")]
  api --> redis[("Redis 8 - Asynq + rate limit")]
  scheduler["scheduler - outbox relay, cron jobs"] --> pg
  scheduler --> redis
  worker["worker - Asynq handlers"] --> pg
  worker --> redis
  worker -->|"Official APIs - Phase 3"| providers["Meta, X, TikTok, YouTube, LINE, ..."]
  worker --> s3[("AWS S3 - dream-social-media")]
  worker --> smtp["SMTP - e-mail"]
```

รายละเอียดสถาปัตยกรรมอยู่ใน [ARCHITECTURE.md](ARCHITECTURE.md) และโครงสร้างฐานข้อมูลใน [DATABASE_SCHEMA.md](DATABASE_SCHEMA.md)

## 6. Domain Model (ภาพรวมเชิงธุรกิจ)

```mermaid
erDiagram
  WORKSPACE ||--o{ BRAND : "มี"
  WORKSPACE ||--o{ WORKSPACE_MEMBER : "มีสมาชิก"
  WORKSPACE_MEMBER }o--|| ROLE : "ได้บทบาท"
  BRAND ||--o{ WEBSITE : "มีเว็บไซต์"
  BRAND ||--o{ SOCIAL_ACCOUNT : "เชื่อมบัญชี"
  BRAND ||--o{ POST : "เป็นเจ้าของ"
  POST ||--o{ POST_VERSION : "มีเวอร์ชัน"
  POST ||--o{ POST_TARGET : "ส่งไปยัง"
  POST_TARGET }o--|| SOCIAL_ACCOUNT : "ปลายทาง"
  POST_VERSION ||--o{ APPROVAL_REQUEST : "ถูกอนุมัติ"
  POST_TARGET ||--o{ PUBLISHING_ATTEMPT : "ความพยายามส่ง"
  BRAND ||--o{ MEDIA_ASSET : "คลังสื่อ"
```

| Entity | สถานะ |
| - | - |
| `workspaces`, `brands`, `websites`, `workspace_members`, `roles`, `permissions`, `invitations`, `api_keys`, `audit_logs`, `outbox_events`, `idempotency_keys` | ✅ Implemented (Phase 1) — `db/migrations/00001_foundation.sql` |
| `social_accounts`, `social_credentials` | ⏳ Planned (Phase 3) |
| `posts`, `post_versions`, `post_targets`, `post_media`, `post_schedules`, `publishing_jobs`, `publishing_attempts`, `publishing_logs`, `media_assets`, `media_folders`, `campaigns`, `content_templates`, `approval_requests`, `approval_history`, `posting_rules`, `posting_slots` | ⏳ Planned (Phase 2) |
| `automations`, `automation_runs`, `ai_providers`, `ai_usage` | ⏳ Planned (Phase 5) |
| `integrations`, `webhooks` | ⏳ Planned (Phase 4) |
| `analytics_snapshots`, `api_usage` | ⏳ Planned (Phase 3/6) |

## 7. Stakeholders & Personas

### 7.1 Stakeholders

| Stakeholder | บทบาท | ความสนใจหลัก |
| - | - | - |
| เจ้าของโครงการ (Solo Developer) | ผู้ตัดสินใจทุกเรื่อง ผู้พัฒนา ผู้ดูแลระบบ (Super Admin + Owner) | ต้นทุนต่ำ ดูแลง่าย ปลอดภัย ใช้แทน Buffer ได้เร็ว |
| ทีม content ของ แบรนด์ A / แบรนด์ B | ผู้ใช้งานประจำวัน | สร้างโพสต์เร็ว ไม่ผิดแบรนด์ ไม่ผิดเวลา |
| ผู้อ่าน / ผู้ติดตามบนโซเชียล | ผู้รับ content | ข้อมูลรับสมัครถูกต้อง ทันเวลา ไม่ใช่ข่าวหมดเขต |
| แพลตฟอร์มโซเชียล (Meta, X, TikTok, Google, LINE ...) | ผู้กำหนดกติกา API, app review, ราคา | ปฏิบัติตาม policy, rate limit, data use |
| AI providers (OpenAI, Anthropic, Google, local LLM) | ผู้ให้บริการโมเดล | ใช้ตามงบประมาณ ไม่ส่งข้อมูลเกินจำเป็น |
| ลูกค้า SaaS ในอนาคต (agency/แบรนด์อื่น) | ผู้เช่าระบบ | แยกข้อมูล tenant, white label, billing |

### 7.2 Personas

| Persona | Role ในระบบ | เป้าหมาย | Pain point | สิ่งที่ต้องได้ |
| - | - | - | - | - |
| **คุณเจ้าของ — Owner / Solo Dev** | `owner` + `is_super_admin` | ตั้งค่าแบรนด์ เชื่อมบัญชี ดูภาพรวม ควบคุมต้นทุน | เวลาน้อย ทำทุกอย่างคนเดียว | Dashboard ภาพรวม, emergency stop, cost/usage, ตั้งค่าครั้งเดียวใช้ได้ยาว |
| **นักเขียน — Content Creator** | `content_creator` | เขียนโพสต์จากบทความ อัปโหลดสื่อ ส่งตรวจ | เขียนแคปชันซ้ำหลายแพลตฟอร์ม, จำข้อจำกัดแต่ละแพลตฟอร์มไม่ได้ | Composer ที่แยกแคปชันรายแพลตฟอร์ม, character counter, preview, template |
| **ผู้ตรวจ — Reviewer** | `reviewer` (หรือ `manager`) | ตรวจความถูกต้อง (วันที่ จำนวนรับ คุณสมบัติ) แล้วอนุมัติ | ไม่รู้ว่าแก้อะไรหลังอนุมัติ | Approval queue, diff ระหว่างเวอร์ชัน, comment/request changes, อนุมัติผูกกับเวอร์ชัน |
| **AI Agent ผ่าน ChatGPT** | `ai_agent` (OAuth scope / API key) | สร้าง draft, หาเวลาว่าง, ตั้งเวลา (เมื่อได้รับสิทธิ์) ตามคำสั่งภาษาไทย | เสี่ยงสร้างข้อเท็จจริงเอง เสี่ยงใช้สิทธิ์เกิน | Tool ที่มี schema ชัด, dry-run, ข้อผิดพลาดที่อธิบายได้, ไม่มีสิทธิ์ approve/publish โดยค่าเริ่มต้น |
| ผู้วิเคราะห์ — Analyst (รอง) | `analyst` | ดูผลลัพธ์รายแบรนด์/แพลตฟอร์ม | ตัวเลขกระจาย | Analytics + export (Phase 6) |

## 8. Glossary / อภิธานศัพท์

| English term | คำไทย | ความหมายในระบบ |
| - | - | - |
| Workspace | พื้นที่ทำงาน | ขอบเขต tenant สูงสุด ข้อมูลทุกอย่างผูกกับ `workspace_id` (อนาคตคือ "องค์กร/ลูกค้า" ของ SaaS) |
| Brand | แบรนด์ | หน่วยธุรกิจภายใน workspace มีการตั้งค่า AI, publishing rules, approval policy ของตัวเอง ข้อมูลข้ามแบรนด์ห้ามปนกัน |
| Website | เว็บไซต์ | เว็บของแบรนด์ (`websites.cms_type`: `none`, `ghost`, `wordpress`, `custom`, `rss`) ใช้เป็นต้นทางบทความ |
| Member / Role / Permission | สมาชิก / บทบาท / สิทธิ์ | สมาชิกได้ 1 role ต่อ workspace, role = ชุด permission (30 keys เช่น `posts.approve`) มี 9 system roles + custom role |
| Brand restriction | การจำกัดแบรนด์ | สมาชิกที่ `all_brands=false` เห็นเฉพาะแบรนด์ใน `workspace_member_brands` แบรนด์อื่นได้ 404 |
| Super Admin | ผู้ดูแลระบบสูงสุด | ผู้ดูแล instance (`users.is_super_admin`) **ไม่มี** สิทธิ์เข้าถึงข้อมูล tenant โดยอัตโนมัติ |
| Social Account | บัญชีโซเชียล | บัญชี/เพจปลายทางที่เชื่อมผ่าน OAuth หรือ credential ของแพลตฟอร์ม ผูกกับแบรนด์เดียว |
| Social Credential | ข้อมูลรับรอง | access/refresh token ที่เข้ารหัส AES-256-GCM แยกตารางจากบัญชี |
| Provider / Provider Adapter | ผู้ให้บริการ / ตัวเชื่อม | โมดูลที่คุยกับ Official API ของแต่ละแพลตฟอร์มผ่าน interface เดียวกัน (มี Mock Provider แยกชัดเจน) |
| Capability Matrix | ตารางความสามารถ | ตารางว่าแพลตฟอร์มไหนรองรับอะไร (text, image, reels, first comment ...) ใช้เปิด/ปิดฟีเจอร์ใน UI ดู [SOCIAL_API_MATRIX.md](SOCIAL_API_MATRIX.md) |
| Post | โพสต์ | หน่วย content หนึ่งชิ้นของแบรนด์ อาจส่งไปหลายบัญชี |
| Post Version | เวอร์ชันของโพสต์ | snapshot ของข้อความ สื่อ และปลายทาง ณ เวลาหนึ่ง การอนุมัติผูกกับเวอร์ชัน |
| Post Target | ปลายทางของโพสต์ | คู่ (post, social account) แต่ละคู่มีสถานะของตัวเอง ทำให้ retry เฉพาะปลายทางที่ล้มเหลวได้ |
| Post Status | สถานะโพสต์ | `DRAFT`, `PENDING_REVIEW`, `APPROVED`, `REJECTED`, `SCHEDULED`, `QUEUED`, `PROCESSING`, `PUBLISHED`, `PARTIALLY_PUBLISHED`, `FAILED`, `UNKNOWN`, `CANCELLED`, `EXPIRED`, `PAUSED` |
| Campaign | แคมเปญ | กลุ่มโพสต์ที่มีเป้าหมาย/ช่วงเวลาเดียวกัน ใช้ filter และวัดผล |
| Content Template | แม่แบบเนื้อหา | แม่แบบแคปชันที่มีตัวแปร เช่น `{{title}}`, `{{url}}` ใช้ทั้งคนและ automation |
| Queue | คิว | ลำดับโพสต์ที่รอเผยแพร่ของบัญชี/แบรนด์ หยุด (pause) และเริ่มต่อ (resume) ได้ |
| Posting Slot | ช่องเวลาโพสต์ | เวลาที่กำหนดไว้ล่วงหน้าต่อบัญชี เช่น จ-ศ 09:00, 12:00 ใช้กับ "Add to Queue"/"Next Available Slot" |
| Posting Rule | กฎการโพสต์ | ข้อจำกัด เช่น ระยะห่างขั้นต่ำ จำนวนต่อวัน ช่วงห้ามโพสต์ (blackout) วันหยุด |
| Blackout Period | ช่วงงดโพสต์ | ช่วงเวลาที่ห้ามเผยแพร่ เช่น ช่วงประกาศผลสอบที่ไม่ต้องการโพสต์แทรก |
| Emergency Stop | หยุดฉุกเฉิน | หยุดการเผยแพร่ทั้งหมดของ workspace/แบรนด์ทันที งานที่ยังไม่ส่งจะไม่ถูกส่งจนกว่าจะปลด |
| Approval Request / Policy | คำขออนุมัติ / นโยบายอนุมัติ | คำขออนุมัติของเวอร์ชันหนึ่ง และนโยบายรายแบรนด์ (`manual`, `automatic`, `risk_based`, จำนวน level) |
| Publishing Job / Attempt | งานเผยแพร่ / ความพยายามส่ง | งานหนึ่งต่อ post target และบันทึกทุกครั้งที่เรียก API ของแพลตฟอร์ม |
| Transactional Outbox | กล่องขาออกแบบ transaction | เขียน event ลง `outbox_events` ใน transaction เดียวกับข้อมูลธุรกิจ แล้วค่อย relay ไปคิว เพื่อไม่ให้ event หาย ✅ |
| Idempotency Key | คีย์กันทำซ้ำ | คีย์ที่ทำให้คำขอเดิมส่งซ้ำได้โดยไม่เกิดผลซ้ำ (API ✅, ระดับ provider ⏳) |
| Dead Letter | งานตาย | event/job ที่ retry ครบแล้วยังล้มเหลว สถานะ `dead` รอคนตรวจ |
| UNKNOWN | ไม่ทราบผล | ส่งคำขอไปแล้วแต่ไม่ได้รับคำตอบที่ยืนยันผล ต้อง reconcile กับแพลตฟอร์มก่อนส่งซ้ำ |
| Reconciliation | การกระทบยอด | ตรวจกับแพลตฟอร์มว่าโพสต์ถูกสร้างแล้วหรือยัง (เช่น list โพสต์ล่าสุดแล้ว match) |
| Native scheduling | การตั้งเวลาฝั่งแพลตฟอร์ม | แพลตฟอร์มเก็บโพสต์ไว้แล้วเผยแพร่เอง (FB, YouTube, Mastodon, GBP) ระบบเลือกใช้หรือไม่ใช้ได้ |
| Signed URL | ลิงก์ลงลายเซ็น | URL ชั่วคราวของไฟล์ใน S3 ต้องมีอายุพอให้ IG/Threads/TikTok ดึงไฟล์ได้ |
| Automation (Trigger/Condition/Action) | ระบบอัตโนมัติ | กฎ "เมื่อ...ถ้า...ให้ทำ..." และ `automation_runs` คือประวัติการทำงาน |
| TCAS | ระบบคัดเลือกบุคคลเข้าศึกษาในสถาบันอุดมศึกษา | ข้อมูลรอบรับสมัคร (ปี/รอบ/วันเปิด-ปิด) ใช้สร้างแผนโพสต์เตือน |
| Deadline Reminder | โพสต์เตือนกำหนดการ | โพสต์ที่วางตาม offset เช่น ก่อนปิดรับ 7/3/1 วัน |
| Content Expiry | วันหมดอายุเนื้อหา | เวลาหลังจากนั้นห้ามเผยแพร่ (`posts.expires_at`) เช่น วันปิดรับสมัคร โพสต์ที่พ้นกำหนดเป็น `EXPIRED` |
| MCP (Model Context Protocol) | โปรโตคอลเชื่อม AI | มาตรฐานให้ ChatGPT/Claude เรียก tool ของระบบผ่าน Streamable HTTP |
| MCP Tool / Scope | เครื่องมือ / ขอบเขตสิทธิ์ | ฟังก์ชันที่ AI เรียกได้ และ OAuth scope (`social:read`, `social:draft`, `social:schedule`, `social:approve`, `social:publish`, `social:delete`) |
| Dry Run / Confirmation token | ทดลองรัน / โทเคนยืนยัน | ตรวจสอบคำสั่งทั้งหมดโดยไม่เปลี่ยนข้อมูล คืนผลที่ "จะเกิดขึ้น" และสำหรับคำสั่งผลสูงคืนโทเคนอายุสั้นที่ต้องส่งกลับเพื่อทำจริง |
| API Key | คีย์ API | `dsk_<prefix>_<secret>` เก็บเฉพาะ hash สิทธิ์จริง = scopes ∩ สิทธิ์ปัจจุบันของผู้สร้าง ✅ |
| Audit Log | บันทึกการใช้งาน | บันทึกว่าใคร (user/api_key/system) ทำอะไร กับอะไร เมื่อไร จาก IP ไหน ✅ |
| RPO / RTO | - | ข้อมูลที่ยอมเสียได้สูงสุด / เวลาที่ใช้กู้ระบบ ดู [NON_FUNCTIONAL_REQUIREMENTS.md](NON_FUNCTIONAL_REQUIREMENTS.md) |
| PDPA | พ.ร.บ. คุ้มครองข้อมูลส่วนบุคคล พ.ศ. 2562 | กฎหมายไทยที่ระบบต้องออกแบบให้สอดคล้อง |

## 9. Document Map

| เอกสาร | เนื้อหา | ผู้รับผิดชอบ |
| - | - | - |
| [README.md](../README.md) | วิธีติดตั้ง รันระบบ และภาพรวมสั้น | lead |
| [AGENTS.md](../AGENTS.md) | กติกาสำหรับ AI agent ที่ทำงานใน repo | lead |
| [TASKS.md](../TASKS.md) / [PROGRESS.md](../PROGRESS.md) / [CHANGELOG.md](../CHANGELOG.md) | backlog, ความคืบหน้า, ประวัติการเปลี่ยนแปลง | lead |
| [.env.example](../.env.example) / [docker-compose.yml](../docker-compose.yml) | ตัวแปรสภาพแวดล้อม (ชื่อเท่านั้น) และ stack สำหรับรันระบบ | lead / DevOps |
| [requirements/MASTER_PROMPT.md](requirements/MASTER_PROMPT.md) | requirement ต้นฉบับ (source of truth ห้ามแก้) | เจ้าของโครงการ |
| **[PROJECT_OVERVIEW.md](PROJECT_OVERVIEW.md)** | เอกสารนี้ | PM/BA |
| **[BUSINESS_REQUIREMENTS.md](BUSINESS_REQUIREMENTS.md)** | วัตถุประสงค์ KPI ข้อจำกัด สมมติฐาน ความเสี่ยง SaaS readiness | PM/BA |
| **[PRD.md](PRD.md)** | user stories, release plan, MVP, success metrics, open questions | PM |
| **[FUNCTIONAL_REQUIREMENTS.md](FUNCTIONAL_REQUIREMENTS.md)** | FR-xxx ครบทุกข้อใน §6.1-§11 พร้อม acceptance criteria และ traceability | BA |
| **[NON_FUNCTIONAL_REQUIREMENTS.md](NON_FUNCTIONAL_REQUIREMENTS.md)** | NFR-xxx: performance, availability, security, PDPA, i18n, a11y, retention | BA/Architect |
| **[requirements/USER_FLOWS.md](requirements/USER_FLOWS.md)** | user flow (Mermaid) และ screen inventory | UX |
| [ARCHITECTURE.md](ARCHITECTURE.md) | สถาปัตยกรรม, Mermaid diagrams, ADR ([#architecture-decision-records](ARCHITECTURE.md#architecture-decision-records)) | Architect |
| [DATABASE_SCHEMA.md](DATABASE_SCHEMA.md) | ER diagram, ตาราง, retention | DB Architect |
| [API_SPECIFICATION.md](API_SPECIFICATION.md) + [`api/openapi.yaml`](../api/openapi.yaml) | REST API contract (OpenAPI 3.1, contract-tested) | lead |
| [SOCIAL_API_MATRIX.md](SOCIAL_API_MATRIX.md) | capability matrix ของ 13 แพลตฟอร์ม | doc-matrix |
| [MCP_SPECIFICATION.md](MCP_SPECIFICATION.md) | MCP tools, schema, scopes, annotations | Architect/MCP |
| [SECURITY.md](SECURITY.md) | threat model, การควบคุมความปลอดภัย | Security |
| [TEST_PLAN.md](TEST_PLAN.md) | กลยุทธ์ทดสอบ อ้าง FR/NFR IDs | QA |
| [INSTALL.th.md](INSTALL.th.md) | ติดตั้งบนเซิร์ฟเวอร์ทีละขั้น (ไทย/อังกฤษ) | lead/DevOps |
| [DEPLOYMENT.md](DEPLOYMENT.md) | การ deploy บน VPS, backup, recovery | lead/DevOps |
| [ROADMAP.md](ROADMAP.md) | แผน Phase 0-8 | lead |
| [COST_ESTIMATION.md](COST_ESTIMATION.md) | ประมาณการค่าใช้จ่าย (THB) | doc-matrix |
| [research/](research/) | ผลวิจัย API ทางการ (Meta, X/TikTok/YouTube/LinkedIn/Pinterest, LINE/GBP/Bluesky/Mastodon, MCP) ตรวจ 2026-12-21 | research agents |

> หมายเหตุ: การตัดสินใจที่ต่างจาก requirement ทั้งหมดบันทึกเป็น ADR ใน [ARCHITECTURE.md#architecture-decision-records](ARCHITECTURE.md#architecture-decision-records) (เช่น การใช้ Go module เดียวกับหลาย `cmd/` แทน `/apps/api`, `/apps/worker` และการเลื่อน `/packages` ออกไปจนมี consumer ที่สอง)

## 10. สถานะโครงการ ณ 2026-12-21

| Phase | ขอบเขต | สถานะ |
| - | - | - |
| 0 Discovery & Planning | วิจัย API, feature matrix, cost, MVP, risk | ✅ งานวิจัยเสร็จ (`docs/research/`) เอกสาร requirement ชุดนี้คือผลลัพธ์ |
| 1 Foundation | repo, Docker Compose, PostgreSQL, Redis, Auth, Workspace, Brand, RBAC, Dashboard layout | ✅ backend ผ่าน test · ⏳ dashboard (apps/web) กำลังพัฒนา |
| 2 Core Publishing | Composer, Media, Calendar, Scheduling, Queue worker, Approval, Mock provider | ⏳ |
| 3 Real Social Integration | FB, IG, Threads, X, TikTok, YouTube, LINE OA, อื่น ๆ | ⏳ 🔑 |
| 4 MCP & CMS | MCP Server, ChatGPT, Ghost, WordPress, Webhooks, Google Sheets | ⏳ (มี `cmd/mcp-server` เป็น stub ที่จบด้วย exit code 2 โดยตั้งใจ) |
| 5 AI & Automation | AI generator, brand voice, automation builder, TCAS, smart scheduling | ⏳ |
| 6 Analytics | collection, dashboard, reports, cost tracking | ⏳ |
| 7 Production | security review, monitoring, backup, recovery testing | ⏳ |
| 8 SaaS Expansion | billing, subscription, public API, white label | ⏳ |
