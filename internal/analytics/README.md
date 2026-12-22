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
| Pinterest | impressions, saves, clicks, comments, reactions | — |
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
- ก่อนเก็บข้อมูลระยะยาว ให้ตรวจเงื่อนไขการเก็บข้อมูลของแต่ละแพลตฟอร์ม (โดยเฉพาะ YouTube — ยังไม่ได้ตรวจ)

## Best times

โพสต์อายุ ≥7 วันใน 90 วัน (ปรับได้ ≤365), ใช้ค่าวันที่ 7 (ยอมรับ 6–9), คะแนน = (engagement+1)/(median ของบัญชี+1) (แยกตาม format เมื่อมี ≥10),
บัญชีต้องมี ≥10 โพสต์, รวม ≥20 โพสต์ไม่ซ้ำ, ช่วงละ ≥5 และ ≥3 ช่วง; ไม่พอ → `time_of_day`/weekday หรือ "not enough data".
ไม่นับโพสต์ที่เวลาเผยแพร่มาจาก reconcile/คนยืนยัน. เป็นความสัมพันธ์ ไม่ใช่สาเหตุ

## Export และฟอนต์

CSV (UTF-8 BOM, กัน formula injection), XLSX และ PDF เขียนเอง. PDF จัดรูปอักษรไทยด้วย HarfBuzz (`go-text/typesetting`) และฝังฟอนต์ Sarabun
(SIL OFL 1.1, `fonts/OFL.txt`) จาก https://raw.githubusercontent.com/google/fonts/main/ofl/sarabun/Sarabun-Regular.ttf
SHA-256 `226d4f368fbc0457990ddef2692679badfd2c1a4e89e5ac4d43c10ba7743b2f1`. ตรวจสระ/วรรณยุกต์ด้วยตาจากภาพ render แล้ว (macOS Quick Look)

## การต่อใช้งาน

```go
reports := &analytics.Reports{Pool: pool}            // reports.Routes(wsRouter)
collector := &analytics.Collector{Pool: pool, Log: log, Sources: analytics.Sources(analytics.SourceConfig{MetaAppSecret: ..., ThreadsAppSecret: ...}),
    Credentials: analytics.SharedCredentials(pool, engine.Tokens(), registry), Options: analytics.CollectorOptions{Enabled: ..., PaidReads: ...}}
collector.CollectDue(ctx)                            // every 15 minutes, under the scheduler's advisory lock
```
