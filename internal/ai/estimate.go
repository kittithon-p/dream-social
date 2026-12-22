package ai

import (
	"context"
	"encoding/json"
	"math"

	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace"
)

// Estimate is what one generation may cost and what is left of the brand's budget. It calls no provider.
type Estimate struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	// MaxCostUSD is the worst case Generate would reserve; nil means the model has no price, so Generate refuses.
	MaxCostUSD *float64 `json:"max_cost_usd"`
	BudgetUSD  float64  `json:"monthly_budget_usd"`
	SpentUSD   float64  `json:"spent_this_month_usd"`
}

// Estimate prices req the way Generate does. The answer is advisory: Generate checks the budget again under a lock.
func (s *Service) Estimate(ctx context.Context, req Request) (Estimate, error) {
	var out Estimate
	task, ok := tasks[req.Task]
	if !ok {
		return out, httpx.Validation{"task": "unknown task"}.Err()
	}
	q := s.q()
	brand, err := q.GetBrand(ctx, store.GetBrandParams{WorkspaceID: req.WorkspaceID, ID: req.BrandID})
	if db.IsNotFound(err) {
		return out, httpx.NotFound("brand not found")
	}
	if err != nil {
		return out, err
	}
	var settings workspace.AISettings
	if err := json.Unmarshal(brand.AiSettings, &settings); err != nil {
		return out, err
	}
	list, err := q.AIListProviders(ctx, req.WorkspaceID)
	if err != nil {
		return out, err
	}
	row, model, err := pick(list, settings.Model)
	if err != nil {
		return out, err
	}
	out.Provider, out.Model, out.BudgetUSD = row.Provider, model.Name, MonthlyBudgetUSD(brand.AiSettings)
	spent, err := q.AISpentThisMonth(ctx, store.AISpentThisMonthParams{BrandID: &req.BrandID, UsageMonth: monthOf(s.Now(), brand.Timezone)})
	if err != nil {
		return out, err
	}
	out.SpentUSD = float64(spent.SpentUsdMicros) / 1e6
	prompt, _, err := brandPrompt(ctx, q, settings, task, req)
	if err != nil {
		return out, err
	}
	if usd, _ := model.cost(len(prompt.System)+len(prompt.User)+200, prompt.MaxOutputTokens); usd != nil {
		v := math.Round(float64(*usd)) / 1e6
		out.MaxCostUSD = &v
	}
	return out, nil
}
