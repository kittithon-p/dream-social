package scheduling

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/store"
)

func mustLoc(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("load %s: %v", name, err)
	}
	return loc
}

func codes(vs []Violation) []string {
	out := []string{}
	for _, v := range vs {
		out = append(out, v.Code)
		if v.Message == "" {
			panic("violation without Thai message: " + v.Code)
		}
	}
	return out
}

func has(vs []Violation, code string) bool {
	for _, v := range vs {
		if v.Code == code {
			return true
		}
	}
	return false
}

func TestEvaluateRules(t *testing.T) {
	bkk := mustLoc(t, "Asia/Bangkok")
	base := DefaultRules()
	base.Timezone, base.Location = "Asia/Bangkok", bkk   // a brand in a zone away from UTC
	now := time.Date(2026, 12, 21, 3, 0, 0, 0, time.UTC) // 10:00 Bangkok
	at := now.Add(4 * time.Hour)                         // 14:00 Bangkok
	expired := at.Add(-time.Minute)
	later := at.Add(time.Minute)
	withLimit := base
	withLimit.DailyLimit = 2
	blackout := base
	blackout.Blackouts = []Blackout{{Weekdays: []int{int(time.Friday)}, From: "22:00", To: "07:00"}}
	holiday := base
	holiday.Holidays = map[string]bool{"2027-01-01": true}
	noExpiryBlock := base
	noExpiryBlock.BlockExpired = false
	fri := func(h, m int) time.Time { return time.Date(2026, 12, 25, h, m, 0, 0, bkk) } // Friday
	sat := func(h, m int) time.Time { return time.Date(2026, 12, 26, h, m, 0, 0, bkk) }

	cases := []struct {
		name  string
		rules Rules
		check Check
		want  []string
	}{
		{"clean", base, Check{At: at, Now: now}, []string{}},
		{"interval exactly 2h after is ok", base, Check{At: at, Now: now, Existing: []time.Time{at.Add(-2 * time.Hour)}}, []string{}},
		{"interval exactly 2h before is ok", base, Check{At: at, Now: now, Existing: []time.Time{at.Add(2 * time.Hour)}}, []string{}},
		{"interval 119m after previous", base, Check{At: at, Now: now, Existing: []time.Time{at.Add(-119 * time.Minute)}}, []string{CodeMinInterval}},
		{"interval 119m before next", base, Check{At: at, Now: now, Existing: []time.Time{at.Add(119 * time.Minute)}}, []string{CodeMinInterval}},
		{"reel 44m lead", base, Check{At: now.Add(44 * time.Minute), Now: now, Format: "reel"}, []string{CodeReelsLeadTime}},
		{"reel 45m lead ok", base, Check{At: now.Add(45 * time.Minute), Now: now, Format: "reel"}, []string{}},
		{"short via content kind", base, Check{At: now.Add(10 * time.Minute), Now: now, Format: "short"}, []string{CodeReelsLeadTime}},
		{"feed 10m lead ok", base, Check{At: now.Add(10 * time.Minute), Now: now, Format: "feed"}, []string{}},
		{"reel publish now skips lead", base, Check{At: now, Now: now, Format: "reel", Immediate: true}, []string{}},
		{"in the past", base, Check{At: now.Add(-time.Hour), Now: now}, []string{CodeInPast}},
		{"expired before slot", base, Check{At: at, Now: now, ExpiresAt: &expired}, []string{CodeContentExpired}},
		{"expires after slot ok", base, Check{At: at, Now: now, ExpiresAt: &later}, []string{}},
		{"expiry not enforced", noExpiryBlock, Check{At: at, Now: now, ExpiresAt: &expired}, []string{}},
		{"duplicate", base, Check{At: at, Now: now, Duplicate: true}, []string{CodeDuplicateContent}},
		{"emergency stop", base, Check{At: at, Now: now, PauseCode: CodeEmergencyStop}, []string{CodeEmergencyStop}},
		{"daily limit reached", withLimit, Check{At: at, Now: now, Existing: []time.Time{at.Add(-5 * time.Hour), at.Add(-3 * time.Hour)}}, []string{CodeDailyLimit}},
		// 23:30 and 00:30 Bangkok are different local days even though they are one hour apart in UTC
		{"daily limit resets at local midnight", withLimit,
			Check{At: time.Date(2026, 12, 23, 0, 30, 0, 0, bkk).Add(3 * time.Hour), Now: now,
				Existing: []time.Time{time.Date(2026, 12, 22, 20, 0, 0, 0, bkk), time.Date(2026, 12, 22, 23, 30, 0, 0, bkk)}}, []string{}},
		{"daily limit same local day across UTC midnight", withLimit,
			Check{At: time.Date(2026, 12, 22, 23, 0, 0, 0, bkk), Now: now, // 16:00Z
				Existing: []time.Time{time.Date(2026, 12, 22, 6, 30, 0, 0, bkk), time.Date(2026, 12, 22, 9, 0, 0, 0, bkk)}}, []string{CodeDailyLimit}},
		{"overnight blackout start", blackout, Check{At: fri(22, 0), Now: now}, []string{CodeBlackout}},
		{"overnight blackout before start", blackout, Check{At: fri(21, 59), Now: now}, []string{}},
		{"overnight blackout next morning", blackout, Check{At: sat(6, 59), Now: now}, []string{CodeBlackout}},
		{"overnight blackout ends", blackout, Check{At: sat(7, 0), Now: now}, []string{}},
		{"overnight blackout only listed weekday", blackout, Check{At: sat(23, 0), Now: now}, []string{}},
		// 2026-12-31T17:30Z is 2027-01-01 00:30 in Bangkok
		{"holiday in rule timezone", holiday, Check{At: time.Date(2026, 12, 31, 17, 30, 0, 0, time.UTC), Now: now}, []string{CodeHoliday}},
		{"day before holiday in rule timezone", holiday, Check{At: time.Date(2026, 12, 31, 16, 30, 0, 0, time.UTC), Now: now}, []string{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := codes(Evaluate(c.rules, c.check))
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %v want %v", got, c.want)
			}
		})
	}
}

func TestBlackoutJSON(t *testing.T) {
	var bs []Blackout
	if err := json.Unmarshal([]byte(`[{"weekday":[0,6],"from":"22:00","to":"07:00"},{"weekday":3,"from":"12:00","to":"13:00"},{"from":"01:00","to":"02:00"}]`), &bs); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(bs[0].Weekdays, []int{0, 6}) || !reflect.DeepEqual(bs[1].Weekdays, []int{3}) || bs[2].Weekdays != nil {
		t.Fatalf("weekdays: %+v", bs)
	}
	for _, b := range bs {
		if err := b.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	if err := (Blackout{From: "25:00", To: "07:00"}).Validate(); err == nil {
		t.Fatal("invalid clock accepted")
	}
	if err := (Blackout{Weekdays: []int{7}, From: "01:00", To: "02:00"}).Validate(); err == nil {
		t.Fatal("invalid weekday accepted")
	}
}

func TestRulesFromRow(t *testing.T) {
	row := store.PostingRule{Timezone: "America/New_York", MinIntervalMinutes: 90, DailyPostLimit: 3, ReelsMinLeadMinutes: 45, DuplicateWindowDays: 7,
		BlockExpiredContent: true, Blackouts: json.RawMessage(`[{"weekday":[1],"from":"00:00","to":"06:00"}]`)}
	r, err := RulesFromRow(row)
	if err != nil {
		t.Fatal(err)
	}
	if r.MinInterval != 90*time.Minute || r.DailyLimit != 3 || r.Location.String() != "America/New_York" || len(r.Blackouts) != 1 || r.DuplicateWindow != 7*24*time.Hour {
		t.Fatalf("rules: %+v", r)
	}
	if _, err := RulesFromRow(store.PostingRule{Timezone: "Mars/Olympus", Blackouts: json.RawMessage("[]")}); err == nil {
		t.Fatal("invalid timezone accepted")
	}
}

func TestResolveLocal(t *testing.T) {
	cases := []struct {
		name, date, clock, tz string
		want                  time.Time
		shifted               bool
	}{
		{"bangkok is utc+7", "2026-12-25", "09:00", "Asia/Bangkok", time.Date(2026, 12, 25, 2, 0, 0, 0, time.UTC), false},
		{"bangkok previous utc day", "2027-01-01", "06:30", "Asia/Bangkok", time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC), false},
		{"utc", "2026-12-25", "09:00", "UTC", time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC), false},
		{"end of february", "2027-02-28", "23:30", "Asia/Bangkok", time.Date(2027, 2, 28, 16, 30, 0, 0, time.UTC), false},
		{"new york winter", "2027-01-15", "09:00", "America/New_York", time.Date(2027, 1, 15, 14, 0, 0, 0, time.UTC), false},
		{"new york summer", "2027-07-15", "09:00", "America/New_York", time.Date(2027, 7, 15, 13, 0, 0, 0, time.UTC), false},
		{"spring forward gap moves to 03:00", "2027-03-14", "02:30", "America/New_York", time.Date(2027, 3, 14, 7, 0, 0, 0, time.UTC), true},
		{"fall back ambiguous uses first", "2027-11-07", "01:30", "America/New_York", time.Date(2027, 11, 7, 5, 30, 0, 0, time.UTC), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, shifted, err := ResolveLocal(c.date, c.clock, c.tz)
			if err != nil {
				t.Fatal(err)
			}
			if !got.Equal(c.want) || shifted != c.shifted {
				t.Fatalf("got %s shifted=%v want %s shifted=%v", got, shifted, c.want, c.shifted)
			}
		})
	}
	if _, _, err := ResolveLocal("2026-02-30", "09:00", "Asia/Bangkok"); err == nil {
		t.Fatal("invalid date accepted")
	}
}

func TestSlotTimes(t *testing.T) {
	bkk := mustLoc(t, "Asia/Bangkok")
	ny := mustLoc(t, "America/New_York")
	t.Run("bangkok weekly slots across month end", func(t *testing.T) {
		slots := []Slot{{Weekday: time.Monday, Hour: 9, Location: bkk}, {Weekday: time.Friday, Hour: 18, Minute: 30, Location: bkk}}
		from := time.Date(2027, 1, 29, 19, 0, 0, 0, bkk) // Friday after the 18:30 slot
		got := SlotTimes(slots, from, 10)
		want := []time.Time{time.Date(2027, 2, 1, 2, 0, 0, 0, time.UTC), time.Date(2027, 2, 5, 11, 30, 0, 0, time.UTC), time.Date(2027, 2, 8, 2, 0, 0, 0, time.UTC)}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("dst spring forward skips nonexistent slot", func(t *testing.T) {
		slots := []Slot{{Weekday: time.Sunday, Hour: 2, Minute: 30, Location: ny}}
		got := SlotTimes(slots, time.Date(2027, 3, 13, 0, 0, 0, 0, ny), 8)
		want := []time.Time{time.Date(2027, 3, 21, 6, 30, 0, 0, time.UTC)} // 2027-03-14 02:30 does not exist
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("dst fall back keeps wall clock", func(t *testing.T) {
		slots := []Slot{{Weekday: time.Sunday, Hour: 9, Location: ny}, {Weekday: time.Sunday, Hour: 1, Minute: 30, Location: ny}}
		got := SlotTimes(slots, time.Date(2027, 11, 1, 0, 0, 0, 0, ny), 13)
		want := []time.Time{
			time.Date(2027, 11, 7, 5, 30, 0, 0, time.UTC),  // 01:30 EDT, first occurrence
			time.Date(2027, 11, 7, 14, 0, 0, 0, time.UTC),  // 09:00 EST
			time.Date(2027, 11, 14, 6, 30, 0, 0, time.UTC), // 01:30 EST
			time.Date(2027, 11, 14, 14, 0, 0, 0, time.UTC),
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
}

func TestSlotsFromRowsAccountOverride(t *testing.T) {
	acct, other := uuid.New(), uuid.New()
	reel := "reel"
	row := func(acc *uuid.UUID, wd int16, h int64, kind *string) store.PostingSlot {
		s := store.PostingSlot{ID: uuid.New(), SocialAccountID: acc, Weekday: wd, Timezone: "Asia/Bangkok", ContentKind: kind, Enabled: true}
		s.LocalTime.Microseconds, s.LocalTime.Valid = h*3600*1_000_000, true
		return s
	}
	rows := []store.PostingSlot{row(nil, 1, 9, nil), row(&other, 2, 10, nil)}
	got, err := SlotsFromRows(rows, acct, "feed")
	if err != nil || len(got) != 1 || got[0].Hour != 9 {
		t.Fatalf("brand slots: %+v %v", got, err)
	}
	rows = append(rows, row(&acct, 3, 11, nil), row(&acct, 4, 12, &reel))
	got, _ = SlotsFromRows(rows, acct, "feed")
	if len(got) != 1 || got[0].Weekday != time.Wednesday {
		t.Fatalf("account override: %+v", got)
	}
	got, _ = SlotsFromRows(rows, acct, "reel")
	if len(got) != 2 {
		t.Fatalf("kind slots: %+v", got)
	}
}

func TestGridAndFindSlots(t *testing.T) {
	start := time.Date(2026, 12, 21, 3, 7, 0, 0, time.UTC)
	g := GridTimes(start, 15*time.Minute, 3)
	if !g[0].Equal(time.Date(2026, 12, 21, 3, 15, 0, 0, time.UTC)) || !g[2].Equal(time.Date(2026, 12, 21, 3, 45, 0, 0, time.UTC)) {
		t.Fatalf("grid %v", g)
	}
	r := DefaultRules()
	now := start
	cands := GridTimes(now, 15*time.Minute, 24*4)
	existing := []time.Time{time.Date(2026, 12, 21, 4, 0, 0, 0, time.UTC)}
	got, err := FindSlots(r, cands, Check{Now: now, Existing: existing}, 5)
	if err != nil {
		t.Fatal(err)
	}
	want := []time.Time{time.Date(2026, 12, 21, 6, 0, 0, 0, time.UTC), time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC), time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC), time.Date(2026, 12, 21, 14, 0, 0, 0, time.UTC)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	exp := now.Add(30 * time.Minute)
	if _, err := FindSlots(r, cands, Check{Now: now, Existing: existing, ExpiresAt: &exp}, 1); !errors.Is(err, ErrContentWouldExpire) {
		t.Fatalf("want ErrContentWouldExpire, got %v", err)
	}
}

func TestMatchPause(t *testing.T) {
	ws, brand, other, acct := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	reel, poster := "reel", "poster"
	scope := PauseScope{WorkspaceID: ws, BrandID: brand, AccountID: acct, ContentKind: "feed", Format: "feed"}
	reelScope := PauseScope{WorkspaceID: ws, BrandID: brand, AccountID: acct, ContentKind: "video", Format: "reel"}
	cases := []struct {
		name   string
		pauses []store.QueuePause
		scope  PauseScope
		want   string
	}{
		{"none", nil, scope, ""},
		{"emergency", []store.QueuePause{{WorkspaceID: ws, IsEmergency: true}}, scope, CodeEmergencyStop},
		{"workspace pause", []store.QueuePause{{WorkspaceID: ws}}, scope, CodeQueuePaused},
		{"brand pause", []store.QueuePause{{WorkspaceID: ws, BrandID: &brand}}, scope, CodeQueuePaused},
		{"other brand", []store.QueuePause{{WorkspaceID: ws, BrandID: &other}}, scope, ""},
		{"account pause", []store.QueuePause{{WorkspaceID: ws, BrandID: &brand, SocialAccountID: &acct}}, scope, CodeAccountPaused},
		{"reel pause does not stop feed", []store.QueuePause{{WorkspaceID: ws, BrandID: &brand, ContentKind: &reel}}, scope, ""},
		{"reel pause stops reel format", []store.QueuePause{{WorkspaceID: ws, BrandID: &brand, ContentKind: &reel}}, reelScope, CodeQueuePaused},
		{"poster pause", []store.QueuePause{{WorkspaceID: ws, BrandID: &brand, ContentKind: &poster}}, PauseScope{WorkspaceID: ws, BrandID: brand, AccountID: acct, ContentKind: "poster", Format: "feed"}, CodeQueuePaused},
		{"strongest wins", []store.QueuePause{{WorkspaceID: ws, BrandID: &brand}, {WorkspaceID: ws, IsEmergency: true}}, scope, CodeEmergencyStop},
		{"other workspace", []store.QueuePause{{WorkspaceID: uuid.New(), IsEmergency: true}}, scope, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got, _ := MatchPause(c.pauses, c.scope); got != c.want {
				t.Fatalf("got %q want %q", got, c.want)
			}
		})
	}
	if !has(Evaluate(DefaultRules(), Check{At: time.Now().Add(time.Hour), Now: time.Now(), PauseCode: CodeAccountPaused}), CodeAccountPaused) {
		t.Fatal("pause code not reported")
	}
}

func TestStrictExpiryBlocksSchedulingEvenWhenTheRuleDoesNot(t *testing.T) {
	r := DefaultRules()
	r.BlockExpired = false
	at := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	expired := at.Add(-time.Hour)
	c := Check{At: at, Now: at.Add(-2 * time.Hour), ExpiresAt: &expired}
	if len(Evaluate(r, c)) != 0 {
		t.Fatal("the brand allows expired content")
	}
	c.StrictExpiry = true
	if v := Evaluate(r, c); len(v) != 1 || v[0].Code != CodeContentExpired {
		t.Fatalf("violations = %v", v)
	}
}
