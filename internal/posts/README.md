# internal/posts — Composer, versions, scheduling, calendar, queue, campaigns, templates (FR-CMP, FR-CAL, FR-SCH API)

สถานะ: ✅ มี test (fake engine + engine จริงกับ mock provider) · `posts/compose` = กฎเนื้อหาแบบ pure (hash, render, นับตัวอักษร, capability) · `posts/apitest` = test harness (workspace.Resolve จริง)

กติกาสำคัญ
- ทุกการแก้เนื้อหา (caption, first comment, link/UTM, hashtags, overrides, targets, media, content_kind, expires_at, campaign) สร้าง **post_version ใหม่ที่แก้ไม่ได้** (trigger ในฐานข้อมูล) · `content_hash` = sha256 ของ JSON canonical หลัง normalize (NFC, LF, เรียง targets/media) · แก้เฉพาะ title ไม่สร้าง version
- Optimistic lock: `lock_version` ใน body หรือ `If-Match: "<lock_version>"` (409 `version_conflict`) · response มี `ETag`
- Brand ownership: account/media/campaign ต้องเป็นของแบรนด์โพสต์ (422) และ composite FK เป็นชั้นที่สอง (FK violation → 422)
- แก้โพสต์ APPROVED/SCHEDULED/QUEUED/PAUSED → ยกเลิก targets ของ version เดิมผ่าน engine, supersede approval, ล้าง approved_version_id แล้วส่งอนุมัติใหม่อัตโนมัติ (`approval_reset`, `requires_reschedule`); ผู้แก้ที่มี `posts.publish` ไม่ถูกส่งไปขออนุมัติ โพสต์อยู่เป็น DRAFT
- Schedule/publish-now ต้อง `approved_version_id == current_version_id` (409 `approval_required`) เว้นแต่ผู้เรียกมี `posts.publish` ในแบรนด์นั้น: ระบบปล่อยเวอร์ชันปัจจุบันให้ใน transaction เดียวกัน (`approval.Release`; ยกเว้น AI agent, MCP client และ API key ในแบรนด์ที่ตั้ง `via_api_key = wait`, ADR-023) จาก DRAFT, PENDING_REVIEW, REJECTED, FAILED, CANCELLED, EXPIRED · ต้องส่ง `version_id` ที่เห็นมาด้วย (bulk: `versions`) ถ้าไม่ส่งยังได้ 409 `approval_required` และถ้าไม่ใช่เวอร์ชันปัจจุบันได้ 409 `version_conflict` (details: `lock_version`) และเนื้อหาผ่าน capability check · engine เป็นเจ้าของการเปลี่ยนสถานะ target/post และตอบ 422 `schedule_rule_violation` (details: target_id → codes)
- Preview: caption ต่อ target = platform override → target override → + hashtags ที่ยังไม่มี → + ลิงก์ (สำหรับ X/Threads/Bluesky/Mastodon/LINE/mock) · UTM ใส่ตอนส่ง (`utm_source`=provider, `utm_medium`=social, `utm_campaign`=ค่าที่ระบุหรือของ campaign ตอนที่เขียนเวอร์ชันนั้น (`campaign_utm` แก้แคมเปญทีหลังไม่กระทบเวอร์ชันเดิม), `{provider}` ถูกแทนค่า) · นับตัวอักษรตามกฎแพลตฟอร์ม (X weighted + URL 23, Threads emoji = UTF-8 bytes, Bluesky graphemes, LINE/TikTok UTF-16, Mastodon URL 23) · capability จาก `social.Load()` + `FormatCapability` (เช่น Instagram text-only → error พร้อม reason_th) · จำนวนสื่อ/carousel/วิดีโอ/แฮชแท็กต่อแพลตฟอร์ม

## Routes (ใต้ `/api/v1/workspaces/{workspaceID}`)

| Method | Path | Permission | Request | Response `data` |
|---|---|---|---|---|
| GET | /posts | posts.read | query `brand_id, campaign_id, status=A,B, q, cursor, limit≤200` | `[Post]` + `next_cursor` |
| POST | /posts | posts.draft | `PostContentInput` (brand_id บังคับ) | 201 `{post, version, issues}` |
| POST | /posts/preview | posts.draft | `PostContentInput` (ยังไม่บันทึก) | `PostPreview` |
| GET | /posts/{postID} | posts.read | – | `{post, version (targets + สถานะ + last_attempt, media + signed url), versions, approvals, issues}` |
| PATCH | /posts/{postID} | posts.draft | `PostContentInput` (ไม่ส่ง = ไม่เปลี่ยน; ห้าม brand_id) + `lock_version`/If-Match | `{post, version, issues, new_version, previous_status, approval_reset, requires_reschedule}` · 409 `not_editable` (PROCESSING/PUBLISHED/… ให้ duplicate) |
| DELETE | /posts/{postID} | posts.delete | – | 204 (ยกเลิกงานที่ตั้งเวลา) · 409 `post_processing` |
| POST | /posts/{postID}/duplicate | posts.draft | – | 201 `{post, version, issues}` (source=duplicate) |
| GET | /posts/{postID}/preview | posts.read | query `version_id?` | `PostPreview` |
| GET | /posts/{postID}/versions/{versionID} | posts.read | – | `PostVersion` (targets + media) |
| POST | /posts/{postID}/schedule | posts.schedule | `{mode: at\|queue\|next_slot, at?: RFC3339, local_date?: YYYY-MM-DD, local_time?: HH:MM, timezone?: IANA, version_id?}` | `{post_id, post_status, targets:[{target_id, scheduled_at}]}` |
| POST | /posts/{postID}/publish-now | posts.publish | `{version_id?}` | เหมือน schedule (post_status QUEUED) |
| POST | /posts/{postID}/cancel | posts.schedule | `{reason?}` | `{post_id, post_status, cancelled_targets}` · 409 `nothing_to_cancel` |
| POST | /posts/{postID}/retry-failed | posts.publish | – | `{post_id, retried_targets}` (เฉพาะ FAILED/UNKNOWN) |
| POST | /posts/{postID}/targets/{targetID}/retry | posts.publish | – | `{target_id, status, scheduled_at}` |
| POST | /posts/{postID}/targets/{targetID}/resolve | posts.publish | `{published: bool, external_url (https, บังคับเมื่อ true)}` | `{target_id, status, external_url}` · AI agent → 403 |
| GET | /calendar | posts.read | query `from, to` (RFC3339 หรือ YYYY-MM-DD, ≤100 วัน), `brand_id?`, `timezone?` (Asia/Bangkok) | `[CalendarItem{target_id, post_id, brand_id, campaign_id, social_account_id, account_name, provider, content_format, content_kind, status, title, caption_excerpt, at, scheduled_at, published_at, external_url}]` |
| GET | /queue | posts.read | query `brand_id?, limit≤500` | `{items:[QueueItem], pauses:[QueuePause]}` |
| POST | /queue/pause | queue.control | `{brand_id?, social_account_id?, content_kind?, emergency?, reason, resume_at?}` | 201 `{pause, affected_targets}` · ทั้ง workspace ต้องเข้าถึงทุกแบรนด์ (403 `brand_scope`) · audit `queue.pause`/`queue.emergency_stop` |
| POST | /queue/resume | queue.control | `{pause_id}` | `{pause, affected_targets}` · 409 `already_resumed` |
| GET/POST | /campaigns | posts.read / campaigns.manage | `{brand_id, name, description?, color?, status?, starts_on?, ends_on?, utm_campaign?}` | `Campaign` |
| GET/PATCH/DELETE | /campaigns/{campaignID} | posts.read / campaigns.manage | | |
| GET/POST | /templates | posts.read / campaigns.manage | `{brand_id? (null = ใช้ร่วมทุกแบรนด์), name, body, platform_overrides?, hashtags?}` | `Template` |
| GET/PATCH/DELETE | /templates/{templateID} | posts.read / campaigns.manage | | |
| GET | /link-preview | posts.draft | query `url` | `{url, final_url, title, description, image_url, site_name, status_code}` · 422 `url_blocked` (safehttp) |

`PostContentInput`: `{brand_id, title, content_kind: feed|reel|story|poster|carousel|video|text, caption, first_comment, link_url, utm: {utm_source, utm_medium, utm_campaign, utm_content, utm_term}, hashtags: [], platform_overrides: {<provider>: {caption?, first_comment?}}, targets: [{social_account_id, content_format?, options?, caption?, first_comment?}], media: [{media_asset_id, alt_text?, target_social_account_id?, position?, crop?}], expires_at, campaign_id, change_note, lock_version}`

`PostPreview`: `{content_hash, blocking, issues:[{social_account_id, provider, severity: error|warning, code, capability, reason_th}], targets:[{social_account_id, account_name, provider, content_format, caption, first_comment, link_url, char_count, char_limit, count_method, hashtag_count, media_ids, options, issues}]}` (`options` คือการตั้งค่าที่ส่งจริงรวมค่าเริ่มต้นของแพลตฟอร์ม)

OpenAPI ของทุก route ในแพ็กเกจเหล่านี้: [openapi-fragment.yaml](openapi-fragment.yaml) (63 operations, ตรงกับ chi routes)

## Go API

```go
eng := posts.FromPublishing(engine)               // adapter → publishing.Engine
ap := approval.New(pool, notifier, eng)
ps := posts.New(pool, ap, eng, mediaSvc)          // mediaSvc implements SignedURL (nil ok)
ps.Routes(wsRouter); ap.Routes(wsRouter)          // same router (flat /posts/{postID}/... routes)
```

Tests: `TestPostDraftVersionsAndIsolation`, `TestApprovalReapprovalAfterEdit`, `TestAIAgentCannotApprove`, `TestMultiLevelApprovalDifferentPeople`, `TestAutomaticAndRiskBasedApproval`, `TestCapabilityValidationBlocksSubmit`, `TestQueueCalendarCampaignsTemplatesAndLinkPreview`, `TestWithRealPublishingEngine`; compose: `TestBuildLinkUTM`, `TestHashIsCanonical`, `TestRenderTargetOverridesHashtagsAndLink`, `TestCharacterCounting`, `TestCheckCapabilities`
