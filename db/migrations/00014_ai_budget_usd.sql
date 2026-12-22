-- +goose Up
-- AI budgets are kept in USD, the currency providers price in. A THB amount cannot be converted without a rate, so it
-- is dropped and the budget starts at 0 (no paid calls) until the owner sets it again.
UPDATE brands SET ai_settings = (ai_settings - 'monthly_budget_thb') || '{"monthly_budget_usd": 0}'::jsonb
WHERE ai_settings ? 'monthly_budget_thb';

-- +goose Down
UPDATE brands SET ai_settings = (ai_settings - 'monthly_budget_usd') || '{"monthly_budget_thb": 0}'::jsonb
WHERE ai_settings ? 'monthly_budget_usd';
