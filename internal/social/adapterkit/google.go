package adapterkit

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
)

// GoogleOAuth is the Google web-server OAuth flow shared by the YouTube and Business Profile adapters. The token and
// authorization URLs come from the adapter.
type GoogleOAuth struct {
	Config   Config
	Client   *http.Client
	AuthURL  string
	TokenURL string
	Scopes   []string
}

// AuthorizeURL builds the consent URL (offline access, so a refresh token is issued; PKCE S256).
func (g GoogleOAuth) AuthorizeURL(state, codeVerifier, redirectURI string) string {
	q := url.Values{"client_id": {g.Config.ClientID}, "redirect_uri": {redirectURI}, "response_type": {"code"}, "state": {state},
		"scope": {strings.Join(g.Scopes, " ")}, "access_type": {"offline"}, "prompt": {"select_account consent"}, "include_granted_scopes": {"true"}}
	if codeVerifier != "" {
		q.Set("code_challenge", PKCEChallenge(codeVerifier))
		q.Set("code_challenge_method", "S256")
	}
	return g.Config.AuthEndpoint(g.AuthURL) + "?" + q.Encode()
}

func (g GoogleOAuth) token(ctx context.Context, form url.Values, secret string) (Token, error) {
	form.Set("client_id", g.Config.ClientID)
	form.Set("client_secret", g.Config.ClientSecret)
	return PostToken(ctx, g.Client, g.TokenURL, form, nil, secret, g.Config.ClientSecret)
}

// Exchange trades an authorization code for a credential.
func (g GoogleOAuth) Exchange(ctx context.Context, code, codeVerifier, redirectURI string) (social.Credential, error) {
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirectURI}}
	if codeVerifier != "" {
		form.Set("code_verifier", codeVerifier)
	}
	t, err := g.token(ctx, form, code)
	if err != nil {
		return social.Credential{}, err
	}
	return t.Credential(g.Config.Clock()), nil
}

// Refresh renews the access token; Google keeps the refresh token unless it sends a new one.
func (g GoogleOAuth) Refresh(ctx context.Context, cred social.Credential) (social.Credential, error) {
	if cred.RefreshToken == "" {
		return social.Credential{}, &social.Error{Kind: social.AuthExpired, Code: "no_refresh_token", Message: "reconnect the Google account"}
	}
	t, err := g.token(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {cred.RefreshToken}}, cred.RefreshToken)
	if err != nil {
		return social.Credential{}, err
	}
	return Renewed(cred, t, g.Config.Clock()), nil
}

// GoogleError classifies the Google API error envelope (error.status and error.errors[].reason).
func GoogleError(res social.Response) *social.Error {
	var b struct {
		Error struct {
			Message string `json:"message"`
			Status  string `json:"status"`
			Errors  []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
		} `json:"error"`
	}
	if json.Unmarshal(res.Body, &b) != nil || (b.Error.Message == "" && b.Error.Status == "") {
		return DefaultError(res)
	}
	reason := b.Error.Status
	if len(b.Error.Errors) > 0 && b.Error.Errors[0].Reason != "" {
		reason = b.Error.Errors[0].Reason
	}
	e := social.ClassifyHTTP(res.Status, res.Header, reason, b.Error.Message)
	switch reason {
	case "quotaExceeded", "dailyLimitExceeded", "uploadLimitExceeded":
		e.Kind, e.RetryAfter = social.RateLimited, 6*time.Hour
	case "rateLimitExceeded", "userRateLimitExceeded", "RESOURCE_EXHAUSTED":
		e.Kind = social.RateLimited
		if e.RetryAfter == 0 {
			e.RetryAfter = time.Minute
		}
	}
	return e
}
