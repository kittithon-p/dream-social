# TASKS — Development Backlog

อัปเดตไฟล์นี้ทุกครั้งที่งานสำคัญเสร็จ (กฎข้อ 20) · สถานะ: ✅ เสร็จ (มี test) · 🟡 กำลังทำ · ⏳ รอทำ · 🔑 รอ Credential/อนุมัติ · 🧪 Mock
Requirement อ้างอิง FR ใน [docs/FUNCTIONAL_REQUIREMENTS.md](docs/FUNCTIONAL_REQUIREMENTS.md) · ทุกงานต้องผ่าน `make lint test web-check` ก่อนปิด

## Phase 0 — Discovery & Planning

| ID | งาน | สถานะ | หลักฐาน |
|---|---|---|---|
| P0-01 | สำรวจ Workspace / repo เดิม / toolchain | ✅ | ไม่มี repo เดิม; ใช้แนวทางจาก `sunnybooks-api` |
| P0-02 | ตรวจ Official API: Meta (FB/IG/Threads) | ✅ | [docs/research/meta-apis.md](docs/research/meta-apis.md) |
| P0-03 | ตรวจ Official API: X, TikTok, YouTube, LinkedIn, Pinterest | ✅ | [docs/research/x-tiktok-youtube-linkedin-pinterest.md](docs/research/x-tiktok-youtube-linkedin-pinterest.md) |
| P0-04 | ตรวจ Official API: LINE OA, GBP, Bluesky, Mastodon | ✅ | [docs/research/line-gbp-bluesky-mastodon.md](docs/research/line-gbp-bluesky-mastodon.md) |
| P0-05 | ตรวจ MCP spec + ChatGPT/Claude connector | ✅ | [docs/research/mcp.md](docs/research/mcp.md) |
| P0-06 | Capability matrix + ต้นทุน | ✅ | [SOCIAL_API_MATRIX](docs/SOCIAL_API_MATRIX.md), [COST_ESTIMATION](docs/COST_ESTIMATION.md) |
| P0-07 | PRD, BRD, FR, NFR, Overview, User flows | ✅ | `docs/PRD.md` ฯลฯ |
| P0-08 | Architecture + ER + MCP spec + Security + Test plan | ✅ | `docs/ARCHITECTURE.md` ฯลฯ |
| P0-09 | API contract (OpenAPI 3.1) | ✅ | `api/openapi.yaml` + `TestOpenAPICoversEveryRoute` |

## Phase 1 — Foundation

| ID | งาน | สถานะ | หลักฐาน (test) |
|---|---|---|---|
| P1-01 | Repo, Makefile, Docker image, Compose, Caddy, CI, Dependabot | ✅ | `docker build` ผ่าน, `docker compose config` ผ่าน |
| P1-02 | Config + validation (production guard) | ✅ | `internal/config` tests |
| P1-03 | PostgreSQL 18 + Goose migrations (reversible) + sqlc | ✅ | `TestMigrationsRoundTrip` |
| P1-04 | Redis + rate limiter | ✅ | `TestRedisLimiter`, `TestLoginRateLimit` |
| P1-05 | Email/password login, logout, sessions (hashed tokens) | ✅ | `TestLoginSessionLogout` |
| P1-06 | CSRF (HMAC token) + Origin check | ✅ | `TestCSRFAndOriginProtection` |
| P1-07 | 2FA TOTP + recovery codes + replay guard | ✅ | `TestTwoFactorFlow`, RFC 6238 vectors |
| P1-08 | Password reset (single-use, revoke sessions) | ✅ | `TestPasswordResetFlow` |
| P1-09 | Device/session management | ✅ | `TestSessionsDeviceManagement` |
| P1-10 | Google OAuth (OIDC + PKCE + nonce) | 🔑 | โค้ดพร้อม; ต้องมี `GOOGLE_CLIENT_ID/SECRET` เพื่อทดสอบจริง |
| P1-11 | Workspaces + brands + websites (ไม่ต้องแก้โค้ดเพื่อเพิ่มแบรนด์) | ✅ | `TestBrandCRUDAndValidation`, bootstrap smoke |
| P1-12 | Tenant isolation + brand isolation | ✅ | `TestTenantIsolation`, `TestRBACAndBrandScopedMembers` |
| P1-13 | RBAC 9 system roles + custom roles + anti-escalation | ✅ | `TestPrivilegeEscalationBlocked`, `TestCatalogMatchesDatabase` |
| P1-14 | Team invitations (อีเมลภาษาไทย) | ✅ | `TestRBACAndBrandScopedMembers`, smoke → Mailpit |
| P1-15 | API keys + AI-agent restrictions | ✅ | `TestAPIKeysAndAIAgentLimits`, `TestAIAgentCannotApproveOrPublish` |
| P1-16 | Audit logs | ✅ | `TestBrandCRUDAndValidation`, `TestLoginRateLimit` |
| P1-17 | Idempotency-Key middleware | ✅ | `TestIdempotencyKey`, `TestIdempotencyConcurrent` |
| P1-18 | Transactional outbox + worker + scheduler (advisory lock) | ✅ | `internal/outbox` 5 tests, `TestAdvisoryLockGivesMutualExclusion` |
| P1-19 | Health, readiness, Prometheus metrics, structured logs + redaction | ✅ | `TestHealthAndOpenAPI`, `TestRedactsSensitiveAttributes` |
| P1-20 | Dashboard layout + auth pages + Brands/Team/API keys/Activity/Settings | ✅ | `apps/web` lint/typecheck/test/build (ดู PROGRESS) |

### Follow-ups จาก Architecture review (doc-arch, 2026-12-21)

| ID | งาน | สถานะ |
|---|---|---|
| P1-F1 | สมาชิกที่จำกัดแบรนด์ลบ/แก้สมาชิกไม่ได้ (brand_scope) | ✅ `TestBrandScopedMemberCannotManageTeam` |
| P1-F2 | Caddy เชื่อ Cloudflare ranges เพื่อให้ IP ผู้ใช้จริงไปถึง rate limit/audit | ✅ `caddy validate` ผ่าน · ⏳ ยืนยันหลัง deploy จริง |
| P1-F3 | `go test`/lint ไม่เดินเข้า `apps/web/node_modules` | ✅ Makefile/CI ใช้ `GO_PKGS` |
| P1-F4 | เพิ่ม `mcp_oauth` ใน CHECK ของ `audit_logs.actor_type` | ⏳ migration ใน Phase 4 (P4-01) |
| P1-F5 | ลด coupling: `internal/workspace` ใช้ helper ของ `internal/auth` (`ValidTimezone`, `NormalizeEmail`, `InvitationTTL`) → ย้ายไป `internal/platform/validate` | ⏳ Phase 2 ต้นทาง |
| P1-F6 | ตกลงชื่อ provider key ให้ตรงกัน (`facebook` ใน capability matrix vs `facebook_page` ใน schema ที่วางแผน) | ⏳ P2-01 |
| P1-F7 | Test ที่ยังขาด: session idle/absolute expiry, security notification emails, bootstrap command, profile/workspace PATCH | ✅ `TestSessionIdleAndAbsoluteExpiry`, `TestSecurityNotificationEmails`, `TestBootstrapCreatesOwnerAndDefaultBrandsOnce`, `TestProfileAndWorkspaceSettings` |

## Phase 2 — Core Publishing (MVP core, ใช้ Mock provider) ✅ (เหลือ P2-06)

| ID | งาน | สถานะ | หลักฐาน |
|---|---|---|---|
| P2-01 | Migration: social/media/posts/scheduling/publishing/approval/notifications | ✅ | `00003_social_media_posts.sql`, `00004_scheduling_publishing_approval.sql`; `TestMigrationsRoundTrip` |
| P2-02 | `internal/social`: Provider interface + registry + capabilities.yaml | ✅ | `TestRegistryRejectsMockWhenNotAllowed`, `TestClassifyHTTP`, `TestAsErrorDefaultsToUnknown`, capability tests |
| P2-03 | Mock provider 🧪 (ok/fail/retry/ratelimit/auth/timeout/lost/comment-fail) | ✅ 🧪 | `internal/social/mock`; ใช้ใน scenario tests ทั้งหมด |
| P2-04 | Posts API: draft, versions (immutable), duplicate, overrides, UTM, preview, capability validation | ✅ | `TestPostDraftVersionsAndIsolation`, `TestCapabilityValidationBlocksSubmit`, compose tests |
| P2-05 | Media library: presigned upload S3/R2/local, magic-byte, size limit, thumbnail + variants, sha256 dedupe, folders/tags | ✅ (S3 ทดสอบกับ SigV4 fake; MinIO image ดึงไม่ได้ในเครื่องนี้) | `TestMediaUploadProcessDuplicateAndQuarantine`, `TestMediaSignedURLExpiry`, `TestMediaTenantAndBrandIsolation` |
| P2-06 | FFmpeg transcode + ffprobe | ⏳ (ffprobe probe ใช้ได้ถ้ามี binary; transcode ยังไม่ทำ) | `TestMediaVideoWithoutFFprobe` |
| P2-07 | Approval workflow: multi-level, ผูก version, AI ห้ามอนุมัติ, automatic/risk-based, `require_different_approver` | ✅ | `TestApprovalReapprovalAfterEdit`, `TestAIAgentCannotApprove`, `TestMultiLevelApprovalDifferentPeople`, `TestAutomaticAndRiskBasedApproval` |
| P2-08 | Scheduling engine: rules (120 นาที, Reels 45 นาที, daily limit, blackout, holiday, duplicate, expiry), slots, next available slot | ✅ | `TestEvaluateRules` (26 cases), `TestResolveLocal` (DST), `TestConcurrentReservationGetsDistinctSlots` |
| P2-09 | Queue control: pause/resume ราย brand/account/ประเภท, emergency stop | ✅ | `TestQueuePauseAndResume`, `TestMatchPause` |
| P2-10 | Publishing engine: jobs/attempts/logs, lease + fencing ต่อบัญชี, retry+full jitter, DLQ, UNKNOWN + reconcile, partial success, manual retry, brand re-check, real-publishing guard | ✅ 🧪 | `TestScenario01`…`15`, `TestRealPublishingDisabledGuard`, `TestDeadLetterAfterMaxAttempts`; E2E กับ process จริง 2026-12-22 (ok/retry/fail/timeout→reconcile) |
| P2-11 | Web: Composer, Calendar, Queue, Drafts, Approvals, Published, Failed, Media, Campaigns, Social Accounts, Dashboard, Notifications | ✅ | 146 vitest; `scripts/smoke/web-e2e.js` ผ่าน (สร้าง → อนุมัติ → ตั้งเวลา → ยกเลิก); ดูหน้าจอที่ 1366 และ 390 px |
| P2-12 | Notifications in-app + email (critical) | ✅ | reviewers notified on submit (other-brand reviewer ไม่ได้รับ), `post_published` notification ใน E2E |

## Phase 3 — Real Social Integration ⏳ (โค้ด ✅ 🧪, ใช้จริง 🔑)

ทุก adapter ทดสอบกับ stub server เท่านั้น **ยังไม่เคยเรียกแพลตฟอร์มจริง** และการโพสต์จริงปิดอยู่ (`ALLOW_REAL_PUBLISHING=false`)

| ID | งาน | สถานะ | ต้องมีจากเจ้าของ / สิ่งที่ยังขาด |
|---|---|---|---|
| P3-01 | Facebook Pages (text/image/video/reels/story, first comment, delete) | ✅ 🧪 | 🔑 Meta App + Business Verification + App Review; ยังไม่มี insights |
| P3-02 | Instagram (container → publish, carousel, reels, stories, publishing limit) | ✅ 🧪 | 🔑 เหมือน P3-01 + IG Business account |
| P3-03 | Threads | ✅ 🧪 | 🔑 Meta App (Threads use case) |
| P3-04 | X (OAuth 2.0 PKCE, chunked media upload) | ✅ 🧪 | 🔑 X API credits; ยังไม่บันทึกค่าใช้จ่ายต่อโพสต์ |
| P3-05 | TikTok (Direct Post) | ✅ 🧪 | 🔑 App review + audit; ก่อนผ่าน audit โพสต์ได้แบบส่วนตัวเท่านั้น; ไม่มีโหมด draft (inbox) |
| P3-06 | YouTube / Shorts (resumable upload, publishAt) | ✅ 🧪 | 🔑 Google Cloud project + OAuth verification |
| P3-07 | LINE OA (broadcast + X-Line-Retry-Key) | ✅ 🧪 | 🔑 Channel id/secret + แพ็กเกจ; วิดีโอต้องมีภาพตัวอย่าง (ต้องมี ffmpeg หรือใส่ลิงก์เอง) |
| P3-08 | LinkedIn (เฉพาะเพจบริษัท), Pinterest, Google Business (ข้อความ/รูปเดียว), Bluesky, Mastodon | ✅ 🧪 | 🔑 ตาม SOCIAL_API_MATRIX; Bluesky และ Mastodon ไม่ต้องรอตรวจแอป |
| P3-09 | ต่ออายุ token ก่อนโพสต์ ✅ · แจ้งเตือนล่วงหน้าเมื่อ token ใกล้หมดอายุ ⏳ | ⏳ | |
| P3-10 | เชื่อมบัญชี: OAuth, LINE, Bluesky, Mastodon, เลือกบอร์ด Pinterest | ✅ 🧪 | หน้าเว็บทดสอบกับคำตอบจำลอง |
| P3-11 | ห้ามส่งซ้ำเมื่อไม่รู้ผล: ตรวจซ้ำ 15 นาที, ส่งใหม่เมื่อมีคนสั่งเท่านั้น | ⏳ | "ส่งซ้ำทั้งหมด" ยังส่งโพสต์ที่ไม่รู้ผลซ้ำได้บนบางแพลตฟอร์ม เช่น Facebook — กำลังแก้ที่ engine **ห้ามเปิดโพสต์จริงก่อนข้อนี้เสร็จ** |

## Phase 4 — MCP & CMS ⏳

| ID | งาน | สถานะ | หลักฐาน / สิ่งที่ยังขาด |
|---|---|---|---|
| P4-01 | OAuth 2.1 Authorization Server (PKCE S256, CIMD + DCR, consent, refresh rotation, ถอนสิทธิ์) | ✅ | `internal/oauthserver`, ADR-021; ทดสอบหน้ายินยอมกับ API จริงในเครื่อง |
| P4-02 | MCP server + 44 tools | ⏳ | ผ่านรีวิวแล้ว รอ P3-11 ก่อน commit; 13 tools รอ Phase 5–6; ยังไม่ได้ลองกับ ChatGPT/Claude จริง |
| P4-03 | Ghost webhook + ระงับโพสต์เมื่อบทความเปลี่ยน | ⏳ กำลังทำ | |
| P4-04 | WordPress, RSS, Manual URL import | ⏳ กำลังทำ | Google Sheets ยังไม่เริ่ม |

## Phase 5 — AI & Automation ⏳

| ID | งาน |
|---|---|
| P5-01 | AI provider interface (OpenAI, Claude, Gemini, OpenAI-compatible, local) + ai_usage + budget enforcement |
| P5-02 | Caption/hashtag/CTA/first comment/reel script/repurpose + brand voice + fact guardrails (ห้ามแต่งวันที่/จำนวนรับ/ค่าใช้จ่าย) |
| P5-03 | Automation engine (trigger/condition/action, runs history, loop & duplicate guard) |
| P5-04 | TCAS deadline automation (7 จุดเตือน, ไม่เดาเวลาปิด, deadline change/cancel handling) |

## Phase 6 — Analytics ⏳

| ID | งาน |
|---|---|
| P6-01 | Analytics collectors ต่อแพลตฟอร์ม → analytics_snapshots (N/A เมื่อ API ไม่ให้) |
| P6-02 | Dashboard + best time + comparisons + export CSV/Excel/PDF + API usage/cost |

## Phase 7 — Production ⏳ · Phase 8 — SaaS ⏳

ดู [docs/ROADMAP.md](docs/ROADMAP.md)
