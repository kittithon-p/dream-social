# internal/automation — Automation แบบ trigger / condition / action

## ใช้ได้

- Trigger: `article_published`, `article_updated`, `article_unpublished`, `scheduled_time`, `deadline_approaching` (วันหมดอายุของบทความ), `post_published`, `post_failed`, `token_expiring`, `webhook_received`, `engagement_threshold`
- Condition (ทุกข้อต้องจริง, กลุ่ม `any` ได้หนึ่งชั้น): platform, category (tag แรก), tag, keyword, date, time, approval_status, content_status, media_available, budget_remaining (USD)
- Action: `create_draft` (เลือกบัญชี, template `{{title}} {{url}} {{excerpt}}`, `use_ai`), `request_approval`, `schedule_post` (slot ว่างถัดไป หลังอนุมัติ), `send_notification`, `cancel_post`, `call_webhook`, `update_post`, `create_reminder`
- ประวัติ, dry run (ไม่สร้างอะไรและไม่เรียก AI), pause/resume, retry run ที่ล้มเหลว, จำกัดจำนวนครั้งต่อชั่วโมง

## ความปลอดภัย

- เหตุการณ์เดียวกันทำงานครั้งเดียวต่อ automation (unique key); ผลใน DB ทั้งหมดของ run commit พร้อมกัน
- กันลูป: เหตุการณ์จากโพสต์ที่ automation สร้างพก chain; ซ้ำตัวเองหรือลึกเกิน 3 = `skipped_loop`
- โพสต์ที่ AI เขียนเป็น `automation` (AI-created ตามกติกาอนุมัติ); ถ้ามีวันที่/ตัวเลข/ลิงก์บังคับให้คนอนุมัติ; ถ้ามีข้อเท็จจริงที่ไม่มีในต้นฉบับจะไม่ส่งอนุมัติ (run = `needs_review`)
- ผู้เขียนต้องมีสิทธิ์ของ action นั้นเอง; **ผู้แก้ rule ล่าสุด**นับเป็นผู้ส่งตรวจ (policy ห้ามอนุมัติของตัวเองจึงมีผล)
- ถ้า AI (MCP/AI API key) เป็นผู้เขียน rule ล่าสุด ข้อความนับเป็น AI และต้องให้คนอนุมัติเสมอ (migration 00015)
- บทความถูกล็อกและเทียบ revision ใน transaction ที่สร้างโพสต์; ถ้าเปลี่ยนระหว่าง run จะไม่สร้างอะไร
- ตั้งเวลา/ยกเลิก/retry ทำหลัง commit ผ่านงานแยก (`automation.cancel_post` ทีละโพสต์ ลองใหม่ถ้ากำลังเผยแพร่, `automation.run`)
- Webhook ขาออก: HTTPS เท่านั้น, ไม่เข้า private network, ลงลายเซ็น `X-DS-Signature`, `X-DS-Delivery` = run:step, retry ผ่าน outbox

## Webhook ขาเข้า (`webhook_received`)

`POST /webhooks/automations/{id}` ลงลายเซ็น `X-DS-Signature: t=<sec>,v1=<hex>` (±5 นาที, body ≤ 1 MiB) secret แสดงครั้งเดียวตอนสร้าง และหมุนได้ด้วย `POST …/automations/{id}/webhook-secret` (ตัวเก่าเลิกใช้ทันที) · body: `{"title","text","url","tags"}` ใช้ใน condition และ template `{{title}} {{excerpt}} {{url}}` · **โพสต์ที่สร้างจากข้อมูลนี้ต้องมีคนอนุมัติเสมอ**

## `engagement_threshold`

`trigger_config: {metric, at_least, window_days}` · metric: impressions, reach, views, likes, comments, shares, engagements, engagement_rate (engagements ÷ reach × 100 — นิยามของโมดูลนี้) · ใช้เฉพาะตัวเลขจริง (ไม่ใช้ข้อมูลจำลอง) ค่าที่ platform ไม่รายงานไม่นับ · ยิงครั้งเดียวต่อ target ต่อเกณฑ์

## `update_post` และ `create_reminder`

- `update_post`: เขียน caption ใหม่จาก template ให้โพสต์ที่ยังไม่เผยแพร่ (ของบทความหรือของเหตุการณ์) ถอนการอนุมัติ เอาออกจากคิว และส่งอนุมัติใหม่ตามนโยบายแบรนด์ (draft ยังเป็น draft) · ไม่ตั้งเวลาให้ใหม่ · โพสต์ที่เผยแพร่แล้วบางส่วนไม่ถูกแตะ
- `create_reminder` (`days_before`, `template`, `account_ids`): ต้องเป็นบทความที่มีวันหมดเขต (`expires_at`) ตั้งเวลา 09:00 ของแบรนด์ก่อนวันหมดเขต N วัน เฉพาะเวลาในอนาคต โพสต์หมดอายุพร้อมวันนั้น อนุมัติช้าหรือวันหมดเขตเปลี่ยน = ไม่ตั้งเวลา · reminder เดียวกัน (บทความ + วันหมดเขต + จำนวนวัน + ชุดบัญชี) สร้างครั้งเดียวไม่ว่า rule ไหนขอ และคนยกเลิกแล้วไม่สร้างใหม่ (สร้างใหม่ได้เฉพาะที่ระบบหยุดเพราะบทความถูกถอน) · หนึ่ง rule มี `create_draft` หรือ `create_reminder` ได้อย่างเดียว (7/3/1 วัน = สาม rule) · พลาดเวลาหรือตั้งเวลาไม่ได้จะแจ้งผู้มีสิทธิ์ตั้งเวลา
- ถ้าแบรนด์ปิด "block expired content" เครื่องมือเผยแพร่จะไม่บังคับวันหมดอายุของ reminder เมื่อคิวถูกหยุดแล้วเปิดใหม่ภายหลัง

## ยังไม่ทำ

- Action `generate_media`, `update_google_sheets` · AI เขียนใน `update_post`/`create_reminder`
- condition brand (rule ผูกแบรนด์อยู่แล้ว), verification_status · รูปจาก feature image ของบทความ (แพลตฟอร์มที่ต้องมีรูปจะถูกข้าม)
- การแก้โพสต์ของบทความที่เปลี่ยน/ถอนทำโดย `internal/integrations` อยู่แล้ว ไม่ต้องตั้ง rule
