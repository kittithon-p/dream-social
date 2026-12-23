// Package rotate re-encrypts every stored secret with the active key of the keyring, so that an old key can be removed
// from ENCRYPTION_KEYS.
package rotate

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/platform/security"
)

// Column is one place where ciphertexts are stored. Owner is the column whose value the additional data is built from.
// A new encrypted column must be added here: TestEveryEncryptedColumnIsRotated fails otherwise.
type Column struct {
	Table, Name, Owner string
	AAD                func(owner uuid.UUID) string
}

func aad(prefix, suffix string) func(uuid.UUID) string {
	return func(id uuid.UUID) string { return prefix + id.String() + suffix }
}

// Columns lists the encrypted columns. The formats are those of the packages that write them.
var Columns = []Column{
	{"users", "totp_secret_enc", "id", aad("user:", ":totp")},
	{"social_credentials", "access_token_enc", "social_account_id", aad("social_credential:", "")},
	{"social_credentials", "refresh_token_enc", "social_account_id", aad("social_credential:", "")},
	{"social_credentials", "extra_enc", "social_account_id", aad("social_credential:", "")},
	{"integrations", "credentials_enc", "id", aad("integration:", ":credentials")},
	{"integrations", "webhook_secret_enc", "id", aad("integration:", ":webhook_secret")},
	{"integrations", "webhook_secret_prev_enc", "id", aad("integration:", ":webhook_secret")},
	{"webhooks", "secret_enc", "id", aad("webhook:", ":secret")},
	{"webhooks", "previous_secret_enc", "id", aad("webhook:", ":secret")},
	{"automations", "webhook_secret_enc", "id", aad("automation:", ":webhook_secret")},
	{"automations", "webhook_secret_prev_enc", "id", aad("automation:", ":webhook_secret")},
	{"ai_providers", "api_key_enc", "id", aad("ai_provider:", ":api_key")},
	{"platform_apps", "secret_enc", "id", aad("platform_app:", ":secret")},
}

// Queued e-mails keep their ciphertext inside the event payload.
const emailAAD = "outbox:email.send"

// Result is what happened in one place.
type Result struct {
	Place string // table.column
	// Rotated values were re-encrypted now; Left could not be decrypted with any key of the ring and were not touched.
	Rotated, Left int
}

const batch = 500

// Run re-encrypts everything that is not sealed with the active key. It can run while the application is in use and
// can be repeated: a value is only replaced if it has not changed since it was read.
func Run(ctx context.Context, pool *pgxpool.Pool, keys *security.Keyring) ([]Result, error) {
	var out []Result
	for _, c := range Columns {
		// The names come from the fixed list above, never from input.
		res, err := rotate(ctx, pool, keys, c.Table+"."+c.Name,
			fmt.Sprintf("SELECT id, %s, %s FROM %s WHERE %s IS NOT NULL AND id > $1 ORDER BY id LIMIT %d", c.Owner, c.Name, c.Table, c.Name, batch),
			fmt.Sprintf("UPDATE %s SET %s = $2 WHERE id = $1 AND %s = $3", c.Table, c.Name, c.Name), c.AAD)
		if err != nil {
			return out, err
		}
		out = append(out, res)
	}
	res, err := rotate(ctx, pool, keys, "outbox_events (queued e-mail)",
		fmt.Sprintf("SELECT id, id, payload->>'ciphertext' FROM outbox_events WHERE topic = 'email.send' AND payload ? 'ciphertext' AND id > $1 ORDER BY id LIMIT %d", batch),
		"UPDATE outbox_events SET payload = jsonb_set(payload, '{ciphertext}', to_jsonb($2::text)) WHERE id = $1 AND payload->>'ciphertext' = $3",
		func(uuid.UUID) string { return emailAAD })
	if err != nil {
		return out, err
	}
	return append(out, res), nil
}

func rotate(ctx context.Context, pool *pgxpool.Pool, keys *security.Keyring, place, selectSQL, updateSQL string, aadOf func(uuid.UUID) string) (Result, error) {
	res := Result{Place: place}
	type row struct {
		id, owner uuid.UUID
		value     string
	}
	after := uuid.Nil
	for {
		rows, err := pool.Query(ctx, selectSQL, after)
		if err != nil {
			return res, fmt.Errorf("rotate %s: %w", place, err)
		}
		var page []row
		for rows.Next() {
			var r row
			if err := rows.Scan(&r.id, &r.owner, &r.value); err != nil {
				rows.Close()
				return res, fmt.Errorf("rotate %s: %w", place, err)
			}
			page = append(page, r)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return res, fmt.Errorf("rotate %s: %w", place, err)
		}
		for _, r := range page {
			after = r.id
			if !keys.NeedsRotation(r.value) {
				continue
			}
			plain, err := keys.Decrypt(r.value, aadOf(r.owner))
			if err != nil {
				res.Left++
				continue
			}
			sealed, err := keys.Encrypt(plain, aadOf(r.owner))
			if err != nil {
				return res, fmt.Errorf("rotate %s: %w", place, err)
			}
			// A value written meanwhile by the application is already sealed with its active key.
			tag, err := pool.Exec(ctx, updateSQL, r.id, sealed, r.value)
			if err != nil {
				return res, fmt.Errorf("rotate %s: %w", place, err)
			}
			res.Rotated += int(tag.RowsAffected())
		}
		if len(page) < batch {
			return res, nil
		}
	}
}
