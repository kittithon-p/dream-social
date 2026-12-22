# User Flows & Screen Inventory — Dream Social

> ในเอกสารนี้ “แบรนด์ A” และ “แบรนด์ B” เป็นชื่อสมมติ Dream Social ใช้ได้กับทุกแบรนด์ (ต้นฉบับ MASTER_PROMPT ยกแบรนด์ของเจ้าของ เช่น SunnyBooks มาเป็นตัวอย่าง)

> UX flows ของงานหลัก · อัปเดต 2026-12-21 · อ้างอิง [FUNCTIONAL_REQUIREMENTS.md](../FUNCTIONAL_REQUIREMENTS.md), [PRD.md](../PRD.md), [MCP_SPECIFICATION.md](../MCP_SPECIFICATION.md), [api/openapi.yaml](../../api/openapi.yaml)
>
> ป้ายสถานะ: ✅ Implemented (Phase 1) · 🧪 Mock/Simulated · ⏳ Planned (Phase N) · 🔑 Waiting for credentials/approval — flow ที่เป็น ⏳ คือ **การออกแบบ** ยังไม่มีโค้ด

## สารบัญ

| # | Flow | สถานะ | FR หลัก |
| - | - | - | - |
| 1 | [First-run bootstrap และ login พร้อม 2FA](#1-first-run-bootstrap-และ-login-พร้อม-2fa) | ✅ backend · ⏳ หน้าจอ (กำลังพัฒนา) | FR-AUTH-001, 003, 004, 013, 014 |
| 2 | [เชิญสมาชิกทีม](#2-เชิญสมาชิกทีม-invite-teammate) | ✅ backend · ⏳ หน้าจอ | FR-WS-005, FR-AUTH-007, 008, 014 |
| 3 | [เชื่อมบัญชีโซเชียล (OAuth) รวมกรณีล้มเหลว](#3-เชื่อมบัญชีโซเชียล-oauth-รวมกรณีล้มเหลว) | ⏳ Phase 3 · 🔑 | FR-SOC-014..017, 036 |
| 4 | [Compose → อนุมัติ → ตั้งเวลา → เผยแพร่ (partial failure + retry)](#4-compose--submit--approve--schedule--publish) | ⏳ Phase 2 (🧪 Mock) / 3 | FR-CMP, FR-APR, FR-SCH, FR-PUB |
| 5 | [แก้ไขหลังอนุมัติ → อนุมัติใหม่](#5-แก้ไขหลังอนุมัติ--อนุมัติใหม่) | ⏳ Phase 2 | FR-APR-013, 014, FR-CMP-021 |
| 6 | [Ghost webhook → AI drafts → อนุมัติ → ตั้งเวลา](#6-ghost-webhook--ai-drafts--approval--schedule) | ⏳ Phase 4 (AI Phase 5) · 🔑 | FR-CMS-001..024, FR-AI-013, 030 |
| 7 | [TCAS deadline reminder (รวมเลื่อนวันและยกเลิก)](#7-tcas-deadline-reminder-planning) | ⏳ Phase 5 | FR-TCAS-001..016 |
| 8 | [ChatGPT ผ่าน MCP: 2 คำสั่งตัวอย่าง](#8-chatgpt-ผ่าน-mcp) | ⏳ Phase 4 | FR-MCP-045, 046, 023, 051..058 |
| 9 | [Emergency stop](#9-emergency-stop) | ⏳ Phase 2 | FR-SCH-015, FR-NOTI-005 |
| 10 | [Screen inventory](#10-screen-inventory) | - | FR-UI-001..005 |

## 1. First-run bootstrap และ login พร้อม 2FA

ระบบไม่มีหน้า signup สาธารณะ (`ALLOW_SIGNUP=false` ค่าเริ่มต้น) ผู้ใช้คนแรกถูกสร้างจาก command line บนเซิร์ฟเวอร์ ✅

```mermaid
flowchart TD
  a1["Owner: ตั้งค่า .env - DATABASE_URL, REDIS_URL, ENCRYPTION_KEYS, APP_URL"] --> a2["api migrate up"]
  a2 --> a3["api bootstrap ด้วย BOOTSTRAP_EMAIL และ BOOTSTRAP_PASSWORD"]
  a3 --> a4{"มีผู้ใช้ในระบบแล้ว?"}
  a4 -->|"ใช่"| a5["ปฏิเสธ: bootstrap refused"]
  a4 -->|"ไม่"| a6{"รหัสผ่านยาว 12 ตัวขึ้นไปและไม่ซ้ำอีเมล?"}
  a6 -->|"ไม่"| a7["ล้มเหลว: แจ้งเหตุผล"]
  a6 -->|"ใช่"| a8["สร้าง owner + super admin, workspace, แบรนด์ตาม `BOOTSTRAP_BRANDS` (ถ้ามี) พร้อม default rules ใน transaction เดียว"]
  a8 --> a9["Owner เปิด /login"]
  a9 --> a10["POST /api/v1/auth/login"]
  a10 --> a11{"ผล"}
  a11 -->|"401 invalid_credentials"| a9
  a11 -->|"429 rate_limited"| a12["แสดงเวลารอจาก Retry-After"]
  a11 -->|"200 mfa_required"| a13["/login/mfa กรอก TOTP หรือ recovery code"]
  a11 -->|"200 ไม่มี 2FA"| a15["/dashboard"]
  a13 --> a14{"POST /api/v1/auth/mfa/verify"}
  a14 -->|"401 invalid_code"| a13
  a14 -->|"200"| a15
  a15 --> a16{"เปิด 2FA แล้ว?"}
  a16 -->|"ยัง"| a17["แถบแนะนำ: เปิด 2FA ที่ Settings - Security"]
  a17 --> a18["POST /me/2fa/setup แสดง QR และ secret"]
  a18 --> a19["POST /me/2fa/enable ด้วยรหัส 6 หลัก"]
  a19 --> a20["แสดง recovery codes 10 ชุดครั้งเดียว และส่งอีเมลแจ้งเตือนความปลอดภัย"]
```

```mermaid
sequenceDiagram
  autonumber
  actor O as Owner
  participant W as Web
  participant A as API
  participant DB as PostgreSQL
  participant R as Redis
  O->>W: กรอกอีเมลและรหัสผ่านที่ /login
  W->>A: POST /api/v1/auth/login
  A->>R: rate limit ต่อ IP และต่ออีเมล
  A->>DB: หา user, verify argon2id
  alt รหัสผิดหรือไม่มีบัญชี
    A->>DB: audit auth.login_failed
    A-->>W: 401 invalid_credentials (ข้อความเดียวกันทุกกรณี)
  else รหัสถูกและเปิด 2FA
    A->>DB: สร้าง session mfa_pending = true
    A-->>W: 200 mfa_required + cookie ds_session, ds_csrf
    O->>W: กรอก TOTP ที่ /login/mfa
    W->>A: POST /api/v1/auth/mfa/verify พร้อม X-CSRF-Token
    A->>DB: ตรวจ step ใหม่กว่า totp_last_step แล้วออก session ใหม่ (rotate)
    A-->>W: 200 user
  else รหัสถูกและไม่มี 2FA
    A->>DB: สร้าง session, audit auth.login
    A-->>W: 200 user + cookies
  end
  W->>A: GET /api/v1/me
  A-->>W: user + workspaces + role
  W-->>O: แสดง /dashboard
```

## 2. เชิญสมาชิกทีม (Invite teammate)

```mermaid
sequenceDiagram
  autonumber
  actor O as Owner
  participant W as Web /team
  participant A as API
  participant DB as PostgreSQL
  participant S as Scheduler
  participant K as Worker
  actor N as Invitee
  O->>W: กรอกอีเมล เลือก role และแบรนด์ที่เห็นได้
  W->>A: POST /workspaces/{id}/invitations
  A->>A: ตรวจ members.manage และ Access.Covers(role)
  alt role มีสิทธิ์เกินผู้เชิญ
    A-->>W: 403 role_escalation
  else มีคำเชิญค้างของอีเมลนี้
    A-->>W: 422 หรือ 409 พร้อมเหตุผล
  else ผ่าน
    A->>DB: tx: invitation (token hash, หมดอายุ 7 วัน) + outbox email เข้ารหัส + audit invitation.create
    A-->>W: 201
  end
  S->>DB: relay outbox (FOR UPDATE SKIP LOCKED)
  S->>K: Asynq task (TaskID = event id)
  K->>N: อีเมลเชิญภาษาไทยพร้อมลิงก์ /invite?token=
  N->>W: เปิดลิงก์
  W->>A: GET /api/v1/invitations/lookup?token=
  A-->>W: ชื่อ workspace, role, user_exists
  alt ผู้ใช้ใหม่
    N->>W: ตั้งชื่อและรหัสผ่าน
    W->>A: POST /api/v1/invitations/accept
    A->>DB: tx: สร้าง user + membership + brand restriction + ปิดคำเชิญ + audit member.join
    A-->>W: 200 + session
  else มีบัญชีอยู่แล้ว
    N->>W: ล็อกอินเป็นอีเมลนั้นก่อน หรือกรอกรหัสผ่านของบัญชี
    W->>A: POST /api/v1/invitations/accept
    A-->>W: 200 หรือ 401 sign_in_required
  end
  Note over N,A: ลิงก์ใช้ได้ครั้งเดียว ใช้ซ้ำได้ 404
```

ผลลัพธ์: สมาชิกที่ถูกจำกัดแบรนด์เห็นเฉพาะแบรนด์ที่ได้รับ ข้อมูลแบรนด์อื่นตอบ 404 (✅ `TestRBACAndBrandScopedMembers`) และ owner สามารถ suspend หรือนำออกได้ทันที (✅ `TestSuspendedMemberLosesAccess`)

## 3. เชื่อมบัญชีโซเชียล (OAuth) รวมกรณีล้มเหลว

⏳ Phase 3 · 🔑 ต้องมี app credentials ของแต่ละแพลตฟอร์มใน workspace (Meta Mode A = แอปของเจ้าของเอง) · LINE OA ใช้ฟอร์มกรอก channel credentials แทน OAuth

```mermaid
sequenceDiagram
  autonumber
  actor U as Owner
  participant W as Web /social-accounts
  participant A as API
  participant DB as PostgreSQL
  participant P as Provider OAuth
  U->>W: เลือกแบรนด์ A แล้วกด เชื่อม Instagram
  W->>A: POST connect request
  A->>A: ตรวจ social_accounts.manage และสิทธิ์แบรนด์
  alt ยังไม่ตั้งค่า Meta app ใน workspace
    A-->>W: 409 พร้อมเหตุผลว่ายังไม่ตั้งค่า app credentials
    W-->>U: พาไป Integrations เพื่อกรอก App ID และ Secret พร้อมคู่มือ
  else พร้อม
    A->>DB: เก็บ state เข้ารหัส + PKCE verifier + brand id (อายุ 10 นาที)
    A-->>W: authorize URL
    W->>P: redirect ไปหน้า consent
    alt ผู้ใช้กดยกเลิก
      P->>A: callback error=access_denied
      A-->>W: แจ้งว่ายกเลิกการเชื่อมต่อ ไม่สร้างบัญชี
    else อนุมัติ
      P->>A: callback code + state
      A->>A: ตรวจ state ตรงและไม่หมดอายุ
      A->>P: แลก code เป็น token
      A->>P: ดึงรายการบัญชีหรือเพจที่ผู้ใช้จัดการได้
      A-->>W: ให้ผู้ใช้เลือกบัญชี
      U->>W: เลือก IG Business ของ แบรนด์ A
      W->>A: confirm account
      A->>P: account validation - ประเภทบัญชี, scopes, สิทธิ์ CREATE_CONTENT, โควตา
      alt scope ไม่ครบ หรือเป็นบัญชีส่วนตัว
        A-->>W: 422 พร้อมวิธีแก้ เช่น เปลี่ยนเป็นบัญชี Business แล้วลองใหม่
      else บัญชีผูกกับแบรนด์อื่นอยู่แล้ว
        A-->>W: 409 บัญชีผูกกับแบรนด์อื่นอยู่ ต้องให้ผู้ดูแลยืนยันการย้าย
      else ผ่าน
        A->>DB: tx: social_accounts + social_credentials (AES-256-GCM, AAD ผูก account id) + audit social_account.connect
        A->>DB: outbox: health check และ token refresh schedule
        A-->>W: connected พร้อม capabilities และวันหมดอายุ token
      end
    end
  end
```

กรณีล้มเหลวอื่นที่ต้องแสดงในหน้า Social Accounts: `state_mismatch` (ลิงก์หมดอายุ), provider ล่ม (ลองใหม่), app อยู่ใน development mode แต่ผู้ใช้ไม่มี role บนแอป (แนะนำเพิ่มเป็น tester), TikTok ยังไม่ผ่าน audit (เชื่อมได้แต่โพสต์ได้แบบ private/draft เท่านั้น)

## 4. Compose → submit → approve → schedule → publish

⏳ Phase 2 ด้วย Mock Provider 🧪 · Phase 3 กับ provider จริง · ตัวอย่าง: โพสต์ไป Facebook และ Instagram, Facebook สำเร็จแต่ Instagram ล้มเหลว แล้ว retry เฉพาะ Instagram

```mermaid
flowchart TD
  c1["Creator เปิด /posts/new เลือกแบรนด์และบัญชี FB + IG"] --> c2["เขียนแคปชันกลาง ปรับรายแพลตฟอร์ม แนบรูป ใส่ alt text"]
  c2 --> c3["Auto save เป็น DRAFT version 1"]
  c3 --> c4{"Pre-validation ทุกปลายทางผ่าน?"}
  c4 -->|"ไม่"| c2
  c4 -->|"ผ่าน"| c5["Submit for Approval: approval request ผูก version 1"]
  c5 --> c6{"Reviewer ตัดสิน"}
  c6 -->|"Request changes"| c2
  c6 -->|"Reject"| c7["REJECTED"]
  c6 -->|"Approve version 1"| c8["APPROVED"]
  c8 --> c9["Schedule หรือ Add to Queue: ตรวจระยะห่าง 2 ชม. daily limit blackout วันหมดอายุ โพสต์ซ้ำ"]
  c9 --> c10["SCHEDULED"]
  c10 --> c11["ถึงเวลา: scheduler ตรวจแบรนด์ วันหมดอายุ version ที่อนุมัติ แล้วเขียน outbox"]
  c11 --> c12["QUEUED แล้ว PROCESSING ต่อ target"]
  c12 --> c13["FB target: PUBLISHED เก็บ post id และ URL"]
  c12 --> c14["IG target: error 5xx retry ด้วย backoff จนครบ"]
  c14 --> c15["IG target: FAILED"]
  c13 --> c16["โพสต์: PARTIALLY_PUBLISHED และแจ้งเตือน"]
  c15 --> c16
  c16 --> c17["ผู้ใช้กด Retry ที่ IG ใน /failed"]
  c17 --> c18{"ยังไม่หมดอายุ และยังอนุมัติ version ล่าสุด?"}
  c18 -->|"ไม่"| c19["EXPIRED หรือต้องอนุมัติใหม่"]
  c18 -->|"ใช่"| c20["Queue เฉพาะ IG target"]
  c20 --> c21["IG PUBLISHED และโพสต์เป็น PUBLISHED"]
```

```mermaid
sequenceDiagram
  autonumber
  participant S as Scheduler
  participant DB as PostgreSQL
  participant Q as Redis Asynq
  participant K as Worker
  participant FB as Facebook API
  participant IG as Instagram API
  S->>DB: หา targets ที่ถึงเวลา (FOR UPDATE SKIP LOCKED)
  S->>DB: ตรวจ brand ownership, emergency stop, pause, expiry, approved version
  S->>DB: tx: targets QUEUED + outbox events
  S->>Q: enqueue (TaskID = event id)
  Q->>K: task FB target
  K->>DB: lock target, ตรวจซ้ำ brand และ stop flag, mark PROCESSING + attempt 1
  K->>FB: publish พร้อม Page token (refresh ถ้าใกล้หมดอายุ)
  FB-->>K: 200 post id
  K->>DB: target PUBLISHED + external_post_id + external_url
  Q->>K: task IG target
  K->>DB: lock target, ตรวจซ้ำ, attempt 1
  K->>IG: create container ด้วย signed URL อายุพอ
  IG-->>K: 500
  K->>DB: บันทึก attempt ล้มเหลว, retry ด้วย backoff + jitter
  alt timeout หลังส่ง media_publish
    K->>DB: target UNKNOWN, สร้างงาน reconcile
    K->>IG: list media ล่าสุดของบัญชีแล้ว match
    IG-->>K: ไม่พบ
    K->>DB: target พร้อม retry (ไม่ส่งซ้ำจนกว่า reconcile เสร็จ)
  else ล้มเหลวจนครบจำนวน
    K->>DB: target FAILED, post PARTIALLY_PUBLISHED, outbox notification
  end
  Note over K,IG: Manual retry ส่งเฉพาะ IG target ที่ FAILED เท่านั้น FB ไม่มี attempt ใหม่
```

## 5. แก้ไขหลังอนุมัติ → อนุมัติใหม่

```mermaid
flowchart TD
  e1["โพสต์ APPROVED หรือ SCHEDULED อนุมัติที่ version 3"] --> e2["Editor แก้ไขโพสต์"]
  e2 --> e3{"สถานะปัจจุบัน"}
  e3 -->|"PROCESSING หรือ PUBLISHED"| e4["แก้ไม่ได้: แจ้งว่ากำลังเผยแพร่หรือเผยแพร่แล้ว เสนอแก้บนแพลตฟอร์มที่รองรับ"]
  e3 -->|"APPROVED SCHEDULED QUEUED PAUSED"| e5{"เป็นการเปลี่ยนสำคัญ?"}
  e5 -->|"ไม่ใช่ เช่น แท็กภายใน"| e6["บันทึก การอนุมัติยังมีผล"]
  e5 -->|"ใช่: ข้อความ สื่อ ปลายทาง ลิงก์ วันที่ หรือเวลาตาม policy"| e7["สร้าง version 4 การอนุมัติ version 3 เป็น invalidated"]
  e7 --> e8["targets ออกจากคิว กลับเป็น PENDING_REVIEW"]
  e8 --> e9["แจ้ง reviewer พร้อม diff version 3 กับ 4"]
  e9 --> e10{"Reviewer"}
  e10 -->|"Approve version 4"| e11["ตรวจกฎอีกครั้งแล้วกลับเป็น SCHEDULED"]
  e10 -->|"Request changes"| e12["DRAFT"]
  e11 --> e13["Worker ตรวจว่า version ที่จะส่งตรงกับที่อนุมัติก่อนเรียก provider"]
```

กรณี race: ถ้ามีการแก้ไขระหว่างที่ worker กำลังจะส่ง worker ตรวจ `approved_version_id = current_version_id` ภายใต้ row lock ก่อนเรียก provider ถ้าไม่ตรงจะไม่ส่งทั้งสองเวอร์ชัน (FR-APR-013)

## 6. Ghost webhook → AI drafts → approval → schedule

⏳ Phase 4 (MVP ใช้ content template) · AI caption ⏳ Phase 5 หรือเร็วกว่านั้นถ้าเจ้าของอนุมัติ (PRD Q6) · 🔑 Ghost Admin API key, AI provider key

```mermaid
sequenceDiagram
  autonumber
  participant G as Ghost CMS
  participant A as API webhook endpoint
  participant DB as PostgreSQL
  participant K as Worker
  participant AI as AI Provider
  participant S3 as S3 dream-social-media
  actor R as Reviewer
  G->>A: POST webhook post.published
  A->>A: ตรวจ signature และ timestamp
  alt signature ผิด
    A-->>G: 401 และบันทึก audit
  else ถูกต้อง
    A->>DB: tx: บันทึก delivery (dedupe key) + outbox cms.article_received
    A-->>G: 200 ภายใน 2 วินาที
  end
  K->>DB: map website ไปยังแบรนด์ A
  K->>G: Admin API ดึงบทความเต็ม
  K->>DB: ตรวจบทความซ้ำ และวันหมดอายุ
  alt ซ้ำหรือหมดอายุแล้ว
    K->>DB: automation run skipped พร้อมเหตุผล
  else ผ่าน
    K->>AI: สร้างแคปชัน FB IG Threads ด้วย brand voice และเนื้อหาบทความเท่านั้น
    AI-->>K: แคปชันแต่ละแพลตฟอร์ม
    K->>K: fact check วันที่ ตัวเลข ค่าใช้จ่าย เทียบบทความ และ forbidden words
    K->>S3: ดึงและ resize feature image ไป images/YYYY-MM/
    K->>DB: tx: post + version + targets DRAFT ผูก source, ai_usage, submit approval, เวลาที่เสนอจาก slot
    K->>R: แจ้งเตือน มีโพสต์รออนุมัติ
  end
  R->>A: อนุมัติ (หรือแก้จุดที่ fact check ไฮไลต์ก่อน)
  A->>DB: targets SCHEDULED ตามเวลาที่เสนอหลังตรวจกฎ
  Note over K,G: หลังเผยแพร่ worker บันทึก post id และ URL แล้วอัปเดตสถานะกลับ Ghost และตั้งงานเก็บ analytics
```

```mermaid
flowchart LR
  u1["Ghost: post.edited"] --> u2["โพสต์ที่ยังไม่เผยแพร่ของบทความนี้ PAUSED เหตุผล source_changed"]
  u2 --> u3["Reviewer ดู diff ของบทความ แก้หรือยืนยัน แล้วอนุมัติใหม่"]
  u4["Ghost: post.unpublished"] --> u5["โพสต์ที่ยังไม่เผยแพร่ทั้งหมด CANCELLED ทันที"]
  u5 --> u6["แจ้ง owner ว่ามีโพสต์ที่เผยแพร่แล้วซึ่งลิงก์อาจเสีย"]
```

## 7. TCAS deadline reminder planning

⏳ Phase 5 · ตัวอย่างรายการ: เปิดรับ 2027-01-10, ปิดรับ 2027-01-31 เวลา 16:30, บทความเผยแพร่ 2026-12-22

```mermaid
flowchart TD
  t1["Sync จาก Google Sheets, Ghost custom fields หรือกรอกเอง"] --> t2["Upsert รายการด้วย natural key: ปี รอบ มหาวิทยาลัย คณะ สาขา"]
  t2 --> t3{"มีการเปลี่ยนแปลง?"}
  t3 -->|"ไม่มี"| t4["ไม่ทำอะไร ไม่สร้างโพสต์ซ้ำ"]
  t3 -->|"รายการใหม่"| t5{"verification_status = verified?"}
  t3 -->|"วันเปิดหรือปิดเปลี่ยน"| t20["ดู flow การเลื่อนวัน"]
  t3 -->|"ประกาศถูกยกเลิก"| t30["ดู flow การยกเลิก"]
  t5 -->|"ไม่"| t6["คิวรอตรวจสอบข้อมูล TCAS"]
  t5 -->|"ใช่"| t7["คำนวณ 7 offsets เวลาเริ่มต้น 09:00 Asia/Bangkok"]
  t7 --> t8{"ทราบเวลาปิดรับ?"}
  t8 -->|"ไม่ทราบ"| t9["Reminder วันสุดท้าย และ expires_at ส่งเข้าตรวจ ห้ามเดาเวลา"]
  t8 -->|"ทราบ"| t10["วันสุดท้าย: ไม่ช้ากว่าเวลาปิด ลบ 3 ชม."]
  t9 --> t11["กรองเฉพาะ offset ที่ยังอยู่ในอนาคต"]
  t10 --> t11
  t11 --> t12["Upsert reminders ด้วย unique key: record, offset, account"]
  t12 --> t13["สร้าง draft จาก template ที่ใช้ข้อมูล verified เท่านั้น"]
  t13 --> t14["Approval แล้ว SCHEDULED ตามกฎแบรนด์"]
```

```mermaid
gantt
  title ตัวอย่างแผนโพสต์เตือน TCAS
  dateFormat YYYY-MM-DD
  axisFormat %d/%m
  section ช่วงรับสมัคร
  เปิดรับถึงปิดรับ :active, w1, 2027-01-10, 2027-01-31
  section Reminders
  วันที่เผยแพร่บทความ :milestone, m0, 2026-12-22, 0d
  ก่อนเปิดรับ 3 วัน :milestone, m1, 2027-01-07, 0d
  วันเปิดรับ :milestone, m2, 2027-01-10, 0d
  ก่อนปิดรับ 7 วัน :milestone, m3, 2027-01-24, 0d
  ก่อนปิดรับ 3 วัน :milestone, m4, 2027-01-28, 0d
  ก่อนปิดรับ 1 วัน :milestone, m5, 2027-01-30, 0d
  วันสุดท้าย :milestone, m6, 2027-01-31, 0d
```

```mermaid
sequenceDiagram
  autonumber
  participant SRC as TCAS source
  participant K as Worker sync
  participant DB as PostgreSQL
  actor R as Reviewer
  actor O as Owner
  SRC->>K: ข้อมูลรอบใหม่ source_updated_at เปลี่ยน
  alt วันปิดรับเลื่อนจาก 31 ม.ค. เป็น 7 ก.พ.
    K->>DB: tx: reminders ที่ยังไม่เผยแพร่ของรายการนี้ เป็น PAUSED เหตุผล deadline_changed
    K->>DB: คำนวณ offset ใหม่, offset ที่กลายเป็นอดีต CANCELLED, offset ใหม่ถูกสร้าง
    K->>DB: สร้าง version ใหม่ที่มีวันที่ใหม่ สถานะ PENDING_REVIEW
    K->>R: แจ้งเตือนพร้อม diff ของวันที่
    R->>DB: อนุมัติ แล้ว reminders กลับเป็น SCHEDULED ตามเวลาใหม่
  else ประกาศถูกยกเลิก
    K->>DB: tx: ทุก reminder ที่ยังไม่เผยแพร่ รวม QUEUED เป็น CANCELLED
    Note over K,DB: worker ตรวจสถานะใต้ row lock ก่อนเรียก provider งานที่ QUEUED จึงไม่ถูกส่ง
    K->>O: แจ้งเตือนพร้อมรายการโพสต์ที่เผยแพร่ไปแล้ว เพื่อพิจารณาลบหรือแก้
  end
```

## 8. ChatGPT ผ่าน MCP

⏳ Phase 4 · การเชื่อมต่อใช้ OAuth 2.1 + PKCE (ChatGPT ไม่รองรับ API key) · สิทธิ์จริง = OAuth scope ∩ RBAC ของผู้ใช้ ∩ แบรนด์ · ChatGPT ขอการยืนยันก่อนเรียก tool ที่ไม่มี `readOnlyHint: true` และ Dream Social บังคับ `confirmation_token` จาก dry-run สำหรับ `publish_post`, `retry_failed_post`, `cancel_post`, `pause_queue` (ค่าเริ่มต้นตาม [MCP_SPECIFICATION.md](../MCP_SPECIFICATION.md) §5.3)

### 8.1 "สร้างโพสต์จากบทความนี้ลง Facebook และ Instagram"

```mermaid
sequenceDiagram
  autonumber
  actor U as Owner
  participant C as ChatGPT
  participant M as MCP server
  participant A as Core services
  participant DB as PostgreSQL
  U->>C: สร้างโพสต์จากบทความนี้ลง Facebook และ Instagram พร้อม URL
  C->>M: tools/call list_social_accounts (social:read)
  M->>A: authn token aud และ scope, authz posts.read, brand filter
  A-->>M: บัญชีที่ผู้ใช้เข้าถึงได้
  M-->>C: FB Page และ IG ของ แบรนด์ A
  C->>U: ขอยืนยัน write action import_article
  U->>C: ยืนยัน
  C->>M: import_article url, idempotency_key
  M->>A: ตรวจ social:draft และ posts.draft
  A->>A: fetch แบบป้องกัน SSRF, map โดเมนเป็นแบรนด์, ตรวจซ้ำและวันหมดอายุ
  alt โดเมนเป็นของแบรนด์ที่ผู้ใช้ไม่มีสิทธิ์
    M-->>C: isError not_found
  else ผ่าน
    A->>DB: tx: article + audit tool call
    M-->>C: article_id และ brand แบรนด์ A
    C->>M: generate_social_posts article_id, targets FB และ IG, idempotency_key
    A->>DB: tx: drafts 2 targets + audit
    C->>M: submit_for_approval post_id, idempotency_key
    A->>DB: PENDING_REVIEW + แจ้ง reviewer
    M-->>C: สถานะ PENDING_REVIEW และลิงก์ไปหน้า Approvals
    C-->>U: สร้าง draft แล้ว 2 แพลตฟอร์ม รอการอนุมัติ ยังไม่เผยแพร่
  end
  Note over C,M: ถ้า model เรียกซ้ำด้วย idempotency_key เดิม ได้ผลเดิมพร้อม idempotent_replay true
```

### 8.2 "หยุดโพสต์ของ แบรนด์ A ทั้งหมดชั่วคราว"

```mermaid
sequenceDiagram
  autonumber
  actor U as Owner
  participant C as ChatGPT
  participant M as MCP server
  participant A as Core services
  participant DB as PostgreSQL
  U->>C: หยุดโพสต์ของ แบรนด์ A ทั้งหมดชั่วคราว
  C->>M: list_brands
  M-->>C: แบรนด์ A brand_id
  C->>M: pause_queue brand_id, dry_run true
  alt token มีแค่ social:read social:draft
    M-->>C: HTTP 403 insufficient_scope scope social:schedule
    C->>U: ขอ re-authorize เพื่อเพิ่มสิทธิ์ schedule
    U->>C: consent social:schedule
    C->>M: pause_queue brand_id, dry_run true
  end
  M->>A: authz queue.control ของผู้ใช้ในแบรนด์นี้
  alt ผู้ใช้เป็น editor ไม่มี queue.control
    M-->>C: isError forbidden
    C-->>U: แจ้งว่าไม่มีสิทธิ์หยุดคิว
  else มีสิทธิ์
    A->>DB: นับโพสต์ที่จะได้รับผล ไม่เปลี่ยนข้อมูล, audit pause_queue.dry_run
    M-->>C: would_change 12 posts, warnings 1 post กำลัง PROCESSING, confirmation_token อายุ 5 นาที
    C->>U: สรุปผลกระทบและขอยืนยัน
    U->>C: ยืนยัน
    C->>M: pause_queue brand_id, confirmation_token, idempotency_key
    M->>M: ตรวจ confirmation_token: ผู้ใช้ client tool args เดิม ยังไม่หมดอายุและยังไม่ถูกใช้
    A->>DB: tx: queue paused + targets PAUSED + audit + outbox notification
    M-->>C: paused 12 posts, แบรนด์ B ไม่ได้รับผล
    C-->>U: หยุดคิว แบรนด์ A แล้ว ใช้คำสั่ง resume เพื่อเริ่มต่อ
  end
```

## 9. Emergency stop

⏳ Phase 2 · ต่างจาก pause queue ตรงที่มีผลทั้ง workspace (หรือทั้งแบรนด์) ทันที รวมงานที่ `QUEUED` แล้ว และพยายามยกเลิก native scheduled post ที่ฝากไว้กับแพลตฟอร์ม (ถ้าใช้)

```mermaid
flowchart TD
  s1["Owner กด Emergency Stop ที่ Dashboard หรือ Settings"] --> s2["ยืนยันด้วยการพิมพ์ชื่อ workspace หรือแบรนด์ และ re-auth"]
  s2 --> s3{"มี queue.control?"}
  s3 -->|"ไม่"| s4["403 และ audit"]
  s3 -->|"มี"| s5["tx: ตั้ง stop flag + audit + outbox notification"]
  s5 --> s6["Scheduler หยุด dispatch งานใหม่ทันที"]
  s5 --> s7["Worker ตรวจ stop flag ก่อนเรียก provider ทุกครั้ง"]
  s6 --> s8["SCHEDULED และ QUEUED เป็น PAUSED"]
  s7 --> s8
  s5 --> s9["งานที่ PROCESSING ทำต่อจนจบ ดึงกลับกลางคำขอไม่ได้ และรายงานรายการ"]
  s5 --> s10{"มี native scheduled post บนแพลตฟอร์ม?"}
  s10 -->|"มี และยกเลิกผ่าน API ได้"| s11["ยกเลิกหรือลบบนแพลตฟอร์ม"]
  s10 -->|"ยกเลิกไม่ได้"| s12["แสดงรายการที่ต้องจัดการด้วยมือ"]
  s8 --> s13["แจ้ง owner และ admin ทุกคน in-app และอีเมล"]
  s13 --> s14["ปลด Emergency Stop: ผู้มี queue.control เลือกวิธีจัดการโพสต์ที่เลยเวลา"]
  s14 --> s15["ตรวจวันหมดอายุและกฎอีกครั้ง ก่อนกลับเป็น SCHEDULED"]
```

## 10. Screen inventory

Route ของ `apps/web` (Next.js App Router) ไม่มี workspace ใน URL — workspace ปัจจุบันเลือกจาก workspace switcher บน sidebar · เมนูจัดกลุ่ม Content (1-10) / Insights (11-13) / Workspace (14-20) ตาม §12 · หน้าที่ phase ยังไม่ถึงแสดง empty state ที่บอก phase (ไม่แสดงข้อมูลจำลอง)

สถานะหน้าจอ ณ 2026-12-21: หน้าที่ต่อ API ของ Phase 1 กำลังพัฒนาโดยทีม web (backend API ✅ มี test แล้ว) จึงติดป้าย ⏳ Phase 1 จนกว่า `make web-check` และการทดสอบหน้าจอจะผ่าน

### 10.1 Auth screens

| Route | หน้าที่ | Loading | Empty | Error | Success | สถานะ |
| - | - | - | - | - | - | - |
| `/login` | อีเมล + รหัสผ่าน, ปุ่ม Google (เมื่อ `google_enabled`) | ปุ่ม disabled + spinner | - | `invalid_credentials`, `rate_limited` พร้อมเวลารอ | ไป `/login/mfa` หรือ `/dashboard` | ⏳ Phase 1 (API ✅) |
| `/login/mfa` | กรอก TOTP หรือ recovery code | spinner | - | `invalid_code`, หมดเวลา session ชั่วคราว | ไป `/dashboard` | ⏳ Phase 1 (API ✅) |
| `/forgot-password` | ขอลิงก์รีเซ็ต | spinner | - | rate limit | ข้อความกลาง "ถ้ามีบัญชีจะได้รับอีเมล" (กัน enumeration) | ⏳ Phase 1 (API ✅) |
| `/reset-password?token=` | ตั้งรหัสใหม่ | spinner | - | `invalid_token`, รหัสสั้นกว่า 12 | แจ้งสำเร็จ ไป `/login` | ⏳ Phase 1 (API ✅) |
| `/invite?token=` | ดูคำเชิญ ตั้งชื่อ/รหัส หรือล็อกอิน | skeleton ของการ์ดคำเชิญ | - | ลิงก์หมดอายุ/ใช้แล้ว, `sign_in_required`, `already_member` | เข้า workspace | ⏳ Phase 1 (API ✅) |
| `/register` | แสดงเฉพาะ `signup_enabled = true` | spinner | - | validation | สร้างบัญชี | ⏳ Phase 1 (API ✅, ปิดเป็นค่าเริ่มต้น) |

### 10.2 Main navigation (20 items)

| # | เมนู | Route | เนื้อหาหลัก | Permission ขั้นต่ำ | Loading | Empty | Error | Success feedback | สถานะ |
| -: | - | - | - | - | - | - | - | - | - |
| 1 | Dashboard | `/dashboard` | โพสต์วันนี้ รออนุมัติ ตั้งเวลา ล้มเหลว โพสต์ถัดไป ปฏิทินย่อ Social Account Health, Token Expiration, Engagement Overview, API Usage และค่าใช้จ่าย | `workspace.read` | skeleton ต่อ widget | widget ที่ phase ยังไม่ถึง: "จะพร้อมใน Phase N"; ไม่มีแบรนด์: CTA สร้างแบรนด์ | error ต่อ widget พร้อมปุ่มลองใหม่ (หน้าไม่ล่มทั้งหน้า) | - | ⏳ Phase 1 layout (จำนวนแบรนด์/สมาชิก/2FA/กิจกรรมล่าสุด) · widget โพสต์ ⏳ Phase 2-6 |
| 2 | Create Post | `/posts/new` | Composer: บัญชี แคปชันกลาง/รายแพลตฟอร์ม สื่อ preview ตัวเลือกการเผยแพร่ | `posts.draft` | skeleton ของ editor | ไม่มีบัญชีโซเชียล: CTA เชื่อมบัญชี | validation ต่อปลายทาง, capability ปิดพร้อมเหตุผล, auto save ล้มเหลว | "บันทึกแล้ว", "ส่งอนุมัติแล้ว", "ตั้งเวลาแล้ว 09:00 น." | ⏳ Phase 2 |
| 3 | Calendar | `/calendar` | เดือน/สัปดาห์/วัน/รายการ ลากวาง filter ค้นหา | `posts.read` | skeleton grid | "ยังไม่มีโพสต์ในช่วงนี้" + CTA สร้างโพสต์ | reschedule ถูกปฏิเสธพร้อมเหตุผล (การ์ดเด้งกลับ) | toast เลื่อนเวลาสำเร็จ | ⏳ Phase 2 |
| 4 | Queue | `/queue` | คิวต่อบัญชี slot ว่าง pause/resume | `posts.read` (+ `queue.control` สำหรับ pause) | skeleton list | "ยังไม่ได้ตั้ง posting slots" + CTA ตั้งค่า | สถานะ pause/emergency stop เป็นแถบเตือน | toast pause/resume | ⏳ Phase 2 |
| 5 | Drafts | `/drafts` | draft ที่ยังไม่ส่ง กรองแบรนด์/ผู้สร้าง/แหล่ง (AI/CMS) | `posts.read` | skeleton list | "ไม่มีแบบร่าง" | โหลดไม่สำเร็จ | duplicate/ลบสำเร็จ | ⏳ Phase 2 |
| 6 | Approvals | `/approvals` | คิวรออนุมัติ diff ระหว่างเวอร์ชัน ความเห็น approve/reject/request changes | `posts.approve` (ดูได้ด้วย `posts.read`) | skeleton | "ไม่มีงานรออนุมัติ" | `version_conflict` (มีการแก้ระหว่างตรวจ) | "อนุมัติแล้ว" พร้อมเวลาที่จะเผยแพร่ | ⏳ Phase 2 |
| 7 | Published | `/published` | โพสต์ที่เผยแพร่ ลิงก์ไปแพลตฟอร์ม สถานะต่อปลายทาง | `posts.read` | skeleton | "ยังไม่มีโพสต์ที่เผยแพร่" | - | - | ⏳ Phase 2 (🧪 Mock ติดป้าย) / 3 |
| 8 | Failed Posts | `/failed` | target ที่ FAILED/UNKNOWN เหตุผลภาษาไทย timeline ปุ่ม retry/reconcile | `posts.read` (+ `posts.publish` สำหรับ retry) | skeleton | "ไม่มีโพสต์ที่ล้มเหลว" | retry ถูกปฏิเสธ (หมดอายุ/ต้องอนุมัติใหม่) | "ส่งเข้าคิวใหม่เฉพาะ Instagram แล้ว" | ⏳ Phase 2 |
| 9 | Media Library | `/media` | โฟลเดอร์ แท็ก ค้นหา preview อัปโหลด usage history | `media.read` (+ `media.manage`) | skeleton grid | "ยังไม่มีสื่อ" + ปุ่มอัปโหลด | ชนิด/ขนาดไฟล์ไม่ผ่าน, S3 ไม่พร้อม | progress อัปโหลดและ "อัปโหลดแล้ว" | ⏳ Phase 2 🔑 S3 |
| 10 | Campaigns | `/campaigns` | แคมเปญ ช่วงเวลา โพสต์ในแคมเปญ | `campaigns.manage` (ดูด้วย `posts.read`) | skeleton | "ยังไม่มีแคมเปญ" | validation ช่วงวันที่ | สร้าง/แก้สำเร็จ | ⏳ Phase 2 |
| 11 | Analytics | `/analytics` | metric ตามช่วงเวลา เปรียบเทียบแพลตฟอร์ม/แบรนด์ export | `analytics.read` | skeleton chart | "ยังไม่มีข้อมูล" / ค่า N/A ต่อ metric | provider ไม่ตอบ (แสดงเวลาที่อัปเดตล่าสุด) | export พร้อมดาวน์โหลด | ⏳ Phase 6 |
| 12 | AI Assistant | `/ai` | สร้าง/ปรับแคปชัน repurpose บทความ งบคงเหลือ | `ai.use` | streaming indicator | "ยังไม่ได้ตั้งค่า AI provider" | `ai_budget_exceeded`, fact check ไม่ผ่าน (ไฮไลต์) | "สร้าง draft แล้ว" | ⏳ Phase 5 🔑 |
| 13 | Automation | `/automation` | รายการ automation builder ประวัติ run | `automation.read` (+ `automation.manage`) | skeleton | "ยังไม่มี automation" + template Ghost | validation, `loop_detected` | test dry-run ผ่าน, เปิดใช้งานแล้ว | ⏳ Phase 5 (Ghost → drafts Phase 4) |
| 14 | Social Accounts | `/social-accounts` | บัญชีต่อแบรนด์ health token expiry capability เชื่อม/ตัด | `social_accounts.read` (+ `.manage`) | skeleton | "ยังไม่ได้เชื่อมบัญชี" + ปุ่มเชื่อม | OAuth ล้มเหลว (ดู flow 3), `reauth_required` | "เชื่อมต่อแล้ว" | ⏳ Phase 3 🔑 |
| 15 | Brands | `/brands`, `/brands/new`, `/brands/[brandId]` | รายการแบรนด์ ฟอร์มแบรนด์ AI settings publishing rules approval policy เว็บไซต์ | `brands.read` (+ `brands.manage`, `websites.manage`) | skeleton | "ยังไม่มีแบรนด์" + CTA | `validation_failed` ต่อ field, slug ซ้ำ, 404 แบรนด์นอกสิทธิ์ | "บันทึกแล้ว" | ⏳ Phase 1 (API ✅ `TestBrandCRUDAndValidation`) |
| 16 | Team | `/team` | สมาชิก คำเชิญ role/custom role | `members.read` (+ `members.manage`, `roles.manage`) | skeleton | "ยังไม่มีสมาชิกอื่น" + ปุ่มเชิญ | `role_escalation`, `self_change`, `system_role` | "ส่งคำเชิญแล้ว" | ⏳ Phase 1 (API ✅) |
| 17 | Integrations | `/integrations` | Ghost/WordPress/RSS/Sheets/webhooks และ platform app credentials | `integrations.manage` | skeleton | "ยังไม่มีการเชื่อมต่อ" | ทดสอบการเชื่อมต่อล้มเหลว | "เชื่อมต่อสำเร็จ" | ⏳ Phase 3-4 🔑 |
| 18 | API & MCP | `/api-mcp` | API keys (scope, แบรนด์, AI agent), คู่มือเชื่อม MCP, รายการ OAuth client ที่เชื่อม | `api_keys.manage` (session เท่านั้น) | skeleton | "ยังไม่มี API key" | validation (เช่น AI key ขอ `posts.approve`) | แสดง token ครั้งเดียวพร้อมปุ่มคัดลอก | ⏳ Phase 1 API keys (API ✅ `TestAPIKeysAndAIAgentLimits`) · MCP ⏳ Phase 4 |
| 19 | Activity Logs | `/activity` | audit log แบบ cursor กรองตาม action/ผู้ใช้ | `audit.read` | skeleton table | "ยังไม่มีกิจกรรม" | โหลดไม่สำเร็จ | - | ⏳ Phase 1 (API ✅) |
| 20 | Settings | `/settings?tab=profile\|security\|workspace` | โปรไฟล์ ภาษา timezone, รหัสผ่าน 2FA sessions, ตั้งค่า workspace, (อนาคต) notifications, emergency stop | ผู้ใช้ทุกคน (workspace tab ต้อง `workspace.manage`) | skeleton form | - | `validation_failed`, รหัสเดิมไม่ถูก | "บันทึกแล้ว", recovery codes แสดงครั้งเดียว | ⏳ Phase 1 (API ✅ `TestTwoFactorFlow`, `TestSessionsDeviceManagement`) |

### 10.3 Navigation map

```mermaid
flowchart LR
  login["/login"] --> mfa["/login/mfa"]
  login --> dash["/dashboard"]
  mfa --> dash
  invite["/invite?token="] --> dash
  dash --> content["Content: posts/new, calendar, queue, drafts, approvals, published, failed, media, campaigns"]
  dash --> insights["Insights: analytics, ai, automation"]
  dash --> ws["Workspace: social-accounts, brands, team, integrations, api-mcp, activity, settings"]
  content --> approvals["/approvals"]
  approvals --> failed["/failed"]
```

### 10.4 กติกา state ร่วมทุกหน้า (FR-UI-003)

| State | กติกา |
| - | - |
| Loading | skeleton ที่มีรูปทรงใกล้เนื้อหาจริง ไม่บล็อกทั้งหน้าเกิน 300 ms โดยไม่มี feedback |
| Empty | บอกว่าทำไมว่าง + action ถัดไปที่ผู้ใช้มีสิทธิ์ทำ (ถ้าไม่มีสิทธิ์บอกว่าต้องติดต่อใคร) และหน้าที่ phase ยังไม่ถึงบอก phase |
| Error | ข้อความภาษาไทยจาก error code ของ API + `request_id` + ปุ่มลองใหม่; 404 ของข้อมูลนอกสิทธิ์แสดงเป็น "ไม่พบ" ไม่บอกว่ามีอยู่ |
| Success | toast หรือ inline ที่ประกาศผ่าน `aria-live`, สำหรับเวลาแสดงเวลาท้องถิ่นและ timezone |
| Permission | ปุ่มที่ไม่มีสิทธิ์ซ่อนหรือ disabled พร้อม tooltip; backend ยังตรวจสิทธิ์เสมอ |
