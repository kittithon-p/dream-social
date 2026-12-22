-- name: TokenExpiryNotified :one
-- One warning per account, expiry date and lead time.
SELECT EXISTS (SELECT 1 FROM notifications WHERE workspace_id = @workspace_id AND type = 'token_expiring'
  AND data ->> 'social_account_id' = @social_account_id::text AND data ->> 'expiry_date' = @expiry_date::text
  AND data ->> 'days_before' = @days_before::text) AS notified;
