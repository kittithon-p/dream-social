# internal/approval — Approval workflow (FR-APR, master prompt §6.9)

สถานะ: ✅ มี test (ใน `internal/posts`: `TestApprovalReapprovalAfterEdit`, `TestAIAgentCannotApprove`, `TestMultiLevelApprovalDifferentPeople`, `TestAutomaticAndRiskBasedApproval`, `TestAPublisherNeedsNoApproval`, `TestWithoutThePublishPermissionTheApprovalStays`, `TestAIAndKeysWithoutAPersonLooking`)

กติกา
- **ผู้ที่มี `posts.publish` และเข้าถึงแบรนด์นั้นได้ไม่ต้องขออนุมัติ** (`MayPublishDirectly`, [ADR-022](../../docs/ARCHITECTURE.md)): การตั้งเวลาหรือเผยแพร่ที่ระบุ `version_id` ปล่อยเวอร์ชันนั้นเอง (`Release`, history `released`, audit `without_approval: true`) คำขอที่ค้างอยู่ปิดไปและผู้ส่งได้รับแจ้ง · นโยบายด้านล่างใช้กับคนอื่นทั้งหมด · AI agent และ MCP client ไม่ได้สิทธิ์นี้แม้มี scope เผยแพร่ · API key ใช้ได้เฉพาะโพสต์ที่ AI ไม่ได้เขียน แก้ หรือส่ง
- Approval ผูกกับ **version + content_hash** (`approval_requests.post_version_id`, `content_hash`); อนุมัติครบ → `posts.approved_version_id = version` และ targets → APPROVED
- เวอร์ชันใหม่ → `Supersede` คำขอที่ค้าง (history `superseded`) + ล้าง approval; ถ้าเคย APPROVED/SCHEDULED/QUEUED/PAUSED ระบบยกเลิกงานที่ตั้งเวลาไว้ผ่าน engine แล้วส่งอนุมัติใหม่อัตโนมัติ (ถ้าเนื้อหาผ่านการตรวจ) เว้นแต่ผู้แก้มี `posts.publish`: โพสต์อยู่เป็น DRAFT ให้กดตั้งเวลาหรือเผยแพร่เอง (นโยบายที่อนุมัติเองได้ยังอนุมัติให้)
- นโยบายแบรนด์ (`workspace.ApprovalPolicy`): `manual` (levels 1–5), `automatic` (อนุมัติทันที history `auto_approved`), `risk_based` (high risk ต้องคนอนุมัติ: expires_at ภายใน 48 ชม., reel/short, ลิงก์ไปโดเมนที่ไม่ใช่ website ของแบรนด์; ลิงก์โดเมนตัวเอง = normal, ไม่มีลิงก์ = low) · snapshot นโยบายเก็บใน `policy_snapshot`
- Multi-level: แต่ละระดับต้องเป็นคนละคน (409 `already_approved`) · `require_different_approver` (ค่าเริ่มต้น false สำหรับเจ้าของคนเดียว) ห้ามผู้ส่งอนุมัติเอง (403 `self_approval_forbidden`; เทียบ "คน" รวม API key ที่คนนั้นสร้าง)
- AI agent (`Principal.IsAIAgent`) อนุมัติ/ปฏิเสธ/ถอนไม่ได้ (403 `ai_agent_cannot_approve`) เว้นแต่ `allow_ai_self_approval` · การส่งของ AI ไม่ถูก auto-approve โดยค่าเริ่มต้น รวมถึงเมื่อ API key ธรรมดาส่งข้อความที่ AI เขียน และโพสต์ซ้ำที่ AI เขียนหรือตั้งไว้
- ผู้ตรวจส่ง `version_id` และ `content_hash` ที่เห็นได้ → ถ้าไม่ตรงเวอร์ชันที่รออยู่ 409 `content_changed` (สองเวอร์ชันอาจมีเนื้อหาเท่ากันแต่ค่า `campaign_utm` ในลิงก์ต่างกัน จึงควรส่ง `version_id` เสมอ); ถอนการอนุมัติเทียบกับเวอร์ชันที่อนุมัติแล้ว และความเห็นเทียบกับคำขอล่าสุด

## Routes (ใต้ `/api/v1/workspaces/{workspaceID}`; flat routes ใช้ router เดียวกับ posts)

| Method | Path | Permission | Request | Response `data` |
|---|---|---|---|---|
| GET | /approvals | posts.read | – | `[ApprovalRequest + title, content_kind, caption, version_no]` (pending, กรองแบรนด์) |
| GET | /posts/{postID}/approvals | posts.read | – | `{requests: [ApprovalRequest], history: [ApprovalHistoryEntry]}` |
| POST | /posts/{postID}/submit | posts.draft | `{comment?}` | `{request, auto_approved, post_status, risk_reasons, issues}` · 422 `content_invalid` (details: `<account_id>.<code>` → reason_th) · 409 `already_pending`/`invalid_status` |
| POST | /posts/{postID}/approve | posts.approve | `{comment?, version_id?, content_hash?}` | `{request, post_status, level}` |
| POST | /posts/{postID}/reject | posts.approve | `{comment (บังคับ), version_id?, content_hash?}` | post → REJECTED |
| POST | /posts/{postID}/request-changes | posts.approve | `{comment (บังคับ)}` | post → DRAFT |
| POST | /posts/{postID}/revoke | posts.approve | `{comment (บังคับ), version_id?, content_hash?}` | ยกเลิก targets ที่ตั้งเวลา, post → DRAFT |
| POST | /posts/{postID}/comments | posts.read + (posts.draft หรือ posts.approve) | `{comment (บังคับ), version_id?, content_hash?}` | 201 `ApprovalHistoryEntry` |

`ApprovalRequest`: `{id, post_id, brand_id, post_version_id, content_hash, status, risk_level, levels_required, levels_approved, policy_snapshot, submitted_by_type, submitted_at, decided_at}` · `ApprovalHistoryEntry`: `{id, approval_request_id, level, action, comment, actor_type, actor_user_id, actor_api_key_id, actor_name, via, content_hash, created_at}`

```go
ap := approval.New(pool, notifier, posts.FromPublishing(engine)) // Canceller = engine.CancelTargets
ap.Routes(wsRouter)
```
