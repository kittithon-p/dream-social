// Package tcas keeps university admission deadlines (TCAS) per brand and plans reminder posts from them.
package tcas

import "time"

// Reminder offsets (MASTER_PROMPT section 9).
const (
	OffsetArticle = "article_published"
	OffsetOpen3d  = "before_open_3d"
	OffsetOpenDay = "open_day"
	OffsetClose7d = "before_close_7d"
	OffsetClose3d = "before_close_3d"
	OffsetClose1d = "before_close_1d"
	OffsetLastDay = "last_day"
)

const (
	defaultHour   = 9
	lastDayBuffer = 3 * time.Hour
	// minLead is how far in the future a reminder must be to be created.
	minLead = 10 * time.Minute
)

// Bangkok is the timezone of every TCAS date and time. Thailand has no daylight saving.
var Bangkok = loadBangkok()

func loadBangkok() *time.Location {
	l, err := time.LoadLocation("Asia/Bangkok")
	if err != nil {
		return time.FixedZone("Asia/Bangkok", 7*3600)
	}
	return l
}

// Window is the application period. Dates are midnight in Bangkok; times are offsets from midnight, nil when the
// announcement does not state them.
type Window struct {
	StartsOn  *time.Time
	StartTime *time.Duration
	EndsOn    time.Time
	EndTime   *time.Duration
}

// Deadline is the instant after which no reminder may go out: the closing time when it is known. When it is not, the
// start of the closing day is used, the latest instant known to be before the deadline. It is never a guessed time.
func (w Window) Deadline() (at time.Time, known bool) {
	if w.EndTime != nil {
		return w.EndsOn.Add(*w.EndTime), true
	}
	return w.EndsOn, false
}

// Closed reports that applications are over: nothing is planned any more.
func (w Window) Closed(now time.Time) bool {
	if w.EndTime != nil {
		return !now.Before(w.EndsOn.Add(*w.EndTime))
	}
	return !now.Before(w.EndsOn.AddDate(0, 0, 1))
}

// Slot is the planned instant of one offset. At is nil when a person has to decide (Reason says why).
type Slot struct {
	Offset string
	At     *time.Time
	Reason string
}

// Reasons of slots that need review.
const (
	ReasonNoClosingTime = "closing_time_unknown"
	ReasonTooEarlyClose = "closing_time_too_early"
)

// Plan computes every offset of an application window, past or future; the caller decides what is still possible.
// It is a pure function of the data, so planning the same data twice gives the same result.
func Plan(w Window, articlePublished *time.Time) []Slot {
	morning := func(d time.Time) time.Time { return d.Add(defaultHour * time.Hour) }
	var out []Slot
	add := func(offset string, at time.Time) { out = append(out, Slot{Offset: offset, At: &at}) }
	if articlePublished != nil {
		p := articlePublished.In(Bangkok)
		at := morning(time.Date(p.Year(), p.Month(), p.Day(), 0, 0, 0, 0, Bangkok))
		if at.Before(p) {
			at = p.Add(minLead)
		}
		add(OffsetArticle, at)
	}
	if w.StartsOn != nil {
		add(OffsetOpen3d, morning(w.StartsOn.AddDate(0, 0, -3)))
		at := morning(*w.StartsOn)
		if w.StartTime != nil && w.StartsOn.Add(*w.StartTime).After(at) {
			at = w.StartsOn.Add(*w.StartTime)
		}
		add(OffsetOpenDay, at)
	}
	add(OffsetClose7d, morning(w.EndsOn.AddDate(0, 0, -7)))
	add(OffsetClose3d, morning(w.EndsOn.AddDate(0, 0, -3)))
	add(OffsetClose1d, morning(w.EndsOn.AddDate(0, 0, -1)))
	if w.EndTime == nil {
		return append(out, Slot{Offset: OffsetLastDay, Reason: ReasonNoClosingTime})
	}
	at := morning(w.EndsOn)
	if latest := w.EndsOn.Add(*w.EndTime - lastDayBuffer); latest.Before(at) {
		at = latest
	}
	if at.Before(w.EndsOn) {
		return append(out, Slot{Offset: OffsetLastDay, Reason: ReasonTooEarlyClose})
	}
	add(OffsetLastDay, at)
	return out
}

// possible reports whether a reminder planned at may still be created.
func possible(w Window, at, now time.Time) bool {
	deadline, _ := w.Deadline()
	return at.After(now.Add(minLead)) && at.Before(deadline)
}
