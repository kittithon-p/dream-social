// Package pricing holds the published prices of platform API calls (docs/COST_ESTIMATION.md §1.3). Only prices the
// platform documents are listed; everything else is unknown and stored as NULL.
package pricing

import (
	"fmt"
	"maps"
	"math"
	"strconv"
	"strings"
)

// Table maps "provider.operation" to a price per unit in USD micros.
type Table map[string]int64

// Default returns the X pay-per-use prices checked on 2026-12-21. The price of media uploads is not published.
func Default() Table {
	return Table{
		"x.post_create":          15_000,
		"x.post_create_with_url": 200_000,
		"x.delete":               10_000,
		"x.read":                 5_000,  // per post returned
		"x.user_read":            10_000, // per user returned
	}
}

// Parse applies overrides such as "x.post_create=0.02, x.media_upload=0.001, x.read=unknown" (USD per unit) to the
// default table.
func Parse(overrides string) (Table, error) {
	t := maps.Clone(Default())
	for _, item := range strings.Split(overrides, ",") {
		if item = strings.TrimSpace(item); item == "" {
			continue
		}
		key, value, ok := strings.Cut(item, "=")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if !ok || !strings.Contains(key, ".") {
			return nil, fmt.Errorf("pricing: %q is not provider.operation=usd", item)
		}
		if value == "unknown" {
			delete(t, key)
			continue
		}
		usd, err := strconv.ParseFloat(value, 64)
		if err != nil || usd < 0 || usd > 1000 || math.IsNaN(usd) {
			return nil, fmt.Errorf("pricing: %q is not a price in USD", item)
		}
		t[key] = int64(math.Round(usd * 1_000_000))
	}
	return t, nil
}

// Cost returns the price of units calls, or nil when the price is unknown.
func (t Table) Cost(provider, operation string, units int) *int64 {
	price, ok := t[provider+"."+operation]
	if !ok {
		return nil
	}
	c := price * int64(units)
	return &c
}
