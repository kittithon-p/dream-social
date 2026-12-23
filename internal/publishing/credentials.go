package publishing

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

// CredentialAAD binds a credential ciphertext to its account (security.Keyring additional data).
func CredentialAAD(accountID uuid.UUID) string { return "social_credential:" + accountID.String() }

// KeyringCredentials stores credentials encrypted with the keyring: access_token_enc and refresh_token_enc hold the
// encrypted tokens, extra_enc the encrypted JSON object of extra secrets; scopes and expiries are plain columns.
type KeyringCredentials struct{ Keys *security.Keyring }

// LoadCredential implements CredentialStore. A missing row wraps pgx.ErrNoRows.
func (k KeyringCredentials) LoadCredential(ctx context.Context, q *store.Queries, accountID uuid.UUID) (social.Credential, error) {
	row, err := q.GetSocialCredential(ctx, accountID)
	if err != nil {
		return social.Credential{}, fmt.Errorf("publishing: load credential: %w", err)
	}
	return k.Decode(row)
}

// Decode decrypts a social_credentials row.
func (k KeyringCredentials) Decode(row store.SocialCredential) (social.Credential, error) {
	aad := CredentialAAD(row.SocialAccountID)
	c := social.Credential{AppID: row.PlatformAppID, Scopes: row.Scopes, ExpiresAt: row.ExpiresAt, RefreshExpiresAt: row.RefreshExpiresAt}
	dec := func(v *string) (string, error) {
		if v == nil || *v == "" {
			return "", nil
		}
		pt, err := k.Keys.Decrypt(*v, aad)
		if err != nil {
			return "", fmt.Errorf("publishing: decrypt credential: %w", err)
		}
		return string(pt), nil
	}
	var err error
	if c.AccessToken, err = dec(row.AccessTokenEnc); err != nil {
		return social.Credential{}, err
	}
	if c.RefreshToken, err = dec(row.RefreshTokenEnc); err != nil {
		return social.Credential{}, err
	}
	extra, err := dec(row.ExtraEnc)
	if err != nil {
		return social.Credential{}, err
	}
	if extra != "" {
		if err := json.Unmarshal([]byte(extra), &c.Extra); err != nil {
			return social.Credential{}, fmt.Errorf("publishing: decode credential extra: %w", err)
		}
	}
	return c, nil
}

// SaveCredential implements CredentialStore.
func (k KeyringCredentials) SaveCredential(ctx context.Context, q *store.Queries, workspaceID, accountID uuid.UUID, authType string, c social.Credential) error {
	aad := CredentialAAD(accountID)
	enc := func(s string) (*string, error) {
		if s == "" {
			return nil, nil
		}
		ct, err := k.Keys.Encrypt([]byte(s), aad)
		if err != nil {
			return nil, err
		}
		return &ct, nil
	}
	access, err := enc(c.AccessToken)
	if err != nil {
		return err
	}
	refresh, err := enc(c.RefreshToken)
	if err != nil {
		return err
	}
	var extra *string
	if len(c.Extra) > 0 {
		raw, err := json.Marshal(c.Extra)
		if err != nil {
			return err
		}
		if extra, err = enc(string(raw)); err != nil {
			return err
		}
	}
	scopes := c.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	return q.UpsertSocialCredential(ctx, store.UpsertSocialCredentialParams{WorkspaceID: workspaceID, SocialAccountID: accountID, AuthType: authType,
		AccessTokenEnc: access, RefreshTokenEnc: refresh, ExtraEnc: extra, Scopes: scopes, ExpiresAt: c.ExpiresAt, RefreshExpiresAt: c.RefreshExpiresAt, PlatformAppID: c.AppID})
}
