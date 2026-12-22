-- Subscriptions at the payment provider (internal/billing).

-- name: BillingCustomerCreate :exec
INSERT INTO workspace_subscriptions (workspace_id, customer_id) VALUES (@workspace_id, @customer_id) ON CONFLICT (workspace_id) DO NOTHING;

-- name: BillingByCustomer :one
SELECT * FROM workspace_subscriptions WHERE customer_id = @customer_id;

-- name: BillingByCustomerForUpdate :one
-- Held from before the provider is asked until the answer is stored, so that an older answer never overwrites a newer one.
SELECT * FROM workspace_subscriptions WHERE customer_id = @customer_id FOR UPDATE;

-- name: BillingUpdate :exec
UPDATE workspace_subscriptions SET subscription_id = @subscription_id, plan_code = sqlc.narg(plan_code), status = @status,
  grace_until = sqlc.narg(grace_until), updated_at = now()
WHERE workspace_id = @workspace_id;

-- name: BillingCustomers :many
-- Every customer, also those without a known subscription: the first event may never have arrived.
SELECT * FROM workspace_subscriptions ORDER BY updated_at;

-- name: BillingSetCheckout :exec
UPDATE workspace_subscriptions SET checkout_session_id = @checkout_session_id WHERE workspace_id = @workspace_id;

-- name: BillingEventSeen :one
SELECT EXISTS (SELECT 1 FROM billing_events WHERE event_id = @event_id);

-- name: BillingEventRecord :exec
INSERT INTO billing_events (event_id) VALUES (@event_id) ON CONFLICT DO NOTHING;

-- name: BillingEventsPurge :execrows
DELETE FROM billing_events WHERE received_at < @received_before;

-- name: BillingPlanByPrice :one
SELECT code FROM plans WHERE price_id = @price_id::text;
