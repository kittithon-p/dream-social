# Product Requirements Document (PRD) — Dream Social

> ในเอกสารนี้ “แบรนด์ A” และ “แบรนด์ B” เป็นชื่อสมมติ Dream Social ใช้ได้กับทุกแบรนด์

> PRD ฉบับที่ 1.0 · 2026-12-21 · เจ้าของเอกสาร: Product Manager · อ้างอิง [MASTER_PROMPT.md](requirements/MASTER_PROMPT.md), [BUSINESS_REQUIREMENTS.md](BUSINESS_REQUIREMENTS.md), [FUNCTIONAL_REQUIREMENTS.md](FUNCTIONAL_REQUIREMENTS.md)
>
> ป้ายสถานะ: ✅ Implemented (Phase 1) · 🧪 Mock/Simulated · ⏳ Planned (Phase N) · 🔑 Waiting for credentials/approval

## 1. Summary

Dream Social เป็นระบบจัดการ Social Media แบบ self-hosted สำหรับเจ้าของที่ดูแลหลายแบรนด์ ฟังก์ชันอ้างอิง Buffer, Hootsuite, Later และ Metricool แต่เน้น 3 จุดที่เครื่องมือเหล่านั้นไม่ตอบโจทย์: (1) กฎเผยแพร่ที่รู้จัก "วันหมดอายุ" ของข่าวรับสมัคร (2) การเชื่อม Ghost CMS → draft อัตโนมัติ (3) การให้ ChatGPT สั่งงานผ่าน MCP ภายใต้ human approval

## 2. Goals & Non-goals

### 2.1 Goals

| ID | Goal | วัดผลด้วย (รายละเอียดใน §8) |
| - | - | - |
| G1 | ใช้แทน Buffer สำหรับ แบรนด์ A บน Facebook Page, Instagram และ Threads | ยกเลิก Buffer ได้, failed-post rate < 2% |
| G2 | ไม่มีโพสต์ผิดแบรนด์ ผิดเวลา หรือหมดเขต | 0 เหตุการณ์ |
| G3 | ลดเวลาจากบทความ Ghost → โพสต์พร้อมตรวจ เหลือไม่เกิน 5 นาที | median เวลาสร้าง draft |
| G4 | ChatGPT อ่าน/สร้าง draft/ตั้งเวลาโพสต์ได้ด้วยภาษาไทย โดยไม่ข้ามการอนุมัติ | คำสั่งตัวอย่าง §10 ผ่าน E2E |
| G5 | ระบบเชื่อถือได้บน VPS เครื่องเดียว กู้คืนเองได้หลัง restart | recovery tests ผ่าน |
| G6 | โครงสร้างพร้อมเป็น SaaS โดยไม่ต้องรื้อ schema | SaaS-readiness checklist ใน BRD §7 |

### 2.2 Non-goals

- ไม่ทำ social inbox, การตอบข้อความ/คอมเมนต์, ระบบโฆษณา, social listening
- ไม่ใช้ browser automation หรือ API ที่ไม่เป็นทางการ แม้แพลตฟอร์มจะไม่รองรับฟีเจอร์นั้น
- ไม่รับประกัน exactly-once กับแพลตฟอร์มที่ไม่มีกลไก dedupe
- ไม่ทำ billing/subscription ใน MVP (เตรียมโครงสร้างเท่านั้น)
- ไม่ทำ native mobile app (ใช้ responsive web)
- ไม่สร้างตัวเลข analytics จำลองใน production

## 3. Personas

| Persona | Role key | ใช้ระบบเพื่อ | ความถี่ |
| - | - | - | - |
| Owner / Solo Dev | `owner` (+ `is_super_admin` ของ instance) | ตั้งค่าทุกอย่าง อนุมัติ ดูภาพรวม หยุดฉุกเฉิน | ทุกวัน |
| Content Creator | `content_creator` | เขียน draft อัปโหลดสื่อ ส่งตรวจ | ทุกวัน |
| Reviewer | `reviewer` หรือ `manager` | ตรวจและอนุมัติ/ขอแก้ | ทุกวัน |
| AI Agent (ChatGPT/Claude ผ่าน MCP) | `ai_agent` หรือ OAuth scope ของผู้ใช้ | สร้าง draft หาเวลาว่าง ตั้งเวลา (ถ้าได้สิทธิ์) สรุปผล | ตามคำสั่ง |
| Analyst | `analyst` | ดู analytics และ export | รายสัปดาห์ |

รายละเอียด persona ดู [PROJECT_OVERVIEW.md §7](PROJECT_OVERVIEW.md#7-stakeholders--personas)

## 4. User Stories by Module

รูปแบบ: **US-<MODULE>-NN** · "ในฐานะ <persona> ฉันต้องการ <ความสามารถ> เพื่อ <ประโยชน์>" · คอลัมน์ FR ชี้ไปยัง [FUNCTIONAL_REQUIREMENTS.md](FUNCTIONAL_REQUIREMENTS.md) · Priority: MVP / Should / Later

### 4.1 Authentication & Account (FR-AUTH)

| ID | User story | FR | Priority | Status |
| - | - | - | - | - |
| US-AUTH-01 | ในฐานะ Owner ฉันต้องการสร้างบัญชีเจ้าของคนแรกและ workspace พร้อมแบรนด์เริ่มต้นจากคำสั่ง bootstrap เพื่อเริ่มใช้งานได้ทันทีโดยไม่เปิด signup สาธารณะ | FR-AUTH-014, FR-WS-001 | MVP | ✅ |
| US-AUTH-02 | ในฐานะผู้ใช้ ฉันต้องการเข้าสู่ระบบด้วยอีเมลและรหัสผ่าน และออกจากระบบได้ | FR-AUTH-001 | MVP | ✅ |
| US-AUTH-03 | ในฐานะผู้ใช้ ฉันต้องการเปิด 2FA (TOTP) และมี recovery codes เพื่อป้องกันบัญชีที่ควบคุมเพจของแบรนด์ | FR-AUTH-003 | MVP | ✅ |
| US-AUTH-04 | ในฐานะผู้ใช้ ฉันต้องการรีเซ็ตรหัสผ่านทางอีเมล และให้ทุก session เดิมหลุดเมื่อรีเซ็ต | FR-AUTH-005 | MVP | ✅ |
| US-AUTH-05 | ในฐานะผู้ใช้ ฉันต้องการเห็นรายการอุปกรณ์/เซสชันที่ล็อกอินอยู่และสั่งออกจากระบบรายเครื่องหรือทุกเครื่อง | FR-AUTH-006 | MVP | ✅ |
| US-AUTH-06 | ในฐานะผู้ใช้ ฉันต้องการเข้าสู่ระบบด้วย Google เมื่อได้รับเชิญแล้ว | FR-AUTH-002 | Should | ✅ โค้ด · 🔑 ต้องมี Google client id |
| US-AUTH-07 | ในฐานะ Owner ฉันต้องการได้รับอีเมลแจ้งเตือนเมื่อมีการเปลี่ยนรหัสผ่านหรือ 2FA | FR-AUTH-012 | MVP | ✅ |

### 4.2 Workspace, Brand & Team (FR-WS, FR-AUTH RBAC)

| ID | User story | FR | Priority | Status |
| - | - | - | - | - |
| US-WS-01 | ในฐานะ Owner ฉันต้องการเพิ่มแบรนด์และเว็บไซต์ใหม่จาก Dashboard โดยไม่ต้องแก้โค้ด | FR-WS-002, FR-WS-003, FR-WS-015 | MVP | ✅ API · ⏳ UI กำลังทำ |
| US-WS-02 | ในฐานะ Owner ฉันต้องการตั้ง AI instructions, publishing rules และ approval policy แยกต่อแบรนด์ | FR-WS-006..011 | MVP | ✅ จัดเก็บ · ⏳ บังคับใช้ Phase 2/5 |
| US-WS-03 | ในฐานะ Owner ฉันต้องการเชิญสมาชิกพร้อมกำหนด role และจำกัดให้เห็นเฉพาะบางแบรนด์ | FR-WS-005, FR-AUTH-007 | MVP | ✅ |
| US-WS-04 | ในฐานะ Owner ฉันต้องการสร้าง custom role ที่มีเฉพาะ permission ที่ต้องการ | FR-AUTH-008 | Should | ✅ |
| US-WS-05 | ในฐานะ Owner ฉันต้องการพักสิทธิ์ (suspend) หรือนำสมาชิกออกได้ทันที | FR-WS-005 | MVP | ✅ |
| US-WS-06 | ในฐานะ Owner ฉันต้องการดู Activity Logs ว่าใครทำอะไรเมื่อไร | FR-AUTH-010 | MVP | ✅ |

### 4.3 Social Accounts (FR-SOC)

| ID | User story | FR | Priority | Status |
| - | - | - | - | - |
| US-SOC-01 | ในฐานะ Owner ฉันต้องการเชื่อม Facebook Page, Instagram และ Threads ของแบรนด์ผ่าน OAuth | FR-SOC-001..003, FR-SOC-014 | MVP | ⏳ Phase 3 · 🔑 Meta app |
| US-SOC-02 | ในฐานะ Owner ฉันต้องการเห็นสถานะสุขภาพบัญชีและวันหมดอายุ token และได้รับแจ้งเตือนก่อนหมดอายุ | FR-SOC-015..017 | MVP | ⏳ Phase 3 |
| US-SOC-03 | ในฐานะ Content Creator ฉันต้องการให้ระบบปิดตัวเลือกที่แพลตฟอร์มไม่รองรับพร้อมบอกเหตุผล (เช่น Threads แก้ไขโพสต์ไม่ได้) | FR-SOC-019, FR-SOC-020 | MVP | ⏳ Phase 2-3 |
| US-SOC-04 | ในฐานะ Owner ฉันต้องการเชื่อม X, TikTok, YouTube, LINE OA และแพลตฟอร์มอื่นเมื่อพร้อมเรื่องต้นทุน/การอนุมัติ | FR-SOC-004..013 | Later | ⏳ Phase 3 · 🔑 |

### 4.4 Post Composer (FR-CMP)

| ID | User story | FR | Priority | Status |
| - | - | - | - | - |
| US-CMP-01 | ในฐานะ Content Creator ฉันต้องการเลือกหลายบัญชี เขียนแคปชันกลาง แล้วปรับแคปชันรายแพลตฟอร์ม พร้อมตัวนับตัวอักษรตามกติกาแต่ละแพลตฟอร์ม | FR-CMP-001..004, FR-CMP-035 | MVP | ⏳ Phase 2 |
| US-CMP-02 | ในฐานะ Content Creator ฉันต้องการอัปโหลดรูปหลายรูป/วิดีโอ/Reels/Stories/Carousel พร้อม alt text | FR-CMP-010..015, FR-CMP-017 | MVP (รูป, carousel, reels) / Should (stories) | ⏳ Phase 2 |
| US-CMP-03 | ในฐานะ Content Creator ฉันต้องการเห็น preview แบบมือถือ/เดสก์ท็อปก่อนส่ง | FR-CMP-023..025 | MVP | ⏳ Phase 2 |
| US-CMP-04 | ในฐานะ Content Creator ฉันต้องการให้ระบบบันทึกอัตโนมัติ มี draft ประวัติเวอร์ชัน และทำสำเนาโพสต์ได้ | FR-CMP-018..021 | MVP | ⏳ Phase 2 |
| US-CMP-05 | ในฐานะ Content Creator ฉันต้องการเลือก Publish Now / Schedule / Add to Queue / Next Available Slot / Submit for Approval | FR-CMP-027..032 | MVP | ⏳ Phase 2 |
| US-CMP-06 | ในฐานะ Content Creator ฉันต้องการ UTM builder, hashtag manager และ template เพื่อทำงานเร็วขึ้น | FR-CMP-006, FR-CMP-009, FR-CMP-022 | Should | ⏳ Phase 2 |
| US-CMP-07 | ในฐานะ Content Creator ฉันต้องการให้ AI ช่วยเขียนแคปชันตาม brand voice | FR-CMP-026, FR-AI-002 | Should | ⏳ Phase 5 |

### 4.5 Content Calendar (FR-CAL)

| ID | User story | FR | Priority | Status |
| - | - | - | - | - |
| US-CAL-01 | ในฐานะ Owner ฉันต้องการดูปฏิทินรายเดือน/สัปดาห์/วัน/รายการ/คิว ตามเวลาท้องถิ่นของฉัน | FR-CAL-001..005, FR-CAL-017 | MVP | ⏳ Phase 2 |
| US-CAL-02 | ในฐานะ Owner ฉันต้องการลากวางเพื่อเลื่อนเวลา โดยระบบตรวจกฎก่อนบันทึก | FR-CAL-006, FR-CAL-007 | MVP | ⏳ Phase 2 |
| US-CAL-03 | ในฐานะ Owner ฉันต้องการกรองตามแบรนด์ แพลตฟอร์ม สถานะ แคมเปญ และค้นหา | FR-CAL-011..016 | MVP | ⏳ Phase 2 |
| US-CAL-04 | ในฐานะ Owner ฉันต้องการตั้งเวลาหรือยกเลิกหลายโพสต์พร้อมกัน | FR-CAL-009, FR-CAL-010 | Should | ⏳ Phase 2 |

### 4.6 Smart Scheduling Engine (FR-SCH)

| ID | User story | FR | Priority | Status |
| - | - | - | - | - |
| US-SCH-01 | ในฐานะ Owner ฉันต้องการกำหนดช่องเวลาโพสต์ต่อบัญชี และให้ "Add to Queue" เลือกช่องว่างถัดไปเอง | FR-SCH-001, FR-CMP-029, FR-CMP-030 | MVP | ⏳ Phase 2 |
| US-SCH-02 | ในฐานะ Owner ฉันต้องการให้ระบบบังคับระยะห่าง 2 ชม./บัญชี, จำนวนต่อวัน, Reels ล่วงหน้า 45 นาที และช่วงงดโพสต์ | FR-SCH-004..007, FR-SCH-016..018 | MVP | ⏳ Phase 2 (ค่าจัดเก็บ ✅) |
| US-SCH-03 | ในฐานะ Owner ฉันต้องการหยุดคิวชั่วคราวรายแบรนด์/บัญชี/ประเภทสื่อ และหยุดฉุกเฉินทั้ง workspace | FR-SCH-013..015, FR-SCH-022..024 | MVP | ⏳ Phase 2 |
| US-SCH-04 | ในฐานะ Owner ฉันต้องการให้ระบบไม่เผยแพร่ข่าวที่หมดเขตและยกเลิกโพสต์ทั้งหมดของบทความเดียวกันได้ในคลิกเดียว | FR-SCH-020, FR-SCH-021, FR-SCH-025 | MVP | ⏳ Phase 2 |
| US-SCH-05 | ในฐานะ Owner ฉันต้องการ best time to post, auto scheduling และ queue shuffle | FR-SCH-002, FR-SCH-003, FR-SCH-012 | Later | ⏳ Phase 5-6 |

### 4.7 Publishing Engine (FR-PUB)

| ID | User story | FR | Priority | Status |
| - | - | - | - | - |
| US-PUB-01 | ในฐานะ Owner ฉันต้องการให้โพสต์เผยแพร่ตรงเวลาแม้ Redis หรือ worker restart | FR-PUB-001..004, FR-PUB-012 | MVP | ✅ outbox foundation · ⏳ publishing jobs Phase 2 |
| US-PUB-02 | ในฐานะ Owner เมื่อ Facebook สำเร็จแต่ Instagram ล้มเหลว ฉันต้องการ retry เฉพาะ Instagram | FR-PUB-010, FR-PUB-011 | MVP | ⏳ Phase 2 |
| US-PUB-03 | ในฐานะ Owner ฉันต้องการให้ระบบไม่ส่งซ้ำเมื่อไม่แน่ใจผล (สถานะ UNKNOWN) และตรวจกับแพลตฟอร์มก่อน | FR-PUB-009, FR-PUB-016, FR-PUB-017 | MVP | ⏳ Phase 2-3 |
| US-PUB-04 | ในฐานะ Owner ฉันต้องการเห็นประวัติการเผยแพร่และเหตุผลที่ล้มเหลวเป็นภาษาไทยที่เข้าใจได้ | FR-PUB-014, FR-UI-003 | MVP | ⏳ Phase 2 |

### 4.8 Media Library (FR-MED)

| ID | User story | FR | Priority | Status |
| - | - | - | - | - |
| US-MED-01 | ในฐานะ Content Creator ฉันต้องการอัปโหลดสื่อเข้าคลังของแบรนด์บน S3 เดิม (`dream-social-media`) ตามโครงสร้าง path เดิม | FR-MED-001, FR-MED-024 | MVP | ⏳ Phase 2 · 🔑 AWS credentials |
| US-MED-02 | ในฐานะ Content Creator ฉันต้องการจัดโฟลเดอร์ แท็ก ค้นหา และดู preview | FR-MED-005..010 | MVP | ⏳ Phase 2 |
| US-MED-03 | ในฐานะ Content Creator ฉันต้องการให้ระบบ resize/บีบอัดรูปเป็นขนาดมาตรฐาน (1080×1350, 1080×1080, 1080×1920, 1600×900) | FR-MED-011..013, FR-MED-019..023 | MVP (รูป) / Should (วิดีโอ) | ⏳ Phase 2 |
| US-MED-04 | ในฐานะ Owner ฉันต้องการรู้ว่าสื่อแต่ละชิ้นถูกใช้ในโพสต์ไหน และกันอัปโหลดซ้ำ | FR-MED-015, FR-MED-017 | Should | ⏳ Phase 2 |

### 4.9 Approval Workflow (FR-APR)

| ID | User story | FR | Priority | Status |
| - | - | - | - | - |
| US-APR-01 | ในฐานะ Content Creator ฉันต้องการส่งโพสต์ให้ตรวจ และได้รับแจ้งเมื่อมีการอนุมัติ/ขอแก้/ปฏิเสธ | FR-APR-001, FR-APR-010, FR-APR-011, FR-NOTI-002 | MVP | ⏳ Phase 2 |
| US-APR-02 | ในฐานะ Reviewer ฉันต้องการเห็นสิ่งที่เปลี่ยนจากเวอร์ชันก่อน และอนุมัติเฉพาะเวอร์ชันที่ฉันเห็น | FR-APR-013, FR-CMP-021 | MVP | ⏳ Phase 2 |
| US-APR-03 | ในฐานะ Owner ฉันต้องการให้การแก้ไขหลังอนุมัติ (ข้อความ รูป ปลายทาง เวลา/ข้อมูลสำคัญ) ต้องอนุมัติใหม่ตาม policy | FR-APR-014 | MVP | ⏳ Phase 2 |
| US-APR-04 | ในฐานะ Owner ฉันต้องการ approval หลายระดับ, ตามความเสี่ยง, ตามแพลตฟอร์ม และอนุมัติผ่าน ChatGPT | FR-APR-003..007 | Later | ⏳ Phase 5 |

### 4.10 Analytics (FR-ANL)

| ID | User story | FR | Priority | Status |
| - | - | - | - | - |
| US-ANL-01 | ในฐานะ Analyst ฉันต้องการเห็น reach, engagement และผู้ติดตามตามที่ API ให้ได้ พร้อม N/A สำหรับข้อมูลที่ไม่มี | FR-ANL-001..014, FR-ANL-025 | Later | ⏳ Phase 6 |
| US-ANL-02 | ในฐานะ Owner ฉันต้องการดู API usage และค่าใช้จ่าย (X, LINE, AI) ต่อแบรนด์ | FR-ANL-021, FR-ANL-022 | Should | ⏳ Phase 3/6 |
| US-ANL-03 | ในฐานะ Analyst ฉันต้องการ export CSV/Excel/PDF ตามช่วงเวลา | FR-ANL-023, FR-ANL-024 | Later | ⏳ Phase 6 |

### 4.11 AI Content (FR-AI)

| ID | User story | FR | Priority | Status |
| - | - | - | - | - |
| US-AI-01 | ในฐานะ Content Creator ฉันต้องการสร้าง/เขียนใหม่/ย่อ/ขยายแคปชัน และสร้าง hashtag/CTA/first comment ตาม brand voice | FR-AI-002..008, FR-AI-018 | Should | ⏳ Phase 5 |
| US-AI-02 | ในฐานะ Owner ฉันต้องการเลือกโมเดล AI และกำหนดงบรายเดือนต่อแบรนด์ | FR-AI-001, FR-AI-019, FR-AI-028, FR-AI-029 | Should | ✅ จัดเก็บค่า · ⏳ Phase 5 |
| US-AI-03 | ในฐานะ Reviewer ฉันต้องการให้ AI ไม่แต่งวันที่ จำนวนรับ คุณสมบัติ ค่าใช้จ่าย ที่ไม่มีในแหล่งข้อมูล | FR-AI-030 | MVP (ถ้าใช้ AI) | ⏳ Phase 5 |

### 4.12 CMS Integration (FR-CMS)

| ID | User story | FR | Priority | Status |
| - | - | - | - | - |
| US-CMS-01 | ในฐานะ Owner เมื่อเผยแพร่บทความใหม่ใน Ghost ฉันต้องการให้ระบบสร้าง draft รายแพลตฟอร์มและส่งเข้าคิวอนุมัติอัตโนมัติ | FR-CMS-001, FR-CMS-005, FR-CMS-008..016 | MVP | ⏳ Phase 4 · 🔑 Ghost Admin API key |
| US-CMS-02 | ในฐานะ Owner เมื่อบทความถูกแก้ไขหรือถอน ฉันต้องการให้โพสต์ที่รอเผยแพร่ถูกตรวจใหม่หรือยกเลิก | FR-CMS-023, FR-CMS-024 | MVP | ⏳ Phase 4 |
| US-CMS-03 | ในฐานะ Owner ฉันต้องการนำเข้าบทความจาก URL, RSS, WordPress หรือ Google Sheets | FR-CMS-002..004, FR-CMS-006, FR-CMS-007 | Should/Later | ⏳ Phase 4 |

### 4.13 TCAS Automation (FR-TCAS)

| ID | User story | FR | Priority | Status |
| - | - | - | - | - |
| US-TCAS-01 | ในฐานะ Owner ฉันต้องการให้ระบบสร้างแผนโพสต์เตือนตามกำหนดการรับสมัคร (ก่อนเปิด 3 วัน วันเปิด ก่อนปิด 7/3/1 วัน วันสุดท้าย) เฉพาะรายการที่ยังไม่พ้นกำหนด | FR-TCAS-001..011 | Should | ⏳ Phase 5 |
| US-TCAS-02 | ในฐานะ Reviewer ถ้าไม่มีเวลาปิดรับสมัคร ฉันต้องการให้ระบบส่งมาให้ตรวจ ไม่เดาเอง | FR-TCAS-013 | Should | ⏳ Phase 5 |
| US-TCAS-03 | ในฐานะ Owner เมื่อประกาศเลื่อนหรือยกเลิก ฉันต้องการให้คิวที่เกี่ยวข้องถูกระงับ/คำนวณใหม่/ยกเลิกทันที | FR-TCAS-014, FR-TCAS-015 | Should | ⏳ Phase 5 |

### 4.14 MCP Server (FR-MCP)

| ID | User story | FR | Priority | Status |
| - | - | - | - | - |
| US-MCP-01 | ในฐานะ Owner ฉันต้องการเชื่อม ChatGPT กับ Dream Social ด้วย OAuth และเลือกได้ว่าจะให้สิทธิ์ระดับไหน (read/draft/schedule/approve/publish/delete) | FR-MCP-001, FR-MCP-002, FR-MCP-051, FR-MCP-058, FR-AUTH-011 | MVP (read/draft/schedule) | ⏳ Phase 4 |
| US-MCP-02 | ในฐานะ Owner ฉันต้องการพิมพ์ "ดูโพสต์ที่ตั้งเวลาไว้วันนี้" หรือ "สร้างโพสต์จากบทความนี้ลง Facebook และ Instagram" แล้วได้ผลที่ถูกแบรนด์ | FR-MCP-019, FR-MCP-045, FR-MCP-046, FR-MCP-060, FR-MCP-061 | MVP | ⏳ Phase 4 |
| US-MCP-03 | ในฐานะ Owner ฉันต้องการให้คำสั่งสำคัญมี dry-run แสดงผลกระทบก่อนทำจริง และทุกคำสั่งถูกบันทึก audit | FR-MCP-055..057 | MVP | ⏳ Phase 4 |
| US-MCP-04 | ในฐานะ Owner ฉันต้องการสั่ง "หยุดโพสต์ของ แบรนด์ A ทั้งหมดชั่วคราว" ผ่าน ChatGPT | FR-MCP-023, FR-MCP-064 | MVP | ⏳ Phase 4 |

### 4.15 Automation Engine (FR-AUTO)

| ID | User story | FR | Priority | Status |
| - | - | - | - | - |
| US-AUTO-01 | ในฐานะ Owner ฉันต้องการสร้างกฎ "เมื่อ...ถ้า...ให้ทำ..." เช่น เมื่อบทความหมวด TCAS เผยแพร่ ให้สร้าง draft และขออนุมัติ | FR-AUTO-001..034 | Later (MVP มี automation สำเร็จรูปของ Ghost) | ⏳ Phase 5 |
| US-AUTO-02 | ในฐานะ Owner ฉันต้องการเห็นประวัติการทำงานของ automation และมั่นใจว่าไม่วนลูปหรือทำซ้ำ | FR-AUTO-035..037 | Later | ⏳ Phase 5 |

### 4.16 Notifications (FR-NOTI)

| ID | User story | FR | Priority | Status |
| - | - | - | - | - |
| US-NOTI-01 | ในฐานะ Reviewer ฉันต้องการได้รับแจ้งเมื่อมีโพสต์รออนุมัติ | FR-NOTI-002 | MVP | ⏳ Phase 2 |
| US-NOTI-02 | ในฐานะ Owner ฉันต้องการได้รับแจ้งเมื่อโพสต์ล้มเหลว/UNKNOWN หรือ token ใกล้หมดอายุ | FR-NOTI-003, FR-NOTI-004 | MVP | ⏳ Phase 2-3 |
| US-NOTI-03 | ในฐานะผู้ใช้ ฉันต้องการเลือกช่องทาง (in-app, e-mail) และประเภทการแจ้งเตือน | FR-NOTI-006 | Should | ⏳ Phase 2 |

### 4.17 Settings & Dashboard (FR-SET, FR-UI)

| ID | User story | FR | Priority | Status |
| - | - | - | - | - |
| US-SET-01 | ในฐานะผู้ใช้ ฉันต้องการตั้งชื่อ ภาษา (ไทย/อังกฤษ) และ timezone ของตัวเอง | FR-SET-001 | MVP | ✅ API |
| US-SET-02 | ในฐานะ Owner ฉันต้องการตั้งค่า workspace (ชื่อ timezone ภาษา สกุลเงิน) | FR-SET-002 | MVP | ✅ API |
| US-SET-03 | ในฐานะ Owner ฉันต้องการสร้าง API key สำหรับ AI agent/integration ที่สิทธิ์จำกัดและเพิกถอนได้ทันที | FR-AUTH-009 | MVP | ✅ |
| US-UI-01 | ในฐานะ Owner ฉันต้องการ Dashboard ที่บอกโพสต์วันนี้ รออนุมัติ ตั้งเวลา ล้มเหลว โพสต์ถัดไป ปฏิทินย่อ สุขภาพบัญชี token และค่าใช้จ่าย | FR-UI-002 | MVP | ⏳ (layout Phase 1, widget ข้อมูลจริงตาม Phase) |
| US-UI-02 | ในฐานะผู้ใช้ ฉันต้องการใช้ระบบได้ทั้งมือถือ แท็บเล็ต เดสก์ท็อป โหมดสว่าง/มืด และภาษาไทยสมบูรณ์ | FR-UI-001, FR-UI-003..005 | MVP | ⏳ Phase 1 (web กำลังทำ) |

## 5. Release Plan (Phase 0-8 ตาม §17)

```mermaid
flowchart LR
  P0["Phase 0 Discovery"] --> P1["Phase 1 Foundation"]
  P1 --> P2["Phase 2 Core Publishing"]
  P2 --> P3["Phase 3 Real Social: FB, IG, Threads first"]
  P3 --> P4["Phase 4 MCP + Ghost"]
  P4 --> MVP{{"MVP go-live"}}
  MVP --> P5["Phase 5 AI + Automation + TCAS"]
  P5 --> P6["Phase 6 Analytics"]
  P6 --> P7["Phase 7 Production hardening"]
  P7 --> P8["Phase 8 SaaS"]
```

> หมายเหตุ: Phase 7 (security review, backup, monitoring) มีงานบางส่วนที่ **ต้องทำก่อน MVP go-live** เช่น backup รายวันและ restore test (ดู NFR-AVL) จึงดึงเข้ามาเป็นเงื่อนไขของ MVP

| Phase | เป้าหมาย | Deliverables หลัก | Exit criteria | สถานะ |
| - | - | - | - | - |
| 0 Discovery & Planning | เข้าใจ requirement, API, ต้นทุน, ความเสี่ยง | research 4 ไฟล์, SOCIAL_API_MATRIX, COST_ESTIMATION, เอกสาร requirement ชุดนี้ | เจ้าของตอบ open questions §9 | ✅ research · เอกสาร requirement 2026-12-21 |
| 1 Foundation | ระบบฐานที่ปลอดภัยและแยก tenant | repo, Docker Compose, PostgreSQL 18, Redis 8, auth+2FA, workspace, brand, RBAC, API keys, audit, outbox, dashboard layout | test ทั้งหมดผ่าน, OpenAPI contract test ผ่าน, web build ผ่าน | ✅ backend · ⏳ web |
| 2 Core Publishing | วงจรโพสต์ครบด้วย Mock Provider | composer, media library (S3), calendar, scheduling rules, queue worker, approval (manual), publishing engine, Mock Provider 🧪, notifications in-app/e-mail | สถานการณ์ทดสอบ §16 ข้อ 1-13 ผ่านกับ Mock Provider | ⏳ |
| 3 Real Social Integration | เผยแพร่จริงตามลำดับ FB → IG → Threads → X → TikTok → YouTube → LINE OA → อื่น ๆ | provider adapters, OAuth connect, token refresh, health, capability flags, reconciliation | FB/IG/Threads ผ่าน acceptance บนบัญชีทดสอบที่เจ้าของอนุญาต | ⏳ 🔑 |
| 4 MCP & CMS | ChatGPT + Ghost | MCP server (OAuth 2.1, dual-era), tools ชุด read/draft/schedule, Ghost webhook → drafts, WordPress, webhooks, Google Sheets | คำสั่งไทย 7 ตัวอย่างผ่าน E2E (publish ผ่าน Mock) | ⏳ 🔑 |
| 5 AI & Automation | ลดงานคนด้วย AI ที่ปลอดภัย | AI provider interface, brand voice, automation builder, TCAS reminders, smart scheduling, multi-level/risk-based approval | % AI draft ที่อนุมัติ ≥ 60%, 0 fabricated facts | ⏳ |
| 6 Analytics | วัดผล content | collection jobs, dashboard, reports, export, best time, cost tracking | metric ตรงกับ API, N/A ถูกต้อง | ⏳ |
| 7 Production | พร้อมใช้งานระยะยาว | security review, performance, OpenTelemetry, Sentry, Grafana, backup/restore drill, recovery testing, docs | RPO/RTO ผ่าน drill | ⏳ |
| 8 SaaS Expansion | เปิดให้ลูกค้าภายนอก | billing (Stripe), plans, quota, public API, white label, onboarding, Meta Tech Provider (Mode B) | ตัดสินใจทางธุรกิจโดยเจ้าของ | ⏳ 🔑 |

## 6. MVP Definition

**MVP = core path ของ Phase 1-4 สำหรับ แบรนด์ A** — ใช้แทน Buffer บน Facebook Page + Instagram + Threads พร้อม approval, scheduling rules, Ghost → drafts และ MCP ระดับ read/draft/schedule

### 6.1 MUST (อยู่ใน MVP)

| # | ความสามารถ | FR หลัก | Phase |
| - | - | - | - |
| 1 | Auth อีเมล/รหัสผ่าน + 2FA + session/device + password reset + audit | FR-AUTH-001, 003..006, 010, 012..014 | 1 ✅ |
| 2 | Workspace/Brand/Website/Team/RBAC + brand restriction + API keys | FR-WS-001..005, FR-WS-012..014, FR-AUTH-007..009 | 1 ✅ |
| 3 | Dashboard layout ภาษาไทย responsive + loading/empty/error/success | FR-UI-001..005 | 1 ⏳ |
| 4 | Composer: หลายบัญชี, แคปชันกลาง+รายแพลตฟอร์ม, character counter, รูป/หลายรูป/carousel/วิดีโอ/Reels, alt text, first comment (FB/IG), auto save, draft, version history, duplicate, preview | FR-CMP (MVP ทั้งหมด) | 2 |
| 5 | Calendar เดือน/สัปดาห์/วัน/รายการ/คิว, drag & drop reschedule, filter brand/platform/status, timezone | FR-CAL (MVP) | 2 |
| 6 | Scheduling rules: posting slots, add to queue/next slot, min interval 2 ชม., daily limit, Reels lead 45 นาที, blackout, duplicate check, expiry check, pause/resume, emergency stop, หยุดเฉพาะ social/reel/poster, ยกเลิกทั้งบทความ | FR-SCH (MVP) | 2 |
| 7 | Publishing engine: outbox, persistent queue, lock, idempotency, retry+backoff, DLQ, partial success, UNKNOWN + reconciliation, manual retry, history | FR-PUB (ทั้งหมด) | 2 (🧪 Mock) + 3 (จริง) |
| 8 | Media library บน S3 (`dream-social-media` path เดิม), folder, tag, search, preview, resize รูป 4 ขนาด, signed URL ที่อายุพอ | FR-MED (MVP) | 2 🔑 |
| 9 | Approval: manual 1 ระดับ ผูกกับเวอร์ชัน, comment, request changes, reject, revoke, re-approval เมื่อแก้ไข, AI ห้ามอนุมัติงานตัวเอง | FR-APR (MVP) | 2 |
| 10 | Provider adapters: Facebook Pages, Instagram (Business/Creator), Threads + OAuth connect, token refresh, health, capability flags | FR-SOC-001..003, 014..022, 036 | 3 🔑 |
| 11 | Ghost webhook → ตรวจแบรนด์ → ดึงบทความ → ตรวจซ้ำ/หมดอายุ → draft รายแพลตฟอร์ม (template; AI เป็นตัวเลือกถ้าเจ้าของอนุมัติงบ) → approval → schedule → publish → บันทึก post ID/URL; รองรับ update/unpublish | FR-CMS-001, 005, 007, 008..021, 023, 024 | 4 🔑 |
| 12 | MCP server (Streamable HTTP, OAuth 2.1+PKCE) tools: workspace ทั้งหมด, posts read/draft/schedule/reschedule/cancel, calendar ทั้งหมดรวม pause/resume, media read/validate, submit_for_approval, list_pending_approvals; dry-run, idempotency, audit | FR-MCP (MVP) | 4 |
| 13 | Notifications in-app + e-mail: รออนุมัติ, ล้มเหลว/UNKNOWN, token ใกล้หมดอายุ | FR-NOTI-001..004 | 2-3 |
| 14 | Backup รายวัน + restore test, health/metrics | NFR-AVL-03..05, NFR-OBS | 7 (ดึงมาก่อน go-live) |

### 6.2 ไม่อยู่ใน MVP

X, TikTok, YouTube, LINE OA และแพลตฟอร์มอื่น · AI เต็มรูปแบบ · automation builder · TCAS automation · analytics/report/export · multi-level/risk-based approval · billing (รายละเอียด [BUSINESS_REQUIREMENTS.md §8](BUSINESS_REQUIREMENTS.md#8-out-of-scope-สำหรับ-mvp))

### 6.3 MVP core path

```mermaid
flowchart LR
  ghost["Ghost: article published"] --> wh["Webhook verified"]
  wh --> draft["Drafts per platform: FB, IG, Threads"]
  chat["ChatGPT via MCP: create_draft"] --> draft
  human["Creator in Composer"] --> draft
  draft --> review{"Reviewer approves version?"}
  review -->|"request changes"| draft
  review -->|"approved"| sched["Schedule: slot + rules check"]
  sched --> queue["Queue: brand check, expiry check"]
  queue --> pub["Worker publishes per target"]
  pub --> ok["PUBLISHED: store post id + url"]
  pub --> fail["FAILED or UNKNOWN: reconcile, retry failed target only"]
```

## 7. Assumptions & Dependencies

- Meta developer app ของเจ้าของ (Standard Access, ผู้เชื่อมบัญชีทุกคนมี role บนแอป) 🔑
- Ghost Admin API key + สิทธิ์ตั้ง webhook บน example.com 🔑
- AWS IAM credential ที่จำกัดเฉพาะ bucket `dream-social-media` 🔑
- โดเมน `social.example.com` ผ่าน Cloudflare พร้อม HTTPS สาธารณะ (สำหรับ OAuth callback, webhook, MCP)
- ChatGPT แผนที่รองรับ custom MCP server แบบมี write action (หรือใช้ Claude) 🔑
- SMTP สำหรับอีเมลแจ้งเตือน 🔑

## 8. Success Metrics

| Metric | Target | ช่วงวัด | แหล่งข้อมูล |
| - | - | - | - |
| ค่า Buffer ต่อเดือน | 0 THB | 30 วันหลัง MVP | ใบเสร็จ |
| โพสต์ที่เผยแพร่ผ่านระบบ / สัปดาห์ | ≥ baseline Buffer | รายสัปดาห์ | `post_targets` |
| Failed-post rate (หลัง auto retry) | < 2% | รายเดือน | `post_targets` |
| Publish dispatch delay p95 | ≤ 60 วินาที | ต่อเนื่อง | Prometheus |
| โพสต์ซ้ำที่เกิดจากระบบ | 0 | ต่อเนื่อง | reconciliation log |
| โพสต์หมดเขต / ข้ามแบรนด์ / ไม่มีการอนุมัติ | 0 / 0 / 0 | ต่อเนื่อง | audit + rule engine |
| บทความ Ghost → draft อัตโนมัติ | ≥ 90% ภายใน 5 นาที | รายเดือน | `automation_runs` |
| AI draft ที่อนุมัติได้ | ≥ 60% (3 เดือนแรก) | รายเดือน | `approval_history` |
| คำสั่ง MCP ภาษาไทยตัวอย่าง | 7/7 ผ่าน | ก่อน go-live | E2E |
| เวลาที่เจ้าของใช้จัดการโพสต์/สัปดาห์ | ลดลง ≥ 50% จากเดิม | หลัง 1 เดือน | self-report |

## 9. Open Questions for the Owner

เฉพาะเรื่องที่มีผลต่อ business logic ค่าใช้จ่าย ความปลอดภัย หรือย้อนกลับยาก (ตาม §21) — เรื่องเทคนิคทั่วไปทีมตัดสินใจเองและบันทึกใน ADR

| # | คำถาม | ทำไมต้องถาม | ค่าเริ่มต้นที่ทีมจะใช้ถ้ายังไม่ได้คำตอบ |
| - | - | - | - |
| Q1 | นอกจาก FB Page + IG + Threads แพลตฟอร์มไหนที่ **ต้องมี** ก่อนยกเลิก Buffer? (Buffer ปัจจุบันโพสต์ไปช่องทางใดบ้าง) | กำหนดขอบเขต MVP และวันยกเลิก Buffer | MVP = 3 แพลตฟอร์ม Meta |
| Q2 | ยอมซื้อเครดิต X API หรือไม่ และงบเดือนละเท่าไร? (โพสต์มีลิงก์ $0.20/โพสต์ ไม่มีลิงก์ $0.015/โพสต์) | ค่าใช้จ่ายจริงต่อโพสต์ | ไม่เปิด X จนกว่าได้รับอนุมัติ |
| Q3 | ต้องการส่ง LINE OA broadcast หรือไม่ ใช้แพ็กเกจใด (ฟรี 300 / เบสิก 1,280 บาท / โปร 1,780 บาท ต่อเดือน + VAT) และ OA มีเพื่อนประมาณกี่คน? | คิดเงินตามจำนวนผู้รับ ส่งแล้วลบไม่ได้ | ไม่เปิด LINE broadcast อัตโนมัติ |
| Q4 | ยอมรับ TikTok แบบ draft upload/private เท่านั้นหรือจะยื่น audit (ซึ่ง guideline อาจไม่รับเครื่องมือภายใน)? | อาจโพสต์สาธารณะไม่ได้เลย | draft upload เท่านั้น |
| Q5 | Meta app: ใช้แอปของเจ้าของเอง (Standard Access ผู้เชื่อมบัญชีต้องมี role บนแอป) ไปก่อนใช่หรือไม่ และมีแผนทำ Business Verification/Tech Provider สำหรับ SaaS เมื่อไร? | กำหนด onboarding และงาน App Review | Mode A ต่อ workspace |
| Q6 | ใน MVP ต้องการให้ AI เขียนแคปชันจาก Ghost เลยหรือใช้ template ก่อน? ถ้าใช้ AI: provider ใด และงบต่อแบรนด์ต่อเดือนกี่บาท? | ค่าใช้จ่าย AI และความเสี่ยงข้อเท็จจริง | template ก่อน, AI ปิด |
| Q7 | AI Agent ผ่าน MCP ควรได้สิทธิ์ `posts.schedule` (ตั้งเวลาโพสต์ที่ **อนุมัติแล้ว**) โดยค่าเริ่มต้นหรือไม่? และอนุญาตให้ AI อนุมัติ/เผยแพร่ได้ในกรณีใดบ้าง (ค่าเริ่มต้น = ไม่ได้)? | ความปลอดภัยและ business rule | AI = read + draft + submit; schedule ต้องเปิดเอง |
| Q8 | โพสต์ที่ Owner สร้างเองต้องผ่านการอนุมัติหรือไม่ (ทำงานคนเดียว)? ต้องการ self-approval สำหรับ owner หรือ automatic approval สำหรับบางแพลตฟอร์ม? | กระทบ workflow ประจำวัน | owner อนุมัติงานตัวเองได้ด้วยการกดยืนยัน (บันทึก audit) แต่ AI ไม่ได้ |
| Q9 | ChatGPT ที่ใช้เป็นแผนใด (Plus/Pro/Business)? ถ้าแผนไม่รองรับ custom MCP แบบมี write action ยอมใช้ Claude แทนหรือไม่? | ChatGPT ยืนยันเฉพาะ Business/Enterprise/Edu | รองรับทั้งคู่, ทดสอบกับ Claude ก่อน |
| Q10 | ยอมให้ MCP endpoint และ OAuth server เปิดเป็น HTTPS สาธารณะบน `social.example.com` หรือต้องการผ่าน tunnel/จำกัด IP? | attack surface | สาธารณะ + OAuth + rate limit + Cloudflare |
| Q11 | แบรนด์ถัดไปใช้แพลตฟอร์มใด มีเว็บไซต์/CMS อะไร และต้องการ reviewer แยกหรือไม่? | config แบรนด์ที่สอง | ใช้ค่าเริ่มต้นของระบบ (TCAS เป็นโมดูลเสริม) |
| Q12 | ข้อมูล TCAS (วันเปิด-ปิดรับสมัคร) จะมาจากไหน: custom fields ใน Ghost, Google Sheets หรือกรอกในระบบ? ใครเป็นผู้ verify? | ออกแบบ data source ของ automation | Google Sheets + verify โดย reviewer |
| Q13 | วันหยุดสำหรับ holiday settings ใช้ปฏิทินวันหยุดราชการไทยที่กรอกเอง หรือต้องการให้ระบบนำเข้า? | business rule การงดโพสต์ | กรอกเองต่อ workspace |
| Q14 | อนุญาตให้ทดสอบโพสต์จริงบนเพจ/บัญชีทดสอบได้เมื่อใด และใช้บัญชีใด (IG/Threads ไม่มี sandbox)? | ห้ามโพสต์จริงโดยไม่ได้รับอนุญาต | ไม่โพสต์จริงจนกว่าได้รับอนุญาตเป็นลายลักษณ์อักษรใน PROGRESS.md |
| Q15 | ระยะเก็บข้อมูล: audit log 365 วัน (ค่าปัจจุบัน), publishing logs, analytics snapshots — ต้องการยาวกว่า/สั้นกว่านี้หรือไม่? backup เก็บกี่วันบน S3 (มีค่าใช้จ่าย)? | PDPA และค่า storage | ตามตารางใน NFR-RET |
| Q16 | ต้องการแสดงวันที่แบบพุทธศักราช (พ.ศ.) ใน UI เป็นค่าเริ่มต้นหรือไม่? | การแสดงผลวันที่ทั้งระบบ | ตัดสินแล้ว (2026-12-28): ภาษาไทยแสดง พ.ศ. ทุกจุด รวมช่องเลือกวันที่; ภาษาอื่นแสดง ค.ศ.; ค่าที่เก็บและ API เป็น ค.ศ. เสมอ |
| Q17 | มีแผนเปิด SaaS ให้ลูกค้าภายนอกเมื่อไร? | กระทบลำดับงาน Phase 8 และ Meta Mode B | ยังไม่กำหนด |
