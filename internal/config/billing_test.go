package config

import (
	"strings"
	"testing"
)

func TestBillingNeedsPlansAndSecrets(t *testing.T) {
	for name, c := range map[string]struct {
		billing BillingConfig
		plans   PlansConfig
		want    string
	}{
		"off":           {},
		"unknown":       {billing: BillingConfig{Provider: "paypal"}, want: "BILLING_PROVIDER must be"},
		"without plans": {billing: BillingConfig{Provider: "stripe", FallbackPlan: "f", SecretKey: "k", WebhookSecret: "w"}, want: "needs PLANS_ENABLED"},
		"without keys":  {billing: BillingConfig{Provider: "stripe", FallbackPlan: "f"}, plans: PlansConfig{Enabled: true, Default: "d"}, want: "STRIPE_WEBHOOK_SECRET"},
	} {
		err := (&Config{Billing: c.billing, Plans: c.plans}).validate()
		got := ""
		if err != nil {
			got = err.Error()
		}
		if c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("%s: %s", name, got)
		}
		if c.want == "" && (strings.Contains(got, "BILLING") || strings.Contains(got, "STRIPE")) {
			t.Errorf("%s: %s", name, got)
		}
	}
}
