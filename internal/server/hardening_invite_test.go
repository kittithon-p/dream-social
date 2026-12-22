package server_test

import (
	"context"
	"fmt"
	"testing"
)

func TestInvitationsAreLimited(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser(ownerEmail, "Owner", "WS")
	c := e.login(ownerEmail, testPassword)
	role := roleID(t, c, ws, "viewer")
	invite := func(email string) resp {
		return c.do("POST", wsPath(ws, "/invitations"), map[string]any{"email": email, "role_id": role, "all_brands": true})
	}
	// One recipient: revoking and sending again does not reset the count.
	for range 3 {
		id := data[idResp](t, invite("target@example.com").expect(t, 201)).ID
		c.do("DELETE", wsPath(ws, "/invitations/")+id.String(), nil).expect(t, 204)
	}
	invite("target@example.com").expectErr(t, 429, "rate_limited")
	// One sender.
	for i := range 17 {
		invite(fmt.Sprintf("p%d@example.com", i)).expect(t, 201)
	}
	invite("one-more@example.com").expectErr(t, 429, "rate_limited")
	// One workspace, whoever sends.
	if _, err := e.pool.Exec(context.Background(), "UPDATE invitations SET invited_by = NULL"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO invitations (workspace_id, email, role_id, token_hash, expires_at)
		SELECT $1, 'bulk' || n || '@example.com', $2, sha256(n::text::bytea), now() FROM generate_series(1, 80) n`, ws, role); err != nil {
		t.Fatal(err)
	}
	invite("one-more@example.com").expectErr(t, 429, "rate_limited")
}
