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
