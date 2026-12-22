package server_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/rbac"
)

func TestPasswordResetShowsWorkingKeysAndRevokesThem(t *testing.T) {
	e := newEnv(t)
	_, ws := e.createUser(ownerEmail, "Owner", "WS")
	c := e.login(ownerEmail, testPassword)
	type key struct {
		Token  string `json:"token"`
		APIKey struct {
			ID uuid.UUID `json:"id"`
		} `json:"api_key"`
	}
	create := func(name string) key {
		return data[key](t, c.do("POST", wsPath(ws, "/api-keys"), map[string]any{"name": name, "scopes": []string{rbac.PermBrandsRead}}).expect(t, 201))
	}
	bad, good := create("unknown to me"), create("my script")

	e.client().do("POST", "/api/v1/auth/password/forgot", map[string]string{"email": ownerEmail}).expect(t, 202)
	reset := data[struct {
		RevokeToken string `json:"revoke_token"`
		APIKeys     []struct {
			ID            uuid.UUID `json:"id"`
			Name          string    `json:"name"`
			WorkspaceName string    `json:"workspace_name"`
		} `json:"api_keys"`
	}](t, e.client().do("POST", "/api/v1/auth/password/reset", map[string]string{"token": tokenFrom(t, e.lastEmail(ownerEmail)), "password": testPassword + " again"}).expect(t, 200))
	if len(reset.APIKeys) != 2 || reset.APIKeys[0].WorkspaceName != "WS" || reset.RevokeToken == "" {
		t.Fatalf("after reset = %+v", reset)
	}
	anon := e.client()
	revoke := func(token string, id uuid.UUID) resp {
		return anon.do("POST", "/api/v1/auth/password/reset/revoke-keys", map[string]any{"revoke_token": token, "key_ids": []uuid.UUID{id}})
	}
	revoke("v1:AAAA", bad.APIKey.ID).expectErr(t, 400, "invalid_token")
	revoke(reset.RevokeToken, bad.APIKey.ID).expect(t, 204)
	use := func(k key) resp {
		bot := e.client()
		bot.bearer = k.Token
		return bot.do("GET", wsPath(ws, "/brands"), nil)
	}
	use(bad).expectErr(t, 401, "invalid_api_key")
	use(good).expect(t, 200)

	// A token of one person revokes nothing of another's.
	_, otherWS := e.createUser("other@example.com", "Other", "Other WS")
	o := e.login("other@example.com", testPassword)
	theirs := data[key](t, o.do("POST", wsPath(otherWS, "/api-keys"), map[string]any{"name": "theirs", "scopes": []string{rbac.PermBrandsRead}}).expect(t, 201))
	revoke(reset.RevokeToken, theirs.APIKey.ID).expect(t, 204)
	bot := e.client()
	bot.bearer = theirs.Token
	bot.do("GET", wsPath(otherWS, "/brands"), nil).expect(t, 200)
}
