# Provider adapters

`providers.FromEnv(env, appURL, client)` สร้าง adapter จริงจากค่าใน `config.Config.Providers` · แพลตฟอร์มที่ไม่มี app id/secret จะไม่ถูกลงทะเบียน ยกเว้น LINE, Bluesky, Mastodon และ Instagram through Buffer ที่ไม่ต้องใช้ app key ของระบบ

ทุก adapter ผ่านการทดสอบกับ stub server เท่านั้น **ยังไม่เคยเรียก API จริง** (🔑 รอ credential และการอนุมัติ)

| Provider | Env | เชื่อมต่อบัญชี | ตัวเลือกของโพสต์ (`options`) |
|---|---|---|---|
| facebook | `META_APP_ID`, `META_APP_SECRET`, `META_GRAPH_VERSION` | OAuth (เลือก Page) | `title`, `scheduled_publish_time` |
| instagram | เหมือน facebook | OAuth | `share_to_feed`, `cover_url` |
| threads | `THREADS_APP_ID`, `THREADS_APP_SECRET` | OAuth | `topic_tag`, `reply_control` |
| x | `X_CLIENT_ID`, `X_CLIENT_SECRET` | OAuth + PKCE | — (first comment ต้องมี flag `x.self_reply_verified`) |
| tiktok | `TIKTOK_CLIENT_KEY`, `TIKTOK_CLIENT_SECRET` | OAuth | `privacy_level`, `allow_comment`, `allow_duet`, `allow_stitch`, `brand_content`, `brand_organic`, `title` (รูป) |
| youtube | `YOUTUBE_CLIENT_ID`, `YOUTUBE_CLIENT_SECRET` | OAuth + PKCE | `title`, `privacy_level` (ค่าเริ่มต้น private), `tags`, `category_id`, `made_for_kids`, `synthetic_media`, `paid_promotion`, `scheduled_publish_time` |
| linkedin | `LINKEDIN_CLIENT_ID`, `LINKEDIN_CLIENT_SECRET`, `LINKEDIN_VERSION` | OAuth (Company Page เท่านั้น) | `title` (วิดีโอ) |
| pinterest | `PINTEREST_APP_ID`, `PINTEREST_APP_SECRET` | OAuth | `board_id` (จำเป็น; รายการจาก `Boards`), `title`, `cover_image_url` |
| line_oa | — | `Connect(channelID, channelSecret)` | `preview_image_url`, `notification_disabled` |
| google_business | `GBP_CLIENT_ID`, `GBP_CLIENT_SECRET` | OAuth + PKCE (เลือก location) | `language_code`, `cta_type`, `cta_url`, `scheduled_publish_time` |
| bluesky | — | `Connect(server, handle, appPassword)` | `langs` |
| mastodon | `MASTODON_DEFAULT_INSTANCE` (ค่าแนะนำในหน้าเชื่อมต่อ) | `RegisterApp` → `AuthorizeURLFor` → `ExchangeFor` | `visibility`, `language`, `spoiler_text`, `sensitive` |
| buffer_ig (Instagram through Buffer) | — | `Connect(apiKey)` (personal API key ของผู้ใช้; เฉพาะ channel Instagram แบบ business/creator; บัญชีส่วนตัวแสดงแต่เลือกไม่ได้) | `share_to_feed` |

## พฤติกรรมเมื่อผลการโพสต์ไม่แน่ชัด

- คำสั่งสร้างโพสต์ที่ส่งซ้ำไม่ได้: timeout/5xx เป็น `unknown` แล้ว reconcile ก่อนเสมอ
- ยืนยันด้วย id/container/session: Threads, Instagram, TikTok (มี `publish_id`), YouTube, Bluesky
- ค้นจากรายการโพสต์ล่าสุด (engine รอ settling window ก่อน retry): Facebook, X, LinkedIn, Pinterest, Google Business, Mastodon (หลัง Idempotency-Key หมดอายุ)
- LINE: ส่งซ้ำด้วย `X-Line-Retry-Key` เดิมได้ภายใน 24 ชั่วโมง หลังจากนั้นต้องให้คนตรวจ
- TikTok ที่ไม่ได้ `publish_id`: ไม่มีทางตรวจ ต้องให้คนตัดสิน
- Buffer: `Publish` ค้นก่อนส่งเสมอ (`post_id` ที่เก็บไว้ หรือรายการโพสต์ที่ channel, asset id, ข้อความ และเวลาสร้างตรงกันโพสต์เดียว) `createPost` ถูกส่งซ้ำเมื่อคนสั่งเท่านั้น; คำตอบที่บอกว่า "ไม่ได้สร้างอะไร" เป็นรายการปิดใน `createPost` ที่เหลือเป็น `unknown`; หลังได้ post id แล้วไม่มี error ใดทำให้เป็น `failed` ยกเว้นสถานะ `error` ของโพสต์เอง

## ข้อจำกัดที่ทราบ

- TikTok: ก่อนผ่าน audit ทุกโพสต์เป็น `SELF_ONLY` (หมายเหตุอยู่ใน `provider_state.warning`); ยังไม่รองรับ draft/inbox
- LinkedIn: ไม่รองรับบัญชีบุคคลและเอกสาร PDF; เอกสารทางการไม่ระบุว่า backslash ที่ใช้ escape นับรวมในความยาวหรือไม่
- Google Business: วิดีโอและหลายรูปยัง UNVERIFIED จึงคืน `not_supported`
- Bluesky: ใช้ app password (ไม่ใช่ OAuth/DPoP); ไม่ทำ mention facet; การนับ 300 ตัวอักษรเป็นค่าประมาณ grapheme; ไม่ได้ลบ EXIF ใน adapter
- Mastodon: ไม่ใช้ native scheduling ของ instance
- Buffer: ยังไม่เคยลองกับ key จริง (ลำดับการตรวจสิทธิ์ของ Buffer ไม่มีในเอกสาร จึงปฏิเสธ key เฉพาะเมื่อได้ `INSUFFICIENT_SCOPE` ชัดเจน); ไม่มี first comment, analytics, ลบ/แก้ไข; quota ของแพ็กเกจ Free คือ 600 request ต่อวัน
- LINE: ส่งแบบ broadcast เท่านั้น (ไม่มี narrowcast) และลบ/แก้ไขไม่ได้
