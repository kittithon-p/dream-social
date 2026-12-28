// Package automation runs trigger/condition/action rules of a brand with history, duplicate and loop protection.
package automation

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Triggers that can be used. Other triggers of the master prompt are not available yet and are rejected.
const (
	TriggerArticlePublished   = "article_published"
	TriggerArticleUpdated     = "article_updated"
	TriggerArticleUnpublished = "article_unpublished"
	TriggerScheduled          = "scheduled_time"
	TriggerDeadline           = "deadline_approaching"
	TriggerPostPublished      = "post_published"
	TriggerPostFailed         = "post_failed"
	TriggerTokenExpiring      = "token_expiring" //nolint:gosec // G101: trigger name, not a credential
	TriggerWebhook            = "webhook_received"
	TriggerEngagement         = "engagement_threshold"
)

var triggers = []string{TriggerArticlePublished, TriggerArticleUpdated, TriggerArticleUnpublished, TriggerScheduled, TriggerDeadline,
	TriggerPostPublished, TriggerPostFailed, TriggerTokenExpiring,
	TriggerWebhook, TriggerEngagement}

// Actions.
const (
	ActionCreateDraft     = "create_draft"
	ActionRequestApproval = "request_approval"
	ActionSchedulePost    = "schedule_post"
	ActionNotify          = "send_notification"
	ActionCancelPosts     = "cancel_post"
	ActionWebhook         = "call_webhook"
	ActionUpdatePost      = "update_post"
	ActionReminder        = "create_reminder"
)

// TriggerConfig holds the settings of time based triggers.
type TriggerConfig struct {
	Time       string  `json:"time,omitempty"`        // scheduled_time: "HH:MM" in the brand timezone
	Weekdays   []int   `json:"weekdays,omitempty"`    // scheduled_time: 0 (Sunday) - 6; empty = every day
	DaysBefore int     `json:"days_before,omitempty"` // deadline_approaching, token_expiring
	Metric     string  `json:"metric,omitempty"`      // engagement_threshold
	AtLeast    float64 `json:"at_least,omitempty"`    // engagement_threshold; a percentage for engagement_rate
	WindowDays int     `json:"window_days,omitempty"` // engagement_threshold: posts published this recently (default 7)
}

// Condition compares one field of the event. All conditions must hold; "any" holds when one of its members does.
type Condition struct {
	Field string      `json:"field,omitempty"`
	Op    string      `json:"op,omitempty"`
	Value string      `json:"value,omitempty"`
	Any   []Condition `json:"any,omitempty"`
}

// Action is one step; which members are used depends on the type.
type Action struct {
	Type       string      `json:"type"`
	AccountIDs []uuid.UUID `json:"account_ids,omitempty"` // create_draft; empty = every active account of the brand
	Template   string      `json:"template,omitempty"`    // create_draft: {{title}} {{url}} {{excerpt}}
	UseAI      bool        `json:"use_ai,omitempty"`      // create_draft: let AI write the captions
	Message    string      `json:"message,omitempty"`     // send_notification
	WebhookID  *uuid.UUID  `json:"webhook_id,omitempty"`  // call_webhook
	DaysBefore int         `json:"days_before,omitempty"` // create_reminder: days before the article's deadline
	// AttachPicture puts the picture of the article on the draft (create_draft). Off unless chosen: the picture may
	// belong to someone else.
	AttachPicture bool `json:"attach_picture,omitempty"`
}

// Facts is what conditions are evaluated against.
type Facts struct {
	Title, Text     string
	Tags            []string
	Platforms       []string
	ContentStatus   string
	ApprovalStatus  string
	HasMedia        bool
	BudgetRemaining *float64  // USD; nil = unknown
	Now             time.Time // in the brand timezone
}

var operators = map[string][]string{
	"platform":         {"is", "is_not"},
	"category":         {"is", "is_not"},
	"tag":              {"has", "has_not"},
	"keyword":          {"contains", "not_contains"},
	"date":             {"before", "after", "weekday_is"},
	"time":             {"before", "after"},
	"approval_status":  {"is", "is_not"},
	"content_status":   {"is", "is_not"},
	"media_available":  {"is"},
	"budget_remaining": {"at_least"},
}

func validateCondition(c Condition, depth int) error {
	if len(c.Any) > 0 {
		if depth > 0 || c.Field != "" {
			return fmt.Errorf("\"any\" groups cannot be nested or mixed with a field")
		}
		for _, m := range c.Any {
			if err := validateCondition(m, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	ops, ok := operators[c.Field]
	if !ok {
		return fmt.Errorf("unknown condition field %q", c.Field)
	}
	if !slices.Contains(ops, c.Op) {
		return fmt.Errorf("%s supports %s", c.Field, strings.Join(ops, ", "))
	}
	var err error
	switch {
	case c.Value == "":
		return fmt.Errorf("%s needs a value", c.Field)
	case c.Field == "date" && c.Op != "weekday_is":
		_, err = time.Parse(time.DateOnly, c.Value)
	case c.Field == "date":
		var n int
		if n, err = strconv.Atoi(c.Value); err == nil && (n < 0 || n > 6) {
			err = fmt.Errorf("weekday")
		}
	case c.Field == "time":
		_, err = time.Parse("15:04", c.Value)
	case c.Field == "budget_remaining":
		_, err = strconv.ParseFloat(c.Value, 64)
	}
	if err != nil {
		return fmt.Errorf("invalid value for %s", c.Field)
	}
	return nil
}

func hasFold(list []string, v string) bool {
	return slices.ContainsFunc(list, func(x string) bool { return strings.EqualFold(x, v) })
}

// holds evaluates one condition. An unknown value never satisfies it.
func holds(c Condition, f Facts) bool {
	if len(c.Any) > 0 {
		return slices.ContainsFunc(c.Any, func(m Condition) bool { return holds(m, f) })
	}
	var is bool
	switch c.Field {
	case "platform":
		is = hasFold(f.Platforms, c.Value)
	case "category": // the first tag is the primary one
		is = len(f.Tags) > 0 && strings.EqualFold(f.Tags[0], c.Value)
	case "tag":
		is = hasFold(f.Tags, c.Value)
	case "keyword":
		is = strings.Contains(strings.ToLower(f.Title+"\n"+f.Text), strings.ToLower(c.Value))
	case "date":
		day := f.Now.Format(time.DateOnly)
		switch c.Op {
		case "before":
			return day < c.Value
		case "after":
			return day > c.Value
		}
		weekday, err := strconv.Atoi(c.Value) // "01" is a valid value too
		return err == nil && weekday == int(f.Now.Weekday())
	case "time":
		at, err := time.Parse("15:04", c.Value) // "9:30" is a valid value too
		if err != nil {
			return false
		}
		now, want := f.Now.Hour()*60+f.Now.Minute(), at.Hour()*60+at.Minute()
		if c.Op == "before" {
			return now < want
		}
		return now > want
	case "approval_status":
		is = strings.EqualFold(f.ApprovalStatus, c.Value)
	case "content_status":
		is = strings.EqualFold(f.ContentStatus, c.Value)
	case "media_available":
		return f.HasMedia == (c.Value == "true")
	case "budget_remaining":
		want, err := strconv.ParseFloat(c.Value, 64)
		return err == nil && f.BudgetRemaining != nil && *f.BudgetRemaining >= want
	}
	if c.Op == "is_not" || c.Op == "has_not" || c.Op == "not_contains" {
		return !is
	}
	return is
}

// Check is the outcome of one condition, kept in the run history.
type Check struct {
	Condition Condition `json:"condition"`
	Result    bool      `json:"result"`
}

func evaluate(raw json.RawMessage, f Facts) (bool, []Check, error) {
	var conds []Condition
	if err := json.Unmarshal(raw, &conds); err != nil {
		return false, nil, err
	}
	all := true
	checks := []Check{}
	for _, c := range conds {
		ok := holds(c, f)
		checks = append(checks, Check{c, ok})
		all = all && ok
	}
	return all, checks, nil
}

// due reports whether a scheduled_time trigger fires at now (brand timezone) and returns the occurrence key. A missed
// time is caught up for one hour.
func due(cfg TriggerConfig, now time.Time) (string, bool) {
	t, err := time.Parse("15:04", cfg.Time)
	if err != nil {
		return "", false
	}
	at := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
	if now.Before(at) || now.Sub(at) > time.Hour || (len(cfg.Weekdays) > 0 && !slices.Contains(cfg.Weekdays, int(now.Weekday()))) {
		return "", false
	}
	return "scheduled:" + at.Format("2006-01-02T15:04"), true
}

// Metrics usable in engagement_threshold.
var thresholdMetrics = []string{"impressions", "reach", "views", "likes", "comments", "shares", "engagements", "engagement_rate"}

// metricValue returns the value of a metric, or false when the platform did not report it. The engagement rate is
// engagements as a percentage of reach.
func metricValue(name string, m map[string]*int64) (float64, bool) {
	if name == "engagement_rate" {
		e, r := m["engagements"], m["reach"]
		if e == nil || r == nil || *r <= 0 {
			return 0, false
		}
		return float64(*e) * 100 / float64(*r), true
	}
	if v := m[name]; v != nil {
		return float64(*v), true
	}
	return 0, false
}
