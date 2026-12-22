package scheduling

import (
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/store"
)

// Slot is a recurring posting time: weekday + local wall-clock time in an IANA zone.
type Slot struct {
	Weekday     time.Weekday
	Hour        int
	Minute      int
	Location    *time.Location
	ContentKind string // "" = any kind
}

// LocalTime builds the instant of a local wall-clock time. ok is false when the time does not exist in loc (DST
// spring-forward gap); for ambiguous times (fall-back) Go picks the first occurrence (the pre-transition offset).
func LocalTime(y int, m time.Month, d, hour, minute int, loc *time.Location) (t time.Time, ok bool) {
	t = time.Date(y, m, d, hour, minute, 0, 0, loc)
	return t, t.Hour() == hour && t.Minute() == minute
}

// ResolveLocal converts a user-picked local date ("2006-01-02") and clock ("15:04") in tz to UTC. A time inside a
// DST gap is moved forward to the next valid instant and shifted is true (the UI shows a warning).
func ResolveLocal(date, clock, tz string) (at time.Time, shifted bool, err error) {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("invalid timezone %q", tz)
	}
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("invalid date %q", date)
	}
	mins, err := ParseClock(clock)
	if err != nil {
		return time.Time{}, false, err
	}
	t, ok := LocalTime(d.Year(), d.Month(), d.Day(), mins/60, mins%60, loc)
	if ok {
		return t.UTC(), false, nil
	}
	// time.Date normalises a gap time using the pre-transition offset, which lands after the gap; step back to the
	// first valid minute after the gap.
	probe := time.Date(d.Year(), d.Month(), d.Day(), mins/60, mins%60, 0, 0, time.UTC)
	for i := 1; i <= 180; i++ {
		c := probe.Add(time.Duration(i) * time.Minute)
		if lt, ok := LocalTime(c.Year(), c.Month(), c.Day(), c.Hour(), c.Minute(), loc); ok {
			return lt.UTC(), true, nil
		}
	}
	return t.UTC(), true, nil
}

// SlotsFromRows converts posting_slots rows for one account and content kind. Account-specific slots override the
// brand-wide ones: when the account has its own slots only those are used.
func SlotsFromRows(rows []store.PostingSlot, accountID uuid.UUID, kind string) ([]Slot, error) {
	var own, brand []Slot
	for _, r := range rows {
		if !r.Enabled || !r.LocalTime.Valid {
			continue
		}
		if r.ContentKind != nil && *r.ContentKind != kind {
			continue
		}
		loc, err := time.LoadLocation(r.Timezone)
		if err != nil {
			return nil, fmt.Errorf("scheduling: slot %s has invalid timezone %q", r.ID, r.Timezone)
		}
		secs := r.LocalTime.Microseconds / 1_000_000
		s := Slot{Weekday: time.Weekday(r.Weekday), Hour: int(secs / 3600), Minute: int(secs % 3600 / 60), Location: loc}
		if r.ContentKind != nil {
			s.ContentKind = *r.ContentKind
		}
		switch {
		case r.SocialAccountID == nil:
			brand = append(brand, s)
		case *r.SocialAccountID == accountID:
			own = append(own, s)
		}
	}
	if len(own) > 0 {
		return own, nil
	}
	return brand, nil
}

// SlotTimes expands slots into sorted unique instants at or after from, for the given number of local days.
// Nonexistent local times (DST gaps) are skipped.
func SlotTimes(slots []Slot, from time.Time, days int) []time.Time {
	seen := map[int64]bool{}
	var out []time.Time
	for _, s := range slots {
		loc := s.Location
		if loc == nil {
			loc = time.UTC
		}
		start := from.In(loc)
		for i := 0; i <= days; i++ {
			day := time.Date(start.Year(), start.Month(), start.Day()+i, 12, 0, 0, 0, loc)
			if day.Weekday() != s.Weekday {
				continue
			}
			t, ok := LocalTime(day.Year(), day.Month(), day.Day(), s.Hour, s.Minute, loc)
			if !ok || t.Before(from) || seen[t.Unix()] {
				continue
			}
			seen[t.Unix()] = true
			out = append(out, t.UTC())
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out
}

// GridTimes is the fallback when no slots are configured: every step from start (rounded up to the step) for count
// candidates.
func GridTimes(start time.Time, step time.Duration, count int) []time.Time {
	t := start.UTC().Truncate(step)
	if t.Before(start) {
		t = t.Add(step)
	}
	out := make([]time.Time, 0, count)
	for range count {
		out = append(out, t)
		t = t.Add(step)
	}
	return out
}

// FindSlots returns up to n candidates that break no time rule. Each chosen instant counts as an existing post for
// the following ones. Pause and duplicate checks are not time dependent and are ignored here.
func FindSlots(r Rules, cands []time.Time, base Check, n int) ([]time.Time, error) {
	existing := append([]time.Time(nil), base.Existing...)
	var out []time.Time
	for _, at := range cands {
		if len(out) >= n {
			break
		}
		c := base
		c.At, c.Existing, c.PauseCode, c.Duplicate = at, existing, "", false
		vs := Evaluate(r, c)
		if len(vs) == 0 {
			out = append(out, at)
			existing = append(existing, at)
			continue
		}
		for _, v := range vs {
			if v.Code == CodeContentExpired { // later candidates expire too
				if len(out) == 0 {
					return nil, ErrContentWouldExpire
				}
				return out, nil
			}
		}
	}
	if len(out) == 0 {
		return nil, ErrNoSlot
	}
	return out, nil
}
