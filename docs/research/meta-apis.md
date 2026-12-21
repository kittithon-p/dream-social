# Meta APIs สำหรับ Dream Social: Facebook Pages, Instagram, Threads

> **Verified on 2026-12-21** (Asia/Bangkok) — ทุกข้อเท็จจริงในไฟล์นี้อ่านจากเอกสารทางการของ Meta (`developers.facebook.com`) ในวันนี้ ผ่าน Markdown export ของแต่ละหน้า (`/documentation/...md`) ข้อใดที่ยืนยันจากหน้าทางการไม่ได้จะเขียนว่า **UNVERIFIED** พร้อมบอกว่าต้องตรวจอะไร แหล่งที่ไม่ใช่ทางการจะติดป้าย *(secondary, non-official)* ไว้ทุกครั้ง

## API versions ที่พบในเอกสาร

| API | Version / host | หมายเหตุ | Source |
| --- | --- | --- | --- |
| Graph API (Pages, Instagram, Login) | **v27.0** (ออก 2026-11-04, ล่าสุด), v26.0 (2026-07-29), v25.0 (ใช้ได้ถึง 2028-07-29) | ตาราง Available Graph API Versions | https://developers.facebook.com/documentation/development/graph-api/changelog |
| Pages API | `graph.facebook.com/v27.0` | ตัวอย่างใน Posts guide ใช้ v27.0 | https://developers.facebook.com/documentation/pages-api/posts |
| Video/Reels upload | `rupload.facebook.com/video-upload/v27.0/{video-id}` | host `graph-video.facebook.com` ถูก deprecate แล้ว (แต่หน้า publishing guide ยังมีตัวอย่างเก่าอยู่) | https://developers.facebook.com/documentation/video-api/overview |
| Instagram Platform | `graph.facebook.com/v27.0` (Unified / Facebook Login), `graph.instagram.com/v27.0` (Instagram Login), `rupload.facebook.com/ig-api-upload/v27.0` | ใช้เลข version เดียวกับ Graph API | https://developers.facebook.com/documentation/instagram-platform/overview |
| Threads API | **v1.0** บน `graph.threads.com` (หรือ `graph.threads.net`) | OAuth window ที่ `threads.com/oauth/authorize` | https://developers.facebook.com/documentation/threads/overview |

**Status legend:** `SUPPORTED` = มี endpoint ทางการรองรับครบ · `PARTIAL` = รองรับแบบมีเงื่อนไขหรือเอกสารขัดกันเอง · `NOT_SUPPORTED` = เอกสารทางการบอกว่าไม่รองรับ หรือ reference ไม่มี operation นั้น · `UNVERIFIED` = ยืนยันจากหน้าทางการไม่ได้

---

## 0. สรุปประเด็นสำคัญ

1. **ไม่มีค่าธรรมเนียม API ที่ประกาศไว้** สำหรับ Pages, Instagram และ Threads ไม่พบหน้าราคาหรือ tier แบบเสียเงิน แต่ Meta Platform Terms ข้อ 11.f เขียนไว้ว่า *We do not guarantee that Platform will always be free.* ต้นทุนจริงคือ App Review, Business Verification และ rate limit
2. **ใช้กับบัญชีที่เราไม่ได้เป็นเจ้าของ ต้องมี Advanced Access** ซึ่งต้องผ่าน App Review **และ** Business Verification และแอปต้องอยู่ใน Live mode ถ้าผู้ใช้ทุกคนมี role บนแอป (Admin/Developer/Tester) ใช้ Standard Access ได้เลยโดยไม่ต้องผ่าน App Review ข้อนี้กำหนดสถาปัตยกรรมของระบบ self-hosted โดยตรง (ดู §1.4)
3. **App Review:** Meta บอกว่าควรได้ผล *within a week* หลังส่ง มีโควตาส่งพร้อมกันได้ไม่เกิน 3 คำขอ และไม่เกิน 15 ต่อ 30 วันต่อ developer (30 ต่อ business portfolio) ส่วนระยะเวลา Business Verification **UNVERIFIED** เพราะหน้า Help Center ทางการ render ด้วย JS และดึงเนื้อหาไม่ได้
4. **Instagram มี 3 setup:** ตอนนี้ Meta แนะนำ **Instagram API with Unified Login** สำหรับงานใหม่ (ฟีเจอร์ใหม่ออกเฉพาะ setup นี้) ไม่ต้องมี Facebook Page แต่ลูกค้าต้องมี business portfolio และได้ *Business Integration System User Access Token* ซึ่ง expiration กำหนดได้ตอนสร้าง configuration
5. **IG publishing limit ในเอกสารขัดกันเอง:** guide เขียน 100 posts/24h แต่ reference ของ `media_publish` และค่าตัวอย่าง `quota_total` เขียน 50 ให้อ่าน `GET /{ig-id}/content_publishing_limit?fields=config,quota_usage` ตอน runtime แทนการ hard-code และยังมีเพดาน 400 containers/24h อีกชั้น
6. **Threads:** 250 posts, 1,000 replies, 100 deletes และ 500 location searches ต่อ 24h · ไม่มี edit, ไม่มี native scheduling, ไม่มี stories · `threads_publish` เรียกซ้ำด้วย `creation_id` เดิมได้อย่างปลอดภัย เพราะเอกสารระบุว่าจะคืน ID ของโพสต์เดิมแทนการโพสต์ซ้ำ
7. **Facebook Pages ทำ native scheduling ได้** (`published=false` + `scheduled_publish_time`) แต่ช่วงเวลาที่อนุญาตในเอกสารขัดกัน: guide เขียน 10 นาทีถึง 30 วัน, feed reference เขียน 10 นาทีถึง 75 วัน, Reels 10 นาทีถึง 29 วัน, Videos 10 นาทีถึง 6 เดือน · Reels API จำกัด **30 API-published posts ต่อ 24h** (บังคับที่ `POST /{page_id}/video_reels` เอกสารไม่ได้บอกชัดว่านับต่อ Page หรือต่อแอป)
8. **Media ต้องอยู่บน URL สาธารณะ:** IG และ Threads ใช้วิธี cURL ไฟล์จาก `image_url`/`video_url` ส่วน **Threads ไม่มี binary upload** และ IG resumable upload (`rupload`) ใช้ได้เฉพาะ Facebook Login for Business (รวม Unified) ระบบ self-hosted ที่อยู่หลัง NAT ต้องมี public object storage หรือ signed URL
9. **ไม่มี sandbox สำหรับ IG และ Threads:** ทุกโพสต์ที่ publish จะเป็นสาธารณะ ทางทดสอบที่ปลอดภัยคือสร้าง container แล้ว poll จนได้ `FINISHED` โดยไม่เรียก publish (container หมดอายุเองใน 24h) ฝั่ง Facebook ใช้ unpublished post, unpublished Page หรือ Development-mode data ได้ ส่วนการสร้าง test user ใหม่ถูก **ระงับชั่วคราว**
10. **Delete และ edit:** FB แก้ไขได้เฉพาะโพสต์ที่แอปเราสร้าง · IG แก้ caption ไม่ได้ (ทำได้แค่เปิด/ปิด comment) และลบได้เฉพาะ setup Facebook Login ด้วย `instagram_manage_contents` · Threads ลบได้ (`threads_delete`) แต่แก้ไขไม่ได้

---

## 1. ข้อกำหนดร่วมของ Meta: Access levels, App Review, Business Verification

### 1.1 Access levels

- **Standard Access** เป็นค่าเริ่มต้นของทุกแอป permission ระดับนี้ขอได้เฉพาะจากผู้ใช้ที่มี role บนแอป และ feature ทำงานเฉพาะกับผู้ใช้กลุ่มนั้น — https://developers.facebook.com/documentation/development/graph-api/overview/access-levels
- **Advanced Access** ขอจากผู้ใช้คนไหนก็ได้ ต้องผ่าน **Business Verification** และในหลายกรณีต้องผ่าน App Review แยกทีละ permission — แหล่งเดียวกัน
- เอกสาร Instagram เขียนชัดว่า Advanced Access *requires App Review and Business Verification* — https://developers.facebook.com/documentation/instagram-platform/overview
- **Development mode:** ขอ permission ได้เฉพาะจาก role user และ *data generated while in Development mode, such as test posts, can only be seen by role users* ข้อมูลเหล่านี้จะมองเห็นได้ทุกคนเมื่อสลับเป็น Live — https://developers.facebook.com/documentation/development/build-and-test/app-modes
- แต่ Pages overview บอกว่า *Business apps ... do not have app modes* ขณะที่เอกสาร IG Unified และ Threads ยังพูดถึง Live mode/Published ให้ตรวจใน App Dashboard จริงว่าแอปประเภทที่สร้างมี mode toggle หรือไม่ (**UNVERIFIED** สำหรับแอปที่สร้างด้วย use case แบบใหม่) — https://developers.facebook.com/documentation/pages-api/overview

### 1.2 App Review

- จำเป็นเมื่อแอปจะถูกใช้โดยคนที่ไม่มี role บนแอปหรือใน business ที่ claim แอปไว้ — https://developers.facebook.com/documentation/resp-plat-initiatives/individual-processes/app-review
- ก่อนส่งต้อง **เรียก API สำเร็จอย่างน้อย 1 ครั้งต่อ permission ภายใน 30 วันก่อนส่ง** มิฉะนั้นปุ่ม Request advanced access จะกดไม่ได้ ต้องอธิบายแต่ละ permission แยกกัน (*Do not copy and paste*) และแนบ screencast ต่อ permission — https://developers.facebook.com/documentation/resp-plat-initiatives/individual-processes/app-review/submission-guide
- **ระยะเวลา:** *your submission will be queued and you should receive a decision within a week* (แหล่งเดียวกัน) เป็นตัวเลขทางการเพียงตัวเดียวที่พบ
- **โควตาการส่ง:** in progress ได้พร้อมกัน 3 คำขอ (developer) และ 3 (business portfolio) · ใน 30 วันส่งได้ 15 (developer) และ 30 (business portfolio) — https://developers.facebook.com/documentation/resp-plat-initiatives/individual-processes/app-review
- อาจถูกขอ **identity verification** (บัตรประชาชนและ live selfie ผ่าน Persona) สำหรับ Tech Provider app ที่ขอ advanced access บาง permission หัวข้อในหน้าเขียนว่า *for Pages messaging* ส่วนจะใช้กับ publishing permission ด้วยหรือไม่ยัง **UNVERIFIED** — แหล่งเดียวกัน
- สิ่งที่ต้องเตรียม: app icon 1024x1024, Privacy Policy URL, App Category, Business Email, คำแนะนำให้ reviewer login และทดสอบ (พร้อม test credentials), data deletion URL หรือ callback, ใช้ภาษา UI เป็นอังกฤษใน screencast หรือใส่คำบรรยาย — https://developers.facebook.com/documentation/instagram-platform/app-review , https://developers.facebook.com/documentation/pages-api/create-an-app
- เปลี่ยนจาก Advanced กลับเป็น Standard แล้วผู้ใช้ที่ไม่มี role จะใช้ไม่ได้ทันที — https://developers.facebook.com/documentation/development/graph-api/overview/access-levels

### 1.3 Business Verification และข้อกำหนดต่อเนื่อง

- ตั้งแต่ 2023-02-01 แอปที่ขอ advanced access *must be connected to a Business that has completed Business Verification* ทำผ่าน Business Manager เอกสารที่ใช้ดูจาก Help Center (https://www.facebook.com/business/help/1095661473946872) แต่หน้านั้นดึงเนื้อหาไม่ได้ (render ด้วย JS) ระยะเวลาจึงยัง **UNVERIFIED** — https://developers.facebook.com/documentation/development/release/business-verification
- เอกสาร Instagram กำหนดให้ *connect your app to a business that has completed Business Verification before you can publish your app* — https://developers.facebook.com/documentation/instagram-platform/create-an-instagram-app
- **Access Verification (Tech Provider) ยกเลิกแล้ว** ตาม blog 2026-10-09 *Retiring Access Verification for Tech Provider Apps* — https://developers.facebook.com/documentation/development/release/access-verification
- ข้อกำหนดต่อเนื่อง: **Data Use Checkup** (รายปี), **Data Protection Assessment**, **Ongoing Review** สำหรับแอปที่มี Advanced Access (Facebook Login for Business ได้ข้อกำหนดผ่อนลง) — https://developers.facebook.com/documentation/development/maintaining-data-access , https://developers.facebook.com/documentation/facebook-login/facebook-login-for-business
- **Inactive app:** ถ้า 90 วันไม่มี login, ไม่มี API call และไม่มี webhook token ทั้งหมดจะถูก invalidate — https://developers.facebook.com/documentation/development/maintaining-data-access
- **Permission expiration:** permission ที่ไม่ได้ใช้ 90 วัน *may expire* แม้จะผ่าน App Review แล้ว — https://developers.facebook.com/documentation/facebook-login/auth-vs-data
- จำนวน role: Tester ได้ไม่เกิน 50 คน (หรือ Analytics และ Tester รวม 500 คน ถ้าเชื่อมกับ business ที่ verified) · Instagram Tester เพิ่มได้ถึง 50 บัญชี — https://developers.facebook.com/documentation/development/build-and-test/app-roles , https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-instagram-login/migration-guide
- developer หรือ admin หนึ่งคนมี role ได้ไม่เกิน 15 แอปที่ยังไม่ได้เชื่อมกับ verified business — https://developers.facebook.com/documentation/instagram-platform/create-an-instagram-app

### 1.4 ผลต่อสถาปัตยกรรม self-hosted ของ Dream Social

| Mode | ใครสร้าง Meta app | ต้อง App Review | ต้อง Business Verification | เหมาะกับ |
| --- | --- | --- | --- | --- |
| **A. Bring-your-own-app (Standard Access)** | ผู้ติดตั้งแต่ละรายสร้างแอปของตัวเอง ใส่ App ID/Secret ใน config | ไม่ต้อง ถ้าทุกคนที่ connect บัญชีมี role บนแอป (IG App Review doc: *My app is only for a business I own or manage → Standard Access → Not required*) | ไม่ต้องสำหรับ role users (แต่ IG ต้องมี verified business ถ้าจะ *publish your app*) | องค์กรเดียว หรือ agency ที่ทีมงานเป็นคนกด connect เอง |
| **B. Multi-tenant Tech Provider (Advanced Access)** | ผู้ให้บริการกลางมีแอปเดียว | ต้อง ทุก permission | ต้อง | SaaS ที่ให้ลูกค้าภายนอก connect เอง |

- Source: https://developers.facebook.com/documentation/instagram-platform/app-review , https://developers.facebook.com/documentation/development/graph-api/overview/access-levels , https://developers.facebook.com/documentation/threads/get-started
- ข้อเสนอ: ทำ Mode A เป็นค่าเริ่มต้น (onboarding wizard พาผู้ติดตั้งสร้างแอป) แล้วให้ Mode B เป็นตัวเลือกเสริม Go adapter ต้องรับ App credentials ต่อ tenant ไม่ใช่ค่าคงที่ระดับ global
- ข้อควรระวังของ Mode A: Threads webhook ต้องเป็น published app และมี advanced access จริง (ดู §4) และ IG webhook ต้องเป็น Live app

### 1.5 ราคา (ร่วมทั้ง 3 แพลตฟอร์ม)

- ไม่พบหน้าราคา, tier หรือค่าใช้จ่ายต่อ call ในเอกสาร Pages, Instagram Platform และ Threads ที่อ่านวันนี้ **Status: SUPPORTED (free, ไม่ประกาศราคา)**
- Meta Platform Terms ข้อ 11.f: *We do not guarantee that Platform will always be free.* — https://developers.facebook.com/terms/ (canonical `/terms/dfc_platform_terms/`, Last updated February 3, 2026)
- *(secondary, non-official)* บทความบุคคลที่สามสรุปตรงกันว่า Meta ไม่เก็บค่า API และราคาที่เห็นตามเว็บต่าง ๆ เป็นราคาของ vendor เช่น https://thirdwatch.dev/blog/instagram-api , https://pipefetch.com/guides/instagram-api-pricing , https://blog.lots.social/threads-api-free-access-posting-limits-app-review

---

## 2. Facebook Pages (Graph API v27.0)

### 2.1 สรุป

ใช้ Facebook Login (หรือ Facebook Login for Business) เพื่อรับ User access token แล้วแลกเป็น **Page access token** ผ่าน `GET /me/accounts` จากนั้นเรียก `graph.facebook.com/v27.0/{page-id}/...` ด้วย Page token ครอบคลุม text, link, photo, multi-photo, video (Resumable Upload), Reels, Stories, comment, insights, edit และ native scheduling ผู้ใช้ต้องทำ task `CREATE_CONTENT` บน Page ได้ (กรณี video ต้องเป็น admin-equivalent) ข้อจำกัดหลักคือ Reels จำกัด 30 โพสต์ต่อ 24h, metric ของ insights ถูก deprecate ไปจำนวนมาก, และเอกสารเรื่องการลบโพสต์ขัดกันเอง

### 2.2 ตารางความสามารถ

| Capability | Status | Notes | Source |
| --- | --- | --- | --- |
| OAuth connection (flow, scopes) | SUPPORTED | Authorization code ผ่าน `https://www.facebook.com/v27.0/dialog/oauth` แล้วแลก token ที่ `GET /v27.0/oauth/access_token` จากนั้นเรียก `GET /me/accounts` เพื่อเอา Page token · scopes หลัก: `pages_show_list`, `pages_read_engagement`, `pages_manage_posts` (+ `pages_manage_engagement`, `pages_read_user_engagement` สำหรับ comment · `publish_video` สำหรับ video · `read_insights` สำหรับ insights · `pages_manage_metadata` สำหรับ webhook · `business_management` เป็น required ของ use case และใช้กับ system user) | https://developers.facebook.com/documentation/facebook-login/guides/advanced/manual-flow , https://developers.facebook.com/documentation/pages-api/posts , https://developers.facebook.com/documentation/pages-api/create-an-app |
| Token refresh | PARTIAL | ไม่มี refresh_token grant · ใช้ short-lived user token แลกเป็น long-lived (`grant_type=fb_exchange_token`, ประมาณ 60 วัน) แล้วเรียก `/{user-id}/accounts` เพื่อได้ long-lived Page token · ถ้าใช้ FLB แบบ system-user (BISU) จัดการ token ผ่าน `/{client-business-id}/system_user_access_tokens` | https://developers.facebook.com/documentation/facebook-login/guides/access-tokens/get-long-lived , https://developers.facebook.com/documentation/facebook-login/facebook-login-for-business |
| Token expiration | SUPPORTED | short-lived user/page token: *expiring in hours* · long-lived user token: *about 60 days* · long-lived Page token: *do not have an expiration date* แต่ถูก invalidate ได้ · BISU token: *defaults to never expire* (ตั้ง `set_token_expires_in_60_days` ได้) · data access 90 วัน แต่ `pages_*` และ `read_insights` อยู่ในรายการที่ *do not expire* | https://developers.facebook.com/documentation/facebook-login/guides/access-tokens/get-long-lived , https://developers.facebook.com/documentation/facebook-login/auth-vs-data , https://developers.facebook.com/documentation/facebook-login/facebook-login-for-business |
| Account validation | SUPPORTED | `GET /me/accounts` คืน `id`, `name`, `access_token` และ `tasks[]` ให้ตรวจว่ามี `CREATE_CONTENT` (video ต้อง admin-equivalent) · ตรวจ scopes และ `expires_at` ด้วย `GET /debug_token` | https://developers.facebook.com/documentation/pages-api/getting-started , https://developers.facebook.com/documentation/video-api/overview , https://developers.facebook.com/documentation/facebook-login/guides/advanced/manual-flow |
| Text publishing | SUPPORTED | `POST /{page-id}/feed` ใส่ `message` และ/หรือ `link` อย่างน้อยหนึ่งอย่าง · ถ้า app มองไม่เห็น URL ของ link โพสต์จะ fail · รองรับ read-after-write | https://developers.facebook.com/documentation/pages-api/posts , https://developers.facebook.com/docs/graph-api/reference/page/feed/ |
| Image publishing | SUPPORTED | `POST /{page-id}/photos` ส่ง `url` (Meta ดึงจาก URL สาธารณะ) หรือ multipart `source` · response มี `id` (photo) และ `post_id` | https://developers.facebook.com/docs/graph-api/reference/page/photos/ |
| Video publishing | SUPPORTED | ใช้ Resumable Upload: `POST /{app-id}/uploads` → `POST /upload:{session}` เพื่อได้ handle `h` → `POST /{page-id}/videos` พร้อม `fbuploader_video_file_chunk` · reference ยังมีพารามิเตอร์ `file_url` · ต้องมี `pages_manage_posts`, `pages_read_engagement`, `pages_show_list` | https://developers.facebook.com/documentation/video-api/guides/publishing , https://developers.facebook.com/docs/graph-api/reference/page/videos/ |
| Carousel / multi-image | SUPPORTED | อัปโหลดแต่ละรูปด้วย `published=false` แล้ว `POST /{page-id}/feed` พร้อม `attached_media[i]={"media_fbid":...}` · รูปที่ไม่ได้ publish ภายในประมาณ 24h จะถูกลบ · แบบ multi-link ใช้ `child_attachments` (2–5 รายการ) | https://developers.facebook.com/docs/graph-api/reference/page/photos/ , https://developers.facebook.com/docs/graph-api/reference/page/feed/ |
| Reels / short video | SUPPORTED | `POST /{page-id}/video_reels` (`upload_phase=start`) → upload ไปที่ `rupload.facebook.com/video-upload/v27.0/{video-id}` → `POST /{page-id}/video_reels` (`upload_phase=finish`, `video_state=PUBLISHED`) · **30 โพสต์ต่อ 24h** | https://developers.facebook.com/documentation/video-api/guides/reels-publishing |
| Stories | SUPPORTED | Video: `POST /{page-id}/video_stories` (start → rupload → finish) · Photo: อัปโหลดด้วย `published=false` แล้ว `POST /{page-id}/photo_stories` (`photo_id`) · video story ยาวได้ไม่เกิน 60s · ใช้ media ที่เคยโพสต์แล้วซ้ำไม่ได้ | https://developers.facebook.com/documentation/video-api/page-stories-api |
| First comment | SUPPORTED | `POST /{page-post-id}/comments` ส่ง `message` · ต้องมี `pages_manage_engagement`, `pages_read_engagement`, `pages_read_user_engagement` และ task `MODERATE`/`CREATE_CONTENT` · ถ้าจะ @mention ต้องมี feature Page Mentioning | https://developers.facebook.com/documentation/pages-api/comments-mentions |
| Analytics / insights | PARTIAL | `GET /{page-id}/insights?metric=...` และ `GET /{page-post-id}/insights` ต้องมี `read_insights` และ `pages_read_engagement` · metric ที่ใช้ได้เช่น `page_media_view`, `page_total_media_view_unique`, `page_follows`, `page_post_engagements`, `post_media_view`, `post_total_media_view_unique`, `post_reactions_*_total`, `post_clicks` · `page_impressions*`, `post_impressions*`, `page_fans*` ถูก deprecate แล้ว | https://developers.facebook.com/documentation/pages-api/platforminsights/page , https://developers.facebook.com/documentation/pages-api/platforminsights/page/deprecated-metrics |
| Post deletion | PARTIAL | Posts guide: `DELETE /{page-post-id}` → `{"success":true}` แต่ Page Post reference เขียนว่า *Only select developers can perform this operation using the API* ต้องทดสอบจริงก่อน | https://developers.facebook.com/documentation/pages-api/posts , https://developers.facebook.com/docs/graph-api/reference/page-post/ |
| Post editing | SUPPORTED | `POST /{page-post-id}` แก้ `message` ได้ · *An app can only update a Page post if the post was made using that app* · v27.0 เพิ่ม `is_ai_generated` ตอนแก้ไข | https://developers.facebook.com/documentation/pages-api/posts , https://developers.facebook.com/documentation/development/graph-api/changelog/version27.0 |
| Rate limits | SUPPORTED | Page/system-user token ใช้ BUC: `4800 × Number of Engaged Users` ต่อ 24h · user/app token ใช้ Platform limit: `200 × Number of Users` ต่อชั่วโมง · error `32`, `80001`, `4`, `17`, `613` · header `X-App-Usage`, `X-Business-Use-Case-Usage` · Reels 30/24h · collaborator invite 10/24h ต่อ Page | https://developers.facebook.com/docs/graph-api/overview/rate-limiting/ , https://developers.facebook.com/documentation/video-api/guides/reels-publishing |
| API pricing | SUPPORTED (free) | ไม่พบราคาหรือ tier · Platform Terms 11.f ไม่รับประกันว่าจะฟรีตลอดไป | https://developers.facebook.com/terms/ |
| App review / audit | SUPPORTED (required for non-role users) | ทุก Page permission ต้องผ่าน App Review ก่อนใช้กับผู้ใช้ทั่วไป · screencast ของ `pages_manage_posts` ต้องแสดงการ *creates, edits, and deletes a post* · ต้องมี Business Verification สำหรับ Advanced · ควรได้ผลภายในประมาณ 1 สัปดาห์ | https://developers.facebook.com/documentation/pages-api/overview , https://developers.facebook.com/documentation/development/permissions , https://developers.facebook.com/documentation/resp-plat-initiatives/individual-processes/app-review/submission-guide |
| Media requirements | SUPPORTED | ดู §2.3 · photo รับ URL สาธารณะหรือ multipart · video/reel รับ binary upload หรือ `file_url` | https://developers.facebook.com/docs/graph-api/reference/page/photos/ , https://developers.facebook.com/documentation/video-api/reference |
| Native scheduling | SUPPORTED | `published=false` + `scheduled_publish_time` (UNIX, ISO 8601 หรือ strtotime) · guide เขียน 10 นาทีถึง 30 วัน แต่ feed reference เขียน 10 นาทีถึง 75 วัน · Reels `video_state=SCHEDULED` ได้ไม่เกิน 29 วัน · Videos 10 นาทีถึง 6 เดือน · ดูรายการได้ที่ edge `/{page-id}/scheduled_posts` | https://developers.facebook.com/documentation/pages-api/posts , https://developers.facebook.com/docs/graph-api/reference/page/feed/ , https://developers.facebook.com/documentation/video-api/guides/reels-publishing , https://developers.facebook.com/docs/graph-api/reference/page/videos/ |

**ข้อมูลเพิ่มเติม**

- **Business/account type:** Facebook Page (รองรับ New Page Experience) ผู้ใช้ต้องทำ task `CREATE_CONTENT` ได้ — https://developers.facebook.com/documentation/pages-api/overview
- **Sandbox/test mode:** ไม่มี sandbox endpoint แยก แต่มีทางเลือก: (1) Page ที่ยังไม่ publish (*can be an unpublished or published Page*) — https://developers.facebook.com/documentation/pages-api/getting-started (2) โพสต์ `published=false` ไม่ขึ้นใน feed — https://developers.facebook.com/docs/graph-api/reference/page/feed/ (3) ข้อมูลที่สร้างตอน Development mode เห็นได้เฉพาะ role users — https://developers.facebook.com/documentation/development/build-and-test/app-modes (4) Test Pages ต้องสร้างโดย test user แต่ *We are temporarily removing the ability for apps to create new test users* — https://developers.facebook.com/documentation/development/build-and-test/test-users
- **Webhooks:** Page fields `feed` และ `videos` · subscribe ด้วย `POST /{page-id}/subscribed_apps?subscribed_fields=feed` ต้องมี `pages_manage_metadata` และ `pages_show_list` — https://developers.facebook.com/documentation/pages-api/webhooks-for-pages , https://developers.facebook.com/documentation/video-api/overview

### 2.3 Media requirements

| ประเภท | สเปกจากเอกสาร | Source |
| --- | --- | --- |
| Photo (feed/photos, photo story) | `.jpeg, .bmp, .png, .gif, .tiff` · ไม่เกิน **10MB** (PNG แนะนำไม่เกิน 1MB) · Meta ลบ location metadata และ resize ให้ | https://developers.facebook.com/docs/graph-api/reference/page/photos/ |
| Video (`/videos`) | aspect 9x16 หรือ 16x9 · container ที่รองรับ: 3g2, 3gp, 3gpp, asf, avi, dat, divx, dv, f4v, flv, gif, m2ts, m4v, mkv, mod, mov, mp4, mpe, mpeg, mpeg4, mpg, mts, nsv, ogm, ogv, qt, tod, ts, vob, wmv (ไม่มี webm) · audio AAC 48kHz stereo/mono สูงสุด 256kbps · Resumable Upload รับ `video/mp4` · **ขนาดไฟล์และความยาวสูงสุด UNVERIFIED** เพราะหน้า reference ไม่ระบุ ต้องตรวจ video spec ใน Help Center | https://developers.facebook.com/documentation/video-api/reference , https://developers.facebook.com/documentation/video-api/guides/publishing |
| Reel | `.mp4` (แนะนำ) · 9x16 · แนะนำ 1080x1920 ขั้นต่ำ 540x960 · 24–60fps · **3–90 วินาที** · H.264/H.265 (รองรับ VP9, AV1) · closed GOP 2–5s · AAC-LC 48kHz stereo 128kbps ขึ้นไป | https://developers.facebook.com/documentation/video-api/guides/reels-publishing |
| Video story | สเปกเดียวกับ reel แต่ไม่เกิน **60 วินาที** | https://developers.facebook.com/documentation/video-api/page-stories-api |
| Pull vs upload | photo: `url` (pull) หรือ multipart · reel/story: `file_url` header (pull) หรือ binary พร้อม `offset`/`file_size` · ไฟล์ที่ pull ต้อง **ไม่ถูก robots.txt บล็อก `facebookexternalhit/1.1`** และ URL ของ fbcdn จะถูกปฏิเสธ | https://developers.facebook.com/documentation/video-api/guides/reels-publishing , https://developers.facebook.com/documentation/video-api/page-stories-api |

### 2.4 Rate limits

- Pages API ที่เรียกด้วย Page token หรือ system-user token: `Calls within 24 hours = 4800 * Number of Engaged Users` (BUC, error `80001`) · เรียกด้วย User token: Platform Rate Limit (error `32`) · ทั้งสองแบบมี header usage ให้อ่าน — https://developers.facebook.com/docs/graph-api/overview/rate-limiting/
- Reels: 30 API-published posts ต่อ 24h ตรวจที่ `POST /{page_id}/video_reels` — https://developers.facebook.com/documentation/video-api/guides/reels-publishing
- `/feed` อ่านได้ไม่เกิน `limit=100` และคืน *approximately 600 ranked, published posts per year* — https://developers.facebook.com/docs/graph-api/reference/page/feed/

### 2.5 Pricing

ไม่มีค่าใช้จ่ายที่ประกาศไว้ ดู §1.5

### 2.6 App review

- Use case **Manage everything on your Page** มี permission required คือ `business_management`, `pages_show_list`, `public_profile` · ถ้าให้บริการธุรกิจอื่นต้องกด **Become a Tech Provider** และผ่าน Business Verification — https://developers.facebook.com/documentation/pages-api/create-an-app
- Permission ที่ต้องขอสำหรับ Dream Social: `pages_show_list`, `pages_read_engagement`, `pages_manage_posts`, `pages_manage_engagement` (first comment), `read_insights` (analytics), `pages_manage_metadata` (webhook) และอาจรวม `publish_video` และ `business_management` · **ไม่ต้องขอ** Page Public Content Access เพราะเราโพสต์ลง Page ของผู้ใช้เอง
- ระยะเวลา: Meta ระบุ *within a week* (§1.2)

### 2.7 Test/sandbox strategy

1. สร้าง Page ทดสอบที่ **ยัง unpublished** ภายใต้บัญชี developer แล้ว publish ไปที่ Page นั้นในขณะที่แอปอยู่ Development mode (ข้อมูลเห็นเฉพาะ role users)
2. ทดสอบ scheduling ด้วย `published=false` + `scheduled_publish_time` ที่ไกลออกไป แล้วลบด้วย `DELETE`
3. ทดสอบ token expiry ด้วยการตั้ง *Change data access expiration time* ของ test user ที่มีอยู่แล้ว (1–43,200 นาที) ถ้ายังมี test user เหลือ — https://developers.facebook.com/documentation/facebook-login/guides/test/data-access
4. ใน CI ใช้ HTTP fixture/mocks ที่บันทึกจาก response จริง เพราะสร้าง test user ใหม่ไม่ได้ในตอนนี้

### 2.8 Risks

- เอกสารขัดกันเรื่องสิทธิ์ลบโพสต์ (select developers only) และเรื่อง scheduling window (30 กับ 75 วัน) ต้อง validate กับ API จริง
- Page Insights metric ถูกยกเลิกเป็นรอบ ๆ: 2024-03-14, 2025-06-15, 2025-11-15 และหน้า Insights มี banner ว่า *By June 15, 2026...* (ขัดกับหน้า deprecated metrics ที่เขียนปี 2025) adapter ต้องรับ error `(#100) The value must be a valid insights metric` ได้โดยไม่ล้ม
- Video publishing guide ยังใช้ host `graph-video.facebook.com` ในตัวอย่าง ขณะที่ overview บอกว่า deprecate แล้ว ให้ใช้ `graph.facebook.com`
- `total_video_consumption_rate` หยุดคืนค่าในทุก version ตั้งแต่ต้นเดือน พ.ย. 2026 — https://developers.facebook.com/documentation/development/graph-api/changelog/version27.0
- Inactive app 90 วันจะ invalidate token ทั้งหมด (§1.3)

---

## 3. Instagram Business/Creator (Instagram Platform, Graph API v27.0)

### 3.1 สรุปและการเลือก setup

Instagram Platform ใช้ได้เฉพาะ **professional account** (Business หรือ Creator) และแบ่งเป็น 3 setup ที่ใช้ permission family, token และ host ต่างกัน:

| | **Unified Login** (แนะนำสำหรับงานใหม่) | **Instagram Login** | **Facebook Login** |
| --- | --- | --- | --- |
| ผู้ใช้ login ด้วย | Instagram หรือ Facebook | Instagram | Facebook |
| ต้องมี Facebook Page | ไม่ต้อง | ไม่ต้อง | **ต้อง** |
| ต้องมี Business portfolio | **ต้อง** | ไม่ต้อง | ขึ้นกับ configuration |
| Token | Business Integration System User Access Token (SUAT) | Instagram User access token | Facebook User/Page token |
| Host | `graph.facebook.com` | `graph.instagram.com` | `graph.facebook.com` |
| Permissions | `instagram_basic`, `instagram_content_publish`, `instagram_manage_comments`, `instagram_manage_insights` ... | `instagram_business_basic`, `instagram_business_content_publish`, `instagram_business_manage_comments`, `instagram_business_manage_insights` | `instagram_basic`, `instagram_content_publish`, `pages_read_engagement`, `pages_show_list` (+ `ads_management`/`ads_read` ถ้า role บน Page มาจาก Business Manager) |
| Resumable video upload (`rupload`) | ได้ | **ไม่ได้** (*Only for apps that have implemented Facebook Login for Business*) | ได้ |
| Delete media (`instagram_manage_contents`) | ไม่ระบุในตาราง reference (**UNVERIFIED**) | **ไม่ได้** | ได้ |
| Stories publishing | ได้ (ตามตาราง endpoint) | ได้ (**UNVERIFIED** ว่าใช้กับ Creator ได้ด้วยหรือไม่) | ได้ แต่ *Stories ... only available to business accounts* |

Source: https://developers.facebook.com/documentation/instagram-platform/overview , https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-unified-login , https://developers.facebook.com/documentation/instagram-platform/content-publishing , https://developers.facebook.com/documentation/instagram-platform/reference/instagram-media , https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-facebook-login

- Unified Login: *recommended for new integrations. New Instagram API features are released only for this setup.* — https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-unified-login
- App Review doc: *Your app can either use Facebook Login or Instagram Login but not both.* — https://developers.facebook.com/documentation/instagram-platform/app-review
- **ข้อแนะนำสำหรับ Dream Social:** ใช้ **Unified Login** เป็นหลัก (host เดียวกับ Facebook Pages, ได้ rupload, ได้ token ระดับ business ที่ไม่หลุดเมื่อพนักงานลาออก) และทำ Instagram Login เป็น fallback สำหรับครีเอเตอร์ที่ไม่มี business portfolio · แต่ Unified ต้องเป็นแอปที่ **owned by a business portfolio** และใช้ **Facebook Login for Business** · **test users aren't supported** ต้องใช้ Instagram professional account จริงที่ invite เป็น Instagram Tester — https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-unified-login/get-started

### 3.2 ตารางความสามารถ

| Capability | Status | Notes | Source |
| --- | --- | --- | --- |
| OAuth connection (flow, scopes) | SUPPORTED | **Unified:** `https://www.facebook.com/dialog/oauth?client_id={META_APP_ID}&config_id={CONFIG_ID}&redirect_uri=...&response_type=code` (ใช้ `config_id` แทน `scope`) แล้ว `GET graph.facebook.com/v27.0/oauth/access_token?client_id&client_secret&code` · **IG Login:** `https://www.instagram.com/oauth/authorize?client_id={IG_APP_ID}&redirect_uri&response_type=code&scope=instagram_business_basic,instagram_business_content_publish,...` แล้ว `POST https://api.instagram.com/oauth/access_token` (`grant_type=authorization_code`) · authorization code ใช้ได้ 1 ชั่วโมงและครั้งเดียว · scope ชุดเก่า `business_*` ถูก deprecate ตั้งแต่ 2025-01-27 · **FB Login:** FLB และ `instagram_basic`, `instagram_content_publish`, `pages_show_list`, `pages_read_engagement` | https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-unified-login/get-started , https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-instagram-login/business-login , https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-facebook-login/get-started |
| Token refresh | SUPPORTED | **IG Login:** `GET graph.instagram.com/refresh_access_token?grant_type=ig_refresh_token` ได้เมื่อ token อายุอย่างน้อย 24h และยังไม่หมดอายุ ได้อายุใหม่ 60 วัน (ต้องมี `instagram_business_basic`) · **Unified:** BISU Token Management API `POST /{client-business-id}/system_user_access_tokens` (ต้องมี `business_management` และ `appsecret_proof`) · **FB Login:** แบบเดียวกับ §2 (`fb_exchange_token`) | https://developers.facebook.com/documentation/instagram-platform/reference/refresh_access_token , https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-unified-login/authentication , https://developers.facebook.com/documentation/facebook-login/facebook-login-for-business |
| Token expiration | SUPPORTED | code 1h · short-lived token 1h · long-lived 60 วัน (`expires_in` ประมาณ 5,184,000s) · token ที่ไม่ refresh ภายใน 60 วันจะหมดอายุถาวร · token จาก App Dashboard เป็น long-lived 60 วัน · **Unified SUAT:** *Whether the access token expires depends on your configuration* (FLB ค่าเริ่มต้น *never expire*) และ token ใช้ไม่ได้เมื่อลูกค้าเอาแอปออกจาก portfolio หรือย้าย IG account ไป portfolio อื่น | https://developers.facebook.com/documentation/instagram-platform/overview , https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-instagram-login/business-login , https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-unified-login/authentication |
| Account validation | SUPPORTED | **IG Login:** `GET /me?fields=user_id,username,account_type` (`account_type` เป็น `Business` หรือ `Media_Creator`; `user_id` คือ IG ID ที่ใช้ใน webhook) · **Unified:** `GET /me?fields=client_business_id` และ `GET /me/assigned_instagram_accounts?fields=id,username` (`/me` คือ system user ไม่ใช่ IG account) · **FB Login:** `GET /me/accounts` แล้ว `GET /{page-id}?fields=instagram_business_account` · บัญชี personal จะได้ error `(#10) ... not business or creator` | https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-instagram-login/get-started , https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-unified-login/get-started , https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-facebook-login/get-started , https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-unified-login/eligibility-and-troubleshooting |
| Text publishing | NOT_SUPPORTED | ต้องมี `image_url` หรือ `video_url` เสมอ · ข้อความใส่ได้ใน `caption` เท่านั้น (สูงสุด 2,200 ตัวอักษร, 30 hashtags, 20 @tags) | https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/media |
| Image publishing | SUPPORTED | `POST /{ig-id}/media` (`image_url`, `caption`, `alt_text`, `user_tags`, `location_id`) แล้ว `POST /{ig-id}/media_publish` (`creation_id`) · **รองรับเฉพาะ JPEG** | https://developers.facebook.com/documentation/instagram-platform/content-publishing |
| Video publishing | SUPPORTED | วิดีโอใน feed เผยแพร่เป็น `media_type=REELS` (single) หรือ `VIDEO` (เป็น carousel item) · ใช้ `video_url` (pull) หรือ `upload_type=resumable` แล้ว `rupload.facebook.com/ig-api-upload/v27.0/{container-id}` (เฉพาะ FLB) · ต้อง poll `status_code` จนได้ `FINISHED` | https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/media , https://developers.facebook.com/documentation/instagram-platform/content-publishing/resumable-uploads |
| Carousel / multi-image | SUPPORTED | สร้าง child container ด้วย `is_carousel_item=true` (image หรือ video ใส่ reels ไม่ได้) แล้วสร้าง parent `media_type=CAROUSEL&children=id1,id2,...` (**สูงสุด 20**) แล้ว publish · นับเป็น 1 โพสต์ · ทุกรูปถูก crop ตามรูปแรก (default 1:1) · error 2207028 ยังเขียนว่า *at least 2 ... no more than 10* ซึ่งขัดกับเลข 20 | https://developers.facebook.com/documentation/instagram-platform/content-publishing , https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/error-codes |
| Reels / short video | SUPPORTED | `media_type=REELS` + `video_url` (`share_to_feed`, `cover_url`, `thumb_offset`, `audio_name`, `collaborators` ได้สูงสุด 3, `trial_params`) · media ที่ publish แล้วคืน `media_type=VIDEO` ให้ดู `media_product_type` แทน | https://developers.facebook.com/documentation/instagram-platform/content-publishing , https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/media |
| Stories | PARTIAL | `media_type=STORIES` + `image_url` หรือ `video_url` · ใส่ stickers (link, poll, location) ไม่ได้ แต่ mention ได้ด้วย `user_tags` · FB Login: *Stories ... only available to business accounts* (Creator ใช้ไม่ได้) · story หมดอายุใน 24h | https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/media , https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-facebook-login |
| First comment | SUPPORTED | `POST /{ig-media-id}/comments?message=...` ต้องมี `instagram_manage_comments` (หรือ `instagram_business_manage_comments`) · media ที่เป็น live ไม่รองรับ | https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-media/comments |
| Analytics / insights | SUPPORTED | Media: `GET /{ig-media-id}/insights?metric=views,reach,likes,comments,saved,shares,total_interactions,profile_visits,follows,reposts,ig_reels_avg_watch_time,reels_skip_rate,...` · Account: `GET /{ig-id}/insights?metric=views,reach,accounts_engaged,profile_views,follower_count,follows_and_unfollows,website_clicks,...&period=day&metric_type=total_value` · ต้องมี `instagram_manage_insights` หรือ `instagram_business_manage_insights` · `impressions` ถูก deprecate · บาง metric (`viewers`, `total_*`, demographics บางตัว) ไม่มีใน IG Login · account insights บางตัวต้องมี 100 followers ขึ้นไป · story metrics อยู่ได้ 24h | https://developers.facebook.com/documentation/instagram-platform/insights , https://developers.facebook.com/documentation/instagram-platform/reference/instagram-media/insights , https://developers.facebook.com/documentation/instagram-platform/api-reference/instagram-user/insights |
| Post deletion | PARTIAL | `DELETE /{ig-media-id}` → `{"success":true,"deleted_id":...}` · **FB Login only** · ต้องมี `instagram_manage_contents` · ใช้กับ posts, stories, reels และ carousel ทั้งชุด (ลบรูปเดียวใน carousel ไม่ได้) · โพสต์ที่เป็นโฆษณาไม่รองรับ (error 2207073) · เพิ่มมาเมื่อ 2025-12-03 | https://developers.facebook.com/documentation/instagram-platform/reference/instagram-media , https://developers.facebook.com/documentation/instagram-platform/changelog |
| Post editing | NOT_SUPPORTED | `POST /{ig-media-id}` ทำได้แค่ `comment_enabled=true/false` · แก้ caption หรือ media ไม่ได้ | https://developers.facebook.com/documentation/instagram-platform/reference/instagram-media |
| Rate limits | SUPPORTED | Publishing: guide เขียน 100/24h แต่ `media_publish` reference และ `content_publishing_limit` (`quota_total` 50) เขียน 50 · containers 400/24h · API calls: `4800 × Number of Impressions` ต่อ 24h ต่อ app-user pair (BUC, error `80002`) · publish quota หมดได้ error `9` / subcode `2207042` | https://developers.facebook.com/documentation/instagram-platform/content-publishing , https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/media_publish , https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/content_publishing_limit , https://developers.facebook.com/documentation/instagram-platform/overview |
| API pricing | SUPPORTED (free) | ไม่มีราคาประกาศในเอกสาร Instagram Platform (§1.5) | https://developers.facebook.com/terms/ |
| App review / audit | SUPPORTED (required for Tech Provider) | Advanced Access ต้องผ่าน App Review และ Business Verification · ถ้าเป็น business ของตัวเองใช้ Standard Access ได้โดยไม่ต้อง review · ต้องเรียก API สำเร็จอย่างน้อย 1 ครั้งต่อ permission · screencast ของ `instagram_content_publish` ต้อง *Demonstrate creating a new photo post and publish* · Instagram Login รองรับเฉพาะ web | https://developers.facebook.com/documentation/instagram-platform/app-review , https://developers.facebook.com/documentation/development/permissions |
| Media requirements | SUPPORTED | ดู §3.3 · **ต้องเป็น public URL** (*We cURL media ... must be on a public server*) ยกเว้นวิดีโอที่ใช้ rupload (FLB) | https://developers.facebook.com/documentation/instagram-platform/content-publishing |
| Native scheduling | NOT_SUPPORTED | ไม่มีพารามิเตอร์ scheduling ใน `POST /{ig-id}/media` และเอกสารแนะนำ *your app also enforce the publishing rate limit, especially if your app allows app users to schedule posts* แปลว่า scheduler ต้องอยู่ฝั่งเรา · container หมดอายุใน 24h จึงสร้างล่วงหน้าเกิน 24h ไม่ได้ | https://developers.facebook.com/documentation/instagram-platform/content-publishing , https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/media |

**ข้อมูลเพิ่มเติม**

- **Business/account type:** Instagram professional (Business หรือ Creator) · FB Login ต้องผูก Facebook Page และผู้ใช้ต้องมี task (`MANAGE` หรือ `CREATE_CONTENT`) บน Page · ถ้า Page ต้องการ **Page Publishing Authorization (PPA)** หรือ 2FA ต้องทำให้เสร็จก่อน ไม่อย่างนั้น publish จะ fail · *there's no way for you to determine if an app user's Page requires PPA* — https://developers.facebook.com/documentation/instagram-platform/content-publishing , https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/media_publish
- **Sandbox/test mode:** ไม่มี sandbox · Standard Access ใช้กับ Instagram Tester (สูงสุด 50 บัญชี, ต้องเป็นบัญชี public) · test users ใช้กับ Unified ไม่ได้ · ทุกโพสต์ที่ publish เป็นโพสต์จริง — https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-unified-login/get-started , https://developers.facebook.com/documentation/instagram-platform/create-an-instagram-app
- **Webhooks:** `comments`, `live_comments`, `mentions`, `story_insights` (เฉพาะ FB Login และ Unified) และ messaging fields · **ไม่มี webhook สำหรับ publish status** ต้อง poll · แอปต้อง **Live** และ `comments` ต้องมี Advanced Access · ลงทะเบียนด้วย `POST /{ig-id}/subscribed_apps` ต่อบัญชี · ตรวจ `X-Hub-Signature-256` · ต้องรองรับ duplicate delivery — https://developers.facebook.com/documentation/instagram-platform/webhooks/setup , https://developers.facebook.com/documentation/instagram-platform/webhooks/fields

### 3.3 Media requirements

| ประเภท | สเปก | Source |
| --- | --- | --- |
| Feed image / carousel image | **JPEG เท่านั้น** (ไม่รองรับ MPO, JPS) · ไม่เกิน **8MB** · aspect **4:5 ถึง 1.91:1** · กว้าง 320–1440 (ระบบ scale ให้) · sRGB · ไม่รองรับ filters และ shopping tags ผ่าน publishing guide | https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/media , https://developers.facebook.com/documentation/instagram-platform/content-publishing |
| Reel | MOV/MP4 ไม่มี edit list, moov atom อยู่ต้นไฟล์ · HEVC/H.264 progressive, closed GOP, 4:2:0 · 23–60fps · กว้างสูงสุด 1920 · aspect 0.01:1–10:1 (แนะนำ 9:16) · VBR ไม่เกิน 25Mbps · AAC 48kHz 128kbps · **3s ถึง 15 นาที** · **ไม่เกิน 300MB** · cover JPEG ไม่เกิน 8MB | https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/media |
| Story image | JPEG ไม่เกิน 8MB · แนะนำ 9:16 · sRGB | แหล่งเดียวกัน |
| Story video | codec เดียวกับ reel · aspect 0.1:1–10:1 · **3–60 วินาที** · **ไม่เกิน 100MB** | แหล่งเดียวกัน |
| Carousel video item | **UNVERIFIED** ไม่พบสเปกแยกสำหรับ carousel video ใน reference ปัจจุบัน (หน้ามีแค่ reel และ story specs) ต้องทดสอบหรือถาม Meta | แหล่งเดียวกัน |
| URL | ควรเป็น US-ASCII เท่านั้น ไม่อย่างนั้น request อาจ fail · ไฟล์ต้องเข้าถึงได้ตอน Meta cURL ถ้า timeout จะได้ error `2207003` ถ้าดึงไม่ได้ได้ `2207052` | https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/media , https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/error-codes |

### 3.4 Rate limits

- **Publishing:** content-publishing guide: *limited to 100 API-published posts within a 24-hour moving period* แต่ส่วน carousel ในหน้าเดียวกัน, reference `media_publish` และ `content_publishing_limit` (`quota_total: 50`, `quota_duration: 86400`) เขียน **50** · ให้ถือ 50 เป็นค่าปลอดภัยจนกว่าจะอ่าน `config.quota_total` จากบัญชีจริง — https://developers.facebook.com/documentation/instagram-platform/content-publishing , https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/content_publishing_limit
- **Containers:** 400 ต่อ rolling 24h ต่อบัญชี · container หมดอายุใน 24h — https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/media
- **API calls:** `Calls within 24 hours = 4800 * Number of Impressions` ต่อ app และ app-user pair (Business Discovery และ Hashtag Search ใช้ Platform limit) — https://developers.facebook.com/documentation/instagram-platform/overview
- Polling: *querying a container's status once per minute, for no more than 5 minutes* — https://developers.facebook.com/documentation/instagram-platform/content-publishing

### 3.5 Pricing

ไม่มีค่าใช้จ่ายที่ประกาศไว้ ดู §1.5

### 3.6 App review

| Scenario | Login | Access | App Review |
| --- | --- | --- | --- |
| แอปสำหรับธุรกิจที่เราเป็นเจ้าของหรือดูแล | No login / Instagram Login / Facebook Login | Standard | ไม่ต้อง |
| Tech Provider ให้บริการหลายธุรกิจ | Instagram Login หรือ Facebook Login | Advanced | **ต้อง** |

Source: https://developers.facebook.com/documentation/instagram-platform/app-review

- Permission ที่ต้องขอ (Unified/FB Login): `instagram_basic`, `instagram_content_publish`, `instagram_manage_comments` (first comment), `instagram_manage_insights` (analytics), `instagram_manage_contents` (delete, เฉพาะ FB Login), `business_management` (BISU token API), และสำหรับ FB Login เพิ่ม `pages_show_list`, `pages_read_engagement` · default configuration ของ Unified ใส่ `instagram_manage_messages`, `ads_management`, `ads_read` มาด้วย **ควรเอาออก** เพราะ *requesting permissions ... your app does not use* เป็นสาเหตุให้ถูก reject — https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-unified-login/get-started , https://developers.facebook.com/documentation/instagram-platform/app-review
- ชื่อ permission ในเอกสาร App Review เขียนเป็น `instagram_content_publishing` และ `instagram_business_content_publishing` แต่หน้าอื่นใช้ `instagram_content_publish` และ `instagram_business_content_publish` ให้ใช้ชื่อตาม Permissions Reference (`instagram_content_publish`) และตรวจใน App Dashboard — https://developers.facebook.com/documentation/development/permissions
- แอปที่ย้ายจาก FB Login ไป IG Login *might automatically be granted Advanced Access* · แอปที่มี Advanced Access ของ `instagram_*` อยู่แล้ว (จาก FB Login) ไม่ต้องขอใหม่สำหรับ Unified — https://developers.facebook.com/documentation/instagram-platform/app-review , https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-unified-login/permissions

### 3.7 Test/sandbox strategy

1. ใช้ Instagram professional account สำหรับ QA โดยเฉพาะ (ตั้ง private ไม่ได้ เพราะ tester ต้องเป็น public) ใส่ follower ให้น้อยที่สุด แล้ว invite เป็น **Instagram Tester**
2. **Dry-run โดยไม่โพสต์จริง:** สร้าง container (`POST /{ig-id}/media`) แล้ว poll `status_code` จนได้ `FINISHED` **แต่ไม่เรียก `media_publish`** วิธีนี้ทดสอบ URL reachability, format และ aspect ratio ได้ครบ และ container หมดอายุเอง (`EXPIRED`) ใน 24h · นับรวมใน quota 400 containers/24h
3. ทดสอบ publish จริงกับบัญชี QA แล้วลบด้วย `DELETE /{ig-media-id}` (เฉพาะ FB Login) หรือลบเองในแอป Instagram
4. ใช้ Trial Reels (`trial_params.graduation_strategy=MANUAL`) เพื่อทดสอบ reels โดยไม่ให้ follower เห็น เพราะ *only shared to non-followers* (ยังมองเห็นได้สาธารณะ)
5. ใน CI ใช้ recorded fixtures

### 3.8 Risks

- **Publish limit 50 กับ 100 ขัดกัน** ต้องอ่าน `config.quota_total` ตอน runtime
- **Public URL:** ระบบ self-hosted หลัง firewall ต้องมี public object storage หรือ signed URL ที่อายุยาวพอสำหรับการ poll (เกิน 5 นาที) และไม่บล็อก crawler ของ Meta
- Unified ต้องมี business portfolio ทั้งฝั่งเราและลูกค้า ครีเอเตอร์รายย่อยที่ไม่มี portfolio ต้องใช้ IG Login (ไม่มี rupload และลบโพสต์ไม่ได้)
- ยังไม่มีการประกาศวันเลิกใช้ Instagram Login และ Facebook Login setup แต่ฟีเจอร์ใหม่ออกเฉพาะ Unified — https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-unified-login/migration
- PPA และ 2FA บน Page ทำให้ publish fail แบบตรวจล่วงหน้าไม่ได้
- `media_publish` อาจคืน partial success (`config_issue`: `CAPTION_NOT_ATTACHED` หรือ `USER_TAGGING_FAILURE`) ต้องบันทึกและแจ้งผู้ใช้ ไม่ใช่ retry — https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/media_publish
- `media_url` อาจไม่มีใน response สำหรับวิดีโอที่ติดลิขสิทธิ์ (ตั้งแต่ 2026-07-30) ให้ fallback ไป `permalink` หรือ `thumbnail_url` — https://developers.facebook.com/documentation/instagram-platform/changelog
- Error `2207051` (*suspected to be spam*) เกิดได้ถ้าโพสต์ถี่หรือซ้ำ

---

## 4. Threads API (v1.0, `graph.threads.com`)

### 4.1 สรุป

Threads API แยกจาก Graph API: มี **Threads App ID/Secret** ของตัวเอง (แอปเดียวมี 2 ชุด ID), OAuth window ของตัวเอง (`threads.com/oauth/authorize`) และ host `graph.threads.com/v1.0` · publishing ใช้ 2 ขั้น (container แล้ว `threads_publish`) เหมือน IG แต่รองรับ **text-only post**, carousel (2–20 ชิ้น), image, video, reply, quote, repost, poll, ghost post และ cross-share ไป IG Story · ไม่มี edit, ไม่มี scheduling และไม่มี binary upload (ต้องใช้ public URL)

### 4.2 ตารางความสามารถ

| Capability | Status | Notes | Source |
| --- | --- | --- | --- |
| OAuth connection (flow, scopes) | SUPPORTED | `GET https://threads.com/oauth/authorize?client_id={THREADS_APP_ID}&redirect_uri&scope=threads_basic,threads_content_publish,...&response_type=code&state` แล้ว `POST https://graph.threads.com/oauth/access_token` (`grant_type=authorization_code`, `redirect_uri` ต้องตรงทุกตัวอักษร) · code ใช้ได้ 1 ชั่วโมงครั้งเดียว ต้องตัด `#_` ท้าย URL ออก · scopes: `threads_basic` (required), `threads_content_publish`, `threads_manage_replies`, `threads_read_replies`, `threads_manage_insights`, `threads_delete` และอื่น ๆ (`threads_keyword_search`, `threads_manage_mentions`, `threads_location_tagging`, `threads_profile_discovery`, `threads_share_to_instagram`) · `user_id` ใน response เป็น JSON number ที่อาจเกิน 2^53 | https://developers.facebook.com/documentation/threads/get-started/get-access-tokens-and-permissions , https://developers.facebook.com/documentation/threads/get-started/create-an-app |
| Token refresh | SUPPORTED | `GET graph.threads.com/refresh_access_token?grant_type=th_refresh_token&access_token=...` ได้เมื่อ token อายุอย่างน้อย 24h และยังไม่หมดอายุ ได้อายุใหม่ 60 วัน · ต้องมี `threads_basic` | https://developers.facebook.com/documentation/threads/get-started/long-lived-tokens |
| Token expiration | SUPPORTED | short-lived 1h แลกเป็น long-lived (`grant_type=th_exchange_token`) ได้ 60 วัน · **permission grant อยู่ได้ 90 วัน** และการ refresh ต่ออายุ grant ได้เฉพาะผู้ใช้ที่เป็น **public profile** · ผู้ใช้ private ต้อง re-consent ทุก 90 วัน | https://developers.facebook.com/documentation/threads/get-started/long-lived-tokens , https://developers.facebook.com/documentation/threads/get-started |
| Account validation | SUPPORTED | `GET /me?fields=id,username,name,threads_profile_picture_url,threads_biography,is_verified` · ตรวจ scope และ `expires_at`/`data_access_expires_at` ด้วย `GET /debug_token?input_token=...&access_token=TH\|{app-id}\|{app-secret}` (app token ใช้ได้ตั้งแต่ 2026-08-18) | https://developers.facebook.com/documentation/threads/reference/user , https://developers.facebook.com/documentation/threads/troubleshooting/debug-access-token |
| Text publishing | SUPPORTED | `POST /{threads-user-id}/threads` (`media_type=TEXT`, `text` ไม่เกิน 500 ตัวอักษร, emoji นับตามจำนวน UTF-8 bytes) แล้ว `POST /{threads-user-id}/threads_publish` (`creation_id`) · หรือใช้ `auto_publish_text=true` เพื่อ publish ในขั้นเดียว (เฉพาะ text) · link ไม่เกิน 5 (เกินจะได้ `THREADS_API__LINK_LIMIT_EXCEEDED`) · `text_attachment` ยาวได้ถึง 10,000 ตัวอักษร | https://developers.facebook.com/documentation/threads/posts , https://developers.facebook.com/documentation/threads/reference/publishing , https://developers.facebook.com/documentation/threads/create-posts/text-attachments |
| Image publishing | SUPPORTED | `media_type=IMAGE` + `image_url` (public) แล้วรอประมาณ 30s ก่อน publish | https://developers.facebook.com/documentation/threads/posts |
| Video publishing | SUPPORTED | `media_type=VIDEO` + `video_url` (public) · poll `GET /{container-id}?fields=status,error_message` | https://developers.facebook.com/documentation/threads/posts , https://developers.facebook.com/documentation/threads/troubleshooting |
| Carousel / multi-image | SUPPORTED | สร้าง item ด้วย `is_carousel_item=true` แล้วสร้าง `media_type=CAROUSEL&children=...` (**2–20** ชิ้น, image/video ผสมได้) แล้ว publish · นับเป็น 1 โพสต์ | https://developers.facebook.com/documentation/threads/posts |
| Reels / short video | NOT_SUPPORTED | Threads ไม่มี surface แบบ Reels · วิดีโอเป็นโพสต์ `VIDEO` ปกติ (ไม่เกิน 5 นาที) | https://developers.facebook.com/documentation/threads/overview |
| Stories | PARTIAL | ไม่มี Threads stories · มีแค่ cross-share ไป **Instagram Story** ด้วย `crossreshare_to_ig=true` (ต้องมี `threads_share_to_instagram`) และอ่านผลได้จาก `crossreshare_to_ig_status` (`SUCCESS`/`FAILED`) · ghost post (text หายใน 24h) ใช้ `is_ghost_post=true` | https://developers.facebook.com/documentation/threads/create-posts/share-to-ig-stories , https://developers.facebook.com/documentation/threads/create-posts/ghost-posts |
| First comment | SUPPORTED | ใช้ reply ของตัวเอง: `POST /me/threads` (`media_type=TEXT`, `text`, `reply_to_id={post-id}`) แล้ว `threads_publish` · ต้องมี `threads_manage_replies` และ `threads_content_publish` · เป็นเจ้าของ root post จึง reply ได้ · จำกัด 1,000 replies/24h | https://developers.facebook.com/documentation/threads/retrieve-and-manage-replies/create-replies , https://developers.facebook.com/documentation/threads/overview |
| Analytics / insights | SUPPORTED | Media: `GET /{threads-media-id}/insights?metric=views,likes,replies,reposts,quotes,shares` · User: `GET /{threads-user-id}/threads_insights?metric=views,likes,replies,reposts,quotes,clicks,followers_count,follower_demographics` · ต้องมี `threads_manage_insights` · `since`/`until` ใช้ได้ตั้งแต่ timestamp `1712991600` · `follower_demographics` ต้องมี 100 followers ขึ้นไป | https://developers.facebook.com/documentation/threads/insights |
| Post deletion | SUPPORTED | `DELETE /{threads-media-id}` → `{"success":true,"deleted_id":...}` · ต้องมี `threads_delete` · **100 deletes/24h** | https://developers.facebook.com/documentation/threads/posts/delete-posts |
| Post editing | NOT_SUPPORTED | reference ของ publishing มีแค่ create, publish, status, repost และ delete ไม่มี update | https://developers.facebook.com/documentation/threads/reference/publishing |
| Rate limits | SUPPORTED | posts **250**/24h · replies **1,000**/24h · deletes **100**/24h · location search **500**/24h (ดูได้จาก `GET /{id}/threads_publishing_limit`) · API calls `4800 × Number of Impressions` ต่อ 24h (impressions ขั้นต่ำนับเป็น 10) พร้อมเพดาน CPU และ total time | https://developers.facebook.com/documentation/threads/overview |
| API pricing | SUPPORTED (free) | ไม่มีราคาในเอกสาร Threads (§1.5) | https://developers.facebook.com/terms/ |
| App review / audit | SUPPORTED (required for non-testers) | ถ้า `threads_content_publish` ยังไม่มี advanced access จะ *only post on behalf of Threads testers* · ผู้ใช้ทั่วไปต้องผ่าน App Review และแอปต้อง published · screencast ต้องแสดง flow ตั้งแต่ link account ไปจนถึงโพสต์ที่ขึ้นใน native Threads app · permission นี้ *in a consumer app is strictly prohibited* | https://developers.facebook.com/documentation/threads/posts , https://developers.facebook.com/documentation/threads/get-started , https://developers.facebook.com/documentation/development/permissions |
| Media requirements | SUPPORTED | ดู §4.3 · **ต้องเป็น public URL** ไม่มี binary upload | https://developers.facebook.com/documentation/threads/get-started |
| Native scheduling | NOT_SUPPORTED | ไม่มีพารามิเตอร์ scheduling ใน `POST /threads` และเอกสารแนะนำให้แอปคุม rate limit เองถ้ามีการตั้งเวลาโพสต์ · container หมดอายุใน 24h | https://developers.facebook.com/documentation/threads/reference/publishing , https://developers.facebook.com/documentation/threads/overview |

**ข้อมูลเพิ่มเติม**

- **Business/account type:** บัญชี Threads ทั่วไป (ไม่ต้องเป็น professional) แต่ permission อนุญาตให้ใช้กับ *business app* เท่านั้น — https://developers.facebook.com/documentation/development/permissions
- **Sandbox/test mode:** ไม่มี · Threads Tester (invite จาก App roles และยอมรับใน Account Settings > Website permissions) ใช้ทุก permission ได้ทันที · โพสต์เป็นของจริงและสาธารณะ — https://developers.facebook.com/documentation/threads/get-started
- **Webhooks:** topics `replies`, `delete`, `mentions`, `publish` · ต้องเป็นแอปที่ published หรือ Live, permission ต้องมี advanced access (*If the app permissions do not have advanced access, the app does not receive webhook notifications*) และ **business ต้อง verified** · webhook `publish` ใช้ยืนยันการโพสต์แบบ async ได้ — https://developers.facebook.com/documentation/threads/webhooks

### 4.3 Media requirements

| ประเภท | สเปก | Source |
| --- | --- | --- |
| Image | JPEG และ PNG · ไม่เกิน **8MB** · aspect ไม่เกิน 10:1 · กว้างอย่างน้อย 320 · ใหญ่กว่า 4096x4096 จะถูก scale ลง · sRGB | https://developers.facebook.com/documentation/threads/overview |
| Video | MOV/MP4 ไม่มี edit list, moov atom อยู่ต้นไฟล์ · HEVC/H.264, closed GOP, 4:2:0 · 23–60fps · กว้างสูงสุด 1920 · aspect 0.01:1–10:1 · VBR ไม่เกิน 100Mbps · AAC 48kHz 128kbps · **ยาวไม่เกิน 300 วินาที** · **ไม่เกิน 1GB** | https://developers.facebook.com/documentation/threads/overview |
| Text | 500 ตัวอักษร (emoji นับตาม UTF-8 bytes) · link ไม่เกิน 5 · topic tag 1 ต่อโพสต์ (1–50 ตัวอักษร ห้ามมี `.` และ `&`) · `alt_text` ไม่เกิน 1,000 ตัวอักษร | https://developers.facebook.com/documentation/threads/posts , https://developers.facebook.com/documentation/threads/reference/publishing |
| Pull vs upload | **Pull เท่านั้น** (*Threads will download media ... publicly accessible server at the time of the attempt*) | https://developers.facebook.com/documentation/threads/get-started |

### 4.4 Rate limits

ดูในตาราง §4.2 · ใช้ `GET /{threads-user-id}/threads_publishing_limit?fields=quota_usage,config,reply_quota_usage,reply_config,delete_quota_usage,delete_config` ตรวจก่อน publish — https://developers.facebook.com/documentation/threads/troubleshooting

### 4.5 Pricing

ไม่มีค่าใช้จ่ายที่ประกาศไว้ ดู §1.5 · *(secondary, non-official)* https://postgate.studio/blog/threads-api และ https://blog.lots.social/threads-api-free-access-posting-limits-app-review ยืนยันว่าฟรี

### 4.6 App review

- สร้างแอปด้วย use case **Access the Threads API** · `threads_basic` เป็น required · เพิ่ม `threads_content_publish`, `threads_manage_replies`, `threads_manage_insights`, `threads_delete`, `threads_read_replies` ตามที่ใช้ · ตั้ง Redirect URI, Deauthorize URL และ Data Deletion URL · ถ้าเป็น Tech Provider ต้องทำ **Prepare and submit for App Review** แล้ว Publish — https://developers.facebook.com/documentation/threads/get-started/create-an-app
- Threads permission รวมอยู่ในข้อกำหนด Business Verification สำหรับ advanced access (§1.3)

### 4.7 Test/sandbox strategy

1. ใช้บัญชี Threads สำหรับ QA (ตั้ง private ได้ แต่ grant จะต่ออายุไม่ได้หลัง 90 วัน และ webhook reply/mention ไม่ทำงานกับบัญชี private) แล้ว invite เป็น Threads Tester
2. **Dry-run:** สร้าง container (โดยไม่ใช้ `auto_publish_text`) แล้ว poll `status` จนได้ `FINISHED` โดยไม่เรียก `threads_publish` container จะหมดอายุเองใน 24h
3. ทดสอบ publish จริงด้วย **ghost post** (`is_ghost_post=true`, text-only, ถูก archive อัตโนมัติใน 24h) เพื่อลดผลกระทบ หรือ publish แล้ว `DELETE` ทันที (นับใน quota 100 deletes)
4. จำกัด reach ระหว่างทดสอบด้วย `reply_control=mentioned_only` และ `allowlisted_country_codes` (geo-gating)

### 4.8 Risks

- Permission grant 90 วันสำหรับผู้ใช้ private ทำให้ต้องมี UI เตือนให้ reconnect
- Threads App ID/Secret แยกจาก Meta App ID ต้องเก็บแยกใน config
- `user_id` เป็น int ขนาดใหญ่ใน JSON ฝั่ง Go ต้อง decode ด้วย `json.Number` หรือ `UseNumber()` เพื่อกันความแม่นยำหาย
- ฝั่ง Go ต้องนับความยาว text เป็น UTF-8 bytes สำหรับ emoji ตามที่เอกสารระบุ (ไม่ใช่นับ rune)
- ไม่มี binary upload จึงต้องพึ่ง public media hosting เต็มรูปแบบ

---

## 5. Implementation notes for the Go provider adapter

### 5.1 โครงสร้างร่วม

- **Version pinning:** ตั้ง `graphVersion = "v27.0"` และ `threadsVersion = "v1.0"` เป็น config ต่อ provider เพราะ Graph API มี lifecycle ประมาณ 2 ปีต่อ version (v25.0 ใช้ได้ถึง 2028-07-29) — https://developers.facebook.com/documentation/development/graph-api/changelog
- **Credentials ต่อ tenant:** `meta_app_id`, `meta_app_secret`, `ig_app_id`, `ig_app_secret` (สำหรับ IG Login), `threads_app_id`, `threads_app_secret`, `unified_config_id` · เก็บ token เป็น variable-length (*Use a variable-length data type without a specific maximum size*) และเก็บ `client_business_id`, `config_id`, IG account IDs คู่กับ SUAT — https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-unified-login/authentication
- **appsecret_proof:** BISU token API *requires* `appsecret_proof` (HMAC-SHA256 ของ access token โดยใช้ app secret) แนะนำให้ส่งใน call ฝั่ง server ทุกครั้ง (ข้อกำหนดของ endpoint อื่นนอกจากนี้ **UNVERIFIED**) — https://developers.facebook.com/documentation/facebook-login/facebook-login-for-business
- **JSON:** decode ด้วย `decoder.UseNumber()` เพราะ Threads `user_id` อาจเกิน 2^53 — https://developers.facebook.com/documentation/threads/get-started/get-access-tokens-and-permissions
- **Rate-limit telemetry:** parse header `X-App-Usage` และ `X-Business-Use-Case-Usage` (`call_count`, `total_cputime`, `total_time`, `estimated_time_to_regain_access`) แล้วหยุดเรียกเมื่อใกล้ 100 · ถ้าได้ error `4`, `17`, `32`, `613`, `80001`, `80002` ให้ backoff ไม่ใช่ retry ทันที (*Continuing to make calls will continue to increase your call count*) — https://developers.facebook.com/docs/graph-api/overview/rate-limiting/
- **Quota guard ก่อน publish:** IG `GET /{ig-id}/content_publishing_limit?fields=config,quota_usage` · Threads `GET /{id}/threads_publishing_limit?fields=quota_usage,config` · FB Reels นับเองที่ 30/24h (นับต่อ Page ไว้ก่อนเพื่อความปลอดภัย เพราะเอกสารไม่ระบุขอบเขต)
- **Media staging:** ให้ object storage ของ Dream Social ออก **HTTPS public (หรือ pre-signed) URL เป็น ASCII ล้วน** อายุอย่างน้อย 1 ชั่วโมง (เผื่อ poll 5 นาที และ retry) · ต้องไม่บล็อก `facebookexternalhit/1.1` ใน robots.txt · ห้ามใช้ URL fbcdn · ตรวจสเปกฝั่งเราก่อนส่ง (IG ต้องเป็น JPEG, 4:5–1.91:1, ไม่เกิน 8MB และอื่น ๆ)
- **Idempotency key:** ไม่พบพารามิเตอร์ idempotency key ใน FB feed, IG media หรือ Threads endpoint (**UNVERIFIED** ว่าไม่มีแบบ undocumented) ต้องทำ reconciliation เองตาม §5.5

### 5.2 Facebook Pages: ลำดับ endpoint

```text
# Connect
GET  https://www.facebook.com/v27.0/dialog/oauth?client_id&redirect_uri&state&scope=pages_show_list,pages_read_engagement,pages_manage_posts,pages_manage_engagement,read_insights,pages_manage_metadata
     (หรือ FLB: &config_id=...&response_type=code&override_default_response_type=true)
GET  /v27.0/oauth/access_token?client_id&redirect_uri&client_secret&code          -> user token
GET  /v27.0/oauth/access_token?grant_type=fb_exchange_token&client_id&client_secret&fb_exchange_token -> long-lived user token
GET  /v27.0/me/accounts?fields=id,name,access_token,tasks                        -> long-lived Page token, check CREATE_CONTENT
POST /v27.0/{page-id}/subscribed_apps?subscribed_fields=feed                     (optional webhook)

# Text / link
POST /v27.0/{page-id}/feed  message=...&link=...                                  -> {id: page_post_id}
# Single photo
POST /v27.0/{page-id}/photos url=https://...&caption=...                          -> {id, post_id}
# Multi-photo
POST /v27.0/{page-id}/photos url=...&published=false   (xN, +temporary=true if scheduled) -> {id}
POST /v27.0/{page-id}/feed  message=...&attached_media[0]={"media_fbid":".."}&...  -> {id}
# Scheduled (native)
POST /v27.0/{page-id}/feed  ...&published=false&scheduled_publish_time=<unix>   (+unpublished_content_type=SCHEDULED for multi-photo)
# Video
POST /v27.0/{app-id}/uploads?file_name&file_length&file_type=video/mp4           -> {id: upload:<sid>}
POST /v27.0/upload:<sid>   Header: Authorization: OAuth <token>, file_offset: 0, body=binary -> {h}
POST /v27.0/{page-id}/videos  title&description&fbuploader_video_file_chunk=<h>   -> {id: video_id}
# Reel
POST /v27.0/{page-id}/video_reels upload_phase=start                             -> {video_id, upload_url}
POST https://rupload.facebook.com/video-upload/v27.0/{video_id}  Authorization: OAuth <page token>; offset:0; file_size:N  (or file_url: https://...)
GET  /v27.0/{video_id}?fields=status                                             (poll uploading/processing)
POST /v27.0/{page-id}/video_reels video_id&upload_phase=finish&video_state=PUBLISHED&description=...  -> {success:true}
# Story
POST /v27.0/{page-id}/video_stories upload_phase=start -> rupload -> POST .../video_stories video_id&upload_phase=finish -> {success, post_id}
POST /v27.0/{page-id}/photos url=...&published=false -> POST /v27.0/{page-id}/photo_stories photo_id=... -> {success, post_id}
# First comment / edit / delete
POST   /v27.0/{page_post_id}/comments message=...
POST   /v27.0/{page_post_id} message=...      (เฉพาะโพสต์ที่แอปเราสร้าง)
DELETE /v27.0/{page_post_id}
```

Source: https://developers.facebook.com/documentation/pages-api/posts , https://developers.facebook.com/docs/graph-api/reference/page/photos/ , https://developers.facebook.com/documentation/video-api/guides/publishing , https://developers.facebook.com/documentation/video-api/guides/reels-publishing , https://developers.facebook.com/documentation/video-api/page-stories-api , https://developers.facebook.com/documentation/pages-api/comments-mentions

**Status polling (FB video, reel, story):** `GET /{video-id}?fields=status` คืน `video_status` (`uploading`, `processing`, `ready`, `upload_complete`, `upload_failed`, `expired`, `error`) และ `uploading_phase.bytes_transfered` (ใช้เป็น `offset` เมื่อ resume) และ `publishing_phase.publish_status` (`draft`, `scheduled`, `published`, `error`) — https://developers.facebook.com/documentation/video-api/guides/reels-publishing

### 5.3 Instagram: ลำดับ endpoint (Unified/FB Login: `graph.facebook.com` · IG Login: `graph.instagram.com`)

```text
# Connect (Unified)
GET  https://www.facebook.com/dialog/oauth?client_id={META_APP_ID}&config_id={CONFIG_ID}&redirect_uri&response_type=code&prompt=login&state
GET  /v27.0/oauth/access_token?client_id&client_secret&code                      -> SUAT
GET  /v27.0/me?fields=client_business_id
GET  /v27.0/me/assigned_instagram_accounts?fields=id,username                     -> IG IDs (one token covers all)
# Connect (IG Login)
GET  https://www.instagram.com/oauth/authorize?client_id={IG_APP_ID}&redirect_uri&response_type=code&scope=instagram_business_basic,instagram_business_content_publish,instagram_business_manage_comments,instagram_business_manage_insights&state
POST https://api.instagram.com/oauth/access_token client_id,client_secret,grant_type=authorization_code,redirect_uri,code  -> short-lived + user_id
GET  https://graph.instagram.com/access_token?grant_type=ig_exchange_token&client_secret&access_token  -> 60d
GET  https://graph.instagram.com/refresh_access_token?grant_type=ig_refresh_token&access_token          (cron, >=24h old)

# Pre-flight
GET  /v27.0/{ig-id}/content_publishing_limit?fields=config,quota_usage
# Image
POST /v27.0/{ig-id}/media image_url&caption&alt_text                             -> {id: container}
# Reel / video story (URL pull)
POST /v27.0/{ig-id}/media media_type=REELS|STORIES&video_url&caption&share_to_feed  -> {id}
# Reel / story / carousel-video (resumable, FLB only)
POST /v27.0/{ig-id}/media media_type=REELS|STORIES|VIDEO&upload_type=resumable[&is_carousel_item=true] -> {id, uri}
POST https://rupload.facebook.com/ig-api-upload/v27.0/{container}  Authorization: OAuth <token>; offset:0; file_size:N; body   (or file_url:)
# Carousel
POST /v27.0/{ig-id}/media is_carousel_item=true&image_url=...   (x2..20)         -> child ids
POST /v27.0/{ig-id}/media media_type=CAROUSEL&children=c1,c2,..&caption           -> {id}
# Poll every container until FINISHED
GET  /v27.0/{container}?fields=status_code,status[,video_status]                  -> IN_PROGRESS|FINISHED|ERROR|EXPIRED|PUBLISHED
# Publish
POST /v27.0/{ig-id}/media_publish creation_id={container}                        -> {id: ig_media_id[, config_issue]}
# Post-publish
GET  /v27.0/{ig_media_id}?fields=id,permalink,media_product_type,timestamp
POST /v27.0/{ig_media_id}/comments message=...                                   (first comment)
DELETE /v27.0/{ig_media_id}                                                       (FB Login + instagram_manage_contents)
```

Source: https://developers.facebook.com/documentation/instagram-platform/content-publishing , https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/media , https://developers.facebook.com/documentation/instagram-platform/content-publishing/resumable-uploads , https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-container

**Polling policy:** เอกสารแนะนำ *once per minute, for no more than 5 minutes* (IG และ Threads) ถ้าจะ poll ถี่กว่านี้เพื่อ UX ให้ใช้ exponential backoff (เช่น 2s, 4s, 8s ... และไม่เกิน 60s) แล้วตัดที่ 5 นาทีตามเอกสาร ระยะที่ถี่กว่าเอกสารแนะนำเป็นการตัดสินใจของเราเอง (**UNVERIFIED** ว่า Meta จะ throttle หรือไม่) · `ERROR` ให้อ่าน `status` (error subcode) · `EXPIRED` ให้สร้าง container ใหม่ · error `9007/2207027` แปลว่ายังไม่พร้อม ให้ poll ต่อ

**IG error triage (จาก error codes reference):** retry ได้: `2207001`, `2207003` (download timeout), `2207008` (*Try again 1–2 times in the next 30 seconds to 2 minutes*, ถ้ายังไม่ได้ให้สร้าง container ใหม่), `2207032`, `2207053` (สร้าง container ใหม่) · ต้องให้ผู้ใช้แก้: `2207004` (ใหญ่เกิน 8MB), `2207005` (format), `2207009` (aspect), `2207010` (caption ยาวเกิน), `2207026` (video format), `2207050` (บัญชีถูกจำกัด), `2207052` (ดึง URL ไม่ได้) · หยุดและรอ: `2207042` (quota), `2207051` (spam) · ใช้ field `is_transient` ใน error ประกอบ — https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/error-codes

### 5.4 Threads: ลำดับ endpoint (`https://graph.threads.com`)

```text
GET  https://threads.com/oauth/authorize?client_id={THREADS_APP_ID}&redirect_uri&scope=threads_basic,threads_content_publish,threads_manage_replies,threads_manage_insights,threads_delete,threads_read_replies&response_type=code&state
POST /oauth/access_token client_id,client_secret,grant_type=authorization_code,redirect_uri,code -> short-lived + user_id
GET  /access_token?grant_type=th_exchange_token&client_secret&access_token          -> 60d
GET  /refresh_access_token?grant_type=th_refresh_token&access_token                 (cron, >=24h old)
GET  /v1.0/me?fields=id,username
GET  /v1.0/{uid}/threads_publishing_limit?fields=quota_usage,config

POST /v1.0/{uid}/threads media_type=TEXT|IMAGE|VIDEO&text&image_url|video_url[&link_attachment&alt_text&topic_tag&reply_control] -> {id: container}
  (carousel: items with is_carousel_item=true, then media_type=CAROUSEL&children=...)
wait ~30s, then GET /v1.0/{container}?fields=status,error_message until FINISHED
POST /v1.0/{uid}/threads_publish creation_id={container}                         -> {id: threads_media_id}
GET  /v1.0/{threads_media_id}?fields=id,permalink,timestamp,shortcode
POST /v1.0/me/threads media_type=TEXT&text&reply_to_id={threads_media_id} -> publish (first comment)
DELETE /v1.0/{threads_media_id}
```

Source: https://developers.facebook.com/documentation/threads/posts , https://developers.facebook.com/documentation/threads/troubleshooting , https://developers.facebook.com/documentation/threads/retrieve-and-manage-replies/create-replies , https://developers.facebook.com/documentation/threads/posts/delete-posts

### 5.5 Reconciliation หลัง timeout (ตรวจว่าโพสต์ไปแล้วหรือยัง)

หลักการ: **persist identifier ทุกตัวที่ได้กลับมาก่อนเรียก publish step** (container ID, video ID, upload session ID) ใน DB พร้อม state ของ job แล้วค่อยเรียก publish ถ้า timeout หรือ connection หลุด ให้เข้า state `UNKNOWN` และ reconcile ก่อน retry ทุกครั้ง

| Platform / type | ID ที่รู้ก่อน publish | วิธีตรวจหลัง timeout | Retry ปลอดภัยหรือไม่ | Source |
| --- | --- | --- | --- | --- |
| **Threads** (ทุกประเภท) | container ID | `GET /{container}?fields=status` ถ้าได้ `PUBLISHED` ให้เรียก `threads_publish` ซ้ำด้วย `creation_id` เดิม เพราะ *doesn't publish it again. Instead, it returns the ID of the existing post* | **ปลอดภัย** (มีเอกสารยืนยัน) | https://developers.facebook.com/documentation/threads/troubleshooting |
| **Instagram** (ทุกประเภท) | container ID | `GET /{container}?fields=status_code` ถ้าได้ `PUBLISHED` แปลว่าโพสต์แล้ว แต่ container ไม่คืน media ID ให้หาเพิ่มด้วย `GET /{ig-id}/media?fields=id,caption,timestamp,media_product_type&since=<publish_attempt_unix-60>` (story ใช้ `GET /{ig-id}/stories`) แล้ว match caption hash และ timestamp ที่ใกล้ที่สุด · ถ้าได้ `FINISHED` แปลว่ายังไม่ได้โพสต์ publish ซ้ำได้ | ห้ามเรียก `media_publish` ซ้ำเมื่อสถานะเป็น `PUBLISHED` · พฤติกรรมเมื่อเรียกซ้ำ **UNVERIFIED** สำหรับ IG (เอกสารพูดถึงแค่ Threads) | https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-container , https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/media |
| **FB Reel / Video story** | `video_id` (ได้ตั้งแต่ `upload_phase=start`) | `GET /{video_id}?fields=status` แล้วดู `publishing_phase.publish_status` ถ้าเป็น `published` แปลว่าสำเร็จ ถ้าเป็น `draft` หรือ `not_started` ให้เรียก finish ซ้ำ · reel ดูเพิ่มได้ที่ `GET /{page-id}/video_reels?since=` | ปลอดภัยถ้าตรวจ status ก่อน | https://developers.facebook.com/documentation/video-api/guides/reels-publishing , https://developers.facebook.com/documentation/video-api/page-stories-api |
| **FB Video (`/videos`)** | upload handle `h` (ยังไม่มี video ID จนกว่าจะได้ response) | `GET /{page-id}/videos` (ไม่มี operation ให้อ่านบน `/page/videos` ตาม reference ให้ใช้ `/{page-id}/feed?fields=id,created_time,message,application,attachments` แทน) แล้ว match ตาม `application.id` เท่ากับ app ของเรา, `created_time` อยู่ในช่วงเวลาที่ลองโพสต์ และ description hash | ไม่ปลอดภัย ต้อง reconcile ก่อน | https://developers.facebook.com/docs/graph-api/reference/page/feed/ , https://developers.facebook.com/docs/graph-api/reference/page/videos/ |
| **FB feed post / photo / multi-photo** | ไม่มี (ID ได้มาพร้อม response) · multi-photo รู้ `media_fbid` ของ child ล่วงหน้า | `GET /{page-id}/feed?fields=id,created_time,message,application,is_published&since=<attempt-60s>&limit=25` แล้ว match `application.id` (*Information about the app that published this post*), message hash และเวลา · scheduled post ดูที่ `/{page-id}/scheduled_posts` | ไม่ปลอดภัย ต้อง reconcile ก่อน (ไม่พบ idempotency key) | https://developers.facebook.com/docs/graph-api/reference/page/feed/ |

- เก็บ `sha256(normalized_caption)` และ `attempt_started_at` ใน job ทุกครั้ง เพื่อใช้ match ข้างต้น
- ถ้า reconcile ไม่เจอหลังผ่านไป 5 นาทีหรือมากกว่า ให้ถือว่า **not published** และ retry ได้ แต่ IG ต้องสร้าง container ใหม่ถ้าเกิน 24h หรือได้ `EXPIRED` · ให้ผู้ใช้ยืนยันก่อน retry ในกรณีที่ยังสงสัย
- IG `media_publish` อาจคืน `config_issue` แปลว่าโพสต์สำเร็จแต่ caption หรือ tag หาย ให้บันทึกเป็น `PUBLISHED_WITH_WARNINGS` และห้าม retry เพราะจะได้โพสต์ซ้ำ
- Webhook ที่ช่วยยืนยันได้: Threads `publish` topic · FB Page `feed` (มี `post_id`, `verb=add`) · IG ไม่มี publish webhook

### 5.6 Token lifecycle jobs

- **IG Login และ Threads:** cron refresh token ที่อายุเกิน 24h และหมดอายุใน 7–10 วัน (ค่าที่เลือกเอง) · ถ้า refresh fail ให้ตั้งสถานะบัญชีเป็น `NEEDS_RECONNECT` · Threads ผู้ใช้ private ต้อง re-consent ทุก 90 วันแม้จะ refresh token แล้ว
- **FB Page token:** ไม่หมดอายุตามเวลา แต่ invalidate ได้ (เปลี่ยนรหัสผ่าน, เอา app ออก, เสีย role) ให้ตรวจด้วย `debug_token` รายวันและตอนได้ error `190`
- **Unified SUAT:** ตามที่ตั้งใน configuration ถ้าได้ token error *stop retrying and ask your client to connect again* — https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-unified-login/authentication
- **Inactive app guard:** ต้องมี API activity อย่างน้อยหนึ่งครั้งภายใน 90 วันต่อแอป (§1.3)

---

## 6. รายการที่ยัง UNVERIFIED และต้องตรวจต่อ

1. ระยะเวลา Business Verification: หน้า Help Center https://www.facebook.com/business/help/1095661473946872 ดึงเนื้อหาไม่ได้ ต้องเปิดดูด้วย browser
2. ขนาดไฟล์และความยาวสูงสุดของ FB `/videos` (non-reel): reference ไม่ระบุ
3. IG publishing quota จริง (50 หรือ 100): อ่าน `config.quota_total` จากบัญชีทดสอบ
4. FB `DELETE /{page_post_id}` ที่ reference เขียนว่า *only select developers*: ทดสอบกับแอปจริง
5. FB scheduling window (30 หรือ 75 วัน): ทดสอบด้วย `scheduled_publish_time` ที่ +31 และ +74 วัน
6. IG `media_publish` เมื่อเรียกซ้ำด้วย `creation_id` ที่ `PUBLISHED` แล้ว: ห้ามพึ่งพฤติกรรมนี้จนกว่าจะทดสอบ
7. IG carousel video item spec และขีดจำกัดที่ขัดกัน (error 2207028 เขียน 10 แต่ guide เขียน 20)
8. IG Login กับการ publish Stories สำหรับ Creator account
9. Unified Login กับ `DELETE /{ig-media-id}` (reference ระบุแค่ Facebook Login)
10. Business app มี Development/Live mode toggle หรือไม่ (Pages overview บอกว่า *Business apps ... do not have app modes*)
11. ข้อกำหนด identity verification (Persona) ใช้กับ publishing permission ด้วยหรือไม่

## 7. แหล่งข้อมูลทางการที่ใช้ (fetched 2026-12-21)

- Index: https://developers.facebook.com/llms.txt , https://developers.facebook.com/documentation/pages-api/llms.txt , https://developers.facebook.com/documentation/instagram-platform/llms.txt , https://developers.facebook.com/documentation/threads/llms.txt , https://developers.facebook.com/documentation/development/llms.txt , https://developers.facebook.com/documentation/facebook-login/llms.txt
- Pages: https://developers.facebook.com/documentation/pages-api/overview , https://developers.facebook.com/documentation/pages-api/create-an-app , https://developers.facebook.com/documentation/pages-api/getting-started , https://developers.facebook.com/documentation/pages-api/posts , https://developers.facebook.com/documentation/pages-api/comments-mentions , https://developers.facebook.com/documentation/pages-api/platforminsights/page , https://developers.facebook.com/documentation/pages-api/platforminsights/page/deprecated-metrics , https://developers.facebook.com/documentation/pages-api/webhooks-for-pages , https://developers.facebook.com/documentation/pages-api/changelog , https://developers.facebook.com/docs/graph-api/reference/page/feed/ , https://developers.facebook.com/docs/graph-api/reference/page/photos/ , https://developers.facebook.com/docs/graph-api/reference/page/videos/ , https://developers.facebook.com/docs/graph-api/reference/page-post/ , https://developers.facebook.com/docs/graph-api/reference/insights/ , https://developers.facebook.com/docs/graph-api/overview/rate-limiting/
- Video: https://developers.facebook.com/documentation/video-api/overview , https://developers.facebook.com/documentation/video-api/reference , https://developers.facebook.com/documentation/video-api/guides/publishing , https://developers.facebook.com/documentation/video-api/guides/reels-publishing , https://developers.facebook.com/documentation/video-api/page-stories-api
- Instagram: https://developers.facebook.com/documentation/instagram-platform/overview , https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-unified-login (+ /get-started, /authentication, /permissions, /migration, /eligibility-and-troubleshooting) , https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-instagram-login (+ /business-login, /get-started, /migration-guide) , https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-facebook-login (+ /get-started) , https://developers.facebook.com/documentation/instagram-platform/content-publishing , https://developers.facebook.com/documentation/instagram-platform/content-publishing/resumable-uploads , https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/media , https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/media_publish , https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/content_publishing_limit , https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-container , https://developers.facebook.com/documentation/instagram-platform/reference/instagram-media , https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-media/comments , https://developers.facebook.com/documentation/instagram-platform/insights , https://developers.facebook.com/documentation/instagram-platform/reference/instagram-media/insights , https://developers.facebook.com/documentation/instagram-platform/api-reference/instagram-user/insights , https://developers.facebook.com/documentation/instagram-platform/webhooks/setup , https://developers.facebook.com/documentation/instagram-platform/webhooks/fields , https://developers.facebook.com/documentation/instagram-platform/app-review , https://developers.facebook.com/documentation/instagram-platform/create-an-instagram-app , https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/error-codes , https://developers.facebook.com/documentation/instagram-platform/reference/refresh_access_token , https://developers.facebook.com/documentation/instagram-platform/reference/access_token , https://developers.facebook.com/documentation/instagram-platform/changelog
- Threads: https://developers.facebook.com/documentation/threads/overview , https://developers.facebook.com/documentation/threads/get-started , https://developers.facebook.com/documentation/threads/get-started/create-an-app , https://developers.facebook.com/documentation/threads/get-started/get-access-tokens-and-permissions , https://developers.facebook.com/documentation/threads/get-started/long-lived-tokens , https://developers.facebook.com/documentation/threads/posts , https://developers.facebook.com/documentation/threads/reference/publishing , https://developers.facebook.com/documentation/threads/reference/user , https://developers.facebook.com/documentation/threads/retrieve-and-manage-replies/create-replies , https://developers.facebook.com/documentation/threads/posts/delete-posts , https://developers.facebook.com/documentation/threads/insights , https://developers.facebook.com/documentation/threads/webhooks , https://developers.facebook.com/documentation/threads/troubleshooting , https://developers.facebook.com/documentation/threads/troubleshooting/debug-access-token , https://developers.facebook.com/documentation/threads/create-posts/ghost-posts , https://developers.facebook.com/documentation/threads/create-posts/share-to-ig-stories , https://developers.facebook.com/documentation/threads/changelog
- Platform: https://developers.facebook.com/documentation/development/graph-api/changelog , https://developers.facebook.com/documentation/development/graph-api/changelog/version27.0 , https://developers.facebook.com/documentation/development/graph-api/overview/access-levels , https://developers.facebook.com/documentation/development/release/business-verification , https://developers.facebook.com/documentation/development/release/access-verification , https://developers.facebook.com/documentation/development/build-and-test/app-modes , https://developers.facebook.com/documentation/development/build-and-test/app-roles , https://developers.facebook.com/documentation/development/build-and-test/test-users , https://developers.facebook.com/documentation/development/build-and-test/test-pages , https://developers.facebook.com/documentation/development/maintaining-data-access , https://developers.facebook.com/documentation/development/permissions , https://developers.facebook.com/documentation/resp-plat-initiatives/individual-processes/app-review , https://developers.facebook.com/documentation/resp-plat-initiatives/individual-processes/app-review/submission-guide , https://developers.facebook.com/documentation/facebook-login/facebook-login-for-business , https://developers.facebook.com/documentation/facebook-login/guides/access-tokens , https://developers.facebook.com/documentation/facebook-login/guides/access-tokens/get-long-lived , https://developers.facebook.com/documentation/facebook-login/auth-vs-data , https://developers.facebook.com/documentation/facebook-login/guides/advanced/manual-flow , https://developers.facebook.com/documentation/facebook-login/guides/test/data-access , https://developers.facebook.com/terms/
- *(secondary, non-official, ใช้ยืนยันเรื่องราคาเท่านั้น)* https://thirdwatch.dev/blog/instagram-api , https://pipefetch.com/guides/instagram-api-pricing , https://postgate.studio/blog/threads-api , https://blog.lots.social/threads-api-free-access-posting-limits-app-review
