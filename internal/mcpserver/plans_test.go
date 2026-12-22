package mcpserver_test

import (
	"testing"

	"github.com/kittithon-p/dream-social/internal/plans"
)

// Every tool call is counted against the plan, and api_access off refuses them all.
func TestPlanAppliesToToolCalls(t *testing.T) {
	f := newMCPLimited(t, nil, &plans.Guard{Default: "p"})
	save := func(d plans.Definition) {
		if _, err := plans.Save(t.Context(), f.env.Q(), "p", d); err != nil {
			t.Fatal(err)
		}
	}
	save(plans.Definition{Name: "P", Limits: map[string]float64{plans.APICalls: 2}})
	token, _ := f.token(allScopes, nil)
	s := f.connect(token, "")
	s.ok("list_brands", nil)
	s.ok("list_brands", nil)
	s.fails(plans.CodeLimit, "list_brands", nil)
	save(plans.Definition{Name: "P", Features: map[string]bool{plans.FeatureAPI: false}})
	s.fails(plans.CodeFeature, "list_brands", nil)
}
