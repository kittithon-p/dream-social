# Business Requirements Document (BRD) — Dream Social

> ในเอกสารนี้ “แบรนด์ A” และ “แบรนด์ B” เป็นชื่อสมมติ Dream Social ใช้ได้กับทุกแบรนด์ (ต้นฉบับ MASTER_PROMPT ยกแบรนด์ของเจ้าของ เช่น SunnyBooks มาเป็นตัวอย่าง)

> เอกสารความต้องการทางธุรกิจ · อัปเดต 2026-12-21 · อ้างอิง [MASTER_PROMPT.md §2, §3, §14, §15, §17, §19](requirements/MASTER_PROMPT.md) และผลวิจัยใน [docs/research/](research/)
>
> ป้ายสถานะ: ✅ Implemented (Phase 1) · 🧪 Mock/Simulated · ⏳ Planned (Phase N) · 🔑 Waiting for credentials/approval
>
> ตัวเลขเป้าหมาย (target) ในเอกสารนี้เป็น **ค่าที่เสนอ** ให้เจ้าของโครงการยืนยัน ยังไม่ใช่ข้อตกลงที่วัดผลแล้ว ค่าฐาน (baseline) ที่ยังไม่มีข้อมูลระบุว่า "ต้องเก็บข้อมูล"

## 1. Business Context

ผู้ใช้เป้าหมายคือคนหรือทีมเล็กที่ดูแลโซเชียลหลายแบรนด์ (ตัวอย่างจากเจ้าของโครงการ: เว็บข่าว TCAS บน Ghost CMS และแบรนด์ที่สอง) ปัจจุบันใช้ Buffer ตั้งเวลาโพสต์ มี VPS และ AWS S3 (bucket `dream-social-media`) อยู่แล้ว ต้องการระบบของตัวเองที่ต้นทุนต่ำ ควบคุมได้ทั้งหมด เชื่อม CMS และ AI ได้ และต่อยอดเป็น SaaS ได้ในอนาคต

## 2. Business Objectives & KPIs

| ID | วัตถุประสงค์ (§3) | KPI ที่วัดได้ | Baseline | Target ที่เสนอ | วิธีวัด | Phase ที่เริ่มวัดได้ |
| - | - | - | - | - | - | - |
| BO-01 | ลดการพึ่งพา Buffer | ค่าสมัคร Buffer ต่อเดือน (THB) | ค่าปัจจุบัน (เจ้าของระบุ) | 0 THB ภายใน 30 วันหลังเปิดใช้ FB+IG+Threads จริง | ใบเสร็จ/การยกเลิก subscription | Phase 3 |
| BO-01 | ลดการพึ่งพา Buffer | % โพสต์ที่เผยแพร่ผ่าน Dream Social เทียบกับทั้งหมด | 0% | ≥ 95% ของโพสต์ แบรนด์ A ภายใน 4 สัปดาห์หลัง launch | `post_targets` สถานะ `PUBLISHED` เทียบจำนวนโพสต์บนเพจ | Phase 3 |
| BO-02 | จัดการทุกแพลตฟอร์มในที่เดียว | จำนวนแพลตฟอร์มที่เชื่อมและโพสต์ได้จริง (production) | 0 | MVP: 3 (FB Pages, IG, Threads) · หลัง MVP: ≥ 6 ตามที่เจ้าของเลือก | Social Accounts ที่ health = OK | Phase 3 |
| BO-03 | ตั้งเวลาโพสต์อัตโนมัติ | จำนวนโพสต์ที่ตั้งเวลาต่อสัปดาห์ (ทุกแบรนด์) | ต้องเก็บข้อมูลจาก Buffer | ≥ baseline ของ Buffer ภายในเดือนแรก | count `post_targets` ที่เคยเป็น `SCHEDULED` ต่อสัปดาห์ | Phase 2 (mock) / 3 (จริง) |
| BO-03 | ตั้งเวลาโพสต์อัตโนมัติ | ความคลาดเคลื่อนเวลาเผยแพร่ (scheduled → provider accepted) | - | p95 ≤ 60 วินาที (ดู NFR-PERF-03) | `publishing_attempts.started_at - scheduled_at` | Phase 2 |
| BO-03 | ความน่าเชื่อถือการเผยแพร่ | Failed-post rate (target ที่จบเป็น `FAILED` หลัง retry อัตโนมัติ ไม่นับ token หมดอายุที่ผู้ใช้ต้องเชื่อมใหม่) | - | < 2% ต่อเดือน | `FAILED` / ทั้งหมดที่ถึงเวลา | Phase 3 |
| BO-03 | ความถูกต้อง | จำนวนโพสต์ซ้ำที่เกิดจากระบบ (duplicate publish) | - | 0 ครั้ง สำหรับแพลตฟอร์มที่มี idempotency/dedupe · ทุกกรณี `UNKNOWN` ต้อง reconcile ก่อนส่งซ้ำ 100% | reconciliation log + ตรวจหน้าเพจ | Phase 3 |
| BO-03 | ความถูกต้อง | จำนวนโพสต์ข่าวรับสมัครที่เผยแพร่หลังหมดเขต | ต้องเก็บข้อมูล | 0 ครั้ง | target ที่ `published_at > posts.expires_at` | Phase 2 |
| BO-04 | ลดต้นทุนการดำเนินงาน | ค่าใช้จ่ายรวมต่อเดือน (VPS ส่วนเพิ่ม + S3 + AI + API ที่จ่ายตามใช้ เช่น X) | ค่า Buffer ปัจจุบัน | ต่ำกว่าค่า Buffer เดิม และไม่เกินงบที่เจ้าของกำหนด (ดู [COST_ESTIMATION.md](COST_ESTIMATION.md)) | dashboard API Usage & Cost | Phase 6 |
| BO-04 | ลดเวลาทำงาน | เวลาเฉลี่ยจากบทความเผยแพร่บน Ghost → มี draft ครบทุกแพลตฟอร์ม | 30-60 นาที/บทความ (ประมาณการของเจ้าของ ต้องยืนยัน) | ≤ 5 นาที (อัตโนมัติ) + เวลาตรวจของคน ≤ 5 นาที | `posts.created_at - article.published_at` | Phase 4-5 |
| BO-05 | เชื่อมต่อ CMS และ AI Agent | % บทความ Ghost ใหม่ที่ถูกสร้าง draft อัตโนมัติ | 0% | ≥ 90% ของบทความที่ผ่าน filter ของแบรนด์ | `automation_runs` succeeded / webhook received | Phase 4 |
| BO-05 | คุณภาพ AI | % draft ที่ AI สร้างแล้วได้รับอนุมัติ (ไม่แก้หรือแก้เล็กน้อย) | - | ≥ 60% ใน 3 เดือนแรก, ≥ 75% หลังปรับ brand voice | `approval_history` ของ post ที่ `source=ai` | Phase 5 |
| BO-05 | ความปลอดภัยของ AI | จำนวนข้อเท็จจริงที่ AI สร้างขึ้นเองโดยไม่มีหลักฐาน (วันที่ จำนวนรับ ค่าใช้จ่าย) ที่หลุดถึงการเผยแพร่ | - | 0 ครั้ง | review findings + incident log | Phase 5 |
| BO-06 | ให้ ChatGPT สั่งงานผ่าน MCP | จำนวนคำสั่งภาษาไทย 7 ตัวอย่างใน §10 ที่ทำงานได้ end-to-end | 0/7 | 7/7 ใน staging (โดย publish ใช้ Mock Provider) | E2E test script | Phase 4 |
| BO-07 | Human Approval | % โพสต์ที่เผยแพร่โดยมีการอนุมัติที่ผูกกับเวอร์ชันล่าสุด (สำหรับแบรนด์ที่ policy = manual) | - | 100% | ตรวจ `approval_requests.version_id = post_targets.version_id` | Phase 2 |
| BO-07 | Human Approval | จำนวนครั้งที่ AI Agent อนุมัติหรือเผยแพร่งานของตัวเองได้ | - | 0 (ยกเว้นเจ้าของเปิด policy เอง) | audit log + permission test ✅ `TestAIAgentCannotApproveOrPublish` | Phase 1 (สิทธิ์) / 2 (workflow) |
| BO-08 | วิเคราะห์ประสิทธิภาพ Content | % metric บน dashboard ที่มาจาก Official API (ไม่มีตัวเลขจำลองใน production) | - | 100% · ค่าที่ API ไม่ให้แสดง N/A | ตรวจ code path + test | Phase 6 |
| BO-09 | หลายแบรนด์หลายทีม | จำนวนเหตุการณ์ content ข้ามแบรนด์ (cross-brand leak) | - | 0 | tenant isolation tests ✅ `TestTenantIsolation`, `TestRBACAndBrandScopedMembers` + brand check ก่อนเข้าคิว/ก่อนส่ง (⏳ Phase 2) | Phase 1 |
| BO-09 | หลายแบรนด์หลายทีม | เพิ่มแบรนด์/เว็บไซต์/บัญชีใหม่โดยไม่แก้โค้ด | - | ทำได้ 100% ผ่าน UI/API | ✅ brand/website CRUD API (`TestBrandCRUDAndValidation`) · social account ⏳ Phase 3 | Phase 1 |
| BO-10 | ต่อยอดเป็น SaaS | จำนวน "จุดที่ต้องรื้อ" เมื่อเปิด multi-tenant | - | 0 schema rewrite: ทุกตารางธุรกิจมี `workspace_id`, มี `plan_code` + `feature_flags` แล้ว | schema review | Phase 1 ✅ (โครงสร้าง) / 8 (billing) |

## 3. Business Constraints

| ID | ข้อจำกัด | ผลต่อการออกแบบ |
| - | - | - |
| C-01 | ทีมพัฒนาคือ solo developer + AI | modular monolith, binary น้อย (api/worker/scheduler/mcp-server), หลีกเลี่ยง overengineering (§19 ข้อ 13), เอกสารต้องให้ AI agent อ่านต่อได้ |
| C-02 | งบประมาณจำกัด ต้องถูกกว่า Buffer | ใช้ VPS + S3 ที่มีอยู่, open source เป็นหลัก, ห้ามเปิดบริการเสียเงินโดยไม่ได้รับอนุญาต (§19 ข้อ 16), แสดงต้นทุนก่อนกดใช้ฟีเจอร์ที่คิดเงิน (X, LINE, AI) |
| C-03 | ใช้ Official API เท่านั้น ห้าม browser automation (§6.3) | ฟีเจอร์ที่ API ไม่รองรับต้องปิดใน UI พร้อมเหตุผล, capability matrix เป็นตัวกำหนด |
| C-04 | ห้ามโพสต์จริงระหว่าง development/testing โดยไม่ได้รับอนุญาต (§14, §19 ข้อ 18) | Mock Provider แยกชัดเจน, real provider เปิดได้เฉพาะเมื่อมี flag + การอนุญาตจากเจ้าของ, test ใช้ sandbox/private mode เท่าที่แพลตฟอร์มมี |
| C-05 | ห้ามใช้ production credentials ใน automated tests (§14) | integration test ใช้ PostgreSQL บน loopback เท่านั้น (`TEST_DATABASE_URL` ถูกบังคับให้เป็น loopback ✅) |
| C-06 | ห้าม deploy production โดยไม่ได้รับอนุญาต (§19 ข้อ 17) | การ deploy เป็นขั้นตอนที่เจ้าของสั่งเอง ดู [DEPLOYMENT.md](DEPLOYMENT.md) |
| C-07 | ภาษาไทยเป็นหลัก, timezone Asia/Bangkok, สกุลเงิน THB | ค่าเริ่มต้นของ user/workspace/brand = `th`, `Asia/Bangkok`, `THB` ✅ |
| C-08 | ระบบ self-hosted แต่แพลตฟอร์มผูกสิทธิ์กับ developer app ของผู้ติดตั้ง | ต้องมี "bring-your-own-app credentials" ต่อ workspace; Meta Mode A (Standard Access, ผู้ใช้ทุกคนมี role บนแอป) เป็นค่าเริ่มต้นตามผลวิจัย |
| C-09 | ChatGPT/Claude เชื่อมจาก cloud ของผู้ให้บริการ | MCP endpoint ต้องเป็น HTTPS สาธารณะ (หรือใช้ tunnel ของผู้ให้บริการ) และต้องทำ OAuth 2.1 สำหรับ ChatGPT |
| C-10 | Instagram/Threads/TikTok/LINE/GBP ดึงสื่อจาก URL สาธารณะ | ใช้ S3 signed URL ที่อายุพอ หรือ public object path; VPS หลัง NAT ใช้ไม่ได้ |

## 4. Assumptions

| ID | สมมติฐาน | ถ้าผิดจะกระทบ | ต้องยืนยันกับ |
| - | - | - | - |
| A-01 | เจ้าของมี Facebook Page และ Instagram Business/Creator ที่ผูกกับ business portfolio และเป็น admin เอง | MVP publishing ของ Meta ใช้ Standard Access ไม่ได้ | เจ้าของ |
| A-02 | ผู้ที่กดเชื่อมบัญชี Meta ทุกคนเพิ่ม role บน Meta app ได้ (≤ 50 testers) จึงไม่ต้องผ่าน App Review ในช่วงแรก | ต้องทำ App Review + Business Verification ก่อน MVP | เจ้าของ |
| A-03 | VPS เปิด HTTPS สาธารณะที่ `social.example.com` ผ่าน Cloudflare ได้ | MCP, OAuth callback และ webhook ใช้ไม่ได้ | เจ้าของ |
| A-04 | Ghost Admin API และ webhook ของ example.com เข้าถึงได้ (มี Admin API key) | CMS automation ต้องใช้ RSS/manual import แทน | เจ้าของ |
| A-05 | ปริมาณงานระดับ 2 แบรนด์ ~10-20 บัญชี ~20-50 โพสต์/วัน และผู้ใช้พร้อมกัน ≤ 10 คน | ขนาด VPS และ NFR performance ต้องปรับ | เจ้าของ |
| A-06 | ข้อมูล TCAS (มหาวิทยาลัย รอบ วันเปิด-ปิด) มีแหล่งที่ระบบดึงได้ (Ghost custom fields, Google Sheets หรือกรอกเอง) | TCAS automation ต้องกรอกมือทั้งหมด | เจ้าของ |
| A-07 | เจ้าของมี ChatGPT แผนที่เพิ่ม custom MCP server ที่มี write action ได้ (เอกสารยืนยันเฉพาะ Business/Enterprise/Edu; Plus/Pro ยัง UNVERIFIED) | ต้องใช้ Claude หรืออัปเกรดแผน ChatGPT | เจ้าของ |
| A-08 | AWS S3 bucket `dream-social-media` และโครงสร้าง path `posters/YYYY-MM/` ฯลฯ ใช้ต่อได้ | ต้องย้ายไฟล์/ตั้ง bucket ใหม่ | เจ้าของ |
| A-09 | ระบบเป็น single-tenant ในการใช้งานจริงช่วงแรก (1 workspace) แต่ schema เป็น multi-tenant | - | - |

## 5. Risks

ระดับ: L = Low, M = Medium, H = High

| ID | ความเสี่ยง | Likelihood | Impact | Mitigation | Owner |
| - | - | - | - | - | - |
| R-01 | **TikTok**: Direct Post สาธารณะต้องผ่าน app review + Content Posting API audit; ก่อน audit ทุกโพสต์เป็น `SELF_ONLY` และ guideline ระบุว่าเครื่องมือสำหรับบัญชีของทีมตัวเอง/ใช้ส่วนตัว "ไม่เป็นที่ยอมรับ" | H | H | วาง TikTok เป็นโหมด draft upload (`video.upload`) หรือ private post เป็นค่าเริ่มต้น แจ้งใน UI ว่าโพสต์สาธารณะต้องผ่าน audit; ไม่ใส่ TikTok ใน MVP | เจ้าของ (ตัดสินใจยื่น audit) |
| R-02 | **X**: pay-per-use $0.015/โพสต์ และ $0.20/โพสต์ที่มี URL, ราคาเปลี่ยนได้ทุกเมื่อ, self-serve reply ถูกจำกัด (กระทบ first comment) | H | M | แสดงค่าใช้จ่ายโดยประมาณใน composer, monthly cap ต่อแบรนด์, ตั้ง spending limit ใน X Console, ใช้ `Idempotency-Key`, ไม่อยู่ใน MVP จนกว่าเจ้าของอนุมัติซื้อเครดิต | เจ้าของ |
| R-03 | **Meta App Review / Business Verification**: จำเป็นเมื่อมีผู้ใช้ที่ไม่มี role บนแอป (เช่น SaaS), ใช้เวลา ~1 สัปดาห์ต่อรอบ, มีโควตาการส่ง, permission ที่ไม่ได้ใช้ 90 วันอาจหมดอายุ, แอปที่ไม่ active 90 วัน token ถูก invalidate | M | H | ใช้ Mode A (Standard Access) สำหรับ instance ของเจ้าของ; health check + แจ้งเตือน token; job เรียก API อย่างสม่ำเสมอ; Mode B (Tech Provider) เลื่อนไป Phase 8 | lead / เจ้าของ |
| R-04 | **Instagram/Threads ไม่มี sandbox** ทุกโพสต์ที่ publish เป็นสาธารณะ | H | M | ทดสอบด้วยการสร้าง container แล้วไม่ publish (หมดอายุใน 24 ชม.), Mock Provider ใน CI, ทดสอบจริงเฉพาะเมื่อเจ้าของอนุญาตเป็นรายครั้ง | QA |
| R-05 | **IG/Threads ดึงสื่อจาก URL**: signed URL หมดอายุก่อนแพลตฟอร์มดึงเสร็จ หรือ VPS ไม่เป็นสาธารณะ | M | H | อายุ signed URL ≥ เวลาประมวลผลสูงสุดที่คาด + margin, สร้าง URL ตอน dispatch ไม่ใช่ตอนตั้งเวลา, validate media ก่อนตั้งเวลา | Backend |
| R-06 | **Google Business Profile**: ต้องขอ API access (GBP verified ≥ 60 วัน + เว็บไซต์), quota 0 จนกว่าอนุมัติ, policy อาจบังคับให้ลูกค้าแต่ละรายมี project ของตัวเอง, ไม่มี sandbox | H | L | ไม่อยู่ใน MVP, ยื่นขอเมื่อเจ้าของต้องการ, ออกแบบ BYO project | เจ้าของ |
| R-07 | **LINE OA คิดเงินตามจำนวนผู้รับ** (ฟรี 300 ข้อความ/เดือน, เบสิก 1,280 บาท 15,000 ข้อความ, โปร 1,780 บาท 35,000 ข้อความ + VAT 7%), ส่งแล้วแก้/ลบไม่ได้, VOOM ยุติแล้ว | H | M | ประมาณจำนวนข้อความ (= จำนวนเพื่อน) ก่อนส่ง, ยืนยัน 2 ชั้น, ใช้ `X-Line-Retry-Key`, quota guard ไม่ให้เกินแพ็กเกจ, ตัด VOOM ออกจาก scope | เจ้าของ (เลือกแพ็กเกจ) |
| R-08 | **LinkedIn**: Company Page ต้องได้ Community Management API (ต้องเป็นนิติบุคคล), Development tier 500 calls/วัน, test org เป็นสาธารณะ | M | L | Later phase, ยื่นเมื่อจำเป็น | เจ้าของ |
| R-09 | **YouTube**: 100 uploads/วัน/project ใช้ร่วมทุก channel, Google OAuth verification สำหรับ sensitive scope, โปรเจกต์ Testing ได้ refresh token 7 วัน, `privacyStatus` ค่าเริ่มต้น public | M | M | quota-aware scheduler, ทดสอบด้วย `private` เสมอ, ยื่น verification เมื่อพร้อม | Backend |
| R-10 | **API deprecation/เปลี่ยนแปลง**: Graph API versioning (v25 ใช้ได้ถึง 2028-07-29), LinkedIn version รายเดือน (202601 sunset 2027-01-15), X OAuth 1.0a retire 2027-03-31, MCP DCR deprecated, IG insights metric ถูกถอด | H | M | pin API version ต่อ adapter, ตรวจ changelog รายไตรมาส, contract test กับ mock, capability matrix มีวันที่ตรวจล่าสุด | lead |
| R-11 | **Token หมดอายุ/ถูก revoke** (LinkedIn 60 วัน, Pinterest 30 วัน, rotating refresh token ของ X/TikTok แข่งกันระหว่าง worker) | H | M | refresh แบบ single-flight ต่อบัญชี (distributed lock), แจ้งเตือนล่วงหน้า (`Token Expiring` trigger), สถานะบัญชีบน dashboard | Backend |
| R-12 | **โพสต์ซ้ำหลัง timeout** บนแพลตฟอร์มที่ไม่มี idempotency (FB, IG, YouTube, LinkedIn, Pinterest, TikTok, GBP) | M | H | สถานะ `UNKNOWN` + reconcile ด้วย list+match ก่อนส่งซ้ำ, ไม่รับประกัน exactly-once (§6.7) | Backend |
| R-13 | **AI สร้างข้อเท็จจริงผิด** (วันที่ จำนวนรับ ค่าสมัคร) | M | H | AI ใช้ข้อมูลจากบทความ/ข้อมูล TCAS ที่ verified เท่านั้น, ตรวจตัวเลขวันที่เทียบแหล่ง, บังคับ human approval สำหรับ content ที่มีวันที่/ตัวเลข (risk-based), forbidden words | AI Engineer |
| R-14 | **AI Agent ใช้สิทธิ์เกิน / prompt injection จากบทความ** | M | H | scope ∩ RBAC ∩ brand, AI ไม่มี `posts.approve`/`posts.publish` โดยค่าเริ่มต้น ✅, dry-run, idempotency, audit ทุก tool call | Security |
| R-15 | **Single VPS เป็น single point of failure** (disk เสีย, provider ล่ม) | M | H | backup PostgreSQL รายวัน + WAL/PITR ไป S3, ทดสอบ restore, RPO/RTO ใน NFR, scheduler กู้คิวได้เอง (outbox) | DevOps |
| R-16 | **Solo developer bus factor / burnout** | M | H | เอกสารครบ (AGENTS.md, PROGRESS.md), test อัตโนมัติ, ลด scope MVP | เจ้าของ |
| R-17 | **ต้นทุน AI เกินงบ** | M | M | `monthly_budget_thb` ต่อแบรนด์ (เก็บค่าแล้ว ✅, บังคับใช้ ⏳ Phase 5), เลือกโมเดลถูกสำหรับงานง่าย, cache ผล | AI Engineer |
| R-18 | **PDPA / data protection** (ข้อมูลผู้ใช้ทีม, token ของแพลตฟอร์ม, ข้อมูลผู้ติดตาม LINE) | L | H | data minimization, encryption at rest ของ secret ✅, retention policy, export/delete (ดู NFR-PRIV) | เจ้าของ |
| R-19 | **Meta/แพลตฟอร์มเริ่มเก็บค่า API** (Platform Terms 11.f: ไม่รับประกันว่าฟรีตลอดไป) | L | M | ติดตาม cost ต่อ provider, ออกแบบให้ปิด provider รายตัวได้ | lead |
| R-20 | **Bluesky/Mastodon OAuth ซับซ้อน** (DPoP, client metadata URL สาธารณะ, app ต่อ instance) | M | L | Later phase, รองรับ app password เป็นโหมด dev เท่านั้น | Backend |

```mermaid
quadrantChart
  title Risk heat map - likelihood vs impact
  x-axis Low likelihood --> High likelihood
  y-axis Low impact --> High impact
  quadrant-1 Mitigate first
  quadrant-2 Monitor closely
  quadrant-3 Accept
  quadrant-4 Reduce exposure
  R01 TikTok audit: [0.85, 0.85]
  R02 X cost: [0.85, 0.55]
  R03 Meta review: [0.55, 0.85]
  R05 Signed URL: [0.5, 0.8]
  R07 LINE cost: [0.8, 0.5]
  R10 API change: [0.8, 0.55]
  R12 Duplicate post: [0.5, 0.82]
  R13 AI facts: [0.5, 0.88]
  R15 Single VPS: [0.45, 0.9]
  R06 GBP approval: [0.85, 0.2]
```

## 6. Business Rules (สรุป)

| ID | กฎ | ที่มา |
| - | - | - |
| BR-01 | ข้อมูลทุกอย่างแยกตาม Workspace และ Brand; ห้ามนำ content ของ แบรนด์ B ไปเผยแพร่ใน social media ของ แบรนด์ A | §6.2 |
| BR-02 | ตรวจ Brand Ownership ที่ backend **ก่อนสร้างคิว** และ **ก่อนส่งโพสต์จริงทุกครั้ง** | §6.2 |
| BR-03 | แบรนด์ A: ระยะห่าง ≥ 2 ชม./บัญชี, Reels ต้องตั้งเวลาล่วงหน้า ≥ 45 นาที, ตรวจโพสต์ซ้ำ, ห้ามเผยแพร่ข่าวรับสมัครที่พ้นกำหนด | §6.6 |
| BR-04 | การอนุมัติผูกกับ content version; การเปลี่ยนข้อความ รูป บัญชีปลายทาง หรือข้อมูลสำคัญหลังอนุมัติ ต้องผ่านการตรวจสิทธิ์อนุมัติใหม่ตาม policy | §6.9 |
| BR-05 | AI Agent อนุมัติงานของตัวเองไม่ได้โดยค่าเริ่มต้น | §6.9 |
| BR-06 | AI ห้ามสร้างข้อเท็จจริงที่ไม่มีหลักฐาน โดยเฉพาะวันที่ จำนวนรับ คุณสมบัติ ค่าใช้จ่าย | §7 |
| BR-07 | ไม่ทราบเวลาปิดรับสมัคร → ห้ามเดา ส่งเข้าตรวจสอบ; ประกาศเปลี่ยนวัน → ระงับคิวและคำนวณใหม่; ประกาศถูกยกเลิก → ยกเลิกโพสต์ที่เกี่ยวข้องทันที | §9 |
| BR-08 | Analytics ห้ามสร้างตัวเลขจำลองใน production ข้อมูลที่ API ไม่ให้แสดง N/A | §6.10 |
| BR-09 | ห้ามรับประกัน exactly-once หาก provider ไม่รองรับ; timeout ที่ยืนยันผลไม่ได้ → `UNKNOWN` และตรวจกับ provider ก่อนส่งซ้ำ | §6.7 |
| BR-10 | ห้ามใช้ browser automation และห้ามสมมติว่า API รองรับทุกฟังก์ชัน | §6.3 |

## 7. SaaS-Readiness Requirements (§15)

หลักการ: เตรียมโครงสร้างตั้งแต่ Phase 1 แต่ **ไม่พัฒนา billing ใน MVP**

| ID | ความต้องการ | สิ่งที่เตรียมแล้ว | สถานะ |
| - | - | - | - |
| SAAS-01 | Subscription plans: Free, Pro, Business, Agency | `workspaces.plan_code` (ค่าเริ่มต้น `self_hosted`) | ✅ โครงสร้าง · ⏳ Phase 8 การใช้งาน |
| SAAS-02 | Usage limits / Quota management (จำนวนแบรนด์ บัญชี โพสต์/เดือน ผู้ใช้ AI credits) | ตาราง `api_usage`, `ai_usage` และตรวจ quota ใน service layer | ⏳ Phase 6/8 |
| SAAS-03 | Feature flags | `workspaces.feature_flags` (jsonb object) | ✅ โครงสร้าง · ⏳ Phase 8 UI |
| SAAS-04 | Billing + Stripe integration | permission `billing.manage` (owner เท่านั้น) seed ไว้แล้ว | ✅ permission · ⏳ Phase 8 (ต้องได้รับอนุญาตเปิดบัญชี Stripe) 🔑 |
| SAAS-05 | Custom branding / White label | ค่าสีแบรนด์ระบบ (#354FCC, #1B2138, #F8FAFC) เป็น design token ไม่ hard-code | ⏳ Phase 8 |
| SAAS-06 | Custom domain | `APP_URL` + Origin check เป็นค่า config ✅; หลายโดเมนต่อ tenant ⏳ | ⏳ Phase 8 |
| SAAS-07 | Customer API keys | API keys ต่อ workspace พร้อม scopes + brand restriction ✅ | ✅ Phase 1 |
| SAAS-08 | Public API | REST `/api/v1` + OpenAPI 3.1 contract-tested ✅ (ภายใน); เอกสารสาธารณะ/rate limit ต่อ plan ⏳ | ✅ บางส่วน · ⏳ Phase 8 |
| SAAS-09 | Organization management (หลาย workspace, สมาชิกหลาย workspace, custom role) | multiple workspaces + membership + custom roles ✅ | ✅ Phase 1 |
| SAAS-10 | Tenant isolation | `workspace_id` ในทุกตาราง, composite FK `(brand_id, workspace_id)`, 404 สำหรับข้อมูลนอกสิทธิ์ ✅ | ✅ Phase 1 |
| SAAS-11 | Platform app credentials ต่อ tenant (Meta Mode A/B, X, TikTok, Google) | ออกแบบ `integrations`/`social_credentials` ให้เก็บ app credentials ต่อ workspace | ⏳ Phase 3 |
| SAAS-12 | Super admin ไม่มีสิทธิ์เข้าถึงข้อมูล tenant โดยอัตโนมัติ | `is_super_admin` แยกจาก membership ✅ | ✅ Phase 1 |

## 8. Out of Scope สำหรับ MVP

MVP = Phase 1-4 core path สำหรับ แบรนด์ A (ดู [PRD.md §6](PRD.md#6-mvp-definition)) รายการต่อไปนี้ **ไม่อยู่ใน MVP**:

| รายการ | เหตุผล | Phase ที่วางแผน |
| - | - | - |
| X, TikTok, YouTube/Shorts, LINE OA | ต้องตัดสินใจเรื่องต้นทุน (X, LINE) หรือ audit (TikTok) หรือ verification (YouTube) | 3 (หลัง MVP ตามลำดับความสำคัญ) |
| LinkedIn, Pinterest, Google Business Profile, Bluesky, Mastodon | ต้องขออนุมัติ API หรือยังไม่ใช่ช่องทางหลักของแบรนด์ | 3 (Other Platforms) |
| WordPress, Custom CMS API, Google Sheets, RSS | Ghost เป็น CMS เดียวที่ใช้อยู่ | 4 (ต่อจาก Ghost) |
| Automation Builder แบบ visual (Trigger/Condition/Action ทั่วไป) | MVP ใช้ automation สำเร็จรูปสำหรับ Ghost → draft เท่านั้น | 5 |
| TCAS deadline automation เต็มรูปแบบ | ต้องมีแหล่งข้อมูล TCAS ก่อน | 5 |
| AI poster/image generation, reel script, content calendar generation | ต้นทุนและคุณภาพยังต้องประเมิน | 5 |
| Best time to post, queue shuffle, AI suggest posting time | ต้องมีข้อมูล analytics ก่อน | 5-6 |
| Analytics dashboard, reports, export CSV/Excel/PDF | ต้องเก็บข้อมูลอย่างน้อยหลายสัปดาห์ | 6 |
| Video transcoding ขั้นสูง (FFmpeg pipeline เต็ม) | MVP รองรับรูปภาพ + วิดีโอที่ผ่าน spec แล้ว | 2-5 (ทยอย) |
| Multi-level / risk-based approval, approval via ChatGPT | MVP = manual 1 level | 5 |
| Billing, subscription, white label, custom domain, public API docs | ไม่จำเป็นสำหรับการใช้งานของเจ้าของ | 8 |
| OpenTelemetry tracing, Sentry, Grafana dashboards | MVP มี health, metrics, structured log แล้ว | 7 |
| Mobile app แบบ native | web responsive เพียงพอ | ไม่มีแผน |

## 9. Success Criteria ระดับธุรกิจ (Go-live ของ MVP)

1. เจ้าของยกเลิก Buffer ได้โดยไม่มีโพสต์ของ แบรนด์ A บน FB/IG/Threads หลุดจากแผน 2 สัปดาห์ติดต่อกัน
2. ไม่มีโพสต์ข้ามแบรนด์ ไม่มีโพสต์ข่าวหมดเขต และไม่มีโพสต์ที่เผยแพร่โดยไม่มีการอนุมัติเวอร์ชันล่าสุด
3. บทความใหม่บน Ghost กลายเป็น draft รายแพลตฟอร์มอัตโนมัติ และเจ้าของสั่งงานผ่าน ChatGPT (อ่าน/สร้าง draft/ตั้งเวลา) ได้
4. ระบบกู้คืนได้เองหลัง restart ของ Redis/worker/VPS โดยไม่ส่งโพสต์ซ้ำในแพลตฟอร์มที่รองรับ dedupe และทุกกรณีที่ไม่แน่ใจเข้าสถานะ `UNKNOWN`
