// Package scheduling implements the smart scheduling engine (master prompt §6.6, docs/ARCHITECTURE.md §12): posting
// rules (minimum interval, daily limit, Reels lead time, duplicates, content expiry, blackouts, holidays), posting slots
// (DST-safe local wall-clock times), queue pauses and emergency stop.
//
// The rule evaluation (Evaluate, FindSlots, SlotTimes, MatchPause) is pure and table-tested; Service loads rules,
// slots, pauses and the account's existing targets from PostgreSQL.
package scheduling

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Violation codes. They are stable API values (content-api returns them to the client).
const (
	CodeMinInterval      = "min_interval"
	CodeDailyLimit       = "daily_limit"
	CodeReelsLeadTime    = "reels_lead_time"
	CodeDuplicateContent = "duplicate_content"
	CodeContentExpired   = "content_expired"
	CodeBlackout         = "blackout"
	CodeHoliday          = "holiday"
	CodeInPast           = "in_past"
	CodeAccountPaused    = "account_paused"
	CodeQueuePaused      = "queue_paused"
	CodeEmergencyStop    = "emergency_stop"
)

// DefaultTimezone applies when neither the brand nor its workspace names a zone. No country is assumed.
const DefaultTimezone = "UTC"

// Violation is one broken rule with a Thai message for the UI.
type Violation struct {
	Code    string         `json:"code"`
	Params  map[string]any `json:"params,omitempty"`
	Message string         `json:"message"` // English; clients show their own text for Code
}

// NewViolation builds a violation; the texts of the codes are ruleCodes in the web dictionary.
func NewViolation(code string, params map[string]any) Violation {
	return Violation{Code: code, Params: params, Message: locales.English("ruleCodes", code, params)}
}

// ErrContentWouldExpire is returned when no compliant slot exists before the content's expiry.
var ErrContentWouldExpire = errors.New("scheduling: content expires before any available slot")

// ErrNoSlot is returned when no compliant slot exists within the search horizon.
var ErrNoSlot = errors.New("scheduling: no available slot within the search horizon")

// Blackout is a recurring local-time window in which nothing may be published. From > To means an overnight range
// (22:00-07:00 blocks 22:00 of the listed weekday until 07:00 of the next day). From == To blocks the whole day.
// An empty weekday list means every day.
type Blackout struct {
	Weekdays []int  `json:"weekday"`
	From     string `json:"from"`
	To       string `json:"to"`
}

// UnmarshalJSON accepts "weekday" as a single number or an array.
func (b *Blackout) UnmarshalJSON(data []byte) error {
	var raw struct {
		Weekday json.RawMessage `json:"weekday"`
		From    string          `json:"from"`
		To      string          `json:"to"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	b.From, b.To, b.Weekdays = raw.From, raw.To, nil
	w := strings.TrimSpace(string(raw.Weekday))
	switch {
	case w == "" || w == "null":
	case strings.HasPrefix(w, "["):
		if err := json.Unmarshal(raw.Weekday, &b.Weekdays); err != nil {
			return err
		}
	default:
		var one int
		if err := json.Unmarshal(raw.Weekday, &one); err != nil {
			return err
		}
		b.Weekdays = []int{one}
	}
	return nil
}

// Validate checks the weekday numbers (0 = Sunday) and HH:MM clock values.
func (b Blackout) Validate() error {
	for _, d := range b.Weekdays {
		if d < 0 || d > 6 {
			return fmt.Errorf("weekday %d out of range 0-6", d)
		}
	}
	if _, err := ParseClock(b.From); err != nil {
		return err
	}
	_, err := ParseClock(b.To)
	return err
}

func (b Blackout) hasWeekday(d time.Weekday) bool {
	if len(b.Weekdays) == 0 {
		return true
	}
	for _, w := range b.Weekdays {
		if w == int(d) {
			return true
		}
	}
	return false
}

// contains reports whether the local wall-clock instant falls inside the blackout.
func (b Blackout) contains(local time.Time) bool {
	from, err1 := ParseClock(b.From)
	to, err2 := ParseClock(b.To)
	if err1 != nil || err2 != nil {
		return false
	}
	m := local.Hour()*60 + local.Minute()
	switch {
	case from == to:
		return b.hasWeekday(local.Weekday())
	case from < to:
		return b.hasWeekday(local.Weekday()) && m >= from && m < to
	default: // overnight
		if m >= from && b.hasWeekday(local.Weekday()) {
			return true
		}
		return m < to && b.hasWeekday(local.AddDate(0, 0, -1).Weekday())
	}
}

// ParseClock parses "HH:MM" (24h) into minutes after midnight.
func ParseClock(s string) (int, error) {
	h, m, ok := strings.Cut(strings.TrimSpace(s), ":")
	if !ok || len(h) == 0 || len(h) > 2 || len(m) != 2 {
		return 0, fmt.Errorf("invalid time %q (want HH:MM)", s)
	}
	hh, err1 := strconv.Atoi(h)
	mm, err2 := strconv.Atoi(m)
	if err1 != nil || err2 != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 {
		return 0, fmt.Errorf("invalid time %q (want HH:MM)", s)
	}
	return hh*60 + mm, nil
}

// Rules are the effective posting rules of one social account (see Service.Rules).
type Rules struct {
	Timezone        string
	Location        *time.Location
	MinInterval     time.Duration
	DailyLimit      int // 0 = unlimited, counted per local calendar day of Location
	ReelsLead       time.Duration
	DuplicateWindow time.Duration
	BlockExpired    bool
	Blackouts       []Blackout
	Holidays        map[string]bool // "2006-01-02" dates in Location
}

// DefaultRules apply until a brand sets its own (master prompt §6.6). Callers that know the brand's time zone set it.
func DefaultRules() Rules {
	return Rules{Timezone: DefaultTimezone, Location: time.UTC, MinInterval: 120 * time.Minute, ReelsLead: 45 * time.Minute,
		DuplicateWindow: 30 * 24 * time.Hour, BlockExpired: true, Holidays: map[string]bool{}}
}

// RulesFromRow converts a posting_rules row.
func RulesFromRow(row store.PostingRule) (Rules, error) {
	tz := row.Timezone
	if tz == "" {
		tz = DefaultTimezone
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return Rules{}, fmt.Errorf("scheduling: invalid timezone %q: %w", tz, err)
	}
	r := Rules{Timezone: tz, Location: loc, MinInterval: time.Duration(row.MinIntervalMinutes) * time.Minute,
		DailyLimit: int(row.DailyPostLimit), ReelsLead: time.Duration(row.ReelsMinLeadMinutes) * time.Minute,
		DuplicateWindow: time.Duration(row.DuplicateWindowDays) * 24 * time.Hour, BlockExpired: row.BlockExpiredContent,
		Holidays: map[string]bool{}}
	if len(row.Blackouts) > 0 {
		if err := json.Unmarshal(row.Blackouts, &r.Blackouts); err != nil {
			return Rules{}, fmt.Errorf("scheduling: invalid blackouts: %w", err)
		}
	}
	for _, d := range row.Holidays {
		if d.Valid {
			r.Holidays[d.Time.Format(time.DateOnly)] = true
		}
	}
	return r, nil
}

// SparePeriods drops what blackout periods and holidays say, for a time that was planned before they were set.
func SparePeriods(vs []Violation) []Violation {
	return slices.DeleteFunc(vs, func(v Violation) bool { return v.Code == CodeBlackout || v.Code == CodeHoliday })
}

// Closed reports whether nothing may be published at this instant: inside a blackout period or on a holiday.
func (r Rules) Closed(at time.Time) bool {
	loc := r.Location
	if loc == nil {
		loc = time.UTC
	}
	local := at.In(loc)
	for _, b := range r.Blackouts {
		if b.contains(local) {
			return true
		}
	}
	return r.Holidays[local.Format(time.DateOnly)]
}

// IsShortVideo reports whether a target is a Reel/Short (subject to the lead-time rule).
func IsShortVideo(format, contentKind string) bool {
	return format == "reel" || format == "short" || contentKind == "reel"
}

// Check is the input of Evaluate for one candidate instant.
type Check struct {
	At           time.Time
	Now          time.Time
	Format       string // post_targets.content_format
	ContentKind  string // posts.content_kind
	ExpiresAt    *time.Time
	StrictExpiry bool        // the expiry holds even when the brand rule does not block expired content
	Existing     []time.Time // effective times of the account's other live targets
	Duplicate    bool        // same content hash already on this account within the duplicate window
	PauseCode    string      // "", account_paused, queue_paused or emergency_stop
	Immediate    bool        // publish now: skip in_past and the Reels lead time
}

// Evaluate returns every rule the candidate breaks, in a stable order.
func Evaluate(r Rules, c Check) []Violation {
	var out []Violation
	add := func(code string, params map[string]any) { out = append(out, NewViolation(code, params)) }
	loc := r.Location
	if loc == nil {
		loc = time.UTC
	}
	at := c.At
	if c.PauseCode != "" {
		add(c.PauseCode, nil)
	}
	if !c.Immediate && at.Before(c.Now.Add(-time.Minute)) {
		add(CodeInPast, nil)
	}
	if !c.Immediate && r.ReelsLead > 0 && IsShortVideo(c.Format, c.ContentKind) && at.Before(c.Now.Add(r.ReelsLead)) {
		add(CodeReelsLeadTime, map[string]any{"minutes": int(r.ReelsLead / time.Minute)})
	}
	if (r.BlockExpired || c.StrictExpiry) && c.ExpiresAt != nil && c.ExpiresAt.Before(at) {
		add(CodeContentExpired, nil)
	}
	local := at.In(loc)
	for _, b := range r.Blackouts {
		if b.contains(local) {
			add(CodeBlackout, map[string]any{"from": b.From, "to": b.To, "zone": r.Timezone})
			break
		}
	}
	if r.Holidays[local.Format(time.DateOnly)] {
		add(CodeHoliday, map[string]any{"date": local.Format(time.DateOnly)})
	}
	if r.MinInterval > 0 {
		for _, e := range c.Existing {
			d := at.Sub(e)
			if d < 0 {
				d = -d
			}
			if d < r.MinInterval {
				add(CodeMinInterval, map[string]any{"minutes": int(r.MinInterval / time.Minute)})
				break
			}
		}
	}
	if r.DailyLimit > 0 {
		day := local.Format(time.DateOnly)
		n := 0
		for _, e := range c.Existing {
			if e.In(loc).Format(time.DateOnly) == day {
				n++
			}
		}
		if n+1 > r.DailyLimit {
			add(CodeDailyLimit, map[string]any{"limit": r.DailyLimit, "date": day})
		}
	}
	if c.Duplicate {
		add(CodeDuplicateContent, map[string]any{"days": int(r.DuplicateWindow / (24 * time.Hour))})
	}
	return out
}

// Codes joins violation codes with commas (used in API error details).
func Codes(vs []Violation) string {
	parts := make([]string, len(vs))
	for i, v := range vs {
		parts[i] = v.Code
	}
	return strings.Join(parts, ",")
}
