# แพ็กเกจ โควตา และ Billing (ตัวเลือกสำหรับผู้ที่ดูแลระบบให้ผู้อื่น)

> **ใบอนุญาต:** Dream Social ใช้ [PolyForm Shield 1.0.0](../LICENSE.md) ใช้ในธุรกิจของตนเองได้ แต่ห้ามให้บริการเป็นบริการตั้งเวลาโพสต์แก่บุคคลที่สาม แพ็กเกจและ billing สำหรับขายบริการจึงเป็นของเจ้าของโครงการหรือผู้ที่ได้รับอนุญาตเท่านั้น ส่วนการใช้เป็นโควตาภายในองค์กรทำได้ทุกคน

ค่าเริ่มต้นคือ **ปิดทั้งหมด**: ไม่ตั้ง `PLANS_ENABLED` ระบบจะไม่ query แพ็กเกจเลยและ route ของแพ็กเกจตอบ 404

## เปิดใช้โควตา

1. สร้างแพ็กเกจ: `api plans set free --file free.json`

```json
{ "name": "Free", "limits": { "brands": 1, "social_accounts": 3, "members": 2, "scheduled_posts_per_month": 30,
  "storage_bytes": 1073741824, "ai_usd_per_month": 0, "api_calls_per_month": 1000, "owned_free_workspaces": 1 },
  "features": { "automation": false } }
```

2. ตั้ง `PLANS_ENABLED=true` และ (ถ้าต้องการ) `PLAN_DEFAULT=free` ให้ api, worker, scheduler, mcp-server · ถ้าชื่อแพ็กเกจไม่มีอยู่ service จะไม่เริ่มทำงานและบอกเหตุผล

ลิมิตที่ไม่ได้เขียน = ไม่จำกัด · feature ที่ไม่ได้เขียน = เปิด (`ai`, `automation`, `integrations`, `api_access`) · เดือนนับตาม UTC · ลดแพ็กเกจไม่ลบหรือปิดของเดิม และไม่หยุดโพสต์ที่ตั้งเวลาไว้แล้ว

โพสต์ต่อเดือนนับเฉพาะปลายทางที่รอเผยแพร่หรือเผยแพร่แล้ว (ล้มเหลว/ยกเลิก/หมดอายุไม่นับ) · โพสต์ที่ระบบยกเลิกเพราะบทความหรือเดดไลน์เปลี่ยนได้ที่เดิมคืน · ถ้าผู้ใช้แก้โพสต์ที่ตั้งเวลาไว้ในเดือนที่เกินโควตาแล้ว (เช่นหลังลดแพ็กเกจ) จะตั้งเวลาใหม่ไม่ได้

## คำสั่งของผู้ดูแล

`api plans list | set <code> --file plan.json | archive <code> | assign <workspace-slug> <code> | unassign <workspace-slug> | assign-unassigned <code> | usage <workspace-slug>` · `assign-unassigned` ไม่ถือว่า workspace นั้นเป็นลูกค้าที่จ่ายเงิน

Super admin ที่เข้าผ่านเบราว์เซอร์ใช้ `/api/v1/operator/…` ได้ · เจ้าของ workspace ดูการใช้งานที่ `GET /api/v1/workspaces/{id}/plan`

## Billing (Stripe) 🧪 🔑

> ตาม PolyForm Shield 1.0.0 การเก็บเงินจากบุคคลที่สามเพื่อให้บริการตั้งเวลาโพสต์ทำได้เฉพาะเจ้าของโครงการหรือผู้ที่ได้รับอนุญาต

ปิดอยู่จนกว่าจะตั้ง `BILLING_PROVIDER=stripe` · ต้องมี `PLANS_ENABLED=true`, `PLAN_DEFAULT`, `BILLING_FALLBACK_PLAN`, `STRIPE_SECRET_KEY`, `STRIPE_WEBHOOK_SECRET` (ไม่ครบ = ไม่เริ่มทำงาน) · ทดสอบกับ stub เท่านั้น ยังไม่เคยเรียก Stripe จริง

1. สร้าง product/price แบบ recurring ใน Stripe แล้วใส่ `"price_id"` ในไฟล์แพ็กเกจ
2. เพิ่ม webhook `https://<โดเมน>/webhooks/billing` (ต้องให้ reverse proxy ส่งมาที่ api) เลือก event `checkout.session.completed`, `customer.subscription.*`, `invoice.paid`, `invoice.payment_failed`
3. เปิด Customer portal ใน Stripe (เปลี่ยนแพ็กเกจ/ยกเลิก/วิธีชำระเงินทำที่นั่น)
4. **ต้องทำก่อนใช้จริง:** ลองทั้งขั้นตอนหนึ่งรอบใน Stripe test mode (คีย์ `sk_test_…`): ซื้อแพ็กเกจ → ดูว่า webhook มาถึงและแพ็กเกจเปลี่ยน → เปลี่ยน/ยกเลิกใน portal → จำลองการชำระเงินล้มเหลว · ระบบนี้ทดสอบกับ stub เท่านั้น
5. workspace ที่มีอยู่ก่อน: `api plans assign-unassigned <code>` ถ้าไม่ต้องการให้ตกไปใช้ `PLAN_DEFAULT`

หลักการ: ข้อมูลบัตรไม่ผ่านเซิร์ฟเวอร์นี้ · webhook บอกเพียงว่ามีอะไรเปลี่ยน ระบบอ่านรายการ subscription ทั้งหมดของลูกค้าจาก Stripe เอง และอ่านซ้ำทุกลูกค้าวันละครั้ง (แม้ webhook ไม่เคยมาถึง) · เปิดหน้าชำระเงินใหม่จะปิดหน้าเก่าก่อน จึงจ่ายได้หน้าเดียว · `active`/`trialing` ได้แพ็กเกจ, `past_due` ได้ต่ออีก `BILLING_GRACE_DAYS` (14) วันพร้อมแจ้งเตือนครั้งเดียว, อื่น ๆ ใช้ `BILLING_FALLBACK_PLAN` · ราคาที่ไม่ตรงกับแพ็กเกจใด = คงแพ็กเกจเดิมและ log error · ถ้าลูกค้ามี subscription ที่เก็บเงินมากกว่าหนึ่ง ระบบเลือกตัวที่ใช้งานได้ แจ้งผู้จัดการ billing เดือนละครั้งและ log error (ต้องยกเลิกตัวเกินใน Stripe) · workspace ที่ผู้ดูแลกำหนดแพ็กเกจไว้ซื้อแพ็กเกจไม่ได้

ที่มาของ API: [checkout](https://docs.stripe.com/api/checkout/sessions/create) · [customer portal](https://docs.stripe.com/api/customer_portal/sessions/create) · [subscriptions](https://docs.stripe.com/api/subscriptions/list) · [ปิดหน้าชำระเงิน](https://docs.stripe.com/api/checkout/sessions/expire) · [API version](https://docs.stripe.com/api/versioning) · [webhooks](https://docs.stripe.com/webhooks)
