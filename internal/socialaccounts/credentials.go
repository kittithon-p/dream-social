package socialaccounts

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

// credentialAAD binds every encrypted credential field to its account, so a ciphertext copied to another account's
// row fails to decrypt.
func credentialAAD(accountID uuid.UUID) string { return "social_credential:" + accountID.String() }

// Auth types stored in social_credentials.auth_type.
const (
	AuthOAuth2       = "oauth2"
	AuthOAuth2DPoP   = "oauth2_dpop"
	AuthChannelToken = "channel_token"
	AuthAppPassword  = "app_password"
	AuthAPIKey       = "api_key"
	AuthMock         = "mock"
)

// SaveCredential encrypts and upserts the credential of an account (inside the caller's transaction). Empty fields
// are stored as NULL. The storage format is shared with the publishing engine (publishing.KeyringCredentials).
func SaveCredential(ctx context.Context, q *store.Queries, keys *security.Keyring, workspaceID, accountID uuid.UUID, authType string, c social.Credential) error {
	aad := credentialAAD(accountID)
	enc := func(s string) (*string, error) {
		if s == "" {
			return nil, nil
		}
		ct, err := keys.Encrypt([]byte(s), aad)
		return &ct, err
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
		ct, err := keys.Encrypt(raw, aad)
		if err != nil {
			return err
		}
		extra = &ct
	}
	scopes := c.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	return q.UpsertSocialCredential(ctx, store.UpsertSocialCredentialParams{WorkspaceID: workspaceID, SocialAccountID: accountID, AuthType: authType,
		AccessTokenEnc: access, RefreshTokenEnc: refresh, ExtraEnc: extra, Scopes: scopes, ExpiresAt: c.ExpiresAt, RefreshExpiresAt: c.RefreshExpiresAt, PlatformAppID: c.AppID})
}

// LoadCredential decrypts the credential of an account. When the account has no credential row the returned error
// wraps pgx.ErrNoRows (mock accounts may have none). Never log the result.
func LoadCredential(ctx context.Context, q *store.Queries, keys *security.Keyring, accountID uuid.UUID) (social.Credential, error) {
	row, err := q.GetSocialCredential(ctx, accountID)
	if err != nil {
		return social.Credential{}, fmt.Errorf("socialaccounts: load credential: %w", err)
	}
	return decryptCredential(keys, row)
}

func decryptCredential(keys *security.Keyring, row store.SocialCredential) (social.Credential, error) {
	aad := credentialAAD(row.SocialAccountID)
	dec := func(p *string) (string, error) {
		if p == nil || *p == "" {
			return "", nil
		}
		b, err := keys.Decrypt(*p, aad)
		return string(b), err
	}
	c := social.Credential{AppID: row.PlatformAppID, Scopes: row.Scopes, ExpiresAt: row.ExpiresAt, RefreshExpiresAt: row.RefreshExpiresAt}
	var err error
	if c.AccessToken, err = dec(row.AccessTokenEnc); err != nil {
		return social.Credential{}, fmt.Errorf("socialaccounts: decrypt access token: %w", err)
	}
	if c.RefreshToken, err = dec(row.RefreshTokenEnc); err != nil {
		return social.Credential{}, fmt.Errorf("socialaccounts: decrypt refresh token: %w", err)
	}
	extra, err := dec(row.ExtraEnc)
	if err != nil {
		return social.Credential{}, fmt.Errorf("socialaccounts: decrypt extra: %w", err)
	}
	if extra != "" {
		if err := json.Unmarshal([]byte(extra), &c.Extra); err != nil {
			return social.Credential{}, fmt.Errorf("socialaccounts: decode extra: %w", err)
		}
	}
	return c, nil
}
