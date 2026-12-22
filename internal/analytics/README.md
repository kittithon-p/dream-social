# internal/analytics

Metrics ของโพสต์และบัญชี, รายงาน, best time, export. สถานะ: 🧪 ทดสอบกับ HTTP stub และ PostgreSQL เท่านั้น
**ยังไม่เคยเรียกแพลตฟอร์มจริง**; field ที่ยืนยันจากเอกสารอย่างเดียวอาจต่างจากของจริง

## ค่าที่ไม่มี = N/A

ค่าที่แพลตฟอร์มไม่ให้เก็บเป็น NULL และแสดง N/A ไม่ใช่ 0. ค่าใน snapshot เป็นยอดสะสม: รายงานช่วงเวลา = ค่าล่าสุดในช่วง − ค่าล่าสุดก่อนช่วง
(โพสต์ที่เผยแพร่ในช่วงเริ่มจาก 0; ไม่มี baseline → N/A; ติดลบได้). การเก็บหยุด 30 วันหลังเผยแพร่ (`as_of`). วันใช้ timezone ของแบรนด์

| แพลตฟอร์ม | ต่อโพสต์ | ต่อบัญชี |
|---|---|---|
| Facebook | views, reach, likes | followers, reach |
| Instagram | views, reach, likes, comments, saves, shares, engagements | reach, profile views |
| Threads | views, likes, comments, shares | followers |
| X (เสียเงิน $0.005/read, ปิดเป็นค่าเริ่มต้น) | impressions, likes, comments, shares, saves | — |
| TikTok | views, likes, comments, shares | followers |
| YouTube | views, likes, comments | — |
| LinkedIn (organization เท่านั้น) | impressions, reach, clicks, likes, comments, shares | — |
| Pinterest (ปิดเป็นค่าเริ่มต้น) | impressions, saves, clicks, comments, reactions | — |
| LINE OA (14 วัน, ค่าน้อยกว่า 20 เป็น null) | reach, clicks, video plays | followers |
| Bluesky | views (ถ้ามี), likes, replies, reposts, bookmarks | followers |
| Mastodon | favourites, replies, boosts | followers |
| Google Business Profile | — (post insights ถูกยกเลิก; location report ยังไม่ได้ทำ) | — |

## การเก็บ (`Collector.CollectDue`, scheduler ทุก 15 นาที)

- ปิดเป็นค่าเริ่มต้น (`Enabled`); X ต้องเปิด `PaidReads` แยก; mock ใช้ได้เฉพาะ `SimulateMock` และติดธง `is_simulated` (ไม่ปนกับข้อมูลจริง)
- ทีละ request, ≤60 ต่อรอบ, ≤10 ต่อบัญชี, ≤500 ต่อแพลตฟอร์มต่อวัน, timeout 12 วินาที; ไม่ถือ transaction ระหว่างรอ
- ความถี่: อายุ <24 ชม. ทุก 6 ชม., <9 วันทุกวัน, จากนั้นทุก 3 วัน; บัญชีวันละครั้ง; สถานะอยู่ใน `analytics_fetch_state`
- rate limit/quota → หยุดทั้งแพลตฟอร์มนั้น (`analytics_provider_pauses`); โพสต์ถูกลบ → เลิกถาม; ไม่มีสิทธิ์ → รอ 24 ชม.
- ไม่แตะ `status`/`rate_limited_until` ของบัญชี; token refresh ใช้ `publishing.TokenRefresher` ตัวเดียวกับการโพสต์ (`SharedCredentials`)

## การเก็บรักษาข้อมูล (retention)

`Collector.CleanupExpired(ctx)` (scheduler เรียกวันละครั้งขึ้นไป; ไม่เรียกแพลตฟอร์ม และทำงานแม้ปิดการเก็บ):

- ลบ snapshot ที่เก่ากว่า `ANALYTICS_RETENTION_DAYS` (ค่าเริ่มต้น 730 วัน — เป็นค่าที่เราเลือกเอง ไม่ใช่ข้อกำหนดของแพลตฟอร์ม); LinkedIn ไม่เกิน 180 วัน
- บัญชีหรือแบรนด์ที่ถูกตัดการเชื่อมต่อ/ลบ: ลบหลัง 6 วัน; ค่า retention ต่ำกว่า 30 วันถูกปฏิเสธ
- โพสต์ที่แพลตฟอร์มไม่มีแล้ว: ลบเมื่อแพลตฟอร์มตอบชัดเจนว่าไม่มีโพสต์นั้น 5 ครั้งใน ≥55 ชม. **และ** บัญชีเดียวกันยังให้ข้อมูลอื่นได้ในช่วงนั้น.
  404 ทั่วไป (API version เลิกใช้, ที่อยู่ server ผิด) ไม่ลบอะไร. ข้อจำกัด: บัญชีที่ไม่มีข้อมูลอื่นเลย (เช่น บัญชี X ที่มีโพสต์เดียว — X ไม่มีตัวเลขระดับบัญชี) จะเก็บประวัติของโพสต์ที่ถูกลบไว้จนหมด retention ทั้งที่ X ขอให้ลบ: ผู้ติดตั้งต้องลบเองเมื่อมีคำขอ
- YouTube: โพสต์ที่ไม่ได้ตรวจยืนยันใน 30 วันถูกลบทั้งหมด; ตัวเก็บจะตรวจซ้ำทุก 25 วัน (ต้องเปิดการเก็บ)
- Pinterest: ไม่เก็บ เว้นแต่ผู้ติดตั้งเลือกเปิด (`CollectPinterest`); ถ้าไม่เปิด ข้อมูลที่เคยมีจะถูกลบ
- YouTube ไม่ได้รับอนุมัติ derived metrics (`Reports.YouTubeApproved=false`, ค่าเริ่มต้น): แสดงเฉพาะตัวเลขดิบรายโพสต์ (ยอดสะสมถึงปัจจุบัน)
  ไม่คำนวณ engagements/ส่วนต่าง และไม่รวมใน totals, compare, top posts, best times

## เงื่อนไขของแพลตฟอร์ม (อ่านเมื่อ 2026-12-22; ไม่ใช่คำแนะนำทางกฎหมาย ผู้ติดตั้งต้องตรวจเอง)

| แพลตฟอร์ม | สรุป | แหล่ง |
|---|---|---|
| YouTube | สถิติที่ดึงด้วยสิทธิ์เจ้าของช่องเก็บได้เท่าที่จำเป็น แต่ต้องยืนยันสิทธิ์และวิดีโอทุก 30 วัน; ลบใน 30 วันเมื่อถูกเพิกถอน, 7 วันเมื่อผู้ใช้ขอ; ห้ามสร้าง derived metrics/รวมข้อมูลข้ามช่องถ้าไม่ได้รับอนุมัติ | [Developer Policies](https://developers.google.com/youtube/terms/developer-policies), [Derived metrics](https://developers.google.com/youtube/terms/derived-metrics-policy) |
| LinkedIn | ข้อมูล admin/reporting ขององค์กร 1 ปี; social activity ขององค์กร 6 เดือน (ใช้ค่าที่สั้นกว่า) | [Data storage requirements](https://learn.microsoft.com/en-us/linkedin/marketing/data-storage-requirements) |
| Pinterest | ห้ามเก็บข้อมูลจาก API ยกเว้น campaign analytics | [Developer guidelines](https://policy.pinterest.com/en/developer-guidelines) |
| Facebook, Instagram, Threads | ไม่กำหนดเวลา: ลบเมื่อไม่จำเป็น เมื่อผู้ใช้หรือ Meta ขอ หรือเลิกให้บริการ (ข้อกำหนดเสริมเฉพาะ Threads: **ยังไม่ตรวจ**) | [Meta Platform Terms](https://developers.facebook.com/terms/) |
| X | ไม่กำหนดเวลา: ต้องลบ/แก้ตามต้นทาง และภายใน 24 ชม. เมื่อมีคำขอ | [Developer policy](https://docs.x.com/developer-terms/policy), [Agreement](https://docs.x.com/developer-terms/agreement) |
| TikTok | ไม่พบกำหนดเวลา; ลบเมื่อสิ้นสุดข้อตกลง | [Developer terms](https://www.tiktok.com/legal/page/global/tik-tok-developer-terms-of-service/en) |
| LINE | ข้อตกลงนักพัฒนาไม่พบกำหนดเวลา; LINE User Data Policy: **ยังไม่ตรวจ** | [Developers agreement](https://terms2.line.me/LINE_Developers_Agreement?lang=en) |
| Bluesky | **ยังไม่ตรวจ** | |
| Mastodon | **ยังไม่ตรวจ** (ต่างกันตาม server) | |

## Best times

โพสต์อายุ ≥7 วันใน 90 วัน (ปรับได้ ≤365), ใช้ค่าวันที่ 7 (ยอมรับ 6–9), คะแนน = (engagement+1)/(median ของบัญชี+1) (แยกตาม format เมื่อมี ≥10),
บัญชีต้องมี ≥10 โพสต์, รวม ≥20 โพสต์ไม่ซ้ำ, ช่วงละ ≥5 และ ≥3 ช่วง; ไม่พอ → `time_of_day`/weekday หรือ "not enough data".
ไม่นับโพสต์ที่เวลาเผยแพร่มาจาก reconcile/คนยืนยัน. เป็นความสัมพันธ์ ไม่ใช่สาเหตุ

## ภาษา

หัวรายงาน หัวคอลัมน์ หมายเหตุ และข้อความ best times อยู่ใน `apps/web/i18n/server/<code>.json` (คีย์ `reports.analytics.*`) แสดงตามภาษาของผู้ขอ
(ไม่มีคำแปล → อังกฤษ). คีย์คอลัมน์คงที่ทุกภาษา: เพิ่ม `headings=keys` เพื่อให้หัวคอลัมน์ของ CSV/XLSX เป็นคีย์ สำหรับโปรแกรมอ่าน.
### ฟอนต์ของ PDF

Sarabun (ไทย + ละติน) ฝังในโปรแกรม. อักษรอื่นอ่านฟอนต์จาก `ANALYTICS_FONT_DIR` (Docker image เตรียมไว้ที่ `/usr/share/fonts/dreamsocial`
พร้อมไฟล์ OFL ของแต่ละตัว; ดาวน์โหลดจาก google/fonts ที่ commit ตรึงไว้พร้อม SHA-256 ใน Dockerfile):

| ไฟล์ในโฟลเดอร์ | ใช้กับ |
|---|---|
| `NotoSans-Regular.ttf` | ซีริลลิก, กรีก, ละตินที่ Sarabun ไม่มี |
| `NotoSansDevanagari-Regular.ttf` | ฮินดีและภาษาอื่นที่ใช้เทวนาครี |
| `NotoSansSC-Regular.ttf` / `JP` / `KR` | จีนตัวย่อ / ญี่ปุ่น / เกาหลี (อักษรจีนเลือกตามข้อความและภาษาผู้ขอ) |

แต่ละข้อความแยกเป็นช่วงตามอักษร และ PDF ฝังเฉพาะ glyph ที่ใช้. ไม่มีฟอนต์ → 422 `pdf_font_missing`;
อักษรเขียนขวาไปซ้าย (อาหรับ, ฮีบรู ฯลฯ — ยังไม่มี layout) หรืออักษรอื่นที่ไม่รองรับ → 422 `pdf_script_unsupported`; ทั้งสองแนะนำให้ใช้ XLSX.
Emoji และสัญลักษณ์ที่ไม่มี glyph แสดงเป็นช่องว่าง/กล่อง ไม่ทำให้ export ล้ม. ตัวจีนตัวเต็มใช้รูปอักษรของฟอนต์ SC.
CSV/XLSX ไม่ต้องใช้ฟอนต์

## Export และฟอนต์

CSV (UTF-8 BOM, กัน formula injection), XLSX และ PDF เขียนเอง. PDF จัดรูปอักษรด้วย HarfBuzz (`go-text/typesetting`) และฝังฟอนต์ Sarabun
(SIL OFL 1.1, `fonts/OFL.txt`) จาก https://raw.githubusercontent.com/google/fonts/main/ofl/sarabun/Sarabun-Regular.ttf
SHA-256 `226d4f368fbc0457990ddef2692679badfd2c1a4e89e5ac4d43c10ba7743b2f1`. ตรวจสระ/วรรณยุกต์ด้วยตาจากภาพ render แล้ว (macOS Quick Look)

## การต่อใช้งาน

```go
reports := &analytics.Reports{Pool: pool}            // reports.Routes(wsRouter)
collector := &analytics.Collector{Pool: pool, Log: log, Sources: analytics.Sources(analytics.SourceConfig{MetaAppSecret: ..., ThreadsAppSecret: ...}),
    Credentials: analytics.SharedCredentials(pool, engine.Tokens(), registry), Options: analytics.CollectorOptions{Enabled: ..., PaidReads: ...}}
collector.CollectDue(ctx)                            // every 15 minutes, under the scheduler's advisory lock
collector.CleanupExpired(ctx)                        // daily; also when collection is disabled
```
