package series

import (
	"fmt"
	"slices"
	"time"

	"github.com/kittithon-p/dream-social/internal/scheduling"
)

// Kinds of repetition.
const (
	KindDates   = "dates" // the listed local times (FR-CMP-034)
	KindDaily   = "daily"
	KindWeekly  = "weekly"
	KindMonthly = "monthly"
)

// Limits of one series. A repeating series needs an end: a last date or a number of posts.
const (
	maxDates     = 50
	maxCount     = 100
	maxPerSeries = 366
	maxInterval  = 12
	localLayout  = "2006-01-02 15:04"
)

// Rule says when a series posts. Times are wall-clock times in the series' time zone.
type Rule struct {
	Kind     string   `json:"kind"`
	Dates    []string `json:"dates,omitempty"`    // "YYYY-MM-DD HH:MM", kind dates
	Start    string   `json:"start,omitempty"`    // YYYY-MM-DD
	Time     string   `json:"time,omitempty"`     // HH:MM
	Interval int      `json:"interval,omitempty"` // every n days, weeks or months (default 1)
	Weekdays []int    `json:"weekdays,omitempty"` // weekly; 0 = Sunday (default: the day of Start)
	Until    string   `json:"until,omitempty"`    // last date, YYYY-MM-DD
	Count    int      `json:"count,omitempty"`    // number of posts
}

// Occurrence is one time of a series.
type Occurrence struct {
	Local string    `json:"local"`
	At    time.Time `json:"at"`
}

// Times lists the times of a rule after now, in order. A time the zone skips (summer time) moves to the next valid
// minute; a month without the day of a monthly rule is left out.
func (r Rule) Times(zone string, now time.Time) ([]Occurrence, error) {
	switch r.Kind {
	case KindDates:
		return r.dates(zone, now)
	case KindDaily, KindWeekly, KindMonthly:
		return r.repeat(zone, now)
	}
	return nil, fmt.Errorf("unknown kind %q", r.Kind)
}

func resolve(date, clock, zone string) (Occurrence, error) {
	at, _, err := scheduling.ResolveLocal(date, clock, zone)
	if err != nil {
		return Occurrence{}, err
	}
	return Occurrence{Local: date + " " + clock, At: at}, nil
}

func (r Rule) dates(zone string, now time.Time) ([]Occurrence, error) {
	if len(r.Dates) == 0 || len(r.Dates) > maxDates {
		return nil, fmt.Errorf("give 1 to %d dates", maxDates)
	}
	var out []Occurrence
	seen := map[string]bool{}
	for _, d := range r.Dates {
		t, err := time.Parse(localLayout, d)
		if err != nil {
			return nil, fmt.Errorf("dates are YYYY-MM-DD HH:MM")
		}
		o, err := resolve(t.Format(time.DateOnly), t.Format("15:04"), zone)
		if err != nil {
			return nil, err
		}
		if !o.At.After(now) {
			return nil, fmt.Errorf("%s has passed", d)
		}
		if !seen[o.Local] {
			seen[o.Local] = true
			out = append(out, o)
		}
	}
	slices.SortFunc(out, func(a, b Occurrence) int { return a.At.Compare(b.At) })
	return out, nil
}

func (r Rule) repeat(zone string, now time.Time) ([]Occurrence, error) {
	start, err := time.Parse(time.DateOnly, r.Start)
	if err != nil {
		return nil, fmt.Errorf("start is YYYY-MM-DD")
	}
	if _, err := scheduling.ParseClock(r.Time); err != nil {
		return nil, err
	}
	interval := max(r.Interval, 1)
	if interval > maxInterval {
		return nil, fmt.Errorf("the interval is at most %d", maxInterval)
	}
	if (r.Until == "") == (r.Count == 0) {
		return nil, fmt.Errorf("give either a last date or a number of posts")
	}
	if r.Count < 0 || r.Count > maxCount {
		return nil, fmt.Errorf("at most %d posts", maxCount)
	}
	last := start.AddDate(1, 0, 0)
	if r.Until != "" {
		until, err := time.Parse(time.DateOnly, r.Until)
		if err != nil || until.Before(start) || until.After(last) {
			return nil, fmt.Errorf("the last date is within a year of the start")
		}
		last = until
	} else {
		// A count bounds the series; this only stops a loop that can never fill it.
		last = start.AddDate(10, 0, 0)
	}
	days := slices.Clone(r.Weekdays)
	for _, d := range days {
		if d < 0 || d > 6 {
			return nil, fmt.Errorf("weekdays are 0 (Sunday) to 6")
		}
	}
	if len(days) == 0 {
		days = []int{int(start.Weekday())}
	}
	// Weeks are counted from the Sunday of the start's week.
	week0 := start.AddDate(0, 0, -int(start.Weekday()))
	var out []Occurrence
	for d := start; !d.After(last) && len(out) < maxPerSeries && (r.Count == 0 || len(out) < r.Count); d = d.AddDate(0, 0, 1) {
		days2 := int(d.Sub(start).Hours() / 24)
		var match bool
		switch r.Kind {
		case KindDaily:
			match = days2%interval == 0
		case KindWeekly:
			match = slices.Contains(days, int(d.Weekday())) && (int(d.Sub(week0).Hours()/24)/7)%interval == 0
		case KindMonthly:
			months := (d.Year()-start.Year())*12 + int(d.Month()) - int(start.Month())
			match = d.Day() == start.Day() && months%interval == 0
		}
		if !match {
			continue
		}
		o, err := resolve(d.Format(time.DateOnly), r.Time, zone)
		if err != nil {
			return nil, err
		}
		if o.At.After(now) {
			out = append(out, o)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("the rule gives no time in the future")
	}
	return out, nil
}
