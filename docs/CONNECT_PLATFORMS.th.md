# เชื่อมต่อแพลตฟอร์มโซเชียลของคุณ

[English](CONNECT_PLATFORMS.md) · ตรวจกับหน้าทางการเมื่อ **2026-12-23** แพลตฟอร์มเปลี่ยนหน้าจอและกฎบ่อย

Facebook, Instagram, Threads, X, TikTok, YouTube, LinkedIn, Pinterest และ Google Business ยอมให้โปรแกรมโพสต์ผ่าน **แอป** ที่คุณลงทะเบียนกับเขาเท่านั้น ลงทะเบียนครั้งเดียวต่อการติดตั้ง แล้วเชื่อมบัญชีได้หลายบัญชี ส่วน Bluesky, Mastodon, LINE และ [Instagram ผ่าน Buffer](#instagram-ผ่าน-buffer) ไม่ต้องมีแอปแบบนี้

**อ่านก่อน: ทำเองได้แค่ไหน**

| แพลตฟอร์ม | บัญชีของคุณเอง โดยไม่ต้องตรวจแอป | ต้องตรวจหรือขออนุมัติเมื่อ | ค่าใช้จ่ายที่แพลตฟอร์มระบุ |
|---|---|---|---|
| Facebook, Instagram | ได้ สำหรับคนที่มีบทบาทในแอปของคุณ | บัญชีของคนที่ไม่มีบทบาท | ไม่ได้ระบุ (ยังไม่ยืนยัน) |
| Threads | ได้ สำหรับบัญชีที่เพิ่มเป็นผู้ทดสอบ | คนอื่นทุกคน | ไม่ได้ระบุ (ยังไม่ยืนยัน) |
| X | ได้ | ไม่ต้อง | **เสียเงิน**: ซื้อเครดิต โพสต์ละ US$0.015 โพสต์ที่มีลิงก์ US$0.20 |
| YouTube | ได้ มีหน้าคำเตือนของ Google | เอาคำเตือนออก, ผู้ใช้เกิน 100 คน, ขอโควตาเพิ่ม | มีโควตาฟรีรายวัน |
| TikTok | **ได้แบบส่วนตัวเท่านั้น** โพสต์เห็นได้แค่คุณ | โพสต์สาธารณะต้องผ่าน audit ซึ่ง **ไม่รับเครื่องมือสำหรับบัญชีของตัวเองหรือทีม** | ไม่ได้ระบุ (ยังไม่ยืนยัน) |
| LinkedIn (เพจบริษัท) | **ไม่ได้** ต้องขอสิทธิ์และรอตรวจ | ให้เฉพาะบริษัทที่จดทะเบียน | ไม่ได้ระบุ (ยังไม่ยืนยัน) |
| Pinterest | **ได้แบบส่วนตัวเท่านั้น** พินจากสิทธิ์ทดลองเห็นได้แค่คุณ | พินสาธารณะต้องขอ "Standard access" (ส่งวิดีโอสาธิต) | ไม่ได้ระบุ (ยังไม่ยืนยัน) |
| Google Business | **ไม่ได้** ต้องขอสิทธิ์ใช้ API | ต้องมี Business Profile ที่ยืนยันแล้ว 60 วันและมีเว็บไซต์ | ไม่ได้ระบุ (ยังไม่ยืนยัน) |
| [Instagram ผ่าน Buffer](#instagram-ผ่าน-buffer) | ได้ ใช้บัญชี Buffer และ API key ของคุณเอง ไม่ต้องมีแอป Meta ไม่ต้องตรวจแอป | ไม่ต้อง | ตามแพ็กเกจ Buffer แบบ Free ได้ 3 ช่องและมีโควตาคำขอน้อย |

## สิ่งที่ต้องมีก่อน

- **ที่อยู่ https สาธารณะ** ของ Dream Social เช่น `https://social.example.com` (ค่า `APP_URL`) ถ้าใช้ `http://localhost` หลายแพลตฟอร์มจะไม่รับ และ Instagram กับ Threads จะดึงรูปของคุณไม่ได้ (เขาดาวน์โหลดรูปจากเซิร์ฟเวอร์ของคุณ)
- **ที่อยู่ callback** (หรือ redirect URI) คือที่อยู่ของคุณตามด้วย `/social-accounts/callback/<แพลตฟอร์ม>` Dream Social แสดงให้ในหน้าตั้งค่า คัดลอกให้ตรงทุกตัวอักษร
- **เว็บไซต์ที่มีนโยบายความเป็นส่วนตัว** และ **อีเมลธุรกิจ** หลายแพลตฟอร์มขอ
- คีย์เป็นความลับ วางใน Dream Social เท่านั้น ห้ามส่งทางแชตหรืออีเมล
- การโพสต์จริงยังปิดอยู่จนกว่าคุณจะเปิด (ดู [DEPLOYMENT.th.md](DEPLOYMENT.th.md))

## เชื่อมบัญชีที่สองของแพลตฟอร์มเดียวกัน

แพลตฟอร์มมักจำว่าในเบราว์เซอร์กำลังเข้าสู่ระบบด้วยบัญชีใด

| แพลตฟอร์ม | วิธีได้อีกบัญชี |
|---|---|
| Facebook, Instagram | เข้าสู่ระบบครั้งเดียวให้สิทธิ์ **หลายเพจพร้อมกัน** ได้ ติ๊กให้ครบ ถ้าเป็นอีกคน ให้คนนั้นเข้าสู่ระบบ โดยออกจาก facebook.com ก่อนหรือใช้หน้าต่างส่วนตัว |
| Google (YouTube, Business) | Google ถามให้เลือกบัญชี |
| Instagram ผ่าน Buffer | key เดียวแสดงช่อง Instagram ทุกช่องของบัญชี Buffer นั้น ถ้าเป็นบัญชี Buffer อื่น ให้สร้าง key ในบัญชีนั้นแล้วเชื่อมต่อด้วย key นั้น |
| TikTok | Dream Social ขอให้ TikTok แสดงหน้าอนุญาตใหม่ ถ้าไม่มีให้เลือกบัญชีอื่น ให้ออกจาก tiktok.com ก่อน (เอกสารไม่ได้ระบุ) |
| Threads, X, LinkedIn, Pinterest | ไม่มีวิธีที่ระบุในเอกสาร **ออกจากระบบของแพลตฟอร์มก่อน หรือใช้หน้าต่างส่วนตัว** |

---

## Facebook และ Instagram (แอป Meta ตัวเดียว)

**ลงทะเบียน:** <https://developers.facebook.com/apps> ก่อนอื่น [ลงทะเบียนเป็นนักพัฒนา](https://developers.facebook.com/docs/development/register) ด้วยบัญชี Facebook (ยอมรับข้อกำหนด ยืนยันเบอร์โทรและอีเมล)

1. กด **Create App** เลือก use case **Manage everything on your Page** และถ้าใช้ Instagram ให้เลือก **Manage messaging and content on Instagram** ด้วย (เพิ่มแล้วลบออกไม่ได้)
2. เปิด **Dashboard** เลือกแต่ละ use case (**Customize**) แล้วเพิ่มสิทธิ์:
   - Facebook: `pages_show_list`, `pages_read_engagement`, `pages_manage_posts`, `pages_manage_engagement`, `pages_manage_metadata`, `read_insights`, `business_management`
   - `business_management` จำเป็นถ้าเพจอยู่ใน Meta Business เพราะ[ถ้าไม่มีสิทธิ์นี้ Meta จะไม่ส่งเพจกลับมา](https://developers.facebook.com/docs/graph-api/changelog/non-versioned-changes/nvc-2023) ให้เพิ่มสิทธิ์นี้ในแอป**ก่อน**เชื่อมต่อหรือเชื่อมต่อใหม่ เพราะ Meta อาจไม่ยอมให้เข้าสู่ระบบถ้าแอปขอสิทธิ์ที่ยังไม่มี สิทธิ์นี้เข้าถึงบัญชีธุรกิจได้กว้างกว่าแค่เพจ Dream Social ใช้เพื่อหาเพจของคุณเท่านั้น ในหน้าต่างของ Meta จึงควรเลือกแบ่งปันเฉพาะธุรกิจและเพจที่ต้องใช้ ถ้าแอปจะเชื่อมบัญชีของคนอื่น อาจต้องให้ Meta ตรวจสิทธิ์นี้ด้วย
   - Instagram: `instagram_basic`, `instagram_content_publish`, `instagram_manage_comments`, `instagram_manage_insights`, `pages_show_list`, `pages_read_engagement`, `business_management`
3. เมนูซ้าย **Facebook Login for Business → Settings** เพิ่มที่อยู่ callback **ทั้งสองอัน** (`.../callback/facebook` และ `.../callback/instagram`) กด **Check URI** แล้ว **Save changes** ต้องตรงกันทุกตัวอักษร และแอปใหม่ต้องเป็น https
4. เปิด **App settings → Basic** จะเห็น **App ID** และ **App Secret** วางทั้งสองใน Dream Social
5. ใน Dream Social กดเชื่อม Facebook แล้วติ๊กเพจของคุณ

**Instagram** ต้องเป็นบัญชี **Business หรือ Creator** ที่ผูกกับเพจ Facebook บัญชีส่วนตัวใช้ไม่ได้ โปรแกรมโพสต์ได้ไม่เกิน 100 โพสต์ใน 24 ชั่วโมง และบางเพจต้องผ่าน "Page Publishing Authorization" ก่อน

**บัญชีของคุณเอง:** ไม่ต้องทำ App Review ถ้าผู้ใช้ทุกคนมีบทบาทในแอป (หรือมีบทบาทในธุรกิจที่อ้างสิทธิ์แอปนั้น)

**คนที่สอง** (หุ้นส่วน พนักงาน) ก่อนตรวจแอป: ที่ **App roles → Roles** เพิ่มเขา แค่ **Tester** ก็พอ (ใช้บัญชี Facebook ธรรมดา เพิ่มได้เฉพาะพนักงานหรือคนที่มีข้อตกลงกับคุณ) ส่วน Administrator/Developer ต้องลงทะเบียนนักพัฒนาก่อน เขาต้อง**กดยอมรับคำเชิญ** และต้องมีสิทธิ์สร้างเนื้อหาบนเพจ ถ้าแอปผูกกับ business portfolio ให้จัดการบทบาทใน Business Manager

**การตรวจแอป:** สำหรับคนที่ไม่มีบทบาท ต้องผ่าน App Review รายสิทธิ์และ Business Verification

**ตรวจหลังโพสต์แรก (ยังไม่ยืนยัน):** Meta ระบุว่าเนื้อหาที่สร้างขณะแอปอยู่ใน *development mode* เห็นได้เฉพาะคนที่มีบทบาท แอปใหม่จะมีโหมดนี้หรือไม่ขึ้นกับวิธีสร้าง ให้ดูโพสต์จากบัญชีที่ไม่มีบทบาท ถ้าไม่เห็น ให้ publish แอปใน dashboard

**ยังไม่ยืนยัน:** รับ `http://localhost` หรือไม่ และการเข้าสู่ระบบของ Dream Social ใช้ได้กับการตั้งค่า Facebook Login for Business ทุกแบบหรือไม่ (Meta แนะนำให้ใช้ "configuration" แทนรายการสิทธิ์)

แหล่งอ้างอิง: [สร้างแอป](https://developers.facebook.com/docs/development/create-an-app), [บทบาท](https://developers.facebook.com/docs/development/build-and-test/app-roles), [โหมดแอป](https://developers.facebook.com/docs/development/build-and-test/app-modes), [ระดับการเข้าถึง](https://developers.facebook.com/docs/graph-api/overview/access-levels), [Pages use case](https://developers.facebook.com/docs/development/create-an-app/pages-use-case), [การตรวจ redirect](https://developers.facebook.com/docs/facebook-login/security), [โพสต์ Instagram](https://developers.facebook.com/docs/instagram-platform/content-publishing)

## Threads

**ลงทะเบียน:** <https://developers.facebook.com/apps>

1. **Create App** เลือก use case **Access the Threads API**
2. เพิ่มสิทธิ์ `threads_basic`, `threads_content_publish`, `threads_manage_replies`, `threads_read_replies`, `threads_manage_insights`, `threads_delete`
3. ในการตั้งค่า use case เพิ่ม callback `.../callback/threads` ในรายการ redirect URL (ชื่อหน้าจอที่แน่ชัดยังไม่ยืนยัน)
4. ที่ **App settings → Basic** คัดลอก **Threads App ID** และ **Threads App secret** (**ไม่ใช่**ค่าเดียวกับ Meta App ID)
5. ที่ **App roles → Roles → Add People** เลือก **Threads Tester** ให้ทุกโปรไฟล์ Threads ที่จะเชื่อม แล้วโปรไฟล์นั้นกดยอมรับที่ **Account settings → Website permissions** ของ Threads

**บัญชีของคุณเอง:** ใช้ได้ทันทีในฐานะผู้ทดสอบ **คนอื่น:** ต้อง App Review และ publish แอป
สิทธิ์อยู่ได้ 90 วันและต่ออายุเองสำหรับโปรไฟล์สาธารณะ โปรไฟล์ **ส่วนตัว** ต้องเชื่อมใหม่
รูปและวิดีโอต้องเปิดดูได้จากอินเทอร์เน็ตสาธารณะ **ยังไม่ยืนยัน:** `localhost`

แหล่งอ้างอิง: [เริ่มต้น](https://developers.facebook.com/docs/threads/get-started), [การขออนุญาต](https://developers.facebook.com/docs/threads/get-started/get-access-tokens-and-permissions)

## X

**ลงทะเบียน:** <https://console.x.com> เข้าสู่ระบบด้วยบัญชี X ยอมรับ Developer Agreement

1. **New App** ใส่ชื่อ คำอธิบาย และการใช้งาน
2. ในการตั้งค่าการยืนยันตัวตน เปิด **OAuth 2.0** ชนิด **Web App** และเพิ่ม callback `.../callback/x` บนเครื่องตัวเองใช้ `http://127.0.0.1` **ไม่ใช่** `localhost`
3. คัดลอก **Client ID** และ **Client Secret** ซึ่งแสดง **ครั้งเดียว**
4. **ซื้อเครดิต** ใน Developer Console และตั้งเพดานค่าใช้จ่าย

สิทธิ์ที่ขอตอนเชื่อม: `tweet.read`, `tweet.write`, `users.read`, `media.write`, `offline.access`
**ค่าใช้จ่าย** (จ่ายตามใช้ ไม่มีรายเดือน): สร้างโพสต์ US$0.015, โพสต์มีลิงก์ US$0.20, อ่านโพสต์ละ US$0.005 ราคาเปลี่ยนได้

แหล่งอ้างอิง: [แอป](https://docs.x.com/fundamentals/developer-apps), [ขอสิทธิ์](https://docs.x.com/x-api/getting-started/getting-access), [ราคา](https://docs.x.com/x-api/getting-started/pricing), [OAuth 2.0](https://docs.x.com/fundamentals/authentication/oauth-2-0/authorization-code)

## TikTok

**อ่านก่อน:** กฎตรวจแอปของ TikTok ห้ามแอปเพื่อใช้ส่วนตัว และระบุว่า "เครื่องมือช่วยอัปโหลดเข้าบัญชีที่คุณหรือทีมดูแล" **ไม่ผ่าน** ถ้าไม่ผ่าน audit ทุกโพสต์จะ **เห็นได้แค่คุณเอง** โพสต์ได้ไม่เกิน 5 บัญชีใน 24 ชั่วโมง และบัญชีต้องตั้งเป็นส่วนตัว

**ลงทะเบียน:** <https://developers.tiktok.com> (บัญชีนักพัฒนาด้วยอีเมล)

1. ไอคอนโปรไฟล์ → **Manage apps** → **Connect an app**
2. ใส่ชื่อ ไอคอน (1024×1024) หมวดหมู่ คำอธิบาย แพลตฟอร์ม **Web** พร้อมเว็บไซต์ของคุณ
3. **Add products**: **Login Kit** และ **Content Posting API** (เปิด **Direct Post**) scope: `user.info.basic`, `user.info.profile`, `video.publish`, `video.list`
4. ใน Login Kit เพิ่ม redirect URI `.../callback/tiktok` ต้องเป็น **https** (ใช้ localhost ไม่ได้) และไม่มีพารามิเตอร์
5. ทดลองโดยไม่ต้องตรวจ: สลับแอปเป็น **Sandbox** แล้วเพิ่มบัญชี TikTok ของคุณที่ **Target users** (สูงสุด 10)
6. **Client key** และ **Client secret** อยู่ที่ส่วน **Credentials**

**โพสต์สาธารณะ:** ยืนยันที่อยู่เว็บ (**URL properties**) อัปโหลดวิดีโอสาธิต กด **Submit for review** แล้วผ่าน audit ของ Content Posting API

แหล่งอ้างอิง: [ลงทะเบียน](https://developers.tiktok.com/doc/getting-started-create-an-app), [sandbox](https://developers.tiktok.com/docs/en/add-a-sandbox), [Login Kit](https://developers.tiktok.com/doc/login-kit-web), [direct post](https://developers.tiktok.com/doc/content-posting-api-get-started), [กฎตรวจแอป](https://developers.tiktok.com/doc/app-review-guidelines), [กฎการแชร์](https://developers.tiktok.com/docs/en/content-sharing-guidelines)

## YouTube

**ลงทะเบียน:** <https://console.cloud.google.com> (สร้างโปรเจกต์)

1. **APIs & Services → Library** เปิดใช้ **YouTube Data API v3**
2. **Google Auth platform → Branding**: **Get Started** ใส่ชื่อแอปและอีเมล; **Audience**: **External**
3. **Data Access → Add or Remove Scopes**: `youtube.upload`, `youtube.force-ssl`, `youtube.readonly`
4. **Audience**: ตั้งสถานะเป็น **In production** ถ้ายังเป็น *Testing* การเชื่อมต่อจะ **หมดอายุใน 7 วัน**
5. **Clients → Create Client → Web application** เพิ่ม redirect URI `.../callback/youtube` ต้อง https (ยกเว้น `http://localhost` ใช้ได้)
6. คัดลอก **Client ID** และ **Client secret** (secret แสดงตอนสร้างเท่านั้น)

**บัญชีของคุณเอง:** ใช้ได้ทันที Google จะเตือนว่า "unverified app" ให้กดดำเนินการต่อ จำกัด 100 ผู้ใช้ตลอดอายุโปรเจกต์จนกว่า Google จะตรวจ (Google มี "Personal mode" สำหรับบัญชีตัวเองบัญชีเดียวโดยไม่มีคำเตือน)
**โควตา:** อัปโหลดได้ 100 วิดีโอต่อวันต่อโปรเจกต์ ขอเพิ่มต้องผ่าน audit เอกสาร Google ระบุว่าวิดีโอจากโปรเจกต์ที่ยังไม่ตรวจ **ไม่ถูก**จำกัดเป็นส่วนตัว
OAuth client ที่ไม่ได้ใช้ 6 เดือนจะถูกลบ (มีอีเมลเตือนล่วงหน้า 30 วัน)

แหล่งอ้างอิง: [credentials](https://developers.google.com/identity/protocols/oauth2/web-server), [หน้าขออนุญาต](https://developers.google.com/workspace/guides/configure-oauth-consent), [หมดอายุ 7 วัน](https://developers.google.com/identity/protocols/oauth2), [แอปที่ยังไม่ตรวจ](https://support.google.com/cloud/answer/7454865), [โควตาและ audit](https://developers.google.com/youtube/v3/guides/quota_and_compliance_audits)

## LinkedIn (เพจบริษัทเท่านั้น)

**อ่านก่อน:** Community Management API ให้ **เฉพาะองค์กรที่จดทะเบียนตามกฎหมายและใช้เชิงพาณิชย์** บุคคลธรรมดาขอไม่ได้ และไม่รับอีเมลส่วนตัว

**ลงทะเบียน:** <https://www.linkedin.com/developers/apps>

1. **Create app** ผูกกับ **เพจบริษัท** บน LinkedIn แล้ว **super admin ของเพจยืนยันแอป**
2. **Products**: ขอ **Community Management API** (Development tier) ฟอร์มถามชื่อตามกฎหมาย ที่อยู่จดทะเบียน เว็บไซต์ นโยบายความเป็นส่วนตัว และอีเมลธุรกิจที่ยืนยันแล้ว ควรใช้แอปใหม่สำหรับผลิตภัณฑ์นี้อย่างเดียว (ยังไม่ยืนยัน)
3. แท็บ **Auth**: เพิ่ม redirect URL `.../callback/linkedin` (https)
4. แท็บ **Auth**: คัดลอก **Client ID** และ **Client Secret**

สิทธิ์: `w_organization_social`, `r_organization_social`, `rw_organization_admin`, `w_organization_social_feed` คนที่เชื่อมต้องมีบทบาทบนเพจบริษัท
Development tier ใช้ได้จำกัดและต้องทำให้เสร็จใน 12 เดือน **Standard tier** ต้องกรอกอีกฟอร์มและส่งวิดีโอหน้าจอ **ยังไม่ยืนยัน:** `localhost`

แหล่งอ้างอิง: [การสมัคร](https://learn.microsoft.com/en-us/linkedin/marketing/community-management-app-review), [ระดับ](https://learn.microsoft.com/en-us/linkedin/marketing/increasing-access), [การเข้าสู่ระบบ](https://learn.microsoft.com/en-us/linkedin/shared/authentication/authorization-code-flow)

## Pinterest

**ลงทะเบียน:** <https://developers.pinterest.com> ด้วย **บัญชีธุรกิจ** Pinterest (ยืนยันอีเมลแล้ว)

1. **My apps** ยอมรับ Developer Terms แล้ว **Connect app** กรอกคำขอ (ชื่อห้ามมีคำว่า "Pinterest")
2. รออีเมลอนุมัติ **Trial access**
3. **My apps → Manage → Configure → Redirect URIs** เพิ่ม `.../callback/pinterest` กด **Add** แล้วบันทึก ต้องตรงทุกตัวอักษร เอกสารกล่าวถึง `localhost` สำหรับทดสอบ
4. คัดลอก **app ID** และ **app secret key**
5. ให้คนอื่นเห็นพิน: กด **Upgrade** (Standard access) และอัปโหลด **วิดีโอ** แสดงการเชื่อมและการทำงาน จำเป็นแม้คุณใช้คนเดียว

สิทธิ์: `boards:read`, `boards:write`, `pins:read`, `pins:write`, `user_accounts:read`

แหล่งอ้างอิง: [เชื่อมแอป](https://developers.pinterest.com/docs/getting-started/connect-app/), [ระดับการเข้าถึง](https://developers.pinterest.com/docs/key-concepts/access-tiers/), [การเข้าสู่ระบบ](https://developers.pinterest.com/docs/getting-started/set-up-authentication-and-authorization/)

## Google Business Profile

**อ่านก่อน:** คุณต้องดูแล Business Profile ที่ **ยืนยันแล้วและใช้งานมา 60 วันขึ้นไป** และมีเว็บไซต์ของธุรกิจ ต้องขอสิทธิ์ใช้ API ก่อนอนุมัติโควตาเป็น 0

1. สร้างโปรเจกต์ที่ <https://console.cloud.google.com> และจด **Project Number**
2. ขอสิทธิ์ผ่าน[ฟอร์มติดต่อ API](https://developers.google.com/my-business/content/prereqs): เลือก **Application for Basic API Access** ใช้อีเมลที่เป็นเจ้าของหรือผู้จัดการโปรไฟล์
3. เมื่ออนุมัติแล้วเปิดใช้ Business Profile APIs รวมถึง **My Business Account Management API** และ **My Business Business Information API** (รายการครบอยู่ในหน้า basic setup)
4. ตั้งหน้าขออนุญาตเหมือน YouTube (ข้อ 2 และ 4) scope `business.manage`
5. **Create Client → Web application** redirect URI `.../callback/google_business`
6. คัดลอก **Client ID** และ **Client secret**

แหล่งอ้างอิง: [สิ่งที่ต้องมี](https://developers.google.com/my-business/content/prereqs), [การตั้งค่า](https://developers.google.com/my-business/content/basic-setup)

## Instagram ผ่าน Buffer

อีกทางหนึ่งในการโพสต์ลง Instagram: Dream Social ส่งโพสต์ให้ [Buffer](https://buffer.com) เป็นผู้เผยแพร่ ไม่ต้องมีแอป Meta และไม่ต้องตรวจแอป เป็นคนละช่องกับการเชื่อม Instagram โดยตรงด้านบน ใช้ทั้งสองแบบกับคนละบัญชีได้

**ยังไม่เคยลองกับบัญชี Buffer จริง** สร้างจากเอกสารของ Buffer และทดสอบกับตัวจำลอง

**สิ่งที่ต้องมีก่อน**

- บัญชี Buffer ที่เชื่อมบัญชี Instagram แบบธุรกิจหรือครีเอเตอร์ไว้**ที่ Buffer** แล้ว บัญชีส่วนตัวจะแสดงในรายการตอนเชื่อมแต่เลือกไม่ได้ เพราะ Buffer ส่งได้แค่การแจ้งเตือนไปที่โทรศัพท์ ให้เปลี่ยนโปรไฟล์เป็นบัญชีมืออาชีพที่ Instagram แล้วเชื่อมใหม่ที่ Buffer ถ้าบัญชีที่เชื่อมแล้วเปลี่ยนเป็นส่วนตัวภายหลัง โพสต์จะล้มเหลวโดยไม่ได้ส่งอะไร
- รูป วิดีโอ และข้อความของคุณถูกส่งไปเก็บที่ Buffer ไม่ต้องมีที่อยู่สาธารณะของ Dream Social

**สร้าง key**

1. ที่ Buffer เปิด **Settings → API**: <https://publish.buffer.com/settings/api>
2. สร้าง API key ใหม่ แล้วติ๊กสิทธิ์ห้าข้อ: `account:read`, `posts:read`, `posts:write`, `assets:read`, `assets:write`
3. key มีสิทธิ์ตามที่เลือกตอนสร้างเท่านั้น key ที่สร้างก่อน 3 ธันวาคม 2026 ไม่มีสิทธิ์ `assets` สองข้อ ให้สร้างใหม่ แพ็กเกจ Free มีได้ key เดียว ถ้า regenerate โปรแกรมอื่นที่ใช้ key เดิมจะใช้ไม่ได้
4. ใน Dream Social เปิด **บัญชีโซเชียล** เลือก Instagram ในกลุ่ม **ผ่าน Buffer** วาง key แล้วติ๊กช่องที่ต้องการและเลือกแบรนด์ กรอก key ที่นี่ที่เดียว ระบบเก็บแบบเข้ารหัสและไม่แสดงอีก

Buffer ไม่มีวิธีถามว่า key มีสิทธิ์อะไร Dream Social จะไม่รับ key เมื่อ Buffer บอกชัดว่าขาดสิทธิ์ สิทธิ์ที่ขาดอาจมาพบตอนโพสต์ครั้งแรก โพสต์นั้นจะล้มเหลวพร้อมเหตุผล จะเปลี่ยน key ให้เชื่อมต่อใหม่ด้วย key ใหม่ ช่องที่มีอยู่แล้วจะถูกเชื่อมกลับ

**สิ่งที่ทำผ่าน Buffer ไม่ได้**

- คอมเมนต์แรก: แพ็กเกจ Free ของ Buffer ไม่มี และ API ของ Buffer ไม่บอกว่าคอมเมนต์ขึ้นแล้วหรือไม่ หน้าเขียนโพสต์จะบอก และโพสต์ที่มีคอมเมนต์แรกจะตั้งเวลาหรือเผยแพร่ไปช่องนี้ไม่ได้ ถ้าจะใช้คอมเมนต์แรกกับแพลตฟอร์มอื่น ให้เว้นช่องคอมเมนต์แรกหลักไว้ แล้วเขียนในแท็บของแพลตฟอร์มนั้น
- สถิติ: โพสต์เหล่านี้ไม่ถูกนับในรายงาน
- แก้หรือลบโพสต์ที่เผยแพร่แล้วจาก Dream Social ให้ทำใน Instagram แล้วมาทำเครื่องหมายว่าลบเอง
- โพสต์ที่มีแต่ข้อความ และภาพปกของวิดีโอ

**สิ่งที่ต่างออกไป**

- นับความยาวข้อความแบบที่ Buffer นับ: ไม่เกิน 2,200 โดยอีโมจินับ 2 และขึ้นบรรทัดใหม่นับ 2
- Dream Social เป็นผู้เก็บเวลานัดและสั่งให้ Buffer เผยแพร่เมื่อถึงเวลา ไม่มีอะไรรออยู่ในคิว Buffer ถ้าคิวของช่องถูกพักที่ Buffer หรือใช้โควตาของวันครบแล้ว โพสต์จะล้มเหลวโดยไม่ได้ส่งอะไร
- ถ้า Buffer กักโพสต์ไว้รออนุมัติ หรือส่งแค่การแจ้งเตือน ผลจะเป็น **ไม่ทราบ** ให้จัดการหรือลบที่ Buffer แล้วมายืนยันผลใน Dream Social เช่นเดียวกับเมื่อคำตอบของ Buffer หาย: ระบบจะค้นหาโพสต์ก่อน และไม่ส่งซ้ำเอง
- Buffer จำกัดจำนวนคำขอตามแพ็กเกจ Free: 150 ต่อ 15 นาที, 600 ต่อวัน และ 1,000 ต่อช่องต่อ 30 วัน (สูงสุด 3,000) ใช้ร่วมกันทุก key โพสต์หนึ่งใช้หลายคำขอ เมื่อโควตาหมด โพสต์จะรอหรือล้มเหลวจนกว่าจะรีเซ็ต
- บัญชี Instagram เดียวกันที่เชื่อมทั้งโดยตรงและผ่าน Buffer ถูกเลือกซ้อนในโพสต์เดียวได้ Dream Social จะเตือน เพราะโพสต์จะขึ้นสองครั้ง

แหล่งอ้างอิง: [การยืนยันตัวตนและสิทธิ์](https://developers.buffer.com/guides/authentication.md), [โควตาคำขอ](https://developers.buffer.com/guides/api-limits.md), [โพสต์และการนัดเวลา](https://developers.buffer.com/guides/posts-and-scheduling.md), [การอัปโหลดสื่อ](https://developers.buffer.com/guides/hosting-media.md), [ราคา](https://buffer.com/pricing)
