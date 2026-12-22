package series

import (
	"strings"
	"testing"
	"time"
)

func TestRuleTimes(t *testing.T) {
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	locals := func(r Rule, zone string) string {
		got, err := r.Times(zone, now)
		if err != nil {
			return "error: " + err.Error()
		}
		var out []string
		for _, o := range got {
			out = append(out, o.Local)
		}
		return strings.Join(out, ",")
	}
	for name, c := range map[string]struct {
		rule Rule
		want string
	}{
		"weekly with an end": {Rule{Kind: KindWeekly, Start: "2027-01-04", Time: "09:00", Weekdays: []int{1}, Until: "2027-01-31"},
			"2027-01-04 09:00,2027-01-11 09:00,2027-01-18 09:00,2027-01-25 09:00"},
		"every second week, two days": {Rule{Kind: KindWeekly, Interval: 2, Start: "2027-01-04", Time: "09:00", Weekdays: []int{1, 3}, Count: 4},
			"2027-01-04 09:00,2027-01-06 09:00,2027-01-18 09:00,2027-01-20 09:00"},
		"month without a 31st is skipped": {Rule{Kind: KindMonthly, Start: "2027-01-31", Time: "10:00", Count: 3},
			"2027-01-31 10:00,2027-03-31 10:00,2027-05-31 10:00"},
		"dates, sorted and once": {Rule{Kind: KindDates, Dates: []string{"2027-02-02 10:00", "2027-02-01 10:00", "2027-02-02 10:00"}},
			"2027-02-01 10:00,2027-02-02 10:00"},
		"no end":    {Rule{Kind: KindDaily, Start: "2027-01-04", Time: "09:00"}, "error: give either a last date or a number of posts"},
		"past date": {Rule{Kind: KindDates, Dates: []string{"2026-01-01 10:00"}}, "error: 2026-01-01 10:00 has passed"},
	} {
		if got := locals(c.rule, "UTC"); got != c.want {
			t.Errorf("%s: %s", name, got)
		}
	}
	// 02:30 does not exist on the day New York moves its clocks: the next valid minute is used.
	got, err := Rule{Kind: KindDates, Dates: []string{"2027-03-14 02:30"}}.Times("America/New_York", now)
	if err != nil || got[0].At.Format(time.RFC3339) != "2027-03-14T07:00:00Z" {
		t.Fatalf("%v %v", got, err)
	}
}
