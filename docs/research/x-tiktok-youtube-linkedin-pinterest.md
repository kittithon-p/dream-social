# Research: X / TikTok / YouTube / LinkedIn / Pinterest — Official Publishing APIs for Dream Social

> **Verified on 2026-12-21** (Asia/Bangkok) — ทุกข้อเท็จจริงด้านล่างอ้างอิงจากหน้าเอกสารทางการที่ fetch ได้ในวันที่ 2026-12-21 เว้นแต่จะระบุว่า `UNVERIFIED`
>
> ผู้จัดทำ: research-xtt (subagent ของ lead) · ขอบเขต: X API v2, TikTok Content Posting API, YouTube Data API v3, LinkedIn Posts API / Community Management API, Pinterest API v5

## API versions observed (2026-12-21)

| Platform | Version / marker ที่เห็นในเอกสาร | Source |
|---|---|---|
| X | X API **v2**, OpenAPI `info.version: '2.175'`; response header `api-version` (เช่น `2.175`); base `https://api.x.com/2/` | https://docs.x.com/x-api/posts/create-post |
| TikTok | Content Posting API บน `https://open.tiktokapis.com/v2/` (เอกสาร “Last updated December 16, 2026”) | https://developers.tiktok.com/docs/en/content-posting-api-reference-direct-post |
| YouTube | YouTube Data API **v3**; revision history ล่าสุด December 15, 2026; YouTube Analytics API v2 (`https://youtubeanalytics.googleapis.com/v2/reports`) | https://developers.google.com/youtube/v3/revision_history |
| LinkedIn | Marketing (versioned) APIs บน `https://api.linkedin.com/rest/`; **latest `Linkedin-Version: 202611`**; `202601` จะ sunset 2027-01-15; ต้องส่ง `X-Restli-Protocol-Version: 2.0.0` | https://learn.microsoft.com/en-us/linkedin/marketing/versioning |
| Pinterest | Pinterest API **v5** (`https://api.pinterest.com/v5/`, sandbox `https://api-sandbox.pinterest.com/v5/`) | https://developers.pinterest.com/docs/getting-started/authentication-and-scopes/ |

## Executive summary (ภาษาไทย)

1. **X (Twitter)**: ปัจจุบันเอกสารทางการระบุว่า X API ใช้ **pay-per-usage (credit-based) ไม่มี subscription tier** แล้ว — `Post: Create` = **$0.015/request**, `Post: Create (with URL)` = **$0.200/request** (แพงกว่า 13 เท่าเมื่อโพสต์มีลิงก์), อ่านโพสต์ $0.005/resource. ไม่มี app review แต่ต้องเติมเครดิต. แอปใหม่ใช้ได้เฉพาะ OAuth 2.0 (PKCE) — OAuth 1.0a ปิดสำหรับแอปใหม่และจะ retire 2027-03-31. Media upload v2 ใช้ path แยก `/2/media/upload/initialize|{id}/append|{id}/finalize`. ไม่มี sandbox สำหรับโพสต์จริง (มีแค่ local mock `playground`). ข้อจำกัด self-serve: reply ได้เฉพาะเมื่อถูก “summon” — กระทบฟีเจอร์ first comment/thread (ต้องทดสอบ).
2. **TikTok**: Direct Post ต้องผ่าน **Content Posting API audit**; ก่อน audit ทุกโพสต์ถูกบังคับเป็น `SELF_ONLY`, โพสต์ได้ ≤5 users/24h และบัญชีต้องเป็น private. นอกจากนี้ **app review ก่อนใช้ API ใดๆ** (หลายวันถึง 2 สัปดาห์) และ guideline ระบุชัดว่า *“A utility tool to help upload contents to the account(s) you or your team manages”* **ไม่เป็นที่ยอมรับ** และ *“Apps must not be for private or personal use”* → **blocker สำคัญสำหรับโมเดล self-hosted** (แต่ละ instance ต้องมีแอปของตัวเองและอาจไม่ผ่าน audit). ไม่มี delete/edit/comment API, ไม่มี text-only post. Sandbox ไม่รองรับโพสต์ public.
3. **YouTube**: `videos.insert` ใช้ **quota bucket แยก: 1 unit/call, default 100 uploads/day และ 100/min ต่อ project** (เปลี่ยนจาก ~1600 units เดิม). **ข้อจำกัด “unverified project → private only” ถูกยกเลิกแล้วตั้งแต่ 2026-11-02**. แต่ Google OAuth verification ยังจำเป็นสำหรับ sensitive scopes ก่อนเปิดให้ผู้ใช้ทั่วไป (unverified app cap 100 users; โปรเจกต์ Testing ได้ refresh token อายุ 7 วัน). `privacyStatus` default = `public` — ต้องตั้ง `private` เองเสมอตอนทดสอบ. Shorts ไม่มี API flag แยก (วิดีโอ square/vertical ≤3 นาทีถูกจัดเป็น Shorts). มี native scheduling (`status.publishAt`). Text/image “posts” ยังเป็น pilot เฉพาะ partner (GA 2027).
4. **LinkedIn**: โพสต์ในนาม Company Page ต้องได้ **Community Management API** (ต้องเป็น *registered legal organization*, business email, Page super admin verify). Development tier จำกัด **500 calls/app/24h, 100 calls/member/24h, ห้าม BATCH_GET, webhook ปิด** และต้อง upgrade เป็น Standard (ส่ง screencast + test credentials) ภายใน 12 เดือน. ต้องส่ง header `Linkedin-Version: YYYYMM` ทุก call. Access token 60 วัน, programmatic refresh token 365 วัน (เฉพาะ partner ที่อนุมัติ). ไม่มี sandbox แบบ private — test org `DevTestCo` **มองเห็นได้สาธารณะ**. ไม่มี native scheduling. Organic carousel ไม่รองรับ (ใช้ MultiImage 2–20 รูปแทน).
5. **Pinterest**: Trial access → ทุก Pin/Board ที่สร้าง “visible only to creator” (sandbox entities), rate limit 1000 req/day, `org_write` 300/day; Standard ต้องส่ง demo video ที่แสดง OAuth flow. Access token 30 วัน, continuous refresh token 60 วัน (refresh ได้ไม่จำกัด). มี sandbox ทางการ (`api-sandbox.pinterest.com`) แต่ **สร้าง video Pin ใน sandbox ไม่ได้**. แอปที่ลงทะเบียนตั้งแต่ 2026-09-14 อาจเจอ `403 PINNER_DATA_ACCESS_DENIED` กับบัญชีที่ไม่ใช่ business. Update Pin ยังเป็น beta.
6. **ราคา**: มีเพียง X ที่ระบุราคา USD ชัดเจน. TikTok / LinkedIn / Pinterest ไม่พบหน้าราคาในเอกสารทางการ → `UNVERIFIED` (ดูเหมือนไม่มีค่าธรรมเนียม แต่ต้องยืนยันกับ terms). YouTube ใช้ระบบ quota (ไม่มีราคา USD; ขอ quota เพิ่มต้องผ่าน compliance audit).
7. **ผลกระทบต่อสถาปัตยกรรม self-hosted**: ทุก platform ผูกสิทธิ์กับ *developer app* ของผู้ติดตั้ง — แต่ละ self-hosted instance ต้องลงทะเบียนแอป/ผ่าน review ของตัวเอง (X เติมเครดิตเอง, TikTok audit, LinkedIn vetting ต่อแอป, Pinterest Standard upgrade, Google OAuth verification หรืออยู่ใน Testing/≤100 users). ควรออกแบบ UI “Bring-your-own-app credentials” และ capability flags ต่อ platform.

---

## 1. X (Twitter) — X API v2

### 1.1 Summary

X API v2 รองรับการโพสต์ text, รูปภาพ (สูงสุด 20 รูป/โพสต์), GIF 1 ไฟล์ หรือวิดีโอ 1 ไฟล์ ผ่าน `POST /2/tweets` และ upload media ผ่าน v2 media endpoints. การเข้าถึงเป็นแบบ **pay-per-usage** (ซื้อเครดิตล่วงหน้าใน Developer Console) — **ไม่มี Free/Basic/Pro subscription tier อีกต่อไปตามเอกสารวันนี้** (มีแค่ pay-per-use + Enterprise). แอปใหม่ต้องใช้ OAuth 2.0 Authorization Code + PKCE. ไม่มีขั้นตอน app review แบบ Meta/TikTok แต่ต้องยอมรับ Developer Agreement และกรอก use case. ข้อจำกัดสำคัญของ self-serve: **reply ได้เฉพาะเมื่อผู้เขียนต้นทาง @mention หรือ quote บัญชีที่จะ reply** และ quote-post ต้องใช้ Enterprise.

### 1.2 Capability table

| Capability | Status | Notes | Source |
|---|---|---|---|
| OAuth connection | SUPPORTED | OAuth 2.0 Authorization Code + PKCE (`code_challenge_method` S256/plain); authorize `https://x.com/i/oauth2/authorize`, token `POST https://api.x.com/2/oauth2/token`. Scopes ที่ต้องใช้: `tweet.read tweet.write users.read media offline.access` (`media` แทน alias เดิม `media.write`). auth_code หมดอายุใน 30 วินาที. Redirect URI ต้อง exact match. OAuth 1.0a ปิดสำหรับแอปใหม่และ retire 2027-03-31 | https://docs.x.com/resources/fundamentals/authentication/oauth-2-0/authorization-code |
| Token refresh | SUPPORTED | ต้องขอ scope `offline.access` จึงจะได้ refresh token; `grant_type=refresh_token` ที่ `/2/oauth2/token`. **Refresh token ใช้ได้ครั้งเดียว (rotating)** — ต้อง lock ต่อ user ไม่ให้ worker สองตัว refresh พร้อมกัน | https://docs.x.com/resources/fundamentals/authentication/oauth-2-0/authorization-code ; https://docs.x.com/fundamentals/authentication/oauth-2-0/oauth-1-0a-token-exchange |
| Token expiration | SUPPORTED | Access token 2 ชั่วโมง; refresh token “about 6 months” (ตามหน้า token-exchange) | https://docs.x.com/resources/fundamentals/authentication/oauth-2-0/authorization-code ; https://docs.x.com/fundamentals/authentication/oauth-2-0/oauth-1-0a-token-exchange |
| Account validation | SUPPORTED | `GET /2/users/me` (rate limit 75/15min per user) คืน id/username ของ user ที่อนุญาต | https://docs.x.com/x-api/users/get-my-user ; https://docs.x.com/x-api/fundamentals/rate-limits |
| Text publishing | SUPPORTED | `POST /2/tweets` body `{"text": ...}`; ≤280 ตัวอักษร เว้นแต่บัญชีมี X Premium; self-serve จำกัด cashtag 1 ตัว/โพสต์ | https://docs.x.com/x-api/posts/create-post ; https://docs.x.com/x-api/posts/manage-tweets/integrate |
| Image publishing | SUPPORTED | upload ด้วย `POST /2/media/upload` (simple, รูป ≤5 MB) หรือ chunked แล้วแนบ `media.media_ids` | https://docs.x.com/x-api/media/upload-media ; https://docs.x.com/x-api/media/introduction |
| Video publishing | SUPPORTED | ต้องใช้ chunked upload (`initialize → append → finalize → STATUS`); default 20 นาที/512 MB, Premium 6 ชม./16 GB | https://docs.x.com/x-api/media/quickstart/media-upload-chunked ; https://docs.x.com/x-api/media/introduction |
| Carousel / multi-image | SUPPORTED | สูงสุด 20 รูปต่อโพสต์ (ไม่ผสมกับ GIF/วิดีโอ) | https://docs.x.com/x-api/media/introduction |
| Reels / short video | NOT_SUPPORTED | ไม่มี format แยก; ใช้วิดีโอปกติ (`tweet_video`) | https://docs.x.com/x-api/media/introduction |
| Stories | NOT_SUPPORTED | ไม่มี Stories ใน X API v2 docs | https://docs.x.com/x-api/introduction |
| First comment | PARTIAL | ทำได้ด้วย `POST /2/tweets` + `reply.in_reply_to_tweet_id` แต่ self-serve: *“Replies are only permitted if the original post's author has explicitly summoned the replying account”*. **การ reply ต่อโพสต์ของตัวเอง (self-thread) ผ่านหรือไม่ — UNVERIFIED** ต้องทดสอบจริงก่อนเปิดฟีเจอร์ | https://docs.x.com/x-api/posts/manage-tweets/integrate ; https://docs.x.com/x-api/posts/manage-tweets/introduction |
| Analytics / insights | SUPPORTED | `GET /2/tweets/analytics` (ids ≤100, granularity hourly/daily/weekly/total; fields เช่น impressions, engagements, likes, replies, retweets, quote_tweets, bookmarks, url_clicks, user_profile_clicks, media_views, follows). หรือ `tweet.fields=public_metrics,non_public_metrics,organic_metrics` (non-public/organic เฉพาะโพสต์อายุ ≤30 วัน); video playback quartiles ผ่าน `media.fields`. ค่าใช้จ่าย analytics endpoint ต่อ request — UNVERIFIED (ไม่อยู่ในตารางราคา, ต้องดูใน Developer Console) | https://docs.x.com/x-api/posts/get-post-analytics ; https://docs.x.com/x-api/fundamentals/metrics |
| Post deletion | SUPPORTED | `DELETE /2/tweets/{id}` (เฉพาะโพสต์ของ user เอง); 50/15min per user; คิดเงิน `Interaction: Delete` $0.010 (การ map endpoint→ราคานี้ต้องยืนยันใน Console) | https://docs.x.com/x-api/posts/delete-post ; https://docs.x.com/x-api/fundamentals/rate-limits ; https://docs.x.com/x-api/getting-started/pricing |
| Post editing | PARTIAL | `POST /2/tweets` + `edit_options.previous_post_id`; ต้องเป็น X Premium, โพสต์ของตัวเอง, ภายใน window (หน้า Edit Posts: 30 นาที/5 ครั้ง; changelog 2025-10-03: “created within the last hour” — ขัดกัน ใช้ค่าที่เข้มกว่า 30 นาที); แต่ละ edit ได้ post ID ใหม่; scheduled posts/polls แก้ไม่ได้ | https://docs.x.com/x-api/fundamentals/edit-posts ; https://docs.x.com/changelog |
| Rate limits | SUPPORTED | `POST /2/tweets` 100/15min per user, 10,000/24h per app; media initialize/append/finalize 1,875/15min per user; ดูหัวข้อ 1.4 | https://docs.x.com/x-api/fundamentals/rate-limits |
| API pricing | SUPPORTED | Pay-per-usage credits, ไม่มี subscription; Post create $0.015, with URL $0.200; ดูหัวข้อ 1.5 | https://docs.x.com/x-api/getting-started/pricing |
| App review / audit | NOT_SUPPORTED (ไม่มี review) | สมัครที่ console.x.com, ยอมรับ Developer Agreement, กรอก use case → ได้ credentials ทันที (เอกสารไม่ระบุขั้นตอน review/ระยะเวลา) | https://docs.x.com/x-api/getting-started/getting-access |
| Media requirements | SUPPORTED | รูป JPG/PNG/GIF/WEBP ≤5 MB; GIF ≤15 MB (chunked); วิดีโอ MP4 H.264 + AAC-LC, ≥0.5s, aspect 1:3–3:1; **ต้อง upload bytes (ไม่มี pull-from-URL)** | https://docs.x.com/x-api/media/quickstart/best-practices |
| Native scheduling | NOT_SUPPORTED (organic) | ไม่มี scheduled publish ใน v2 สำหรับ organic posts; มีเฉพาะ Ads API `scheduled_tweets` (ต้องมี ads account) → Dream Social ต้อง schedule เอง | https://docs.x.com/x-ads-api/creatives/reference |

**Additional fields**

| Item | Value | Source |
|---|---|---|
| Required account type | บัญชี X ปกติใดก็ได้; ขีดจำกัดวิดีโอ/ความยาวข้อความ/การ edit ขึ้นกับ X Premium ของ *ผู้โพสต์* (ไม่ใช่ API plan) | https://docs.x.com/x-api/media/introduction |
| Sandbox / test mode | PARTIAL — ไม่มี sandbox ที่โพสต์แบบ private บน X จริง; มี **API Playground** (local mock server, Go, `go install github.com/xdevplatform/playground/cmd/playground@latest`) ไม่ใช้เครดิต; ทดสอบจริงต้องใช้บัญชีทดสอบ (ตั้ง protected account เพื่อลดการมองเห็น — ประสิทธิผลต้องยืนยันเอง) | https://docs.x.com/tools/playground |
| Webhooks | SUPPORTED (เสียเงิน) — X Activity API / V2 Webhooks (`post.create` $0.005/event, `post.delete` ไม่คิดเงิน) | https://docs.x.com/x-api/activity/introduction ; https://docs.x.com/x-api/getting-started/pricing |
| Idempotency | SUPPORTED (best-effort) — header `Idempotency-Key` (1–255 printable ASCII) บน POST; replay ภายใน 24h คืน response เดิมพร้อม `idempotency-replayed: true`; **“When enabled for the calling app … otherwise the header is ignored”**; 409 conflict ระหว่าง in-flight | https://docs.x.com/x-api/posts/create-post |

### 1.3 Media requirements

| Type | Limits | Source |
|---|---|---|
| Image (`tweet_image`) | JPG, PNG, GIF, WEBP; ≤5 MB | https://docs.x.com/x-api/media/introduction |
| Animated GIF (`tweet_gif`) | ≤15 MB chunked / ≤5 MB simple; แนะนำ ≤1280x1080, ≤350 frames; 1 GIF ต่อโพสต์ | https://docs.x.com/x-api/media/quickstart/best-practices |
| Video (`tweet_video`) | default: 0.5s–20 นาที, 512 MB; Premium: ถึง 6 ชม., 16 GB; แนะนำ H.264 High, 30/60fps, AAC-LC 128 kbps; ข้อบังคับ: ≤60fps, 32x32–1280x1024, aspect 1:3–3:1, YUV 4:2:0, progressive, ไม่มี open GOP | https://docs.x.com/x-api/media/quickstart/best-practices |
| Chunked upload | segment ≤8 MB (multipart) หรือ ≤4 MB (JSON base64); ≤10,000 segments; `media_id` มี `expires_after_secs: 86400` | https://docs.x.com/x-api/media/quickstart/media-upload-chunked |
| Transfer method | Upload bytes เท่านั้น (ไม่มี pull-from-URL) | https://docs.x.com/x-api/media/quickstart/media-upload-chunked |
| Gotcha | upload สำเร็จไม่ได้แปลว่าโพสต์สำเร็จ: `POST /2/tweets` ตรวจ duration/size อีกครั้งตามสิทธิ์ผู้โพสต์ → 403 *“not allowed to post a video longer than N minutes”* | https://docs.x.com/x-api/media/introduction |

### 1.4 Rate limits (ต่อ 15 นาที ยกเว้นระบุ)

| Endpoint | Per app | Per user |
|---|---|---|
| `POST /2/tweets` | 10,000/24h | 100/15min |
| `DELETE /2/tweets/:id` | — | 50/15min |
| `GET /2/users/me` | — | 75/15min |
| `GET /2/tweets/:id` | 450 | 900 |
| `GET /2/tweets/analytics` | 300 | 300 |
| `POST /2/media/upload` (simple) | 50,000/24h | 500 |
| `GET /2/media/upload` (STATUS) | 100,000/24h | 1,000 |
| `POST /2/media/upload/initialize`, `/{id}/append`, `/{id}/finalize` | 180,000/24h | 1,875 |
| `GET /2/users/:id/tweets` | 10,000 | 900 |

429 คืน header `retry-after` และ body RFC 7807 (`limit_scope`, `limit_window`, `reset`, `retry_after`). Source: https://docs.x.com/x-api/fundamentals/rate-limits. หมายเหตุ: หน้า Integration guide (เก่ากว่า) ยังพูดถึง 200/15min และ “300 requests per 3 hours” — ขัดกับตาราง rate-limit ปัจจุบัน; ให้ใช้ตาราง rate-limit เป็นหลักและเคารพ header จริงตอน runtime (https://docs.x.com/x-api/posts/manage-tweets/integrate).

### 1.5 Pricing (pay-per-usage, USD)

| Item | Unit cost |
|---|---|
| Post: Create | $0.015 / request |
| **Post: Create (with URL)** | **$0.200 / request** |
| Post: Create (summoned) | $0.010 / request |
| Interaction: Delete | $0.010 / request |
| Content: Manage | $0.005 / request |
| Media Metadata | $0.005 / request |
| Posts: Read | $0.005 / resource (dedup ภายในวัน UTC เดียวกัน) |
| User: Read | $0.010 / resource |
| Owned Reads (เช่น `GET /2/users/{id}/tweets` ของเจ้าของแอปเอง) | $0.001 / resource |
| Webhook `post.create` | $0.005 / event |

- เติมเครดิตล่วงหน้า, ตั้ง spending limit และ auto-recharge ได้; balance ติดลบได้เล็กน้อยแล้ว request ถูก block. Pay-per-use cap 3M Post reads/เดือน. ไม่มี minimum spend. โบนัส: $20 เมื่อซื้อเครดิตครั้งแรก + match auto-recharge ครั้งแรกสูงสุด $50 (หมดอายุ 3 เดือน). Source: https://docs.x.com/x-api/getting-started/pricing ; https://docs.x.com/x-api/getting-started/free-credits
- **“Owned Reads” ราคาถูกเฉพาะเมื่อ user เป็น owner ของ developer app** — ใน self-hosted ที่ผู้ติดตั้งจัดการหลายบัญชี บัญชีลูกค้าจะคิดราคา read ปกติ.
- ข้อสังเกต: เกณฑ์ว่า “with URL” นับอย่างไร (ลิงก์ใน text? card?) — `UNVERIFIED`; ต้องทดสอบและดู usage ใน Console. ผลต่อ product: โพสต์ที่มีลิงก์แพงขึ้น ~13 เท่า — ควรแสดงค่าใช้จ่ายโดยประมาณใน composer.
- Endpoint→billing-category mapping สำหรับ analytics / media upload — `UNVERIFIED` (หน้า pricing บอกให้ดู rate ปัจจุบันใน Developer Console).

### 1.6 App review

ไม่มีขั้นตอน app review/audit: สมัครที่ console.x.com → ยอมรับ Developer Agreement and Policy → กรอกข้อมูล use case → สร้าง App → ได้ Client ID/Secret (Web App = confidential client). ต้องเปิด OAuth 2.0 ใน App settings และตั้ง Callback URL. App name/website จะแสดงเป็น “source label” ของโพสต์. Source: https://docs.x.com/x-api/getting-started/getting-access ; https://docs.x.com/x-api/posts/manage-tweets/integrate

### 1.7 Test / sandbox strategy

1. Unit/integration test กับ **API Playground** (local mock ของ X API v2, ไม่ใช้เครดิต, validate request ตาม OpenAPI) — เหมาะกับ CI.
2. End-to-end กับบัญชี X ทดสอบเฉพาะ (protected account) + spending limit ต่ำใน Console.
3. ทดสอบ post → `GET /2/tweets/{id}` → `DELETE /2/tweets/{id}` ทันที (มีค่าใช้จ่ายราว $0.015 + $0.005 + $0.010 ต่อรอบ).
4. ทดสอบกรณี reply/self-thread (first comment) และ `Idempotency-Key` ว่า app ของเรามี feature เปิดอยู่หรือไม่ (ดู header `idempotency-replayed`).

### 1.8 Risks

- ราคาอาจเปลี่ยนได้ทุกเมื่อ (*“Prices are subject to change”*) → ต้องมี cost guard + spending limit.
- Reply restriction ของ self-serve อาจทำให้ “first comment” / thread ใช้ไม่ได้.
- Rotating refresh token: race condition ระหว่าง worker ทำให้ user หลุดการเชื่อมต่อ.
- OAuth 1.0a retire 2027-03-31 — อย่า implement 1.0a.
- เอกสาร rate limit บางหน้าขัดกันเอง (integration guide vs rate-limits table).

---

## 2. TikTok — Content Posting API

### 2.1 Summary

TikTok มีโหมดโพสต์ 2 แบบ: **Direct Post** (scope `video.publish`, แอปโพสต์ให้ทันทีตาม privacy ที่ user เลือก) และ **Upload / inbox draft** (scope `video.upload`, ส่งเข้า inbox ให้ user ไปกดโพสต์เองในแอป TikTok). รองรับวิดีโอ และรูปภาพแบบ photo post (สูงสุด 35 รูป, `PULL_FROM_URL` เท่านั้น). **ไม่มี text-only post, ไม่มี delete/edit API, ไม่มี comment API ในชุด Content Posting.** Direct Post ก่อนผ่าน audit จะถูกบังคับเป็น `SELF_ONLY`, บัญชีต้องเป็น private และจำกัด 5 users/24h. นอกเหนือจาก audit ยังต้องผ่าน **app review** ก่อนแอปจะใช้ API ได้ และ guideline ของ TikTok ห้ามแอปที่ใช้ภายในทีม/ส่วนตัว — ประเด็นนี้กระทบโมเดล self-hosted โดยตรง.

### 2.2 Capability table

| Capability | Status | Notes | Source |
|---|---|---|---|
| OAuth connection | SUPPORTED | Login Kit (OAuth 2.0 authorization code). Web: redirect ไป `https://www.tiktok.com/v2/auth/authorize/` พร้อม `client_key, scope (comma-separated), redirect_uri, state, response_type=code`; redirect URI ต้องเป็น https, static, ≤10 URIs. แลก code ที่ `POST https://open.tiktokapis.com/v2/oauth/token/` (form-urlencoded, ใช้ client_secret; `code_verifier` (PKCE) บังคับเฉพาะ mobile/desktop). Scopes: `user.info.basic` (default), `video.publish` (Direct Post), `video.upload` (draft), `video.list` (อ่านวิดีโอ/สถิติ), `user.info.profile`, `user.info.stats` | https://developers.tiktok.com/docs/en/login-kit-web ; https://developers.tiktok.com/docs/en/oauth-get-a-user-access-token ; https://developers.tiktok.com/docs/en/content-posting-api-overview ; https://developers.tiktok.com/docs/en/tiktok-api-v2-get-user-info |
| Token refresh | SUPPORTED | `grant_type=refresh_token` ที่ `/v2/oauth/token/`; **refresh token rotate ทุกครั้ง** — token เก่าใช้ไม่ได้ทันที ต้องบันทึกตัวใหม่เสมอ | https://developers.tiktok.com/docs/en/oauth-user-access-token-management ; https://developers.tiktok.com/docs/en/oauth-refresh-a-user-access-token |
| Token expiration | SUPPORTED | Access token 2 ชั่วโมง (`expires_in`), refresh token 180 วัน (`refresh_expires_in`) | https://developers.tiktok.com/docs/en/oauth-user-access-token-management |
| Account validation | SUPPORTED | `GET /v2/user/info/?fields=open_id,union_id,display_name,username,...` และ `POST /v2/post/publish/creator_info/query/` (บังคับเรียกก่อน Direct Post ทุกครั้ง: nickname, privacy options, `max_video_post_duration_sec`) | https://developers.tiktok.com/docs/en/tiktok-api-v2-get-user-info ; https://developers.tiktok.com/docs/en/content-posting-api-reference-query-creator-info |
| Text publishing | NOT_SUPPORTED | ไม่มี text-only post; caption แนบกับวิดีโอ/รูปเท่านั้น | https://developers.tiktok.com/docs/en/content-posting-api-overview |
| Image publishing | SUPPORTED | `POST /v2/post/publish/content/init/` `media_type=PHOTO`, `post_mode=DIRECT_POST\|MEDIA_UPLOAD`; WebP/JPEG, `PULL_FROM_URL` จาก domain ที่ verify แล้วเท่านั้น | https://developers.tiktok.com/docs/en/content-posting-api-reference-photo-post ; https://developers.tiktok.com/docs/en/content-posting-api-media-requirements |
| Video publishing | SUPPORTED | `POST /v2/post/publish/video/init/` (Direct) หรือ `/v2/post/publish/inbox/video/init/` (draft); `FILE_UPLOAD` (PUT chunk ไป `upload_url`) หรือ `PULL_FROM_URL` | https://developers.tiktok.com/docs/en/content-posting-api-reference-direct-post ; https://developers.tiktok.com/docs/en/content-posting-api-get-started-upload-content |
| Carousel / multi-image | SUPPORTED | Photo post ได้สูงสุด 35 รูป + `photo_cover_index` | https://developers.tiktok.com/docs/en/content-posting-api-reference-photo-post |
| Reels / short video | SUPPORTED | วิดีโอ TikTok คือ short video โดยธรรมชาติ; ความยาวสูงสุดตาม creator (3/5/10 นาที) | https://developers.tiktok.com/docs/en/content-posting-api-media-requirements |
| Stories | NOT_SUPPORTED | ไม่มี Stories ใน Content Posting API docs | https://developers.tiktok.com/docs/en/content-posting-api-overview |
| First comment | NOT_SUPPORTED | ไม่มี comment endpoint ใน Content Posting API (มีแค่ `disable_comment`) | https://developers.tiktok.com/docs/en/content-posting-api-reference-direct-post |
| Analytics / insights | PARTIAL | `POST /v2/video/query/` / `/v2/video/list/` (scope `video.list`): `like_count, comment_count, share_count, view_count`; `/v2/user/info/` (`user.info.stats`): follower/likes/video counts. ไม่มี impressions/reach/watch-time ใน API นี้ | https://developers.tiktok.com/docs/en/tiktok-api-v2-video-query ; https://developers.tiktok.com/docs/en/tiktok-api-v2-video-object ; https://developers.tiktok.com/docs/en/tiktok-api-v2-get-user-info |
| Post deletion | NOT_SUPPORTED | ไม่มี delete endpoint ใน Content Posting API reference (มีแค่ cancel URL-pull ระหว่างดาวน์โหลด) | https://developers.tiktok.com/docs/en/content-posting-api-reference-cancel-url-pull |
| Post editing | NOT_SUPPORTED | ไม่มี update endpoint | https://developers.tiktok.com/docs/en/content-posting-api-overview |
| Rate limits | SUPPORTED | video/photo init 6 req/min ต่อ user token; status fetch 30/min; creator_info 20/min; user/info, video/query, video/list 600/min (sliding 1 นาที); + posting cap ~15 posts/วัน/creator (shared ทุกแอป) และ active-creator cap ต่อแอป | https://developers.tiktok.com/docs/en/content-posting-api-reference-direct-post ; https://developers.tiktok.com/docs/en/content-posting-api-reference-get-video-status ; https://developers.tiktok.com/docs/en/content-posting-api-reference-query-creator-info ; https://developers.tiktok.com/docs/en/tiktok-api-v2-rate-limit ; https://developers.tiktok.com/docs/en/content-sharing-guidelines |
| API pricing | UNVERIFIED | ไม่พบหน้าราคาในเอกสารทางการ (ไม่มีการกล่าวถึงค่าธรรมเนียม) — ต้องตรวจ TikTok Developer Terms of Service | https://developers.tiktok.com/docs/en/content-posting-api-overview |
| App review / audit | SUPPORTED (บังคับ) | (1) **App review** ก่อนใช้ API: ต้องมีเว็บไซต์จริง, privacy policy/ToS, demo video (≤5 ไฟล์, ≤50 MB) ที่ใช้ sandbox, ใช้เวลา “several days to two weeks”; (2) **Content Posting API audit** เพื่อปลด private-only. Guideline: “Apps must not be for private or personal use”, “A utility tool to help upload contents to the account(s) you or your team manages” = ❌ | https://developers.tiktok.com/docs/en/app-review-guidelines ; https://developers.tiktok.com/docs/en/getting-started-faq ; https://developers.tiktok.com/docs/en/content-sharing-guidelines |
| Media requirements | SUPPORTED | วิดีโอ MP4/WebM/MOV, H.264/H.265/VP8/VP9, 23–60 fps, 360–4096 px, ≤10 นาที, ≤4 GB; รูป WebP/JPEG ≤1080p ≤20 MB; ดู 2.3 | https://developers.tiktok.com/docs/en/content-posting-api-media-requirements |
| Native scheduling | NOT_SUPPORTED | ไม่มีพารามิเตอร์ schedule ใน init; Dream Social ต้อง schedule เอง | https://developers.tiktok.com/docs/en/content-posting-api-reference-direct-post |

**Additional fields**

| Item | Value | Source |
|---|---|---|
| Required account type | บัญชี TikTok ใดก็ได้ที่ authorize แอป; ก่อน audit บัญชีต้องเป็น **private** ตอนโพสต์ | https://developers.tiktok.com/docs/en/content-sharing-guidelines |
| Sandbox / test mode | PARTIAL — Sandbox (สูงสุด 5 sandbox, 10 target users) ใช้ทดสอบโดยไม่ต้อง review แต่ *“Sandbox mode does not offer access to Content Posting API for public videos”*; Direct Post ก่อน audit = `SELF_ONLY` (เหมาะกับการทดสอบแบบไม่โพสต์สาธารณะ) | https://developers.tiktok.com/docs/en/add-a-sandbox ; https://developers.tiktok.com/docs/en/content-posting-api-get-started |
| Webhooks | SUPPORTED — `post.publish.failed`, `post.publish.inbox_delivered`, `post.publish.complete`, `post.publish.publicly_available`, `post.publish.no_longer_publicaly_available`; HTTPS callback, ต้องตอบ 200 ทันที, retry ≤72h, at-least-once (ต้อง idempotent) | https://developers.tiktok.com/docs/en/content-posting-api-track-post-status ; https://developers.tiktok.com/docs/en/webhooks-overview |
| Idempotency | NOT_SUPPORTED — ไม่มี idempotency key ใน init; ตัวระบุคือ `publish_id` ที่ได้หลัง init | https://developers.tiktok.com/docs/en/content-posting-api-reference-direct-post |

### 2.3 Media requirements

| Item | Requirement | Source |
|---|---|---|
| Video format/codec | MP4 (แนะนำ), WebM, MOV; H.264 (แนะนำ), H.265, VP8, VP9 | https://developers.tiktok.com/docs/en/content-posting-api-media-requirements |
| Frame rate / size | 23–60 fps; 360–4096 px ทั้งกว้างและสูง | https://developers.tiktok.com/docs/en/content-posting-api-media-requirements |
| Duration | ≤10 นาที; ทุก creator ได้ 3 นาที บางคนได้ 5/10 นาที → ใช้ `max_video_post_duration_sec` จาก creator_info | https://developers.tiktok.com/docs/en/content-posting-api-media-requirements ; https://developers.tiktok.com/docs/en/content-posting-api-reference-query-creator-info |
| Video file size | ≤4 GB | https://developers.tiktok.com/docs/en/content-posting-api-media-requirements |
| Photo | WebP/JPEG, ≤1080p, ≤20 MB/รูป, ≤35 รูป, PULL_FROM_URL เท่านั้น | https://developers.tiktok.com/docs/en/content-posting-api-media-requirements |
| Caption | วิดีโอ `title` ≤2,200 UTF-16 runes; photo `title` ≤90, `description` ≤4,000 | https://developers.tiktok.com/docs/en/content-posting-api-reference-direct-post ; https://developers.tiktok.com/docs/en/content-posting-api-reference-photo-post |
| FILE_UPLOAD chunks | chunk 5–64 MB (chunk สุดท้าย ≤128 MB), 1–1,000 chunks, ส่งตามลำดับ; ไฟล์ <5 MB ส่งก้อนเดียว, >64 MB ต้องแบ่ง; `upload_url` อายุ 1 ชั่วโมง; ตอบ 206 ต่อ chunk และ 201 เมื่อครบ | https://developers.tiktok.com/docs/en/content-posting-api-reference-send-video-file ; https://developers.tiktok.com/docs/en/content-posting-api-media-transfer-guide |
| PULL_FROM_URL | URL ต้องอยู่ใต้ domain/URL-prefix ที่ verify ownership (DNS TXT) ใน Developer Portal, HTTPS, **ห้าม redirect (3xx = invalid)**, ต้องเข้าถึงได้ตลอดการดาวน์โหลด (timeout 1 ชม.); ถ้า media อยู่บน server อยู่แล้ว guideline ให้ใช้ PULL_FROM_URL | https://developers.tiktok.com/docs/en/content-posting-api-media-transfer-guide ; https://developers.tiktok.com/docs/en/content-sharing-guidelines |
| Content rules | ห้ามใส่ watermark/logo/promotional branding ลงใน content | https://developers.tiktok.com/docs/en/content-sharing-guidelines |

### 2.4 Rate limits

| Endpoint | Limit | Source |
|---|---|---|
| `/v2/post/publish/video/init/` | 6 req/min ต่อ user access token | https://developers.tiktok.com/docs/en/content-posting-api-reference-direct-post |
| `/v2/post/publish/inbox/video/init/` | 6 req/min ต่อ user token | https://developers.tiktok.com/docs/en/content-posting-api-reference-upload-video |
| `/v2/post/publish/content/init/` | 6 req/min ต่อ user token | https://developers.tiktok.com/docs/en/content-posting-api-reference-photo-post |
| `/v2/post/publish/status/fetch/` | 30 req/min ต่อ user token | https://developers.tiktok.com/docs/en/content-posting-api-reference-get-video-status |
| `/v2/post/publish/creator_info/query/` | 20 req/min ต่อ user token | https://developers.tiktok.com/docs/en/content-posting-api-reference-query-creator-info |
| `/v2/user/info/`, `/v2/video/query/`, `/v2/video/list/` | 600 req/min (sliding window) | https://developers.tiktok.com/docs/en/tiktok-api-v2-rate-limit |
| Posting cap | ~15 posts/วัน/creator via Direct Post (shared ข้ามแอป); active-creator cap/24h ต่อแอปตามที่ประเมินใน audit form; unaudited: 5 users/24h | https://developers.tiktok.com/docs/en/content-sharing-guidelines |
| Draft cap | ≤5 pending drafts/user/24h (`spam_risk_too_many_pending_share`) | https://developers.tiktok.com/docs/en/content-posting-api-get-started-upload-content |

### 2.5 Pricing

UNVERIFIED — ไม่พบข้อมูลราคาหรือ paid tier ใน developers.tiktok.com สำหรับ Content Posting API. สิ่งที่ต้องตรวจ: TikTok Developer Terms of Service (https://www.tiktok.com/legal/page/global/tik-tok-developer-terms-of-service/en) ว่ามีค่าธรรมเนียม/ข้อจำกัดเชิงพาณิชย์หรือไม่.

### 2.6 App review & audit

- **App review (ทุกแอป)**: ต้องมีชื่อแอปที่ไม่อ้างถึง TikTok, icon, description, เว็บไซต์ทางการที่ “fully developed” (ไม่ใช่ landing/login page) พร้อมลิงก์ Privacy Policy & ToS ที่มองเห็นได้, redirect URI, คำอธิบายการใช้แต่ละ product/scope และ demo video end-to-end (แอปที่ยังไม่เคยอนุมัติต้องอัด demo จาก sandbox); “Apps that are still in development or testing will not be approved”. ระยะเวลา: “several days to two weeks”. Source: https://developers.tiktok.com/docs/en/app-review-guidelines ; https://developers.tiktok.com/docs/en/getting-started-faq
- **Content Posting API audit (Direct Post public)**: ต้อง implement UX บังคับ: แสดง nickname ของ creator, privacy dropdown ที่ *ไม่มีค่า default* และมาจาก `privacy_level_options`, toggle Comment/Duet/Stitch ไม่ติ๊กไว้ก่อน, commercial content disclosure (Your Brand / Branded Content), ข้อความยินยอม *“By posting, you agree to TikTok's Music Usage Confirmation”*, preview, แจ้งผู้ใช้ว่ารอ process หลายนาที, poll status/webhook. ระยะเวลา audit — UNVERIFIED (ไม่ระบุในเอกสาร). Source: https://developers.tiktok.com/docs/en/content-sharing-guidelines ; https://developers.tiktok.com/docs/en/content-posting-api-get-started
- **ผลต่อ Dream Social (self-hosted)**: ผู้ติดตั้งแต่ละรายต้องมี TikTok developer app + ผ่าน review/audit เอง; instance ที่ใช้เฉพาะทีมตัวเองเข้าข่าย “utility tool … you or your team manages” ซึ่ง TikTok ระบุว่าไม่ยอมรับ → ควรวาง TikTok เป็นโหมด **draft upload (`video.upload`)** หรือ **private Direct Post** เป็นค่าเริ่มต้น และระบุชัดใน UI ว่าการโพสต์สาธารณะต้องผ่าน audit.

### 2.7 Test / sandbox strategy

1. สร้าง Sandbox ใน Developer Portal, เพิ่ม target users (≤10 บัญชีที่เป็นเจ้าของ) และ authorize ผ่าน Login Kit.
2. ตั้งบัญชีทดสอบเป็น **private**; Direct Post จะเป็น `SELF_ONLY` อัตโนมัติ (unaudited) → ไม่เผยแพร่สาธารณะ.
3. ทดสอบ PULL_FROM_URL ด้วย sample video ของ TikTok ได้โดยไม่ต้อง verify domain (ตามที่เอกสาร Transfer Media Files ระบุ) จากนั้นทดสอบกับ domain ของตัวเองหลัง verify. Source: https://developers.tiktok.com/docs/en/content-posting-api-media-transfer-guide
4. ทดสอบ draft flow (`video.upload`) ซึ่งไม่ต้อง audit และ user เป็นคนกดโพสต์เอง.
5. เนื่องจากไม่มี delete API — โพสต์ทดสอบต้องลบด้วยมือในแอป TikTok.

### 2.8 Risks

- **Blocker**: นโยบายห้ามแอปใช้ภายใน/ส่วนตัว + audit บังคับ → อาจไม่สามารถเปิด public Direct Post ใน self-hosted instance ได้.
- ไม่มี delete/edit → การ “ยกเลิก” โพสต์ที่ publish แล้วทำไม่ได้จาก Dream Social.
- โพสต์ส่วนตัว (`SELF_ONLY`) ไม่ได้ `publicaly_available_post_id` → reconcile ด้วย post ID ไม่ได้ (ดูหัวข้อ Implementation).
- Moderation อาจใช้เวลาหลายชั่วโมง; TikTok ไม่คืน post ID จนกว่า moderation เสร็จ.
- ต้อง host media บน domain ที่ verify แล้วและไม่มี redirect (CDN signed URL ที่ redirect จะ fail).

---

## 3. YouTube — YouTube Data API v3

### 3.1 Summary

YouTube รองรับการ upload วิดีโอ (รวม Shorts) ผ่าน `videos.insert` แบบ resumable upload, แก้ metadata (`videos.update`), ลบ (`videos.delete`), comment (`commentThreads.insert`) และตั้งเวลาเผยแพร่ native (`status.publishAt`). ข่าวสำคัญจาก revision history: **(1) 2026-06-01 แยก quota bucket — `videos.insert` = 1 unit/call, default 100 uploads/day และ 100/min ต่อ project; (2) 2026-11-02 ยกเลิกนโยบาย “unverified API project → private only” (นโยบายที่ประกาศ 2020-07-28).** อย่างไรก็ตาม Google OAuth app verification ยังจำเป็นสำหรับ sensitive scopes เมื่อเปิดให้ผู้ใช้ภายนอก. Community/text/image “posts” resource ยังเป็น pilot เฉพาะ partner (GA วางแผนปี 2027).

### 3.2 Capability table

| Capability | Status | Notes | Source |
|---|---|---|---|
| OAuth connection | SUPPORTED | Google OAuth 2.0 web-server flow: `https://accounts.google.com/o/oauth2/v2/auth` + `access_type=offline` (จึงได้ refresh token), `include_granted_scopes=true`, `state`; token `https://oauth2.googleapis.com/token`. Scopes: `https://www.googleapis.com/auth/youtube.upload` (insert เท่านั้น), `.../auth/youtube.force-ssl` หรือ `.../auth/youtube` (update/delete/comment), `.../auth/yt-analytics.readonly` (analytics), `.../auth/youtube.readonly` (อ่าน). PKCE รองรับใน Google OAuth (ไม่ได้ตรวจหน้าสำหรับ web server — แนะนำใช้ร่วม state) | https://developers.google.com/youtube/v3/guides/auth/server-side-web-apps ; https://developers.google.com/youtube/v3/docs/videos/insert ; https://developers.google.com/youtube/v3/docs/videos/update ; https://developers.google.com/youtube/analytics/reference/reports/query |
| Token refresh | SUPPORTED | `grant_type=refresh_token` ที่ `oauth2.googleapis.com/token`; refresh token ได้มาเฉพาะการ authorize ครั้งแรก (ใช้ `prompt=consent` เพื่อขอใหม่); limit 100 refresh tokens ต่อ Google Account ต่อ client ID — เกินแล้วตัวเก่าสุดถูก invalidate เงียบๆ | https://developers.google.com/youtube/v3/guides/auth/server-side-web-apps ; https://developers.google.com/identity/protocols/oauth2 |
| Token expiration | SUPPORTED | Access token สั้น (ตัวอย่าง `expires_in: 3920` วินาที — ใช้ค่า `expires_in` จริง); refresh token ใช้ได้จนกว่าถูก revoke/ไม่ใช้ 6 เดือน/เปลี่ยนรหัส (Gmail scopes)/เกิน limit; **โปรเจกต์ consent screen สถานะ “Testing” (external) → refresh token หมดอายุใน 7 วัน** | https://developers.google.com/youtube/v3/guides/auth/server-side-web-apps ; https://developers.google.com/identity/protocols/oauth2 |
| Account validation | SUPPORTED | `channels.list?part=snippet,contentDetails&mine=true` (คืน channel id, title, `contentDetails.relatedPlaylists.uploads`) | https://developers.google.com/youtube/v3/docs/channels/list ; https://developers.google.com/youtube/v3/docs/channels |
| Text publishing | PARTIAL | `posts` resource (text/image posts) อยู่ใน **pilot เฉพาะ approved Google Cloud projects**; GA วางแผนปี 2027 → ถือว่าใช้ไม่ได้สำหรับ Dream Social ตอนนี้ | https://developers.google.com/youtube/v3/docs/posts ; https://developers.google.com/youtube/v3/revision_history |
| Image publishing | PARTIAL | เช่นเดียวกับ text (posts pilot, 1–10 รูป); `thumbnails.set` ใช้ตั้งภาพปกวิดีโอเท่านั้น | https://developers.google.com/youtube/v3/docs/posts |
| Video publishing | SUPPORTED | `POST https://www.googleapis.com/upload/youtube/v3/videos?uploadType=resumable&part=snippet,status` (resumable) ; ไฟล์ ≤256 GiB, MIME `video/*` หรือ `application/octet-stream` | https://developers.google.com/youtube/v3/docs/videos/insert ; https://developers.google.com/youtube/v3/guides/using_resumable_upload_protocol |
| Carousel / multi-image | NOT_SUPPORTED | ไม่มีใน Data API (ยกเว้น posts pilot) | https://developers.google.com/youtube/v3/docs/posts |
| Reels / short video (Shorts) | PARTIAL | ไม่มี API flag “Shorts”; YouTube จัดวิดีโอ **square หรือ vertical ยาว ≤3 นาที** เป็น Shorts อัตโนมัติ (อัปโหลดหลัง 2024-10-15). Shorts >1 นาทีที่มี copyright claim จะถูก block ทั่วโลก. `thumbnails.set` รองรับ custom thumbnail ของ Shorts แล้ว (2026-11-03). การใส่ `#Shorts` ไม่ปรากฏในเอกสารทางการ (มีแต่บล็อกภายนอก) | https://support.google.com/youtube/answer/12779649?hl=en ; https://support.google.com/youtube/answer/15424877?hl=en ; https://developers.google.com/youtube/v3/revision_history |
| Stories | NOT_SUPPORTED | ไม่มีใน Data API | https://developers.google.com/youtube/v3/docs/videos |
| First comment | SUPPORTED | `commentThreads.insert?part=snippet` + `snippet.videoId`, `topLevelComment.snippet.textOriginal` (1–10,000 ตัวอักษร); scope `youtube.force-ssl`; quota 50 units | https://developers.google.com/youtube/v3/docs/commentThreads/insert ; https://developers.google.com/youtube/v3/determine_quota_cost |
| Analytics / insights | SUPPORTED | Data API `videos.list?part=statistics` (viewCount, likeCount, commentCount; quota 1) / `videos.batchGetStats` (quota bucket แยก 10,000/วัน); YouTube Analytics API v2 `reports.query`: views, engagedViews, estimatedMinutesWatched, averageViewDuration, likes, comments, shares, subscribersGained/Lost ฯลฯ (scope `yt-analytics.readonly`) | https://developers.google.com/youtube/v3/docs/videos ; https://developers.google.com/youtube/v3/revision_history ; https://developers.google.com/youtube/analytics/metrics ; https://developers.google.com/youtube/analytics/reference/reports/query |
| Post deletion | SUPPORTED | `DELETE https://youtube.googleapis.com/youtube/v3/videos?id=...` → 204; quota 50; scope youtube/force-ssl | https://developers.google.com/youtube/v3/docs/videos/delete ; https://developers.google.com/youtube/v3/determine_quota_cost |
| Post editing | SUPPORTED | `videos.update` (PUT, quota 50); ระวัง: part ที่ส่งจะ overwrite — field ที่ไม่ส่งใน snippet จะถูกล้าง (description, tags) | https://developers.google.com/youtube/v3/docs/videos/update ; https://developers.google.com/youtube/v3/determine_quota_cost |
| Rate limits | SUPPORTED | Quota ต่อ project/วัน (reset เที่ยงคืน Pacific Time): videos.insert 100/day (+100/min), search.list 100/day, อื่นๆ รวม 10,000 units/day | https://developers.google.com/youtube/v3/determine_quota_cost ; https://developers.google.com/youtube/v3/docs/videos/insert |
| API pricing | SUPPORTED (ไม่มีค่าใช้จ่าย USD ในเอกสาร) | ใช้ระบบ quota; ขอเพิ่มผ่าน Audit and Quota Extension Form (ต้องผ่าน compliance audit). ไม่พบราคา USD | https://developers.google.com/youtube/v3/guides/quota_and_compliance_audits ; https://developers.google.com/youtube/v3/determine_quota_cost |
| App review / audit | PARTIAL | (1) **Google OAuth verification** สำหรับ sensitive scopes ก่อนเปิดให้ผู้ใช้ทั่วไป — ไม่ verify จะเจอ unverified-app screen และ user cap (100 new users); เอกสารระบุว่าบาง verification “might require several months”. (2) **YouTube API compliance audit** จำเป็นเฉพาะเมื่อต้องการ quota เกิน default; ไม่จำเป็นต้อง audit เพื่ออัปโหลด public/unlisted อีกต่อไป | https://support.google.com/cloud/answer/7454865?hl=en ; https://developers.google.com/identity/protocols/oauth2/production-readiness/sensitive-scope-verification ; https://developers.google.com/youtube/v3/guides/quota_and_compliance_audits |
| Media requirements | SUPPORTED | ≤256 GiB (API); YouTube Help: ≤256 GB หรือ 12 ชม.; บัญชีไม่ verify ≤15 นาที; ต้อง upload bytes (ไม่มี pull-from-URL) | https://developers.google.com/youtube/v3/docs/videos/insert ; https://support.google.com/youtube/answer/71673?hl=en |
| Native scheduling | SUPPORTED | `status.privacyStatus=private` + `status.publishAt` (ISO 8601) สำหรับวิดีโอที่ยังไม่เคย publish; เวลาย้อนหลังจะ publish ทันที | https://developers.google.com/youtube/v3/docs/videos |

**Additional fields**

| Item | Value | Source |
|---|---|---|
| Required account type | Google Account ที่มี YouTube channel; วิดีโอ >15 นาทีต้อง verify บัญชี (โทรศัพท์) | https://support.google.com/youtube/answer/71673?hl=en |
| Sandbox / test mode | PARTIAL — ไม่มี sandbox; แต่ **อัปโหลดด้วย `status.privacyStatus: "private"` ได้เสมอ** (ไม่เผยแพร่สาธารณะ); OAuth consent screen “Testing” + test users สำหรับ dev (refresh token 7 วัน) | https://developers.google.com/youtube/v3/docs/videos ; https://developers.google.com/identity/protocols/oauth2 |
| Webhooks | PARTIAL — PubSubHubbub push สำหรับ “channel uploads a video / updates title / description” (topic `https://www.youtube.com/xml/feeds/videos.xml?channel_id=...`); ไม่มี webhook สถานะ processing | https://developers.google.com/youtube/v3/guides/push_notifications |
| Idempotency | NOT_SUPPORTED — ไม่มี idempotency key; resumable session URI ช่วย resume ได้ และการ query สถานะ (PUT ว่าง + `Content-Range: bytes */N`) คืน response เดิมถ้า upload เสร็จแล้ว; YouTube อาจ reject วิดีโอซ้ำด้วย `rejectionReason=duplicate` | https://developers.google.com/youtube/v3/guides/using_resumable_upload_protocol ; https://developers.google.com/youtube/v3/docs/videos |

### 3.3 Media requirements

| Item | Requirement | Source |
|---|---|---|
| Max size | 256 GiB (API) / “256 GB or 12 hours, whichever is less” (Help Center) | https://developers.google.com/youtube/v3/docs/videos/insert ; https://support.google.com/youtube/answer/71673?hl=en |
| Duration | default ≤15 นาที; verified account ยาวกว่านั้นได้ | https://support.google.com/youtube/answer/71673?hl=en |
| MIME | `video/*`, `application/octet-stream` | https://developers.google.com/youtube/v3/docs/videos/insert |
| Shorts | square หรือ vertical, ≤3 นาที | https://support.google.com/youtube/answer/12779649?hl=en ; https://support.google.com/youtube/answer/15424877?hl=en |
| Thumbnails | `thumbnails.set` ≤50 MB (เพิ่มจาก 2 MB เมื่อ 2026-09-14) | https://developers.google.com/youtube/v3/revision_history |
| Transfer | Upload bytes (resumable protocol); session URI มีอายุจำกัด (หมดอายุ → 404 ต้องเริ่มใหม่) | https://developers.google.com/youtube/v3/guides/using_resumable_upload_protocol |
| Container/codec ที่แนะนำ | UNVERIFIED — หน้า “Supported YouTube file formats” (support.google.com/youtube/answer/1722171) fetch แล้วไม่ได้เนื้อหา ต้องตรวจซ้ำ | — |

### 3.4 Rate limits / quota

| Method | Cost | Bucket |
|---|---|---|
| `videos.insert` | 1 per call | Video Uploads bucket: default 100/day, 100/min ต่อ project |
| `search.list` | 1 per call | bucket แยก 100/day |
| `videos.list`, `channels.list` | 1 | 10,000 units/day รวม |
| `videos.update`, `videos.delete`, `commentThreads.insert`, `thumbnails.set`, `playlistItems.insert` | 50 | 10,000 units/day รวม |
| `captions.insert` | 400 | 10,000 units/day รวม |
| `videos.batchGetStats` | 1 | bucket แยก 10,000/day |

ทุก request (รวม invalid) กิน quota อย่างน้อย 1; reset เที่ยงคืน PT. Source: https://developers.google.com/youtube/v3/determine_quota_cost ; https://developers.google.com/youtube/v3/docs/videos/insert ; https://developers.google.com/youtube/v3/revision_history. **ผลกระทบ**: 100 uploads/วัน/โปรเจกต์ ใช้ร่วมกันทุก channel ใน instance เดียวกัน → ต้อง quota-aware scheduler.

### 3.5 Pricing

ไม่มีค่าใช้จ่ายเป็น USD ในเอกสาร YouTube Data API — ใช้ quota allocation ต่อ Google Cloud project; ขอเพิ่มต้องผ่าน audit. (ราคา Google Cloud project เองไม่เกี่ยว — เอกสารไม่ระบุว่าต้องเปิด billing). Source: https://developers.google.com/youtube/v3/guides/quota_and_compliance_audits

### 3.6 App review

- **Google OAuth verification**: scopes YouTube (`youtube.upload`, `youtube.force-ssl`) จัดเป็น sensitive (เอกสาร Google ยกตัวอย่าง “deleting a YouTube video” เป็น sensitive scope). ต้องมี privacy policy, domain verification, branding, video demonstration และ justification ต่อ scope. Unverified app: แสดงหน้าคำเตือน และ user cap. ไม่ต้อง verify ถ้า “Apps in development … Personal mode … Internal apps (Workspace)”. ระยะเวลา: “might require several months” (เป็นถ้อยคำทั่วไป ไม่ใช่ SLA). Source: https://support.google.com/cloud/answer/7454865?hl=en ; https://developers.google.com/identity/protocols/oauth2/production-readiness/sensitive-scope-verification
- **YouTube compliance audit**: จำเป็นเมื่อขอ quota เพิ่ม (Audit and Quota Extension Form); ไม่จำเป็นสำหรับ public upload อีกแล้ว. Source: https://developers.google.com/youtube/v3/guides/quota_and_compliance_audits
- **Self-hosted**: ผู้ติดตั้งแต่ละรายสร้าง Google Cloud project ของตัวเอง; ถ้าใช้เฉพาะทีม (≤100 users) อาจอยู่สถานะ unverified ได้แต่มีหน้าจอเตือน; ถ้าค้าง “Testing” refresh token หมดทุก 7 วัน → ต้องแนะนำให้ publish consent screen เป็น “In production”.

### 3.7 Test / sandbox strategy

1. สร้าง Google Cloud project แยกสำหรับ dev (ตามคำแนะนำของ Google), consent screen Testing + test users.
2. อัปโหลดด้วย `privacyStatus: private` เสมอใน test, ตรวจ `processingDetails`/`status.uploadStatus`, แล้ว `videos.delete`.
3. ทดสอบ scheduled publish ด้วย `publishAt` ล่วงหน้าไกลๆ แล้วลบก่อนถึงเวลา.
4. เฝ้า quota usage ใน Cloud Console (100 uploads/day).

### 3.8 Risks

- `privacyStatus` default = **public** → bug ที่ลืมส่ง status จะโพสต์สาธารณะทันที.
- Quota 100 uploads/day ต่อ project — คอขวดสำหรับ agency ที่มีหลาย channel.
- Refresh token 7 วันในโหมด Testing และ limit 100 refresh tokens/บัญชี/client.
- `videos.update` ล้าง field ที่ไม่ส่ง — ต้อง read-modify-write ทั้ง part.
- `paidProductPlacementDetails.hasPaidProductPlacement` ไม่ default เป็น false แล้ว (2026-11) — ควรส่งค่าเสมอ.

---

## 4. LinkedIn — Posts API / Community Management API

### 4.1 Summary

การโพสต์ในนาม **Company Page (organization)** ใช้ **Posts API** (`POST https://api.linkedin.com/rest/posts`, author = `urn:li:organization:{id}`) ซึ่งต้องได้สิทธิ์ `w_organization_social` จาก **Community Management API** (ส่วนหนึ่งของ LinkedIn Marketing API Program — ชื่อเดิมคือ Marketing Developer Platform/MDP) และ member ที่ authorize ต้องมี Page role `ADMINISTRATOR`, `DIRECT_SPONSORED_CONTENT_POSTER` หรือ `CONTENT_ADMIN`. การโพสต์ในนาม **บุคคล** ใช้ `w_member_social` (มีใน Community Management API หรือ self-serve product “Share on LinkedIn”). ทุก call ต้องมี `Linkedin-Version: YYYYMM` (latest **202611**) และ `X-Restli-Protocol-Version: 2.0.0`. Media ต้อง upload ก่อนผ่าน Images API / Videos API / Documents API แล้วอ้าง URN ในโพสต์. ไม่มี native scheduling, ไม่มี private sandbox.

### 4.2 Capability table

| Capability | Status | Notes | Source |
|---|---|---|---|
| OAuth connection | SUPPORTED | 3-legged OAuth 2.0 Authorization Code: authorize `https://www.linkedin.com/oauth/v2/authorization`, token `https://www.linkedin.com/oauth/v2/accessToken`. Scopes สำหรับ Page: `w_organization_social r_organization_social rw_organization_admin` (+ `w_organization_social_feed r_organization_social_feed` สำหรับ comment); สำหรับบุคคล: `w_member_social` (+ `openid profile` เพื่อหา person URN). ผู้ใช้ต้องยินยอม *ทุก* scope ที่ขอ (เลือกบางตัวไม่ได้). PKCE ไม่ได้กล่าวถึงในหน้า 3-legged flow — UNVERIFIED | https://learn.microsoft.com/en-us/linkedin/shared/authentication/authorization-code-flow ; https://learn.microsoft.com/en-us/linkedin/consumer/integrations/self-serve/sign-in-with-linkedin-v2 ; https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api ; https://learn.microsoft.com/en-us/linkedin/marketing/increasing-access |
| Token refresh | PARTIAL | Programmatic refresh token **เฉพาะ approved MDP/Marketing partners**; `grant_type=refresh_token` ที่ `/oauth/v2/accessToken`; TTL ของ refresh token **ไม่ขยาย** เมื่อ refresh (นับจาก authorize ครั้งแรก 365 วัน) → ต้องให้ user re-auth อย่างน้อยปีละครั้ง | https://learn.microsoft.com/en-us/linkedin/shared/authentication/programmatic-refresh-tokens |
| Token expiration | SUPPORTED | Access token 60 วัน (`expires_in` 5184000 ในตัวอย่าง), refresh token 365 วัน (fixed); LinkedIn อาจ revoke เมื่อใดก็ได้ → fallback เป็น OAuth flow. Token ยาว ~500 ตัวอักษร — เผื่อ ≥1000 | https://learn.microsoft.com/en-us/linkedin/shared/authentication/authorization-code-flow ; https://learn.microsoft.com/en-us/linkedin/shared/authentication/programmatic-refresh-tokens |
| Account validation | SUPPORTED | `GET /rest/organizationAcls?q=roleAssignee` (role + state `APPROVED` ต่อ organization); บุคคล: `GET https://api.linkedin.com/v2/userinfo` (OIDC `sub`) | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/organizations/organization-access-control-by-role ; https://learn.microsoft.com/en-us/linkedin/consumer/integrations/self-serve/sign-in-with-linkedin-v2 |
| Text publishing | SUPPORTED | `POST /rest/posts` `{author, commentary, visibility:"PUBLIC", distribution:{feedDistribution:"MAIN_FEED"...}, lifecycleState:"PUBLISHED"}` → 201 + header `x-restli-id` (`urn:li:share:...` หรือ `urn:li:ugcPost:...`). Article posts ต้องใส่ title/description/thumbnail เอง (API ไม่ scrape URL) | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api |
| Image publishing | SUPPORTED | `POST /rest/images?action=initializeUpload` → PUT ไฟล์ไปที่ `uploadUrl` → ใช้ `urn:li:image:...` ใน `content.media.id` | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/images-api ; https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api |
| Video publishing | SUPPORTED | `POST /rest/videos?action=initializeUpload` → PUT แต่ละ part (4 MB) ไปที่ `uploadInstructions[].uploadUrl` เก็บ `ETag` → `POST /rest/videos?action=finalizeUpload` → `GET /rest/videos/{urn}` รอ `status=AVAILABLE` → สร้างโพสต์ | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/videos-api |
| Carousel / multi-image | PARTIAL | Organic: **MultiImage** 2–20 รูป (`content.multiImage.images[]`); “Carousel” เป็น sponsored-only — *“Organic carousel is currently not supported”* | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/multiimage-post-api ; https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api |
| Reels / short video | NOT_SUPPORTED | ไม่มี format แยก; ใช้ video post ปกติ | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api |
| Stories | NOT_SUPPORTED | ไม่มีใน Posts API content types | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api |
| First comment | SUPPORTED | `POST /rest/socialActions/{shareUrn\|ugcPostUrn}/comments` body `{actor: urn:li:organization:..., object, message:{text}}`; scope `w_organization_social_feed` (Comments API) — หน้า Posts API ระบุว่า `w_organization_social` ก็ “comment” ได้; ใช้ทั้งคู่เพื่อความชัวร์ | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/comments-api ; https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api |
| Analytics / insights | SUPPORTED | Org: `GET /rest/organizationalEntityShareStatistics?q=organizationalEntity&organizationalEntity=...` (+ `shares=List(...)`/`ugcPosts=List(...)`) metrics: impressionCount, uniqueImpressionsCount, clickCount, likeCount, commentCount, shareCount, engagement; organic เท่านั้น; ย้อนหลัง 12 เดือน; scope `rw_organization_admin`. Video analytics: watch time, views, viewers. Member: `/rest/memberCreatorPostAnalytics` (IMPRESSION, MEMBERS_REACHED, REACTION, COMMENT, RESHARE + POST_SAVE, LINK_CLICKS ฯลฯ ตั้งแต่ 202604; scope `r_member_postAnalytics`) | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/organizations/share-statistics ; https://learn.microsoft.com/en-us/linkedin/marketing/community-management/community-management-overview ; https://learn.microsoft.com/en-us/linkedin/marketing/integrations/recent-changes |
| Post deletion | SUPPORTED | `DELETE /rest/posts/{encoded urn}` + header `X-RestLi-Method: DELETE` → 204; **idempotent** (ลบซ้ำได้ 204); ไม่มี batch delete | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api |
| Post editing | PARTIAL | `POST /rest/posts/{urn}` + `X-RestLi-Method: PARTIAL_UPDATE` `{patch:{$set:{commentary,...}}}`; แก้ได้เฉพาะ commentary, contentCallToActionLabel, contentLandingPage, lifecycleState, adContext → 204 | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api |
| Rate limits | PARTIAL | รีเซ็ตเที่ยงคืน UTC, มีทั้งระดับ application และ member; **standard limits ไม่เผยแพร่** (ดูใน Developer Portal > Analytics หลังเรียก endpoint ≥1 ครั้ง). Development tier: 500 calls/app/24h, 100 calls/member/24h, BATCH_GET ไม่ได้ | https://learn.microsoft.com/en-us/linkedin/shared/api-guide/concepts/rate-limits ; https://learn.microsoft.com/en-us/linkedin/marketing/increasing-access |
| API pricing | UNVERIFIED | ไม่พบค่าธรรมเนียมในเอกสาร Marketing API / Community Management; ต้องตรวจ LinkedIn Marketing API Program Terms | https://learn.microsoft.com/en-us/linkedin/marketing/increasing-access |
| App review / audit | SUPPORTED (บังคับ) | Community Management API: Development tier vetting (registered legal organization, business email ยืนยันแล้ว, website/domain, Page super admin verify แอป) → Standard tier: ฟอร์ม + **screencast** ทุก use case + test credentials; ต้อง upgrade ภายใน 12 เดือน มิฉะนั้นถูกถอดสิทธิ์; ถูก reject ต้องสร้างแอปใหม่. ระยะเวลา: ไม่ระบุสำหรับ CM API (UNVERIFIED) | https://learn.microsoft.com/en-us/linkedin/marketing/community-management-app-review ; https://learn.microsoft.com/en-us/linkedin/marketing/increasing-access ; https://learn.microsoft.com/en-us/linkedin/marketing/lms-faq |
| Media requirements | SUPPORTED | Image JPG/GIF/PNG < 36,152,320 px (GIF ≤250 frames); Video MP4 3s–30 นาที, 75 KB–500 MB (spec) แต่ schema ระบุ fileSizeBytes สูงสุด 5 GB; Document PDF/PPT(X)/DOC(X) ≤100 MB ≤300 หน้า; ต้อง upload bytes | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/images-api ; https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/videos-api ; https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/documents-api |
| Native scheduling | NOT_SUPPORTED | ตอนสร้างโพสต์รับ `lifecycleState` ได้เฉพาะ `PUBLISHED` (*“PUBLISHED is the only accepted field during creation”*) — ไม่มี draft/scheduled → Dream Social ต้อง schedule เอง | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api |

**Additional fields**

| Item | Value | Source |
|---|---|---|
| Required account type | Company Page + member ที่มี Page role (ADMINISTRATOR / DIRECT_SPONSORED_CONTENT_POSTER / CONTENT_ADMIN); ฝั่งนักพัฒนา: ต้องเป็น registered legal organization, “commercial use cases only”, personal email ไม่ผ่าน | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api ; https://learn.microsoft.com/en-us/linkedin/marketing/community-management-app-review |
| Sandbox / test mode | PARTIAL — ไม่มี sandbox แบบ private. มี test organizations `DevTestCo urn:li:organization:2414183` และ `Test University urn:li:organization:6177438` (ไม่ต้องเป็น admin) แต่ **“Anyone can view shares posted to a test organization”** | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/organizations |
| Webhooks | PARTIAL — Organization Social Action Notifications (LIKE/COMMENT/SHARE ฯลฯ, เฉพาะโพสต์ PUBLIC; ต้อง `rw_organization_admin`); **ปิดใน Development tier** | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/organizations/organization-social-action-notifications ; https://learn.microsoft.com/en-us/linkedin/marketing/increasing-access |
| Idempotency | NOT_SUPPORTED — ไม่มี idempotency key; ต้อง reconcile ด้วย author finder (ดู Implementation notes) | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api |
| Closed permissions | `r_member_social` (อ่านโพสต์ของบุคคล) ปิดรับคำขอ → reconcile/analytics ของโพสต์บุคคลทำได้จำกัด | https://learn.microsoft.com/en-us/linkedin/marketing/lms-faq ; https://learn.microsoft.com/en-us/linkedin/marketing/community-management/community-management-overview |

### 4.3 Media requirements

| Type | Requirement | Source |
|---|---|---|
| Image | JPG, GIF, PNG; < 36,152,320 pixels; GIF ≤250 frames; `altText` ≤4,086 chars; status PROCESSING→AVAILABLE; SYNCHRONOUS_UPLOAD ไม่รองรับ | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/images-api |
| Video | MP4; 3 วินาที–30 นาที; 75 KB–500 MB (spec) / schema max 5 GB (ขัดกัน — ใช้ 500 MB เป็นเพดานปลอดภัย); multipart parts 4,194,304 bytes; upload URLs หมดอายุ ~30 วัน; captions (SRT) และ thumbnail upload ได้ | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/videos-api |
| MultiImage | 2–20 รูป, organic เท่านั้น | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/multiimage-post-api |
| Document | PDF, PPT, PPTX, DOC, DOCX; ≤100 MB; ≤300 หน้า | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/documents-api |
| Aspect ratio | ไม่พบข้อกำหนด aspect ratio ใน Images/Videos API (มีแค่ field อ่านค่า) — UNVERIFIED (ลิงก์ไป Video Ads specs) | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/videos-api |
| Transfer | Upload bytes ไปยัง `uploadUrl` ที่ LinkedIn ให้ (ไม่มี pull-from-URL) | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/images-api ; https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/videos-api |

### 4.4 Rate limits

- Daily limits (reset 00:00 UTC) แบ่ง Application และ Member; ค่า standard ไม่เผยแพร่ — ดูใน Developer Portal; 429 เมื่อเกิน; admin ได้อีเมลเตือนที่ 75% (delay 1–2 ชม.). Source: https://learn.microsoft.com/en-us/linkedin/shared/api-guide/concepts/rate-limits
- Community Management **Development tier**: 500 calls/app/24h, 100 calls/member/24h, BATCH_GET ไม่ได้, webhook ปิด. **Standard tier**: “No restrictions” (ตามตาราง access tier). Source: https://learn.microsoft.com/en-us/linkedin/marketing/increasing-access ; https://learn.microsoft.com/en-us/linkedin/marketing/community-management/community-management-overview

### 4.5 Pricing

UNVERIFIED — เอกสาร Marketing API/Community Management ไม่ระบุค่าธรรมเนียม; สิ่งที่ต้องตรวจ: LinkedIn Marketing API Program Terms / API Terms of Use. (Advertising-related Boost/ads มีค่าโฆษณาตาม Campaign Manager แต่ไม่เกี่ยวกับ organic posting.)

### 4.6 App review

1. สร้าง developer app ใหม่ (CM API Dev tier ขอได้เฉพาะแอปที่ยังไม่มี API product อื่น), ผูกกับ LinkedIn Page ขององค์กร และให้ Page super admin verify แอป.
2. ส่ง access request: ชื่อ/ที่อยู่นิติบุคคล, business email (ต้อง verify), website, privacy policy; use case ต้องอยู่ใน approved list (Page Management ฯลฯ). ห้ามใช้ชื่อ/โลโก้ LinkedIn ในชื่อแอป.
3. หลังได้ Development tier → integrate ให้ครบ แล้วขอ Standard: screencast ความละเอียดสูงแสดง OAuth flow, การโพสต์ลง Page, การแสดง comment ของ member และ field ข้อมูลส่วนบุคคลที่แสดง + test credentials.
4. ข้อห้าม: *“displaying a company page feed on your website … is not an Approved use case”*.
Source: https://learn.microsoft.com/en-us/linkedin/marketing/community-management-app-review ; https://learn.microsoft.com/en-us/linkedin/marketing/community-management/community-management-overview ; https://learn.microsoft.com/en-us/linkedin/marketing/lms-faq

**Self-hosted impact**: ผู้ติดตั้งแต่ละรายต้องเป็นนิติบุคคลและผ่าน vetting ของ LinkedIn เองต่อแอป; Development tier (500 calls/วัน) อาจพอสำหรับทีมเล็กแต่ต้อง upgrade ภายใน 12 เดือน.

### 4.7 Test / sandbox strategy

1. ทดสอบ request shape/headers กับ mock server ภายใน (ไม่มี official mock).
2. ทดสอบจริงกับ Page ทดสอบที่สร้างเอง (follower ศูนย์) แล้วลบโพสต์ทันทีด้วย `DELETE /rest/posts/{urn}` — โพสต์ยังเป็น public ชั่วคราว.
3. หลีกเลี่ยงการใช้ DevTestCo สำหรับข้อมูลจริงเพราะทุกคนมองเห็น.
4. ทางเลือก: *dark post* (`feedDistribution: NONE`) ไม่ปรากฏบน Page feed แต่ออกแบบมาเพื่อ Sponsored Content/ads (ต้องมี adContext/ad account) — ความเหมาะสมสำหรับ test — UNVERIFIED.
5. ติดตาม call budget (Dev tier 100 calls/member/วัน) ระหว่าง QA.

### 4.8 Risks

- Vetting เข้มงวด (นิติบุคคล + screencast) และ reject แล้วต้องสร้างแอปใหม่.
- Version header บังคับ + sunset รายเดือน (เช่น 202601 sunset 2027-01-15) → ต้องมี config `LINKEDIN_API_VERSION` และ CI แจ้งเตือนเมื่อใกล้ sunset.
- Refresh token อายุคงที่ 365 วัน ไม่ต่ออายุ → ต้องมี UX แจ้ง re-connect ล่วงหน้า.
- ไม่มี private sandbox; โพสต์ทดสอบเป็น public.
- `r_member_social` ปิด → ดึงโพสต์ของบุคคลเพื่อ reconcile/analytics ไม่ได้ (นอกจาก memberCreatorPostAnalytics).

### 4.9 ข้อมูลเพิ่มเติม (ตรวจ official docs 2026-12-22)

- **little text format**: `commentary` ต้อง escape อักขระสงวน `| { } @ [ ] ( ) < > # \ * _ ~` ด้วย backslash ทุกตัว แม้ไม่ได้เป็นส่วนของ element ใด · hashtag เขียนด้วย template `{hashtag|\#|Tag}` · หน้าเอกสารไม่ระบุว่า backslash ถูกนับรวมในขีดจำกัดความยาวหรือไม่ — https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/little-text-format
- **ชื่อ Page**: `GET /rest/organizations/{id}` → `localizedName` · 3-legged token, scope `rw_organization_admin`, headers `Linkedin-Version` และ `X-Restli-Protocol-Version: 2.0.0` — https://learn.microsoft.com/en-us/linkedin/marketing/community-management/organizations/organization-lookup-api

---

## 5. Pinterest — API v5

### 5.1 Summary

Pinterest API v5 รองรับการสร้าง Pin (รูปจาก URL/base64, วิดีโอผ่าน media upload, multi-image 2–5 รูป), สร้าง/จัดการ Board และ Board section, ลบ Pin, อ่าน analytics ของ Pin และ user account. แอปใหม่ได้ **Trial access** หลัง Pinterest review คำขอ — ในระดับนี้ทุก Pin/Board ที่สร้าง “visible only to creator” (sandbox entities) และ rate limit 1000 req/day. ต้อง upgrade เป็น **Standard access** (ส่ง demo video ที่แสดง OAuth flow) เพื่อโพสต์สาธารณะ. มี sandbox ทางการ `api-sandbox.pinterest.com` (ไม่รองรับ video Pin). ไม่มี native scheduling สำหรับ organic Pin, ไม่มี comment endpoint, Update Pin ยังเป็น beta.

### 5.2 Capability table

| Capability | Status | Notes | Source |
|---|---|---|---|
| OAuth connection | SUPPORTED | Authorization Code: redirect ไป `https://www.pinterest.com/oauth/?client_id=&redirect_uri=&response_type=code&scope=&state=`; แลก token ที่ `POST https://api.pinterest.com/v5/oauth/token` (HTTP Basic `client_id:client_secret`, form `grant_type=authorization_code&code&redirect_uri`). Scopes: `boards:read boards:write pins:read pins:write user_accounts:read` (+ `*_secret` สำหรับ secret boards/pins). Redirect URI exact match, ห้าม secondary redirect. PKCE ไม่ได้กล่าวถึง — UNVERIFIED | https://developers.pinterest.com/docs/getting-started/authentication-and-scopes/ ; https://developers.pinterest.com/docs/getting-started/set-up-app/ |
| Token refresh | SUPPORTED | `grant_type=refresh_token` ที่ `/v5/oauth/token`; ใช้ **continuous refresh token** เท่านั้น (refresh ได้ไม่จำกัดถ้าทำภายใน 60 วัน); legacy 365-day token เลิกรองรับแล้ว | https://developers.pinterest.com/docs/getting-started/authentication-and-scopes/ |
| Token expiration | SUPPORTED | Access token 30 วัน (`expires_in: 2592000`); continuous refresh token 60 วัน (`refresh_token_expires_in: 5184000` + `refresh_token_expires_at`). Token อาจถูก invalidate เมื่อ user เปลี่ยน username/password หรือ GitHub secret scanner เจอ | https://developers.pinterest.com/docs/getting-started/authentication-and-scopes/ |
| Account validation | SUPPORTED | `GET /v5/user_account` (scope `user_accounts:read`) คืน id, username, `account_type` (PINNER/BUSINESS) ; `GET /v5/boards` เพื่อให้ user เลือก board | https://developers.pinterest.com/docs/api/v5/user_account-get/ ; https://developers.pinterest.com/docs/api-features/creating-boards-and-pins/ |
| Text publishing | NOT_SUPPORTED | Pin ต้องมี media (`media_source`); title/description เป็นส่วนประกอบเท่านั้น | https://developers.pinterest.com/docs/api/v5/pins-create/ |
| Image publishing | SUPPORTED | `POST /v5/pins` + `board_id` + `media_source.source_type=image_url` (Pinterest ดึงจาก URL) หรือ `image_base64` (JPEG/PNG) | https://developers.pinterest.com/docs/api/v5/pins-create/ |
| Video publishing | SUPPORTED | `POST /v5/media {media_type:"video"}` → multipart POST ไป `upload_url` (S3) พร้อม `upload_parameters` → poll `GET /v5/media/{media_id}` จน `succeeded` → `POST /v5/pins` `source_type=video_id` + cover (`cover_image_url`/`cover_image_data`/`cover_image_key_frame_time`) | https://developers.pinterest.com/docs/api-features/creating-boards-and-pins/ ; https://developers.pinterest.com/docs/api/v5/media-create/ ; https://developers.pinterest.com/docs/api/v5/media-get/ |
| Carousel / multi-image | SUPPORTED | `multiple_image_urls` หรือ `multiple_image_base64` 2–5 รูป (แต่ละรูปมี title/description/link ได้, `index` เลือกรูปแรก) | https://developers.pinterest.com/docs/api/v5/pins-create/ |
| Reels / short video | PARTIAL | ไม่มี format “reels”; ใช้ video Pin (4 วินาที–5 นาที; แนะนำ 9:16) | https://developers.pinterest.com/docs/api-features/creating-boards-and-pins/ ; https://help.pinterest.com/en/article/review-pin-specs |
| Stories | NOT_SUPPORTED | Idea Pin เดิมถูกรวมเป็น image/video Pin (“simplified our organic Pin formats to image or video Pins”) | https://developers.pinterest.com/docs/api-features/creating-boards-and-pins/ |
| First comment | NOT_SUPPORTED | ไม่มี endpoint สร้าง comment ใน API v5 (endpoint list มีแต่ analytics `TOTAL_COMMENTS`) | https://developers.pinterest.com/docs/api/v5/pins-analytics/ ; https://developers.pinterest.com/docs/reference/rate-limits/ |
| Analytics / insights | SUPPORTED | `GET /v5/pins/{pin_id}/analytics` (start/end ≤90 วัน; metrics: IMPRESSION, OUTBOUND_CLICK, PIN_CLICK, SAVE, SAVE_RATE, TOTAL_COMMENTS, TOTAL_REACTIONS, USER_FOLLOW, PROFILE_VISIT; video: VIDEO_MRC_VIEW, VIDEO_10S_VIEW, QUARTILE_95_PERCENT_VIEW, VIDEO_V50_WATCH_TIME, VIDEO_START, VIDEO_AVG_WATCH_TIME); `GET /v5/user_account/analytics` (ENGAGEMENT, IMPRESSION, OUTBOUND_CLICK, PIN_CLICK, SAVE + rates). **ไม่มีใน sandbox** | https://developers.pinterest.com/docs/api/v5/pins-analytics/ ; https://developers.pinterest.com/docs/api/v5/user_account-analytics/ |
| Post deletion | SUPPORTED | `DELETE /v5/pins/{pin_id}` (scopes boards:read/write, pins:read/write) | https://developers.pinterest.com/docs/api/v5/pins-delete/ |
| Post editing | PARTIAL | `PATCH /v5/pins/{pin_id}` — *“currently in beta and not available to all apps”* | https://developers.pinterest.com/docs/api/v5/pins-update/ |
| Rate limits | SUPPORTED | Trial: 1000 req/day ทุก API, `org_write` 300/day/app; Standard: 100 req/sec/user/app, `org_write` 100/min/user/app, `org_read` 1000/min, `org_analytics` 60/min | https://developers.pinterest.com/docs/reference/rate-limits/ |
| API pricing | UNVERIFIED | ไม่พบค่าธรรมเนียม API ในเอกสาร developers.pinterest.com — ต้องตรวจ Pinterest Developer/API Terms of Service | https://developers.pinterest.com/docs/key-concepts/access-tiers/ |
| App review / audit | SUPPORTED (บังคับ) | (1) Trial: กรอกฟอร์ม Connect app → Pinterest review → อีเมลแจ้งผล; ต้องใช้ business account, verify email, privacy policy ที่เข้าถึงได้. (2) Standard: กด Upgrade + demo video ที่แสดง OAuth flow และ live integration (ห้ามเก็บ password/cookie). ระยะเวลา: “reviewed regularly” — ไม่มี SLA (UNVERIFIED) | https://developers.pinterest.com/docs/getting-started/set-up-app/ ; https://developers.pinterest.com/docs/key-concepts/access-tiers/ |
| Media requirements | SUPPORTED | Image: BMP/JPEG/PNG/TIFF/WEBP ≤20 MB (web) — API base64 รับเฉพาะ JPEG/PNG; Video MP4/M4V/MOV, H.264/H.265, 4s–5 นาที, แนะนำ 9:16; รูปดึงจาก public URL ได้, วิดีโอต้อง upload | https://help.pinterest.com/en/article/review-pin-specs ; https://developers.pinterest.com/docs/api/v5/pins-create/ ; https://developers.pinterest.com/docs/api-features/creating-boards-and-pins/ |
| Native scheduling | NOT_SUPPORTED | `POST /v5/pins` ไม่มี field ตั้งเวลา; endpoint `/ad_accounts/{id}/schedules` เป็นของ ads ไม่ใช่ organic Pin | https://developers.pinterest.com/docs/api/v5/pins-create/ ; https://developers.pinterest.com/docs/reference/rate-limits/ |

**Additional fields**

| Item | Value | Source |
|---|---|---|
| Required account type | ผู้ดูแลแอปต้องใช้ **business account**; ผู้ใช้ที่เชื่อมต่อ: แอปที่ลงทะเบียน ≥2026-09-14 อาจได้ `403 PINNER_DATA_ACCESS_DENIED` เมื่อเข้าถึง board/Pin ของ **non-business users** โดยไม่ได้รับอนุญาตจาก Pinterest → แนะนำให้ลูกค้าใช้ business account | https://developers.pinterest.com/docs/getting-started/set-up-app/ ; https://developers.pinterest.com/docs/getting-started/authentication-and-scopes/ ; https://developers.pinterest.com/docs/api-features/creating-boards-and-pins/ |
| Sandbox / test mode | SUPPORTED — Sandbox `https://api-sandbox.pinterest.com/v5/` (token แยก: สร้างใน My Apps อายุ 30 วัน หรือ OAuth ผ่าน `api-sandbox.pinterest.com/v5/oauth/token`); Pin/Board sandbox เห็นเฉพาะเจ้าของ; **ห้ามใช้ group board** (เจ้าของ board อาจได้ notification); **สร้าง video Pin ใน sandbox ไม่ได้**; analytics ไม่มีใน sandbox. Trial access ใน production ก็สร้าง Pin ที่ “visible only to creator” | https://developers.pinterest.com/docs/developer-tools/sandbox/ ; https://developers.pinterest.com/docs/key-concepts/access-tiers/ |
| Webhooks | UNVERIFIED — ไม่พบ webhook สำหรับสถานะ Pin/organic events ในเอกสารที่ตรวจ (มีแค่ `POST /notifications` ที่เป็น partner→Pinterest และ lead ads subscription) | https://developers.pinterest.com/docs/reference/rate-limits/ ; https://developers.pinterest.com/docs/developer-tools/sandbox/ |
| Idempotency | NOT_SUPPORTED — ไม่มี idempotency key ใน `POST /v5/pins` | https://developers.pinterest.com/docs/api/v5/pins-create/ |
| Volume limits | 2,000 boards/บัญชี, 200,000 Pins (personal) | https://developers.pinterest.com/docs/api-features/creating-boards-and-pins/ |

### 5.3 Media requirements

| Item | Requirement | Source |
|---|---|---|
| Image (product spec) | BMP, JPEG, PNG, TIFF, WEBP; ≤20 MB (web); title ≤100 chars; description ≤800 chars | https://help.pinterest.com/en/article/review-pin-specs |
| Image (API) | `image_url` (Pinterest ดึงจาก URL — ต้องเข้าถึงได้สาธารณะ) หรือ `image_base64` `content_type` image/jpeg หรือ image/png; API fields: title ≤100, description ≤800, alt_text ≤500, link ≤2048 | https://developers.pinterest.com/docs/api/v5/pins-create/ |
| Multi-image | 2–5 รูป (`multiple_image_urls`/`multiple_image_base64`) | https://developers.pinterest.com/docs/api/v5/pins-create/ |
| Video | MP4/M4V (web), MOV (mobile); H.264/H.265; 4 วินาที–5 นาที; aspect แนะนำ 9:16 (1080x1920) หรือ 1:2, 2:3, 3:4, 4:5, 1:1; ขนาดไฟล์สูงสุดวิดีโอ — UNVERIFIED (ไม่ระบุในหน้า spec) | https://help.pinterest.com/en/article/review-pin-specs |
| Video upload | register → multipart POST ไป S3 `upload_url` (ไม่ต้องใช้ Bearer) → 204 → poll `GET /v5/media/{id}` (registered/processing/succeeded/failed) → create Pin พร้อม cover image ที่ valid (มิฉะนั้น 400) | https://developers.pinterest.com/docs/api-features/creating-boards-and-pins/ ; https://developers.pinterest.com/docs/api/v5/media-get/ |
| Gotcha | หลังสร้าง video Pin `creative_type` อาจเป็น REGULAR ชั่วคราวระหว่าง processing แล้วเปลี่ยนเป็น VIDEO | https://developers.pinterest.com/docs/api-features/creating-boards-and-pins/ |

### 5.4 Rate limits

| Category | Trial (per day per app) | Standard (per minute per user per app) |
|---|---|---|
| Universal | 1,000 req/day | 100 req/sec/user/app |
| `org_write` (create/edit/delete boards, Pins, media register) | 300 | 100 |
| `org_read` (user accounts, boards, Pins, media get) | 1,000 | 1,000 |
| `org_analytics` | 1,000 | 60 |

Headers: `x-ratelimit-limit`, `x-ratelimit-remaining`, `x-ratelimit-reset`. “All rate limits are subject to change without notice.” Source: https://developers.pinterest.com/docs/reference/rate-limits/

### 5.5 Pricing

UNVERIFIED — ไม่พบ paid tier สำหรับ organic API ในเอกสาร; Trial vs Standard ต่างกันที่ rate limit/visibility ไม่ใช่ราคา. ต้องตรวจ Pinterest Developer Terms (ลิงก์จาก My apps).

### 5.6 App review

- Trial access: login business account → verify email → My apps → ยอมรับ Developer ToS → Connect app (ชื่อต้องมีตัวอักษรละติน ≥3 ตัว ห้ามมีคำว่า “Pinterest”) → submit → อีเมลแจ้งผล. เหตุที่ถูกปฏิเสธบ่อย: privacy policy เข้าไม่ได้/คำอธิบายไม่ชัด. Source: https://developers.pinterest.com/docs/getting-started/set-up-app/ ; https://developers.pinterest.com/docs/key-concepts/access-tiers/
- Standard access: ต้องได้ Trial ก่อน → Upgrade → ยืนยันข้อมูล use case/privacy policy → อัปโหลด demo video ที่แสดง OAuth flow + integration จริง (ห้าม wireframe, ห้ามเก็บ credentials/cookie). ไม่มี SLA. Source: https://developers.pinterest.com/docs/key-concepts/access-tiers/
- **Self-hosted**: ผู้ติดตั้งแต่ละรายต้องขอ Trial และ Standard เอง; ก่อน Standard ทุก Pin จะเป็น private (ใช้เป็นช่วงทดสอบได้).

### 5.7 Test / sandbox strategy

1. ใช้ Sandbox token + `api-sandbox.pinterest.com` สำหรับ board/image Pin/delete flow (ไม่กระทบ production).
2. Video Pin ทดสอบใน production ด้วย Trial access (Pin เห็นเฉพาะเจ้าของ) เพราะ sandbox ไม่รองรับ video.
3. ไม่ใช้ group board ในการทดสอบ.
4. Analytics ต้องทดสอบใน production (ไม่มีใน sandbox).

### 5.8 Risks

- Standard upgrade ไม่มี SLA; ระหว่างรอ โพสต์จริงไม่ได้.
- `PINNER_DATA_ACCESS_DENIED` กับบัญชี non-business สำหรับแอปใหม่.
- Update Pin เป็น beta — ฟีเจอร์ “แก้ไขโพสต์” อาจใช้ไม่ได้.
- `image_url` ต้องเป็น URL สาธารณะที่ Pinterest ดึงได้ — self-hosted หลัง NAT/ไม่มี public URL ต้องใช้ base64 แทน.
- Refresh token ต้อง refresh ภายใน 60 วัน มิฉะนั้นต้อง re-auth.

---

## 6. Cross-platform comparison (quick view)

| Capability | X | TikTok | YouTube | LinkedIn (Page) | Pinterest |
|---|---|---|---|---|---|
| OAuth | OAuth2 PKCE | OAuth2 code (Login Kit) | Google OAuth2 (offline) | OAuth2 3-legged | OAuth2 code (Basic auth token exchange) |
| Access / refresh lifetime | 2h / ~6 เดือน (rotating) | 2h / 180d (rotating) | สั้น (`expires_in`) / ไม่หมดอายุ* (7d ถ้า Testing) | 60d / 365d fixed (partner only) | 30d / 60d continuous |
| Text-only | SUPPORTED | NOT_SUPPORTED | PARTIAL (posts pilot) | SUPPORTED | NOT_SUPPORTED |
| Image | SUPPORTED | SUPPORTED (URL only) | PARTIAL (pilot) | SUPPORTED | SUPPORTED |
| Video | SUPPORTED | SUPPORTED | SUPPORTED | SUPPORTED | SUPPORTED |
| Multi-image | ≤20 | ≤35 | NOT_SUPPORTED | 2–20 (MultiImage) | 2–5 |
| First comment | PARTIAL (summon rule) | NOT_SUPPORTED | SUPPORTED | SUPPORTED | NOT_SUPPORTED |
| Delete | SUPPORTED | NOT_SUPPORTED | SUPPORTED | SUPPORTED | SUPPORTED |
| Edit | PARTIAL (Premium) | NOT_SUPPORTED | SUPPORTED | PARTIAL | PARTIAL (beta) |
| Native schedule | NOT_SUPPORTED | NOT_SUPPORTED | SUPPORTED (`publishAt`) | NOT_SUPPORTED | NOT_SUPPORTED |
| Pull from URL | NO | YES (verified domain) | NO | NO | YES (image_url) |
| Private test mode | NO (mock only) | YES (`SELF_ONLY` unaudited) | YES (`private`) | NO (test org is public) | YES (sandbox / Trial) |
| Paid | Pay-per-use ($0.015/post, $0.20 with URL) | UNVERIFIED | Quota (free) | UNVERIFIED | UNVERIFIED |
| Review gate | none | App review + Direct Post audit | Google OAuth verification (+ audit for more quota) | CM API Dev → Standard vetting | Trial review → Standard upgrade |
| Idempotency key | YES (best-effort, if enabled) | NO | NO (resumable session) | NO | NO |

\* Google refresh tokens อาจหยุดทำงานเมื่อไม่ได้ใช้ 6 เดือน, user revoke, หรือเกิน 100 tokens/บัญชี/client.

---

## 7. Implementation notes for the Go provider adapter

### 7.1 หลักการร่วม (ทุก platform)

- **State machine ต่อ publish attempt**: `queued → uploading_media → media_processing → publishing → published | failed | unknown_needs_reconcile`. บันทึก provider-side ID ทุกตัว (media_id / upload session URI / publish_id / video URN / pin id) ลง DB **ก่อน** ทำ step ถัดไป (write-ahead) เพื่อให้ resume/reconcile ได้หลัง crash/timeout.
- **Retry policy**: retry อัตโนมัติได้เฉพาะ step ที่ idempotent หรือ resumable (upload chunk, status poll, GET). **ห้าม blind-retry คำสั่ง create post** ยกเว้น X ที่ส่ง `Idempotency-Key` และยืนยันว่าได้ `idempotency-replayed: true`. Create ที่ timeout → `unknown_needs_reconcile` แล้วรัน reconciler.
- **Reconciliation marker**: บันทึก `attempt_started_at` (UTC), hash ของ caption ที่ normalize แล้ว และ media fingerprint; ใช้จับคู่กับรายการโพสต์ล่าสุดของบัญชีภายในหน้าต่างเวลา (เช่น attempt_started_at − 2 นาที ถึง +15 นาที).
- **Token refresh**: X และ TikTok ใช้ rotating refresh token → ต้องมี per-account mutex (เช่น `SELECT … FOR UPDATE` หรือ advisory lock) และบันทึก refresh token ใหม่แบบ atomic ก่อนใช้ access token ใหม่.
- **Rate limit**: อ่าน header (`x-rate-limit-*`, `retry-after` ของ X; `x-ratelimit-*` ของ Pinterest) และ error code (`rate_limit_exceeded` ของ TikTok, 429 ของ LinkedIn/YouTube `quotaExceeded`) → backoff ตาม header; quota YouTube ใช้ร่วมทั้ง project ต้องมี global counter.
- **Capability flags** ต่อ connected account/app (เช่น `tiktok.direct_post_audited`, `pinterest.standard_access`, `linkedin.cm_tier`, `x.premium`) เพื่อซ่อน/เปิดฟีเจอร์ใน UI.

### 7.2 X (API v2)

**Publish sequence**

1. (รูป ≤5 MB) `POST https://api.x.com/2/media/upload` body `{media, media_category:"tweet_image"}` → `data.id` **หรือ** (วิดีโอ/GIF/ไฟล์ใหญ่) chunked:
   1. `POST /2/media/upload/initialize` JSON `{media_type:"video/mp4", total_bytes, media_category:"tweet_video"}` → `data.id`, `expires_after_secs` (86400).
   2. `POST /2/media/upload/{id}/append` multipart `segment_index`, `media` (≤8 MB/segment) ทีละ segment (retry segment ที่ fail ได้).
   3. `POST /2/media/upload/{id}/finalize` → ถ้ามี `processing_info` ไปข้อ 4.
   4. Poll `GET /2/media/upload?command=STATUS&media_id={id}` ตาม `processing_info.check_after_secs` จน `state` = `succeeded` | `failed` (`pending → in_progress → succeeded/failed`).
2. `POST https://api.x.com/2/tweets` header `Idempotency-Key: <attempt-uuid>` body `{text, media:{media_ids:[...]}}` → 201 `data.id`. จัดการ 403 (video ยาวเกินสิทธิ์), 402/credits-depleted (`CreditsDepletedProblem`, `SpendCapReachedProblem`).
3. (optional first comment) `POST /2/tweets` `{text, reply:{in_reply_to_tweet_id: data.id}}` — อาจถูกปฏิเสธจาก reply restriction ของ self-serve.

**Detect already-published after timeout**

- ส่ง request เดิมซ้ำด้วย `Idempotency-Key` เดิมภายใน 24 ชม. → ถ้าได้ header `idempotency-replayed: true` แปลว่าโพสต์ถูกสร้างแล้ว (และได้ `data.id`); 409 = ยัง in-flight → รอ `Retry-After`. ถ้าแอปไม่ได้เปิด feature นี้ header จะถูกเพิกเฉย (*“otherwise the header is ignored”*) — ห้ามพึ่งเพียงอย่างเดียว.
- Fallback: `GET /2/users/{user_id}/tweets?start_time={attempt_started_at-2m}&max_results=10&tweet.fields=created_at,text,attachments&expansions=attachments.media_keys` แล้วจับคู่ text + media_keys (คิดเงิน Posts: Read $0.005/resource หรือ Owned Reads $0.001 ถ้าเป็นเจ้าของแอป).
- ทางเลือก real-time: X Activity API webhook `post.create` ($0.005/event) — `UNVERIFIED` ว่า filter ด้วย user_id ของบัญชีลูกค้าได้ในทุกแผน.

Sources: https://docs.x.com/x-api/media/quickstart/media-upload-chunked ; https://docs.x.com/x-api/posts/create-post ; https://docs.x.com/x-api/fundamentals/rate-limits

### 7.3 TikTok (Content Posting API)

**Publish sequence (Direct Post video)**

1. `POST https://open.tiktokapis.com/v2/post/publish/creator_info/query/` → ตรวจ `privacy_level_options`, `max_video_post_duration_sec`, `comment_disabled/duet_disabled/stitch_disabled`; error 200-with-code (`reached_active_user_cap`, `spam_risk_too_many_posts`) ต้องหยุด.
2. `POST /v2/post/publish/video/init/` `{post_info:{title, privacy_level, disable_*, brand_content_toggle, brand_organic_toggle, video_cover_timestamp_ms}, source_info:{source:"FILE_UPLOAD", video_size, chunk_size, total_chunk_count}}` (หรือ `PULL_FROM_URL` + `video_url` บน verified domain) → **บันทึก `publish_id` ทันที**, `upload_url` (อายุ 1 ชม.).
3. FILE_UPLOAD: `PUT {upload_url}` ทีละ chunk ตามลำดับ (`Content-Type`, `Content-Length`, `Content-Range: bytes a-b/total`) → 206 … 201. ถ้า 416 ให้ส่งต่อจาก byte ที่ server แจ้งใน `Content-Range`; 403 = URL หมดอายุ → init ใหม่ (จะได้ publish_id ใหม่).
4. Poll `POST /v2/post/publish/status/fetch/` `{publish_id}` (≤30 req/min/token; แนะนำทุก 5–10 วินาที แล้ว backoff) จน `PUBLISH_COMPLETE` หรือ `FAILED` (+ `fail_reason`); สถานะกลาง: `PROCESSING_UPLOAD`, `PROCESSING_DOWNLOAD`, `SEND_TO_USER_INBOX` (draft). `publicaly_available_post_id` มาเฉพาะเมื่อ public และผ่าน moderation (อาจหลายชั่วโมง).
5. หรือรับ webhook `post.publish.complete` / `post.publish.failed` / `post.publish.publicly_available` (dedupe ด้วย publish_id เพราะ at-least-once).

Photo: `POST /v2/post/publish/content/init/` `{post_info:{title, description, privacy_level, ...}, source_info:{source:"PULL_FROM_URL", photo_images:[...], photo_cover_index}, post_mode:"DIRECT_POST", media_type:"PHOTO"}` แล้ว poll status เหมือนกัน. Draft: `/v2/post/publish/inbox/video/init/` (ไม่มี post_info).

**Detect already-published after timeout**

- ถ้าได้ `publish_id` แล้ว → status/fetch เป็น read ที่ปลอดภัย; retry ได้ไม่จำกัด (ภายใน rate limit).
- ถ้า **init request timeout ก่อนได้ `publish_id`** → ไม่มี idempotency key และไม่มี endpoint list publish_id → ห้าม init ซ้ำอัตโนมัติ (เสี่ยงโพสต์ซ้ำ + กิน posting cap ~15/วัน); ตั้งสถานะ `unknown_needs_reconcile` แล้ว:
  - ถ้าโพสต์เป็น public: เรียก `POST /v2/video/list/` (scope `video.list`) แล้วจับคู่ `create_time ≥ attempt_started_at` + `title`/`video_description`. `UNVERIFIED`: video.list คืนวิดีโอ `SELF_ONLY` หรือไม่ (เอกสาร `video_count` ระบุ “publicly posted videos”) — ต้องทดสอบ.
  - ถ้าเป็น private (`SELF_ONLY`, ค่า default ก่อน audit): reconcile ผ่าน API อาจทำไม่ได้ → แจ้งผู้ใช้ให้ตรวจในแอปแล้วกดยืนยัน/โพสต์ใหม่ด้วยตนเอง.

Sources: https://developers.tiktok.com/docs/en/content-posting-api-get-started ; https://developers.tiktok.com/docs/en/content-posting-api-reference-send-video-file ; https://developers.tiktok.com/docs/en/content-posting-api-reference-get-video-status ; https://developers.tiktok.com/docs/en/content-posting-api-track-post-status

### 7.4 YouTube (Data API v3)

**Publish sequence**

1. (ครั้งเดียวต่อ account) `GET https://youtube.googleapis.com/youtube/v3/channels?part=id,snippet,contentDetails&mine=true` → เก็บ channel id และ `contentDetails.relatedPlaylists.uploads`.
2. `POST https://www.googleapis.com/upload/youtube/v3/videos?uploadType=resumable&part=snippet,status` headers `X-Upload-Content-Length`, `X-Upload-Content-Type`, body `{snippet:{title, description, tags, categoryId}, status:{privacyStatus:"private"|"unlisted"|"public", publishAt?, selfDeclaredMadeForKids, containsSyntheticMedia}, paidProductPlacementDetails:{hasPaidProductPlacement:false}}` (ใส่ `paidProductPlacementDetails` ใน `part` ด้วย) → 200 + header `Location` = **resumable session URI → บันทึกทันที**. หมายเหตุ: `notifySubscribers=false` ได้ถ้าต้องการ.
3. `PUT {session URI}` ส่ง bytes (ทั้งก้อนหรือเป็นช่วงด้วย `Content-Range`) → 201/200 คืน Video resource (`id`).
4. ถ้าขาดตอน/5xx: `PUT {session URI}` ว่าง + `Content-Range: bytes */{total}` → 308 + `Range: bytes=0-N` แล้วส่งต่อจาก N+1; ถ้า upload เสร็จแล้ว API คืน response เดิม (มี video id). 404 = session หมดอายุ → เริ่มใหม่.
5. Poll `GET /youtube/v3/videos?part=status,processingDetails&id={id}` (quota 1) จน `status.uploadStatus` = `processed` (หรือ `failed`/`rejected` + `failureReason`/`rejectionReason`); `processingDetails.processingStatus`/`processingProgress.timeLeftMs` ใช้แสดง progress.
6. (optional) `POST /youtube/v3/thumbnails/set?videoId=` (50 units), `POST /youtube/v3/commentThreads?part=snippet` first comment (50 units).

**Detect already-published after timeout**

- มี session URI → ใช้ status query (ข้อ 4) ซึ่งคืน resource เดิมเมื่อเสร็จแล้ว = idempotent ในตัว.
- ไม่มี session URI (initiation timeout) → ยังไม่มี bytes ถูกส่ง จึงไม่ควรมีวิดีโอ (`UNVERIFIED`: ว่า initiation สร้าง resource ค้างหรือไม่) → เริ่มใหม่ได้.
- ถ้าส่ง bytes ครบแต่ไม่ได้ response และ session URI หาย: `GET /youtube/v3/playlistItems?part=snippet,contentDetails&playlistId={uploads}&maxResults=10` (quota 1) จับคู่ `snippet.title` + `publishedAt ≥ attempt_started_at`. `UNVERIFIED`: uploads playlist แสดงวิดีโอ `private` ให้เจ้าของเห็นหรือไม่ — ต้องทดสอบ; ทางเลือก `search.list?forMine=true&type=video&order=date` (bucket search 100/วัน).
- ข้อเสนอ (ไม่ใช่ข้อกำหนดของ YouTube): ใส่ tag ภายใน เช่น `ds-<attempt-id>` ใน `snippet.tags` เพื่อจับคู่แน่นอน (tags ไม่แสดงบนหน้าวิดีโอแต่ไม่ใช่ข้อมูลลับ).
- YouTube อาจ reject วิดีโอซ้ำด้วย `rejectionReason=duplicate` — ใช้เป็นสัญญาณเตือน ไม่ใช่กลไก dedupe.

Sources: https://developers.google.com/youtube/v3/guides/using_resumable_upload_protocol ; https://developers.google.com/youtube/v3/docs/videos/insert ; https://developers.google.com/youtube/v3/docs/videos ; https://developers.google.com/youtube/v3/docs/channels

### 7.5 LinkedIn (Posts API, Page)

ทุก request: `Authorization: Bearer`, `Linkedin-Version: 202611` (config ได้), `X-Restli-Protocol-Version: 2.0.0`; URN ใน path ต้อง URL-encode.

**Publish sequence**

1. Validate: `GET https://api.linkedin.com/rest/organizationAcls?q=roleAssignee` → ต้องมี role `ADMINISTRATOR`/`CONTENT_ADMIN`/`DIRECT_SPONSORED_CONTENT_POSTER` state `APPROVED` บน organization เป้าหมาย.
2. Image: `POST /rest/images?action=initializeUpload` `{initializeUploadRequest:{owner:"urn:li:organization:{id}"}}` → `uploadUrl`, `image` URN → `PUT {uploadUrl}` bytes → (optional) poll `GET /rest/images/{urn}` จน `status=AVAILABLE`.
3. Video: `POST /rest/videos?action=initializeUpload` `{initializeUploadRequest:{owner, fileSizeBytes, uploadCaptions:false, uploadThumbnail:false}}` → `video` URN, `uploadToken`, `uploadInstructions[]` → `PUT` แต่ละ part (byte range ตาม instruction, 4 MB) เก็บ `ETag` ตามลำดับ → `POST /rest/videos?action=finalizeUpload` `{finalizeUploadRequest:{video, uploadToken, uploadedPartIds:[etags...]}}` → poll `GET /rest/videos/{urn}` จน `status=AVAILABLE` (`PROCESSING_FAILED` + `processingFailureReason` = fail).
4. `POST /rest/posts` `{author:"urn:li:organization:{id}", commentary, visibility:"PUBLIC", distribution:{feedDistribution:"MAIN_FEED", targetEntities:[], thirdPartyDistributionChannels:[]}, content:{media:{id, title}} | {multiImage:{images:[...]}}, lifecycleState:"PUBLISHED", isReshareDisabledByAuthor:false}` → 201 + header `x-restli-id` (post URN).
5. (optional) ตรวจ `GET /rest/posts/{urn}?viewContext=AUTHOR` ว่า `lifecycleState` = `PUBLISHED` (ไม่ใช่ `PUBLISH_REQUESTED`/`PUBLISH_FAILED`).
6. (optional) first comment: `POST /rest/socialActions/{encoded postUrn}/comments` `{actor: orgUrn, object: postUrn, message:{text}}`.

**Detect already-published after timeout**

- `GET /rest/posts?author={encoded orgUrn}&q=author&count=10&sortBy=CREATED&viewContext=AUTHOR` + header `X-RestLi-Method: FINDER` (scope `r_organization_social`) → จับคู่ `commentary` + `createdAt ≥ attempt_started_at` + `content.media.id` (media URN ที่เราอัปโหลดเองเป็น key ที่ดีที่สุด เพราะ unique ต่อ attempt).
- โพสต์ในนาม **บุคคล**: finder ต้องใช้ `r_member_social` ซึ่ง **ปิดรับคำขอ** → reconcile อัตโนมัติไม่ได้ → `unknown_needs_reconcile` + แจ้งผู้ใช้.
- Delete เป็น idempotent (ลบซ้ำได้ 204) — ใช้ cleanup โพสต์ซ้ำได้ปลอดภัย.
- ระวัง call budget ของ Development tier (100 calls/member/วัน) — reconciler ต้องประหยัด.

Sources: https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api ; https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/videos-api ; https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/images-api ; https://learn.microsoft.com/en-us/linkedin/marketing/community-management/organizations/organization-access-control-by-role

### 7.6 Pinterest (API v5)

Base: `https://api.pinterest.com/v5` (production) / `https://api-sandbox.pinterest.com/v5` (sandbox; token แยก).

**Publish sequence**

1. Validate: `GET /v5/user_account` (ตรวจ `account_type`) + `GET /v5/boards` ให้ผู้ใช้เลือก `board_id` (สร้างใหม่ได้ด้วย `POST /v5/boards {name, privacy}`).
2. Image Pin: `POST /v5/pins` `{board_id, title, description, link, alt_text, media_source:{source_type:"image_url", url}}` (หรือ `image_base64` + `content_type` + `data`; multi-image `multiple_image_urls` 2–5 รายการ) → 201 `id`.
3. Video Pin: `POST /v5/media {media_type:"video"}` → `media_id`, `upload_url`, `upload_parameters` → multipart `POST {upload_url}` ใส่ทุก `upload_parameters` + `file` (ไม่ใช้ Bearer) → 204 → poll `GET /v5/media/{media_id}` จน `status=succeeded` (`registered/processing/succeeded/failed`) → `POST /v5/pins` `{board_id, title, description, media_source:{source_type:"video_id", media_id, cover_image_url | cover_image_data+cover_image_content_type | cover_image_key_frame_time}}`.
4. (optional) ตรวจ `GET /v5/pins/{id}` — `creative_type` อาจเป็น REGULAR ชั่วคราวระหว่าง video processing.

**Detect already-published after timeout**

- ไม่มี idempotency key → `GET /v5/boards/{board_id}/pins?page_size=25` (หรือ `GET /v5/pins`) แล้วจับคู่ `created_at ≥ attempt_started_at` + `title`/`link`/`description`; สำหรับวิดีโอ ถ้ามี `media_id` แล้วสามารถใช้ร่วมเป็นหลักฐานว่า media ถูกสร้าง (การ map media_id→pin ใน response — `UNVERIFIED`).
- ใน sandbox `GET /v5/boards` อาจคืนหน้าว่างพร้อม bookmark — ต้องเดิน bookmark ต่อ.

Sources: https://developers.pinterest.com/docs/api-features/creating-boards-and-pins/ ; https://developers.pinterest.com/docs/api/v5/pins-create/ ; https://developers.pinterest.com/docs/api/v5/media-get/ ; https://developers.pinterest.com/docs/developer-tools/sandbox/

### 7.7 Suggested Go interface sketch (ไม่ผูกกับโค้ดปัจจุบัน)

```go
type Provider interface {
    Capabilities(ctx context.Context, acct Account) (CapabilitySet, error) // flags: text, image, video, multiImage, firstComment, delete, edit, nativeSchedule, privateTestMode
    ValidateAccount(ctx context.Context, acct Account) (RemoteIdentity, error)
    RefreshToken(ctx context.Context, acct Account) (Token, error)          // caller holds per-account lock (rotating refresh tokens)
    UploadMedia(ctx context.Context, acct Account, m MediaRef, st *AttemptState) (RemoteMedia, error) // resumable; persists provider IDs into st
    AwaitMedia(ctx context.Context, acct Account, rm RemoteMedia) (RemoteMedia, error)              // X STATUS, TikTok n/a, LinkedIn GET images/videos, Pinterest GET media
    Publish(ctx context.Context, acct Account, p PostSpec, st *AttemptState) (PublishResult, error) // returns Published | Pending(publish_id) | Unknown
    AwaitPublish(ctx context.Context, acct Account, pr PublishResult) (PublishResult, error)        // TikTok status/fetch, YouTube processing, LinkedIn lifecycleState
    Reconcile(ctx context.Context, acct Account, st AttemptState) (PublishResult, error)            // per-platform lookup described above
    Delete(ctx context.Context, acct Account, remoteID string) error                                // ErrNotSupported for TikTok
}
```

Error classes ที่ควรแยก: `ErrAuthExpired` (refresh/re-auth), `ErrRateLimited{RetryAfter}`, `ErrQuotaExhausted` (YouTube/X credits — ไม่ retry วันนี้), `ErrPolicyRejected` (TikTok `spam_risk*`, `unaudited_client_can_only_post_to_private_accounts`, X 403 video length), `ErrMediaInvalid`, `ErrTransient` (5xx), `ErrUnknownOutcome` (timeout หลังส่ง create).

---

## 8. Open questions / must verify before implementation

| # | Question | Why UNVERIFIED | How to verify |
|---|---|---|---|
| 1 | X: self-reply (first comment ต่อโพสต์ตัวเอง) ผ่าน reply restriction ของ self-serve หรือไม่ | เอกสารพูดเฉพาะ “summoned by original author” | ทดสอบด้วยบัญชีทดสอบ |
| 2 | X: เงื่อนไข “Post: Create (with URL)” ($0.20) นับอย่างไร | หน้า pricing ไม่นิยาม | โพสต์ทดสอบแล้วดู usage ใน Developer Console |
| 3 | X: `Idempotency-Key` เปิดใช้กับแอปเราหรือไม่ | เอกสาร: “When enabled for the calling app” | ส่งซ้ำแล้วดู header `idempotency-replayed` |
| 4 | X: ราคา `GET /2/tweets/analytics` และ media upload | ไม่อยู่ในตารางราคา | ดู Developer Console |
| 5 | TikTok: ค่าธรรมเนียม API / commercial terms | ไม่พบในเอกสาร | อ่าน TikTok Developer ToS |
| 6 | TikTok: self-hosted/single-team instance ผ่าน app review/audit ได้หรือไม่ | guideline ห้าม “tool for accounts you or your team manages” | ติดต่อ TikTok support ก่อนลงทุน |
| 7 | TikTok: `video.list` คืนวิดีโอ `SELF_ONLY` หรือไม่ (สำหรับ reconcile) | เอกสารไม่ระบุ | ทดสอบใน sandbox |
| 8 | TikTok: ระยะเวลา Direct Post audit | ไม่ระบุ | สอบถาม TikTok |
| 9 | YouTube: uploads playlist แสดงวิดีโอ private ต่อเจ้าของหรือไม่ | ไม่ได้ตรวจ | ทดสอบ playlistItems.list |
| 10 | YouTube: รูปแบบไฟล์/codec ที่แนะนำ | หน้า Help 1722171 ดึงเนื้อหาไม่สำเร็จ | เปิดหน้า https://support.google.com/youtube/answer/1722171 ด้วยเบราว์เซอร์ |
| 11 | LinkedIn: ค่าธรรมเนียม, PKCE support, ระยะเวลา Standard tier review | ไม่พบในหน้าที่ตรวจ | อ่าน Marketing API Terms; ติดต่อ Developer Support |
| 12 | LinkedIn: video max size (500 MB vs 5 GB) | หน้าเดียวกันขัดกัน | ทดสอบ upload ไฟล์ >500 MB |
| 13 | Pinterest: ค่าธรรมเนียม, webhook, video max file size, ระยะเวลา Standard review | ไม่พบในเอกสาร | อ่าน Developer Terms; ติดต่อ API support |
| 14 | Pinterest: `PINNER_DATA_ACCESS_DENIED` ครอบคลุม create Pin บน non-business account หรือไม่ | เอกสารพูดถึง “request a board or Pin” | ทดสอบด้วยบัญชี personal |

---

## 9. Third-party hints (secondary, ไม่ใช้เป็นหลักฐาน)

- Mixpost docs (https://docs.mixpost.app/services/social/tik-tok/faq/) ระบุว่าเวอร์ชันที่ใช้ภายในองค์กรไม่สามารถขอ TikTok App Review ได้ เพราะ TikTok ต้องการแอปสำหรับ “wide audience” — สอดคล้องกับ TikTok Content Sharing Guidelines และยืนยันความเสี่ยงข้อ 2.8 สำหรับ self-hosted.
- บล็อก veed.io อ้างว่าต้องใส่ `#Shorts` และความยาว ≤60 วินาที — **ขัดกับ** YouTube Help ปัจจุบัน (≤3 นาที, square/vertical) จึงไม่ใช้.

## 10. Source index (official)

- X: https://docs.x.com/x-api/getting-started/pricing · https://docs.x.com/resources/fundamentals/authentication/oauth-2-0/authorization-code · https://docs.x.com/fundamentals/authentication/oauth-2-0/oauth-1-0a-token-exchange · https://docs.x.com/x-api/media/quickstart/media-upload-chunked · https://docs.x.com/x-api/media/introduction · https://docs.x.com/x-api/media/quickstart/best-practices · https://docs.x.com/x-api/posts/create-post · https://docs.x.com/x-api/posts/manage-tweets/integrate · https://docs.x.com/x-api/fundamentals/rate-limits · https://docs.x.com/x-api/fundamentals/edit-posts · https://docs.x.com/x-api/fundamentals/metrics · https://docs.x.com/x-api/posts/get-post-analytics · https://docs.x.com/x-api/getting-started/getting-access · https://docs.x.com/tools/playground · https://docs.x.com/changelog
- TikTok: https://developers.tiktok.com/docs/en/content-posting-api-overview · …/content-posting-api-get-started · …/content-posting-api-get-started-upload-content · …/content-posting-api-reference-direct-post · …/content-posting-api-reference-photo-post · …/content-posting-api-reference-send-video-file · …/content-posting-api-reference-get-video-status · …/content-posting-api-track-post-status · …/content-posting-api-media-requirements · …/content-posting-api-media-transfer-guide · …/content-posting-api-reference-query-creator-info · …/content-sharing-guidelines · …/oauth-user-access-token-management · …/login-kit-web · …/add-a-sandbox · …/app-review-guidelines · …/getting-started-faq · …/tiktok-api-v2-rate-limit · …/tiktok-api-v2-video-query · …/webhooks-overview
- YouTube/Google: https://developers.google.com/youtube/v3/docs/videos/insert · https://developers.google.com/youtube/v3/determine_quota_cost · https://developers.google.com/youtube/v3/revision_history · https://developers.google.com/youtube/v3/docs/videos · https://developers.google.com/youtube/v3/guides/using_resumable_upload_protocol · https://developers.google.com/youtube/v3/guides/quota_and_compliance_audits · https://developers.google.com/youtube/v3/guides/auth/server-side-web-apps · https://developers.google.com/identity/protocols/oauth2 · https://developers.google.com/identity/protocols/oauth2/production-readiness/sensitive-scope-verification · https://support.google.com/cloud/answer/7454865 · https://support.google.com/youtube/answer/12779649 · https://support.google.com/youtube/answer/15424877 · https://support.google.com/youtube/answer/71673 · https://developers.google.com/youtube/analytics/metrics · https://developers.google.com/youtube/v3/guides/push_notifications
- LinkedIn: https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api · …/shares/images-api · …/shares/videos-api · …/shares/multiimage-post-api · …/shares/documents-api · …/shares/comments-api · https://learn.microsoft.com/en-us/linkedin/marketing/versioning · https://learn.microsoft.com/en-us/linkedin/marketing/increasing-access · https://learn.microsoft.com/en-us/linkedin/marketing/community-management-app-review · https://learn.microsoft.com/en-us/linkedin/marketing/community-management/community-management-overview · https://learn.microsoft.com/en-us/linkedin/marketing/lms-faq · https://learn.microsoft.com/en-us/linkedin/shared/authentication/programmatic-refresh-tokens · https://learn.microsoft.com/en-us/linkedin/shared/authentication/authorization-code-flow · https://learn.microsoft.com/en-us/linkedin/shared/api-guide/concepts/rate-limits · https://learn.microsoft.com/en-us/linkedin/marketing/community-management/organizations · …/organizations/share-statistics · …/organizations/organization-access-control-by-role · …/organizations/organization-social-action-notifications · https://learn.microsoft.com/en-us/linkedin/marketing/integrations/recent-changes
- Pinterest: https://developers.pinterest.com/docs/getting-started/set-up-app/ · https://developers.pinterest.com/docs/getting-started/authentication-and-scopes/ · https://developers.pinterest.com/docs/key-concepts/access-tiers/ · https://developers.pinterest.com/docs/reference/rate-limits/ · https://developers.pinterest.com/docs/api-features/creating-boards-and-pins/ · https://developers.pinterest.com/docs/developer-tools/sandbox/ · https://developers.pinterest.com/docs/api/v5/pins-create/ · …/pins-delete/ · …/pins-update/ · …/pins-analytics/ · …/user_account-analytics/ · …/user_account-get/ · …/media-create/ · …/media-get/ · https://help.pinterest.com/en/article/review-pin-specs
