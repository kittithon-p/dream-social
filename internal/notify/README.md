# internal/notify — การแจ้งเตือน (FR-NOTI)

สถานะ: ✅ มี test (ผ่าน test ของ posts/socialaccounts)

`Notifier` สร้างแถว `notifications` ใน transaction ของผู้เรียก (ต่อผู้รับ, ไม่ซ้ำ, ไม่ส่งให้ผู้กระทำเอง) และถ้า `EmailCritical` เปิด จะ enqueue อีเมล (outbox `email.send` แบบเข้ารหัส) สำหรับ severity `critical`

| Method | ผู้รับ |
|---|---|
| `ApprovalRequested(ctx, q, ws, brand, post, title, submitter)` | สมาชิกที่มี `posts.approve` และเข้าถึงแบรนด์ได้ (ยกเว้นผู้ส่ง) |
| `ApprovalDecided(ctx, q, ws, brand, post, title, decision, comment, recipients, actor)` | ผู้ส่ง + ผู้สร้างโพสต์ |
| `PublishResult(ctx, q, ws, brand, post, target, status, detail)` | **ตรงกับ `publishing.Notifier`** · PUBLISHED → ผู้สร้าง (info) · PARTIALLY_PUBLISHED/FAILED/UNKNOWN → ผู้สร้าง + สมาชิกที่มี `posts.schedule` (FAILED/UNKNOWN = critical) |
| `TokenExpiring(ctx, q, ws, brand, account, name, provider, expiresAt)` | สมาชิกที่มี `social_accounts.manage` (critical) |
| `AccountDisconnected(...)` | สมาชิกที่มี `social_accounts.manage` (critical) |
| `Send(ctx, q, Message, recipients, exclude...)` | ทั่วไป |

## Routes (ใต้ `/api/v1/workspaces/{workspaceID}`, ของผู้ใช้ที่ login)

| Method | Path | Permission | Request | Response |
|---|---|---|---|---|
| GET | /notifications | workspace.read | query `unread`, `kind`, `brand_id`, `limit`, `before` | `{data: [{id, brand_id, type, severity, title, body, link_path, data, read_at, created_at}], unread_count, next_cursor}` (ทีละหน้า กรองตามแบรนด์ที่เข้าถึงได้) |
| POST | /notifications/read | workspace.read | `{ids?: [uuid]}` (ว่าง = อ่านทั้งหมด) | `{data: {marked}}` |

```go
n := notify.New(pool, keys, cfg.AppURL.String(), true /* e-mail critical */)
n.Routes(wsRouter)
```

## การตั้งค่าและสรุปรายวัน

- `GET/PUT /notification-preferences` (เฉพาะ session): ต่อชนิดการแจ้งเตือน เลือกแสดงในแอปและอีเมล `now` / `digest` / `off` · `decision_needed`, `emergency_stop`, `security` ปิดไม่ได้ (`kinds.go`)
- สรุปรายวัน (`digest.go`): scheduler ตรวจทุก 5 นาที ส่งหลังชั่วโมงที่เลือกตามเวลาท้องถิ่น (ค่าเริ่มต้น 08:00) เฉพาะอีเมลที่ยืนยันแล้วและเข้าสู่ระบบใน 60 วัน ไม่มีอะไรจะบอกก็ไม่ส่ง
- ไม่เกินหนึ่งฉบับต่อวันท้องถิ่น และห่างกันอย่างน้อย 20 ชั่วโมง · คนที่ย้ายเขตเวลาไปทางตะวันตกไกล ๆ อาจไม่ได้สรุปราวสองวัน เพราะวันที่ท้องถิ่นย้อนกลับ
- `POST /api/v1/unsubscribe` (ไม่ต้อง login, จำกัดต่อ IP): token เข้ารหัสด้วย key ของ installation ใช้ปิดสรุปได้อย่างเดียว · ถ้าลบ key เก่าหลัง rotate ลิงก์ในอีเมลที่ส่งไปแล้วจะใช้ไม่ได้
