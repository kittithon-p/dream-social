# internal/automation — Automation แบบ trigger / condition / action

## ใช้ได้

- Trigger: `article_published`, `article_updated`, `article_unpublished`, `scheduled_time`, `deadline_approaching` (วันหมดอายุของบทความ), `post_published`, `post_failed`, `token_expiring`
- Condition (ทุกข้อต้องจริง, กลุ่ม `any` ได้หนึ่งชั้น): platform, category (tag แรก), tag, keyword, date, time, approval_status, content_status, media_available, budget_remaining (USD)
- Action: `create_draft` (เลือกบัญชี, template `{{title}} {{url}} {{excerpt}}`, `use_ai`), `request_approval`, `schedule_post` (slot ว่างถัดไป หลังอนุมัติ), `send_notification`, `cancel_post`, `call_webhook`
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

## ยังไม่ทำ

- Trigger `webhook_received`, `engagement_threshold` · Action `generate_media`, `update_post`, `create_reminder`, `update_google_sheets`
- condition brand (rule ผูกแบรนด์อยู่แล้ว), verification_status · รูปจาก feature image ของบทความ (แพลตฟอร์มที่ต้องมีรูปจะถูกข้าม)
- การแก้โพสต์ของบทความที่เปลี่ยน/ถอนทำโดย `internal/integrations` อยู่แล้ว ไม่ต้องตั้ง rule
