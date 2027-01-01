# internal/scheduling — Smart Scheduling Engine

กฎการตั้งเวลาโพสต์ตาม MASTER_PROMPT §6.6 และ [ARCHITECTURE §12](../../docs/ARCHITECTURE.md) สถานะ: ✅ ทำเสร็จและมี test

- **Pure (ไม่มี DB/HTTP)**: `Evaluate`, `FindSlots`, `SlotTimes`, `GridTimes`, `ResolveLocal`, `MatchPause`, `RulesFromRow`
- **`Service`** (DB): อ่าน `posting_rules`, `posting_slots`, `queue_pauses` และ target เดิมของบัญชี ทุกเมธอดรับ `*store.Queries` ของผู้เรียก (ทำงานใน transaction เดียวกัน)

## กฎ (ต่อ target = โพสต์หนึ่งบนบัญชีหนึ่ง)

กฎของบัญชี (`posting_rules.social_account_id = บัญชี`) override ตัวเลขและสวิตช์ของกฎแบรนด์ (`social_account_id IS NULL`) ส่วน blackout และ holiday **บวกรวม** กับของแบรนด์ ไม่มีทั้งสองแถว → ค่าเริ่มต้นของระบบ

แก้ไขได้ผ่าน REST ใน `scheduling/httpapi` (slot, blackout, holiday, กฎรายบัญชี, เวลาว่างถัดไป) เมื่อ timezone ของแบรนด์เปลี่ยน slot และกฎรายบัญชีเปลี่ยนตาม (`SaveBrandRules`)

blackout และ holiday ที่ตั้งทับโพสต์ที่ตั้งเวลาไว้แล้วไม่หยุดโพสต์นั้น (worker ไม่ตรวจสองกฎนี้ตอนส่ง) ครั้งที่วางแผนไว้ของชุดโพสต์ซ้ำและสำเนาที่รออนุมัติ ซึ่งกฎเดิมยังเปิดให้ทุกบัญชี ถูกทำเครื่องหมาย `post_occurrences.ignore_periods` ใน transaction เดียวกับการบันทึก ชุดโพสต์ซ้ำจึงไม่นับ `blackout`/`holiday` ของครั้งนั้น (กฎอื่นยังนับ) คำตอบของ PUT ทั้งสองมี `newly_affected` บอกว่าการบันทึกครั้งนั้นครอบอะไรเพิ่ม (`series_id` = ครั้งของชุดที่ยังไม่มีสำเนา, `state` = `paused` หรือ `awaiting_approval`) โดย `count` นับต่อโพสต์ต่อบัญชี ส่วน `post_count` นับโพสต์หนึ่งรายการและครั้งที่วางแผนไว้หนึ่งครั้งเป็นหนึ่ง ไม่ว่าจะออกกี่บัญชี และ `posts` มีทุกบัญชีของ 20 รายการแรกที่นับแบบนี้ ก่อนอ่านว่ามีอะไรรออยู่ การบันทึกถือ `LockSeriesCreation` ของแบรนด์แล้วจึงล็อกแถว `post_series` เพื่อไม่ให้ชุดที่สร้างหรือสำเนาที่ทำในจังหวะเดียวกันตกหล่น

| Code | กฎ |
|---|---|
| `min_interval` | ห่างจากโพสต์อื่นของบัญชีอย่างน้อย `min_interval_minutes` (120) ทั้งก่อนและหลัง (ห่างเท่ากับพอดียอมได้) |
| `daily_limit` | `daily_post_limit` ต่อวันตามปฏิทินของ timezone ของกฎ (0 = ไม่จำกัด) |
| `reels_lead_time` | reel/short ต้องตั้งเวลาล่วงหน้าอย่างน้อย `reels_min_lead_minutes` (45) (ไม่ใช้กับ Publish now) |
| `duplicate_content` | `content_hash` เดียวกันบนบัญชีเดียวกัน ที่เวลาเผยแพร่ (หรือเวลาที่ตั้งไว้) ห่างจากเวลาของโพสต์นี้ไม่ถึง `duplicate_window_days` ทั้งก่อนและหลัง |
| `content_expired` | `posts.expires_at` < เวลาเผยแพร่ (เมื่อ `block_expired_content`) |
| `blackout` | `[{"weekday":[0..6],"from":"HH:MM","to":"HH:MM"}]` (0 = อาทิตย์, ช่วงข้ามคืนได้ เช่น 22:00–07:00 ของวันศุกร์บล็อกถึง 07:00 วันเสาร์, `from == to` = ทั้งวัน, ไม่ระบุ weekday = ทุกวัน) |
| `holiday` | วันที่ใน `holidays` ตาม timezone ของกฎ |
| `in_past` | เวลาที่เลือกผ่านไปแล้ว |
| `account_paused` / `queue_paused` / `emergency_stop` | queue pause ที่ active ครอบคลุม target (workspace / brand / brand+account / brand+content_kind เช่น reel, poster) emergency = `is_emergency` |

ทุก violation มีข้อความภาษาไทย (`Violation.Message`)

## API

```go
func NewService() *Service
type Target struct { WorkspaceID, BrandID, AccountID, PostID uuid.UUID; Format, ContentKind string; ContentHash []byte; ExpiresAt *time.Time }
func (s *Service) Rules(ctx, q, brandID, accountID uuid.UUID) (Rules, error)
func (s *Service) Validate(ctx, q, t Target, at time.Time) ([]Violation, error)
func (s *Service) ValidateNow(ctx, q, t Target) ([]Violation, error)
func (s *Service) NextAvailableSlot(ctx, q, t Target, after time.Time) (time.Time, error)
func (s *Service) AvailableSlots(ctx, q, t Target, after time.Time, n int) ([]time.Time, error) // "หาเวลาว่างสำหรับโพสต์อีก 5 เรื่อง"
func (s *Service) ReserveNextSlot(ctx, q, t Target, after time.Time) (time.Time, error)        // LockAccountSchedule + NextAvailableSlot
func (s *Service) NextCompliantTime(ctx, q, t Target, after time.Time) (time.Time, error)
func (s *Service) LockAccounts(ctx, q, ids ...uuid.UUID) error                                 // pg_advisory_xact_lock เรียงลำดับ id
func (s *Service) IsPaused(ctx, q, t Target) (bool, string, error)
func ResolveLocal(date, clock, tz string) (at time.Time, shifted bool, err error)
```

- **Slot**: `posting_slots` (weekday + local_time + timezone) slot ของบัญชี override slot ระดับแบรนด์ คำนวณด้วย `time.Date` ใน location ของ slot เวลาที่ไม่มีอยู่จริง (DST spring-forward) ถูกข้าม เวลาที่เกิดสองครั้ง (fall-back) ใช้ครั้งแรก ค้นหา 60 วัน
- **ไม่มี slot**: ใช้เวลาที่ผ่านกฎทุก 15 นาที เริ่มจาก now (+ lead time ของ reel) ปัดขึ้นเป็น 15 นาทีถัดไป ค้นหา 30 วัน
- **Concurrent reservation**: ผู้เรียกต้อง `LockAccounts` (หรือ `ReserveNextSlot`) แล้วบันทึกเวลาของ target ใน transaction เดียวกัน คนที่สองจะรอ lock และเห็นเวลาที่จองแล้ว

## Tests

`TestEvaluateRules` (26 กรณี: ระยะห่าง 2 ชั่วโมงทั้งสองฝั่ง, reels 45 นาที, daily limit ที่เที่ยงคืน Bangkok และข้ามเที่ยงคืน UTC, blackout ข้ามคืน, holiday ตาม timezone, expiry, duplicate, emergency stop), `TestResolveLocal` (Bangkok/UTC, สิ้นเดือน, America/New_York spring-forward 02:30→03:00 และ fall-back 01:30), `TestSlotTimes` (ข้ามสิ้นเดือน, ข้าม slot ที่ไม่มีอยู่จริง, fall-back), `TestSlotsFromRowsAccountOverride`, `TestGridAndFindSlots`, `TestMatchPause`, `TestBlackoutJSON`, `TestRulesFromRow`, DB: `TestNextAvailableSlotWithExistingTargets`, `TestNextAvailableSlotFallbackWithoutSlots`, `TestValidateDuplicateAndPause`, `TestConcurrentReservationGetsDistinctSlots`
