// Package metagraph holds the Graph API plumbing shared by the Facebook, Instagram and Threads adapters: error
// classification (docs/research/meta-apis.md §5.1 and the Instagram error-code triage in §5.3), appsecret_proof, the
// Facebook Login code exchange and Page listing (§5.2).
package metagraph

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
)

// ErrorBody is the Graph error envelope.
type ErrorBody struct {
	Error struct {
		Message      string `json:"message"`
		Type         string `json:"type"`
		Code         int    `json:"code"`
		ErrorSubcode int    `json:"error_subcode"`
		IsTransient  bool   `json:"is_transient"`
		ErrorUserMsg string `json:"error_user_msg"`
	} `json:"error"`
}

// Instagram error subcodes (error-codes reference, triage in meta-apis.md §5.3).
var (
	retryableSubcodes  = []int{2207001, 2207003, 2207008, 2207032, 2207053}
	notReadySubcodes   = []int{2207027}
	rateLimitCodes     = []int{4, 17, 32, 613, 80001, 80002, 80003, 80004, 80005, 80006, 80008, 80009, 80014}
	quotaSubcodes      = []int{2207042}
	authExpiredSubcode = []int{458, 459, 460, 463, 464, 467, 492}
)

// MapError classifies a non-2xx Graph (or Threads) response.
func MapError(res social.Response) *social.Error {
	var b ErrorBody
	if err := json.Unmarshal(res.Body, &b); err != nil || (b.Error.Code == 0 && b.Error.Message == "") {
		return adapterkit.DefaultError(res)
	}
	ge := b.Error
	msg := ge.Message
	if ge.ErrorUserMsg != "" {
		msg += " — " + ge.ErrorUserMsg
	}
	e := &social.Error{HTTPStatus: res.Status, Message: msg, Code: "graph_" + strconv.Itoa(ge.Code)}
	if ge.ErrorSubcode != 0 {
		e.Code += "_" + strconv.Itoa(ge.ErrorSubcode)
	}
	switch {
	case ge.Code == 190 || ge.Code == 102 || slices.Contains(authExpiredSubcode, ge.ErrorSubcode):
		e.Kind, e.Code = social.AuthExpired, "token_expired"
	case slices.Contains(rateLimitCodes, ge.Code) || slices.Contains(quotaSubcodes, ge.ErrorSubcode):
		e.Kind = social.RateLimited
		e.RetryAfter = social.ParseRetryAfter(res.Header, time.Now())
		if e.RetryAfter == 0 {
			e.RetryAfter = 15 * time.Minute // Meta: "Continuing to make calls will continue to increase your call count"
		}
	case ge.Code == 9007 || slices.Contains(notReadySubcodes, ge.ErrorSubcode):
		e.Kind, e.Code = social.Retryable, "media_not_ready"
	case slices.Contains(retryableSubcodes, ge.ErrorSubcode):
		e.Kind = social.Retryable
	case ge.Code == 368 || ge.ErrorSubcode/1000 == 2207:
		e.Kind = social.Permanent // policy block or invalid media/caption: the user must change the content
	case ge.Code == 10 || (ge.Code >= 200 && ge.Code < 300):
		e.Kind, e.Code = social.Permanent, "permission_denied"
	case ge.IsTransient || ge.Code == 1 || ge.Code == 2:
		e.Kind = social.Retryable
	default:
		base := social.ClassifyHTTP(res.Status, res.Header, e.Code, msg)
		e.Kind, e.RetryAfter = base.Kind, base.RetryAfter
	}
	return e
}

// AppSecretProof is HMAC-SHA256(access token) keyed with the app secret, hex encoded.
func AppSecretProof(token, secret string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(token))
	return hex.EncodeToString(m.Sum(nil))
}

// ParseTime parses Graph timestamps ("2026-12-21T10:00:00+0000") and RFC 3339.
func ParseTime(s string) (time.Time, bool) {
	for _, layout := range []string{"2006-01-02T15:04:05-0700", time.RFC3339Nano} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

// Graph is a versioned Graph API endpoint (https://graph.facebook.com/v27.0 or an override in tests).
type Graph struct {
	Base      string // scheme+host+"/"+version
	AppID     string
	AppSecret string
	Client    *http.Client
	Now       func() time.Time
}

// URL joins path to the versioned base.
func (g Graph) URL(path string) string { return g.Base + path }

// HTTP returns the caller for token with Graph error mapping and redaction.
func (g Graph) HTTP(secrets ...string) adapterkit.HTTP {
	return adapterkit.HTTP{Client: g.Client, Map: MapError, Secrets: append(secrets, g.AppSecret)}
}

// Auth adds access_token (and appsecret_proof when the app secret is known) to v.
func (g Graph) Auth(v url.Values, token string) url.Values {
	if v == nil {
		v = url.Values{}
	}
	v.Set("access_token", token)
	if g.AppSecret != "" {
		v.Set("appsecret_proof", AppSecretProof(token, g.AppSecret))
	}
	return v
}

func (g Graph) now() time.Time {
	if g.Now != nil {
		return g.Now().UTC()
	}
	return time.Now().UTC()
}

// ExchangeCode trades a Facebook Login code for a user token, then for a long-lived (about 60 days) user token.
func (g Graph) ExchangeCode(ctx context.Context, code, redirectURI string) (social.Credential, error) {
	var short adapterkit.Token
	q := url.Values{"client_id": {g.AppID}, "redirect_uri": {redirectURI}, "client_secret": {g.AppSecret}, "code": {code}}
	if _, err := g.HTTP(code).Get(ctx, g.URL("/oauth/access_token"), q, &short, nil); err != nil {
		return social.Credential{}, err
	}
	if short.AccessToken == "" {
		return social.Credential{}, adapterkit.NoTokenError()
	}
	var long adapterkit.Token
	q = url.Values{"grant_type": {"fb_exchange_token"}, "client_id": {g.AppID}, "client_secret": {g.AppSecret}, "fb_exchange_token": {short.AccessToken}}
	if _, err := g.HTTP(short.AccessToken).Get(ctx, g.URL("/oauth/access_token"), q, &long, nil); err != nil {
		return social.Credential{}, err
	}
	if long.AccessToken == "" {
		return social.Credential{}, adapterkit.NoTokenError()
	}
	return long.Credential(g.now()), nil
}

// Page is one entry of /me/accounts.
type Page struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	AccessToken string   `json:"access_token"`
	Tasks       []string `json:"tasks"`
}

// CanCreateContent reports whether the user may publish on the page.
func (p Page) CanCreateContent() bool { return slices.Contains(p.Tasks, "CREATE_CONTENT") }

// Pages lists the pages of a user token (GET /me/accounts?fields=id,name,access_token,tasks), following cursors.
func (g Graph) Pages(ctx context.Context, userToken string) ([]Page, error) {
	var out []Page
	after := ""
	for range 10 {
		q := g.Auth(url.Values{"fields": {"id,name,access_token,tasks"}, "limit": {"100"}}, userToken)
		if after != "" {
			q.Set("after", after)
		}
		var page struct {
			Data   []Page `json:"data"`
			Paging struct {
				Cursors struct {
					After string `json:"after"`
				} `json:"cursors"`
				Next string `json:"next"`
			} `json:"paging"`
		}
		if _, err := g.HTTP(userToken).Get(ctx, g.URL("/me/accounts"), q, &page, nil); err != nil {
			return nil, err
		}
		out = append(out, page.Data...)
		if page.Paging.Next == "" || page.Paging.Cursors.After == "" {
			break
		}
		after = page.Paging.Cursors.After
	}
	return out, nil
}

// DebugData is the data of GET /debug_token.
type DebugData struct {
	IsValid   bool        `json:"is_valid"`
	AppID     string      `json:"app_id"`
	Type      string      `json:"type"`
	ProfileID string      `json:"profile_id"`
	UserID    string      `json:"user_id"`
	ExpiresAt json.Number `json:"expires_at"`
	Scopes    []string    `json:"scopes"`
}

// DebugToken inspects a token with the app access token ({app-id}|{app-secret}).
func (g Graph) DebugToken(ctx context.Context, token string) (DebugData, error) {
	app := g.AppID + "|" + g.AppSecret
	var out struct {
		Data DebugData `json:"data"`
	}
	q := url.Values{"input_token": {token}, "access_token": {app}}
	if _, err := g.HTTP(token, app).Get(ctx, g.URL("/debug_token"), q, &out, nil); err != nil {
		return DebugData{}, err
	}
	return out.Data, nil
}

// Comment posts message on an object (POST /{object-id}/comments) and returns the comment id.
func (g Graph) Comment(ctx context.Context, token, objectID, message string) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	if _, err := g.HTTP(token).Form(ctx, http.MethodPost, g.URL("/"+objectID+"/comments"), g.Auth(url.Values{"message": {message}}, token), &out, nil); err != nil {
		return "", err
	}
	return out.ID, nil
}

// Delete deletes an object (DELETE /{id}).
func (g Graph) Delete(ctx context.Context, token, id string) error {
	q := g.Auth(nil, token)
	_, err := g.HTTP(token).Raw(ctx, http.MethodDelete, g.URL("/"+id)+"?"+q.Encode(), "", nil, nil, nil)
	return err
}
