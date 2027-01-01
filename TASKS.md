# TASKS — Development Backlog

อัปเดตไฟล์นี้ทุกครั้งที่งานสำคัญเสร็จ (กฎข้อ 20) · สถานะ: ✅ เสร็จ (มี test) · 🟡 กำลังทำ · ⏳ รอทำ · 🔑 รอ Credential/อนุมัติ · 🧪 Mock
Requirement อ้างอิง FR ใน [docs/FUNCTIONAL_REQUIREMENTS.md](docs/FUNCTIONAL_REQUIREMENTS.md) · ทุกงานต้องผ่าน `make lint test web-check` ก่อนปิด

## Phase 0 — Discovery & Planning

| ID | งาน | สถานะ | หลักฐาน |
|---|---|---|---|
| P0-01 | สำรวจ Workspace / repo เดิม / toolchain | ✅ | ไม่มี repo เดิม; ใช้แนวทางจากโปรเจกต์ก่อนหน้าของเจ้าของ |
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
| P2-06 | FFmpeg transcode + ffprobe (ส่วนเสริม `VIDEO_TRANSCODING`, container แยก) | ✅ | HEVC .mov → H.264 MP4 ผ่าน container จริงแบบ read-only; ยังไม่เคยทดสอบกรณี container ถูกฆ่าเพราะหน่วยความจำเต็มจริง |
| P2-07 | Approval workflow: multi-level, ผูก version, AI ห้ามอนุมัติ, automatic/risk-based, `require_different_approver` | ✅ | `TestApprovalReapprovalAfterEdit`, `TestAIAgentCannotApprove`, `TestMultiLevelApprovalDifferentPeople`, `TestAutomaticAndRiskBasedApproval`; แบรนด์เลือกเรื่องโพสต์ที่ส่งด้วย API key (2027-01-01, ADR-023): `TestAITextThroughAnOrdinaryKeyGoesOutAtOnce`, `TestWhatAKeySendsWaitsForAPerson`, `TestARuleOfAnOrdinaryKeyWaitsForAPerson` |
| P2-08 | Scheduling engine: rules (120 นาที, Reels 45 นาที, daily limit, blackout, holiday, duplicate, expiry), slots, next available slot | ✅ | `TestEvaluateRules` (26 cases), `TestResolveLocal` (DST), `TestConcurrentReservationGetsDistinctSlots` |
| P2-09 | Queue control: pause/resume ราย brand/account/ประเภท, emergency stop | ✅ | `TestQueuePauseAndResume`, `TestMatchPause` |
| P2-10 | Publishing engine: jobs/attempts/logs, lease + fencing ต่อบัญชี, retry+full jitter, DLQ, UNKNOWN + reconcile, partial success, manual retry, brand re-check, real-publishing guard | ✅ 🧪 | `TestScenario01`…`15`, `TestRealPublishingDisabledGuard`, `TestDeadLetterAfterMaxAttempts`; E2E กับ process จริง 2026-12-22 (ok/retry/fail/timeout→reconcile) |
| P2-11 | Web: Composer, Calendar, Queue, Drafts, Approvals, Published, Failed, Media, Campaigns, Social Accounts, Dashboard, Notifications | ✅ | 146 vitest; `scripts/smoke/web-e2e.js` ผ่าน (สร้าง → อนุมัติ → ตั้งเวลา → ยกเลิก); ดูหน้าจอที่ 1366 และ 390 px |
| P2-12 | Notifications in-app + email (critical) | ✅ | reviewers notified on submit (other-brand reviewer ไม่ได้รับ), `post_published` notification ใน E2E |

## Phase 3 — Real Social Integration ⏳ (โค้ด ✅ 🧪, ใช้จริง 🔑)

ทุก adapter ทดสอบกับ stub server เท่านั้น **ยังไม่เคยเรียกแพลตฟอร์มจริง** และการโพสต์จริงปิดอยู่ (`ALLOW_REAL_PUBLISHING=false`)

| ID | งาน | สถานะ | ต้องมีจากเจ้าของ / สิ่งที่ยังขาด |
|---|---|---|---|
| P3-01 | Facebook Pages (text/image/video/reels/story, first comment, delete) | ✅ 🧪 | 🔑 Meta App + Business Verification + App Review |
| P3-02 | Instagram (container → publish, carousel, reels, stories, publishing limit) | ✅ 🧪 | 🔑 เหมือน P3-01 + IG Business account |
| P3-03 | Threads | ✅ 🧪 | 🔑 Meta App (Threads use case) |
| P3-04 | X (OAuth 2.0 PKCE, chunked media upload, บันทึกค่าใช้จ่ายต่อ API call) | ✅ 🧪 | 🔑 X API credits |
| P3-05 | TikTok (Direct Post) | ✅ 🧪 | 🔑 App review + audit; ก่อนผ่าน audit โพสต์ได้แบบส่วนตัวเท่านั้น; ไม่มีโหมด draft (inbox) |
| P3-06 | YouTube / Shorts (resumable upload, publishAt) | ✅ 🧪 | 🔑 Google Cloud project + OAuth verification |
| P3-07 | LINE OA (broadcast + X-Line-Retry-Key) | ✅ 🧪 | 🔑 Channel id/secret + แพ็กเกจ; วิดีโอต้องมีภาพตัวอย่าง (ต้องมี ffmpeg หรือใส่ลิงก์เอง) |
| P3-08 | LinkedIn (เฉพาะเพจบริษัท), Pinterest, Google Business (ข้อความ/รูปเดียว), Bluesky, Mastodon | ✅ 🧪 | 🔑 ตาม SOCIAL_API_MATRIX; Bluesky และ Mastodon ไม่ต้องรอตรวจแอป |
| P3-09 | ต่ออายุ token อัตโนมัติทุกชั่วโมง, เตือนล่วงหน้า 7 วันและ 1 วันเมื่อต่ออายุเองไม่ได้ | ✅ 🧪 | `TestBackgroundRefreshAndSingleRefresher`, `TestExpiryWarningsOncePerDateAndLeadTime` |
| P3-10 | เชื่อมบัญชี: OAuth, LINE, Bluesky, Mastodon, เลือกบอร์ด Pinterest | ✅ 🧪 | หน้าเว็บทดสอบกับคำตอบจำลอง |
| P3-11 | ห้ามส่งซ้ำเมื่อไม่รู้ผล: ตรวจซ้ำก่อน และส่งใหม่เมื่อคนที่เข้าสู่ระบบสั่งเท่านั้น | ✅ 🧪 | `TestHumanRetryRepeatsALostRequestExactlyOnce`, `TestStaleWorkerCannotSaveSoNeverSends`; กฎอยู่ใน engine จึงมีผลทุกแพลตฟอร์ม |

## Phase 4 — MCP & CMS (โค้ด ✅ 🧪, ยังไม่ได้ลองกับของจริง)

| ID | งาน | สถานะ | หลักฐาน / สิ่งที่ยังขาด |
|---|---|---|---|
| P4-01 | OAuth 2.1 Authorization Server (PKCE S256, CIMD + DCR, consent, refresh rotation, ถอนสิทธิ์) | ✅ | `internal/oauthserver`, ADR-021; ทดสอบหน้ายินยอมกับ API จริงในเครื่อง |
| P4-02 | MCP server + 45 tools | ✅ | ใช้ได้ครบ 45; `scripts/smoke/mcp.mjs` ผ่าน 20 ขั้นตอน; **ยังไม่ได้ลองกับ ChatGPT/Claude จริง** |
| P4-03 | Ghost webhook + ยกเลิกและส่งตรวจใหม่เมื่อบทความเปลี่ยน | ✅ 🧪 | `TestWebhookIntakeAndReplay`, `TestArticleChangeSendsPostsBackToReview`; ทดสอบกับ stub |
| P4-04 | WordPress, RSS, Manual URL import, webhook ทั่วไป, Google Sheets | ✅ 🧪 | `TestRSSPollAndURLImport`; Google Sheets ทดสอบกับ stub เท่านั้น |

## Phase 5 — AI & Automation (โค้ด ✅ 🧪, 🔑 ต้องมี API key ของผู้ให้บริการ AI)

| ID | งาน | สถานะ | หลักฐาน / สิ่งที่ยังขาด |
|---|---|---|---|
| P5-01 | AI providers (OpenAI, Anthropic, Gemini, OpenAI-compatible, local) + usage + งบต่อแบรนด์เป็น USD | ✅ 🧪 | `TestProvidersAndCost`, `TestBudgetAndUnknownPrice`; ไม่เคยเรียกผู้ให้บริการจริง |
| P5-02 | เขียนแคปชัน แฮชแท็ก CTA สคริปต์ + brand voice + ตรวจข้อเท็จจริง | ✅ 🧪 | `TestCheckFacts`; การสร้างรูปภาพยังไม่ทำ |
| P5-03 | Automation engine (10 triggers, conditions, 8 actions, ประวัติ, dry run, กันลูปและซ้ำ) | ✅ 🧪 | `internal/automation`; generate_media และ Google Sheets ยังไม่ทำ |
| P5-04 | เตือนกำหนดการ TCAS (ส่วนเสริม ปิดไว้: `ENABLE_TCAS`) | ✅ 🧪 | `TestPlanOffsets`, `TestPlanUnknownAndEarlyClosingTime` (ไม่เดาเวลาปิด) |
| P5-05 | หน้าเว็บ AI + ตัวช่วยเขียน | ✅ | ผลตรวจข้อเท็จจริงบนหน้าจอดูกับคำตอบจำลอง |
| P5-06 | หน้าเว็บ Automation | ✅ | กฎ `post_published` ทำงานจริงกับบัญชีจำลอง; ปุ่มลองใหม่ดูกับคำตอบจำลอง |

## Phase 6 — Analytics (โค้ด ✅ 🧪)

| ID | งาน | สถานะ | หลักฐาน / สิ่งที่ยังขาด |
|---|---|---|---|
| P6-01 | Collectors 11 แพลตฟอร์ม (N/A เมื่อ API ไม่ให้; ปิดไว้: `ANALYTICS_COLLECT_ENABLED`) | ✅ 🧪 | Google Business ยังไม่เก็บ; ไม่เคยเรียกแพลตฟอร์มจริง |
| P6-02 | ภาพรวม, โพสต์ยอดนิยม, เวลาที่ดี, เปรียบเทียบ, export CSV/XLSX/PDF, ค่า API | ✅ 🧪 | ยังไม่เคยเห็นกับตัวเลขจริง; PDF ภาษาอาหรับยังทำไม่ได้ (ใช้ Excel แทน) |
| P6-03 | ลบสถิติตามเงื่อนไขของแพลตฟอร์ม | ✅ 🧪 | `internal/analytics/README.md`; ยังไม่ได้อ่านเงื่อนไขของ Bluesky, Mastodon และ LINE User Data Policy |

## หลายภาษา

| ID | งาน | สถานะ | หลักฐาน / สิ่งที่ยังขาด |
|---|---|---|---|
| I18N-01 | ระบบภาษา 14 ภาษา, ขวาไปซ้าย, พหูพจน์, ตัวเลือกภาษา | ✅ | `npm run i18n:check`, [docs/TRANSLATING.md](docs/TRANSLATING.md) |
| I18N-02 | ข้อความจากเซิร์ฟเวอร์เป็น code แปลได้ | ✅ | `internal/locales/thai_test.go` กันข้อความไทยใหม่ใน Go; แถวเก่าในฐานข้อมูลยังแสดงข้อความเดิม |
| I18N-03 | คำแปล zh-Hans, es, pt-BR, fr, de, ja, ko, id, vi, ar, hi, ru | ✅ แปลโดย AI | ยังไม่มีเจ้าของภาษาตรวจ (`status: machine` ใน `registry.json`) |

## ก่อน release (feature freeze 2026-12-23: หลังรายการนี้ทำเฉพาะการแก้บั๊ก)

| ID | งาน | สถานะ | หลักฐาน / สิ่งที่ยังขาด |
|---|---|---|---|
| R-01 | ลบพิกัดและข้อมูลส่วนบุคคลออกจากรูปและวิดีโอก่อนออกจากเซิร์ฟเวอร์ (FR-MED-016) | ✅ | `TestUploadedPhotoLosesItsLocation`, `TestCleanMP4DropsDataTracks` |
| R-02 | เตือนหยุดฉุกเฉิน คิวค้างนาน งบ AI 80% (FR-NOTI-005) และกฎเตือนดิสก์ใกล้เต็มใน monitoring stack | ✅ | `TestQueueAlerts`, `TestBudgetWarningAt80Percent` |
| R-03 | ตารางเวลาโพสต์ วันงด วันหยุด กฎรายบัญชี (FR-SCH-001/006/007/016) | ✅ | `TestSlotsDriveTheNextFreeTime`; ช่วงงดที่ตั้งทีหลังไม่หยุดโพสต์ที่วางแผนไว้ก่อน (2027-01-01): `TestAPeriodSetAfterSchedulingDoesNotStopThePost` |
| R-04 | เทมเพลต ชุดแฮชแท็ก ตรวจสุขภาพบัญชีรายวัน หน้าแพ็กเกจและหน้าตั้งค่าเซิร์ฟเวอร์ | ✅ 🧪 | `TestAccountHealthCheck` (กับแพลตฟอร์มจำลอง) |
| R-05 | แนบรูปบทความเข้าร่าง (เลือกเปิดต่อกฎ; FR-CMS-014) | ✅ | `TestArticlePictureIsAttachedToTheDraft` |
| R-06 | โพสต์ที่สายเกิน 24 ชั่วโมงรอคนตัดสิน | ✅ | `TestAPostMoreThanADayLateWaitsForAPerson` |
| R-07 | ตั้งเวลา/ยกเลิกหลายโพสต์ ยกเลิกทุกโพสต์ของบทความ เลือกวิธีจัดการโพสต์ค้างตอนเดินคิวต่อ ลบโพสต์ที่เผยแพร่แล้ว | ✅ เว็บ/API/MCP | `TestBulkScheduleAndCancelArticle`, `TestResumeChoices`, `TestDeletePublishedPost` · หน้าจอเว็บอยู่บน main แล้ว |
| R-08 | ทนต่อฐานข้อมูล/Redis ล่มและดิสก์เต็ม | ✅ | อยู่บน main แล้ว |
| R-09 | โพสต์ซ้ำตามรอบและหลายวันเวลา (FR-CMP-033/034, SCH-009) | ✅ | `TestWeeklySeriesIsCreatedAheadAndNeverTwice`, `TestSeriesWaitsForApprovalAndKeepsOthersWhenOneTimeIsRefused` |

## หลัง release

- 🧪 Instagram through Buffer (`buffer_ig`, ADR-024, migration 00052): โค้ดและ test ครบกับ fake server (ตามที่เจ้าของตัดสิน: ไม่มี first comment; โปรไฟล์ส่วนตัวแสดงแต่เลือกไม่ได้) · 🔑 ⏳ ยังไม่ได้ลองกับ API key และบัญชี Buffer จริง (ต้องเป็นเจ้าของที่ลอง: สิทธิ์ของ key, ลำดับการตรวจของ Buffer, `shareNow` ตอนคิวถูกพัก) · **ควรพิสูจน์กับ key จริง:** อัปโหลดรูปเดียวกันสองครั้งแล้ว Buffer ให้ asset id ต่างกันไหม และรายการโพสต์คืน asset id กับข้อความตรงกับที่ส่งไปไหม การค้นหลังคำตอบหายต้องตรงทั้ง channel, asset id, ข้อความ และเวลา ถ้า id ซ้ำกันได้หรือ Buffer เปลี่ยนค่า ผลคือต้องให้คนตัดสินบ่อยขึ้น · ถ้า id ซ้ำกันได้จะเหลือกรณีที่แยกไม่ได้: โพสต์ที่สร้างจากที่อื่น (สร้างเองใน Buffer, ระบบอื่น หรือ workspace อื่น) ใน channel เดียวกันด้วยข้อความและไฟล์เดียวกันภายใน 5 นาที จะถูกนับว่าเป็นของเรา
- ให้คนทำเครื่องหมายว่าโพสต์ถูกลบแล้ว (Facebook, Instagram, Threads อาจไม่ตอบว่า "ไม่พบ")
- เปรียบเทียบ/กู้คืนเวอร์ชันบนเว็บ, หน้าแจ้งเตือนและการตั้งค่า, ตัวเลือกช่วงวันที่ของสถิติ
- รายการที่เหลือทั้งหมดอยู่ใน [docs/REQUIREMENTS_STATUS.md](docs/REQUIREMENTS_STATUS.md)

## หลัง release: รายการจากการ review

รายการ 18 ข้อจาก review ของ opus-advisor ตรวจกับโค้ดที่ `main` 969a9fc (อ่านโค้ด ไม่ได้รันกรณีทดลองเพิ่ม) · ✅ มีแล้ว · 🟡 มีบางส่วน · ⏳ ยังไม่ทำ

| ข้อ | เรื่อง | สถานะ | ที่พบในโค้ด |
|---|---|---|---|
| A-01 | "เผยแพร่ทันที" ตอนเดินคิวต่ออาจปล่อยบางโพสต์ค้างสถานะหยุด โดยบอกไว้แค่ใน log | ✅ | คำตอบบอกจำนวนที่ไม่ถูกย้ายพร้อมเหตุผล และหน้าเว็บแสดงสรุป |
| A-02 | เตือนซ้ำเมื่อโพสต์รอคนตัดสินหลายวัน | ✅ | เตือนซ้ำหลัง 2 วัน แล้วทุกสัปดาห์ |
| A-03 | หน้าต่างเดินคิวต่อบอกจำนวนโพสต์ที่แต่ละตัวเลือกจะกระทบ | ✅ | หน้าต่างเดินคิวต่อแสดงจำนวนของแต่ละตัวเลือก |
| A-04 | โพสต์ค้างประเภทเดียว 300 ตัวขึ้นไปทำให้โพสต์อื่นของบัญชีเดียวกันช้า | ✅ | โพสต์ที่ถูกพักไม่กินคิวของโพสต์อื่นในบัญชีเดียวกัน |
| A-05 | ให้คนทำเครื่องหมายว่าโพสต์บน Meta ถูกลบแล้ว | ✅ | คนที่ล็อกอินทำเครื่องหมายได้ พร้อมบันทึกว่าใครทำ |
| A-06 | อีเมลอาจออกสองครั้งหลัง Redis ข้อมูลหาย | ✅ | อีเมลที่กำลังส่งจะไม่ถูกเข้าคิวซ้ำ (`TestEmailBeingSentIsNotQueuedTwice`); ยังซ้ำได้ถ้าส่งสำเร็จแล้วบันทึกผลลงฐานข้อมูลไม่ได้ เพราะ SMTP ไม่มีตัวกันซ้ำ |
| A-07 | สำเนาของชุดที่คนกดเผยแพร่เองถูกรายงานว่าไม่ได้รับอนุมัติทันเวลา | ✅ | สำเนาที่คนเผยแพร่เองไม่ถูกนับว่าพลาดเวลา |
| A-08 | จำกัดจำนวนชุดโพสต์ซ้ำที่ทำงานอยู่ต่อแบรนด์ | ✅ | ไม่เกิน 50 ชุดต่อแบรนด์ |
| A-09 | การตรวจโพสต์ซ้ำกันสำเนาของชุดเดียวกันเอง | ✅ | `db/queries/posts.sql`: โพสต์ในชุดเดียวกันรวมต้นฉบับซ้ำได้ |
| A-10 | เตือนว่า X อาจปฏิเสธข้อความที่เหมือนกันทุกตัวอักษร | ✅ | หน้าตัวอย่างเตือนเรื่องข้อความซ้ำบน X |
| A-11 | ปฏิเสธ ":" ใน `BRAND_NAME` | ✅ | `internal/branding` มี test |
| A-12 | แนะนำให้ตั้ง `CSP_MEDIA_ORIGINS` บน production | ✅ | คู่มือติดตั้ง (EN/TH) แนะนำ; หน้า Server setup เตือนเมื่อ production ใช้ S3 แล้วไม่ได้ตั้ง (`TestProductionIsToldToNameItsMediaOrigins`) |
| A-13 | หน้าชำระเงินใบที่สองหลังเขียนฐานข้อมูลไม่สำเร็จ | 🟡 | คงไว้: เมื่อบันทึกไม่สำเร็จ API ตอบ error โดยไม่ส่ง URL ของหน้านั้นให้ใคร จึงไม่มีใครจ่ายได้และหมดอายุเอง; ลองแพ็กเกจเดิมได้หน้าเดิม การปิดหน้าทันทีจะทำให้ idempotency key คืนหน้าที่ปิดแล้ว |
| A-14 | ตัวอักษรศูนย์ (zero byte) ใน webhook ของกฎอัตโนมัติ | ✅ | `internal/automation/inbound.go` ตัดออกจาก title, text, url และ tags |
| A-15 | การเปลี่ยนรหัสลับ webhook ฝั่งรับของกฎอัตโนมัติ | ✅ | รหัสเก่าใช้ได้อีก 24 ชั่วโมง เปลี่ยนสองครั้งเพื่อตัดทันที (`TestInboundWebhookTrigger`) |
| A-16 | โพสต์ที่เผยแพร่บางส่วนแล้วผลรวมไม่เปลี่ยน ไม่มี event ใหม่ | ✅ | ตั้งใจ และเขียนไว้ใน `docs/API_POLICY.md` กับ API reference; การลองใหม่ส่ง event อีกครั้ง (`TestPartialResultIsAnnouncedWhenThePostStateChanges`) |
| A-17 | ลดแพ็กเกจแล้วแก้โพสต์ที่ตั้งเวลาไว้ อาจตั้งเวลาใหม่ไม่ได้ | ✅ | โพสต์ที่แก้แล้วเก็บที่ของเดือนไว้จนกว่าจะตั้งเวลาใหม่ (ทดสอบแบบสุ่ม 5,000 ขั้น) |
| A-18 | รอบทดสอบ API ยังไม่รวม OAuth scope และ billing | ✅ | `TestQA`: billing ใช้ผู้ให้บริการจำลอง และ OAuth token ถูกปฏิเสธทุก operation; สิทธิ์ราย scope ทดสอบที่ `TestQAToolPermissions` |
| A-19 | แก้โพสต์ที่รออนุมัติหรืออนุมัติแล้ว แล้วกดส่งอนุมัติ หน้าขึ้น error 409 | ✅ | หน้าเว็บไม่ส่งซ้ำเมื่อการบันทึกส่งอนุมัติให้แล้ว (ลองในเบราว์เซอร์ทั้งแบรนด์ที่อนุมัติเองและแบรนด์ที่คนอนุมัติ) |
| A-20 | ใช้เทมเพลตแล้วข้อความเฉพาะแพลตฟอร์มถูกแทนโดยไม่ถาม เมื่อแคปชันหลักว่าง | ✅ | ถามก่อนทุกครั้งที่มีข้อความจะถูกแทน |
| A-21 | ข้อความเฉพาะบัญชีที่ API ตั้งเป็นค่าว่าง หายเมื่อบันทึกผ่านหน้าเว็บ | ✅ | ค่าว่างที่ API ตั้งไว้คงอยู่เมื่อแก้ในหน้าเว็บ และแท็บของแพลตฟอร์มบอกว่าตรงนี้ไม่ส่งข้อความหลัก |
| A-22 | พิมพ์คอมเมนต์แรกในแท็บ LINE แล้วเอา LINE ออก จะเลือก LINE กลับไม่ได้ในโพสต์นั้น | ✅ | เลือกกลับได้เสมอ แล้วแก้ข้อความในแท็บได้ |
| A-23 | ตัวอย่างโพสต์ซ่อนคอมเมนต์แรก เมื่อช่องเฉพาะแพลตฟอร์มมีแต่ช่องว่าง ทั้งที่ระบบจะส่งคอมเมนต์หลัก | ✅ | ตัวอย่างตัดช่องว่างเหมือนที่ระบบบันทึก |
| A-24 | ออกจากหน้าที่แก้ค้างไว้ (เช่น ตั้งค่าแบรนด์) แล้วสิ่งที่พิมพ์หายโดยไม่เตือน | ✅ | ถามก่อนออกทั้งจากลิงก์ ปุ่มย้อนกลับ เปลี่ยน Workspace ออกจากระบบ และปิดแท็บ (`apps/web/lib/unsaved.ts`): หน้าเขียนโพสต์ แบรนด์ ตั้งค่า และตารางเวลาโพสต์; หน้าต่างย่อย เช่น แก้กฎอัตโนมัติ ยังไม่ถาม; ปุ่มย้อนกลับถามเฉพาะเบราว์เซอร์ที่มี Navigation API |
| A-25 | ข้อความ error รายช่องจากเซิร์ฟเวอร์ที่เพิ่มใหม่ ยังไม่มี test เตือนให้แปล | ✅ | `apps/web/tests/field-text.test.ts` อ่านข้อความจากซอร์ส Go แล้ว fail เมื่อมีข้อความใหม่ที่ไม่มีคำแปล |
| A-26 | เริ่มเชื่อมต่อบัญชีจากสองแท็บของเบราว์เซอร์พร้อมกัน แท็บที่เริ่มก่อนล็อกอินไม่สำเร็จและต้องเริ่มใหม่ | ✅ | คุกกี้แยกตามการล็อกอินแต่ละครั้ง (`internal/socialaccounts/oauth.go`) |
| A-27 | ช่องเลือกวันที่ในภาษาไทยใช้ปี ค.ศ. แต่หน้าอื่นแสดง พ.ศ. | ✅ | ช่องเลือกวันที่แสดง พ.ศ. เหมือนทุกหน้า; ค่าที่เก็บยังเป็น ค.ศ. |
| A-28 | หน้าเขียนโพสต์ไม่มีช่องเลือกว่าใครเห็นโพสต์ (`privacy_level`): โพสต์ TikTok เป็นส่วนตัวจนกว่าแอปผ่านการตรวจ และหลังจากนั้นถูกปฏิเสธถ้าไม่ได้เลือก; วิดีโอ YouTube เป็นส่วนตัวเสมอ | ✅ | เลือกได้ในหน้าเขียนโพสต์: ชื่อและการมองเห็นของวิดีโอ YouTube; ตัวเลือกของ TikTok ตาม Content Sharing Guidelines อ่านจากบัญชีจริงผ่าน `GET …/social-accounts/{id}/tiktok-creator` · 🔑 ยังไม่ได้ลองกับบัญชี TikTok จริง |
| A-29 | สร้างรหัสสำรองชุดใหม่จากอีกเครื่อง แล้วรหัสชุดเก่าที่เปิดค้างในแท็บความปลอดภัยยังดูและดาวน์โหลดได้ ทั้งที่ใช้ไม่ได้แล้ว | ✅ | เซิร์ฟเวอร์บอกเวลาที่สร้างชุดล่าสุด (`recovery_codes_at`); ชุดเก่าหายจากหน้าและมีข้อความบอก |
| A-30 | ไฟล์รหัสสำรองเขียนเวลาที่ดาวน์โหลด แต่ข้อความบอกว่าเป็นเวลาที่สร้าง | ✅ | ไฟล์เขียนเวลาที่สร้างรหัส |

## ทุกหน้าเปิดมาพร้อมข้อมูล ไม่กะพริบ (2027-01-02)

| เรื่อง | สถานะ | หลักฐาน |
|---|---|---|
| ทุกหน้าวาดบนเซิร์ฟเวอร์พร้อมข้อมูล, workspace/แบรนด์/เมนูจำใน cookie, เปลี่ยน workspace โดยหน้าเดิมไม่หาย | ✅ | `scripts/smoke/web-open.js` ผ่าน (Chromium, คอมพิวเตอร์และโทรศัพท์ ธีมสว่างและมืด); `apps/web/tests/server-open.test.ts`, `choices.test.ts` |
| ตรวจ hydration ใน Firefox | ⏳ | Firefox ของ Playwright เปิดไม่ได้บนเครื่องที่ใช้ตรวจ |

## Phase 7 — Production ✅ โค้ดและเอกสาร · Phase 8 — ส่วนเสริมสำหรับเปิดให้คนอื่นใช้ ✅ โค้ด 🧪

- Phase 7: ตรวจความปลอดภัย, tracing, สำรอง/กู้คืนและตั้งเวลา, คู่มือติดตั้ง (EN/TH) ที่ลองตามทีละขั้นบนเครื่องเดียว, วัดความเร็ว, รอบทดสอบ API ทุก operation · ติดตั้งบนเซิร์ฟเวอร์จริงแล้ว
- Phase 8: แพ็กเกจและโควตา, เก็บเงิน (Stripe ทดสอบกับของจำลองเท่านั้น), Public API, ชื่อและโลโก้ของผู้ติดตั้ง — ทุกส่วนปิดเป็นค่าเริ่มต้น
- คีย์ของแอปแพลตฟอร์มกรอกในเว็บได้ ต่อ Workspace หรือทั้งการติดตั้ง และเชื่อมหลายบัญชีต่อแพลตฟอร์มได้ ([docs/CONNECT_PLATFORMS.th.md](docs/CONNECT_PLATFORMS.th.md))

ดู [docs/ROADMAP.md](docs/ROADMAP.md)

## หน้าจอไม่กะพริบ (2027-01-02)

| ID | งาน | สถานะ | หลักฐาน |
|---|---|---|---|
| UX-F1 | ไม่กะพริบระหว่างทำงานบนหน้า: บันทึกอัตโนมัติ ป้ายรอ รายการตอนกรอง แท็บ ปฏิทิน | ✅ | `apps/web/tests/{use-slow,kept-step,keep-in-workspace,calendar-range,show-created}.test.ts` + ตรวจในเบราว์เซอร์ headless |
