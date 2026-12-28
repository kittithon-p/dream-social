package automation

import (
	"testing"
	"time"
)

func TestConditions(t *testing.T) {
	left := 5.0
	f := Facts{Title: "Big Sale วันนี้", Tags: []string{"News", "Promo"}, Platforms: []string{"facebook"}, ContentStatus: "published",
		BudgetRemaining: &left, Now: time.Date(2027, 1, 4, 10, 30, 0, 0, time.UTC)} // a Monday
	for name, c := range map[string]struct {
		c    Condition
		want bool
	}{
		"tag":             {Condition{Field: "tag", Op: "has", Value: "promo"}, true},
		"tag not":         {Condition{Field: "tag", Op: "has_not", Value: "promo"}, false},
		"category":        {Condition{Field: "category", Op: "is", Value: "promo"}, false},
		"thai keyword":    {Condition{Field: "keyword", Op: "contains", Value: "วันนี้"}, true},
		"platform":        {Condition{Field: "platform", Op: "is_not", Value: "line"}, true},
		"date":            {Condition{Field: "date", Op: "after", Value: "2027-01-01"}, true},
		"weekday":         {Condition{Field: "date", Op: "weekday_is", Value: "1"}, true},
		"weekday, 01":     {Condition{Field: "date", Op: "weekday_is", Value: "01"}, true},
		"another weekday": {Condition{Field: "date", Op: "weekday_is", Value: "02"}, false},
		"time":            {Condition{Field: "time", Op: "before", Value: "10:00"}, false},
		"time, one digit": {Condition{Field: "time", Op: "before", Value: "9:30"}, false},
		"time after":      {Condition{Field: "time", Op: "after", Value: "9:30"}, true},
		"budget":          {Condition{Field: "budget_remaining", Op: "at_least", Value: "10"}, false},
		"any":             {Condition{Any: []Condition{{Field: "tag", Op: "has", Value: "x"}, {Field: "tag", Op: "has", Value: "news"}}}, true},
		"unknown field":   {Condition{Field: "nope", Op: "is", Value: "x"}, false},
	} {
		if got := holds(c.c, f); got != c.want {
			t.Errorf("%s = %v", name, got)
		}
	}
	for _, bad := range []Condition{{Field: "tag", Op: "is", Value: "x"}, {Field: "tag", Op: "has"}, {Field: "time", Op: "before", Value: "25:99"},
		{Any: []Condition{{Any: []Condition{{Field: "tag", Op: "has", Value: "x"}}}}}} {
		if validateCondition(bad, 0) == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestDue(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2027, 1, 4, h, m, 0, 0, time.UTC) }
	cfg := TriggerConfig{Time: "09:00", Weekdays: []int{1}}
	if k, ok := due(cfg, at(9, 30)); !ok || k != "scheduled:2027-01-04T09:00" {
		t.Fatal(k, ok)
	}
	for _, now := range []time.Time{at(8, 59), at(10, 1), at(9, 0).AddDate(0, 0, 1)} {
		if _, ok := due(cfg, now); ok {
			t.Error("fired at", now)
		}
	}
}
