package adapterkit

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
)

// BasicAuth returns an Authorization: Basic header for OAuth client authentication.
func BasicAuth(id, secret string) http.Header {
	return http.Header{"Authorization": {"Basic " + base64.StdEncoding.EncodeToString([]byte(id+":"+secret))}}
}

// TokenError classifies a token endpoint failure: an OAuth invalid_grant means the user has to reconnect.
func TokenError(res social.Response) *social.Error {
	e := DefaultError(res)
	var b struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(res.Body, &b) == nil && (b.Error == "invalid_grant" || b.Error == "invalid_token") {
		e.Kind, e.Code = social.AuthExpired, b.Error
	}
	// The app, not the person's login, was refused (RFC 6749 §5.2).
	if b.Error == "invalid_client" || b.Error == "unauthorized_client" {
		e.Code = b.Error
	}
	return e
}

// PostToken calls an OAuth token endpoint and requires an access token in the answer.
func PostToken(ctx context.Context, client *http.Client, endpoint string, form url.Values, hdr http.Header, secrets ...string) (Token, error) {
	h := HTTP{Client: client, Map: TokenError, Secrets: secrets}
	var t Token
	if _, err := h.Form(ctx, http.MethodPost, endpoint, form, &t, hdr); err != nil {
		return Token{}, err
	}
	if t.AccessToken == "" {
		return Token{}, NoTokenError()
	}
	return t, nil
}

// Renewed merges a refresh response into the previous credential: a rotated refresh token replaces the old one,
// otherwise the old refresh token and its expiry are kept.
func Renewed(prev social.Credential, t Token, now time.Time) social.Credential {
	fresh := t.Credential(now)
	out := prev
	out.AccessToken, out.ExpiresAt = fresh.AccessToken, fresh.ExpiresAt
	if fresh.RefreshToken != "" {
		out.RefreshToken = fresh.RefreshToken
	}
	if fresh.RefreshExpiresAt != nil {
		out.RefreshExpiresAt = fresh.RefreshExpiresAt
	}
	if len(fresh.Scopes) > 0 {
		out.Scopes = fresh.Scopes
	}
	return out
}
