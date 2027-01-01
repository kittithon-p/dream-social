# SOCIAL_API_MATRIX — Dream Social

> **ตรวจสอบล่าสุด 2026-12-21** (Asia/Bangkok)
>
> เอกสารนี้สรุปความสามารถจริงของ Official API ทั้ง 13 ปลายทางตาม MASTER_PROMPT §6.3 เพื่อใช้ (1) ปิดฟีเจอร์ที่ API ไม่รองรับใน UI พร้อมเหตุผล (2) ออกแบบ Provider Adapter และ Publishing Engine (§6.7) (3) วางลำดับ Phase 3 (§17)
>
> **แหล่งข้อมูล:** สรุปจากงานวิจัยที่ตรวจกับเอกสารทางการวันที่ 2026-12-21 ได้แก่ [meta-apis.md](research/meta-apis.md), [x-tiktok-youtube-linkedin-pinterest.md](research/x-tiktok-youtube-linkedin-pinterest.md), [line-gbp-bluesky-mastodon.md](research/line-gbp-bluesky-mastodon.md) และ [mcp.md](research/mcp.md) เอกสารนี้ไม่เพิ่มข้อเท็จจริงใหม่นอกเหนือจากงานวิจัยดังกล่าว ข้อใดที่งานวิจัยยืนยันไม่ได้ยังคงเขียนว่า **UNVERIFIED** ส่วนข้อที่เป็นการตัดสินใจออกแบบของเราจะเขียนว่า **(ข้อเสนอ)**
>
> **การอ้างอิง:** สัญลักษณ์ `§` หมายถึงหัวข้อใน MASTER_PROMPT ส่วนคำว่า "หัวข้อ N" หมายถึงหัวข้อในเอกสารนี้
>
> **ข้อห้ามที่ใช้กับทุกแพลตฟอร์ม:** ใช้ Official API เท่านั้น ห้ามใช้ Browser Automation เลี่ยงข้อจำกัด (§6.3) · ห้ามสมมติว่า API รองรับทุกฟังก์ชัน · ห้ามโพสต์จริงระหว่างพัฒนา/ทดสอบโดยไม่ได้รับอนุญาต (§14, §19 ข้อ 18)

## สารบัญ

1. [API versions ที่ใช้อ้างอิง](#1-api-versions-ที่ใช้อ้างอิง)
2. [Master capability matrix](#2-master-capability-matrix)
3. [รายละเอียดรายแพลตฟอร์ม](#3-รายละเอียดรายแพลตฟอร์ม)
4. [Machine-readable capabilities (capabilities.yaml)](#4-machine-readable-capabilities-capabilitiesyaml)
5. [ลำดับการเชื่อมต่อ Phase 3 และสิ่งที่เจ้าของต้องเตรียม](#5-ลำดับการเชื่อมต่อ-phase-3-และสิ่งที่เจ้าของต้องเตรียม)
6. [ผลกระทบเชิงสถาปัตยกรรม](#6-ผลกระทบเชิงสถาปัตยกรรม)
7. [รายการ UNVERIFIED ที่ต้องทดสอบก่อนเปิดฟีเจอร์](#7-รายการ-unverified-ที่ต้องทดสอบก่อนเปิดฟีเจอร์)

## 1. API versions ที่ใช้อ้างอิง

| Platform key | API / version ที่พบในเอกสาร (2026-12-21) | หมายเหตุ | Source |
| --- | --- | --- | --- |
| `facebook`, `instagram` | Graph API **v27.0** (ออก 2026-11-04) · v26.0 · v25.0 ใช้ได้ถึง 2028-07-29 · Video/Reels upload ที่ `rupload.facebook.com/video-upload/v27.0` · IG Login ใช้ host `graph.instagram.com/v27.0` | host `graph-video.facebook.com` ถูก deprecate | https://developers.facebook.com/documentation/development/graph-api/changelog |
| `threads` | Threads API **v1.0** บน `graph.threads.com` (หรือ `graph.threads.net`) | App ID/Secret แยกจาก Meta app | https://developers.facebook.com/documentation/threads/overview |
| `x` | X API **v2** (OpenAPI `info.version: 2.175`) base `https://api.x.com/2/` | OAuth 1.0a ปิดสำหรับแอปใหม่ และ retire 2027-03-31 | https://docs.x.com/x-api/posts/create-post |
| `tiktok` | Content Posting API บน `https://open.tiktokapis.com/v2/` (เอกสาร Last updated 2026-12-16) | — | https://developers.tiktok.com/docs/en/content-posting-api-reference-direct-post |
| `youtube`, `youtube_shorts` | YouTube Data API **v3** (revision ล่าสุด 2026-12-15) + YouTube Analytics API **v2** | Shorts ใช้ `videos.insert` เดียวกัน | https://developers.google.com/youtube/v3/revision_history |
| `linkedin` | Marketing (versioned) APIs `https://api.linkedin.com/rest/` · header **`Linkedin-Version: 202611`** + `X-Restli-Protocol-Version: 2.0.0` | `202601` sunset 2027-01-15 | https://learn.microsoft.com/en-us/linkedin/marketing/versioning |
| `pinterest` | Pinterest API **v5** (`api.pinterest.com/v5`, sandbox `api-sandbox.pinterest.com/v5`) | — | https://developers.pinterest.com/docs/getting-started/authentication-and-scopes/ |
| `line_oa` | Messaging API `/v2/bot/...` (host `api.line.me`) · token endpoints `/oauth2/v2.1/token`, `/oauth2/v3/token`, `/v2/oauth/accessToken` | LINE VOOM ยุติแล้ว | https://developers.line.biz/en/reference/messaging-api/ |
| `google_business` | `mybusiness.googleapis.com/v4` (localPosts/media) + `mybusinessaccountmanagement v1`, `mybusinessbusinessinformation v1`, `businessprofileperformance v1`, `mybusinessnotifications v1` | ห้ามใช้ channel `v1alpha` ใน production | https://developers.google.com/my-business/content/api-versions |
| `bluesky` | AT Protocol lexicons `app.bsky.*` / `com.atproto.*` (branch `main` ณ 2026-12-21) | `docs.bsky.app` redirect ไป `bsky.network/docs` | https://github.com/bluesky-social/atproto |
| `mastodon` | Mastodon REST API (docs ครอบคลุมถึง **5.0.0**, API version 7 ที่ 4.5.0) | แต่ละ instance อาจรันเวอร์ชันต่างกัน | https://docs.joinmastodon.org/methods/statuses/ |
| MCP (อ้างอิงร่วม) | MCP revision **`2026-07-28`** · Go SDK `github.com/modelcontextprotocol/go-sdk` **v1.9.1** | ใช้กับหัวข้อ 6.9 | https://modelcontextprotocol.io/specification/2026-07-28/changelog |

**(ข้อเสนอ)** เก็บ version ทั้งหมดเป็น config ต่อ provider (`META_GRAPH_VERSION=v27.0`, `THREADS_API_VERSION=v1.0`, `LINKEDIN_API_VERSION=202611`) และให้ CI เตือนเมื่อใกล้วัน sunset

## 2. Master capability matrix

### 2.1 Legend

| สัญลักษณ์ | ค่าใน YAML | ความหมายทั่วไป |
| --- | --- | --- |
| ✅ | `supported` | มี endpoint ทางการรองรับครบ ใช้งานได้ |
| ⚠️ | `partial` | รองรับแบบมีเงื่อนไข มีข้อจำกัด หรือเอกสารขัดกันเอง (UI เปิดได้เฉพาะเมื่อผ่านเงื่อนไขใน `enable_when`) |
| ❌ | `not_supported` | เอกสารทางการระบุว่าไม่รองรับ หรือ reference ไม่มี operation นั้น (UI ต้องปิดพร้อมเหตุผล) |
| ❓ | `unverified` | ยืนยันจากเอกสารทางการไม่ได้ (UI ปิดไว้ก่อนจนกว่าจะทดสอบผ่าน) |

**ความหมายเฉพาะคอลัมน์** (เพื่อให้อ่านตารางเดียวได้ทั้งหมด):

- **Native schedule:** ✅ = แพลตฟอร์มมีพารามิเตอร์ตั้งเวลาเอง · ❌ = ไม่มี **แต่ Dream Social ยังตั้งเวลาได้ตามปกติ** เพราะ scheduler ของเราเผยแพร่ให้เมื่อถึงเวลา (ไม่ใช่การปิดฟีเจอร์)
- **Sandbox/test mode:** ✅ = มี sandbox ทางการครบ · ⚠️ = ไม่มี sandbox ครบแต่มีวิธีทดสอบโดยไม่เผยแพร่สาธารณะ · ❌ = ไม่มีวิธีทดสอบที่ไม่สาธารณะผ่าน API
- **App review/audit:** ✅ = ไม่มีขั้นตอนรีวิว ใช้ได้ทันที · ⚠️ = ต้องผ่านรีวิว/อนุมัติก่อนใช้กับผู้ใช้ทั่วไป (งานวิจัยเขียนเป็น "SUPPORTED (required)" หรือ "PARTIAL")
- **Pricing:** ✅ = ไม่พบค่าธรรมเนียม API · ⚠️ = มีค่าใช้จ่ายตามการใช้งาน · ❓ = ไม่พบข้อมูลราคาในเอกสารทางการ
- **Token refresh / Token lifetime:** ❌ ของ Mastodon หมายถึงไม่มี refresh token เพราะ token ไม่มีวันหมดอายุที่ระบุ (ไม่ใช่ข้อบกพร่อง)

### 2.2 ตาราง 13 แพลตฟอร์ม × 18 ความสามารถ

| Platform | OAuth | Token refresh | Token lifetime | Account validation | Text | Image | Video | Carousel | Reels/short | Stories | First comment | Analytics | Delete | Edit | Native schedule | Sandbox/test mode | App review/audit | Pricing |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| **Facebook Pages** `facebook` | ✅ FB Login → Page token | ⚠️ แลก long-lived | ✅ Page token ไม่หมดอายุ* | ✅ /me/accounts + tasks | ✅ /feed | ✅ url/multipart ≤10MB | ✅ resumable | ✅ multi-photo | ✅ 30/24h | ✅ photo+video ≤60s | ✅ | ⚠️ metric ถูกยกเลิกบางตัว | ⚠️ เอกสารขัดกัน | ✅ เฉพาะโพสต์ที่แอปสร้าง | ✅ 10 นาที–30/75 วัน | ⚠️ unpublished Page | ⚠️ role users ไม่ต้อง | ✅ ฟรี* |
| **Instagram Business/Creator** `instagram` | ✅ Unified / IG Login | ✅ ig_refresh_token / BISU | ✅ 60 วัน / SUAT ตาม config | ✅ account_type | ❌ ต้องมีสื่อ | ✅ JPEG ≤8MB | ✅ เผยแพร่เป็น Reels | ✅ ≤20 (เอกสารขัด 10) | ✅ 3s–15 นาที | ⚠️ Business เท่านั้น* | ✅ | ✅ บาง metric ต้อง ≥100 followers | ⚠️ FB Login เท่านั้น | ❌ comment on/off เท่านั้น | ❌ Dream Social ตั้งเวลาเอง | ⚠️ container dry-run | ⚠️ Advanced ต้องรีวิว | ✅ ฟรี* |
| **Threads** `threads` | ✅ Threads App ID แยก | ✅ th_refresh_token | ✅ 60 วัน; grant 90 วัน* | ✅ /me + debug_token | ✅ 500 ตัวอักษร | ✅ JPEG/PNG ≤8MB | ✅ ≤5 นาที ≤1GB | ✅ 2–20 | ❌ ไม่มี | ⚠️ แชร์ไป IG Story | ✅ reply ตัวเอง | ✅ | ✅ 100/24h | ❌ ไม่มี | ❌ Dream Social ตั้งเวลาเอง | ⚠️ dry-run/ghost post | ⚠️ Tester ไม่ต้อง | ✅ ฟรี* |
| **X (Twitter)** `x` | ✅ OAuth2 PKCE | ✅ rotating, ต้อง lock | ✅ 2 ชม. / ~6 เดือน | ✅ /2/users/me | ✅ 280 ตัวอักษร* | ✅ ≤5MB | ✅ chunked | ✅ ≤20 รูป* | ❌ ไม่มี | ❌ ไม่มี | ⚠️ summon rule | ✅ ค่าใช้จ่าย UNVERIFIED | ✅ $0.010/ครั้ง | ⚠️ Premium ≤30 นาที | ❌ Dream Social ตั้งเวลาเอง | ⚠️ Playground mock | ✅ ไม่มีรีวิว | ⚠️ $0.015 / $0.20 มีลิงก์ |
| **TikTok** `tiktok` | ✅ Login Kit | ✅ rotating, ต้อง lock | ✅ 2 ชม. / 180 วัน | ✅ creator_info | ❌ ต้องมีสื่อ | ✅ URL โดเมนที่ verify | ✅ | ✅ ≤35 รูป | ✅ 3/5/10 นาทีตาม creator | ❌ ไม่มี | ❌ ไม่มี | ⚠️ views/likes/comments/shares | ❌ ไม่มี | ❌ ไม่มี | ❌ Dream Social ตั้งเวลาเอง | ⚠️ SELF_ONLY | ⚠️ review + audit (blocker) | ❓ ไม่พบข้อมูล |
| **YouTube** `youtube` | ✅ Google OAuth | ✅ refresh token | ✅ ~1 ชม. / ไม่หมดอายุ* (Testing 7 วัน) | ✅ channels.list mine | ⚠️ pilot เท่านั้น | ⚠️ pilot เท่านั้น | ✅ resumable ≤256GiB | ❌ ไม่มี | ⚠️ ใช้ปลายทาง Shorts | ❌ ไม่มี | ✅ 50 units | ✅ Analytics API v2 | ✅ 50 units | ✅ overwrite ทั้ง part | ✅ publishAt | ⚠️ private upload | ⚠️ OAuth verification | ✅ ฟรี (quota) |
| **YouTube Shorts** `youtube_shorts` | ✅ Google OAuth | ✅ refresh token | ✅ ~1 ชม. / ไม่หมดอายุ* (Testing 7 วัน) | ✅ channels.list mine | ❌ ต้องเป็นวิดีโอ | ❌ ต้องเป็นวิดีโอ | ✅ แนวตั้ง/จัตุรัส ≤3 นาที | ❌ ไม่มี | ⚠️ จัดอัตโนมัติ | ❌ ไม่มี | ✅ 50 units | ✅ Analytics API v2 | ✅ 50 units | ✅ overwrite ทั้ง part | ✅ publishAt | ⚠️ private upload | ⚠️ OAuth verification | ✅ ฟรี (quota) |
| **LinkedIn (Company Page)** `linkedin` | ✅ 3-legged OAuth | ⚠️ partner เท่านั้น | ✅ 60 วัน / 365 วัน (คงที่) | ✅ organizationAcls | ✅ | ✅ | ✅ 3s–30 นาที | ⚠️ MultiImage 2–20 | ❌ ไม่มี | ❌ ไม่มี | ✅ | ✅ organic 12 เดือน | ✅ idempotent | ⚠️ commentary เท่านั้น | ❌ Dream Social ตั้งเวลาเอง | ⚠️ test org สาธารณะ | ⚠️ vetting นิติบุคคล | ❓ ไม่พบข้อมูล |
| **Pinterest** `pinterest` | ✅ OAuth2 code | ✅ continuous refresh | ✅ 30 วัน / 60 วัน | ✅ user_account | ❌ ต้องมีสื่อ | ✅ image_url/base64 | ✅ media upload | ✅ 2–5 รูป | ⚠️ video Pin | ❌ ไม่มี | ❌ ไม่มี | ✅ ≤90 วัน/ครั้ง | ✅ | ⚠️ beta | ❌ Dream Social ตั้งเวลาเอง | ⚠️ sandbox (ไม่มีวิดีโอ) | ⚠️ Trial → Standard | ❓ ไม่พบข้อมูล |
| **LINE Official Account** `line_oa` | ⚠️ channel credentials | ✅ ออก token ใหม่ได้ | ✅ stateless 15 นาที | ✅ /v2/bot/info | ✅ 5,000 ตัวอักษร | ✅ URL ≤10MB | ✅ mp4 ≤200MB | ⚠️ ≤5 message objects | ❌ VOOM ยุติแล้ว | ❌ ไม่มี | ❌ ไม่มี | ⚠️ message event | ❌ ไม่มี | ❌ ไม่มี | ❌ Dream Social ตั้งเวลาเอง | ❌ validate endpoint เท่านั้น | ✅ ไม่ต้องรีวิว | ⚠️ ตามผู้รับ: 0/1,280/1,780 บาท |
| **Google Business Profile** `google_business` | ✅ business.manage | ✅ refresh token | ✅ ~1 ชม. / Testing 7 วัน | ✅ accounts + locations | ✅ STANDARD post | ✅ sourceUrl เท่านั้น | ❓ ต้องทดสอบ | ❓ ต้องทดสอบ | ❌ ไม่มี | ❌ ไม่มี | ❌ ไม่มี | ⚠️ location-level เท่านั้น | ✅ | ✅ PATCH | ✅ scheduledTime | ❌ ไม่มี | ⚠️ API access application | ❓ ไม่พบข้อมูล |
| **Bluesky** `bluesky` | ✅ atproto OAuth (DPoP+PAR+PKCE) | ✅ single-use, ต้อง lock | ⚠️ spec เท่านั้น | ✅ getSession | ✅ 300 graphemes | ✅ ≤4 รูป ≤2MB | ✅ ≤300MB | ✅ ≤4 รูป | ⚠️ วิดีโอปกติ | ❌ ไม่มี | ✅ self-reply | ⚠️ counts เท่านั้น | ✅ idempotent | ❓ ยังไม่มีเอกสาร | ❌ Dream Social ตั้งเวลาเอง | ❌ ไม่มี | ✅ ไม่ต้องรีวิว | ✅ ฟรี |
| **Mastodon** `mastodon` | ✅ ลงทะเบียน app ต่อ instance | ❌ ไม่มี (ไม่จำเป็น) | ⚠️ ไม่ระบุ | ✅ verify_credentials | ✅ ตาม instance | ✅ | ✅ async | ✅ max_media_attachments (มัก 4) | ❌ ไม่มี | ❌ ไม่มี | ✅ in_reply_to_id | ⚠️ counts เท่านั้น | ✅ 30/30 นาที | ✅ PUT (3.5.0+) | ✅ scheduled_at ≥5 นาที | ⚠️ visibility=direct | ✅ ไม่ต้องรีวิว | ✅ ฟรี |

\* Facebook Page token ไม่หมดอายุตามเวลาแต่ถูก invalidate ได้ · ฟรี\* = Meta Platform Terms ข้อ 11.f ไม่รับประกันว่าจะฟรีตลอดไป · X 280\*/20 รูป\* ขึ้นกับสิทธิ์ X Premium ของผู้โพสต์ · Threads grant 90 วัน\* สำหรับบัญชี private · YouTube refresh token ไม่หมดอายุ\* ยกเว้นถูก revoke, ไม่ใช้ 6 เดือน, เกิน 100 tokens/บัญชี/client หรือ consent screen ค้าง Testing (7 วัน) · IG Stories Business เท่านั้น\* (Creator: UNVERIFIED)

สรุปจำนวนช่อง (13 × 18 = 234): ✅ 134 · ⚠️ 48 · ❌ 45 · ❓ 7

### 2.3 ข้อสังเกตสำคัญจาก matrix

1. **ไม่มีแพลตฟอร์มไหนรองรับครบทุกช่อง** ต้องขับ UI ด้วย capability registry (หัวข้อ 4) ไม่ใช่ hard-code ใน component
2. **Native scheduling มีเพียง 4 ปลายทาง** (Facebook, YouTube/Shorts, Google Business Profile, Mastodon) ที่เหลือ Dream Social scheduler ต้องเผยแพร่เอง จึงต้องมี Persistent Queue + Reconciliation ตาม §6.7
3. **ลบไม่ได้:** TikTok, LINE OA (และ Instagram ที่เชื่อมด้วย IG Login) → ยกเลิกโพสต์ที่เผยแพร่แล้วจาก Dream Social ไม่ได้ กระทบกฎธุรกิจ §6.6/§9 ที่ต้องยกเลิกข่าวรับสมัครที่ถูกยกเลิก (ดูหัวข้อ 6.8)
4. **แก้ไขไม่ได้:** Instagram, Threads, TikTok, LINE OA (X/LinkedIn/Pinterest แก้ได้บางส่วน, Bluesky ❓) → การแก้ไขหลังอนุมัติ (MASTER_PROMPT §6.9) มีผลเฉพาะก่อนเผยแพร่
5. **ค่าใช้จ่าย:** มีเพียง X (pay-per-use, โพสต์มีลิงก์ $0.200) และ LINE OA (ตามจำนวนผู้รับ) ที่มีราคาชัดเจน ที่เหลือฟรีหรือ ❓ (ดู [COST_ESTIMATION.md](COST_ESTIMATION.md))
6. **Review gate หนักสุด:** TikTok (App review + Content Posting audit และนโยบายไม่รับเครื่องมือภายในทีม), LinkedIn (นิติบุคคล + vetting), Google Business Profile (ขอ API access, GBP ≥60 วัน), Meta Advanced Access (App Review + Business Verification ถ้าให้บุคคลภายนอกเชื่อม)

## 3. รายละเอียดรายแพลตฟอร์ม

แต่ละหัวข้อมี: สรุป · rate limits · media requirements · pricing · app review · test strategy ที่ไม่โพสต์สาธารณะ · reconciliation หลัง timeout · **กฎ UI** สำหรับทุกความสามารถที่ไม่ใช่ ✅ พร้อมข้อความเหตุผลภาษาไทยที่ UI จะแสดง (ข้อความเดียวกับ `reason_th` ในหัวข้อ 4)

### 3.1 Facebook Pages (`facebook`)

- **API:** Graph API v27.0
- **การส่งสื่อ:** `pull_url`, `upload_bytes`
- **Idempotency / ตัวระบุสำหรับ reconcile:** none (reconcile via /feed + application.id)

**สรุป:** เชื่อมด้วย Facebook Login (หรือ Facebook Login for Business) ได้ User token แล้วแลกเป็น **Page access token** ผ่าน `GET /me/accounts` จากนั้นเรียก `graph.facebook.com/v27.0/{page-id}/...` รองรับ text/link, photo, multi-photo, video (Resumable Upload), Reels, Stories, comment, insights, edit และ native scheduling ผู้ใช้ต้องมี task `CREATE_CONTENT` บน Page จุดที่ต้องระวังคือ Reels จำกัด 30 โพสต์ต่อ 24 ชม., insights metric ถูกยกเลิกไปหลายตัว และเอกสารเรื่องการลบโพสต์ขัดกันเอง

**Rate limits**

- Page/system-user token ใช้ BUC: `4800 × Number of Engaged Users` ต่อ 24 ชม. (error `80001`) · User token ใช้ Platform limit `200 × Number of Users` ต่อชั่วโมง (error `32`)
- Reels: **30 API-published posts ต่อ 24 ชม.** (เอกสารไม่ระบุว่าต่อ Page หรือต่อแอป ให้นับต่อ Page ไว้ก่อน)
- อ่าน header `X-App-Usage`, `X-Business-Use-Case-Usage` และ backoff เมื่อได้ error `4`, `17`, `32`, `613`, `80001`

**Media requirements**

- Photo: `.jpeg .bmp .png .gif .tiff` ไม่เกิน **10MB** (ส่ง `url` ให้ Meta ดึง หรือ multipart)
- Video (`/videos`): aspect 9x16 หรือ 16x9, audio AAC 48kHz · **ขนาดไฟล์และความยาวสูงสุด UNVERIFIED**
- Reel: `.mp4` 9x16 แนะนำ 1080x1920 ขั้นต่ำ 540x960, 24–60fps, **3–90 วินาที**, H.264/H.265 · Video story ไม่เกิน **60 วินาที**
- ไฟล์ที่ให้ Meta ดึงต้องไม่ถูก robots.txt บล็อก `facebookexternalhit/1.1` และห้ามใช้ URL ของ fbcdn

**Pricing:** ไม่พบค่าธรรมเนียม API (ฟรี) แต่ Meta Platform Terms ข้อ 11.f ระบุว่า *We do not guarantee that Platform will always be free.* — https://developers.facebook.com/terms/

**App review / audit**

- ผู้ใช้ที่มี role บนแอป (Admin/Developer/Tester) ใช้ **Standard Access** ได้โดยไม่ต้องผ่าน App Review (โหมด bring-your-own-app ของเจ้าของระบบ)
- บัญชีภายนอกต้องใช้ **Advanced Access** = App Review ทีละ permission + **Business Verification** · Meta ระบุว่าควรได้ผล *within a week* · ส่งพร้อมกันได้ไม่เกิน 3 คำขอ และไม่เกิน 15 คำขอต่อ 30 วัน (developer)
- Permission ที่ต้องขอ: `business_management` (เพจที่ผูกกับ business portfolio จะไม่ถูกส่งมาถ้าไม่มี), `pages_show_list`, `pages_read_engagement`, `pages_manage_posts`, `pages_manage_engagement`, `read_insights`, `pages_manage_metadata` (อาจรวม `publish_video`, `business_management`) · screencast ของ `pages_manage_posts` ต้องแสดงการสร้าง แก้ไข และลบโพสต์
- ระยะเวลา Business Verification: **UNVERIFIED**

**Test strategy (ไม่โพสต์สาธารณะ)**

1. สร้าง Page ทดสอบที่ **ยังไม่ publish** และทดสอบขณะแอปอยู่ Development mode (ข้อมูลเห็นเฉพาะ role users)
2. ทดสอบ scheduling ด้วย `published=false` + `scheduled_publish_time` ไกล ๆ แล้วลบทิ้ง
3. CI ใช้ HTTP fixture ที่บันทึกจาก response จริง เพราะ Meta ระงับการสร้าง test user ใหม่ชั่วคราว

**Reconciliation หลัง timeout (ตรวจว่าเผยแพร่ไปแล้วหรือยัง)**

- ไม่มี idempotency key ใน `/feed`, `/photos` หรือ `/videos` → ถ้า timeout ให้ตั้ง `UNKNOWN` แล้ว reconcile ก่อน retry ทุกครั้ง
- Feed/photo/multi-photo: `GET /{page-id}/feed?fields=id,created_time,message,application,is_published&since=<attempt-60s>&limit=25` แล้ว match `application.id` = แอปเรา + hash ของข้อความ + เวลา · โพสต์ที่ตั้งเวลาดูที่ `/{page-id}/scheduled_posts`
- Reel/Video story: เก็บ `video_id` ตั้งแต่ `upload_phase=start` แล้ว `GET /{video_id}?fields=status` ดู `publishing_phase.publish_status` (`published` = สำเร็จ, `draft`/`not_started` = เรียก finish ซ้ำได้)
- Video (`/videos`): ยังไม่มี video ID จนกว่าจะได้ response → match ผ่าน `/feed` ตาม `application.id` และ hash ของ description

**กฎ UI (ความสามารถที่ไม่ใช่ ✅)**

| Capability | Status | กฎ UI | ข้อความเหตุผลที่ UI แสดง (`reason_th`) | Source |
| --- | --- | --- | --- | --- |
| Token refresh | ⚠️ `partial` | Social Account Health: แสดงวันหมดอายุ/สถานะ และแบนเนอร์ "เชื่อมต่อใหม่" เมื่อ refresh ล้มเหลว (`NEEDS_RECONNECT`) · `show reconnect when debug_token invalid` | Facebook ไม่มี refresh token ระบบจะแลกเป็น long-lived token ให้ ถ้า token ถูกยกเลิก (เช่น เปลี่ยนรหัสผ่านหรือถอดสิทธิ์ Page) ต้องเชื่อมต่อใหม่ | https://developers.facebook.com/documentation/facebook-login/guides/access-tokens/get-long-lived |
| Analytics | ⚠️ `partial` | แสดงเฉพาะ metric ที่ API ให้ · metric อื่นแสดง `N/A` พร้อม tooltip (ห้ามสร้างตัวเลขจำลอง) | Facebook ยกเลิก metric หลายตัวแล้ว (เช่น impressions) ค่าที่ API ไม่ให้จะแสดงเป็น N/A | https://developers.facebook.com/documentation/pages-api/platforminsights/page/deprecated-metrics |
| Delete | ⚠️ `partial` | เปิดแบบมีเงื่อนไข: เปิดเมื่อ feature flag `facebook.delete_verified` = true · ถ้าไม่ผ่าน disable + tooltip | เอกสาร Facebook ขัดกันว่าทุกแอปลบโพสต์ผ่าน API ได้หรือไม่ ปุ่มนี้จะเปิดหลังทดสอบกับแอปจริงผ่านแล้ว | https://developers.facebook.com/docs/graph-api/reference/page-post/ |
| Sandbox/test mode | ⚠️ `partial` | ปุ่ม "Dry run" ใช้วิธีทดสอบที่ไม่เผยแพร่สาธารณะ: `test via unpublished Page + Development mode` | Facebook ไม่มี sandbox ทดสอบได้ด้วย Page ที่ยังไม่เผยแพร่หรือโพสต์แบบ unpublished ในโหมด Development | https://developers.facebook.com/documentation/development/build-and-test/app-modes |
| App review/audit | ⚠️ `partial` | ก่อนเปิดปุ่ม "เชื่อมต่อบัญชี" ให้ตรวจ เปิดเมื่อ `meta.access_level == advanced OR user has app role` · ถ้าไม่ผ่านแสดง banner เหตุผล | บัญชีที่ไม่มี role บนแอปต้องผ่าน App Review และ Business Verification ก่อน (บัญชีของทีมเจ้าของแอปใช้ Standard Access ได้ทันที) | https://developers.facebook.com/documentation/resp-plat-initiatives/individual-processes/app-review |

### 3.2 Instagram Business/Creator (`instagram`)

- **API:** Instagram Platform (Graph API v27.0)
- **การส่งสื่อ:** `pull_url`, `upload_bytes (rupload, FLB only)`
- **Idempotency / ตัวระบุสำหรับ reconcile:** container ID (reconcile; do not re-publish when PUBLISHED)

**สรุป:** ใช้ได้เฉพาะ **professional account** (Business/Creator) มี 3 setup: **Unified Login** (Meta แนะนำสำหรับงานใหม่ ต้องมี business portfolio, ได้ resumable upload), **Instagram Login** (ไม่ต้องมี Page แต่ไม่มี rupload และลบโพสต์ไม่ได้) และ **Facebook Login** (ต้องผูก Page) · ข้อเสนอ: ใช้ Unified เป็นหลักและ IG Login เป็น fallback · publish 2 ขั้น: สร้าง container → poll จน `FINISHED` → `media_publish` · ไม่มีโพสต์ข้อความล้วน แก้ caption ไม่ได้ และไม่มี native scheduling

**Rate limits**

- Publishing: guide เขียน 100 ต่อ 24 ชม. แต่ reference `media_publish`/`content_publishing_limit` เขียน **50** → อ่าน `GET /{ig-id}/content_publishing_limit?fields=config,quota_usage` ตอน runtime และใช้ 50 เป็นค่าปลอดภัย
- Containers: **400 ต่อ 24 ชม.** ต่อบัญชี · container หมดอายุใน 24 ชม.
- API calls: `4800 × Number of Impressions` ต่อ 24 ชม. (error `80002`) · quota หมดได้ error `9`/`2207042`
- Poll สถานะ container *once per minute, for no more than 5 minutes*

**Media requirements**

- Feed image: **JPEG เท่านั้น** ไม่เกิน **8MB**, aspect **4:5 ถึง 1.91:1**, กว้าง 320–1440, sRGB
- Reel: MOV/MP4 (moov atom ต้นไฟล์), H.264/HEVC, 23–60fps, กว้างไม่เกิน 1920, **3 วินาที–15 นาที**, **ไม่เกิน 300MB**
- Story: image JPEG ≤8MB · video **3–60 วินาที** ไม่เกิน **100MB**
- Carousel ไม่เกิน 20 รายการ (error 2207028 ยังเขียน 2–10 → **ขัดกัน**) · สเปกวิดีโอใน carousel **UNVERIFIED**
- Meta ต้องดึงไฟล์จาก **public URL** (US-ASCII) ยกเว้นวิดีโอที่ใช้ rupload (FLB เท่านั้น) · ดึงไม่ได้จะได้ error `2207003`/`2207052`

**Pricing:** ไม่พบค่าธรรมเนียม API (ฟรี) · Platform Terms 11.f ไม่รับประกันว่าจะฟรีตลอดไป — https://developers.facebook.com/terms/

**App review / audit**

- แอปสำหรับธุรกิจที่เราเป็นเจ้าของ → Standard Access ไม่ต้องรีวิว · Tech Provider ให้บริการหลายธุรกิจ → Advanced Access ต้องผ่าน App Review + Business Verification
- Permission: `instagram_basic`, `instagram_content_publish`, `instagram_manage_comments`, `instagram_manage_insights`, `instagram_manage_contents` (ลบ, FB Login), `business_management` · ต้องเอา permission เริ่มต้นที่ไม่ใช้ (`instagram_manage_messages`, `ads_management`, `ads_read`) ออก เพราะเป็นเหตุให้ถูก reject
- Unified Login ไม่รองรับ test users ต้องใช้บัญชี professional จริงที่ invite เป็น Instagram Tester

**Test strategy (ไม่โพสต์สาธารณะ)**

1. ใช้บัญชี professional สำหรับ QA (ต้องเป็น public) invite เป็น **Instagram Tester** (สูงสุด 50 บัญชี)
2. **Dry-run:** สร้าง container แล้ว poll จน `FINISHED` โดย **ไม่เรียก `media_publish`** (container หมดอายุเองใน 24 ชม. และนับใน quota 400)
3. ถ้าต้อง publish จริง ให้ลบทันทีด้วย `DELETE /{ig-media-id}` (เฉพาะ FB Login) หรือลบเองในแอป
4. CI ใช้ recorded fixtures

**Reconciliation หลัง timeout (ตรวจว่าเผยแพร่ไปแล้วหรือยัง)**

- เก็บ container ID ลง DB **ก่อน** เรียก `media_publish`
- `GET /{container}?fields=status_code`: `FINISHED` = ยังไม่โพสต์ publish ได้ · `PUBLISHED` = โพสต์แล้ว แต่ container ไม่คืน media ID ให้หาด้วย `GET /{ig-id}/media?fields=id,caption,timestamp,media_product_type&since=<attempt-60>` (story ใช้ `/stories`) แล้ว match hash ของ caption + เวลา
- **ห้ามเรียก `media_publish` ซ้ำเมื่อสถานะเป็น `PUBLISHED`** (พฤติกรรมเมื่อเรียกซ้ำของ IG **UNVERIFIED**)
- ถ้า `media_publish` คืน `config_issue` แปลว่าโพสต์สำเร็จแต่ caption/tag หาย → บันทึกเป็น published พร้อมคำเตือน ห้าม retry · IG ไม่มี publish webhook ต้อง poll

**กฎ UI (ความสามารถที่ไม่ใช่ ✅)**

| Capability | Status | กฎ UI | ข้อความเหตุผลที่ UI แสดง (`reason_th`) | Source |
| --- | --- | --- | --- | --- |
| Text | ❌ `not_supported` | Composer: ถ้าโพสต์ไม่มีสื่อ ให้ปลายทางนี้แสดง validation error และ disable การเลือก | Instagram ต้องมีรูปหรือวิดีโอทุกโพสต์ ไม่รองรับโพสต์ข้อความล้วน | https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/media |
| Stories | ⚠️ `partial` | เปิดแบบมีเงื่อนไข: เปิดเมื่อ `instagram.account_type == BUSINESS` · ถ้าไม่ผ่าน disable + tooltip | Stories ผ่าน API ใช้ได้กับบัญชี Business (บัญชี Creator ยังไม่ยืนยัน) และใส่สติกเกอร์ลิงก์ โพล หรือโลเคชันไม่ได้ | https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/media |
| Delete | ⚠️ `partial` | เปิดแบบมีเงื่อนไข: เปิดเมื่อ `instagram.login_type == facebook_login AND scope instagram_manage_contents` · ถ้าไม่ผ่าน disable + tooltip | ลบโพสต์ Instagram ผ่าน API ได้เฉพาะบัญชีที่เชื่อมด้วย Facebook Login และให้สิทธิ์ instagram_manage_contents | https://developers.facebook.com/documentation/instagram-platform/reference/instagram-media |
| Edit | ❌ `not_supported` | Disable ปุ่ม "แก้ไขหลังเผยแพร่" + tooltip | Instagram API ไม่รองรับการแก้ไขแคปชันหรือสื่อหลังเผยแพร่ (ทำได้เพียงเปิด/ปิดคอมเมนต์) | https://developers.facebook.com/documentation/instagram-platform/reference/instagram-media |
| Native schedule | ❌ `not_supported` | **ไม่ปิด** การตั้งเวลา: Dream Social scheduler เผยแพร่เอง · ซ่อนตัวเลือก "ตั้งเวลาฝั่งแพลตฟอร์ม" และแสดงเหตุผลเป็น info tooltip | Instagram ไม่มีการตั้งเวลาฝั่งแพลตฟอร์ม Dream Social จะเผยแพร่ให้เองเมื่อถึงเวลาที่ตั้งไว้ | https://developers.facebook.com/documentation/instagram-platform/content-publishing |
| Sandbox/test mode | ⚠️ `partial` | ปุ่ม "Dry run" ใช้วิธีทดสอบที่ไม่เผยแพร่สาธารณะ: `dry-run = create container without media_publish` | Instagram ไม่มี sandbox ทดสอบได้โดยสร้าง media container แล้วไม่สั่ง publish หรือใช้บัญชี Instagram Tester | https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-unified-login/get-started |
| App review/audit | ⚠️ `partial` | ก่อนเปิดปุ่ม "เชื่อมต่อบัญชี" ให้ตรวจ เปิดเมื่อ `meta.access_level == advanced OR account owned by app business` · ถ้าไม่ผ่านแสดง banner เหตุผล | การเชื่อมบัญชีภายนอกต้องผ่าน App Review และ Business Verification (Advanced Access) บัญชีของธุรกิจเจ้าของแอปใช้ Standard Access ได้ | https://developers.facebook.com/documentation/instagram-platform/app-review |

### 3.3 Threads (`threads`)

- **API:** Threads API v1.0 (graph.threads.com)
- **การส่งสื่อ:** `pull_url`
- **Idempotency / ตัวระบุสำหรับ reconcile:** creation_id (threads_publish ซ้ำได้อย่างปลอดภัย)

**สรุป:** Threads API แยกจาก Graph API: มี **Threads App ID/Secret** ของตัวเอง, OAuth ที่ `threads.com/oauth/authorize` และ host `graph.threads.com/v1.0` · publish 2 ขั้น (container → `threads_publish`) รองรับ **text-only**, image, video, carousel 2–20 ชิ้น, reply, quote, repost, poll, ghost post และแชร์ไป IG Story · ไม่มี edit, ไม่มี scheduling และไม่มี binary upload (ต้องใช้ public URL)

**Rate limits**

- posts **250** · replies **1,000** · deletes **100** · location search **500** ต่อ 24 ชม. (ตรวจด้วย `GET /{id}/threads_publishing_limit`)
- API calls `4800 × Number of Impressions` ต่อ 24 ชม. พร้อมเพดาน CPU/total time

**Media requirements**

- Image: JPEG/PNG ไม่เกิน **8MB**, aspect ไม่เกิน 10:1, กว้างอย่างน้อย 320
- Video: MOV/MP4, H.264/HEVC, 23–60fps, **ไม่เกิน 300 วินาที**, **ไม่เกิน 1GB**
- Text: **500 ตัวอักษร** (emoji นับตามจำนวน UTF-8 bytes), link ไม่เกิน 5, topic tag 1 ต่อโพสต์, `alt_text` ≤1,000
- **Pull เท่านั้น** — Threads ดาวน์โหลดจาก public URL ตอน publish

**Pricing:** ไม่พบค่าธรรมเนียม API (ฟรี) · Platform Terms 11.f — https://developers.facebook.com/terms/

**App review / audit**

- ก่อนได้ advanced access แอปโพสต์ได้เฉพาะ **Threads Tester** · ผู้ใช้ทั่วไปต้องผ่าน App Review และแอปต้อง published
- Webhook ต้องเป็น published app + advanced access + business ที่ verified
- Permission grant อยู่ได้ **90 วัน** และต่ออายุผ่าน refresh ได้เฉพาะผู้ใช้ที่เป็น public profile (บัญชี private ต้อง re-consent ทุก 90 วัน)

**Test strategy (ไม่โพสต์สาธารณะ)**

1. ใช้บัญชี QA invite เป็น Threads Tester
2. **Dry-run:** สร้าง container (ไม่ใช้ `auto_publish_text`) แล้ว poll จน `FINISHED` โดยไม่เรียก `threads_publish`
3. ถ้าต้อง publish จริงใช้ **ghost post** (`is_ghost_post=true`, หายใน 24 ชม.) หรือ publish แล้ว `DELETE` ทันที
4. จำกัด reach ด้วย `reply_control=mentioned_only` และ `allowlisted_country_codes`

**Reconciliation หลัง timeout (ตรวจว่าเผยแพร่ไปแล้วหรือยัง)**

- เก็บ container ID ก่อน publish → `GET /{container}?fields=status`
- ถ้าสถานะเป็น `PUBLISHED` ให้เรียก `threads_publish` ซ้ำด้วย `creation_id` เดิมได้อย่างปลอดภัย เพราะเอกสารระบุว่า *doesn't publish it again. Instead, it returns the ID of the existing post*
- Webhook topic `publish` ใช้ยืนยันแบบ async ได้ (ต้องมี advanced access)

**กฎ UI (ความสามารถที่ไม่ใช่ ✅)**

| Capability | Status | กฎ UI | ข้อความเหตุผลที่ UI แสดง (`reason_th`) | Source |
| --- | --- | --- | --- | --- |
| Reels/short | ❌ `not_supported` | Disable ตัวเลือก Reels/Short สำหรับปลายทางนี้ + tooltip | Threads ไม่มีรูปแบบ Reels วิดีโอจะถูกโพสต์เป็นโพสต์วิดีโอปกติ | https://developers.facebook.com/documentation/threads/overview |
| Stories | ⚠️ `partial` | เปิดแบบมีเงื่อนไข: เปิดเมื่อ `threads.scope includes threads_share_to_instagram` · ถ้าไม่ผ่าน disable + tooltip | Threads ไม่มี Stories ทำได้เพียงแชร์โพสต์ต่อไปยัง Instagram Story (ต้องได้สิทธิ์ threads_share_to_instagram) | https://developers.facebook.com/documentation/threads/create-posts/share-to-ig-stories |
| Edit | ❌ `not_supported` | Disable ปุ่ม "แก้ไขหลังเผยแพร่" + tooltip | Threads API ไม่รองรับการแก้ไขโพสต์หลังเผยแพร่ | https://developers.facebook.com/documentation/threads/reference/publishing |
| Native schedule | ❌ `not_supported` | **ไม่ปิด** การตั้งเวลา: Dream Social scheduler เผยแพร่เอง · ซ่อนตัวเลือก "ตั้งเวลาฝั่งแพลตฟอร์ม" และแสดงเหตุผลเป็น info tooltip | Threads ไม่มีการตั้งเวลาฝั่งแพลตฟอร์ม Dream Social จะเผยแพร่ให้เองเมื่อถึงเวลาที่ตั้งไว้ | https://developers.facebook.com/documentation/threads/reference/publishing |
| Sandbox/test mode | ⚠️ `partial` | ปุ่ม "Dry run" ใช้วิธีทดสอบที่ไม่เผยแพร่สาธารณะ: `dry-run = create container without threads_publish` | Threads ไม่มี sandbox ทดสอบได้ด้วย container ที่ไม่สั่ง publish, ghost post หรือบัญชี Threads Tester | https://developers.facebook.com/documentation/threads/get-started |
| App review/audit | ⚠️ `partial` | ก่อนเปิดปุ่ม "เชื่อมต่อบัญชี" ให้ตรวจ เปิดเมื่อ `meta.threads_access_level == advanced OR user is Threads Tester` · ถ้าไม่ผ่านแสดง banner เหตุผล | ผู้ใช้ที่ไม่ใช่ Threads Tester ต้องรอให้แอปผ่าน App Review และ Business Verification | https://developers.facebook.com/documentation/threads/get-started |

### 3.4 X (Twitter) (`x`)

- **API:** X API v2 (OpenAPI 2.175)
- **การส่งสื่อ:** `upload_bytes`
- **Idempotency / ตัวระบุสำหรับ reconcile:** Idempotency-Key header (best-effort, 24h, เฉพาะเมื่อเปิดให้แอป)

**สรุป:** X API v2 คิดเงินแบบ **pay-per-usage (credit)** ไม่มี subscription tier · แอปใหม่ใช้ OAuth 2.0 Authorization Code + PKCE (OAuth 1.0a ปิดสำหรับแอปใหม่และ retire 2027-03-31) · โพสต์ text, รูปสูงสุด 20 รูป, GIF 1 ไฟล์ หรือวิดีโอ 1 ไฟล์ ผ่าน `POST /2/tweets` และ upload ผ่าน `/2/media/upload` · ไม่มี app review · ข้อจำกัด self-serve: reply ได้เฉพาะเมื่อเจ้าของโพสต์ต้นทาง summon บัญชีเรา

**Rate limits**

- `POST /2/tweets`: **100/15 นาที ต่อ user**, **10,000/24 ชม. ต่อแอป**
- `DELETE /2/tweets/:id`: 50/15 นาที ต่อ user · `GET /2/users/me`: 75/15 นาที
- Media `initialize/append/finalize`: 1,875/15 นาที ต่อ user · `GET /2/tweets/analytics`: 300/15 นาที
- 429 คืน `retry-after` · หน้า integration guide เก่ายังเขียนค่าอื่น (ขัดกัน) ให้ยึดตาราง rate-limit และ header จริง

**Media requirements**

- รูป JPG/PNG/GIF/WEBP ไม่เกิน **5MB** · GIF ไม่เกิน 15MB (chunked)
- วิดีโอ MP4 H.264 + AAC-LC, 0.5 วินาที–20 นาที, **512MB** (X Premium ถึง 6 ชม./16GB), aspect 1:3–3:1, ≤60fps
- **Upload bytes เท่านั้น** (ไม่มี pull-from-URL) · `media_id` หมดอายุใน 86,400 วินาที
- Upload สำเร็จไม่ได้แปลว่าโพสต์สำเร็จ: `POST /2/tweets` อาจตอบ 403 ถ้าวิดีโอยาวเกินสิทธิ์ของผู้โพสต์

**Pricing:** Post: Create **$0.015** · **Post: Create (with URL) $0.200** · Post: Create (summoned) $0.010 · Interaction: Delete $0.010 · Content: Manage $0.005 · Media Metadata $0.005 · Posts: Read $0.005/resource · User: Read $0.010/resource · Owned Reads $0.001/resource · Webhook `post.create` $0.005/event · ซื้อเครดิตล่วงหน้า ตั้ง spending limit ได้ ไม่มี minimum spend · โบนัส $20 เมื่อซื้อครั้งแรก + match auto-recharge ครั้งแรกสูงสุด $50 (หมดอายุ 3 เดือน) · นิยาม "with URL" และราคา analytics/media upload **UNVERIFIED** — https://docs.x.com/x-api/getting-started/pricing

**App review / audit**

- ไม่มี app review: สมัครที่ console.x.com → ยอมรับ Developer Agreement → กรอก use case → ได้ Client ID/Secret
- ชื่อแอปจะแสดงเป็น source label ของโพสต์

**Test strategy (ไม่โพสต์สาธารณะ)**

1. Unit/integration test กับ **API Playground** (local mock ของ X API v2, ไม่ใช้เครดิต) ใน CI
2. E2E กับบัญชีทดสอบแบบ protected + spending limit ต่ำ (ต้องได้รับอนุญาตจากเจ้าของ เพราะเสียเงินจริง)
3. ทดสอบ post → `GET` → `DELETE` (ประมาณ $0.015 + $0.005 + $0.010 ต่อรอบตามงานวิจัย)
4. ทดสอบ self-reply (first comment) และตรวจว่า `Idempotency-Key` เปิดใช้กับแอปเราหรือไม่

**Reconciliation หลัง timeout (ตรวจว่าเผยแพร่ไปแล้วหรือยัง)**

- ส่ง `Idempotency-Key: <attempt-uuid>` ทุกครั้ง · หลัง timeout ส่ง request เดิมด้วย key เดิมภายใน 24 ชม.: ได้ header `idempotency-replayed: true` = โพสต์แล้ว (ได้ `data.id`) · 409 = ยัง in-flight รอ `Retry-After`
- เอกสารระบุว่า header ถูกเพิกเฉยถ้าแอปไม่ได้เปิดฟีเจอร์ → ห้ามพึ่งอย่างเดียว
- Fallback: `GET /2/users/{id}/tweets?start_time=<attempt-2m>` แล้ว match text + media_keys (เสียค่า read $0.005/resource หรือ $0.001 ถ้าเป็น owned read)

**กฎ UI (ความสามารถที่ไม่ใช่ ✅)**

| Capability | Status | กฎ UI | ข้อความเหตุผลที่ UI แสดง (`reason_th`) | Source |
| --- | --- | --- | --- | --- |
| Reels/short | ❌ `not_supported` | Disable ตัวเลือก Reels/Short สำหรับปลายทางนี้ + tooltip | X ไม่มีรูปแบบวิดีโอสั้นแยก วิดีโอจะถูกโพสต์เป็นวิดีโอปกติ | https://docs.x.com/x-api/media/introduction |
| Stories | ❌ `not_supported` | Disable ตัวเลือก Stories + tooltip | X API ไม่มีฟีเจอร์ Stories | https://docs.x.com/x-api/introduction |
| First comment | ⚠️ `partial` | เปิดแบบมีเงื่อนไข: เปิดเมื่อ feature flag `x.self_reply_verified` = true · ถ้าไม่ผ่าน disable + tooltip | X API แบบ self-serve ตอบกลับได้เฉพาะเมื่อเจ้าของโพสต์ต้นทาง mention บัญชีเรา และยังไม่ได้ทดสอบว่าตอบโพสต์ของตัวเองได้หรือไม่ | https://docs.x.com/x-api/posts/manage-tweets/integrate |
| Edit | ⚠️ `partial` | เปิดแบบมีเงื่อนไข: เปิดเมื่อ `x.premium AND now - published_at <= 30m` · ถ้าไม่ผ่าน disable + tooltip | แก้ไขโพสต์ X ได้เฉพาะบัญชี X Premium ภายใน 30 นาทีหลังโพสต์ และการแก้ไขแต่ละครั้งจะได้ post ID ใหม่ | https://docs.x.com/x-api/fundamentals/edit-posts |
| Native schedule | ❌ `not_supported` | **ไม่ปิด** การตั้งเวลา: Dream Social scheduler เผยแพร่เอง · ซ่อนตัวเลือก "ตั้งเวลาฝั่งแพลตฟอร์ม" และแสดงเหตุผลเป็น info tooltip | X API ไม่มีการตั้งเวลาโพสต์แบบ organic Dream Social จะเผยแพร่ให้เองเมื่อถึงเวลาที่ตั้งไว้ | https://docs.x.com/x-ads-api/creatives/reference |
| Sandbox/test mode | ⚠️ `partial` | ปุ่ม "Dry run" ใช้วิธีทดสอบที่ไม่เผยแพร่สาธารณะ: `CI uses local playground; live test needs owner approval (costs credits)` | X ไม่มี sandbox สำหรับโพสต์จริง ทดสอบได้ด้วย API Playground (mock) หรือบัญชีทดสอบแบบ protected ซึ่งมีค่าใช้จ่ายต่อครั้ง | https://docs.x.com/tools/playground |
| Pricing | ⚠️ `partial` | แสดงค่าใช้จ่าย/โควตาโดยประมาณก่อนกดยืนยัน · `show estimated cost in composer; block when credits depleted` | X API คิดเงินตามการใช้งาน: สร้างโพสต์ $0.015 และโพสต์ที่มีลิงก์ $0.200 ต่อครั้ง ระบบจะแสดงค่าใช้จ่ายโดยประมาณก่อนโพสต์ | https://docs.x.com/x-api/getting-started/pricing |

### 3.5 TikTok (`tiktok`)

- **API:** Content Posting API (open.tiktokapis.com/v2)
- **การส่งสื่อ:** `upload_bytes (FILE_UPLOAD)`, `pull_url (verified domain, no redirect)`
- **Idempotency / ตัวระบุสำหรับ reconcile:** none; publish_id หลัง init

**สรุป:** มี 2 โหมด: **Direct Post** (scope `video.publish`) และ **Upload/inbox draft** (scope `video.upload` ผู้ใช้ไปกดโพสต์เองในแอป) · รองรับวิดีโอและ photo post สูงสุด 35 รูป (`PULL_FROM_URL` เท่านั้น) · **ไม่มี** text-only, delete, edit และ comment API · ก่อนผ่าน audit ทุกโพสต์ถูกบังคับเป็น `SELF_ONLY`, บัญชีต้อง private และจำกัด 5 users/24 ชม. · TikTok guideline ระบุว่า *A utility tool to help upload contents to the account(s) you or your team manages* ไม่เป็นที่ยอมรับ → **blocker หลักของ self-hosted**

**Rate limits**

- `/v2/post/publish/video/init/`, `/inbox/video/init/`, `/content/init/`: **6 req/นาที ต่อ user token**
- `/status/fetch/`: 30/นาที · `/creator_info/query/`: 20/นาที · `/user/info/`, `/video/query/`, `/video/list/`: 600/นาที
- Posting cap ประมาณ **15 โพสต์/วัน/creator** (ใช้ร่วมทุกแอป) · unaudited: 5 users/24 ชม. · draft ค้างได้ไม่เกิน 5 ต่อ user ต่อ 24 ชม.

**Media requirements**

- Video: MP4/WebM/MOV, H.264/H.265/VP8/VP9, 23–60fps, 360–4096px, **ไม่เกิน 10 นาที** (ตาม `max_video_post_duration_sec` ของ creator 3/5/10 นาที), **ไม่เกิน 4GB**
- Photo: WebP/JPEG, ≤1080p, ≤20MB/รูป, ≤35 รูป, **PULL_FROM_URL เท่านั้น**
- Caption วิดีโอ ≤2,200 UTF-16 runes · photo title ≤90, description ≤4,000
- FILE_UPLOAD: chunk 5–64MB (ก้อนสุดท้าย ≤128MB), `upload_url` อายุ 1 ชม.
- PULL_FROM_URL: ต้องอยู่ใต้ domain/URL-prefix ที่ **verify ด้วย DNS TXT**, HTTPS, **ห้าม redirect**, เข้าถึงได้ตลอดการดาวน์โหลด (timeout 1 ชม.)
- ห้ามใส่ watermark/logo/promotional branding ลงใน content

**Pricing:** **UNVERIFIED** — ไม่พบหน้าราคาในเอกสารทางการ ต้องตรวจ TikTok Developer Terms of Service

**App review / audit**

- **App review** ก่อนใช้ API ใด ๆ: เว็บไซต์จริง, Privacy Policy/ToS, demo video จาก sandbox · ใช้เวลา *several days to two weeks* · *Apps that are still in development or testing will not be approved*
- **Content Posting API audit** เพื่อปลด private-only: ต้องมี UX บังคับ (แสดง nickname ของ creator, privacy dropdown ที่ไม่มีค่า default, toggle Comment/Duet/Stitch ไม่ติ๊กไว้ก่อน, commercial content disclosure, ข้อความ *By posting, you agree to TikTok's Music Usage Confirmation*) · ระยะเวลา audit **UNVERIFIED**
- ต้องติดต่อ TikTok ก่อนลงทุน ว่า instance แบบ self-hosted ของทีมเดียวผ่านรีวิวได้หรือไม่ (**UNVERIFIED**)

**Test strategy (ไม่โพสต์สาธารณะ)**

1. สร้าง Sandbox (≤5 sandbox, ≤10 target users) แล้ว authorize บัญชีของทีม
2. ตั้งบัญชีทดสอบเป็น private → Direct Post เป็น `SELF_ONLY` อัตโนมัติ (ไม่สาธารณะ)
3. ทดสอบ PULL_FROM_URL ด้วย sample video ของ TikTok ก่อน verify domain
4. ทดสอบ draft flow (`video.upload`) ซึ่งไม่ต้อง audit
5. ไม่มี delete API → โพสต์ทดสอบต้องลบด้วยมือในแอป

**Reconciliation หลัง timeout (ตรวจว่าเผยแพร่ไปแล้วหรือยัง)**

- เก็บ `publish_id` ทันทีหลัง init → `status/fetch` เป็น read ที่ปลอดภัย retry ได้
- ถ้า **init timeout ก่อนได้ `publish_id`** → ไม่มี idempotency key → **ห้าม init ซ้ำอัตโนมัติ** ตั้ง `UNKNOWN`
- โพสต์ public: `POST /v2/video/list/` แล้ว match `create_time ≥ attempt_started_at` + title (การคืนวิดีโอ `SELF_ONLY` **UNVERIFIED**) · โพสต์ private: ให้ผู้ใช้ตรวจในแอปแล้วกดยืนยัน
- Webhook `post.publish.*` เป็น at-least-once ต้อง dedupe ด้วย `publish_id`

**กฎ UI (ความสามารถที่ไม่ใช่ ✅)**

| Capability | Status | กฎ UI | ข้อความเหตุผลที่ UI แสดง (`reason_th`) | Source |
| --- | --- | --- | --- | --- |
| Text | ❌ `not_supported` | Composer: ถ้าโพสต์ไม่มีสื่อ ให้ปลายทางนี้แสดง validation error และ disable การเลือก | TikTok ไม่รองรับโพสต์ข้อความล้วน ต้องมีวิดีโอหรือรูปภาพ | https://developers.tiktok.com/docs/en/content-posting-api-overview |
| Stories | ❌ `not_supported` | Disable ตัวเลือก Stories + tooltip | TikTok Content Posting API ไม่รองรับ Stories | https://developers.tiktok.com/docs/en/content-posting-api-overview |
| First comment | ❌ `not_supported` | Disable ช่อง First comment ของปลายทางนี้ + tooltip | TikTok Content Posting API ไม่มี endpoint สำหรับคอมเมนต์ | https://developers.tiktok.com/docs/en/content-posting-api-reference-direct-post |
| Analytics | ⚠️ `partial` | แสดงเฉพาะ metric ที่ API ให้ · metric อื่นแสดง `N/A` พร้อม tooltip (ห้ามสร้างตัวเลขจำลอง) | TikTok API ให้เฉพาะยอดวิว ไลก์ คอมเมนต์ และแชร์ ไม่มี reach, impressions หรือ watch time (จะแสดงเป็น N/A) | https://developers.tiktok.com/docs/en/tiktok-api-v2-video-query |
| Delete | ❌ `not_supported` | Disable ปุ่ม "ลบโพสต์บนแพลตฟอร์ม" + tooltip | TikTok API ไม่รองรับการลบโพสต์ ต้องลบเองในแอป TikTok | https://developers.tiktok.com/docs/en/content-posting-api-reference-cancel-url-pull |
| Edit | ❌ `not_supported` | Disable ปุ่ม "แก้ไขหลังเผยแพร่" + tooltip | TikTok API ไม่รองรับการแก้ไขโพสต์หลังเผยแพร่ | https://developers.tiktok.com/docs/en/content-posting-api-overview |
| Native schedule | ❌ `not_supported` | **ไม่ปิด** การตั้งเวลา: Dream Social scheduler เผยแพร่เอง · ซ่อนตัวเลือก "ตั้งเวลาฝั่งแพลตฟอร์ม" และแสดงเหตุผลเป็น info tooltip | TikTok ไม่มีการตั้งเวลาฝั่งแพลตฟอร์ม Dream Social จะเผยแพร่ให้เองเมื่อถึงเวลาที่ตั้งไว้ | https://developers.tiktok.com/docs/en/content-posting-api-reference-direct-post |
| Sandbox/test mode | ⚠️ `partial` | ปุ่ม "Dry run" ใช้วิธีทดสอบที่ไม่เผยแพร่สาธารณะ: `unaudited apps post SELF_ONLY only` | TikTok Sandbox ไม่รองรับโพสต์สาธารณะ ก่อนผ่าน audit โพสต์จะถูกบังคับเป็นส่วนตัว (SELF_ONLY) จึงใช้ทดสอบได้โดยไม่เผยแพร่ | https://developers.tiktok.com/docs/en/add-a-sandbox |
| App review/audit | ⚠️ `partial` | ก่อนเปิดปุ่ม "เชื่อมต่อบัญชี" ให้ตรวจ เปิดเมื่อ `tiktok.direct_post_audited (else allow draft upload / SELF_ONLY only)` · ถ้าไม่ผ่านแสดง banner เหตุผล | ต้องผ่าน App Review และ Content Posting API audit ก่อนโพสต์สาธารณะ ก่อนผ่าน audit ทุกโพสต์จะเป็นส่วนตัว และ TikTok ระบุว่าเครื่องมือที่ใช้เฉพาะบัญชีของทีมตัวเองไม่ผ่านรีวิว | https://developers.tiktok.com/docs/en/content-sharing-guidelines |
| Pricing | ❓ `unverified` | แสดงป้าย "ค่าบริการยังไม่ยืนยัน" ในหน้า Social Accounts และ API Usage | ยังไม่พบข้อมูลค่าบริการ TikTok API ในเอกสารทางการ | https://developers.tiktok.com/docs/en/content-posting-api-overview |

### 3.6 YouTube (`youtube`)

- **API:** YouTube Data API v3 + Analytics API v2
- **การส่งสื่อ:** `upload_bytes (resumable)`
- **Idempotency / ตัวระบุสำหรับ reconcile:** resumable session URI

**สรุป:** อัปโหลดวิดีโอด้วย `videos.insert` แบบ resumable, แก้ metadata (`videos.update`), ลบ (`videos.delete`), comment (`commentThreads.insert`) และตั้งเวลาเผยแพร่ native (`status.publishAt`) · ตั้งแต่ 2026-06-01 `videos.insert` แยก quota bucket = 1 unit/call, **100 uploads/วัน และ 100/นาที ต่อ project** · ตั้งแต่ 2026-11-02 ยกเลิกนโยบาย "unverified project → private only" แล้ว แต่ยังต้องผ่าน Google OAuth verification ก่อนเปิดให้ผู้ใช้ทั่วไป · text/image posts ยังเป็น pilot (GA ปี 2027)

**Rate limits**

- Video Uploads bucket: **100/วัน, 100/นาที ต่อ project** (ใช้ร่วมทุก channel ใน instance)
- อื่น ๆ รวม **10,000 units/วัน**: `videos.list`/`channels.list` 1 · `videos.update`/`videos.delete`/`commentThreads.insert`/`thumbnails.set` 50 · `captions.insert` 400 · `search.list` bucket แยก 100/วัน
- ทุก request (รวม invalid) กิน quota อย่างน้อย 1 · reset เที่ยงคืน Pacific Time

**Media requirements**

- ไม่เกิน 256 GiB (API) / 256GB หรือ 12 ชม. (Help Center) · บัญชีที่ไม่ verify ยาวไม่เกิน 15 นาที
- MIME `video/*` หรือ `application/octet-stream` · **upload bytes เท่านั้น**
- Thumbnail (`thumbnails.set`) ไม่เกิน 50MB · container/codec ที่แนะนำ **UNVERIFIED**

**Pricing:** ไม่มีค่าใช้จ่าย USD ใช้ quota ต่อ Google Cloud project ขอเพิ่มผ่าน Audit and Quota Extension Form — https://developers.google.com/youtube/v3/guides/quota_and_compliance_audits

**App review / audit**

- **Google OAuth verification** สำหรับ sensitive scopes (`youtube.upload`, `youtube.force-ssl`): แอปที่ไม่ verify จะแสดงหน้าคำเตือนและจำกัดผู้ใช้ใหม่ 100 คน · เอกสารระบุว่าบางกรณี *might require several months*
- Consent screen สถานะ **Testing** → refresh token หมดอายุใน **7 วัน** → ต้องตั้งเป็น In production
- **YouTube compliance audit** จำเป็นเฉพาะเมื่อขอ quota เกิน default

**Test strategy (ไม่โพสต์สาธารณะ)**

1. สร้าง Google Cloud project แยกสำหรับ dev
2. อัปโหลดด้วย `privacyStatus: private` **เสมอ** (ค่า default ของ API คือ public) แล้ว `videos.delete`
3. ทดสอบ `publishAt` ล่วงหน้าไกล ๆ แล้วลบก่อนถึงเวลา · เฝ้า quota 100 uploads/วัน

**Reconciliation หลัง timeout (ตรวจว่าเผยแพร่ไปแล้วหรือยัง)**

- เก็บ **resumable session URI** (header `Location`) ทันที
- หลัง timeout: `PUT {session}` ว่าง + `Content-Range: bytes */{total}` → ถ้า upload เสร็จแล้ว API คืน resource เดิม (มี video id) = idempotent ในตัว · 308 = ส่งต่อจาก byte ที่แจ้ง · 404 = session หมดอายุ
- ถ้า timeout ตอน initiation (ยังไม่มี session URI) ยังไม่มี bytes ถูกส่ง จึงเริ่มใหม่ได้ (การสร้าง resource ค้าง **UNVERIFIED**)
- ถ้าส่ง bytes ครบแต่ session URI หาย: `playlistItems.list` ของ uploads playlist แล้ว match title + `publishedAt` (การมองเห็นวิดีโอ private **UNVERIFIED**) · ข้อเสนอ: ใส่ tag `ds-<attempt-id>` ใน `snippet.tags`

**กฎ UI (ความสามารถที่ไม่ใช่ ✅)**

| Capability | Status | กฎ UI | ข้อความเหตุผลที่ UI แสดง (`reason_th`) | Source |
| --- | --- | --- | --- | --- |
| Text | ⚠️ `partial` | เปิดแบบมีเงื่อนไข: เปิดเมื่อ feature flag `youtube.posts_pilot_approved` = true · ถ้าไม่ผ่าน disable + tooltip | โพสต์ข้อความบน YouTube ผ่าน API ยังเป็น pilot เฉพาะโปรเจกต์ที่ Google อนุมัติ (มีแผน GA ปี 2027) | https://developers.google.com/youtube/v3/docs/posts |
| Image | ⚠️ `partial` | เปิดแบบมีเงื่อนไข: เปิดเมื่อ feature flag `youtube.posts_pilot_approved` = true · ถ้าไม่ผ่าน disable + tooltip | โพสต์รูปภาพบน YouTube ผ่าน API ยังเป็น pilot เฉพาะโปรเจกต์ที่ Google อนุมัติ (มีแผน GA ปี 2027) | https://developers.google.com/youtube/v3/docs/posts |
| Carousel | ❌ `not_supported` | Disable โหมดหลายรูป/carousel + tooltip | YouTube Data API ไม่รองรับโพสต์หลายรูป | https://developers.google.com/youtube/v3/docs/posts |
| Reels/short | ⚠️ `partial` | เปิดแบบมีเงื่อนไข: `route to youtube_shorts target` · ถ้าไม่ผ่าน disable + tooltip | YouTube ไม่มี API แยกสำหรับ Shorts ให้เลือกปลายทาง YouTube Shorts ซึ่งระบบจะตรวจว่าวิดีโอเป็นแนวตั้งหรือจัตุรัสและยาวไม่เกิน 3 นาที | https://support.google.com/youtube/answer/12779649?hl=en |
| Stories | ❌ `not_supported` | Disable ตัวเลือก Stories + tooltip | YouTube Data API ไม่มีฟีเจอร์ Stories | https://developers.google.com/youtube/v3/docs/videos |
| Sandbox/test mode | ⚠️ `partial` | ปุ่ม "Dry run" ใช้วิธีทดสอบที่ไม่เผยแพร่สาธารณะ: `tests must force privacyStatus=private` | YouTube ไม่มี sandbox ทดสอบโดยอัปโหลดแบบ private แล้วลบทิ้ง | https://developers.google.com/youtube/v3/docs/videos |
| App review/audit | ⚠️ `partial` | ก่อนเปิดปุ่ม "เชื่อมต่อบัญชี" ให้ตรวจ เปิดเมื่อ `google.consent_screen == in_production` · ถ้าไม่ผ่านแสดง banner เหตุผล | แอปที่ยังไม่ผ่าน Google OAuth verification จะแสดงหน้าคำเตือนและจำกัดผู้ใช้ใหม่ 100 คน ถ้าค้างสถานะ Testing ต้องเชื่อมต่อใหม่ทุก 7 วัน | https://support.google.com/cloud/answer/7454865?hl=en |

### 3.7 YouTube Shorts (`youtube_shorts`)

- **API:** YouTube Data API v3 (videos.insert)
- **การส่งสื่อ:** `upload_bytes (resumable)`
- **Idempotency / ตัวระบุสำหรับ reconcile:** resumable session URI

**สรุป:** ใช้ endpoint เดียวกับ YouTube (`videos.insert`) เพราะ **ไม่มี API flag สำหรับ Shorts** · YouTube จัดวิดีโอที่เป็น **แนวตั้งหรือจัตุรัส และยาวไม่เกิน 3 นาที** เป็น Shorts อัตโนมัติ · Shorts ที่ยาวเกิน 1 นาทีและติด copyright claim จะถูก block ทั่วโลก · `thumbnails.set` รองรับ custom thumbnail ของ Shorts แล้ว (2026-11-03) · การใส่ `#Shorts` ไม่ปรากฏในเอกสารทางการ · Dream Social แยกเป็นปลายทาง `youtube_shorts` เพื่อให้ validator ตรวจสัดส่วนและความยาวก่อนเข้าคิว (Reels ของ แบรนด์ A 1080×1920 เข้าเงื่อนไข)

**Rate limits**

- ใช้ quota ร่วมกับ YouTube: **100 uploads/วัน ต่อ project** (Shorts กับวิดีโอปกตินับรวมกัน)

**Media requirements**

- แนวตั้งหรือจัตุรัส ยาวไม่เกิน **3 นาที** (ตาม YouTube Help) · ข้อกำหนดอื่นเหมือน YouTube

**Pricing:** เหมือน YouTube (ฟรี ใช้ quota)

**App review / audit**

- เหมือน YouTube (Google OAuth verification)

**Test strategy (ไม่โพสต์สาธารณะ)**

1. เหมือน YouTube: อัปโหลด private เสมอ แล้วลบ
2. เพิ่ม unit test ของ validator: วิดีโอแนวนอน หรือยาวเกิน 180 วินาที ต้องถูกปฏิเสธก่อนเข้าคิว

**Reconciliation หลัง timeout (ตรวจว่าเผยแพร่ไปแล้วหรือยัง)**

- เหมือน YouTube (resumable session URI → playlistItems fallback)

**กฎ UI (ความสามารถที่ไม่ใช่ ✅)**

| Capability | Status | กฎ UI | ข้อความเหตุผลที่ UI แสดง (`reason_th`) | Source |
| --- | --- | --- | --- | --- |
| Text | ❌ `not_supported` | Composer: ถ้าโพสต์ไม่มีสื่อ ให้ปลายทางนี้แสดง validation error และ disable การเลือก | YouTube Shorts ต้องเป็นวิดีโอ ไม่รองรับโพสต์ข้อความ | https://developers.google.com/youtube/v3/docs/videos/insert |
| Image | ❌ `not_supported` | Disable ตัวเลือกแนบรูป + tooltip | YouTube Shorts ต้องเป็นวิดีโอ ไม่รองรับโพสต์รูปภาพ | https://developers.google.com/youtube/v3/docs/videos/insert |
| Carousel | ❌ `not_supported` | Disable โหมดหลายรูป/carousel + tooltip | YouTube Data API ไม่รองรับโพสต์หลายรูป | https://developers.google.com/youtube/v3/docs/posts |
| Reels/short | ⚠️ `partial` | เปิดแบบมีเงื่อนไข: `validate aspect (vertical/square) and duration <= 180s before queue` · ถ้าไม่ผ่าน disable + tooltip | YouTube API ไม่มี flag กำหนดว่าเป็น Shorts ระบบ YouTube จัดให้อัตโนมัติเมื่อวิดีโอเป็นแนวตั้งหรือจัตุรัสและยาวไม่เกิน 3 นาที | https://support.google.com/youtube/answer/15424877?hl=en |
| Stories | ❌ `not_supported` | Disable ตัวเลือก Stories + tooltip | YouTube Data API ไม่มีฟีเจอร์ Stories | https://developers.google.com/youtube/v3/docs/videos |
| Sandbox/test mode | ⚠️ `partial` | ปุ่ม "Dry run" ใช้วิธีทดสอบที่ไม่เผยแพร่สาธารณะ: `tests must force privacyStatus=private` | YouTube ไม่มี sandbox ทดสอบโดยอัปโหลดแบบ private แล้วลบทิ้ง | https://developers.google.com/youtube/v3/docs/videos |
| App review/audit | ⚠️ `partial` | ก่อนเปิดปุ่ม "เชื่อมต่อบัญชี" ให้ตรวจ เปิดเมื่อ `google.consent_screen == in_production` · ถ้าไม่ผ่านแสดง banner เหตุผล | แอปที่ยังไม่ผ่าน Google OAuth verification จะแสดงหน้าคำเตือนและจำกัดผู้ใช้ใหม่ 100 คน ถ้าค้างสถานะ Testing ต้องเชื่อมต่อใหม่ทุก 7 วัน | https://support.google.com/cloud/answer/7454865?hl=en |

### 3.8 LinkedIn (Company Page) (`linkedin`)

- **API:** Posts API, Linkedin-Version 202611
- **การส่งสื่อ:** `upload_bytes`
- **Idempotency / ตัวระบุสำหรับ reconcile:** none (reconcile via author finder)

**สรุป:** โพสต์ในนาม **Company Page** ใช้ Posts API (`POST /rest/posts`, author = `urn:li:organization:{id}`) ต้องได้ `w_organization_social` จาก **Community Management API** และ member ที่ authorize ต้องมี Page role `ADMINISTRATOR`/`DIRECT_SPONSORED_CONTENT_POSTER`/`CONTENT_ADMIN` · ทุก call ต้องส่ง `Linkedin-Version: 202611` และ `X-Restli-Protocol-Version: 2.0.0` (`202601` sunset 2027-01-15) · media ต้อง upload ก่อนผ่าน Images/Videos/Documents API · ไม่มี native scheduling และไม่มี private sandbox

**Rate limits**

- Daily limits reset 00:00 UTC ทั้งระดับ application และ member · ค่า Standard **ไม่เผยแพร่** (ดูใน Developer Portal)
- **Development tier:** 500 calls/app/24 ชม., 100 calls/member/24 ชม., ห้าม BATCH_GET, webhook ปิด

**Media requirements**

- Image: JPG/GIF/PNG น้อยกว่า 36,152,320 pixels, GIF ≤250 frames
- Video: MP4, 3 วินาที–30 นาที, 75KB–500MB (schema เขียน 5GB → **ขัดกัน** ใช้ 500MB), upload เป็น part 4MB
- MultiImage 2–20 รูป (organic) · Document PDF/PPT/DOC ≤100MB ≤300 หน้า
- **Upload bytes เท่านั้น** · aspect ratio **UNVERIFIED**

**Pricing:** **UNVERIFIED** — เอกสาร Marketing API/Community Management ไม่ระบุค่าธรรมเนียม ต้องตรวจ LinkedIn Marketing API Program Terms

**App review / audit**

- Development tier: ต้องเป็น **registered legal organization**, business email ที่ verify, website และ Page super admin ต้อง verify แอป
- Standard tier: ฟอร์ม + **screencast** ทุก use case + test credentials · ต้อง upgrade ภายใน 12 เดือน · ถ้าถูก reject ต้องสร้างแอปใหม่ · ระยะเวลา **UNVERIFIED**

**Test strategy (ไม่โพสต์สาธารณะ)**

1. ทดสอบ request shape/header กับ mock server ภายใน
2. ทดสอบจริงกับ Page ทดสอบ (follower ศูนย์) แล้วลบทันทีด้วย `DELETE /rest/posts/{urn}` (ยังเป็น public ชั่วครู่)
3. หลีกเลี่ยง DevTestCo เพราะ *Anyone can view shares posted to a test organization* · ติดตาม call budget ของ Development tier

**Reconciliation หลัง timeout (ตรวจว่าเผยแพร่ไปแล้วหรือยัง)**

- ไม่มี idempotency key
- `GET /rest/posts?author={orgUrn}&q=author&count=10&sortBy=CREATED&viewContext=AUTHOR` + `X-RestLi-Method: FINDER` แล้ว match commentary + `createdAt` + media URN ที่เราอัปโหลด (unique ต่อ attempt)
- โพสต์ในนามบุคคล reconcile อัตโนมัติไม่ได้ เพราะ `r_member_social` ปิดรับคำขอ → `UNKNOWN` + ให้ผู้ใช้ยืนยัน
- Delete เป็น idempotent จึงใช้ลบโพสต์ซ้ำได้อย่างปลอดภัย

**กฎ UI (ความสามารถที่ไม่ใช่ ✅)**

| Capability | Status | กฎ UI | ข้อความเหตุผลที่ UI แสดง (`reason_th`) | Source |
| --- | --- | --- | --- | --- |
| Token refresh | ⚠️ `partial` | Social Account Health: แสดงวันหมดอายุ/สถานะ และแบนเนอร์ "เชื่อมต่อใหม่" เมื่อ refresh ล้มเหลว (`NEEDS_RECONNECT`) · เปิดเมื่อ `linkedin.refresh_token_present; else remind reconnect before 60 days` | LinkedIn ให้ refresh token อัตโนมัติเฉพาะพาร์ตเนอร์ที่ได้รับอนุมัติ และต้องเชื่อมต่อใหม่อย่างน้อยปีละครั้ง | https://learn.microsoft.com/en-us/linkedin/shared/authentication/programmatic-refresh-tokens |
| Carousel | ⚠️ `partial` | เปิดแบบมีเงื่อนไข: `map carousel -> multiImage (images only)` · ถ้าไม่ผ่าน disable + tooltip | LinkedIn ไม่รองรับ carousel แบบ organic ระบบจะโพสต์เป็นหลายรูป (MultiImage 2–20 รูป) แทน | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/multiimage-post-api |
| Reels/short | ❌ `not_supported` | Disable ตัวเลือก Reels/Short สำหรับปลายทางนี้ + tooltip | LinkedIn ไม่มีรูปแบบ Reels วิดีโอจะถูกโพสต์เป็นวิดีโอปกติ | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api |
| Stories | ❌ `not_supported` | Disable ตัวเลือก Stories + tooltip | LinkedIn Posts API ไม่รองรับ Stories | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api |
| Edit | ⚠️ `partial` | เปิดแบบมีเงื่อนไข: `allow text-only edits; lock media fields` · ถ้าไม่ผ่าน disable + tooltip | LinkedIn แก้ไขได้เฉพาะข้อความและบางฟิลด์ ไม่สามารถเปลี่ยนรูปหรือวิดีโอหลังเผยแพร่ | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api |
| Native schedule | ❌ `not_supported` | **ไม่ปิด** การตั้งเวลา: Dream Social scheduler เผยแพร่เอง · ซ่อนตัวเลือก "ตั้งเวลาฝั่งแพลตฟอร์ม" และแสดงเหตุผลเป็น info tooltip | LinkedIn ไม่มีการตั้งเวลาฝั่งแพลตฟอร์ม Dream Social จะเผยแพร่ให้เองเมื่อถึงเวลาที่ตั้งไว้ | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api |
| Sandbox/test mode | ⚠️ `partial` | ปุ่ม "Dry run" ใช้วิธีทดสอบที่ไม่เผยแพร่สาธารณะ: `live tests require owner approval` | LinkedIn ไม่มี sandbox แบบส่วนตัว โพสต์ทดสอบใน test organization ทุกคนมองเห็นได้ | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/organizations |
| App review/audit | ⚠️ `partial` | ก่อนเปิดปุ่ม "เชื่อมต่อบัญชี" ให้ตรวจ เปิดเมื่อ `linkedin.cm_tier in [development, standard]` · ถ้าไม่ผ่านแสดง banner เหตุผล | ต้องได้สิทธิ์ Community Management API (นิติบุคคลที่จดทะเบียน + อีเมลธุรกิจ) ระดับ Development จำกัด 500 calls/วัน และต้องอัปเกรดเป็น Standard ภายใน 12 เดือน | https://learn.microsoft.com/en-us/linkedin/marketing/community-management-app-review |
| Pricing | ❓ `unverified` | แสดงป้าย "ค่าบริการยังไม่ยืนยัน" ในหน้า Social Accounts และ API Usage | ยังไม่พบข้อมูลค่าบริการ LinkedIn API ในเอกสารทางการ | https://learn.microsoft.com/en-us/linkedin/marketing/increasing-access |

### 3.9 Pinterest (`pinterest`)

- **API:** Pinterest API v5
- **การส่งสื่อ:** `pull_url (image_url)`, `upload_bytes (base64 / video media)`
- **Idempotency / ตัวระบุสำหรับ reconcile:** none (reconcile via board pins)

**สรุป:** Pinterest API v5 สร้าง Pin รูป (จาก URL หรือ base64), วิดีโอ (ผ่าน media upload), multi-image 2–5 รูป, ลบ Pin และอ่าน analytics · แอปใหม่ได้ **Trial access** ซึ่งทุก Pin ที่สร้างเห็นเฉพาะผู้สร้าง ต้อง upgrade เป็น **Standard** (demo video) จึงจะโพสต์สาธารณะได้ · มี sandbox ทางการแต่สร้าง video Pin ไม่ได้ · ไม่มี scheduling/comment และ Update Pin ยังเป็น beta · แอปที่ลงทะเบียนตั้งแต่ 2026-09-14 อาจได้ `403 PINNER_DATA_ACCESS_DENIED` กับบัญชีที่ไม่ใช่ business

**Rate limits**

- Trial: **1,000 req/วัน**, `org_write` 300/วัน/แอป
- Standard: 100 req/วินาที/user/แอป, `org_write` 100/นาที, `org_read` 1,000/นาที, `org_analytics` 60/นาที
- อ่าน header `x-ratelimit-*` · *All rate limits are subject to change without notice*

**Media requirements**

- Image: BMP/JPEG/PNG/TIFF/WEBP ≤20MB (web) · API base64 รับเฉพาะ JPEG/PNG · title ≤100, description ≤800, alt_text ≤500, link ≤2048
- Multi-image 2–5 รูป
- Video: MP4/M4V/MOV, H.264/H.265, **4 วินาที–5 นาที**, แนะนำ 9:16 · ขนาดไฟล์สูงสุด **UNVERIFIED** · ต้องมี cover image ที่ valid
- `image_url` ต้องเป็น public URL · วิดีโอต้อง upload

**Pricing:** **UNVERIFIED** — ไม่พบ paid tier ในเอกสาร ต้องตรวจ Pinterest Developer Terms

**App review / audit**

- Trial: login business account → verify email → Connect app → Pinterest review
- Standard: Upgrade + demo video ที่แสดง OAuth flow และ integration จริง · ไม่มี SLA (**UNVERIFIED**)

**Test strategy (ไม่โพสต์สาธารณะ)**

1. ใช้ sandbox `api-sandbox.pinterest.com` (token แยก) สำหรับ board/image Pin/delete
2. ทดสอบ video Pin บน production ด้วย Trial access (Pin เห็นเฉพาะเจ้าของ)
3. ห้ามใช้ group board · analytics ต้องทดสอบบน production

**Reconciliation หลัง timeout (ตรวจว่าเผยแพร่ไปแล้วหรือยัง)**

- ไม่มี idempotency key
- `GET /v5/boards/{board_id}/pins?page_size=25` แล้ว match `created_at ≥ attempt_started_at` + title/link/description
- ใน sandbox ต้องเดิน bookmark ต่อเพราะอาจคืนหน้าว่าง

**กฎ UI (ความสามารถที่ไม่ใช่ ✅)**

| Capability | Status | กฎ UI | ข้อความเหตุผลที่ UI แสดง (`reason_th`) | Source |
| --- | --- | --- | --- | --- |
| Text | ❌ `not_supported` | Composer: ถ้าโพสต์ไม่มีสื่อ ให้ปลายทางนี้แสดง validation error และ disable การเลือก | Pinterest ต้องมีรูปหรือวิดีโอทุก Pin ไม่รองรับโพสต์ข้อความล้วน | https://developers.pinterest.com/docs/api/v5/pins-create/ |
| Reels/short | ⚠️ `partial` | เปิดแบบมีเงื่อนไข: `map reel -> video Pin (4s–5min)` · ถ้าไม่ผ่าน disable + tooltip | Pinterest ไม่มีรูปแบบ Reels ระบบจะโพสต์เป็น video Pin (4 วินาที–5 นาที) แทน | https://developers.pinterest.com/docs/api-features/creating-boards-and-pins/ |
| Stories | ❌ `not_supported` | Disable ตัวเลือก Stories + tooltip | Pinterest API รองรับเฉพาะ Pin แบบรูปหรือวิดีโอ ไม่มี Stories | https://developers.pinterest.com/docs/api-features/creating-boards-and-pins/ |
| First comment | ❌ `not_supported` | Disable ช่อง First comment ของปลายทางนี้ + tooltip | Pinterest API ไม่มี endpoint สำหรับสร้างคอมเมนต์ | https://developers.pinterest.com/docs/api/v5/pins-analytics/ |
| Edit | ⚠️ `partial` | เปิดแบบมีเงื่อนไข: เปิดเมื่อ feature flag `pinterest.update_pin_beta` = true · ถ้าไม่ผ่าน disable + tooltip | การแก้ไข Pin ผ่าน API ยังเป็น beta และไม่เปิดให้ทุกแอป | https://developers.pinterest.com/docs/api/v5/pins-update/ |
| Native schedule | ❌ `not_supported` | **ไม่ปิด** การตั้งเวลา: Dream Social scheduler เผยแพร่เอง · ซ่อนตัวเลือก "ตั้งเวลาฝั่งแพลตฟอร์ม" และแสดงเหตุผลเป็น info tooltip | Pinterest ไม่มีการตั้งเวลา Pin แบบ organic Dream Social จะเผยแพร่ให้เองเมื่อถึงเวลาที่ตั้งไว้ | https://developers.pinterest.com/docs/api/v5/pins-create/ |
| Sandbox/test mode | ⚠️ `partial` | ปุ่ม "Dry run" ใช้วิธีทดสอบที่ไม่เผยแพร่สาธารณะ: `image tests on api-sandbox; video tests on Trial (private)` | Pinterest sandbox สร้าง video Pin ไม่ได้และไม่มีข้อมูล analytics | https://developers.pinterest.com/docs/developer-tools/sandbox/ |
| App review/audit | ⚠️ `partial` | ก่อนเปิดปุ่ม "เชื่อมต่อบัญชี" ให้ตรวจ เปิดเมื่อ `pinterest.standard_access` · ถ้าไม่ผ่านแสดง banner เหตุผล | ระดับ Trial ทุก Pin จะเห็นเฉพาะผู้สร้าง ต้องส่ง demo video เพื่ออัปเกรดเป็น Standard ก่อนโพสต์สาธารณะ | https://developers.pinterest.com/docs/key-concepts/access-tiers/ |
| Pricing | ❓ `unverified` | แสดงป้าย "ค่าบริการยังไม่ยืนยัน" ในหน้า Social Accounts และ API Usage | ยังไม่พบข้อมูลค่าบริการ Pinterest API ในเอกสารทางการ | https://developers.pinterest.com/docs/key-concepts/access-tiers/ |

### 3.10 LINE Official Account (`line_oa`)

- **API:** Messaging API (/v2/bot)
- **การส่งสื่อ:** `pull_url (HTTPS, public)`
- **Idempotency / ตัวระบุสำหรับ reconcile:** X-Line-Retry-Key (24h)

**สรุป:** ช่องทางทางการเพียงทางเดียวคือ **Messaging API** ส่งข้อความเข้าแชทของเพื่อน OA ด้วย `broadcast` (ทุกคน) หรือ `narrowcast` (กลุ่มเป้าหมาย) **ไม่ใช่การโพสต์ลง feed** · **LINE VOOM ยุติบริการแล้ว** (TH Help Center: 2026-09-28, global: 2026-09-30) จึงไม่มีทางโพสต์ VOOM ได้อีก · ใช้ channel access token (ลูกค้ากรอก Channel ID/secret) · คิดเงินตาม **จำนวนผู้รับ** · ส่งแล้ว **ลบหรือแก้ไขไม่ได้**

**Rate limits**

- broadcast/narrowcast/insight: **60 requests/ชม. ต่อ channel** · endpoint อื่นส่วนใหญ่ 2,000 rps
- 429 ทั้งกรณี rate limit และโควตาข้อความรายเดือนหมด (ข้อความจะไม่ถูกส่ง)
- Narrowcast จองโควตาเท่ากับ target reach ทั้งหมด → ใช้ `limit.upToRemainingQuota`
- Guideline ห้าม load test ผ่าน LINE Platform

**Media requirements**

- Image: `originalContentUrl` JPEG/PNG ≤10MB + `previewImageUrl` ≤1MB, HTTPS TLS 1.2+, URL ≤2,000 ตัวอักษร
- Video: mp4 ≤200MB + preview ≤1MB · ความยาวสูงสุด **UNVERIFIED**
- Text ≤5,000 ตัวอักษร (UTF-16) · ≤5 message objects ต่อ request · request body ≤2MB
- LINE **ดึงไฟล์จาก public HTTPS URL** · URL ต้องคงอยู่นานเท่าไร **UNVERIFIED** (แนะนำให้อยู่ถาวรตลอดอายุข้อความ)

**Pricing:** ไทย (ไม่รวม VAT 7%): ฟรี 0 บาท/300 ข้อความ (ส่งเพิ่มไม่ได้) · เบสิก 1,280 บาท/15,000 ข้อความ + 0.1 บาท/ข้อความเพิ่ม · โปร 1,780 บาท/35,000 ข้อความ + 0.06 บาท/ข้อความเพิ่ม · 1 ผู้รับ = 1 ข้อความ ไม่ว่าจะมีกี่ message objects · reply ไม่นับ — https://lineforbusiness.com/th/service/line-oa-features/broadcast-message , https://developers.line.biz/en/docs/messaging-api/pricing/

**App review / audit**

- ไม่มี app review สำหรับ channel ของ OA ตัวเอง · ต้องสร้าง Messaging API channel ผ่าน LINE Official Account Manager (สร้างจาก Console ไม่ได้ตั้งแต่ 2024-09-04)
- เลือก provider แล้วเปลี่ยนไม่ได้ → ให้ลูกค้าสร้าง channel ภายใต้ provider ของตัวเอง
- การเชื่อมแบบ OAuth ต้องใช้ Module channel (corporate customers only, เกณฑ์/ระยะเวลา **UNVERIFIED**)

**Test strategy (ไม่โพสต์สาธารณะ)**

1. สร้าง **LINE OA ทดสอบ** (แผนฟรี 300 ข้อความ/เดือน) ที่มีเพื่อนเฉพาะสมาชิกทีม
2. CI ใช้ `POST /v2/bot/message/validate/broadcast` ตรวจ message objects โดยไม่ส่งจริง
3. ใช้ `notificationDisabled: true` ระหว่างทดสอบ · load/integration test ใช้ mock server ของ `api.line.me`

**Reconciliation หลัง timeout (ตรวจว่าเผยแพร่ไปแล้วหรือยัง)**

- ใส่ `X-Line-Retry-Key` (UUID) **ตั้งแต่ request แรก** และเก็บ `X-Line-Request-Id` (broadcast คืน `200 {}` ไม่มี message ID)
- หลัง timeout ส่ง request เดิมเป๊ะด้วย key เดิม **ภายใน 24 ชม.**: `200` = ครั้งนี้ถูกรับ · `409` = ครั้งก่อนสำเร็จแล้ว (ใช้ `x-line-accepted-request-id`) · `429` monthly limit = ไม่ได้ส่ง
- **ห้าม retry หลัง 24 ชม.** เพราะจะส่งซ้ำ → `UNKNOWN` ให้คนตัดสิน · ไม่มี API ให้ list ข้อความที่ส่งแล้ว
- Narrowcast: poll `GET /v2/bot/message/progress/narrowcast?requestId=` จน `succeeded`/`failed` (ดูได้ 14 วัน)

**กฎ UI (ความสามารถที่ไม่ใช่ ✅)**

| Capability | Status | กฎ UI | ข้อความเหตุผลที่ UI แสดง (`reason_th`) | Source |
| --- | --- | --- | --- | --- |
| OAuth | ⚠️ `partial` | แสดงฟอร์มกรอก credentials แทนปุ่ม OAuth · `show credential form instead of OAuth button` | LINE OA ไม่มีการเชื่อมต่อแบบ OAuth สำหรับเครื่องมือภายนอก ต้องกรอก Channel ID และ Channel secret จาก LINE Official Account Manager | https://developers.line.biz/en/docs/basics/channel-access-token/ |
| Carousel | ⚠️ `partial` | เปิดแบบมีเงื่อนไข: `map carousel -> up to 5 image messages or image carousel template` · ถ้าไม่ผ่าน disable + tooltip | LINE ไม่มีโพสต์แบบอัลบั้ม ส่งได้สูงสุด 5 ข้อความต่อครั้ง หรือใช้ Template/Flex carousel | https://developers.line.biz/en/docs/messaging-api/message-types/ |
| Reels/short | ❌ `not_supported` | Disable ตัวเลือก Reels/Short สำหรับปลายทางนี้ + tooltip | LINE Messaging API ไม่มีวิดีโอสั้น และ LINE VOOM ยุติบริการแล้ว | https://help2.line.me/official_account_th/web/categoryId/20008540/3/pc?lang=en |
| Stories | ❌ `not_supported` | Disable ตัวเลือก Stories + tooltip | LINE ไม่มี Stories ผ่าน API และฟีเจอร์โพสต์บน VOOM Studio ยุติแล้ว | https://help.line.me/official_account/web/categoryId/20009226/pc |
| First comment | ❌ `not_supported` | Disable ช่อง First comment ของปลายทางนี้ + tooltip | ข้อความ LINE ไม่มีระบบคอมเมนต์ (ส่งเป็นข้อความที่ 2 ในชุดเดียวกันได้) | https://developers.line.biz/en/docs/messaging-api/sending-messages/ |
| Analytics | ⚠️ `partial` | แสดงเฉพาะ metric ที่ API ให้ · metric อื่นแสดง `N/A` พร้อม tooltip (ห้ามสร้างตัวเลขจำลอง) | สถิติ LINE มีเฉพาะ broadcast/narrowcast ค่าที่ต่ำกว่า 20 จะไม่แสดง และอัปเดตเพียง 14 วันหลังส่ง | https://developers.line.biz/en/reference/messaging-api/#get-message-event |
| Delete | ❌ `not_supported` | Disable ปุ่ม "ลบโพสต์บนแพลตฟอร์ม" + tooltip | LINE ไม่รองรับการลบหรือยกเลิกข้อความที่ส่งแล้ว กรุณาตรวจสอบก่อนส่ง | https://developers.line.biz/en/reference/messaging-api/ |
| Edit | ❌ `not_supported` | Disable ปุ่ม "แก้ไขหลังเผยแพร่" + tooltip | LINE ไม่รองรับการแก้ไขข้อความที่ส่งแล้ว | https://developers.line.biz/en/reference/messaging-api/#webhook-event-objects |
| Native schedule | ❌ `not_supported` | **ไม่ปิด** การตั้งเวลา: Dream Social scheduler เผยแพร่เอง · ซ่อนตัวเลือก "ตั้งเวลาฝั่งแพลตฟอร์ม" และแสดงเหตุผลเป็น info tooltip | LINE Messaging API ไม่มีการตั้งเวลาส่ง Dream Social จะส่งให้เองเมื่อถึงเวลาที่ตั้งไว้ | https://developers.line.biz/en/reference/messaging-api/#send-broadcast-message |
| Sandbox/test mode | ❌ `not_supported` | ปุ่ม "Dry run" ทำได้เฉพาะ validation ฝั่ง Dream Social (และ validate endpoint ถ้ามี) · การทดสอบโพสต์จริงต้องได้รับอนุญาตจากเจ้าของ (rule 18) | LINE ไม่มี sandbox ทดสอบได้ด้วย OA ทดสอบที่มีเพื่อนเฉพาะทีม และ validate endpoint ที่ไม่ส่งจริง | https://developers.line.biz/en/reference/messaging-api/#validate-message-objects-of-broadcast-message |
| Pricing | ⚠️ `partial` | แสดงค่าใช้จ่าย/โควตาโดยประมาณก่อนกดยืนยัน · `show recipients x message count and remaining quota before send` | LINE คิดค่าข้อความตามจำนวนผู้รับ (เพื่อน 1 คน = 1 ข้อความ) แผนฟรีส่งได้ 300 ข้อความ/เดือน ระบบจะแสดงจำนวนผู้รับและโควตาคงเหลือก่อนส่ง | https://lineforbusiness.com/th/service/line-oa-features/broadcast-message |

### 3.11 Google Business Profile (`google_business`)

- **API:** My Business API v4 (localPosts) + Business Profile v1 APIs
- **การส่งสื่อ:** `pull_url (sourceUrl, public)`
- **Idempotency / ตัวระบุสำหรับ reconcile:** none (reconcile via localPosts.list)

**สรุป:** โพสต์ผ่าน `accounts.locations.localPosts` (My Business API v4) รองรับ create/get/list/patch/delete และ `scheduledTime` · **ต้องขออนุมัติ API access ก่อน** (GBP verified และ active ≥60 วัน + มีเว็บไซต์; quota 0 QPM = ยังไม่อนุมัติ, 300 QPM = อนุมัติแล้ว) · **ไม่มี sandbox** · post-level insights ถูก discontinue ตั้งแต่ 2023-02-20 · Policy ระบุว่าการใช้แบบอัตโนมัติของ agency/end-client ต้องใช้ Business Profile project ของตัวเอง → ต้องตีความสำหรับ self-hosted/SaaS

**Rate limits**

- Default **300 QPM ต่อ API** (v1 และ v1alpha ใช้ร่วมกัน) · quota เฉพาะของ localPosts **UNVERIFIED**
- ขอเพิ่ม quota มักถูกปฏิเสธถ้าใช้ไม่ถึง 50% · `localPosts.list` pageSize สูงสุด 100

**Media requirements**

- Local post ใช้ได้เฉพาะ **`sourceUrl` (public URL)**
- API: รูปต้อง ≥250px ด้านสั้น และ ≥10,240 bytes · Help Center: JPG/PNG 10KB–5MB แนะนำ 720×720
- วิดีโอ (Help Center) ≤30 วินาที ≤75MB ≥720p แต่การรับวิดีโอผ่าน `localPosts.create` **UNVERIFIED**
- ความยาว `summary` สูงสุด **UNVERIFIED** · สื่ออาจใช้เวลา 24–48 ชม. กว่าจะแสดง · โพสต์เก่ากว่า 6 เดือนถูก archive ถ้าไม่มีช่วงวันที่

**Pricing:** **UNVERIFIED** — ไม่พบราคา API แต่ basic setup ระบุ *If prompted, enable billing* ต้องตรวจใน Cloud Console

**App review / audit**

- ยื่น *Application for Basic API Access* ด้วยอีเมล owner/manager ของ GBP · ระยะเวลาไม่ระบุ · Google อาจขอ demo account ภายใน 7 วัน
- OAuth consent verification ของ scope `business.manage` **UNVERIFIED**
- Policy: แจ้งลูกค้าภายใน 48 ชม. เมื่อเครื่องมือเปลี่ยนแปลงบัญชี, ให้ disconnect ได้ภายใน 7 วันทำการ, cache content ≤30 วัน

**Test strategy (ไม่โพสต์สาธารณะ)**

1. ไม่มี sandbox → ใช้ **location ทดสอบจริง** ที่ verified
2. ใช้ `scheduledTime` ไกลในอนาคตแล้ว `DELETE` (การไม่ถูกแสดงก่อนลบ **UNVERIFIED**)
3. Consent screen Testing → refresh token หมดใน 7 วัน · unit/integration ใช้ mock server

**Reconciliation หลัง timeout (ตรวจว่าเผยแพร่ไปแล้วหรือยัง)**

- ไม่มี idempotency key
- `GET .../localPosts?pageSize=100` แล้วหาโพสต์ที่ `createTime ≥ attempt_started_at − skew` + `summary` (normalize whitespace) + `media[].sourceUrl` ตรงกัน
- ไม่เจอ → รอ 1–2 นาทีแล้ว list ซ้ำก่อน retry (eventual consistency **UNVERIFIED**)
- หลังสร้างต้อง poll `GET {name}` จน `LIVE` หรือ `REJECTED` (Pub/Sub ไม่มี event สถานะโพสต์)

**กฎ UI (ความสามารถที่ไม่ใช่ ✅)**

| Capability | Status | กฎ UI | ข้อความเหตุผลที่ UI แสดง (`reason_th`) | Source |
| --- | --- | --- | --- | --- |
| Video | ❓ `unverified` | Disable จนกว่าจะทดสอบผ่าน · เปิดเมื่อ feature flag `gbp.video_post_verified` = true | ยังไม่ยืนยันว่า Google Business Profile API รับวิดีโอในโพสต์ ต้องทดสอบกับ location จริงก่อน | https://developers.google.com/my-business/reference/rest/v4/accounts.locations.media |
| Carousel | ❓ `unverified` | Disable จนกว่าจะทดสอบผ่าน · เปิดเมื่อ feature flag `gbp.multi_image_verified` = true | ยังไม่ยืนยันจำนวนรูปที่ Google Business Profile รับต่อโพสต์ ต้องทดสอบก่อน | https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts |
| Reels/short | ❌ `not_supported` | Disable ตัวเลือก Reels/Short สำหรับปลายทางนี้ + tooltip | Google Business Profile ไม่มีรูปแบบ Reels หรือวิดีโอสั้น | https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts |
| Stories | ❌ `not_supported` | Disable ตัวเลือก Stories + tooltip | Google Business Profile ไม่มี Stories | https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts |
| First comment | ❌ `not_supported` | Disable ช่อง First comment ของปลายทางนี้ + tooltip | โพสต์ Google Business Profile ไม่มีระบบคอมเมนต์ | https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts |
| Analytics | ⚠️ `partial` | แสดงเฉพาะ metric ที่ API ให้ · metric อื่นแสดง `N/A` พร้อม tooltip (ห้ามสร้างตัวเลขจำลอง) | Google ยกเลิกสถิติรายโพสต์แล้ว แสดงได้เฉพาะสถิติระดับ location (เช่น การค้นหา การโทร การขอเส้นทาง) | https://developers.google.com/my-business/content/sunset-dates |
| Sandbox/test mode | ❌ `not_supported` | ปุ่ม "Dry run" ทำได้เฉพาะ validation ฝั่ง Dream Social (และ validate endpoint ถ้ามี) · การทดสอบโพสต์จริงต้องได้รับอนุญาตจากเจ้าของ (rule 18) | Google Business Profile ไม่มี sandbox การทดสอบต้องใช้ location จริงที่ verified แล้ว | https://developers.google.com/my-business/content/basic-setup |
| App review/audit | ⚠️ `partial` | ก่อนเปิดปุ่ม "เชื่อมต่อบัญชี" ให้ตรวจ เปิดเมื่อ `gbp.api_access_approved (quota > 0)` · ถ้าไม่ผ่านแสดง banner เหตุผล | ต้องยื่นขอ Basic API Access จาก Google ก่อน (GBP ต้อง verified และ active ≥60 วัน และมีเว็บไซต์) ถ้า quota ยังเป็น 0 แปลว่ายังไม่อนุมัติ | https://developers.google.com/my-business/content/prereqs |
| Pricing | ❓ `unverified` | แสดงป้าย "ค่าบริการยังไม่ยืนยัน" ในหน้า Social Accounts และ API Usage | ยังไม่พบข้อมูลค่าบริการ Google Business Profile API ในเอกสารทางการ (Google Cloud อาจขอให้เปิด billing) | https://developers.google.com/my-business/content/basic-setup |

### 3.12 Bluesky (`bluesky`)

- **API:** AT Protocol (app.bsky.* / com.atproto.* lexicons)
- **การส่งสื่อ:** `upload_bytes`
- **Idempotency / ตัวระบุสำหรับ reconcile:** client-chosen rkey (TID) + getRecord

**สรุป:** โพสต์ = record `app.bsky.feed.post` เขียนลง repo ของผู้ใช้ด้วย `com.atproto.repo.createRecord` ได้ `uri` + `cid` · Dream Social มีผู้ใช้หลายบัญชีจึงควรใช้ **atproto OAuth** (PKCE + PAR + DPoP, client metadata URL ที่ public) และใช้ app password เป็น fallback/dev เท่านั้น · ฟรี ไม่มี app review · ทุกโพสต์เป็นสาธารณะ · ฟีเจอร์แก้ไขโพสต์เปิดในแอปเมื่อ 2026-12-17 แต่ยังไม่มีเอกสาร write API

**Rate limits**

- ต่อบัญชี: **5,000 points/ชม., 35,000/วัน** (CREATE=3, UPDATE=2, DELETE=1 → ≤1,666 creates/ชม.)
- PDS: 3,000 req/5 นาที ต่อ IP · `createSession` 30/5 นาที และ 300/วัน ต่อบัญชี

**Media requirements**

- Text: **300 graphemes / 3,000 bytes** · link/mention/hashtag ต้องทำเป็น facets ด้วย **UTF-8 byte offsets** (สำคัญกับภาษาไทย) · link card ต้องสร้าง `embed.external` เอง
- Image: ≤4 รูป, ≤2,000,000 bytes/รูป, `alt` required
- Video: mp4 ≤300,000,000 bytes (lexicon), ≤10 นาที, 1 วิดีโอ/โพสต์ · PDS blob cap 50MB → วิดีโอใหญ่ต้องผ่าน video service · บัญชีต้องยืนยันอีเมล · มี daily upload limit
- **Upload bytes เท่านั้น** · blob ที่ไม่ถูกอ้างอิงจะถูกลบในไม่กี่นาที

**Pricing:** ฟรี — ไม่พบ paid tier — https://bsky.network/docs/bluesky-api

**App review / audit**

- ไม่มี app registration/review แต่ต้องทำตาม Developer Guidelines (ห้าม automated/bulk interactions และ spam)
- ต้อง host client metadata JSON บน HTTPS ของโดเมน public (ไม่มี port, ไม่ redirect) → แต่ละ deployment ต้องมีโดเมนของตัวเอง

**Test strategy (ไม่โพสต์สาธารณะ)**

1. Self-host PDS (Docker) เป็นสภาพแวดล้อม integration test (การตั้งค่าไม่ให้ federate **UNVERIFIED**)
2. บัญชีทดสอบบน bsky.social: โพสต์แล้ว `deleteRecord` ทันที (ใช้ได้เฉพาะ smoke test)
3. Unit test การนับ grapheme และ facet byte offset ของข้อความไทยแบบ offline

**Reconciliation หลัง timeout (ตรวจว่าเผยแพร่ไปแล้วหรือยัง)**

- สร้าง `rkey` (TID) **ก่อน** request และบันทึกลง attempt
- หลัง timeout: `com.atproto.repo.getRecord?repo={did}&collection=app.bsky.feed.post&rkey={rkey}` → พบ = โพสต์แล้ว · `RecordNotFound` = retry ด้วย **rkey เดิม** (error เมื่อ rkey ซ้ำ **UNVERIFIED**)
- ทางสำรอง: `listRecords` แล้ว match `createdAt` + text

**กฎ UI (ความสามารถที่ไม่ใช่ ✅)**

| Capability | Status | กฎ UI | ข้อความเหตุผลที่ UI แสดง (`reason_th`) | Source |
| --- | --- | --- | --- | --- |
| Token lifetime | ⚠️ `partial` | Social Account Health: แสดงวันหมดอายุ/สถานะ และแบนเนอร์ "เชื่อมต่อใหม่" เมื่อ refresh ล้มเหลว (`NEEDS_RECONNECT`) · `refresh proactively; NEEDS_RECONNECT on failure` | อายุ token ของ Bluesky แต่ละ server กำหนดเอง (access token น้อยกว่า 30 นาที) ระบบจะต่ออายุอัตโนมัติและแจ้งให้เชื่อมต่อใหม่เมื่อหมดอายุ | https://atproto.com/specs/oauth |
| Reels/short | ⚠️ `partial` | เปิดแบบมีเงื่อนไข: `map reel -> embed.video` · ถ้าไม่ผ่าน disable + tooltip | Bluesky ไม่มีรูปแบบ Reels วิดีโอแนวตั้งจะถูกโพสต์เป็นวิดีโอปกติ | https://bsky.app/profile/bsky.app/post/3mtwf7gxkwc2r |
| Stories | ❌ `not_supported` | Disable ตัวเลือก Stories + tooltip | Bluesky ไม่มีฟีเจอร์ Stories | https://github.com/bluesky-social/bsky/blob/main/lexicons/app/bsky/feed/post.json |
| Analytics | ⚠️ `partial` | แสดงเฉพาะ metric ที่ API ให้ · metric อื่นแสดง `N/A` พร้อม tooltip (ห้ามสร้างตัวเลขจำลอง) | Bluesky ให้เฉพาะจำนวนไลก์ รีโพสต์ ตอบกลับ และ quote ไม่มี reach หรือ impressions | https://github.com/bluesky-social/bsky/blob/main/lexicons/app/bsky/feed/defs.json |
| Edit | ❓ `unverified` | Disable จนกว่าจะทดสอบผ่าน · เปิดเมื่อ feature flag `bluesky.edit_api_documented` = true | Bluesky เพิ่งเปิดฟีเจอร์แก้ไขโพสต์ (5 นาที, 1 ครั้ง) แต่ยังไม่มีเอกสารวิธีแก้ไขผ่าน API | https://bsky.app/profile/bsky.app/post/3n4uxvt5rns2s |
| Native schedule | ❌ `not_supported` | **ไม่ปิด** การตั้งเวลา: Dream Social scheduler เผยแพร่เอง · ซ่อนตัวเลือก "ตั้งเวลาฝั่งแพลตฟอร์ม" และแสดงเหตุผลเป็น info tooltip | Bluesky ไม่มีการตั้งเวลาฝั่งแพลตฟอร์ม Dream Social จะเผยแพร่ให้เองเมื่อถึงเวลาที่ตั้งไว้ | https://bsky.network/docs/about-bluesky-content/timestamps |
| Sandbox/test mode | ❌ `not_supported` | ปุ่ม "Dry run" ทำได้เฉพาะ validation ฝั่ง Dream Social (และ validate endpoint ถ้ามี) · การทดสอบโพสต์จริงต้องได้รับอนุญาตจากเจ้าของ (rule 18) | Bluesky ไม่มี sandbox ทุกโพสต์เป็นสาธารณะ ทดสอบได้ด้วย PDS ที่ติดตั้งเองหรือบัญชีทดสอบ | https://atproto.com/blog/federation-sandbox |

### 3.13 Mastodon (`mastodon`)

- **API:** Mastodon REST API (docs ถึง 5.0.0)
- **การส่งสื่อ:** `upload_bytes`
- **Idempotency / ตัวระบุสำหรับ reconcile:** Idempotency-Key header (1h)

**สรุป:** Federated: ผู้ใช้ต้องระบุโดเมน instance แล้ว Dream Social ลงทะเบียน app **ต่อ instance** (`POST /api/v1/apps`) ก่อนทำ OAuth · โพสต์ด้วย `POST /api/v1/statuses` รองรับ `Idempotency-Key` (เก็บ 1 ชม.) และ `scheduled_at` (≥5 นาที) · สื่ออัปโหลดแบบ async · ฟรี ไม่มี app review ส่วนกลาง · limit ต่างกันต่อ instance ต้องอ่านจาก `GET /api/v2/instance`

**Rate limits**

- Default: **300 req/5 นาที** ต่อบัญชีและต่อ IP · `POST /api/v1/media` 30/30 นาที · delete 30/30 นาที
- อ่าน header `X-RateLimit-Limit/Remaining/Reset` (instance ปรับค่าได้)

**Media requirements**

- ค่าจริงต้องอ่านจาก instance (`configuration.statuses.max_characters`, `max_media_attachments`, `media_attachments.*_limit`) · ตัวอย่างใน docs: รูป 16MB, วิดีโอ ~99MB
- คู่มือผู้ใช้: ≤4 รูป, 1 วิดีโอ/โพสต์ · ความยาววิดีโอสูงสุด **UNVERIFIED**
- **Upload bytes (multipart)** ไม่ต้องมี public URL

**Pricing:** ฟรี (open-source; ค่าใช้จ่ายขึ้นกับ instance เอง)

**App review / audit**

- ไม่มี review ส่วนกลาง · แต่ละ instance มีกฎของตัวเอง (บาง instance อาจปิด API หรือต้องอนุมัติบัญชี)
- เพิ่ม scope ต้องลงทะเบียน app ใหม่ · instance เก่ากว่า 4.3 ไม่มี PKCE/`profile` scope

**Test strategy (ไม่โพสต์สาธารณะ)**

1. รัน Mastodon instance ส่วนตัว (Docker) ใน CI/staging
2. บน instance สาธารณะใช้บัญชีทดสอบ + `visibility=direct` · ทดสอบ `scheduled_at` แล้วลบ scheduled status ก่อนถึงเวลา
3. ทดสอบส่ง `Idempotency-Key` ซ้ำต้องได้ status เดิม

**Reconciliation หลัง timeout (ตรวจว่าเผยแพร่ไปแล้วหรือยัง)**

- ภายใน 1 ชม.: ส่ง request เดิมด้วย `Idempotency-Key` เดิม → ได้ status/scheduled status เดิม ไม่สร้างซ้ำ
- เกิน 1 ชม.: `GET /api/v1/accounts/{id}/statuses?limit=40&exclude_reblogs=true` แล้ว match `created_at`, `application.name == "Dream Social"` และ text · scheduled: `GET /api/v1/scheduled_statuses` match `params.idempotency`
- หลัง scheduled status ถูกเผยแพร่ id จะเปลี่ยน ต้องหา status จริงจาก timeline หรือ streaming `update`

**กฎ UI (ความสามารถที่ไม่ใช่ ✅)**

| Capability | Status | กฎ UI | ข้อความเหตุผลที่ UI แสดง (`reason_th`) | Source |
| --- | --- | --- | --- | --- |
| Token refresh | ❌ `not_supported` | Social Account Health: แสดงวันหมดอายุ/สถานะ และแบนเนอร์ "เชื่อมต่อใหม่" เมื่อ refresh ล้มเหลว (`NEEDS_RECONNECT`) | Mastodon ไม่มี refresh token token ใช้ได้จนกว่าจะถูกเพิกถอน ถ้าใช้ไม่ได้ต้องเชื่อมต่อใหม่ | https://docs.joinmastodon.org/entities/Token/ |
| Token lifetime | ⚠️ `partial` | Social Account Health: แสดงวันหมดอายุ/สถานะ และแบนเนอร์ "เชื่อมต่อใหม่" เมื่อ refresh ล้มเหลว (`NEEDS_RECONNECT`) · `NEEDS_RECONNECT on 401` | เอกสาร Mastodon ไม่ระบุวันหมดอายุของ token (ถือว่าใช้ได้จนถูกเพิกถอน) แต่ละ instance อาจต่างกัน | https://docs.joinmastodon.org/entities/Token/ |
| Reels/short | ❌ `not_supported` | Disable ตัวเลือก Reels/Short สำหรับปลายทางนี้ + tooltip | Mastodon ไม่มีรูปแบบ Reels วิดีโอแนวตั้งจะถูกโพสต์เป็นไฟล์แนบปกติ | https://docs.joinmastodon.org/methods/statuses/ |
| Stories | ❌ `not_supported` | Disable ตัวเลือก Stories + tooltip | Mastodon ไม่มีฟีเจอร์ Stories | https://docs.joinmastodon.org/methods/statuses/ |
| Analytics | ⚠️ `partial` | แสดงเฉพาะ metric ที่ API ให้ · metric อื่นแสดง `N/A` พร้อม tooltip (ห้ามสร้างตัวเลขจำลอง) | Mastodon ให้เฉพาะจำนวนตอบกลับ boost favourite และ quote ไม่มี reach หรือ impressions | https://docs.joinmastodon.org/entities/Status/ |
| Sandbox/test mode | ⚠️ `partial` | ปุ่ม "Dry run" ใช้วิธีทดสอบที่ไม่เผยแพร่สาธารณะ: `tests use visibility=direct` | Mastodon ไม่มี sandbox ทดสอบด้วย visibility=direct บนบัญชีทดสอบ หรือ instance ที่ติดตั้งเอง | https://docs.joinmastodon.org/entities/Status/ |

### 3.14 Instagram through Buffer (`buffer_ig`)

- **API:** Buffer GraphQL API `https://api.buffer.com` (ไม่มีเลขรุ่น) · อัปโหลดไฟล์ที่ `https://uploads.buffer.com/uploads` (tus)
- **การส่งสื่อ:** `upload_bytes` (ไม่ต้องมี public URL) ≤100MB ต่อ request ไฟล์ใหญ่กว่านั้นส่งเป็นส่วน
- **Idempotency / ตัวระบุสำหรับ reconcile:** ไม่มี idempotency key · เก็บ `post_id` ที่ Buffer ตอบ ถ้าคำตอบหาย ค้นจาก channel + asset id + ข้อความที่ส่ง + เวลาสร้าง (±5 นาที) และต้องพบโพสต์เดียว ไม่ครบให้คนตัดสิน

**ที่มาของข้อมูล:** เอกสารนักพัฒนาของ Buffer (อ่านเมื่อ 2027-01-01) ไม่ได้อยู่ในงานวิจัยชุด 2026-12-21 และ **ยังไม่เคยลองกับ key จริง** หัวข้อนี้ไม่อยู่ในตาราง §2 และบล็อก §4 ให้ดู capability จริงที่ `internal/social/capabilities.yaml`

**สรุป:** ช่องทางแยกจาก `instagram` (เครือข่ายเดียวกัน) เชื่อมด้วย personal API key ที่ผู้ใช้สร้างเอง · สิทธิ์ `account:read`, `posts:read`, `posts:write`, `assets:read`, `assets:write` (key ที่สร้างก่อน 2026-12-03 ไม่มีสอง scope หลัง) · เฉพาะ channel Instagram แบบ business/creator (บัญชีส่วนตัวทำได้แค่ reminder จึงแสดงตอนเชื่อมแต่เลือกไม่ได้) · `createPost` ใช้ `mode: shareNow`, `schedulingType: automatic` (Dream Social เป็นผู้นัดเวลา)

**Rate limits** (ใช้ร่วมกันทุก key; Free / Essentials / Team)

- 15 นาที 150 / 450 / 1,500 · 24 ชม. 600 / 1,800 / 6,000
- 30 วัน: ต่อ channel 1,000 / 3,000 / 10,000 สูงสุด 3,000 / 30,000 / 100,000
- อัปโหลด 30 ครั้ง/นาที 300 ครั้ง/ชม. · ไฟล์ที่ไม่มีโพสต์ใช้ถูกลบใน 7 วัน
- Instagram จำกัดต่อวันตาม `dailyPostingLimits`

**Media requirements:** ใช้กฎของ Instagram · caption ≤2,200 นับแบบ UTF-16 และการขึ้นบรรทัดใหม่นับ 2 · วิดีโอเดี่ยวเผยแพร่เป็น reel (`shouldShareToFeed`) · story ไม่มี caption

**สิ่งที่ไม่รองรับ:** first comment (แพ็กเกจ Free ไม่มี และ API ไม่บอกว่าขึ้นแล้วหรือไม่), analytics, แก้ไข, ลบ, โพสต์ข้อความล้วน, ภาพปกวิดีโอ

**สถานะของโพสต์:** `sent` + `automatic` + `notificationStatus` ว่าง = เผยแพร่แล้ว · `error` = ล้มเหลว · `draft` / `needs_approval` / reminder = UNKNOWN (ยังอาจออกได้ ให้คนจัดการที่ Buffer)

**App review / audit:** ไม่มี (ใช้ key ของบัญชีตัวเอง)

**Test strategy (ไม่โพสต์สาธารณะ):** fake server ในเทส · การลองจริงครั้งแรกใช้บัญชี Instagram ทดสอบ และให้เจ้าของเป็นผู้ทำ

**UNVERIFIED:** ลำดับการตรวจสิทธิ์กับ input ของ Buffer · `shareNow` เมื่อคิวถูกพัก · อายุของ key

Source: https://developers.buffer.com/guides/authentication.md · https://developers.buffer.com/guides/api-limits.md · https://developers.buffer.com/guides/posts-and-scheduling.md · https://developers.buffer.com/guides/hosting-media.md

## 4. Machine-readable capabilities (capabilities.yaml)

บล็อกด้านล่างคือเนื้อหาที่จะคัดลอกไปเป็น `internal/social/capabilities.yaml` เพื่อขับทั้ง backend validator (ตรวจก่อนสร้างคิว) และ UI (disable + tooltip)

- ทุกความสามารถมี `status`, `source` และ `reason_th` (บังคับเมื่อไม่ใช่ `supported`)
- `enable_when.feature_flag` = flag ที่เจ้าของเปิดหลังทดสอบจริงผ่าน (ค่าเริ่มต้น `false`) · `enable_when.account` = เงื่อนไขต่อบัญชีที่เก็บใน `social_accounts` (เช่น access tier, login type)
- `ui_hint` = กฎการแสดงผลเพิ่มเติม · `note` = คำอธิบายสั้นสำหรับ developer
- ตรวจ parse แล้วด้วย Ruby `YAML.safe_load` (13 platforms × 18 capabilities = 234 รายการ, ทุกรายการที่ไม่ใช่ `supported` มี `reason_th`, ทุก `source` เป็น https)
- **(ข้อเสนอ)** กฎการ resolve ใน backend: `effective = status == supported || (status in [partial, unverified] && enable_when ผ่านทั้งหมด)` · ถ้าไม่ผ่านต้องปฏิเสธทั้งที่ UI และที่ API/MCP (ห้ามพึ่ง UI อย่างเดียว)

```yaml
# file: internal/social/capabilities.yaml
# generated from docs/SOCIAL_API_MATRIX.md — verified_at 2026-12-21 (Asia/Bangkok)
# status: supported | partial | not_supported | unverified
# reason_th: required unless status == supported (shown verbatim in UI tooltip/banner)
# enable_when (optional): conditions that must hold before UI/backend enables a partial/unverified capability
#   feature_flag: owner-controlled flag flipped only after a real test passes
#   account: expression over per-account flags stored on social_accounts
# ui_hint (optional): extra rendering rule for the frontend
schema_version: 1
verified_at: "2026-12-21"
status_values: [supported, partial, not_supported, unverified]
capability_keys: [oauth, token_refresh, token_lifetime, account_validation, text, image, video, carousel, reels_short, stories, first_comment, analytics, delete, edit, native_schedule, sandbox_test_mode, app_review, pricing]
platforms:
  facebook:
    display_name: "Facebook Pages"
    api_version: "Graph API v27.0"
    media_delivery: ["pull_url", "upload_bytes"]
    idempotency: "none (reconcile via /feed + application.id)"
    capabilities:
      oauth:
        status: supported
        source: "https://developers.facebook.com/documentation/facebook-login/guides/advanced/manual-flow"
        note: "FB Login → Page token"
      token_refresh:
        status: partial
        reason_th: "Facebook ไม่มี refresh token ระบบจะแลกเป็น long-lived token ให้ ถ้า token ถูกยกเลิก (เช่น เปลี่ยนรหัสผ่านหรือถอดสิทธิ์ Page) ต้องเชื่อมต่อใหม่"
        source: "https://developers.facebook.com/documentation/facebook-login/guides/access-tokens/get-long-lived"
        note: "แลก long-lived"
        ui_hint: "show reconnect when debug_token invalid"
      token_lifetime:
        status: supported
        source: "https://developers.facebook.com/documentation/facebook-login/guides/access-tokens/get-long-lived"
        note: "Page token ไม่หมดอายุ*"
      account_validation:
        status: supported
        source: "https://developers.facebook.com/documentation/pages-api/getting-started"
        note: "/me/accounts + tasks"
      text:
        status: supported
        source: "https://developers.facebook.com/documentation/pages-api/posts"
        note: "/feed"
      image:
        status: supported
        source: "https://developers.facebook.com/docs/graph-api/reference/page/photos/"
        note: "url/multipart ≤10MB"
      video:
        status: supported
        source: "https://developers.facebook.com/documentation/video-api/guides/publishing"
        note: "resumable"
      carousel:
        status: supported
        source: "https://developers.facebook.com/docs/graph-api/reference/page/feed/"
        note: "multi-photo"
      reels_short:
        status: supported
        source: "https://developers.facebook.com/documentation/video-api/guides/reels-publishing"
        note: "30/24h"
      stories:
        status: supported
        source: "https://developers.facebook.com/documentation/video-api/page-stories-api"
        note: "photo+video ≤60s"
      first_comment:
        status: supported
        source: "https://developers.facebook.com/documentation/pages-api/comments-mentions"
      analytics:
        status: partial
        reason_th: "Facebook ยกเลิก metric หลายตัวแล้ว (เช่น impressions) ค่าที่ API ไม่ให้จะแสดงเป็น N/A"
        source: "https://developers.facebook.com/documentation/pages-api/platforminsights/page/deprecated-metrics"
        note: "metric ถูกยกเลิกบางตัว"
        ui_hint: "render unsupported metrics as N/A"
      delete:
        status: partial
        reason_th: "เอกสาร Facebook ขัดกันว่าทุกแอปลบโพสต์ผ่าน API ได้หรือไม่ ปุ่มนี้จะเปิดหลังทดสอบกับแอปจริงผ่านแล้ว"
        source: "https://developers.facebook.com/docs/graph-api/reference/page-post/"
        note: "เอกสารขัดกัน"
        enable_when:
          feature_flag: "facebook.delete_verified"
      edit:
        status: supported
        source: "https://developers.facebook.com/documentation/pages-api/posts"
        note: "เฉพาะโพสต์ที่แอปสร้าง"
      native_schedule:
        status: supported
        source: "https://developers.facebook.com/docs/graph-api/reference/page/feed/"
        note: "10 นาที–30/75 วัน"
      sandbox_test_mode:
        status: partial
        reason_th: "Facebook ไม่มี sandbox ทดสอบได้ด้วย Page ที่ยังไม่เผยแพร่หรือโพสต์แบบ unpublished ในโหมด Development"
        source: "https://developers.facebook.com/documentation/development/build-and-test/app-modes"
        note: "unpublished Page"
        ui_hint: "test via unpublished Page + Development mode"
      app_review:
        status: partial
        reason_th: "บัญชีที่ไม่มี role บนแอปต้องผ่าน App Review และ Business Verification ก่อน (บัญชีของทีมเจ้าของแอปใช้ Standard Access ได้ทันที)"
        source: "https://developers.facebook.com/documentation/resp-plat-initiatives/individual-processes/app-review"
        note: "role users ไม่ต้อง"
        enable_when:
          account: "meta.access_level == advanced OR user has app role"
      pricing:
        status: supported
        source: "https://developers.facebook.com/terms/"
        note: "ฟรี*"
  instagram:
    display_name: "Instagram Business/Creator"
    api_version: "Instagram Platform (Graph API v27.0)"
    media_delivery: ["pull_url", "upload_bytes (rupload, FLB only)"]
    idempotency: "container ID (reconcile; do not re-publish when PUBLISHED)"
    capabilities:
      oauth:
        status: supported
        source: "https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-unified-login/get-started"
        note: "Unified / IG Login"
      token_refresh:
        status: supported
        source: "https://developers.facebook.com/documentation/instagram-platform/reference/refresh_access_token"
        note: "ig_refresh_token / BISU"
      token_lifetime:
        status: supported
        source: "https://developers.facebook.com/documentation/instagram-platform/overview"
        note: "60 วัน / SUAT ตาม config"
      account_validation:
        status: supported
        source: "https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-instagram-login/get-started"
        note: "account_type"
      text:
        status: not_supported
        reason_th: "Instagram ต้องมีรูปหรือวิดีโอทุกโพสต์ ไม่รองรับโพสต์ข้อความล้วน"
        source: "https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/media"
        note: "ต้องมีสื่อ"
      image:
        status: supported
        source: "https://developers.facebook.com/documentation/instagram-platform/content-publishing"
        note: "JPEG ≤8MB"
      video:
        status: supported
        source: "https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/media"
        note: "เผยแพร่เป็น Reels"
      carousel:
        status: supported
        source: "https://developers.facebook.com/documentation/instagram-platform/content-publishing"
        note: "≤20 (เอกสารขัด 10)"
      reels_short:
        status: supported
        source: "https://developers.facebook.com/documentation/instagram-platform/content-publishing"
        note: "3s–15 นาที"
      stories:
        status: partial
        reason_th: "Stories ผ่าน API ใช้ได้กับบัญชี Business (บัญชี Creator ยังไม่ยืนยัน) และใส่สติกเกอร์ลิงก์ โพล หรือโลเคชันไม่ได้"
        source: "https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/media"
        note: "Business เท่านั้น*"
        enable_when:
          account: "instagram.account_type == BUSINESS"
      first_comment:
        status: supported
        source: "https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-media/comments"
      analytics:
        status: supported
        source: "https://developers.facebook.com/documentation/instagram-platform/insights"
        note: "บาง metric ต้อง ≥100 followers"
      delete:
        status: partial
        reason_th: "ลบโพสต์ Instagram ผ่าน API ได้เฉพาะบัญชีที่เชื่อมด้วย Facebook Login และให้สิทธิ์ instagram_manage_contents"
        source: "https://developers.facebook.com/documentation/instagram-platform/reference/instagram-media"
        note: "FB Login เท่านั้น"
        enable_when:
          account: "instagram.login_type == facebook_login AND scope instagram_manage_contents"
      edit:
        status: not_supported
        reason_th: "Instagram API ไม่รองรับการแก้ไขแคปชันหรือสื่อหลังเผยแพร่ (ทำได้เพียงเปิด/ปิดคอมเมนต์)"
        source: "https://developers.facebook.com/documentation/instagram-platform/reference/instagram-media"
        note: "comment on/off เท่านั้น"
      native_schedule:
        status: not_supported
        reason_th: "Instagram ไม่มีการตั้งเวลาฝั่งแพลตฟอร์ม Dream Social จะเผยแพร่ให้เองเมื่อถึงเวลาที่ตั้งไว้"
        source: "https://developers.facebook.com/documentation/instagram-platform/content-publishing"
        note: "Dream Social ตั้งเวลาเอง"
      sandbox_test_mode:
        status: partial
        reason_th: "Instagram ไม่มี sandbox ทดสอบได้โดยสร้าง media container แล้วไม่สั่ง publish หรือใช้บัญชี Instagram Tester"
        source: "https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-unified-login/get-started"
        note: "container dry-run"
        ui_hint: "dry-run = create container without media_publish"
      app_review:
        status: partial
        reason_th: "การเชื่อมบัญชีภายนอกต้องผ่าน App Review และ Business Verification (Advanced Access) บัญชีของธุรกิจเจ้าของแอปใช้ Standard Access ได้"
        source: "https://developers.facebook.com/documentation/instagram-platform/app-review"
        note: "Advanced ต้องรีวิว"
        enable_when:
          account: "meta.access_level == advanced OR account owned by app business"
      pricing:
        status: supported
        source: "https://developers.facebook.com/terms/"
        note: "ฟรี*"
  threads:
    display_name: "Threads"
    api_version: "Threads API v1.0 (graph.threads.com)"
    media_delivery: ["pull_url"]
    idempotency: "creation_id (threads_publish ซ้ำได้อย่างปลอดภัย)"
    capabilities:
      oauth:
        status: supported
        source: "https://developers.facebook.com/documentation/threads/get-started/get-access-tokens-and-permissions"
        note: "Threads App ID แยก"
      token_refresh:
        status: supported
        source: "https://developers.facebook.com/documentation/threads/get-started/long-lived-tokens"
        note: "th_refresh_token"
      token_lifetime:
        status: supported
        source: "https://developers.facebook.com/documentation/threads/get-started/long-lived-tokens"
        note: "60 วัน; grant 90 วัน*"
      account_validation:
        status: supported
        source: "https://developers.facebook.com/documentation/threads/reference/user"
        note: "/me + debug_token"
      text:
        status: supported
        source: "https://developers.facebook.com/documentation/threads/posts"
        note: "500 ตัวอักษร"
      image:
        status: supported
        source: "https://developers.facebook.com/documentation/threads/posts"
        note: "JPEG/PNG ≤8MB"
      video:
        status: supported
        source: "https://developers.facebook.com/documentation/threads/posts"
        note: "≤5 นาที ≤1GB"
      carousel:
        status: supported
        source: "https://developers.facebook.com/documentation/threads/posts"
        note: "2–20"
      reels_short:
        status: not_supported
        reason_th: "Threads ไม่มีรูปแบบ Reels วิดีโอจะถูกโพสต์เป็นโพสต์วิดีโอปกติ"
        source: "https://developers.facebook.com/documentation/threads/overview"
        note: "ไม่มี"
      stories:
        status: partial
        reason_th: "Threads ไม่มี Stories ทำได้เพียงแชร์โพสต์ต่อไปยัง Instagram Story (ต้องได้สิทธิ์ threads_share_to_instagram)"
        source: "https://developers.facebook.com/documentation/threads/create-posts/share-to-ig-stories"
        note: "แชร์ไป IG Story"
        enable_when:
          account: "threads.scope includes threads_share_to_instagram"
      first_comment:
        status: supported
        source: "https://developers.facebook.com/documentation/threads/retrieve-and-manage-replies/create-replies"
        note: "reply ตัวเอง"
      analytics:
        status: supported
        source: "https://developers.facebook.com/documentation/threads/insights"
      delete:
        status: supported
        source: "https://developers.facebook.com/documentation/threads/posts/delete-posts"
        note: "100/24h"
      edit:
        status: not_supported
        reason_th: "Threads API ไม่รองรับการแก้ไขโพสต์หลังเผยแพร่"
        source: "https://developers.facebook.com/documentation/threads/reference/publishing"
        note: "ไม่มี"
      native_schedule:
        status: not_supported
        reason_th: "Threads ไม่มีการตั้งเวลาฝั่งแพลตฟอร์ม Dream Social จะเผยแพร่ให้เองเมื่อถึงเวลาที่ตั้งไว้"
        source: "https://developers.facebook.com/documentation/threads/reference/publishing"
        note: "Dream Social ตั้งเวลาเอง"
      sandbox_test_mode:
        status: partial
        reason_th: "Threads ไม่มี sandbox ทดสอบได้ด้วย container ที่ไม่สั่ง publish, ghost post หรือบัญชี Threads Tester"
        source: "https://developers.facebook.com/documentation/threads/get-started"
        note: "dry-run/ghost post"
        ui_hint: "dry-run = create container without threads_publish"
      app_review:
        status: partial
        reason_th: "ผู้ใช้ที่ไม่ใช่ Threads Tester ต้องรอให้แอปผ่าน App Review และ Business Verification"
        source: "https://developers.facebook.com/documentation/threads/get-started"
        note: "Tester ไม่ต้อง"
        enable_when:
          account: "meta.threads_access_level == advanced OR user is Threads Tester"
      pricing:
        status: supported
        source: "https://developers.facebook.com/terms/"
        note: "ฟรี*"
  x:
    display_name: "X (Twitter)"
    api_version: "X API v2 (OpenAPI 2.175)"
    media_delivery: ["upload_bytes"]
    idempotency: "Idempotency-Key header (best-effort, 24h, เฉพาะเมื่อเปิดให้แอป)"
    capabilities:
      oauth:
        status: supported
        source: "https://docs.x.com/resources/fundamentals/authentication/oauth-2-0/authorization-code"
        note: "OAuth2 PKCE"
      token_refresh:
        status: supported
        source: "https://docs.x.com/resources/fundamentals/authentication/oauth-2-0/authorization-code"
        note: "rotating, ต้อง lock"
      token_lifetime:
        status: supported
        source: "https://docs.x.com/fundamentals/authentication/oauth-2-0/oauth-1-0a-token-exchange"
        note: "2 ชม. / ~6 เดือน"
      account_validation:
        status: supported
        source: "https://docs.x.com/x-api/users/get-my-user"
        note: "/2/users/me"
      text:
        status: supported
        source: "https://docs.x.com/x-api/posts/create-post"
        note: "280 ตัวอักษร*"
      image:
        status: supported
        source: "https://docs.x.com/x-api/media/introduction"
        note: "≤5MB"
      video:
        status: supported
        source: "https://docs.x.com/x-api/media/quickstart/media-upload-chunked"
        note: "chunked"
      carousel:
        status: supported
        source: "https://docs.x.com/x-api/media/introduction"
        note: "≤20 รูป*"
      reels_short:
        status: not_supported
        reason_th: "X ไม่มีรูปแบบวิดีโอสั้นแยก วิดีโอจะถูกโพสต์เป็นวิดีโอปกติ"
        source: "https://docs.x.com/x-api/media/introduction"
        note: "ไม่มี"
      stories:
        status: not_supported
        reason_th: "X API ไม่มีฟีเจอร์ Stories"
        source: "https://docs.x.com/x-api/introduction"
        note: "ไม่มี"
      first_comment:
        status: partial
        reason_th: "X API แบบ self-serve ตอบกลับได้เฉพาะเมื่อเจ้าของโพสต์ต้นทาง mention บัญชีเรา และยังไม่ได้ทดสอบว่าตอบโพสต์ของตัวเองได้หรือไม่"
        source: "https://docs.x.com/x-api/posts/manage-tweets/integrate"
        note: "summon rule"
        enable_when:
          feature_flag: "x.self_reply_verified"
      analytics:
        status: supported
        source: "https://docs.x.com/x-api/posts/get-post-analytics"
        note: "ค่าใช้จ่าย UNVERIFIED"
      delete:
        status: supported
        source: "https://docs.x.com/x-api/posts/delete-post"
        note: "$0.010/ครั้ง"
      edit:
        status: partial
        reason_th: "แก้ไขโพสต์ X ได้เฉพาะบัญชี X Premium ภายใน 30 นาทีหลังโพสต์ และการแก้ไขแต่ละครั้งจะได้ post ID ใหม่"
        source: "https://docs.x.com/x-api/fundamentals/edit-posts"
        note: "Premium ≤30 นาที"
        enable_when:
          account: "x.premium AND now - published_at <= 30m"
      native_schedule:
        status: not_supported
        reason_th: "X API ไม่มีการตั้งเวลาโพสต์แบบ organic Dream Social จะเผยแพร่ให้เองเมื่อถึงเวลาที่ตั้งไว้"
        source: "https://docs.x.com/x-ads-api/creatives/reference"
        note: "Dream Social ตั้งเวลาเอง"
      sandbox_test_mode:
        status: partial
        reason_th: "X ไม่มี sandbox สำหรับโพสต์จริง ทดสอบได้ด้วย API Playground (mock) หรือบัญชีทดสอบแบบ protected ซึ่งมีค่าใช้จ่ายต่อครั้ง"
        source: "https://docs.x.com/tools/playground"
        note: "Playground mock"
        ui_hint: "CI uses local playground; live test needs owner approval (costs credits)"
      app_review:
        status: supported
        source: "https://docs.x.com/x-api/getting-started/getting-access"
        note: "ไม่มีรีวิว"
      pricing:
        status: partial
        reason_th: "X API คิดเงินตามการใช้งาน: สร้างโพสต์ $0.015 และโพสต์ที่มีลิงก์ $0.200 ต่อครั้ง ระบบจะแสดงค่าใช้จ่ายโดยประมาณก่อนโพสต์"
        source: "https://docs.x.com/x-api/getting-started/pricing"
        note: "$0.015 / $0.20 มีลิงก์"
        ui_hint: "show estimated cost in composer; block when credits depleted"
  tiktok:
    display_name: "TikTok"
    api_version: "Content Posting API (open.tiktokapis.com/v2)"
    media_delivery: ["upload_bytes (FILE_UPLOAD)", "pull_url (verified domain, no redirect)"]
    idempotency: "none; publish_id หลัง init"
    capabilities:
      oauth:
        status: supported
        source: "https://developers.tiktok.com/docs/en/login-kit-web"
        note: "Login Kit"
      token_refresh:
        status: supported
        source: "https://developers.tiktok.com/docs/en/oauth-user-access-token-management"
        note: "rotating, ต้อง lock"
      token_lifetime:
        status: supported
        source: "https://developers.tiktok.com/docs/en/oauth-user-access-token-management"
        note: "2 ชม. / 180 วัน"
      account_validation:
        status: supported
        source: "https://developers.tiktok.com/docs/en/content-posting-api-reference-query-creator-info"
        note: "creator_info"
      text:
        status: not_supported
        reason_th: "TikTok ไม่รองรับโพสต์ข้อความล้วน ต้องมีวิดีโอหรือรูปภาพ"
        source: "https://developers.tiktok.com/docs/en/content-posting-api-overview"
        note: "ต้องมีสื่อ"
      image:
        status: supported
        source: "https://developers.tiktok.com/docs/en/content-posting-api-reference-photo-post"
        note: "URL โดเมนที่ verify"
      video:
        status: supported
        source: "https://developers.tiktok.com/docs/en/content-posting-api-reference-direct-post"
      carousel:
        status: supported
        source: "https://developers.tiktok.com/docs/en/content-posting-api-reference-photo-post"
        note: "≤35 รูป"
      reels_short:
        status: supported
        source: "https://developers.tiktok.com/docs/en/content-posting-api-media-requirements"
        note: "3/5/10 นาทีตาม creator"
      stories:
        status: not_supported
        reason_th: "TikTok Content Posting API ไม่รองรับ Stories"
        source: "https://developers.tiktok.com/docs/en/content-posting-api-overview"
        note: "ไม่มี"
      first_comment:
        status: not_supported
        reason_th: "TikTok Content Posting API ไม่มี endpoint สำหรับคอมเมนต์"
        source: "https://developers.tiktok.com/docs/en/content-posting-api-reference-direct-post"
        note: "ไม่มี"
      analytics:
        status: partial
        reason_th: "TikTok API ให้เฉพาะยอดวิว ไลก์ คอมเมนต์ และแชร์ ไม่มี reach, impressions หรือ watch time (จะแสดงเป็น N/A)"
        source: "https://developers.tiktok.com/docs/en/tiktok-api-v2-video-query"
        note: "views/likes/comments/shares"
        ui_hint: "render missing metrics as N/A"
      delete:
        status: not_supported
        reason_th: "TikTok API ไม่รองรับการลบโพสต์ ต้องลบเองในแอป TikTok"
        source: "https://developers.tiktok.com/docs/en/content-posting-api-reference-cancel-url-pull"
        note: "ไม่มี"
      edit:
        status: not_supported
        reason_th: "TikTok API ไม่รองรับการแก้ไขโพสต์หลังเผยแพร่"
        source: "https://developers.tiktok.com/docs/en/content-posting-api-overview"
        note: "ไม่มี"
      native_schedule:
        status: not_supported
        reason_th: "TikTok ไม่มีการตั้งเวลาฝั่งแพลตฟอร์ม Dream Social จะเผยแพร่ให้เองเมื่อถึงเวลาที่ตั้งไว้"
        source: "https://developers.tiktok.com/docs/en/content-posting-api-reference-direct-post"
        note: "Dream Social ตั้งเวลาเอง"
      sandbox_test_mode:
        status: partial
        reason_th: "TikTok Sandbox ไม่รองรับโพสต์สาธารณะ ก่อนผ่าน audit โพสต์จะถูกบังคับเป็นส่วนตัว (SELF_ONLY) จึงใช้ทดสอบได้โดยไม่เผยแพร่"
        source: "https://developers.tiktok.com/docs/en/add-a-sandbox"
        note: "SELF_ONLY"
        ui_hint: "unaudited apps post SELF_ONLY only"
      app_review:
        status: partial
        reason_th: "ต้องผ่าน App Review และ Content Posting API audit ก่อนโพสต์สาธารณะ ก่อนผ่าน audit ทุกโพสต์จะเป็นส่วนตัว และ TikTok ระบุว่าเครื่องมือที่ใช้เฉพาะบัญชีของทีมตัวเองไม่ผ่านรีวิว"
        source: "https://developers.tiktok.com/docs/en/content-sharing-guidelines"
        note: "review + audit (blocker)"
        enable_when:
          account: "tiktok.direct_post_audited (else allow draft upload / SELF_ONLY only)"
      pricing:
        status: unverified
        reason_th: "ยังไม่พบข้อมูลค่าบริการ TikTok API ในเอกสารทางการ"
        source: "https://developers.tiktok.com/docs/en/content-posting-api-overview"
        note: "ไม่พบข้อมูล"
  youtube:
    display_name: "YouTube"
    api_version: "YouTube Data API v3 + Analytics API v2"
    media_delivery: ["upload_bytes (resumable)"]
    idempotency: "resumable session URI"
    capabilities:
      oauth:
        status: supported
        source: "https://developers.google.com/youtube/v3/guides/auth/server-side-web-apps"
        note: "Google OAuth"
      token_refresh:
        status: supported
        source: "https://developers.google.com/youtube/v3/guides/auth/server-side-web-apps"
        note: "refresh token"
      token_lifetime:
        status: supported
        source: "https://developers.google.com/identity/protocols/oauth2"
        note: "~1 ชม. / ไม่หมดอายุ* (Testing 7 วัน)"
      account_validation:
        status: supported
        source: "https://developers.google.com/youtube/v3/docs/channels/list"
        note: "channels.list mine"
      text:
        status: partial
        reason_th: "โพสต์ข้อความบน YouTube ผ่าน API ยังเป็น pilot เฉพาะโปรเจกต์ที่ Google อนุมัติ (มีแผน GA ปี 2027)"
        source: "https://developers.google.com/youtube/v3/docs/posts"
        note: "pilot เท่านั้น"
        enable_when:
          feature_flag: "youtube.posts_pilot_approved"
      image:
        status: partial
        reason_th: "โพสต์รูปภาพบน YouTube ผ่าน API ยังเป็น pilot เฉพาะโปรเจกต์ที่ Google อนุมัติ (มีแผน GA ปี 2027)"
        source: "https://developers.google.com/youtube/v3/docs/posts"
        note: "pilot เท่านั้น"
        enable_when:
          feature_flag: "youtube.posts_pilot_approved"
      video:
        status: supported
        source: "https://developers.google.com/youtube/v3/docs/videos/insert"
        note: "resumable ≤256GiB"
      carousel:
        status: not_supported
        reason_th: "YouTube Data API ไม่รองรับโพสต์หลายรูป"
        source: "https://developers.google.com/youtube/v3/docs/posts"
        note: "ไม่มี"
      reels_short:
        status: partial
        reason_th: "YouTube ไม่มี API แยกสำหรับ Shorts ให้เลือกปลายทาง YouTube Shorts ซึ่งระบบจะตรวจว่าวิดีโอเป็นแนวตั้งหรือจัตุรัสและยาวไม่เกิน 3 นาที"
        source: "https://support.google.com/youtube/answer/12779649?hl=en"
        note: "ใช้ปลายทาง Shorts"
        ui_hint: "route to youtube_shorts target"
      stories:
        status: not_supported
        reason_th: "YouTube Data API ไม่มีฟีเจอร์ Stories"
        source: "https://developers.google.com/youtube/v3/docs/videos"
        note: "ไม่มี"
      first_comment:
        status: supported
        source: "https://developers.google.com/youtube/v3/docs/commentThreads/insert"
        note: "50 units"
      analytics:
        status: supported
        source: "https://developers.google.com/youtube/analytics/reference/reports/query"
        note: "Analytics API v2"
      delete:
        status: supported
        source: "https://developers.google.com/youtube/v3/docs/videos/delete"
        note: "50 units"
      edit:
        status: supported
        source: "https://developers.google.com/youtube/v3/docs/videos/update"
        note: "overwrite ทั้ง part"
      native_schedule:
        status: supported
        source: "https://developers.google.com/youtube/v3/docs/videos"
        note: "publishAt"
      sandbox_test_mode:
        status: partial
        reason_th: "YouTube ไม่มี sandbox ทดสอบโดยอัปโหลดแบบ private แล้วลบทิ้ง"
        source: "https://developers.google.com/youtube/v3/docs/videos"
        note: "private upload"
        ui_hint: "tests must force privacyStatus=private"
      app_review:
        status: partial
        reason_th: "แอปที่ยังไม่ผ่าน Google OAuth verification จะแสดงหน้าคำเตือนและจำกัดผู้ใช้ใหม่ 100 คน ถ้าค้างสถานะ Testing ต้องเชื่อมต่อใหม่ทุก 7 วัน"
        source: "https://support.google.com/cloud/answer/7454865?hl=en"
        note: "OAuth verification"
        enable_when:
          account: "google.consent_screen == in_production"
      pricing:
        status: supported
        source: "https://developers.google.com/youtube/v3/guides/quota_and_compliance_audits"
        note: "ฟรี (quota)"
  youtube_shorts:
    display_name: "YouTube Shorts"
    api_version: "YouTube Data API v3 (videos.insert)"
    media_delivery: ["upload_bytes (resumable)"]
    idempotency: "resumable session URI"
    capabilities:
      oauth:
        status: supported
        source: "https://developers.google.com/youtube/v3/guides/auth/server-side-web-apps"
        note: "Google OAuth"
      token_refresh:
        status: supported
        source: "https://developers.google.com/youtube/v3/guides/auth/server-side-web-apps"
        note: "refresh token"
      token_lifetime:
        status: supported
        source: "https://developers.google.com/identity/protocols/oauth2"
        note: "~1 ชม. / ไม่หมดอายุ* (Testing 7 วัน)"
      account_validation:
        status: supported
        source: "https://developers.google.com/youtube/v3/docs/channels/list"
        note: "channels.list mine"
      text:
        status: not_supported
        reason_th: "YouTube Shorts ต้องเป็นวิดีโอ ไม่รองรับโพสต์ข้อความ"
        source: "https://developers.google.com/youtube/v3/docs/videos/insert"
        note: "ต้องเป็นวิดีโอ"
      image:
        status: not_supported
        reason_th: "YouTube Shorts ต้องเป็นวิดีโอ ไม่รองรับโพสต์รูปภาพ"
        source: "https://developers.google.com/youtube/v3/docs/videos/insert"
        note: "ต้องเป็นวิดีโอ"
      video:
        status: supported
        source: "https://developers.google.com/youtube/v3/docs/videos/insert"
        note: "แนวตั้ง/จัตุรัส ≤3 นาที"
      carousel:
        status: not_supported
        reason_th: "YouTube Data API ไม่รองรับโพสต์หลายรูป"
        source: "https://developers.google.com/youtube/v3/docs/posts"
        note: "ไม่มี"
      reels_short:
        status: partial
        reason_th: "YouTube API ไม่มี flag กำหนดว่าเป็น Shorts ระบบ YouTube จัดให้อัตโนมัติเมื่อวิดีโอเป็นแนวตั้งหรือจัตุรัสและยาวไม่เกิน 3 นาที"
        source: "https://support.google.com/youtube/answer/15424877?hl=en"
        note: "จัดอัตโนมัติ"
        ui_hint: "validate aspect (vertical/square) and duration <= 180s before queue"
      stories:
        status: not_supported
        reason_th: "YouTube Data API ไม่มีฟีเจอร์ Stories"
        source: "https://developers.google.com/youtube/v3/docs/videos"
        note: "ไม่มี"
      first_comment:
        status: supported
        source: "https://developers.google.com/youtube/v3/docs/commentThreads/insert"
        note: "50 units"
      analytics:
        status: supported
        source: "https://developers.google.com/youtube/analytics/reference/reports/query"
        note: "Analytics API v2"
      delete:
        status: supported
        source: "https://developers.google.com/youtube/v3/docs/videos/delete"
        note: "50 units"
      edit:
        status: supported
        source: "https://developers.google.com/youtube/v3/docs/videos/update"
        note: "overwrite ทั้ง part"
      native_schedule:
        status: supported
        source: "https://developers.google.com/youtube/v3/docs/videos"
        note: "publishAt"
      sandbox_test_mode:
        status: partial
        reason_th: "YouTube ไม่มี sandbox ทดสอบโดยอัปโหลดแบบ private แล้วลบทิ้ง"
        source: "https://developers.google.com/youtube/v3/docs/videos"
        note: "private upload"
        ui_hint: "tests must force privacyStatus=private"
      app_review:
        status: partial
        reason_th: "แอปที่ยังไม่ผ่าน Google OAuth verification จะแสดงหน้าคำเตือนและจำกัดผู้ใช้ใหม่ 100 คน ถ้าค้างสถานะ Testing ต้องเชื่อมต่อใหม่ทุก 7 วัน"
        source: "https://support.google.com/cloud/answer/7454865?hl=en"
        note: "OAuth verification"
        enable_when:
          account: "google.consent_screen == in_production"
      pricing:
        status: supported
        source: "https://developers.google.com/youtube/v3/guides/quota_and_compliance_audits"
        note: "ฟรี (quota)"
  linkedin:
    display_name: "LinkedIn (Company Page)"
    api_version: "Posts API, Linkedin-Version 202611"
    media_delivery: ["upload_bytes"]
    idempotency: "none (reconcile via author finder)"
    capabilities:
      oauth:
        status: supported
        source: "https://learn.microsoft.com/en-us/linkedin/shared/authentication/authorization-code-flow"
        note: "3-legged OAuth"
      token_refresh:
        status: partial
        reason_th: "LinkedIn ให้ refresh token อัตโนมัติเฉพาะพาร์ตเนอร์ที่ได้รับอนุมัติ และต้องเชื่อมต่อใหม่อย่างน้อยปีละครั้ง"
        source: "https://learn.microsoft.com/en-us/linkedin/shared/authentication/programmatic-refresh-tokens"
        note: "partner เท่านั้น"
        enable_when:
          account: "linkedin.refresh_token_present; else remind reconnect before 60 days"
      token_lifetime:
        status: supported
        source: "https://learn.microsoft.com/en-us/linkedin/shared/authentication/authorization-code-flow"
        note: "60 วัน / 365 วัน (คงที่)"
      account_validation:
        status: supported
        source: "https://learn.microsoft.com/en-us/linkedin/marketing/community-management/organizations/organization-access-control-by-role"
        note: "organizationAcls"
      text:
        status: supported
        source: "https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api"
      image:
        status: supported
        source: "https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/images-api"
      video:
        status: supported
        source: "https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/videos-api"
        note: "3s–30 นาที"
      carousel:
        status: partial
        reason_th: "LinkedIn ไม่รองรับ carousel แบบ organic ระบบจะโพสต์เป็นหลายรูป (MultiImage 2–20 รูป) แทน"
        source: "https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/multiimage-post-api"
        note: "MultiImage 2–20"
        ui_hint: "map carousel -> multiImage (images only)"
      reels_short:
        status: not_supported
        reason_th: "LinkedIn ไม่มีรูปแบบ Reels วิดีโอจะถูกโพสต์เป็นวิดีโอปกติ"
        source: "https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api"
        note: "ไม่มี"
      stories:
        status: not_supported
        reason_th: "LinkedIn Posts API ไม่รองรับ Stories"
        source: "https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api"
        note: "ไม่มี"
      first_comment:
        status: supported
        source: "https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/comments-api"
      analytics:
        status: supported
        source: "https://learn.microsoft.com/en-us/linkedin/marketing/community-management/organizations/share-statistics"
        note: "organic 12 เดือน"
      delete:
        status: supported
        source: "https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api"
        note: "idempotent"
      edit:
        status: partial
        reason_th: "LinkedIn แก้ไขได้เฉพาะข้อความและบางฟิลด์ ไม่สามารถเปลี่ยนรูปหรือวิดีโอหลังเผยแพร่"
        source: "https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api"
        note: "commentary เท่านั้น"
        ui_hint: "allow text-only edits; lock media fields"
      native_schedule:
        status: not_supported
        reason_th: "LinkedIn ไม่มีการตั้งเวลาฝั่งแพลตฟอร์ม Dream Social จะเผยแพร่ให้เองเมื่อถึงเวลาที่ตั้งไว้"
        source: "https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api"
        note: "Dream Social ตั้งเวลาเอง"
      sandbox_test_mode:
        status: partial
        reason_th: "LinkedIn ไม่มี sandbox แบบส่วนตัว โพสต์ทดสอบใน test organization ทุกคนมองเห็นได้"
        source: "https://learn.microsoft.com/en-us/linkedin/marketing/community-management/organizations"
        note: "test org สาธารณะ"
        ui_hint: "live tests require owner approval"
      app_review:
        status: partial
        reason_th: "ต้องได้สิทธิ์ Community Management API (นิติบุคคลที่จดทะเบียน + อีเมลธุรกิจ) ระดับ Development จำกัด 500 calls/วัน และต้องอัปเกรดเป็น Standard ภายใน 12 เดือน"
        source: "https://learn.microsoft.com/en-us/linkedin/marketing/community-management-app-review"
        note: "vetting นิติบุคคล"
        enable_when:
          account: "linkedin.cm_tier in [development, standard]"
      pricing:
        status: unverified
        reason_th: "ยังไม่พบข้อมูลค่าบริการ LinkedIn API ในเอกสารทางการ"
        source: "https://learn.microsoft.com/en-us/linkedin/marketing/increasing-access"
        note: "ไม่พบข้อมูล"
  pinterest:
    display_name: "Pinterest"
    api_version: "Pinterest API v5"
    media_delivery: ["pull_url (image_url)", "upload_bytes (base64 / video media)"]
    idempotency: "none (reconcile via board pins)"
    capabilities:
      oauth:
        status: supported
        source: "https://developers.pinterest.com/docs/getting-started/authentication-and-scopes/"
        note: "OAuth2 code"
      token_refresh:
        status: supported
        source: "https://developers.pinterest.com/docs/getting-started/authentication-and-scopes/"
        note: "continuous refresh"
      token_lifetime:
        status: supported
        source: "https://developers.pinterest.com/docs/getting-started/authentication-and-scopes/"
        note: "30 วัน / 60 วัน"
      account_validation:
        status: supported
        source: "https://developers.pinterest.com/docs/api/v5/user_account-get/"
        note: "user_account"
      text:
        status: not_supported
        reason_th: "Pinterest ต้องมีรูปหรือวิดีโอทุก Pin ไม่รองรับโพสต์ข้อความล้วน"
        source: "https://developers.pinterest.com/docs/api/v5/pins-create/"
        note: "ต้องมีสื่อ"
      image:
        status: supported
        source: "https://developers.pinterest.com/docs/api/v5/pins-create/"
        note: "image_url/base64"
      video:
        status: supported
        source: "https://developers.pinterest.com/docs/api-features/creating-boards-and-pins/"
        note: "media upload"
      carousel:
        status: supported
        source: "https://developers.pinterest.com/docs/api/v5/pins-create/"
        note: "2–5 รูป"
      reels_short:
        status: partial
        reason_th: "Pinterest ไม่มีรูปแบบ Reels ระบบจะโพสต์เป็น video Pin (4 วินาที–5 นาที) แทน"
        source: "https://developers.pinterest.com/docs/api-features/creating-boards-and-pins/"
        note: "video Pin"
        ui_hint: "map reel -> video Pin (4s–5min)"
      stories:
        status: not_supported
        reason_th: "Pinterest API รองรับเฉพาะ Pin แบบรูปหรือวิดีโอ ไม่มี Stories"
        source: "https://developers.pinterest.com/docs/api-features/creating-boards-and-pins/"
        note: "ไม่มี"
      first_comment:
        status: not_supported
        reason_th: "Pinterest API ไม่มี endpoint สำหรับสร้างคอมเมนต์"
        source: "https://developers.pinterest.com/docs/api/v5/pins-analytics/"
        note: "ไม่มี"
      analytics:
        status: supported
        source: "https://developers.pinterest.com/docs/api/v5/pins-analytics/"
        note: "≤90 วัน/ครั้ง"
      delete:
        status: supported
        source: "https://developers.pinterest.com/docs/api/v5/pins-delete/"
      edit:
        status: partial
        reason_th: "การแก้ไข Pin ผ่าน API ยังเป็น beta และไม่เปิดให้ทุกแอป"
        source: "https://developers.pinterest.com/docs/api/v5/pins-update/"
        note: "beta"
        enable_when:
          feature_flag: "pinterest.update_pin_beta"
      native_schedule:
        status: not_supported
        reason_th: "Pinterest ไม่มีการตั้งเวลา Pin แบบ organic Dream Social จะเผยแพร่ให้เองเมื่อถึงเวลาที่ตั้งไว้"
        source: "https://developers.pinterest.com/docs/api/v5/pins-create/"
        note: "Dream Social ตั้งเวลาเอง"
      sandbox_test_mode:
        status: partial
        reason_th: "Pinterest sandbox สร้าง video Pin ไม่ได้และไม่มีข้อมูล analytics"
        source: "https://developers.pinterest.com/docs/developer-tools/sandbox/"
        note: "sandbox (ไม่มีวิดีโอ)"
        ui_hint: "image tests on api-sandbox; video tests on Trial (private)"
      app_review:
        status: partial
        reason_th: "ระดับ Trial ทุก Pin จะเห็นเฉพาะผู้สร้าง ต้องส่ง demo video เพื่ออัปเกรดเป็น Standard ก่อนโพสต์สาธารณะ"
        source: "https://developers.pinterest.com/docs/key-concepts/access-tiers/"
        note: "Trial → Standard"
        enable_when:
          account: "pinterest.standard_access"
      pricing:
        status: unverified
        reason_th: "ยังไม่พบข้อมูลค่าบริการ Pinterest API ในเอกสารทางการ"
        source: "https://developers.pinterest.com/docs/key-concepts/access-tiers/"
        note: "ไม่พบข้อมูล"
  line_oa:
    display_name: "LINE Official Account"
    api_version: "Messaging API (/v2/bot)"
    media_delivery: ["pull_url (HTTPS, public)"]
    idempotency: "X-Line-Retry-Key (24h)"
    capabilities:
      oauth:
        status: partial
        reason_th: "LINE OA ไม่มีการเชื่อมต่อแบบ OAuth สำหรับเครื่องมือภายนอก ต้องกรอก Channel ID และ Channel secret จาก LINE Official Account Manager"
        source: "https://developers.line.biz/en/docs/basics/channel-access-token/"
        note: "channel credentials"
        ui_hint: "show credential form instead of OAuth button"
      token_refresh:
        status: supported
        source: "https://developers.line.biz/en/reference/messaging-api/#issue-stateless-channel-access-token"
        note: "ออก token ใหม่ได้"
      token_lifetime:
        status: supported
        source: "https://developers.line.biz/en/docs/basics/channel-access-token/"
        note: "stateless 15 นาที"
      account_validation:
        status: supported
        source: "https://developers.line.biz/en/reference/messaging-api/#get-bot-info"
        note: "/v2/bot/info"
      text:
        status: supported
        source: "https://developers.line.biz/en/reference/messaging-api/#text-message"
        note: "5,000 ตัวอักษร"
      image:
        status: supported
        source: "https://developers.line.biz/en/reference/messaging-api/#image-message"
        note: "URL ≤10MB"
      video:
        status: supported
        source: "https://developers.line.biz/en/reference/messaging-api/#video-message"
        note: "mp4 ≤200MB"
      carousel:
        status: partial
        reason_th: "LINE ไม่มีโพสต์แบบอัลบั้ม ส่งได้สูงสุด 5 ข้อความต่อครั้ง หรือใช้ Template/Flex carousel"
        source: "https://developers.line.biz/en/docs/messaging-api/message-types/"
        note: "≤5 message objects"
        ui_hint: "map carousel -> up to 5 image messages or image carousel template"
      reels_short:
        status: not_supported
        reason_th: "LINE Messaging API ไม่มีวิดีโอสั้น และ LINE VOOM ยุติบริการแล้ว"
        source: "https://help2.line.me/official_account_th/web/categoryId/20008540/3/pc?lang=en"
        note: "VOOM ยุติแล้ว"
      stories:
        status: not_supported
        reason_th: "LINE ไม่มี Stories ผ่าน API และฟีเจอร์โพสต์บน VOOM Studio ยุติแล้ว"
        source: "https://help.line.me/official_account/web/categoryId/20009226/pc"
        note: "ไม่มี"
      first_comment:
        status: not_supported
        reason_th: "ข้อความ LINE ไม่มีระบบคอมเมนต์ (ส่งเป็นข้อความที่ 2 ในชุดเดียวกันได้)"
        source: "https://developers.line.biz/en/docs/messaging-api/sending-messages/"
        note: "ไม่มี"
      analytics:
        status: partial
        reason_th: "สถิติ LINE มีเฉพาะ broadcast/narrowcast ค่าที่ต่ำกว่า 20 จะไม่แสดง และอัปเดตเพียง 14 วันหลังส่ง"
        source: "https://developers.line.biz/en/reference/messaging-api/#get-message-event"
        note: "message event"
        ui_hint: "render null metrics as N/A"
      delete:
        status: not_supported
        reason_th: "LINE ไม่รองรับการลบหรือยกเลิกข้อความที่ส่งแล้ว กรุณาตรวจสอบก่อนส่ง"
        source: "https://developers.line.biz/en/reference/messaging-api/"
        note: "ไม่มี"
      edit:
        status: not_supported
        reason_th: "LINE ไม่รองรับการแก้ไขข้อความที่ส่งแล้ว"
        source: "https://developers.line.biz/en/reference/messaging-api/#webhook-event-objects"
        note: "ไม่มี"
      native_schedule:
        status: not_supported
        reason_th: "LINE Messaging API ไม่มีการตั้งเวลาส่ง Dream Social จะส่งให้เองเมื่อถึงเวลาที่ตั้งไว้"
        source: "https://developers.line.biz/en/reference/messaging-api/#send-broadcast-message"
        note: "Dream Social ตั้งเวลาเอง"
      sandbox_test_mode:
        status: not_supported
        reason_th: "LINE ไม่มี sandbox ทดสอบได้ด้วย OA ทดสอบที่มีเพื่อนเฉพาะทีม และ validate endpoint ที่ไม่ส่งจริง"
        source: "https://developers.line.biz/en/reference/messaging-api/#validate-message-objects-of-broadcast-message"
        note: "validate endpoint เท่านั้น"
      app_review:
        status: supported
        source: "https://developers.line.biz/en/docs/messaging-api/getting-started/"
        note: "ไม่ต้องรีวิว"
      pricing:
        status: partial
        reason_th: "LINE คิดค่าข้อความตามจำนวนผู้รับ (เพื่อน 1 คน = 1 ข้อความ) แผนฟรีส่งได้ 300 ข้อความ/เดือน ระบบจะแสดงจำนวนผู้รับและโควตาคงเหลือก่อนส่ง"
        source: "https://lineforbusiness.com/th/service/line-oa-features/broadcast-message"
        note: "ตามผู้รับ: 0/1,280/1,780 บาท"
        ui_hint: "show recipients x message count and remaining quota before send"
  google_business:
    display_name: "Google Business Profile"
    api_version: "My Business API v4 (localPosts) + Business Profile v1 APIs"
    media_delivery: ["pull_url (sourceUrl, public)"]
    idempotency: "none (reconcile via localPosts.list)"
    capabilities:
      oauth:
        status: supported
        source: "https://developers.google.com/my-business/content/implement-oauth"
        note: "business.manage"
      token_refresh:
        status: supported
        source: "https://developers.google.com/identity/protocols/oauth2"
        note: "refresh token"
      token_lifetime:
        status: supported
        source: "https://developers.google.com/identity/protocols/oauth2"
        note: "~1 ชม. / Testing 7 วัน"
      account_validation:
        status: supported
        source: "https://developers.google.com/my-business/reference/accountmanagement/rest/v1/accounts/list"
        note: "accounts + locations"
      text:
        status: supported
        source: "https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts"
        note: "STANDARD post"
      image:
        status: supported
        source: "https://developers.google.com/my-business/content/upload-photos"
        note: "sourceUrl เท่านั้น"
      video:
        status: unverified
        reason_th: "ยังไม่ยืนยันว่า Google Business Profile API รับวิดีโอในโพสต์ ต้องทดสอบกับ location จริงก่อน"
        source: "https://developers.google.com/my-business/reference/rest/v4/accounts.locations.media"
        note: "ต้องทดสอบ"
        enable_when:
          feature_flag: "gbp.video_post_verified"
      carousel:
        status: unverified
        reason_th: "ยังไม่ยืนยันจำนวนรูปที่ Google Business Profile รับต่อโพสต์ ต้องทดสอบก่อน"
        source: "https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts"
        note: "ต้องทดสอบ"
        enable_when:
          feature_flag: "gbp.multi_image_verified"
      reels_short:
        status: not_supported
        reason_th: "Google Business Profile ไม่มีรูปแบบ Reels หรือวิดีโอสั้น"
        source: "https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts"
        note: "ไม่มี"
      stories:
        status: not_supported
        reason_th: "Google Business Profile ไม่มี Stories"
        source: "https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts"
        note: "ไม่มี"
      first_comment:
        status: not_supported
        reason_th: "โพสต์ Google Business Profile ไม่มีระบบคอมเมนต์"
        source: "https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts"
        note: "ไม่มี"
      analytics:
        status: partial
        reason_th: "Google ยกเลิกสถิติรายโพสต์แล้ว แสดงได้เฉพาะสถิติระดับ location (เช่น การค้นหา การโทร การขอเส้นทาง)"
        source: "https://developers.google.com/my-business/content/sunset-dates"
        note: "location-level เท่านั้น"
        ui_hint: "post metrics N/A; show location metrics"
      delete:
        status: supported
        source: "https://developers.google.com/my-business/content/posts-data"
      edit:
        status: supported
        source: "https://developers.google.com/my-business/content/posts-data"
        note: "PATCH"
      native_schedule:
        status: supported
        source: "https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts"
        note: "scheduledTime"
      sandbox_test_mode:
        status: not_supported
        reason_th: "Google Business Profile ไม่มี sandbox การทดสอบต้องใช้ location จริงที่ verified แล้ว"
        source: "https://developers.google.com/my-business/content/basic-setup"
        note: "ไม่มี"
      app_review:
        status: partial
        reason_th: "ต้องยื่นขอ Basic API Access จาก Google ก่อน (GBP ต้อง verified และ active ≥60 วัน และมีเว็บไซต์) ถ้า quota ยังเป็น 0 แปลว่ายังไม่อนุมัติ"
        source: "https://developers.google.com/my-business/content/prereqs"
        note: "API access application"
        enable_when:
          account: "gbp.api_access_approved (quota > 0)"
      pricing:
        status: unverified
        reason_th: "ยังไม่พบข้อมูลค่าบริการ Google Business Profile API ในเอกสารทางการ (Google Cloud อาจขอให้เปิด billing)"
        source: "https://developers.google.com/my-business/content/basic-setup"
        note: "ไม่พบข้อมูล"
  bluesky:
    display_name: "Bluesky"
    api_version: "AT Protocol (app.bsky.* / com.atproto.* lexicons)"
    media_delivery: ["upload_bytes"]
    idempotency: "client-chosen rkey (TID) + getRecord"
    capabilities:
      oauth:
        status: supported
        source: "https://atproto.com/specs/oauth"
        note: "atproto OAuth (DPoP+PAR+PKCE)"
      token_refresh:
        status: supported
        source: "https://atproto.com/specs/oauth"
        note: "single-use, ต้อง lock"
      token_lifetime:
        status: partial
        reason_th: "อายุ token ของ Bluesky แต่ละ server กำหนดเอง (access token น้อยกว่า 30 นาที) ระบบจะต่ออายุอัตโนมัติและแจ้งให้เชื่อมต่อใหม่เมื่อหมดอายุ"
        source: "https://atproto.com/specs/oauth"
        note: "spec เท่านั้น"
        ui_hint: "refresh proactively; NEEDS_RECONNECT on failure"
      account_validation:
        status: supported
        source: "https://github.com/bluesky-social/atproto/blob/main/lexicons/com/atproto/server/getSession.json"
        note: "getSession"
      text:
        status: supported
        source: "https://github.com/bluesky-social/bsky/blob/main/lexicons/app/bsky/feed/post.json"
        note: "300 graphemes"
      image:
        status: supported
        source: "https://github.com/bluesky-social/bsky/blob/main/lexicons/app/bsky/embed/images.json"
        note: "≤4 รูป ≤2MB"
      video:
        status: supported
        source: "https://docs.bsky.app/docs/tutorials/video"
        note: "≤300MB"
      carousel:
        status: supported
        source: "https://github.com/bluesky-social/bsky/blob/main/lexicons/app/bsky/embed/images.json"
        note: "≤4 รูป"
      reels_short:
        status: partial
        reason_th: "Bluesky ไม่มีรูปแบบ Reels วิดีโอแนวตั้งจะถูกโพสต์เป็นวิดีโอปกติ"
        source: "https://bsky.app/profile/bsky.app/post/3mtwf7gxkwc2r"
        note: "วิดีโอปกติ"
        ui_hint: "map reel -> embed.video"
      stories:
        status: not_supported
        reason_th: "Bluesky ไม่มีฟีเจอร์ Stories"
        source: "https://github.com/bluesky-social/bsky/blob/main/lexicons/app/bsky/feed/post.json"
        note: "ไม่มี"
      first_comment:
        status: supported
        source: "https://docs.bsky.app/docs/tutorials/creating-a-post"
        note: "self-reply"
      analytics:
        status: partial
        reason_th: "Bluesky ให้เฉพาะจำนวนไลก์ รีโพสต์ ตอบกลับ และ quote ไม่มี reach หรือ impressions"
        source: "https://github.com/bluesky-social/bsky/blob/main/lexicons/app/bsky/feed/defs.json"
        note: "counts เท่านั้น"
        ui_hint: "render missing metrics as N/A"
      delete:
        status: supported
        source: "https://github.com/bluesky-social/atproto/blob/main/lexicons/com/atproto/repo/deleteRecord.json"
        note: "idempotent"
      edit:
        status: unverified
        reason_th: "Bluesky เพิ่งเปิดฟีเจอร์แก้ไขโพสต์ (5 นาที, 1 ครั้ง) แต่ยังไม่มีเอกสารวิธีแก้ไขผ่าน API"
        source: "https://bsky.app/profile/bsky.app/post/3n4uxvt5rns2s"
        note: "ยังไม่มีเอกสาร"
        enable_when:
          feature_flag: "bluesky.edit_api_documented"
      native_schedule:
        status: not_supported
        reason_th: "Bluesky ไม่มีการตั้งเวลาฝั่งแพลตฟอร์ม Dream Social จะเผยแพร่ให้เองเมื่อถึงเวลาที่ตั้งไว้"
        source: "https://bsky.network/docs/about-bluesky-content/timestamps"
        note: "Dream Social ตั้งเวลาเอง"
      sandbox_test_mode:
        status: not_supported
        reason_th: "Bluesky ไม่มี sandbox ทุกโพสต์เป็นสาธารณะ ทดสอบได้ด้วย PDS ที่ติดตั้งเองหรือบัญชีทดสอบ"
        source: "https://atproto.com/blog/federation-sandbox"
        note: "ไม่มี"
      app_review:
        status: supported
        source: "https://bsky.network/docs/developer-guidelines"
        note: "ไม่ต้องรีวิว"
      pricing:
        status: supported
        source: "https://bsky.network/docs/bluesky-api"
        note: "ฟรี"
  mastodon:
    display_name: "Mastodon"
    api_version: "Mastodon REST API (docs ถึง 5.0.0)"
    media_delivery: ["upload_bytes"]
    idempotency: "Idempotency-Key header (1h)"
    capabilities:
      oauth:
        status: supported
        source: "https://docs.joinmastodon.org/spec/oauth/"
        note: "ลงทะเบียน app ต่อ instance"
      token_refresh:
        status: not_supported
        reason_th: "Mastodon ไม่มี refresh token token ใช้ได้จนกว่าจะถูกเพิกถอน ถ้าใช้ไม่ได้ต้องเชื่อมต่อใหม่"
        source: "https://docs.joinmastodon.org/entities/Token/"
        note: "ไม่มี (ไม่จำเป็น)"
      token_lifetime:
        status: partial
        reason_th: "เอกสาร Mastodon ไม่ระบุวันหมดอายุของ token (ถือว่าใช้ได้จนถูกเพิกถอน) แต่ละ instance อาจต่างกัน"
        source: "https://docs.joinmastodon.org/entities/Token/"
        note: "ไม่ระบุ"
        ui_hint: "NEEDS_RECONNECT on 401"
      account_validation:
        status: supported
        source: "https://docs.joinmastodon.org/methods/accounts/"
        note: "verify_credentials"
      text:
        status: supported
        source: "https://docs.joinmastodon.org/methods/statuses/"
        note: "ตาม instance"
      image:
        status: supported
        source: "https://docs.joinmastodon.org/methods/media/"
      video:
        status: supported
        source: "https://docs.joinmastodon.org/methods/media/"
        note: "async"
      carousel:
        status: supported
        source: "https://docs.joinmastodon.org/entities/Instance/"
        note: "max_media_attachments (มัก 4)"
      reels_short:
        status: not_supported
        reason_th: "Mastodon ไม่มีรูปแบบ Reels วิดีโอแนวตั้งจะถูกโพสต์เป็นไฟล์แนบปกติ"
        source: "https://docs.joinmastodon.org/methods/statuses/"
        note: "ไม่มี"
      stories:
        status: not_supported
        reason_th: "Mastodon ไม่มีฟีเจอร์ Stories"
        source: "https://docs.joinmastodon.org/methods/statuses/"
        note: "ไม่มี"
      first_comment:
        status: supported
        source: "https://docs.joinmastodon.org/methods/statuses/"
        note: "in_reply_to_id"
      analytics:
        status: partial
        reason_th: "Mastodon ให้เฉพาะจำนวนตอบกลับ boost favourite และ quote ไม่มี reach หรือ impressions"
        source: "https://docs.joinmastodon.org/entities/Status/"
        note: "counts เท่านั้น"
        ui_hint: "render missing metrics as N/A"
      delete:
        status: supported
        source: "https://docs.joinmastodon.org/methods/statuses/"
        note: "30/30 นาที"
      edit:
        status: supported
        source: "https://docs.joinmastodon.org/methods/statuses/"
        note: "PUT (3.5.0+)"
      native_schedule:
        status: supported
        source: "https://docs.joinmastodon.org/methods/scheduled_statuses/"
        note: "scheduled_at ≥5 นาที"
      sandbox_test_mode:
        status: partial
        reason_th: "Mastodon ไม่มี sandbox ทดสอบด้วย visibility=direct บนบัญชีทดสอบ หรือ instance ที่ติดตั้งเอง"
        source: "https://docs.joinmastodon.org/entities/Status/"
        note: "visibility=direct"
        ui_hint: "tests use visibility=direct"
      app_review:
        status: supported
        source: "https://docs.joinmastodon.org/methods/apps/"
        note: "ไม่ต้องรีวิว"
      pricing:
        status: supported
        source: "https://docs.joinmastodon.org/spec/oauth/"
        note: "ฟรี"
```

## 5. ลำดับการเชื่อมต่อ Phase 3 และสิ่งที่เจ้าของต้องเตรียม

ลำดับตาม MASTER_PROMPT §17 Phase 3: Facebook Pages → Instagram → Threads → X → TikTok → YouTube → LINE OA → อื่น ๆ · ทุกขั้นต้องผ่าน Mock Provider (Phase 2) ก่อน และ **ห้ามโพสต์จริงโดยไม่ได้รับอนุญาต** (§19 ข้อ 18) งานที่รอ credential ให้ทำส่วนที่ไม่ติดก่อน (§19 ข้อ 19)

| ลำดับ | Platform | Prerequisites ที่เจ้าของต้องทำ | Blocker / ความเสี่ยง | เริ่ม dev ได้เลยหรือไม่ |
| --- | --- | --- | --- | --- |
| 1 | Facebook Pages | สร้าง Meta app (use case *Manage everything on your Page*) ใต้ business portfolio · ตั้ง Privacy Policy URL, Data deletion URL, app icon 1024×1024 · เพิ่มตัวเองเป็น role · สร้าง Page ทดสอบแบบ unpublished · ถ้าจะให้บุคคลภายนอกเชื่อม: Business Verification + App Review (*within a week*) | เอกสารขัดกันเรื่อง delete และ scheduling window (30 vs 75 วัน) · inactive app 90 วัน token ถูก invalidate | ได้ (Standard Access กับ Page ของเจ้าของ) |
| 2 | Instagram | ใช้ Meta app เดิม · แปลงบัญชี แบรนด์ A/แบรนด์ B เป็น Business (ไม่ใช่ Creator ถ้าต้องการ Stories) · เลือก setup: **Unified Login** (ต้องมี business portfolio + Facebook Login for Business) หรือ Facebook Login (ถ้าต้องการลบโพสต์ผ่าน API) · สร้างบัญชี QA และ invite เป็น Instagram Tester · **ต้องมี public media URL** | quota 50 vs 100 ขัดกัน · PPA/2FA ของ Page ทำให้ publish fail โดยตรวจล่วงหน้าไม่ได้ · แก้ caption ไม่ได้ | ได้ หลังมี public media URL |
| 3 | Threads | เพิ่ม use case *Access the Threads API* · เก็บ **Threads App ID/Secret แยก** · ตั้ง Redirect/Deauthorize/Data Deletion URL · invite บัญชีเป็น Threads Tester · webhook ต้อง published app + advanced access + verified business | grant 90 วันสำหรับบัญชี private · ไม่มี binary upload | ได้ (Tester) |
| 4 | X | สมัคร console.x.com, ยอมรับ Developer Agreement, สร้าง App (OAuth 2.0, Callback URL) · **ซื้อเครดิต (ต้องได้รับอนุมัติจากเจ้าของ ตาม rule 16)** · ตั้ง spending limit และปิด/ตั้ง auto-recharge อย่างระวัง | โพสต์มีลิงก์ $0.200/ครั้ง · self-reply (first comment) UNVERIFIED · rotating refresh token | dev กับ API Playground ได้ทันที · live ต้องมีเครดิต |
| 5 | TikTok | สร้าง developer app + เว็บไซต์ที่ "fully developed" + Privacy/ToS · สร้าง Sandbox · **verify domain** ของ media URL (DNS TXT) · ส่ง App review (several days–2 weeks) · ส่ง Content Posting API audit (ระยะเวลา UNVERIFIED) · **ติดต่อ TikTok ก่อนลงทุน** ว่าเครื่องมือภายในทีมผ่านได้หรือไม่ | **Blocker:** guideline ไม่รับ *utility tool … you or your team manages* · ไม่มี delete/edit · ก่อน audit ทุกโพสต์เป็น SELF_ONLY | dev ใน sandbox ได้ · public post อาจทำไม่ได้ → ค่าเริ่มต้นใช้ draft upload / SELF_ONLY |
| 6 | YouTube (+ Shorts) | สร้าง Google Cloud project (แยก dev/prod) · enable YouTube Data API v3 + Analytics API · ตั้ง OAuth consent screen แล้ว **publish เป็น In production** (ไม่งั้น refresh token หมดทุก 7 วัน) · ยื่น Google OAuth verification ถ้าจะให้ผู้ใช้นอกทีม (อาจใช้เวลาหลายเดือน) | quota 100 uploads/วัน/project · `privacyStatus` default = public | ได้ (ผู้ใช้ ≤100 คน แสดงหน้าคำเตือน) |
| 7 | LINE OA | สร้าง/ใช้ LINE OA ที่มีอยู่ → เปิด Messaging API ใน LINE Official Account Manager (เลือก provider ของตัวเอง เปลี่ยนภายหลังไม่ได้) · คัดลอก Channel ID/secret · สร้าง OA ทดสอบที่มีเพื่อนเฉพาะทีม · **ตัดสินใจแผนราคา** (ฟรี 300 ข้อความ/เดือน vs เบสิก/โปร) ตามจำนวนเพื่อน | เป็น broadcast เข้าแชท ไม่ใช่ feed · ลบ/แก้ไม่ได้ · VOOM ยุติแล้ว · คิดเงินตามผู้รับ | ได้ทันที (validate endpoint ไม่ส่งจริง) |
| 8a | Bluesky | เตรียมโดเมน public สำหรับ client metadata JSON (`https://social.example.com/...`) · บัญชีทดสอบ | OAuth ซับซ้อน (DPoP/PAR) · ทุกโพสต์สาธารณะ | ได้ทันที (ไม่มีรีวิว) |
| 8b | Mastodon | เลือก instance · ไม่มีการสมัครล่วงหน้า (ลงทะเบียน app ผ่าน API ต่อ instance) | limit ต่างกันต่อ instance | ได้ทันที |
| 8c | Pinterest | ใช้ business account · ขอ Trial access → ทดสอบ → ส่ง demo video ขอ Standard | Trial: Pin เห็นเฉพาะผู้สร้าง · Standard ไม่มี SLA · Update Pin beta | ได้ (sandbox/Trial) |
| 8d | LinkedIn | ต้องเป็น **นิติบุคคลที่จดทะเบียน** + business email + Company Page · สร้างแอปใหม่ขอ Community Management API (Development) → Standard ภายใน 12 เดือน | ถ้าเจ้าของเป็นบุคคลธรรมดาอาจขอไม่ได้ · reject แล้วต้องสร้างแอปใหม่ | ขึ้นกับการอนุมัติ |
| 8e | Google Business Profile | ต้องมี GBP ที่ verified และ active ≥60 วัน + เว็บไซต์ · ยื่น *Application for Basic API Access* · enable 7 APIs · ตั้ง consent screen | quota 0 จนกว่าจะอนุมัติ · policy "own project" สำหรับ SaaS | ขึ้นกับการอนุมัติ |

**(ข้อเสนอ)** ระหว่างรอ App Review/audit ให้ทำ adapter + contract test กับ recorded fixtures/mock ให้เสร็จ แล้วค่อยเปิด flag ทีละแพลตฟอร์ม · แพลตฟอร์มที่ไม่มีรีวิว (Bluesky, Mastodon) ใช้เป็นตัวทดสอบ end-to-end ของ Publishing Engine ได้เร็วที่สุด แต่ยังคงลำดับความสำคัญทางธุรกิจตาม §17

### 5.1 Checklist สิ่งที่เจ้าของต้องทำ (เรียงตามลำดับ)

- [ ] ตั้ง public media endpoint สำหรับ provider ที่ดึงไฟล์เอง (Meta, LINE, GBP, TikTok PULL_FROM_URL, Pinterest image_url) ดูหัวข้อ 6.1
- [ ] Meta: สร้าง business portfolio + Meta app, ใส่ Privacy Policy/Data deletion URL, เพิ่ม role, แปลงบัญชี IG เป็น Business
- [ ] Meta: ตัดสินใจว่าจะใช้แค่บัญชีของตัวเอง (Standard Access, ไม่ต้องรีวิว) หรือเตรียม SaaS (Business Verification + App Review)
- [ ] Threads: ตั้งค่า use case และเก็บ Threads App ID/Secret
- [ ] X: อนุมัติการซื้อเครดิตและกำหนด spending limit ต่อเดือน (rule 16)
- [ ] TikTok: ติดต่อ TikTok เรื่องนโยบายเครื่องมือภายในทีม ก่อนลงทุน audit, verify domain
- [ ] Google Cloud: สร้าง project, publish consent screen เป็น In production, (ถ้าจำเป็น) ยื่น OAuth verification
- [ ] LINE: เปิด Messaging API ใต้ provider ของตัวเอง และเลือกแผนตามจำนวนเพื่อน
- [ ] LinkedIn/GBP/Pinterest: ตรวจคุณสมบัติ (นิติบุคคล, GBP ≥60 วัน, business account) ก่อนยื่น

## 6. ผลกระทบเชิงสถาปัตยกรรม

### 6.1 Public media URL และอายุ signed URL

| วิธีส่งสื่อ | Platforms | ข้อกำหนดจากเอกสาร |
| --- | --- | --- |
| **Pull จาก URL** (provider ดึงเอง) | Facebook (photo `url`, reel/story `file_url`), Instagram (`image_url`/`video_url`), Threads (pull เท่านั้น), LINE OA, Google Business Profile (`sourceUrl` เท่านั้น), TikTok `PULL_FROM_URL` (photo บังคับ), Pinterest `image_url` | ต้องเป็น HTTPS ที่อินเทอร์เน็ตเข้าถึงได้ · Meta: ไม่ถูก robots.txt บล็อก `facebookexternalhit/1.1`, URL ควรเป็น US-ASCII · TikTok: อยู่ใต้ domain/URL-prefix ที่ verify แล้ว และ **ห้าม redirect (3xx = invalid)** · LINE: TLS 1.2+, URL ≤2,000 ตัวอักษร |
| **Upload bytes** | X, YouTube, LinkedIn, Bluesky, Mastodon, TikTok `FILE_UPLOAD`, Pinterest video, Facebook video/reel (binary), Instagram rupload (FLB เท่านั้น) | worker ต้องอ่านไฟล์จาก S3 แล้ว stream ขึ้น provider · รองรับ chunk/resume ตามแต่ละแพลตฟอร์ม |

- MASTER_PROMPT §6.8 กำหนดให้ใช้ Signed URL และ *ตรวจสอบว่า URL มีอายุเพียงพอสำหรับ Provider ดึงไฟล์*
- งานวิจัย Meta แนะนำ URL อายุ **อย่างน้อย 1 ชั่วโมง** (เผื่อ poll 5 นาทีและ retry) · TikTok pull timeout 1 ชม. · LINE: ระยะเวลาที่ URL ต้องคงอยู่และระยะเวลาที่ LINE cache ไฟล์ **UNVERIFIED** งานวิจัยแนะนำให้ URL อยู่อย่างน้อยตลอดอายุข้อความ · GBP สื่ออาจใช้ 24–48 ชม. กว่าจะแสดง
- **(ข้อเสนอ)** TTL ตามปลายทาง: Meta/Threads/TikTok/Pinterest = 24 ชม. (ครอบคลุม container อายุ 24 ชม. และ retry) · Google Business Profile = 7 วัน · LINE OA = URL ถาวร (public-read ผ่าน path ที่เดายาก หรือ CDN) จนกว่าจะยืนยันพฤติกรรม cache · ห้ามใช้ signed URL ที่ redirect กับ TikTok
- **(ข้อเสนอ)** ใช้ hostname ของเราเอง (เช่น `media.social.example.com` ผ่าน Cloudflare) แทน URL ของ S3 โดยตรง เพื่อ verify domain กับ TikTok ได้และเปลี่ยน backend storage (S3 ↔ R2) ได้โดยไม่ต้อง verify ใหม่ · validator ต้องตรวจสเปกก่อนสร้างคิว (เช่น IG JPEG เท่านั้น 4:5–1.91:1 ≤8MB)

### 6.2 Credentials ของแอปต่อ tenant (bring-your-own-app)

- ทุกแพลตฟอร์มผูกสิทธิ์กับ developer app ของผู้ติดตั้ง: Meta Mode A (Standard Access) ไม่ต้องรีวิวถ้าผู้เชื่อมทุกคนมี role, TikTok/LinkedIn/Pinterest/GBP ต้องผ่านการอนุมัติต่อแอป, YouTube ต่อ Google Cloud project, Mastodon ต่อ instance, Bluesky ต่อโดเมน client metadata
- **(ข้อเสนอ)** ตาราง `integrations` เก็บ app credentials ต่อ workspace (`meta_app_id/secret`, `unified_config_id`, `ig_app_id/secret`, `threads_app_id/secret`, `x_client_id/secret`, `tiktok_client_key/secret`, `google_client_id/secret`, `linkedin_client_id/secret`, `pinterest_app_id/secret`, LINE `channel_id/secret` ต่อ OA, Mastodon `client_id/secret` ต่อโดเมน) เข้ารหัส at rest (§14) และ adapter ต้องรับ credentials เป็น parameter ไม่ใช่ global constant
- เก็บ access tier/flag ต่อบัญชี (`meta.access_level`, `tiktok.direct_post_audited`, `pinterest.standard_access`, `linkedin.cm_tier`, `x.premium`, `gbp.api_access_approved`) เพื่อใช้กับ `enable_when` ใน capabilities.yaml
- Mode B (Tech Provider กลาง, Advanced Access) เป็นทางเลือกเมื่อทำ SaaS (§15) และต้องผ่าน App Review/Business Verification ของทุกแพลตฟอร์ม · GBP policy ระบุว่าการใช้งานอัตโนมัติของ end-client ต้องใช้ project ของตัวเอง → ต้องตีความทางกฎหมายก่อน

### 6.3 Lock ต่อบัญชีสำหรับ token refresh

- **Rotating/single-use refresh token:** X (*refresh token ใช้ได้ครั้งเดียว*), TikTok (rotate ทุกครั้ง), Bluesky OAuth (*generally single-use*) → ถ้าสอง worker refresh พร้อมกัน ผู้ใช้จะหลุดการเชื่อมต่อ
- **(ข้อเสนอ)** ใช้ PostgreSQL advisory lock หรือ `SELECT … FOR UPDATE` ต่อ `social_account_id` (PostgreSQL เป็น source of truth ตาม §6.7) · บันทึก refresh token ใหม่แบบ atomic ก่อนใช้ access token ใหม่ · ทำ refresh ล่วงหน้าด้วย scheduler job (เช่น IG/Threads refresh เมื่ออายุ ≥24 ชม. และใกล้หมดใน 7–10 วัน ตามงานวิจัย)
- ความล้มเหลวของ refresh → สถานะ `NEEDS_RECONNECT` + แจ้งเตือน (Dashboard: Token Expiration) · Facebook Page token ตรวจด้วย `debug_token` รายวัน · LinkedIn refresh token อายุคงที่ 365 วันต้องเตือนล่วงหน้า · Google: ระวัง limit 100 refresh tokens ต่อบัญชีต่อ client

### 6.4 ไม่มี exactly-once

- MASTER_PROMPT §6.7: *ห้ามรับประกัน Exactly-once หาก Provider ไม่รองรับ*
- Idempotency จาก provider: X `Idempotency-Key` (best-effort, เฉพาะเมื่อเปิดให้แอป, 24 ชม.) · LINE `X-Line-Retry-Key` (24 ชม., เกินแล้วส่งซ้ำ) · Mastodon `Idempotency-Key` (1 ชม.) · Threads `threads_publish` ซ้ำด้วย `creation_id` เดิมปลอดภัย · Bluesky ใช้ `rkey` ที่กำหนดเอง · YouTube resumable session URI · **ไม่มี** ใน Facebook, Instagram, TikTok (ก่อนได้ `publish_id`), LinkedIn, Pinterest, GBP
- **(ข้อเสนอ)** write-ahead: บันทึก `publishing_attempts` (attempt_id, idempotency key ฝั่งเรา, `attempt_started_at` UTC, `sha256(normalized_caption)`, media fingerprint, provider IDs ที่รู้ล่วงหน้า เช่น container ID/`video_id`/`rkey`/session URI/`publish_id`) **ก่อน** เรียก step ถัดไป · retry อัตโนมัติได้เฉพาะ step ที่ idempotent/resumable (upload chunk, status poll, GET) · ห้าม blind-retry คำสั่ง create post

### 6.5 การจัดการสถานะ UNKNOWN

- MASTER_PROMPT §6.7: *หากเกิด Timeout หลังส่งคำขอเผยแพร่และไม่สามารถยืนยันผลได้ ให้เปลี่ยนสถานะเป็น UNKNOWN ตรวจสอบผลกับ Provider ก่อนส่งซ้ำ*
- **(ข้อเสนอ)** Flow: `PROCESSING` → timeout/connection reset → `UNKNOWN` (ต่อ post_target) → Reconciler job รันตามวิธีในหัวข้อ 3 ของแต่ละแพลตฟอร์ม → พบ = `PUBLISHED` (บันทึก remote ID/URL) · ยืนยันว่าไม่พบหลังหน้าต่างเวลา (งานวิจัย Meta เสนอ ≥5 นาที) = กลับไป `QUEUED` เพื่อ retry ด้วย key เดิม · ระบุไม่ได้ (TikTok init timeout, LINE เกิน 24 ชม., LinkedIn โพสต์บุคคล, TikTok SELF_ONLY) = ค้าง `UNKNOWN` และแสดงในหน้า Failed Posts ให้คนยืนยัน "เผยแพร่แล้ว" หรือ "ส่งใหม่"
- สถานะต้องแยกต่อ social account (Partial Success): Facebook สำเร็จแต่ Instagram ล้มเหลว ให้ retry เฉพาะ Instagram · post รวมเป็น `PARTIALLY_PUBLISHED`
- IG `media_publish` ที่คืน `config_issue` = เผยแพร่แล้วแต่ caption/tag หาย → บันทึกเป็น published พร้อมคำเตือน ห้าม retry

### 6.6 Quota และ rate limit ที่ใช้ร่วมกัน

- quota ระดับ project/app ใช้ร่วมกันทุกบัญชีใน instance: YouTube 100 uploads/วัน/project, X 10,000 posts/24 ชม./แอป, LinkedIn Development 500 calls/แอป/วัน, Pinterest Trial 1,000 req/วัน → **(ข้อเสนอ)** global counter ใน Redis + ตรวจซ้ำใน PostgreSQL ก่อน dispatch
- quota ต่อบัญชี: IG 50 (หรือ 100) posts/24 ชม. อ่านจาก `content_publishing_limit` · Threads 250/24 ชม. · FB Reels 30/24 ชม. · TikTok ~15/วัน/creator · LINE 60 broadcast requests/ชม./channel + โควตาข้อความรายเดือน · Mastodon delete 30/30 นาที
- Scheduler ต้องตรวจ quota ก่อนอนุญาตให้ตั้งเวลา (MASTER_PROMPT §6.4 *ตรวจสอบข้อจำกัดของแต่ละแพลตฟอร์มก่อนอนุญาตให้ตั้งเวลา*)

### 6.7 Text length และ encoding

- นับความยาวต่างกัน: Threads 500 ตัวอักษร (emoji นับตาม UTF-8 bytes) · Bluesky 300 graphemes/3,000 bytes และ facet ใช้ **UTF-8 byte offset** · LINE 5,000 UTF-16 code units · TikTok caption 2,200 UTF-16 runes · Mastodon ตาม instance (URL นับ 23) · X 280 (ไม่มี Premium)
- ภาษาไทยมีสระ/วรรณยุกต์ combining → grapheme ≠ code point ต้องมี unit test เฉพาะ · Character Counter ใน composer ต้องใช้กฎของแต่ละแพลตฟอร์ม

### 6.8 ผลต่อกฎธุรกิจของต้นฉบับ (MASTER_PROMPT §6.6, §9)

- *ยกเลิกโพสต์ที่เกี่ยวข้องทันทีเมื่อประกาศถูกยกเลิก*: ทำได้เสมอสำหรับโพสต์ที่ยังไม่เผยแพร่ (อยู่ในคิวของเรา) · โพสต์ที่เผยแพร่แล้วลบได้เฉพาะแพลตฟอร์มที่ delete = ✅ · TikTok/LINE/IG (IG Login) ลบผ่าน API ไม่ได้ → ต้องสร้างงานแจ้งเตือนให้คนลบด้วยมือ (และระบุใน UI)
- สำหรับปลายทางที่ใช้ native schedule (FB/YouTube/GBP/Mastodon) **(ข้อเสนอ)** ค่าเริ่มต้นให้ Dream Social scheduler ถือคิวเอง เพื่อให้ Emergency Stop, Pause Queue และการระงับเมื่อวันปิดรับสมัครเปลี่ยน ทำงานได้ทันที · ถ้าใช้ native schedule ต้อง sync การยกเลิกไปยัง provider (เช่น ลบ scheduled post/`scheduled_statuses`)
- Reels ของ แบรนด์ A ต้องตั้งเวลาล่วงหน้า ≥45 นาที (MASTER_PROMPT §6.6) สอดคล้องกับเวลา processing ของ IG container/FB reel/TikTok ที่ต้อง poll

### 6.9 MCP (อ้างอิงจาก mcp.md)

- tool ที่เปลี่ยนข้อมูล (`schedule_post`, `publish_post`, `cancel_post`, `retry_failed_post`) ต้องตรวจ capability registry ตัวเดียวกับ UI และคืน tool execution error พร้อม `reason_th` เมื่อปลายทางไม่รองรับ
- ใน MCP revision `2026-07-28` ถ้า stream ขาด client ต้องส่ง request ใหม่ด้วย request ID ใหม่ → คำสั่งเดิมอาจซ้ำ จึงต้องมี `idempotency_key` และ `dry_run` (**ข้อเสนอ** จากงานวิจัย MCP) ซึ่งสอดคล้องกับหัวข้อ 6.4–6.5 ข้างต้น

## 7. รายการ UNVERIFIED ที่ต้องทดสอบก่อนเปิดฟีเจอร์

| # | Platform | ประเด็น | Flag / ผลต่อ UI | วิธียืนยัน |
| --- | --- | --- | --- | --- |
| 1 | Facebook | `DELETE /{page-post-id}` ใช้ได้กับแอปทั่วไปหรือไม่ (reference: *Only select developers*) | `facebook.delete_verified` | ทดสอบกับ Page ทดสอบ |
| 2 | Facebook | scheduling window 30 vs 75 วัน · ขนาด/ความยาวสูงสุดของ `/videos` · ระยะเวลา Business Verification | validator ใช้ 30 วันไปก่อน | ทดสอบ +31/+74 วัน |
| 3 | Instagram | publish quota 50 vs 100 · carousel 10 vs 20 · สเปกวิดีโอใน carousel · Stories สำหรับ Creator · delete ผ่าน Unified Login · `media_publish` ซ้ำเมื่อ PUBLISHED | อ่าน quota runtime · จำกัด carousel 10 ไว้ก่อน (ข้อเสนอ) | บัญชี QA |
| 4 | Meta | Business app มี Development/Live mode หรือไม่ · Persona identity verification ใช้กับ publishing permission หรือไม่ | — | App Dashboard |
| 5 | X | self-reply ผ่าน summon rule หรือไม่ · นิยาม "with URL" · Idempotency-Key เปิดให้แอปหรือไม่ · ราคา analytics/media upload | `x.self_reply_verified` | บัญชีทดสอบ + Developer Console |
| 6 | TikTok | ราคา API · self-hosted ผ่าน review/audit หรือไม่ · ระยะเวลา audit · `video.list` คืนวิดีโอ SELF_ONLY หรือไม่ | `tiktok.direct_post_audited` | ติดต่อ TikTok, sandbox |
| 7 | YouTube | uploads playlist แสดงวิดีโอ private หรือไม่ · codec ที่แนะนำ | — | `playlistItems.list` |
| 8 | LinkedIn | ราคา · PKCE · ระยะเวลา Standard review · video 500MB vs 5GB | validator ใช้ 500MB | Developer Support |
| 9 | Pinterest | ราคา · webhook · ขนาดวิดีโอสูงสุด · ระยะเวลา Standard · `PINNER_DATA_ACCESS_DENIED` กับ create Pin | `pinterest.standard_access`, `pinterest.update_pin_beta` | Developer Terms, บัญชี personal |
| 10 | LINE OA | URL ต้องอยู่นานแค่ไหน · ความยาววิดีโอสูงสุด · เงื่อนไข Module channel | — | ทดสอบกับ OA ทดสอบ |
| 11 | Google Business Profile | ความยาว `summary` · จำนวนรูปใน `media[]` · วิดีโอใน localPosts · billing · sensitive scope · policy "own project" | `gbp.video_post_verified`, `gbp.multi_image_verified` | location ทดสอบ, Cloud Console |
| 12 | Bluesky | write API ของ post edit · error เมื่อ rkey ซ้ำ · อายุ token จริงของ bsky.social · self-host PDS แบบไม่ federate | `bluesky.edit_api_documented` | docs/changelog, PDS ทดสอบ |
| 13 | Mastodon | อายุ token จริงต่อ instance · ความยาววิดีโอสูงสุด | — | instance ทดสอบ |

---

*เอกสารนี้ต้องตรวจใหม่อย่างน้อยทุกครั้งที่เปลี่ยน API version หรือก่อนเปิดแพลตฟอร์มใหม่ใน production · ห้ามแก้ `status` เป็น `supported` โดยไม่มีหลักฐานจากเอกสารทางการหรือผลทดสอบจริง*
