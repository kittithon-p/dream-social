package server_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// One-time webhook secrets must never rest in the idempotency table, which stores other responses in clear text.
func TestWebhookSecretsAreNotStoredForReplay(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser("owner@example.com", "Owner", "WS")
	c := e.login("owner@example.com", testPassword)
	brand := data[struct {
		ID uuid.UUID `json:"id"`
	}](t, c.do("POST", wsPath(ws, "/brands"), brandBody("Brand A")).expect(t, 201))
	type integration struct {
		ID     uuid.UUID `json:"id"`
		Secret string    `json:"webhook_secret"`
	}
	body := map[string]any{"brand_id": brand.ID, "type": "generic_webhook", "name": "Site", "config": map[string]any{}}
	created := data[integration](t, c.do("POST", wsPath(ws, "/integrations"), body, "Idempotency-Key", "create-0001").expect(t, 201))
	rotate := wsPath(ws, "/integrations/"+created.ID.String()+"/rotate-secret")
	rotated := data[integration](t, c.do("POST", rotate, nil, "Idempotency-Key", "rotate-0001").expect(t, 200))
	for name, secret := range map[string]string{"create": created.Secret, "rotate": rotated.Secret} {
		if secret == "" {
			t.Fatalf("%s returned no secret", name)
		}
		var stored int
		if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM idempotency_keys WHERE position(convert_to($1, 'UTF8') IN response_body) > 0", secret).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		if stored != 0 {
			t.Errorf("%s: the secret is stored in clear text", name)
		}
	}
	c.do("POST", wsPath(ws, "/integrations"), body, "Idempotency-Key", "create-0001").expectErr(t, 409, "idempotency_secret_not_replayable")
}
