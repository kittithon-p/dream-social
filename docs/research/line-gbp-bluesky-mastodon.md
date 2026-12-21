# Dream Social — Platform API research: LINE Official Account, Google Business Profile, Bluesky, Mastodon

> **Verified on 2026-12-21** (Asia/Bangkok) — research-misc (ทุกข้อเท็จจริงดึงจากหน้าเอกสาร official ที่ fetch ในวันนี้ เว้นแต่จะระบุว่า secondary/UNVERIFIED)
>
> **API versions ที่พบในวันนี้**
> - LINE Messaging API: REST path `/v2/bot/...` (host `api.line.me`), channel access token endpoints `/oauth2/v2.1/token`, `/oauth2/v3/token` (stateless), `/v2/oauth/accessToken` (short-lived)
> - Google Business Profile: `mybusiness.googleapis.com/v4` (เอกสารเรียก Google My Business v4.9) สำหรับ `localPosts`/`media`; `mybusinessaccountmanagement v1`, `mybusinessbusinessinformation v1`, `businessprofileperformance v1`, `mybusinessnotifications v1` (มี channel `v1alpha` สำหรับฟีเจอร์ใหม่ — ห้ามใช้ใน production ตามเอกสาร)
> - Bluesky / AT Protocol: ไม่มีเลข version แบบ REST; อ้างอิง Lexicon จาก `bluesky-social/bsky` (namespace `app.bsky.*`) และ `bluesky-social/atproto` (namespace `com.atproto.*`) branch `main` ณ 2026-12-21 — หมายเหตุ: `docs.bsky.app` redirect ไป `bsky.network/docs` แล้ว
> - Mastodon: เอกสาร docs.joinmastodon.org ครอบคลุมถึง Mastodon **5.0.0** (เช่น `prompt` ใน `/oauth/authorize`, `allow_nonfunctional`) และ ‘mastodon API version 7’ (4.5.0). แต่ละ instance อาจรันเวอร์ชันต่างกัน

สถานะที่ใช้: **SUPPORTED** / **PARTIAL** / **NOT_SUPPORTED** / **UNVERIFIED** (UNVERIFIED = หาไม่เจอในเอกสาร official วันนี้ พร้อมระบุสิ่งที่ต้องตรวจ)

## TL;DR — ประเด็นสำคัญที่กระทบการออกแบบ

| Platform | Blocker / ความเสี่ยงหลัก | ค่าใช้จ่าย | Review / อนุมัติ | Test โดยไม่โพสต์สาธารณะ |
|---|---|---|---|---|
| LINE OA | ไม่ใช่ ‘โพสต์ feed’ แต่เป็นการ **ส่งข้อความแชทหาเพื่อนทุกคน** (broadcast) หรือกลุ่มเป้าหมาย (narrowcast); **ลบ/แก้ไขไม่ได้**; LINE VOOM **ยุติบริการแล้ว (ก.ย. 2026)** และไม่มี public posting API; ไม่มี user-OAuth (ลูกค้าต้องให้ channel credentials) | คิดตามจำนวนผู้รับ: TH ฟรี 300 ข้อความ/เดือน, เบสิก 1,280 บาท, โปร 1,780 บาท (+VAT 7%) | ไม่มี app review สำหรับ channel ของลูกค้าเอง; OAuth แบบ Module channel ต้องสมัครแบบนิติบุคคลกับ LINE | ไม่มี sandbox → ใช้ OA ทดสอบที่มีเพื่อนเฉพาะทีม + `validate` endpoints |
| Google Business Profile | ต้อง **ขออนุมัติ API access** (GBP verified+active ≥60 วัน + มีเว็บไซต์; quota 0 QPM = ยังไม่อนุมัติ); post-level insights ถูกยกเลิกแล้ว; ไม่มี idempotency key; **ไม่มี sandbox** | ไม่พบค่าบริการในเอกสาร | API access application (ไม่ระบุระยะเวลา) + Google OAuth consent/verification (ต้องตรวจ) | ไม่มี sandbox; ต้องใช้ location ทดสอบจริง |
| Bluesky | โพสต์ทุกอย่าง **เป็นสาธารณะ**; ต้องอัปโหลด bytes เอง (ไม่ดึงจาก URL); facets ใช้ **UTF-8 byte offset** (สำคัญกับภาษาไทย); OAuth atproto ต้องมี DPoP+PAR+PKCE และ client metadata URL ที่ public; post editing เพิ่งเปิด 2026-12-17 แต่เอกสาร write API ยังไม่มี | ฟรี (ไม่พบ paid tier) | ไม่มี app review | ไม่มี sandbox ทางการ; ใช้บัญชีทดสอบ / self-hosted PDS (ต้องตรวจ) |
| Mastodon | ต้อง **ลงทะเบียน app แยกทุก instance**; limit ต่างกันต่อ instance (อ่านจาก `/api/v2/instance`); มี `Idempotency-Key` (เก็บ 1 ชม.) และ `scheduled_at` แบบ native | ฟรี | ไม่มี app review (แต่ละ instance มีกฎของตัวเอง) | โพสต์แบบ `visibility=private`/`direct` บนบัญชีทดสอบ หรือรัน instance เอง |

---

## 1. LINE Official Account (Messaging API)

### 1.1 สรุป

- เส้นทาง ‘publish’ ทางการเพียงทางเดียวคือ **Messaging API** ส่งข้อความเข้าแชทของผู้ที่เป็นเพื่อนกับ OA: `POST https://api.line.me/v2/bot/message/broadcast` (ทุกคน) หรือ `POST https://api.line.me/v2/bot/message/narrowcast` (กลุ่มเป้าหมายตาม audience/demographic) — ไม่ใช่การโพสต์ลง feed สาธารณะ ([reference](https://developers.line.biz/en/reference/messaging-api/#send-broadcast-message), [sending messages](https://developers.line.biz/en/docs/messaging-api/sending-messages/))
- **LINE VOOM ยุติบริการแล้ว**: Help Center ประเทศไทยระบุ ‘The LINE VOOM service was discontinued on September 28, 2026. As a result, the feature to post content on VOOM Studio has also been discontinued.’ ([TH help](https://help2.line.me/official_account_th/web/categoryId/20008540/3/pc?lang=en)); Help Center global ระบุวันที่ September 30, 2026 ([global help](https://help.line.me/official_account/web/categoryId/20009226/pc)). ไม่พบ VOOM posting API ใน Messaging API reference (ค้นคำว่า VOOM/timeline ในไฟล์ reference ฉบับเต็มแล้ว ไม่พบ) → **ไม่มีทางโพสต์ VOOM ได้ทั้ง API และ UI อีกต่อไป**
- Authentication ใช้ **channel access token** (ไม่ใช่ user OAuth): ลูกค้าต้องสร้าง LINE OA → เปิด Messaging API ใน LINE Official Account Manager → นำ Channel ID/Channel secret (หรือ assertion signing key) มากรอกใน Dream Social ([getting started](https://developers.line.biz/en/docs/messaging-api/getting-started/), [channel access token](https://developers.line.biz/en/docs/basics/channel-access-token/))
- คิดเงินตาม **จำนวนผู้รับ** ไม่ใช่จำนวน request: broadcast ถึงเพื่อน 5,000 คน = 5,000 ข้อความ; reply message ไม่นับ ([pricing](https://developers.line.biz/en/docs/messaging-api/pricing/))
- ส่งแล้ว **ลบหรือแก้ไขไม่ได้** ผ่าน API (ไม่พบ endpoint) → UI ของ Dream Social ต้องเตือนผู้ใช้ก่อนกดส่ง

### 1.2 Capability table

| Capability | Status | Notes | Source |
|---|---|---|---|
| OAuth connection | PARTIAL | Messaging API ไม่มี user-OAuth สำหรับเครื่องมือภายนอก: ลูกค้ากรอก Channel ID + Channel secret แล้ว server ออก token เอง (`POST /oauth2/v3/token` stateless ด้วย `client_credentials`). มี OAuth 2.0 แบบ **Module channel** (`https://manager.line.biz/module/auth/v1/authorize`, scope เช่น `message:send message:receive`) แต่ ‘available only to corporate customers who have made the prescribed applications’ | [https://developers.line.biz/en/docs/basics/channel-access-token/](https://developers.line.biz/en/docs/basics/channel-access-token/), [https://developers.line.biz/en/docs/partner-docs/module-technical-attach-channel/](https://developers.line.biz/en/docs/partner-docs/module-technical-attach-channel/) |
| Token refresh | SUPPORTED | ไม่มี refresh token; ออก token ใหม่ได้เรื่อยๆ: stateless (15 นาที, ไม่จำกัดจำนวน, revoke ไม่ได้), short-lived (`POST /v2/oauth/accessToken`, 30 วัน, ≤30 ต่อ channel, เกินแล้วตัวเก่าสุดถูก revoke), v2.1 (`POST /oauth2/v2.1/token` ด้วย JWT, ≤30 วัน, ≤30 ต่อ channel) | [https://developers.line.biz/en/reference/messaging-api/#issue-stateless-channel-access-token](https://developers.line.biz/en/reference/messaging-api/#issue-stateless-channel-access-token) |
| Token expiration | SUPPORTED | stateless 15 นาที; short-lived 30 วัน; v2.1 กำหนดเองได้สูงสุด 30 วัน; long-lived ไม่หมดอายุ (ออกจาก Console เท่านั้น, ได้ 1 ตัว, reissue แล้วตัวเก่าใช้ต่อได้สูงสุด 24 ชม.) | [https://developers.line.biz/en/docs/basics/channel-access-token/](https://developers.line.biz/en/docs/basics/channel-access-token/) |
| Account validation | SUPPORTED | `GET https://api.line.me/v2/bot/info` คืน `userId`, `basicId`, `premiumId`, `displayName`, `pictureUrl`, `chatMode`; ตรวจ token ด้วย `GET /oauth2/v2.1/verify` หรือ `POST /v2/oauth/verify`; ตรวจโควตาด้วย `GET /v2/bot/message/quota` | [https://developers.line.biz/en/reference/messaging-api/#get-bot-info](https://developers.line.biz/en/reference/messaging-api/#get-bot-info) |
| Text publishing | SUPPORTED | message object `type: text` สูงสุด 5,000 ตัวอักษร (นับ UTF-16 code unit), ส่งได้ ≤5 message objects ต่อ request; มี `textV2` (mention/emoji substitution) | [https://developers.line.biz/en/reference/messaging-api/#text-message](https://developers.line.biz/en/reference/messaging-api/#text-message) |
| Image publishing | SUPPORTED | `type: image` ต้องมี `originalContentUrl` (HTTPS TLS1.2+, JPEG/PNG, ≤10 MB) + `previewImageUrl` (JPEG/PNG, ≤1 MB); URL ≤2,000 ตัวอักษร | [https://developers.line.biz/en/reference/messaging-api/#image-message](https://developers.line.biz/en/reference/messaging-api/#image-message) |
| Video publishing | SUPPORTED | `type: video` `originalContentUrl` mp4 ≤200 MB + `previewImageUrl` (≤1 MB); option `trackingId` สำหรับ video viewing complete event | [https://developers.line.biz/en/reference/messaging-api/#video-message](https://developers.line.biz/en/reference/messaging-api/#video-message) |
| Carousel / multi-image | PARTIAL | ไม่มี ‘อัลบั้มโพสต์’; ทำได้โดยส่งหลาย message objects (≤5) ใน request เดียว หรือใช้ Template message (carousel / image carousel) / Flex Message carousel / Imagemap | [https://developers.line.biz/en/docs/messaging-api/message-types/](https://developers.line.biz/en/docs/messaging-api/message-types/) |
| Reels / short video | NOT_SUPPORTED | ไม่มี short-video surface ใน Messaging API; LINE VOOM (ที่เคยมี short video) ยุติแล้ว | [https://help2.line.me/official_account_th/web/categoryId/20008540/3/pc?lang=en](https://help2.line.me/official_account_th/web/categoryId/20008540/3/pc?lang=en) |
| Stories | NOT_SUPPORTED | ไม่มี stories API; ฟีเจอร์โพสต์/สตอรี่บน VOOM Studio ยุติแล้ว | [https://help.line.me/official_account/web/categoryId/20009226/pc](https://help.line.me/official_account/web/categoryId/20009226/pc) |
| First comment | NOT_SUPPORTED | ข้อความแชทไม่มีระบบคอมเมนต์ (ทางเลือก: ส่ง message object ที่ 2 ใน request เดียวกัน) | [https://developers.line.biz/en/docs/messaging-api/sending-messages/](https://developers.line.biz/en/docs/messaging-api/sending-messages/) |
| Analytics / insights | PARTIAL | `GET /v2/bot/insight/message/event?requestId=` (เฉพาะ broadcast/narrowcast): `overview.delivered`, `uniqueImpression`, `uniqueClick`, `uniqueMediaPlayed`, `uniqueMediaPlayed100Percent`, `messages[].impression`, `mediaPlayed*`, `clicks[].url/click/uniqueClick`; ค่าที่ <20 เป็น `null`; สถิติอัปเดตแค่ 14 วันหลังส่ง; มี `insight/followers`, `insight/demographic`, `insight/message/delivery` (rate limit 60 req/ชม.) | [https://developers.line.biz/en/reference/messaging-api/#get-message-event](https://developers.line.biz/en/reference/messaging-api/#get-message-event) |
| Post deletion | NOT_SUPPORTED | ไม่พบ endpoint สำหรับ unsend/ลบข้อความที่ส่งแล้วใน Messaging API reference (มีเพียง webhook `unsend` event เมื่อ *ผู้ใช้* ยกเลิกข้อความ) | [https://developers.line.biz/en/reference/messaging-api/](https://developers.line.biz/en/reference/messaging-api/) |
| Post editing | NOT_SUPPORTED | ไม่พบ endpoint แก้ไขข้อความที่ส่งแล้ว (`edit` event ใน webhook คือผู้ใช้แก้ไขข้อความของตัวเอง) | [https://developers.line.biz/en/reference/messaging-api/#webhook-event-objects](https://developers.line.biz/en/reference/messaging-api/#webhook-event-objects) |
| Rate limits | SUPPORTED | broadcast & narrowcast **60 requests/ชั่วโมง ต่อ channel** (token bucket); endpoints อื่นส่วนใหญ่ 2,000 rps; 429 ทั้งกรณี rate limit และโควตาข้อความรายเดือนหมด | [https://developers.line.biz/en/reference/messaging-api/#rate-limits](https://developers.line.biz/en/reference/messaging-api/#rate-limits) |
| API pricing | SUPPORTED | ไทย (ไม่รวม VAT 7%): ฟรี 0 บาท/300 ข้อความ; เบสิก 1,280 บาท/15,000 ข้อความ + 0.1 บาท/ข้อความเพิ่ม; โปร 1,780 บาท/35,000 ข้อความ + 0.06 บาท/ข้อความเพิ่ม. ไม่มีราคา USD ทางการ | [https://lineforbusiness.com/th/service/line-oa-features/broadcast-message](https://lineforbusiness.com/th/service/line-oa-features/broadcast-message), [https://developers.line.biz/en/docs/messaging-api/pricing/](https://developers.line.biz/en/docs/messaging-api/pricing/) |
| App review / audit | SUPPORTED (ไม่ต้องรีวิว) | ใช้ channel ของ OA ตัวเองไม่ต้องผ่าน app review; ต้องสร้าง Messaging API channel ผ่าน LINE Official Account Manager เท่านั้น (สร้างจาก Console ไม่ได้ตั้งแต่ 4 ก.ย. 2024); Module channel (OAuth) ต้องสมัครเชิงพาณิชย์กับ LINE (ระยะเวลา UNVERIFIED) | [https://developers.line.biz/en/docs/messaging-api/getting-started/](https://developers.line.biz/en/docs/messaging-api/getting-started/), [https://developers.line.biz/en/docs/partner-docs/module-technical-attach-channel/](https://developers.line.biz/en/docs/partner-docs/module-technical-attach-channel/) |
| Media requirements | SUPPORTED | LINE **ดึงจาก public HTTPS URL** (ไม่มี upload endpoint สำหรับข้อความขาออก); รายละเอียดในหัวข้อ 1.3 | [https://developers.line.biz/en/reference/messaging-api/#image-message](https://developers.line.biz/en/reference/messaging-api/#image-message) |
| Native scheduling | NOT_SUPPORTED | broadcast/narrowcast ไม่มีพารามิเตอร์เวลาส่ง; Dream Social ต้องจัดคิวเอง (การตั้งเวลาใน LINE OA Manager เป็นฟีเจอร์ UI ไม่ใช่ API) | [https://developers.line.biz/en/reference/messaging-api/#send-broadcast-message](https://developers.line.biz/en/reference/messaging-api/#send-broadcast-message) |
| Required account type | SUPPORTED | LINE Official Account (Business ID) + เปิด Messaging API; narrowcast แบบใช้ attribute ต้องมี target reach ≥100 และผู้รับสุดท้าย ≥50; ผู้ใช้อายุต่ำกว่า 20 ปีในไทยถูกตัดออกเมื่อ filter | [https://developers.line.biz/en/reference/messaging-api/#send-narrowcast-message](https://developers.line.biz/en/reference/messaging-api/#send-narrowcast-message) |
| Sandbox / test mode | NOT_SUPPORTED | ไม่มี sandbox; มี `POST /v2/bot/message/validate/broadcast` (และ `/validate/narrowcast`, `/validate/push`) ตรวจ message objects โดยไม่ส่ง | [https://developers.line.biz/en/reference/messaging-api/#validate-message-objects-of-broadcast-message](https://developers.line.biz/en/reference/messaging-api/#validate-message-objects-of-broadcast-message) |
| Webhooks | SUPPORTED | follow/unfollow/message/postback/unsend/edit ฯลฯ ตรวจลายเซ็น `x-line-signature`; LINE ไม่เปิดเผย IP (ห้ามกรองด้วย IP); ไม่มี delivery receipt ของ broadcast | [https://developers.line.biz/en/reference/messaging-api/#webhooks](https://developers.line.biz/en/reference/messaging-api/#webhooks) |

### 1.3 Media requirements

| ประเภท | Format | ขนาดสูงสุด | อื่นๆ |
|---|---|---|---|
| Image (`originalContentUrl`) | JPEG, PNG | 10 MB | HTTPS TLS 1.2+, URL ≤2,000 chars, percent-encoded UTF-8 |
| Image preview (`previewImageUrl`) | JPEG, PNG | 1 MB | อุปกรณ์บางเครื่องอาจใช้ original เป็น preview |
| Video (`originalContentUrl`) | mp4 | 200 MB | วิดีโอที่กว้าง/สูงมากอาจถูก crop; preview ควรมี aspect ratio เดียวกับวิดีโอ; ความยาวสูงสุด **UNVERIFIED** (reference ไม่ระบุ) |
| Video preview | JPEG, PNG | 1 MB | — |
| Request body ทั้งหมด | JSON | 2 MB (413 ถ้าเกิน) | — |

- LINE เป็นฝ่าย **ดึงไฟล์จาก URL**: URL ต้องเข้าถึงได้จากอินเทอร์เน็ต (self-hosted ต้องมี public HTTPS media endpoint หรือ object storage ที่ public/presigned)
- ระยะเวลาที่ URL ต้องคงอยู่ / LINE cache ไฟล์นานเท่าไร: **UNVERIFIED** — ต้องทดสอบ; แนะนำให้ URL อยู่ถาวรอย่างน้อยตลอดอายุข้อความ

### 1.4 Rate limits & quota

- Per-channel token bucket: broadcast/narrowcast/insight = 60 req/ชม.; audience management = 60 req/นาที; อื่นๆ 2,000 rps ([rate limits](https://developers.line.biz/en/reference/messaging-api/#rate-limits))
- โควตาข้อความรายเดือน: `GET /v2/bot/message/quota` (`type`, `value`) และ `GET /v2/bot/message/quota/consumption` (`totalUsage` — ค่าประมาณและรวมยอดที่ ‘จอง’ ไว้สำหรับ narrowcast) ([get quota](https://developers.line.biz/en/reference/messaging-api/#get-quota))
- Narrowcast จองโควตาเท่ากับ **target reach ทั้งหมด** ไม่ใช่จำนวนผู้รับจริง → ระหว่าง narrowcast กำลังส่ง request อื่นอาจได้ `429 You have reached your monthly limit.` แม้โควตายังเหลือ; ใช้ `limit.upToRemainingQuota` / `limit.max` เพื่อคุม ([narrowcast cautions](https://developers.line.biz/en/reference/messaging-api/#send-narrowcast-message-cautions))
- Guidelines ห้าม load test ผ่าน LINE Platform และห้ามส่ง request จำนวนมากเพื่อทดสอบ ([guidelines](https://developers.line.biz/en/docs/messaging-api/development-guidelines/))

### 1.5 Pricing (Thailand, ตรวจ 2026-12-21)

| แพ็กเกจ | ราคา/เดือน (ไม่รวม VAT 7%) | ข้อความฟรี/เดือน | ข้อความเพิ่ม |
|---|---|---|---|
| ฟรี | 0 บาท | 300 | ส่งเพิ่มไม่ได้ |
| เบสิก | 1,280 บาท | 15,000 | 0.1 บาท/ข้อความ |
| โปร | 1,780 บาท | 35,000 | 0.06 บาท/ข้อความ |

ที่มา: [LINE for Business TH](https://lineforbusiness.com/th/service/line-oa-features/broadcast-message). การนับ: 1 ผู้รับ = 1 ข้อความ ไม่ว่าใน request จะมีกี่ message objects; ผู้ที่บล็อก OA ไม่ถูกนับ; push/multicast/broadcast/narrowcast ถูกนับ, reply ไม่นับ ([pricing](https://developers.line.biz/en/docs/messaging-api/pricing/)). ส่งเกินโควตาจะได้ error และ **ข้อความไม่ถูกส่ง**. ราคา USD: ไม่มีราคา USD ทางการ (LINE ประกาศเป็น THB)

### 1.6 App review

- ไม่มี app review สำหรับการเรียก Messaging API ด้วย channel ของ OA ตัวเอง
- ข้อควรระวังเรื่อง **provider**: เลือก provider ให้ OA แล้วเปลี่ยนไม่ได้ และ user ID ต่างกันตาม provider; เอกสารเตือนกรณี ‘Channels are created under a provider managed by a service (company) that operates channel management tools’ → สำหรับ Dream Social (self-hosted) ให้ลูกค้าสร้าง channel ภายใต้ provider ของลูกค้าเอง แล้วกรอก credentials ([getting started](https://developers.line.biz/en/docs/messaging-api/getting-started/))
- หากต้องการ flow แบบ ‘กดเชื่อมต่อ’ (OAuth) ต้องใช้ Module channel ซึ่งต้องสมัครกับ LINE (corporate customers only; ระยะเวลา/เกณฑ์ UNVERIFIED — ต้องติดต่อ LINE Marketplace) ([module](https://developers.line.biz/en/docs/partner-docs/module-technical-attach-channel/))

### 1.7 Test / sandbox strategy

1. สร้าง **LINE OA สำหรับทดสอบ** (แพ็กเกจฟรี 300 ข้อความ/เดือน) ให้มีเพื่อนเฉพาะสมาชิกทีม → broadcast ไปถึงแค่ทีม จึงไม่ ‘public’
2. ใช้ `POST /v2/bot/message/validate/broadcast` ใน CI เพื่อตรวจ message objects โดยไม่ส่งจริง (rate 2,000 rps)
3. ใช้ `notificationDisabled: true` ระหว่างทดสอบเพื่อลดการรบกวน
4. ห้าม load test ผ่าน LINE (guideline) → ทำ mock server ของ `api.line.me` สำหรับ load/integration test
5. Narrowcast ด้วย demographic ทดสอบไม่ได้ใน OA เล็ก (ต้อง target reach ≥100, ผู้รับ ≥50) → ทดสอบเฉพาะ audience แบบ upload user IDs (ไม่มีขั้นต่ำสำหรับ audience ที่สร้างด้วย user ID ของ OA เดียวกัน)

### 1.8 Risks / gotchas

- **ไม่มี message ID คืนมาจาก broadcast** (response `200 {}`) → ต้องเก็บ `X-Line-Request-Id` จาก response header เพื่อใช้กับ insight และ redelivery
- **Idempotency**: ใส่ `X-Line-Retry-Key` (UUID) **ตั้งแต่ request แรก**; ใช้ได้ 24 ชม.; retry ซ้ำหลังสำเร็จจะได้ `409` + header `x-line-accepted-request-id`; ห้ามเปลี่ยน body/ผู้รับเมื่อใช้ key เดิม; ถ้าใช้ key เดิมหลัง 24 ชม. จะ **ส่งซ้ำ** ([retry](https://developers.line.biz/en/docs/messaging-api/retrying-api-request/))
- Narrowcast เป็น async: ได้ `202` แล้วต้อง poll `GET /v2/bot/message/progress/narrowcast?requestId=` (`phase`: waiting/sending/succeeded/failed, `errorCode` 1–5) ดูได้แค่ 14 วัน
- ส่งแล้วแก้/ลบไม่ได้ → ต้องมี confirmation + preview ใน UI
- LINE VOOM ไม่มีแล้ว — ถ้า requirement เดิมคาดหวัง ‘โพสต์ timeline’ ต้องตัดออกจาก scope
- Webhook ต้องตอบเร็ว/ประมวลผล async; ตรวจ signature; ห้าม whitelist IP

---

## 2. Google Business Profile (Business Profile APIs)

### 2.1 สรุป

- โพสต์ผ่าน `accounts.locations.localPosts` (Google My Business API **v4**, host `mybusiness.googleapis.com`) — create/get/list/patch/delete ([REST resource](https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts))
- **ต้องขออนุมัติ API access ก่อน**: ผู้สมัครต้องดูแล GBP ที่ ‘verified and active for 60+ days’ และมีเว็บไซต์ของธุรกิจ, ยื่นผ่าน GBP API contact form เลือก ‘Application for Basic API Access’ พร้อม Project Number; ตรวจผลจาก quota ใน Cloud Console — **0 QPM = ยังไม่อนุมัติ, 300 QPM = อนุมัติแล้ว** ([prerequisites](https://developers.google.com/my-business/content/prereqs))
- **ข้อจำกัดเชิงนโยบายสำคัญสำหรับ self-hosted**: policies ระบุว่าผู้ให้บริการเครื่องมือ ‘cannot require them [end-clients] to apply for their own Business Profile project’ และในอีกข้อ ‘Any automatic or programmatic use of Business Profile by agencies or end-clients requires them to use their own Business Profile project’ → ถ้า Dream Social แจกจ่ายให้ลูกค้า self-host ลูกค้าแต่ละรายจะต้องมี Google Cloud project + ขอ API access ของตัวเอง; ต้องให้ทีม legal/PM ตีความก่อนออกแบบ onboarding ([policies](https://developers.google.com/my-business/content/policies))
- **ไม่มี sandbox**: ‘There's no Sandbox environment for the Business Profile APIs’ ([basic setup](https://developers.google.com/my-business/content/basic-setup))
- Post-level insights (`localPosts.reportInsights`) ถูก discontinue ตั้งแต่ 2023-02-20 ตาม deprecation schedule แม้ reference ยังแสดง method อยู่ ([deprecation schedule](https://developers.google.com/my-business/content/sunset-dates))

### 2.2 Capability table

| Capability | Status | Notes | Source |
|---|---|---|---|
| OAuth connection | SUPPORTED | Google OAuth 2.0 authorization code (web server flow, `access_type=offline`), scope `https://www.googleapis.com/auth/business.manage` (`plus.business.manage` deprecated) | [https://developers.google.com/my-business/content/implement-oauth](https://developers.google.com/my-business/content/implement-oauth) |
| Token refresh | SUPPORTED | refresh token แลก access token ใหม่ที่ `https://oauth2.googleapis.com/token`; refresh token ใช้ได้จนกว่าจะถูก revoke/หมดอายุตามเงื่อนไข | [https://developers.google.com/identity/protocols/oauth2](https://developers.google.com/identity/protocols/oauth2) |
| Token expiration | SUPPORTED | access token ตัวอย่าง `expires_in: 3920` วินาที (~1 ชม.); refresh token หมดอายุถ้าไม่ได้ใช้ 6 เดือน, ผู้ใช้ revoke, เกิน 100 refresh tokens ต่อ Google Account ต่อ client ID (ตัวเก่าสุดถูกยกเลิก), และ **7 วัน** ถ้า consent screen ยังอยู่สถานะ ‘Testing’ แบบ External | [https://developers.google.com/identity/protocols/oauth2#expiration](https://developers.google.com/identity/protocols/oauth2) |
| Account validation | SUPPORTED | `GET https://mybusinessaccountmanagement.googleapis.com/v1/accounts` แล้ว `GET https://mybusinessbusinessinformation.googleapis.com/v1/{parent=accounts/*}/locations?readMask=...` เพื่อให้ผู้ใช้เลือก location; การโพสต์ต้อง location ที่ verified (โพสต์จาก profile ที่ยังไม่ verified จะอยู่สถานะ Pending) | [https://developers.google.com/my-business/reference/accountmanagement/rest/v1/accounts/list](https://developers.google.com/my-business/reference/accountmanagement/rest/v1/accounts/list), [https://support.google.com/business/answer/7342169?hl=en](https://support.google.com/business/answer/7342169?hl=en) |
| Text publishing | SUPPORTED | `topicType: STANDARD` + `summary` (+ optional `callToAction` actionType BOOK/ORDER/SHOP/LEARN_MORE/SIGN_UP/CALL); EVENT/OFFER ต้องมี `event` (title+schedule); ALERT ‘not always available’. ความยาว summary สูงสุด: **UNVERIFIED** (ไม่พบในเอกสารวันนี้ ต้องทดสอบ) | [https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts](https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts), [https://developers.google.com/my-business/content/posts-data](https://developers.google.com/my-business/content/posts-data) |
| Image publishing | SUPPORTED | `media[]` ใช้ได้เฉพาะ `sourceUrl` (‘sourceUrl is the only supported data field for a LocalPost MediaItem’) และ ‘media for local posts must be uploaded from a URL’ | [https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts](https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts), [https://developers.google.com/my-business/content/upload-photos](https://developers.google.com/my-business/content/upload-photos) |
| Video publishing | UNVERIFIED | MediaItem มี `mediaFormat: VIDEO` และ Help Center ระบุว่าโพสต์ใส่วิดีโอได้ แต่ไม่พบตัวอย่าง/ยืนยันว่า `localPosts.create` รับ VIDEO ผ่าน `sourceUrl` → ต้องทดสอบกับ location จริง | [https://developers.google.com/my-business/reference/rest/v4/accounts.locations.media](https://developers.google.com/my-business/reference/rest/v4/accounts.locations.media), [https://support.google.com/business/answer/7342169?hl=en](https://support.google.com/business/answer/7342169?hl=en) |
| Carousel / multi-image | UNVERIFIED | `media` เป็น array แต่เอกสารไม่ระบุจำนวนสูงสุดหรือการแสดงผลแบบหลายรูป → ต้องทดสอบ | [https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts](https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts) |
| Reels / short video | NOT_SUPPORTED | ไม่มี surface แบบ reels ใน Business Profile | [https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts](https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts) |
| Stories | NOT_SUPPORTED | ไม่มี stories ใน Business Profile APIs | [https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts](https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts) |
| First comment | NOT_SUPPORTED | Local post ไม่มีระบบคอมเมนต์ | [https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts](https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts) |
| Analytics / insights | PARTIAL | ระดับโพสต์: `localPosts.reportInsights` ถูก discontinue (2023-02-20). ระดับ location: Performance API `locations.fetchMultiDailyMetricsTimeSeries` metrics `BUSINESS_IMPRESSIONS_DESKTOP_MAPS/DESKTOP_SEARCH/MOBILE_MAPS/MOBILE_SEARCH`, `BUSINESS_CONVERSATIONS`, `BUSINESS_DIRECTION_REQUESTS`, `CALL_CLICKS`, `WEBSITE_CLICKS`, `MESSAGING_CLICKS`, `BUSINESS_BOOKINGS`, `BUSINESS_FOOD_ORDERS`, `BUSINESS_FOOD_MENU_CLICKS` + search keyword impressions รายเดือน | [https://developers.google.com/my-business/content/sunset-dates](https://developers.google.com/my-business/content/sunset-dates), [https://developers.google.com/my-business/reference/performance/rest](https://developers.google.com/my-business/reference/performance/rest) |
| Post deletion | SUPPORTED | `DELETE /v4/accounts/{accountId}/locations/{locationId}/localPosts/{localPostId}` | [https://developers.google.com/my-business/content/posts-data](https://developers.google.com/my-business/content/posts-data) |
| Post editing | SUPPORTED | `PATCH .../localPosts/{localPostId}?updateMask=summary` | [https://developers.google.com/my-business/content/posts-data](https://developers.google.com/my-business/content/posts-data) |
| Rate limits | SUPPORTED | default 300 QPM ต่อ API (Business Information: Update Location 10,000 QPD, edits 10/นาที/profile); localPosts อยู่ใน Google My Business API — quota เฉพาะของ localPosts **UNVERIFIED** (ตาราง quota ไม่แยก) ให้อ่านจาก Cloud Console | [https://developers.google.com/my-business/content/limits](https://developers.google.com/my-business/content/limits) |
| API pricing | UNVERIFIED | ไม่พบค่าธรรมเนียม API ในเอกสาร GBP; การเปิด API อาจ ‘If prompted, enable billing’ → ต้องตรวจใน Cloud Console ว่ามี billing requirement หรือไม่ | [https://developers.google.com/my-business/content/basic-setup](https://developers.google.com/my-business/content/basic-setup) |
| App review / audit | SUPPORTED (ต้องอนุมัติ) | (1) API access application (เกณฑ์ GBP ≥60 วัน + เว็บไซต์; ระยะเวลาไม่ระบุ — ‘A follow-up email will be sent’) (2) Google อาจขอ demo account ภายใน 7 วัน (3) OAuth consent screen verification สำหรับ public app — การจัด `business.manage` เป็น sensitive scope หรือไม่ **UNVERIFIED** ต้องดูใน Cloud Console | [https://developers.google.com/my-business/content/prereqs](https://developers.google.com/my-business/content/prereqs), [https://developers.google.com/my-business/content/policies](https://developers.google.com/my-business/content/policies), [https://developers.google.com/identity/protocols/oauth2/scopes](https://developers.google.com/identity/protocols/oauth2/scopes) |
| Media requirements | PARTIAL | Google **ดึงจาก public URL** (`sourceUrl` ‘publicly accessible URL’); API: รูปต้อง ≥250px ด้านสั้น และ ≥10,240 bytes; Help Center: JPG/PNG 10KB–5MB, แนะนำ 720×720; วิดีโอ ≤30 วินาที, ≤75MB, ≥720p | [https://developers.google.com/my-business/reference/rest/v4/accounts.locations.media](https://developers.google.com/my-business/reference/rest/v4/accounts.locations.media), [https://support.google.com/business/answer/6103862?hl=en](https://support.google.com/business/answer/6103862?hl=en) |
| Native scheduling | SUPPORTED | field `scheduledTime` (‘If set, determines when a post will be published’), state `SCHEDULED`; recurring posts ผ่าน `event.recurrenceInfo` (เพิ่ม 2026-04-07) | [https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts](https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts), [https://developers.google.com/my-business/content/latest-updates](https://developers.google.com/my-business/content/latest-updates) |
| Required account type | SUPPORTED | Google Account ที่เป็น owner/manager ของ location ที่ verified; ผู้สมัคร API ต้องใช้อีเมลที่เป็น owner/manager บน GBP; Workspace ต้องเปิด GBP มิฉะนั้น 403 | [https://developers.google.com/my-business/content/prereqs](https://developers.google.com/my-business/content/prereqs), [https://developers.google.com/my-business/content/basic-setup](https://developers.google.com/my-business/content/basic-setup) |
| Sandbox / test mode | NOT_SUPPORTED | ไม่มี sandbox (มี `validateOnly` ใน Business Information API สำหรับ location edits แต่ไม่พบใน `localPosts.create`) | [https://developers.google.com/my-business/content/basic-setup](https://developers.google.com/my-business/content/basic-setup) |
| Webhooks | PARTIAL | Notifications API ผ่าน Cloud Pub/Sub: `GOOGLE_UPDATE`, `NEW_REVIEW`, `UPDATED_REVIEW`, `NEW_CUSTOMER_MEDIA`, `DUPLICATE_LOCATION`, `VOICE_OF_MERCHANT_UPDATED` — **ไม่มี event สถานะโพสต์** (LIVE/REJECTED) ต้อง poll. หมายเหตุ: ตั้งแต่ 31 ม.ค. 2027 topic ต้องอยู่ project เดียวกับ OAuth client | [https://developers.google.com/my-business/reference/notifications/rest/v1/NotificationSetting](https://developers.google.com/my-business/reference/notifications/rest/v1/NotificationSetting), [https://developers.google.com/my-business/content/latest-updates](https://developers.google.com/my-business/content/latest-updates) |

### 2.3 Media requirements

| ประเภท | ข้อกำหนด | ที่มา |
|---|---|---|
| Photo (API) | ≥250px ด้านสั้น, ≥10,240 bytes (ยกเว้น PROFILE/COVER) | [MediaItem](https://developers.google.com/my-business/reference/rest/v4/accounts.locations.media) |
| Photo (Help Center) | JPG/PNG, 10 KB–5 MB, แนะนำ 720×720, ขั้นต่ำ 250×250 | [Help](https://support.google.com/business/answer/6103862?hl=en) |
| Video (Help Center) | ≤30 วินาที, ≤75 MB, ≥720p (format ไม่ระบุ) | [Help](https://support.google.com/business/answer/6103862?hl=en) |
| Delivery | **Public URL เท่านั้นสำหรับ local post** (upload bytes ผ่าน `media:startUpload` ใช้กับ location media ไม่ใช่ post) | [Upload media](https://developers.google.com/my-business/content/upload-photos) |
| Moderation | สื่อ/โพสต์ผ่านการ review; ‘It can take up to 24–48 hours before your photos and videos show’ | [Help](https://support.google.com/business/answer/6103862?hl=en) |

### 2.4 Rate limits

- 300 QPM default ต่อ API, quota v1 และ v1alpha ใช้ร่วมกัน; เกินได้ `429`/`RESOURCE_EXHAUSTED`; ใช้ exponential backoff + jitter ([limits](https://developers.google.com/my-business/content/limits), [versions](https://developers.google.com/my-business/content/api-versions))
- ขอเพิ่ม quota ได้ แต่มักถูกปฏิเสธถ้าใช้ <50% ของ quota หรือ traffic แบบ spiky ([limits](https://developers.google.com/my-business/content/limits))
- `localPosts.list` `pageSize` default 20, max 100 ([list](https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts/list))

### 2.5 Pricing

- ไม่พบราคา API ในเอกสาร Business Profile APIs → **UNVERIFIED**: ตรวจใน Cloud Console ว่าการ enable ‘Google My Business API’ ต้องผูก billing หรือไม่ (basic setup ระบุ ‘If prompted, enable billing’) ([basic setup](https://developers.google.com/my-business/content/basic-setup))

### 2.6 App review

1. Prerequisites: Google Account, Cloud project, Organization account, GBP verified+active ≥60 วัน, เว็บไซต์ธุรกิจ ([prereqs](https://developers.google.com/my-business/content/prereqs))
2. ยื่น ‘Application for Basic API Access’ ด้วยอีเมลที่เป็น owner/manager ของ GBP; ระยะเวลาไม่ระบุในเอกสาร (timeline: UNVERIFIED) — เช็คความคืบหน้าจาก quota 0 → 300 QPM
3. Enable 7 APIs: Google My Business API, Account Management, Lodging, Place Actions, Notifications, Verifications, Business Information ([basic setup](https://developers.google.com/my-business/content/basic-setup))
4. ตั้ง OAuth consent screen (ชื่อ, โลโก้, homepage, privacy policy, ToS) — ‘Resellers must have the same application name and logo as our partners, or a separate Google Cloud Project’ ([OAuth setup](https://developers.google.com/my-business/content/oauth-setup))
5. ต้องปฏิบัติตาม policies: แจ้งลูกค้าภายใน 48 ชม. เมื่อเครื่องมือเปลี่ยนแปลงบัญชี, ให้ disconnect ได้ภายใน 7 วันทำการ, cache content ≤30 วัน, ให้ demo account ภายใน 7 วันเมื่อ Google ขอ ([policies](https://developers.google.com/my-business/content/policies))

### 2.7 Test / sandbox strategy

- ไม่มี sandbox → ต้องใช้ **location ทดสอบจริง** (verified) ของทีม; โพสต์จะขึ้นบน Search/Maps จริงหลังผ่าน review
- ลดการเผยแพร่ระหว่างทดสอบ: ใช้ `scheduledTime` ไกลในอนาคตแล้ว `DELETE` ทิ้ง (โพสต์สถานะ `SCHEDULED` ‘is not appearing in search results’) — ต้องยืนยันว่า scheduled post ไม่ถูกเผยแพร่ก่อนลบ (ตาม enum doc ไม่ปรากฏ)
- ระวัง OAuth consent ‘Testing’ → refresh token หมดอายุใน 7 วัน (เหมาะกับ dev แต่ต้องเตือนทีม)
- ใช้ mock server สำหรับ unit/integration test; ใช้ OAuth 2.0 Playground ตรวจ scope/การอนุมัติ ([basic setup](https://developers.google.com/my-business/content/basic-setup))

### 2.8 Risks / gotchas

- **Approval blocker**: ถ้าไม่ผ่าน API access ใช้งานไม่ได้เลย (quota 0)
- **Policy ‘own project’**: self-hosted distribution อาจบังคับให้ลูกค้าแต่ละรายยื่นขอ API เอง (ดู 2.1)
- โพสต์ async/moderation: create คืน `LocalPost` ที่อาจ `state: PROCESSING` → ต้อง poll `GET` จน `LIVE` หรือ `REJECTED`; โพสต์ที่มีเบอร์โทรที่ยืนยันไม่ได้อาจถูก reject ([help](https://support.google.com/business/answer/7342169?hl=en))
- ไม่มี idempotency key → หลัง timeout ต้อง reconcile ด้วย `localPosts.list` (ดู Implementation notes)
- โพสต์เก่ากว่า 6 เดือนถูก archive ถ้าไม่มีช่วงวันที่ ([help](https://support.google.com/business/answer/7342169?hl=en))
- ต้องแสดง attribution/ห้ามเลียนแบบหน้าตา GBP UI ([policies](https://developers.google.com/my-business/content/policies))

---

## 3. Bluesky (AT Protocol)

### 3.1 สรุป

- โพสต์ = record ชนิด `app.bsky.feed.post` เขียนลง repo ของผู้ใช้ด้วย `POST {pds}/xrpc/com.atproto.repo.createRecord` (`repo`=DID, `collection`=`app.bsky.feed.post`, `record`) ได้ `uri` (at://…) + `cid` กลับมา ([creating a post](https://docs.bsky.app/docs/tutorials/creating-a-post), [createRecord lexicon](https://github.com/bluesky-social/atproto/blob/main/lexicons/com/atproto/repo/createRecord.json))
- Auth มี 2 ทาง: (ก) **OAuth atproto** — Bluesky docs: ‘Applications with their own end-user login flow should implement OAuth. Single-purpose applications such as bots or command-line tools may use app password authentication instead.’ (ข) `com.atproto.server.createSession` ด้วย handle + **app password** ([OAuth](https://docs.bsky.app/docs/advanced-guides/oauth-client), [Bluesky API](https://bsky.network/docs/bluesky-api))
- **สำหรับ Dream Social (มี end-user login หลายบัญชี) ควรใช้ OAuth**; app password เป็น fallback/โหมด dev เท่านั้น
- ฟรี ไม่มี app review แต่ต้องปฏิบัติตาม Developer Guidelines (ห้าม automated/bulk interactions, spam, ต้องมีช่องทางลบเนื้อหา/รับรายงาน ฯลฯ) ([developer guidelines](https://bsky.network/docs/developer-guidelines))
- Post editing: Bluesky ประกาศ (บัญชีทางการ @bsky.app) ‘Post editing is now available to all users!’ (2026-12-17) โดยแก้ได้ภายใน 5 นาที, 1 ครั้งต่อโพสต์, แก้เฉพาะข้อความ/alt text ไม่ใช่รูป/วิดีโอ ([beta](https://bsky.app/profile/bsky.app/post/3n4pwhcnzok2b), [GA](https://bsky.app/profile/bsky.app/post/3n4uxvt5rns2s)); Lexicon มี `app.bsky.feed.getPostVersions` และ `postView.editedAt` แล้ว แต่ **ยังไม่มีเอกสารวิธีเขียน edit ผ่าน API** → UNVERIFIED

### 3.2 Capability table

| Capability | Status | Notes | Source |
|---|---|---|---|
| OAuth connection | SUPPORTED | atproto OAuth profile: `client_id` = URL ของ client metadata JSON ที่ public, **PKCE + PAR + DPoP (ES256, server nonce) บังคับ**, confidential client ใช้ `private_key_jwt`; scope `atproto` บังคับ + `transition:generic` (สิทธิ์เทียบ app password: เขียน record, upload blob) หรือ granular `repo:app.bsky.feed.post`, `blob:*/*` ตาม Permission spec; ต้อง resolve handle → DID → PDS → authorization server | [https://atproto.com/specs/oauth](https://atproto.com/specs/oauth), [https://atproto.com/specs/permission](https://atproto.com/specs/permission) |
| Token refresh | SUPPORTED | OAuth: refresh token ‘generally single-use’ (ได้ตัวใหม่ทุกครั้ง → ต้องมี lock กัน refresh ซ้อน); App password: `com.atproto.server.refreshSession` ด้วย `refreshJwt` (errors `ExpiredToken`, `InvalidToken`) | [https://atproto.com/specs/oauth](https://atproto.com/specs/oauth), [https://github.com/bluesky-social/atproto/blob/main/lexicons/com/atproto/server/refreshSession.json](https://github.com/bluesky-social/atproto/blob/main/lexicons/com/atproto/server/refreshSession.json) |
| Token expiration | PARTIAL | spec: access token <30 นาทีเสมอ (5 นาทีแนะนำถ้า revoke ไม่ได้); public client session/refresh ≤2 สัปดาห์; confidential client session ไม่จำกัด แต่ refresh token แต่ละตัว ≤180 วัน. ค่าจริงของ bsky.social: UNVERIFIED (spec ให้แต่ละ server กำหนด). App password `accessJwt` ‘expires after a few minutes’ | [https://atproto.com/specs/oauth](https://atproto.com/specs/oauth), [https://bsky.network/docs/bluesky-api](https://bsky.network/docs/bluesky-api) |
| Account validation | SUPPORTED | `com.atproto.server.getSession` (คืน `did`, `handle`, `active`, `status`, `emailConfirmed` ถ้ามีสิทธิ์), OAuth token response คืน DID ใน `sub`; ตรวจว่า DID ตรงกับบัญชีที่เชื่อมไว้ | [https://github.com/bluesky-social/atproto/blob/main/lexicons/com/atproto/server/getSession.json](https://github.com/bluesky-social/atproto/blob/main/lexicons/com/atproto/server/getSession.json), [https://atproto.com/specs/oauth](https://atproto.com/specs/oauth) |
| Text publishing | SUPPORTED | `text` สูงสุด **300 graphemes / 3,000 bytes (UTF-8)**; `langs` ≤3; ลิงก์/mention/hashtag ต้องทำเป็น **facets** (`app.bsky.richtext.facet#link/#mention/#tag`) ด้วย **UTF-8 byte offsets** (`byteStart`/`byteEnd`); URL ไม่ถูก auto-link ถ้าไม่มี facet; link card ต้องสร้าง `app.bsky.embed.external` เอง (fetch og:tags + upload thumb) | [https://github.com/bluesky-social/bsky/blob/main/lexicons/app/bsky/feed/post.json](https://github.com/bluesky-social/bsky/blob/main/lexicons/app/bsky/feed/post.json), [https://docs.bsky.app/docs/advanced-guides/posts](https://docs.bsky.app/docs/advanced-guides/posts) |
| Image publishing | SUPPORTED | upload bytes ด้วย `com.atproto.repo.uploadBlob` (ต้อง reference ภายในไม่กี่นาที มิฉะนั้นถูกลบ) → `app.bsky.embed.images` ≤4 รูป, ≤2,000,000 bytes/รูป (`accept: image/*`), `alt` required, `aspectRatio` แนะนำ; ควร strip EXIF | [https://github.com/bluesky-social/bsky/blob/main/lexicons/app/bsky/embed/images.json](https://github.com/bluesky-social/bsky/blob/main/lexicons/app/bsky/embed/images.json), [https://github.com/bluesky-social/atproto/blob/main/lexicons/com/atproto/repo/uploadBlob.json](https://github.com/bluesky-social/atproto/blob/main/lexicons/com/atproto/repo/uploadBlob.json) |
| Video publishing | SUPPORTED | `app.bsky.embed.video` (mp4, ≤300,000,000 bytes ตาม lexicon, captions VTT ≤20). Flow แนะนำ: `getServiceAuth` (aud=`did:web:{pdsHost}`, lxm=`com.atproto.repo.uploadBlob`, exp ~30 นาที) → `POST https://video.bsky.app/xrpc/app.bsky.video.uploadVideo` → poll `app.bsky.video.getJobStatus` จนได้ `blob` → createRecord. มี multipart `startUpload/uploadPart/finishUpload`. บัญชีต้องยืนยันอีเมล และมี daily limit (`app.bsky.video.getUploadLimits`) | [https://docs.bsky.app/docs/tutorials/video](https://docs.bsky.app/docs/tutorials/video), [https://github.com/bluesky-social/bsky/blob/main/lexicons/app/bsky/video/defs.json](https://github.com/bluesky-social/bsky/blob/main/lexicons/app/bsky/video/defs.json) |
| Carousel / multi-image | SUPPORTED | `embed.images` ≤4 รูป; lexicon ใหม่ `app.bsky.embed.gallery` (items ≤20, ‘Clients should currently enforce a soft limit of 10’) — การแสดงผลบน client อื่นยังไม่แน่นอน แนะนำใช้ `embed.images` | [https://github.com/bluesky-social/bsky/blob/main/lexicons/app/bsky/embed/gallery.json](https://github.com/bluesky-social/bsky/blob/main/lexicons/app/bsky/embed/gallery.json) |
| Reels / short video | PARTIAL | ไม่มี surface ‘reels’ แยก; วิดีโอแนวตั้งโพสต์เป็น `embed.video` ปกติ (สูงสุด 10 นาทีตามประกาศทางการ) | [https://bsky.app/profile/bsky.app/post/3mtwf7gxkwc2r](https://bsky.app/profile/bsky.app/post/3mtwf7gxkwc2r) |
| Stories | NOT_SUPPORTED | ไม่มี record type สำหรับ stories ใน `app.bsky.*` | [https://github.com/bluesky-social/bsky/blob/main/lexicons/app/bsky/feed/post.json](https://github.com/bluesky-social/bsky/blob/main/lexicons/app/bsky/feed/post.json) |
| First comment | SUPPORTED | โพสต์ reply ทันทีด้วย `reply.root` และ `reply.parent` = strong ref (`uri`+`cid`) ของโพสต์แรก (self-thread) | [https://docs.bsky.app/docs/tutorials/creating-a-post](https://docs.bsky.app/docs/tutorials/creating-a-post) |
| Analytics / insights | PARTIAL | `app.bsky.feed.getPosts` (≤25 URIs) คืน `likeCount`, `repostCount`, `replyCount`, `quoteCount`, `bookmarkCount`, `viewCount` (approx, เฉพาะผู้เขียนเมื่อ eligible); ไม่มี impressions/reach แบบ analytics API | [https://github.com/bluesky-social/bsky/blob/main/lexicons/app/bsky/feed/defs.json](https://github.com/bluesky-social/bsky/blob/main/lexicons/app/bsky/feed/defs.json) |
| Post deletion | SUPPORTED | `com.atproto.repo.deleteRecord` (`repo`, `collection`, `rkey`) — idempotent (‘or ensure it doesn't exist’) | [https://github.com/bluesky-social/atproto/blob/main/lexicons/com/atproto/repo/deleteRecord.json](https://github.com/bluesky-social/atproto/blob/main/lexicons/com/atproto/repo/deleteRecord.json) |
| Post editing | UNVERIFIED | ฟีเจอร์ edit เปิดในแอปแล้ว (5 นาที, 1 ครั้ง, ข้อความ/alt เท่านั้น) และมี `getPostVersions`/`editedAt`; กลไกเขียน (น่าจะ `com.atproto.repo.putRecord` ทับ rkey เดิม) **ยังไม่มีเอกสาร** — ต้องตรวจ docs/changelog ก่อน implement | [https://bsky.app/profile/bsky.app/post/3n4uxvt5rns2s](https://bsky.app/profile/bsky.app/post/3n4uxvt5rns2s), [https://github.com/bluesky-social/bsky/blob/main/lexicons/app/bsky/feed/getPostVersions.json](https://github.com/bluesky-social/bsky/blob/main/lexicons/app/bsky/feed/getPostVersions.json) |
| Rate limits | SUPPORTED | Per-account writes: 5,000 points/ชม., 35,000/วัน (CREATE=3, UPDATE=2, DELETE=1 → ≤1,666 creates/ชม.); PDS: 3,000 req/5 นาทีต่อ IP; `createSession` 30/5 นาที & 300/วัน ต่อบัญชี; blob ≤50 MB ต่อไฟล์ที่ PDS | [https://docs.bsky.app/docs/advanced-guides/rate-limits](https://docs.bsky.app/docs/advanced-guides/rate-limits) |
| API pricing | SUPPORTED | ฟรี — ไม่พบ paid tier ในเอกสาร | [https://bsky.network/docs/bluesky-api](https://bsky.network/docs/bluesky-api) |
| App review / audit | SUPPORTED (ไม่ต้องรีวิว) | ไม่มี app registration/review; ต้องปฏิบัติตาม Developer Guidelines และ trademark (‘[App Name] for Bluesky’ ได้, ‘Bluesky-[App Name]’ ไม่ได้) | [https://bsky.network/docs/developer-guidelines](https://bsky.network/docs/developer-guidelines) |
| Media requirements | SUPPORTED | **ต้องอัปโหลด bytes** (ไม่มีการดึงจาก URL); ดู 3.3 | [https://docs.bsky.app/docs/advanced-guides/posts](https://docs.bsky.app/docs/advanced-guides/posts) |
| Native scheduling | NOT_SUPPORTED | ไม่มี scheduled publish; `createdAt` เป็นค่าที่ client ใส่เอง (ไม่ใช่การตั้งเวลา) และ AppView ใช้ `indexedAt` ถ้า `createdAt` อยู่ในอนาคต → Dream Social ต้องคิวเอง | [https://bsky.network/docs/about-bluesky-content/timestamps](https://bsky.network/docs/about-bluesky-content/timestamps) |
| Required account type | SUPPORTED | บัญชี Bluesky/atproto ใดก็ได้ (PDS ใดก็ได้); วิดีโอต้องยืนยันอีเมล | [https://docs.bsky.app/docs/tutorials/video](https://docs.bsky.app/docs/tutorials/video) |
| Sandbox / test mode | NOT_SUPPORTED | federation sandbox เดิม ‘has been shut down’ (มิ.ย. 2024); ทางเลือก: บัญชีทดสอบบน production หรือ self-host PDS | [https://atproto.com/blog/federation-sandbox](https://atproto.com/blog/federation-sandbox), [https://atproto.com/guides/self-hosting](https://atproto.com/guides/self-hosting) |
| Webhooks | PARTIAL | ไม่มี webhook แบบ push ของ Bluesky; ใช้ **Jetstream** (WebSocket, filter `dids` + `collections=app.bsky.feed.post`) แล้ว forward เอง | [https://bsky.network/docs/jetstream-webhooks](https://bsky.network/docs/jetstream-webhooks) |

### 3.3 Media requirements

| ประเภท | ข้อกำหนด | ที่มา |
|---|---|---|
| Image | `image/*`, ≤2,000,000 bytes (เดิม 1 MB), ≤4 รูป/โพสต์, `alt` required, `aspectRatio` {width,height} | [embed.images](https://github.com/bluesky-social/bsky/blob/main/lexicons/app/bsky/embed/images.json) |
| Video | `video/mp4`, ≤300,000,000 bytes ตาม lexicon (ประกาศ 300MB: [post](https://bsky.app/profile/bsky.app/post/3mni6hmaff22u)), ความยาว ≤10 นาที (ประกาศ: [post](https://bsky.app/profile/bsky.app/post/3mtwf7gxkwc2r)), 1 วิดีโอ/โพสต์, captions `text/vtt` ≤20,000 bytes ≤20 ไฟล์ | [embed.video](https://github.com/bluesky-social/bsky/blob/main/lexicons/app/bsky/embed/video.json) |
| Upload limits จริง | ต่อบัญชีต่อวัน: `app.bsky.video.getUploadLimits` → `canUpload`, `remainingDailyVideos`, `remainingDailyBytes`; error `VideoTooLong`, `BadAspectRatio`, `DailyLimitExceeded` | [startUpload](https://github.com/bluesky-social/bsky/blob/main/lexicons/app/bsky/video/startUpload.json) |
| PDS blob cap | 52,428,800 bytes (50 MB) ต่อ blob ที่ Bluesky PDS (แยกจาก lexicon limit) → วิดีโอ >50MB ต้องผ่าน video service | [rate limits](https://docs.bsky.app/docs/advanced-guides/rate-limits) |
| Delivery | Upload bytes เท่านั้น; blob ที่ไม่ถูกอ้างอิงจะถูกลบในไม่กี่นาที → upload แล้ว createRecord ทันที | [uploadBlob](https://github.com/bluesky-social/atproto/blob/main/lexicons/com/atproto/repo/uploadBlob.json) |

### 3.4 Rate limits

ดูตารางใน capability; เพิ่มเติม: limits ‘are likely to evolve over time’ และ PDS ที่ไม่ใช่ของ Bluesky อาจมีค่าต่างกัน; อ่าน rate-limit headers จาก response ([rate limits](https://docs.bsky.app/docs/advanced-guides/rate-limits))

### 3.5 Pricing

ฟรีทั้งหมด (ไม่พบ paid API tier)

### 3.6 App review

ไม่มี; ต้อง host client metadata JSON ที่ `https://<domain>/.../client-metadata.json` (HTTPS, ไม่มี port, ตอบ 200 ตรงๆ ไม่ redirect) — สำหรับ self-hosted แต่ละ deployment ต้องมีโดเมน public ของตัวเอง; dev ใช้ `http://localhost` client_id แบบพิเศษได้ (public client เท่านั้น) ([OAuth spec](https://atproto.com/specs/oauth))

### 3.7 Test / sandbox strategy

1. **Self-host PDS** (repo `bluesky-social/pds`, มี Docker image) เป็นสภาพแวดล้อม integration test — การไม่ให้ relay crawl (เพื่อไม่ให้โพสต์เผยแพร่สู่ network) ต้องตรวจ config: **UNVERIFIED** ([self-hosting](https://atproto.com/guides/self-hosting))
2. บัญชีทดสอบบน bsky.social: โพสต์แล้ว `deleteRecord` ทันที (ยังเป็น public ชั่วครู่ — ยอมรับได้เฉพาะ smoke test)
3. Unit test facets/grapheme counting แบบ offline (ภาษาไทยมีสระ/วรรณยุกต์ combining → grapheme ≠ code point)
4. ห้ามทดสอบแบบ bulk/automated interactions (Developer Guidelines)

### 3.8 Risks / gotchas

- **Facet byte offsets**: นับเป็น UTF-8 bytes ไม่ใช่ UTF-16/rune — Go `len(string)` ให้ byte length ถูกต้อง แต่ต้องระวังเมื่อ frontend (JS UTF-16) ส่ง index มา ([lexicon spec](https://atproto.com/specs/lexicon))
- **ไม่มี idempotency key**; แต่ `createRecord` รับ `rkey` ที่ client กำหนดได้ (`tid` format) → สร้าง TID ล่วงหน้าแล้ว retry ด้วย rkey เดิม; ถ้าซ้ำจะ error (ไม่สร้างซ้ำ) — พฤติกรรม error code เมื่อ rkey ซ้ำ **UNVERIFIED** ต้องทดสอบ; หรือใช้ `putRecord` (create-or-update) กับ rkey เดิม ([record key](https://atproto.com/specs/record-key), [putRecord](https://github.com/bluesky-social/atproto/blob/main/lexicons/com/atproto/repo/putRecord.json))
- OAuth ซับซ้อน (DPoP nonce rotation ≤5 นาที, refresh token single-use) → ใช้ library Go ที่ Bluesky แนะนำ (`github.com/bluesky-social/indigo`) ([Bluesky API](https://bsky.network/docs/bluesky-api))
- ต้องส่ง request ไปยัง **PDS ของผู้ใช้** (จาก DID doc) — Entryway `bsky.social` forward ให้ได้ แต่แนะนำไป PDS ตรง ([entryway](https://bsky.network/docs/entryway))
- วิดีโอ: `getJobStatus` อาจ error `already_exists` แต่คืน `blob` — ให้ตรวจ `blob` เสมอ ([video](https://docs.bsky.app/docs/tutorials/video))
- `createdAt` ที่อยู่อนาคตไม่ทำให้เป็น scheduled post

---

## 4. Mastodon

### 4.1 สรุป

- Federated: ผู้ใช้ต้องระบุ **โดเมน instance** ก่อน login → Dream Social เรียก `POST https://{instance}/api/v1/apps` เพื่อลงทะเบียน app **ต่อ instance** (cache `client_id`/`client_secret` ต่อโดเมน) แล้วทำ OAuth 2 authorization code ([OAuth spec](https://docs.joinmastodon.org/spec/oauth/), [apps](https://docs.joinmastodon.org/methods/apps/))
- โพสต์ด้วย `POST /api/v1/statuses` รองรับ `Idempotency-Key` header (เก็บ 1 ชม.) และ `scheduled_at` (native scheduling, ≥5 นาทีในอนาคต) ([statuses](https://docs.joinmastodon.org/methods/statuses/))
- สื่อ: `POST /api/v2/media` (async; 200 = processed, 202 = ยัง process) → poll `GET /api/v1/media/:id` (206 = ยัง process, 200 = พร้อม) ([media](https://docs.joinmastodon.org/methods/media/))
- ฟรี ไม่มี app review ส่วนกลาง; limit ต่างกันตาม instance → อ่าน `GET /api/v2/instance` (`configuration.statuses.max_characters`, `max_media_attachments`, `media_attachments.*_limit`) ([Instance entity](https://docs.joinmastodon.org/entities/Instance/))

### 4.2 Capability table

| Capability | Status | Notes | Source |
|---|---|---|---|
| OAuth connection | SUPPORTED | `POST /api/v1/apps` (`client_name`, `redirect_uris`, `scopes`, `website`) → `GET /oauth/authorize` (`response_type=code`, `scope`, PKCE `S256` ตั้งแต่ 4.3.0, `state`) → `POST /oauth/token` (`grant_type=authorization_code`). Scopes แนะนำ: `profile write:statuses write:media read:statuses` (`profile` ตั้งแต่ 4.3.0; instance เก่าใช้ `read:accounts`). Discovery: `GET /.well-known/oauth-authorization-server` (4.3.0+). Mastodon ‘only supports confidential clients’ | [https://docs.joinmastodon.org/spec/oauth/](https://docs.joinmastodon.org/spec/oauth/), [https://docs.joinmastodon.org/methods/oauth/](https://docs.joinmastodon.org/methods/oauth/), [https://docs.joinmastodon.org/api/oauth-scopes/](https://docs.joinmastodon.org/api/oauth-scopes/) |
| Token refresh | NOT_SUPPORTED | Token entity มีแค่ `access_token`, `token_type`, `scope`, `created_at` (ไม่มี `refresh_token`/`expires_in`); `grant_types_supported` ตัวอย่างมีเพียง `authorization_code`, `client_credentials` → ไม่มี refresh flow; token ใช้ได้จนถูก revoke | [https://docs.joinmastodon.org/entities/Token/](https://docs.joinmastodon.org/entities/Token/), [https://docs.joinmastodon.org/methods/oauth/](https://docs.joinmastodon.org/methods/oauth/) |
| Token expiration | PARTIAL | เอกสารไม่ระบุวันหมดอายุของ user access token (Token entity ไม่มี expires_in) → ถือว่าไม่หมดอายุจนกว่าจะ revoke (`POST /oauth/revoke`) แต่ต้องรับมือ 401 และให้ reconnect; `client_secret_expires_at: 0` สำหรับ app. พฤติกรรมหมดอายุจริงของแต่ละ instance: UNVERIFIED | [https://docs.joinmastodon.org/entities/Token/](https://docs.joinmastodon.org/entities/Token/), [https://docs.joinmastodon.org/methods/apps/](https://docs.joinmastodon.org/methods/apps/) |
| Account validation | SUPPORTED | `GET /api/v1/accounts/verify_credentials` (scope `profile` หรือ `read:accounts`) คืน CredentialAccount (id, acct, url); `GET /oauth/userinfo` (4.4.0+, scope `profile`); เก็บคู่ (instance domain, account id) | [https://docs.joinmastodon.org/methods/accounts/](https://docs.joinmastodon.org/methods/accounts/), [https://docs.joinmastodon.org/methods/oauth/](https://docs.joinmastodon.org/methods/oauth/) |
| Text publishing | SUPPORTED | `POST /api/v1/statuses` `status`, `visibility` (public/unlisted/private/direct), `spoiler_text`, `sensitive`, `language`, `in_reply_to_id`, `quoted_status_id` (4.5.0); ความยาวสูงสุดตาม instance (`max_characters`, ตัวอย่าง 500; URL นับ `characters_reserved_per_url` = 23) | [https://docs.joinmastodon.org/methods/statuses/](https://docs.joinmastodon.org/methods/statuses/), [https://docs.joinmastodon.org/entities/Instance/](https://docs.joinmastodon.org/entities/Instance/) |
| Image publishing | SUPPORTED | upload `POST /api/v2/media` (multipart `file`, `description` = alt, `focus`) แล้วใส่ `media_ids[]`; รูปเล็ก process แบบ sync (200) ตั้งแต่ 4.0.0 | [https://docs.joinmastodon.org/methods/media/](https://docs.joinmastodon.org/methods/media/) |
| Video publishing | SUPPORTED | `POST /api/v2/media` คืน 202 (async) → poll `GET /api/v1/media/:id` จนได้ 200 และ `url` ไม่เป็น null; 1 วิดีโอ/โพสต์ (ตามคู่มือผู้ใช้) | [https://docs.joinmastodon.org/methods/media/](https://docs.joinmastodon.org/methods/media/), [https://docs.joinmastodon.org/user/posting/](https://docs.joinmastodon.org/user/posting/) |
| Carousel / multi-image | SUPPORTED | หลาย `media_ids[]` สูงสุด `max_media_attachments` ของ instance (ตัวอย่าง/ค่า default 4) | [https://docs.joinmastodon.org/entities/Instance/](https://docs.joinmastodon.org/entities/Instance/), [https://docs.joinmastodon.org/user/posting/](https://docs.joinmastodon.org/user/posting/) |
| Reels / short video | NOT_SUPPORTED | ไม่มี surface reels; วิดีโอแนวตั้งโพสต์เป็น attachment ปกติ | [https://docs.joinmastodon.org/methods/statuses/](https://docs.joinmastodon.org/methods/statuses/) |
| Stories | NOT_SUPPORTED | ไม่มี stories ใน Mastodon API | [https://docs.joinmastodon.org/methods/statuses/](https://docs.joinmastodon.org/methods/statuses/) |
| First comment | SUPPORTED | โพสต์ status ที่สองด้วย `in_reply_to_id` = id ของโพสต์แรก (self-reply/thread) | [https://docs.joinmastodon.org/methods/statuses/](https://docs.joinmastodon.org/methods/statuses/) |
| Analytics / insights | PARTIAL | Status entity มี `replies_count`, `reblogs_count`, `favourites_count`, `quotes_count`; ไม่มี impressions/reach API | [https://docs.joinmastodon.org/entities/Status/](https://docs.joinmastodon.org/entities/Status/) |
| Post deletion | SUPPORTED | `DELETE /api/v1/statuses/:id` (option `delete_media`, 4.4.0+) — rate limit 30 ครั้ง/30 นาที | [https://docs.joinmastodon.org/methods/statuses/](https://docs.joinmastodon.org/methods/statuses/), [https://docs.joinmastodon.org/api/rate-limits/](https://docs.joinmastodon.org/api/rate-limits/) |
| Post editing | SUPPORTED | `PUT /api/v1/statuses/:id` (3.5.0+) แก้ `status`, `spoiler_text`, `sensitive`, `language`, `media_ids[]`, `media_attributes[][]`, poll; ประวัติ `GET /api/v1/statuses/:id/history` | [https://docs.joinmastodon.org/methods/statuses/](https://docs.joinmastodon.org/methods/statuses/) |
| Rate limits | SUPPORTED | default: 300 req/5 นาที ต่อบัญชี และต่อ IP; `POST /api/v1/media` 30/30 นาที; delete/unreblog 30/30 นาที; headers `X-RateLimit-Limit/Remaining/Reset` (instance ปรับได้) | [https://docs.joinmastodon.org/api/rate-limits/](https://docs.joinmastodon.org/api/rate-limits/) |
| API pricing | SUPPORTED | ฟรี (open-source; ค่าใช้จ่ายขึ้นกับ instance เอง) | [https://docs.joinmastodon.org/spec/oauth/](https://docs.joinmastodon.org/spec/oauth/) |
| App review / audit | SUPPORTED (ไม่ต้องรีวิว) | ลงทะเบียน app ผ่าน API ได้ทันที; แต่ละ instance มี rules/ToS ของตัวเอง (บาง instance อาจปิด API/ต้องอนุมัติบัญชี) | [https://docs.joinmastodon.org/methods/apps/](https://docs.joinmastodon.org/methods/apps/) |
| Media requirements | SUPPORTED | **Upload bytes** (multipart) — ไม่ดึงจาก URL; limit อ่านจาก instance; ดู 4.3 | [https://docs.joinmastodon.org/methods/media/](https://docs.joinmastodon.org/methods/media/) |
| Native scheduling | SUPPORTED | `scheduled_at` (ต้อง ≥5 นาทีในอนาคต) → คืน `ScheduledStatus`; จัดการผ่าน `GET/PUT/DELETE /api/v1/scheduled_statuses/:id`; source code: ≤300 scheduled ต่อบัญชี และ ≤25 ต่อวัน | [https://docs.joinmastodon.org/methods/statuses/](https://docs.joinmastodon.org/methods/statuses/), [https://docs.joinmastodon.org/methods/scheduled_statuses/](https://docs.joinmastodon.org/methods/scheduled_statuses/), [https://github.com/mastodon/mastodon/blob/main/app/models/scheduled_status.rb](https://github.com/mastodon/mastodon/blob/main/app/models/scheduled_status.rb) |
| Required account type | SUPPORTED | บัญชีผู้ใช้ปกติบน instance ใดก็ได้ | [https://docs.joinmastodon.org/spec/oauth/](https://docs.joinmastodon.org/spec/oauth/) |
| Sandbox / test mode | PARTIAL | ไม่มี sandbox ทางการ; ทดสอบด้วย `visibility=direct` (เห็นเฉพาะผู้ถูก mention) หรือ `private`, หรือรัน instance ของตัวเอง | [https://docs.joinmastodon.org/entities/Status/](https://docs.joinmastodon.org/entities/Status/) |
| Webhooks | PARTIAL | Admin webhooks (`status.created`, `status.updated` ฯลฯ, ลายเซ็น `X-Hub-Signature`) ใช้ได้เฉพาะ admin ของ instance; สำหรับผู้ใช้ทั่วไปใช้ Streaming API `GET /api/v1/streaming/user` (events `update`, `delete`, `status.update`) | [https://docs.joinmastodon.org/admin/webhooks/](https://docs.joinmastodon.org/admin/webhooks/), [https://docs.joinmastodon.org/methods/streaming/](https://docs.joinmastodon.org/methods/streaming/) |

### 4.3 Media requirements

| แหล่ง | ข้อกำหนด |
|---|---|
| Instance config (ตัวอย่างใน docs) | `image_size_limit` 16,777,216 bytes (16 MB), `image_matrix_limit` 33,177,600 px, `video_size_limit` 103,809,024 bytes (~99 MB), `video_frame_rate_limit` 120, `video_matrix_limit` 8,294,400 px, `supported_mime_types` list — **ต้องอ่านค่าจริงจาก `GET /api/v2/instance` ทุก instance** ([Instance](https://docs.joinmastodon.org/entities/Instance/)) |
| คู่มือผู้ใช้ | รูป PNG/JPG/HEIF/WEBP/AVIF ≤16MB (ย่อเหลือ ~8.3MP), ≤4 รูป; วิดีโอ MP4/M4V/MOV/WebM ≤99MB transcode เป็น H.264 ≤1300kbps ≤120fps, 1 วิดีโอ/โพสต์; ความยาววิดีโอสูงสุด: ไม่ระบุ (UNVERIFIED) ([posting](https://docs.joinmastodon.org/user/posting/)) |
| Delivery | upload multipart เท่านั้น; ไม่ต้องมี public URL |

### 4.4 Rate limits

ดูตาราง; ค่าเป็น default ‘hardcoded’ ของ Mastodon ([rate limits](https://docs.joinmastodon.org/api/rate-limits/)) แต่ server fork/ตั้งค่าอื่นอาจต่าง → ใช้ headers `X-RateLimit-*` ควบคุม

### 4.5 Pricing

ฟรี

### 4.6 App review

ไม่มี; ข้อควรระวัง: ต้องลงทะเบียน app ใหม่เมื่อเพิ่ม scope (scope ที่ขอต้องเป็น subset ของที่ลงทะเบียน) และ `redirect_uri` ต้องตรงกับที่ลงทะเบียน ([OAuth spec](https://docs.joinmastodon.org/spec/oauth/))

### 4.7 Test / sandbox strategy

1. รัน Mastodon instance ส่วนตัว (docker) ใน CI/staging — ควบคุม limit และ federation ได้เต็มที่
2. บน instance สาธารณะ ใช้บัญชีทดสอบ + `visibility=direct` (ไม่ mention ใคร) ให้เห็นเฉพาะตัวเอง; ทดสอบ scheduled ด้วย `scheduled_at` แล้ว `DELETE /api/v1/scheduled_statuses/:id` ก่อนถึงเวลา
3. ทดสอบ idempotency: ส่ง `Idempotency-Key` เดิมซ้ำ ต้องได้ status เดิม

### 4.8 Risks / gotchas

- **Idempotency-Key** เก็บ 1 ชม. (docs) — source code: `redis.setex(idempotency_key, 3_600, status.id)` key แยกต่อบัญชี และใช้กับ scheduled status ด้วย ([PostStatusService](https://github.com/mastodon/mastodon/blob/main/app/services/post_status_service.rb))
- media ที่ยัง process อยู่อาจทำให้ `POST /api/v1/statuses` ล้มเหลว (validate_media) → poll ให้ได้ 200 ก่อน
- delete rate limit ต่ำ (30/30 นาที) — งาน bulk delete ต้อง throttle
- instance เก่า (<4.3) ไม่มี PKCE/`profile` scope/discovery → ต้อง fallback; instance บางแห่งอาจ block/defederate
- โดเมน instance เป็นส่วนหนึ่งของ identity ของบัญชี → primary key ต้องเป็น `(domain, account_id)`

---

## 5. Implementation notes for the Go provider adapter

หลักการร่วม (ใช้กับทั้ง 4 platform):

- เก็บ `publish_attempt` ใน DB **ก่อน** เรียก API: `attempt_id`, `idempotency_key` ที่สร้างฝั่งเรา, `started_at`, payload hash, และ remote identifiers ที่รู้ล่วงหน้า (เช่น Bluesky `rkey`) — เพื่อ reconcile หลัง timeout/crash
- แยก media pipeline เป็น 2 แบบ: **URL-pull** (LINE, GBP → ต้องมี public HTTPS URL ที่คงอยู่) และ **byte-upload** (Bluesky, Mastodon)
- Error taxonomy: `retryable` (timeout, 5xx, 429 rate-limit) / `terminal` (4xx validation) / `quota` (LINE monthly limit) / `auth` (401 → mark account `needs_reconnect`)
- ทุก retry ต้องใช้ idempotency key เดิม (ถ้า platform รองรับ) และ exponential backoff + jitter

### 5.1 LINE Official Account

**Connect / validate**
1. รับ `channel_id` + `channel_secret` (หรือ assertion private key + kid) จากผู้ใช้ → เข้ารหัสเก็บ
2. `POST https://api.line.me/oauth2/v3/token` (`grant_type=client_credentials`, `client_id`, `client_secret`) → stateless token 15 นาที (cache ไว้ใช้ซ้ำจนใกล้หมด; ออกใหม่ได้ไม่จำกัด)
3. `GET https://api.line.me/v2/bot/info` → เก็บ `userId`, `basicId`, `displayName`, `pictureUrl`
4. `GET https://api.line.me/v2/bot/message/quota` + `/quota/consumption` → แสดงโควตาคงเหลือ

**Publish (broadcast)**
1. Build messages (≤5 objects; image/video ต้องเป็น HTTPS URL ที่ LINE ดึงได้)
2. (optional, แนะนำ) `POST /v2/bot/message/validate/broadcast` ด้วย `{messages}`
3. ตรวจโควตา: ถ้า `quota.value - consumption.totalUsage < friends` ให้เตือน (ข้อความจะไม่ถูกส่งถ้าเกิน)
4. `POST /v2/bot/message/broadcast` headers `Authorization: Bearer`, `X-Line-Retry-Key: <attempt UUID>`; body `{messages, notificationDisabled}`
5. เก็บ `X-Line-Request-Id` เป็น remote id (ใช้กับ `GET /v2/bot/insight/message/event?requestId=`)

**Publish (narrowcast)**: `POST /v2/bot/message/narrowcast` + `X-Line-Retry-Key` → `202` → poll `GET /v2/bot/message/progress/narrowcast?requestId={X-Line-Request-Id}` จน `phase` ∈ {`succeeded`,`failed`} (backoff เริ่ม ~5 วิ; ดูได้ 14 วัน); ใส่ `limit.upToRemainingQuota=true`

**Reconcile หลัง timeout**: retry request เดิมเป๊ะด้วย `X-Line-Retry-Key` เดิม **ภายใน 24 ชม.** →
- `200` = ครั้งนี้ถูกรับ (ครั้งก่อนไม่ถึง) → เก็บ request id ใหม่
- `409` = ครั้งก่อนสำเร็จแล้ว → ใช้ header `x-line-accepted-request-id` เป็น remote id
- `429` monthly limit = ไม่ได้ส่ง; `4xx` อื่น = terminal
- **ห้าม retry หลัง 24 ชม.** (จะส่งซ้ำ) → mark `unknown` ให้คนตัดสิน; ไม่มี API list ข้อความที่ส่งแล้วสำหรับตรวจย้อน (มีแค่ยอดรวม `GET /v2/bot/message/delivery/broadcast?date=` ซึ่งไม่รวมที่ส่งจาก OA Manager และพร้อมใช้วันถัดไป)

### 5.2 Google Business Profile

**Connect / validate**
1. OAuth web server flow: `https://accounts.google.com/o/oauth2/v2/auth?scope=https://www.googleapis.com/auth/business.manage&access_type=offline&...` → `POST https://oauth2.googleapis.com/token`
2. `GET https://mybusinessaccountmanagement.googleapis.com/v1/accounts`
3. `GET https://mybusinessbusinessinformation.googleapis.com/v1/{account}/locations?readMask=name,title,storefrontAddress,metadata` → ผู้ใช้เลือก location; เก็บ `accounts/{a}/locations/{l}`

**Publish**
1. เตรียม `sourceUrl` ของรูปเป็น public HTTPS (≥250px, ≥10KB; แนะนำ JPG/PNG ≤5MB)
2. `POST https://mybusiness.googleapis.com/v4/accounts/{a}/locations/{l}/localPosts` body `{languageCode, summary, topicType:"STANDARD", callToAction?, media:[{mediaFormat:"PHOTO", sourceUrl}], scheduledTime?}`
3. เก็บ `name` (`accounts/{a}/locations/{l}/localPosts/{id}`) และ `searchUrl`

**Status polling**: `GET https://mybusiness.googleapis.com/v4/{name}` ทุก 30–60 วิ (แล้วยืดออก) จน `state` ∈ {`LIVE`, `REJECTED`} (หรือ `SCHEDULED` ถ้าตั้งเวลา); ไม่มี notification type สำหรับสถานะโพสต์ใน Pub/Sub

**Reconcile หลัง timeout** (ไม่มี idempotency key):
1. `GET .../localPosts?pageSize=100` (แบ่งหน้าด้วย `pageToken`)
2. หาโพสต์ที่ `createTime >= attempt.started_at - skew` และ `summary` ตรงกับ payload (normalize whitespace) และ `topicType`/`media[].sourceUrl` ตรงกัน
3. เจอ → ผูก `name` แล้ว poll ต่อ; ไม่เจอ → ปลอดภัยที่จะ retry (แต่ให้รอ ~1–2 นาทีแล้ว list ซ้ำก่อน เพราะ eventual consistency: UNVERIFIED)

### 5.3 Bluesky

**Connect / validate (OAuth)**
1. รับ handle → resolve เป็น DID → อ่าน DID doc หา PDS (`#atproto_pds`) → `GET {pds}/.well-known/oauth-protected-resource` → authorization server metadata
2. PAR (`pushed_authorization_request_endpoint`) พร้อม PKCE + DPoP, `scope="atproto transition:generic"` (หรือ granular `repo:app.bsky.feed.post blob:*/*` ตาม Permission spec) → redirect → token endpoint (DPoP) → เก็บ access/refresh token + DPoP key ต่อ session; `sub` = DID
3. `GET {pds}/xrpc/com.atproto.server.getSession` ตรวจ `did`, `handle`, `active`

**Publish (text/images)**
1. แต่ละรูป: strip EXIF, ตรวจ ≤2,000,000 bytes → `POST {pds}/xrpc/com.atproto.repo.uploadBlob` (`Content-Type` = mime) → เก็บ `blob`
2. สร้าง facets (link/mention/tag) ด้วย UTF-8 byte offsets; resolve mention handle → DID; สร้าง `embed.external` ถ้าต้องการ link card
3. สร้าง `rkey` = TID ใหม่ **ก่อน** request แล้วบันทึกลง attempt
4. `POST {pds}/xrpc/com.atproto.repo.createRecord` `{repo: did, collection: "app.bsky.feed.post", rkey, record:{$type, text, createdAt, langs, facets, embed}}` → `uri`, `cid`
5. First comment: createRecord อีกครั้งด้วย `reply:{root:{uri,cid}, parent:{uri,cid}}`

**Publish (video)**
1. `GET {pds}/xrpc/app.bsky.video.getUploadLimits` (ผ่าน service proxy) → `canUpload`
2. `GET {pds}/xrpc/com.atproto.server.getServiceAuth?aud=did:web:{pdsHost}&lxm=com.atproto.repo.uploadBlob&exp=now+1800`
3. `POST https://video.bsky.app/xrpc/app.bsky.video.uploadVideo?did={did}&name={file}` (Bearer = service token, `Content-Type: video/mp4`) → `jobStatus.jobId`
4. Poll `GET https://video.bsky.app/xrpc/app.bsky.video.getJobStatus?jobId=` ทุก ~1 วิ จนมี `blob` (`JOB_STATE_COMPLETED`) หรือ `JOB_STATE_FAILED` (`failureCode`); ถ้า error `already_exists` ให้ใช้ `blob` ที่คืนมา
5. createRecord ด้วย `embed:{$type:"app.bsky.embed.video", video: blob, aspectRatio, alt}`

**Reconcile หลัง timeout**: `GET {pds}/xrpc/com.atproto.repo.getRecord?repo={did}&collection=app.bsky.feed.post&rkey={rkey}` →
- พบ (ได้ `uri`/`cid`) = โพสต์สำเร็จแล้ว
- `RecordNotFound` = ยังไม่ถูกสร้าง → retry createRecord ด้วย **rkey เดิม** (ถ้า blob หมดอายุแล้วต้อง upload ใหม่)
- ทางสำรอง: `com.atproto.repo.listRecords` ล่าสุด แล้ว match `createdAt` + text

### 5.4 Mastodon

**Connect / validate**
1. ผู้ใช้กรอกโดเมน → (4.3+) `GET https://{domain}/.well-known/oauth-authorization-server` เพื่ออ่าน `scopes_supported`
2. ถ้ายังไม่มี app สำหรับโดเมนนี้: `POST https://{domain}/api/v1/apps` `{client_name:"Dream Social", redirect_uris:[...], scopes:"profile read:statuses write:statuses write:media", website}` → เก็บ `client_id`/`client_secret` ต่อโดเมน
3. `GET /oauth/authorize?response_type=code&client_id&redirect_uri&scope&state&code_challenge&code_challenge_method=S256` → `POST /oauth/token` (`grant_type=authorization_code`, `code`, `code_verifier`)
4. `GET /api/v1/accounts/verify_credentials` → เก็บ `(domain, account.id, acct)`; `GET /api/v2/instance` → cache limits

**Publish**
1. สื่อแต่ละไฟล์: `POST /api/v2/media` (multipart `file`, `description`) → `200` พร้อมใช้ / `202` → poll `GET /api/v1/media/:id` จน `200` (`206` = ยัง process) ด้วย backoff 1→2→4 วิ (สูงสุด ~5 นาที)
2. `POST /api/v1/statuses` headers `Authorization: Bearer`, `Idempotency-Key: <attempt UUID>`; body `{status, media_ids[], visibility, language, spoiler_text, sensitive, scheduled_at?}`
3. ไม่มี `scheduled_at` → ได้ `Status` (`id`, `url`); มี → ได้ `ScheduledStatus` (`id`, `scheduled_at`) — เมื่อถึงเวลา id ของ status จริงจะต่างออกไป ต้อง reconcile ภายหลัง
4. First comment: `POST /api/v1/statuses` `{status, in_reply_to_id: <id แรก>}` + Idempotency-Key ใหม่

**Reconcile หลัง timeout**
- ภายใน 1 ชม.: ส่ง request เดิมด้วย `Idempotency-Key` เดิม → server คืน status/scheduled status เดิม (ไม่สร้างซ้ำ)
- เกิน 1 ชม.: `GET /api/v1/accounts/{id}/statuses?limit=40&exclude_reblogs=true` แล้ว match `created_at >= started_at`, `application.name == "Dream Social"`, และ text; สำหรับ scheduled: `GET /api/v1/scheduled_statuses` แล้ว match `params.idempotency == key`
- หลัง scheduled status ถูกเผยแพร่: หา status จริงจาก timeline ของบัญชี (match ตามข้างต้น) หรือฟัง `GET /api/v1/streaming/user` event `update`

### 5.5 สรุป capability matrix (ใช้ทำ feature flags ใน adapter)

| Capability | LINE OA | GBP | Bluesky | Mastodon |
|---|---|---|---|---|
| Auth model | channel credentials (client_credentials) | Google OAuth2 + refresh | atproto OAuth (DPoP/PAR/PKCE) / app password | per-instance OAuth2, no refresh |
| Media delivery | public URL (pull) | public URL (pull) | upload bytes | upload bytes |
| Async processing | narrowcast progress | post `state` PROCESSING→LIVE | video job | media 202/206 |
| Idempotency | `X-Line-Retry-Key` (24h) | ไม่มี → list & match | client `rkey` + `getRecord` | `Idempotency-Key` (1h) |
| Native schedule | ไม่มี | `scheduledTime` | ไม่มี | `scheduled_at` (≥5 นาที) |
| Delete / Edit | ไม่ได้ / ไม่ได้ | ได้ / ได้ | ได้ / UNVERIFIED | ได้ / ได้ |
| First comment | ไม่มี | ไม่มี | reply | reply |
| Sandbox | ไม่มี (validate endpoints) | ไม่มี | ไม่มี (self-host PDS) | `direct` visibility / self-host |

### 5.6 Open items (ต้องตรวจก่อน implement)

1. GBP: ความยาว `summary` สูงสุด, จำนวนรูปใน `media[]`, การรับ VIDEO ใน localPosts, billing requirement, `business.manage` sensitive scope/OAuth verification timeline, การตีความ policy ‘own Business Profile project’ สำหรับ self-hosted
2. LINE: ระยะเวลาที่ media URL ต้องคงอยู่, ความยาววิดีโอสูงสุด, เงื่อนไข/ระยะเวลาสมัคร Module channel
3. Bluesky: กลไก write สำหรับ post edit (ประกาศ 2026-12-17), error เมื่อ `rkey` ซ้ำ, อายุ token จริงของ bsky.social, การตั้ง self-hosted PDS แบบไม่ federate
4. Mastodon: อายุ token จริงต่อ instance, ความยาววิดีโอสูงสุด

## Sources (fetched 2026-12-21)

- LINE: [Messaging API reference](https://developers.line.biz/en/reference/messaging-api/), [Send messages](https://developers.line.biz/en/docs/messaging-api/sending-messages/), [Pricing](https://developers.line.biz/en/docs/messaging-api/pricing/), [TH plans](https://lineforbusiness.com/th/service/line-oa-features/broadcast-message), [Channel access token](https://developers.line.biz/en/docs/basics/channel-access-token/), [Retry](https://developers.line.biz/en/docs/messaging-api/retrying-api-request/), [Guidelines](https://developers.line.biz/en/docs/messaging-api/development-guidelines/), [Getting started](https://developers.line.biz/en/docs/messaging-api/getting-started/), [Module channel](https://developers.line.biz/en/docs/partner-docs/module-technical-attach-channel/), [VOOM TH help](https://help2.line.me/official_account_th/web/categoryId/20008540/3/pc?lang=en), [VOOM global help](https://help.line.me/official_account/web/categoryId/20009226/pc)
- Google: [Prereqs](https://developers.google.com/my-business/content/prereqs), [Basic setup](https://developers.google.com/my-business/content/basic-setup), [Posts](https://developers.google.com/my-business/content/posts-data), [localPosts](https://developers.google.com/my-business/reference/rest/v4/accounts.locations.localPosts), [Quota](https://developers.google.com/my-business/content/limits), [Upload media](https://developers.google.com/my-business/content/upload-photos), [Policies](https://developers.google.com/my-business/content/policies), [Deprecation](https://developers.google.com/my-business/content/sunset-dates), [Latest updates](https://developers.google.com/my-business/content/latest-updates), [Notifications](https://developers.google.com/my-business/reference/notifications/rest/v1/NotificationSetting), [Performance API](https://developers.google.com/my-business/reference/performance/rest), [Implement OAuth](https://developers.google.com/my-business/content/implement-oauth), [Google OAuth2](https://developers.google.com/identity/protocols/oauth2), [Help: posts](https://support.google.com/business/answer/7342169?hl=en), [Help: photos/videos](https://support.google.com/business/answer/6103862?hl=en)
- Bluesky/atproto: [Creating a post](https://docs.bsky.app/docs/tutorials/creating-a-post), [Posts in-depth](https://docs.bsky.app/docs/advanced-guides/posts), [Rate limits](https://docs.bsky.app/docs/advanced-guides/rate-limits), [Video](https://docs.bsky.app/docs/tutorials/video), [OAuth (Bluesky)](https://docs.bsky.app/docs/advanced-guides/oauth-client), [atproto OAuth spec](https://atproto.com/specs/oauth), [Permission spec](https://atproto.com/specs/permission), [Lexicon spec](https://atproto.com/specs/lexicon), [app.bsky lexicons](https://github.com/bluesky-social/bsky/tree/main/lexicons/app/bsky), [com.atproto lexicons](https://github.com/bluesky-social/atproto/tree/main/lexicons/com/atproto), [Developer guidelines](https://bsky.network/docs/developer-guidelines), [Jetstream webhooks](https://bsky.network/docs/jetstream-webhooks), ประกาศทางการ @bsky.app: [edit beta](https://bsky.app/profile/bsky.app/post/3n4pwhcnzok2b), [edit GA](https://bsky.app/profile/bsky.app/post/3n4uxvt5rns2s), [300MB](https://bsky.app/profile/bsky.app/post/3mni6hmaff22u), [10-min video](https://bsky.app/profile/bsky.app/post/3mtwf7gxkwc2r)
- Mastodon: [statuses](https://docs.joinmastodon.org/methods/statuses/), [media](https://docs.joinmastodon.org/methods/media/), [scheduled_statuses](https://docs.joinmastodon.org/methods/scheduled_statuses/), [apps](https://docs.joinmastodon.org/methods/apps/), [oauth methods](https://docs.joinmastodon.org/methods/oauth/), [OAuth spec](https://docs.joinmastodon.org/spec/oauth/), [scopes](https://docs.joinmastodon.org/api/oauth-scopes/), [rate limits](https://docs.joinmastodon.org/api/rate-limits/), [Instance](https://docs.joinmastodon.org/entities/Instance/), [Token](https://docs.joinmastodon.org/entities/Token/), [posting guide](https://docs.joinmastodon.org/user/posting/), [admin webhooks](https://docs.joinmastodon.org/admin/webhooks/), [streaming](https://docs.joinmastodon.org/methods/streaming/), source: [scheduled_status.rb](https://github.com/mastodon/mastodon/blob/main/app/models/scheduled_status.rb), [post_status_service.rb](https://github.com/mastodon/mastodon/blob/main/app/services/post_status_service.rb)
