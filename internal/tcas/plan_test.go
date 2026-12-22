package tcas

import (
	"testing"
	"time"
)

func day(y, m, d int) time.Time { return time.Date(y, time.Month(m), d, 0, 0, 0, 0, Bangkok) }

func at(offset string, slots []Slot) (string, string) {
	for _, s := range slots {
		if s.Offset == offset {
			if s.At == nil {
				return "", s.Reason
			}
			return s.At.In(Bangkok).Format("2006-01-02 15:04"), s.Reason
		}
	}
	return "-", ""
}

func TestPlanOffsets(t *testing.T) {
	start, end, closing := day(2027, 1, 10), day(2027, 1, 31), 16*time.Hour+30*time.Minute
	published := time.Date(2026, 12, 22, 8, 0, 0, 0, Bangkok)
	slots := Plan(Window{StartsOn: &start, EndsOn: end, EndTime: &closing}, &published)
	for offset, want := range map[string]string{
		OffsetArticle: "2026-12-22 09:00", OffsetOpen3d: "2027-01-07 09:00", OffsetOpenDay: "2027-01-10 09:00",
		OffsetClose7d: "2027-01-24 09:00", OffsetClose3d: "2027-01-28 09:00", OffsetClose1d: "2027-01-30 09:00", OffsetLastDay: "2027-01-31 09:00",
	} {
		if got, _ := at(offset, slots); got != want {
			t.Errorf("%s = %s, want %s", offset, got, want)
		}
	}
}

func TestPlanUnknownAndEarlyClosingTime(t *testing.T) {
	end := day(2027, 1, 31)
	slots := Plan(Window{EndsOn: end}, nil)
	if got, reason := at(OffsetLastDay, slots); got != "" || reason != ReasonNoClosingTime {
		t.Fatalf("unknown closing time: %q %q", got, reason)
	}
	if got, _ := at(OffsetOpenDay, slots); got != "-" {
		t.Fatal("no opening date, no opening reminder")
	}
	noon := 11 * time.Hour
	if got, _ := at(OffsetLastDay, Plan(Window{EndsOn: end, EndTime: &noon}, nil)); got != "2027-01-31 08:00" {
		t.Fatalf("buffer before closing: %s", got)
	}
	night := time.Hour
	if _, reason := at(OffsetLastDay, Plan(Window{EndsOn: end, EndTime: &night}, nil)); reason != ReasonTooEarlyClose {
		t.Fatal(reason)
	}
}

func TestPossibleOnlyFutureAndBeforeDeadline(t *testing.T) {
	end := day(2027, 1, 31)
	w := Window{EndsOn: end}
	now := time.Date(2027, 1, 29, 12, 0, 0, 0, Bangkok)
	var got []string
	for _, s := range Plan(w, nil) {
		if s.At != nil && possible(w, *s.At, now) {
			got = append(got, s.Offset)
		}
	}
	if len(got) != 1 || got[0] != OffsetClose1d {
		t.Fatalf("possible = %v", got)
	}
	// Unknown closing time: never later than the start of the closing day.
	if possible(w, end.Add(9*time.Hour), now) {
		t.Fatal("reminder on the closing day without a known time")
	}
	if w.Closed(end.Add(23*time.Hour)) || !w.Closed(end.AddDate(0, 0, 1)) {
		t.Fatal("closed")
	}
}
