# นโยบาย Public API

ส่วนที่ผู้ใช้ภายนอกพึ่งพาได้คือ operation ที่มี `x-stability: stable` ใน [api/openapi.yaml](../api/openapi.yaml) อ่านแบบหน้าเว็บได้ที่ `/api/docs` ของระบบที่ติดตั้งเอง operation อื่นเป็นของหน้าเว็บเรา เปลี่ยนได้โดยไม่แจ้ง

## Versioning

- ภายใน `/api/v1` เปลี่ยนแบบเพิ่มเท่านั้น: เพิ่ม operation, field ในคำตอบ, parameter ที่ไม่บังคับ, ค่า event และรหัส error ใหม่ ผู้ใช้ต้องทนต่อ field และค่าที่ไม่รู้จัก
- ห้าม: ลบหรือเปลี่ยนชื่อ path/field, เปลี่ยนชนิดหรือความหมาย, เพิ่มค่าที่บังคับส่ง, เปลี่ยนสิทธิ์ที่ต้องใช้ ถ้าจำเป็นให้ทำใน `/api/v2`
- เลิกใช้: ตอบพร้อม header `Deprecation` และ `Sunset` อย่างน้อย 6 เดือนก่อนถอด และระบุใน CHANGELOG
- `api/stable.txt` คือ snapshot ของสัญญา มี test (`go test ./internal/apidocs`) กันการเปลี่ยนโดยไม่ตั้งใจ หลังเพิ่มของใหม่ให้รัน `UPDATE_API_SNAPSHOT=1 go test ./internal/apidocs`

## การเรียกใช้

- ยืนยันตัวตนด้วย `Authorization: Bearer dsk_...` สิทธิ์ของ key คือ scope ที่ระบุในแต่ละ operation และไม่เกินสิทธิ์ของผู้สร้าง
- จำกัด 600 request ต่อนาทีต่อ key (`API_KEY_RATE_LIMIT`) คำตอบมี `RateLimit-Limit`, `RateLimit-Remaining`, `RateLimit-Reset` และเมื่อเกินได้ 429 พร้อม `Retry-After`
- รายการยาวแบ่งหน้าด้วย `next_cursor`: ส่งกลับเป็น `?cursor=` จนได้ `null` อย่าตีความค่าใน cursor
- Error: `{"error": {code, message, params, details}, "request_id"}` ให้ตัดสินจาก `code` เท่านั้น `message` เป็นข้อความภาษาอังกฤษสำหรับนักพัฒนาและเปลี่ยนได้
- คำสั่งที่เปลี่ยนข้อมูลส่ง `Idempotency-Key` เพื่อให้ลองใหม่ได้โดยไม่เกิดซ้ำ

## Event webhooks

สมัครที่ `/api/v1/workspaces/{id}/event-webhooks` ตรวจลายเซ็น `X-DS-Signature: t=<unix>,v1=<hex>` โดยคำนวณ HMAC-SHA256 ของ `<t>.<body>` ด้วย secret (ช่วง 24 ชั่วโมงหลังเปลี่ยน secret จะมี `v1` สองค่า ตรงค่าใดค่าหนึ่งพอ) และควรปฏิเสธ `t` ที่เก่าเกิน 5 นาที
`X-DS-Delivery` คงเดิมเมื่อส่งซ้ำ ใช้กันประมวลผลซ้ำ ส่งไม่สำเร็จจะลองใหม่โดยเว้นช่วงนานขึ้นเรื่อย ๆ รวม 12 ครั้งในราวหนึ่งชั่วโมง และเมื่อปลายทางล้มเหลวติดกันหลายครั้งระบบจะพักปลายทางนั้นชั่วคราว (ส่งซ้ำเองได้จากประวัติการส่ง)
`post.failed` ที่มี status `PARTIALLY_PUBLISHED` ส่งเมื่อสถานะของโพสต์เปลี่ยนเท่านั้น: ลองใหม่แล้วยังเผยแพร่ได้บางส่วนเหมือนเดิมจะไม่มี event ใหม่
ลำดับการมาถึงไม่รับประกัน ให้เทียบ `time` หรืออ่านโพสต์ล่าสุดผ่าน API
