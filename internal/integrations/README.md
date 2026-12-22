# internal/integrations — แหล่งบทความ (CMS / RSS / URL import)

## สิ่งที่ทำ

- CRUD integration ต่อแบรนด์ (credential และ webhook secret เข้ารหัสด้วย keyring, secret แสดงครั้งเดียว, หมุนได้โดย secret ก่อนหน้าใช้ได้อีก 24 ชม.; กรณีรั่วส่ง `?revoke_previous=true` หรือเรียก `POST …/revoke-previous-secret` เพื่อเลิกใช้ทันที) · `Purge` ลบ webhook delivery ที่เก่ากว่า 30 วัน
- Webhook ขาเข้า `POST /webhooks/inbound/{integrationID}`: Ghost (`X-Ghost-Signature`), อื่น ๆ (`X-DS-Signature: t=<sec>,v1=<hex>`), timestamp ±5 นาที, body ≤ 1 MiB, ตอบเร็วแล้วทำงานผ่าน outbox
- Replay key มาจากข้อมูลที่ลงนามเท่านั้น: Ghost = `event:postId:updated_at`, generic = SHA-256 ของ `t.body` (ไม่ใช้ header `X-DS-Delivery` เพราะไม่อยู่ในลายเซ็น)
- Ghost/WordPress ดึงบทความจาก CMS เสมอ (ไม่เชื่อ body) และไม่ตาม redirect เพื่อไม่ให้ credential รั่ว ส่วน generic/custom ใช้บทความใน payload ที่ลงนาม
- RSS/Atom polling พร้อม ETag/Last-Modified (รอบแรกเก็บอย่างเดียว ไม่ส่ง event), Manual URL import ผ่าน `safehttp`

## Payload ของ generic / custom CMS

```json
{"event":"article.published","article":{"id":"a1","url":"https://…","title":"…","excerpt":"…","body":"…","image_url":"…","tags":["…"],"published_at":"…","updated_at":"…","expires_at":"…"}}
```

`event`: `article.published | article.updated | article.unpublished | article.deleted` (WordPress ใช้รูปเดียวกันแต่ส่งแค่ `article.id`)

## เมื่อบทความเปลี่ยน (outbox `integrations.article_posts`, หนึ่ง transaction ต่อโพสต์)

| กรณี | ผล |
|---|---|
| แก้เนื้อหา | ยกเลิกคิว แล้วส่งกลับ `PENDING_REVIEW` โดยบังคับให้คนตัดสิน (คงผู้ส่งเดิมไว้ จึงอนุมัติของตัวเองไม่ได้ถ้า policy ห้าม) |
| ถอน/ลบ | ยกเลิก target ที่ยังไม่เผยแพร่ เพิกถอนการอนุมัติ โพสต์เป็น `CANCELLED` (ไม่ลบแถวบทความ) |
| กำลังเผยแพร่ (PROCESSING/UNKNOWN ที่ยังมีงาน) | ยกเลิกเท่าที่ได้ เพิกถอนการอนุมัติ แจ้งเตือนครั้งเดียว แล้วลองใหม่แบบ backoff (สูงสุด 100 ครั้ง) |
| เผยแพร่แล้วบางส่วน | ยกเลิกส่วนที่เหลือและแจ้งเตือน |
| Draft | คอมเมนต์ในประวัติและแจ้งเตือน |

ไม่ใช้สถานะ `PAUSED` เพราะการ resume คิวจะตั้งเวลาโพสต์เหล่านั้นใหม่โดยไม่มีคนตรวจ
`article_post_syncs` (migration 00010) จำว่าโพสต์ตรวจกับ revision ไหนแล้ว เหตุการณ์ซ้ำหรือมาช้าจึงไม่ยกเลิกโพสต์ที่คนอนุมัติใหม่

ผู้ที่สร้างโพสต์จากบทความต้องเรียก `integrations.LinkPost` ใน transaction เดียวกัน; การ duplicate โพสต์คัดลอกลิงก์ให้แล้ว

## ยังไม่ทำ / ยังไม่ยืนยัน

- เขียนสถานะกลับ CMS (FR-CMS-021), Google Sheets, mapping ของ Custom CMS API, polling ของ WordPress
- ยังไม่ได้ทดสอบกับ Ghost/WordPress จริง (ใช้ stub) · รูปแบบลายเซ็น Ghost ยืนยันจาก source ไม่ใช่เอกสาร (ดู docs/SECURITY.md §14.2)
- รหัส error ของ Ghost (`NotFoundError`) และ WordPress (`rest_forbidden`) สำหรับบทความที่หาย/ไม่สาธารณะไม่ระบุในเอกสารทางการ; ถ้าไม่ตรง งานจะ error และไม่ยกเลิกโพสต์
- อ้างอิง: <https://docs.ghost.org/admin-api>, <https://developer.wordpress.org/rest-api/reference/posts/>

## Tests

`TEST_DATABASE_URL=… go test -race ./internal/integrations`

## Google Sheets (FR-CMS-006) 🧪 🔑

อ่านอย่างเดียว ผ่าน service account (แชร์ชีตให้อีเมลใน `config.client_email`) · [values.get v4](https://developers.google.com/workspace/sheets/api/reference/rest/v4/spreadsheets.values/get) · [service account JWT](https://developers.google.com/identity/protocols/oauth2/service-account) · [โควตา 300 reads/นาที/project](https://developers.google.com/workspace/sheets/api/limits)

- เก็บเฉพาะ `client_email` + `private_key` (เข้ารหัส) · token URL คงที่ ไม่ใช้ค่าจากไฟล์ · key ใช้ไม่ได้ = ปฏิเสธตอนบันทึก (`sheet_key_invalid`)
- สร้างแล้วอยู่สถานะ paused → `POST …/preview` (ไม่เขียนอะไร) → `POST …/activate {import_existing}` (ค่าเริ่มต้น: เฉพาะแถวที่เพิ่มภายหลัง)
- แถวใหม่ → บทความ + โพสต์ **DRAFT** ของ `account_ids` (ไม่ส่งอนุมัติ ไม่ตั้งเวลา ไม่เผยแพร่) · สูงสุด 50 draft ต่อรอบ ที่เหลือรอบถัดไป · แจ้งเตือนหนึ่งครั้งต่อรอบ · รอบแรก (backlog) ไม่ยิงเหตุการณ์ให้ automation
- ทุกช่องเป็นข้อความล้วน · ลิงก์/รูปตรวจ URL เหมือนการนำเข้าอื่น · คอลัมน์หมดอายุ: ปีมากกว่า 2400 ถือเป็น พ.ศ. แล้วแปลง (เห็นใน preview) และปฏิเสธวันที่เกิน 10 ปีข้างหน้า · แถวไม่มีลิงก์ได้ที่อยู่ภายในชีตซึ่งไม่ถูกใส่ในโพสต์/ข้อความใด (`integrations.PublicURL`) · แถวที่มีปัญหาถูกข้ามพร้อมรหัสเหตุผลใน preview
- หัวตารางเปลี่ยนหรือคอลัมน์ที่จับคู่หาย → paused พร้อม `reason_code` · เปลี่ยนชีต/ช่วง/การจับคู่ต้อง preview + activate ใหม่
- จำกัด 500 แถว / 2 MB · ไม่เขียนกลับลงชีต (FR-AUTO-033 ยังไม่ทำ) · แถวที่ถูกลบไม่มีผล · ทดสอบกับ stub เท่านั้น ยังไม่เคยเรียก Google จริง
