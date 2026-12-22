package plans

// Managing plans (the operator) and showing a workspace its own plan.

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/store"
)

var codePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)

// Definition is a plan as the operator writes it. A limit that is left out does not exist; a feature that is left out
// is on.
type Definition struct {
	Name     string             `json:"name"`
	Limits   map[string]float64 `json:"limits"`
	Features map[string]bool    `json:"features"`
	// PriceID is the price of this plan at the payment provider.
	PriceID string `json:"price_id,omitempty"`
}

// Validate returns what is wrong, by field.
func (d Definition) Validate(code string) map[string]string {
	out := map[string]string{}
	if !codePattern.MatchString(code) {
		out["code"] = "lowercase letters, digits, - and _, at most 40"
	}
	if n := utf8.RuneCountInString(strings.TrimSpace(d.Name)); n < 1 || n > 80 {
		out["name"] = "1-80 characters"
	}
	for k, v := range d.Limits {
		if !slices.Contains(LimitKeys, k) || v < 0 || v > 1e15 {
			out["limits."+k] = "a number from 0 for one of: " + strings.Join(LimitKeys, ", ")
		}
	}
	for k := range d.Features {
		if !slices.Contains(Features, k) {
			out["features."+k] = "one of: " + strings.Join(Features, ", ")
		}
	}
	if len(d.PriceID) > 200 {
		out["price_id"] = "at most 200 characters"
	}
	return out
}

// Info is a plan as stored.
type Info struct {
	Code string `json:"code"`
	Definition
	Archived bool `json:"archived"`
}

func info(row store.Plan) Info {
	out := Info{Code: row.Code, Definition: Definition{Name: row.Name, Limits: map[string]float64{}, Features: map[string]bool{}}, Archived: row.ArchivedAt != nil}
	_ = json.Unmarshal(row.Limits, &out.Limits)
	_ = json.Unmarshal(row.Features, &out.Features)
	if row.PriceID != nil {
		out.PriceID = *row.PriceID
	}
	return out
}

// Save creates or changes a plan. The definition must be valid.
func Save(ctx context.Context, q *store.Queries, code string, d Definition) (Info, error) {
	if v := d.Validate(code); len(v) > 0 {
		return Info{}, fmt.Errorf("plans: invalid plan: %v", v)
	}
	if d.Limits == nil {
		d.Limits = map[string]float64{}
	}
	if d.Features == nil {
		d.Features = map[string]bool{}
	}
	limits, err := json.Marshal(d.Limits)
	if err != nil {
		return Info{}, err
	}
	features, err := json.Marshal(d.Features)
	if err != nil {
		return Info{}, err
	}
	arg := store.PlanUpsertParams{Code: code, Name: strings.TrimSpace(d.Name), Limits: limits, Features: features}
	if d.PriceID != "" {
		arg.PriceID = &d.PriceID
	}
	row, err := q.PlanUpsert(ctx, arg)
	if err != nil {
		return Info{}, err
	}
	return info(row), nil
}

// List returns every plan, archived ones last.
func List(ctx context.Context, q *store.Queries) ([]Info, error) {
	rows, err := q.PlanList(ctx)
	out := []Info{}
	for _, r := range rows {
		out = append(out, info(r))
	}
	return out, err
}

// Assign sets the operator's override of a workspace.
func Assign(ctx context.Context, q *store.Queries, workspaceID uuid.UUID, code string) error {
	p, err := q.PlanGet(ctx, code)
	if db.IsNotFound(err) || (err == nil && p.ArchivedAt != nil) {
		return errNoPlan
	}
	if err != nil {
		return err
	}
	return q.PlanOverrideSet(ctx, store.PlanOverrideSetParams{WorkspaceID: workspaceID, PlanCode: code})
}

var errNoPlan = fmt.Errorf("plans: no such plan (or it is archived)")

// LimitUsage is one limit of a plan and what is used of it.
type LimitUsage struct {
	Key   string  `json:"key"`
	Limit float64 `json:"limit"`
	Used  float64 `json:"used"`
}

// Overview is what a workspace sees about its plan. Enabled is false on a normal installation.
type Overview struct {
	Enabled  bool            `json:"enabled"`
	Code     string          `json:"code,omitempty"`
	Name     string          `json:"name,omitempty"`
	Source   Source          `json:"source,omitempty"`
	Limits   []LimitUsage    `json:"limits"`
	Features map[string]bool `json:"features"`
	// Month is the calendar month (UTC) of the monthly counters, such as "2026-12".
	Month string `json:"month,omitempty"`
}

// Overview reports the plan of a workspace with its usage.
func (g *Guard) Overview(ctx context.Context, q *store.Queries, workspaceID uuid.UUID) (Overview, error) {
	out := Overview{Limits: []LimitUsage{}, Features: map[string]bool{}}
	if g == nil {
		return out, nil
	}
	p, err := g.Effective(ctx, q, workspaceID)
	if err != nil {
		return out, err
	}
	out.Enabled, out.Code, out.Name, out.Source, out.Month = true, p.Code, p.Name, p.Source, Month(g.now()).Format("2006-01")
	for _, f := range Features {
		out.Features[f] = p.Has(f)
	}
	for _, key := range LimitKeys {
		limit, ok := p.Limit(key)
		if !ok || key == OwnWorkspaces {
			continue
		}
		used, err := g.Used(ctx, q, workspaceID, key)
		if err != nil {
			return out, err
		}
		out.Limits = append(out.Limits, LimitUsage{Key: key, Limit: limit, Used: used})
	}
	return out, nil
}
