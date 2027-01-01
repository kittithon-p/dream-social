// Package buffer publishes through Buffer (buffer.com), a service that holds the connection to the network itself.
// Each provider key is one network reached through Buffer; only Instagram exists today.
//
// Sources: https://developers.buffer.com/guides/getting-started.md and https://developers.buffer.com/reference.md.
// Buffer offers no idempotency key, so a lost answer is settled by looking for the post (see reconcile.go).
package buffer

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
)

const (
	apiURL    = "https://api.buffer.com"
	uploadURL = "https://uploads.buffer.com"
)

// Error codes of this adapter.
const (
	CodeKeyRefused   = "buffer_key_refused"
	CodeKeyScope     = "buffer_key_scope"
	CodeChannelLost  = "buffer_channel_disconnected"
	CodeQueuePaused  = "buffer_queue_paused"
	CodeDailyLimit   = "buffer_daily_limit"
	CodeNotAutomatic = "buffer_not_automatic"
	CodeRejected     = "buffer_rejected"
	CodeLimitReached = "buffer_limit_reached"
	CodePostFailed   = "buffer_post_failed"
	CodeApproval     = "buffer_approval_needed"
	CodeReminder     = "buffer_reminder_only"
	CodePostMissing  = "buffer_post_missing"
	// CodePersonalProfile refuses the connection of a channel Buffer cannot publish to by itself.
	CodePersonalProfile = "buffer_personal_profile"
	codeForbidden       = "buffer_forbidden"
	codeNotFound        = "not_found"
	codeProcessing      = "processing_timeout"
)

// network is what differs between the networks reached through Buffer.
type network struct {
	service string // Buffer's name of the network
}

var networks = map[string]network{social.BufferIG: {service: "instagram"}}

// Provider publishes to one network through Buffer. The credential is the owner's personal API key.
type Provider struct {
	key string
	net network
	cfg adapterkit.Config
	// api answers lookups; single sends createPost and follows no redirect, which would send it twice; uploads has no
	// timeout of its own because a large video takes as long as the caller allows.
	api, single, uploads *http.Client
	singleMax, partSize  int64
}

var _ social.Provider = (*Provider)(nil)

// New returns the adapter for one provider key of Buffer.
func New(key string, cfg adapterkit.Config, client *http.Client) *Provider {
	if client == nil {
		client = social.NewHTTPClient(0)
	}
	create, uploads := *client, *client
	create.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	uploads.Timeout = 0
	uploads.CheckRedirect = create.CheckRedirect
	return &Provider{key: key, net: networks[key], cfg: cfg, api: client, single: &create, uploads: &uploads,
		singleMax: defaultSingleMax, partSize: defaultPartSize}
}

// Key implements social.Provider.
func (p *Provider) Key() string { return p.key }

type gqlError struct {
	Message    string `json:"message"`
	Path       []any  `json:"path"`
	Extensions struct {
		Code string `json:"code"`
	} `json:"extensions"`
}

type gqlBody struct {
	Data   json.RawMessage `json:"data"`
	Errors []gqlError      `json:"errors"`
}

func (b gqlBody) has(code string) bool {
	return slices.ContainsFunc(b.Errors, func(e gqlError) bool { return e.Extensions.Code == code })
}

func (b gqlBody) message() string {
	for _, e := range b.Errors {
		if e.Message != "" {
			return e.Message
		}
	}
	return ""
}

// send posts one GraphQL document. The error is about the transport only; body is empty when the answer is not JSON.
func (p *Provider) send(ctx context.Context, client *http.Client, key, doc string, vars map[string]any) (social.Response, gqlBody, error) {
	var body gqlBody
	req, err := social.NewJSONRequest(ctx, http.MethodPost, p.cfg.Host(apiURL), map[string]any{"query": doc, "variables": vars})
	if err != nil {
		return social.Response{}, body, adapterkit.Permanent("request_failed", "could not build the request", err)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	res, err := social.Do(client, req)
	if err != nil {
		return res, body, adapterkit.Redacted(err, key)
	}
	if json.Unmarshal(res.Body, &body) != nil {
		body = gqlBody{}
	}
	return res, body, nil
}

// refusal reads the answers that mean the same for every request: a refused key, a missing permission, a rate limit.
func (p *Provider) refusal(res social.Response, body gqlBody, key string) *social.Error {
	msg := social.Redact(body.message(), key)
	switch {
	case body.has("INSUFFICIENT_SCOPE"), res.Status == http.StatusForbidden && insufficientScope(res.Body):
		return &social.Error{Kind: social.AuthExpired, Code: CodeKeyScope, Message: "the Buffer API key lacks a permission: " + msg, HTTPStatus: res.Status}
	case res.Status == http.StatusUnauthorized, body.has("UNAUTHORIZED"):
		return &social.Error{Kind: social.AuthExpired, Code: CodeKeyRefused, Message: "Buffer refused the API key", HTTPStatus: res.Status}
	case res.Status == http.StatusTooManyRequests, body.has("RATE_LIMIT_EXCEEDED"):
		e := social.ClassifyHTTP(http.StatusTooManyRequests, res.Header, "rate_limited", "Buffer's request limit is reached")
		e.HTTPStatus = res.Status
		return e
	}
	return nil
}

func insufficientScope(raw []byte) bool {
	var v struct {
		Error string `json:"error"`
	}
	return json.Unmarshal(raw, &v) == nil && v.Error == "insufficient_scope" || strings.Contains(string(raw), "INSUFFICIENT_SCOPE")
}

// query runs a lookup and decodes its data into out. A lookup changes nothing at Buffer.
func (p *Provider) query(ctx context.Context, key, doc string, vars map[string]any, out any) error {
	res, body, err := p.send(ctx, p.api, key, doc, vars)
	if err != nil {
		return err
	}
	if e := p.refusal(res, body, key); e != nil {
		return e
	}
	msg := social.Redact(body.message(), key)
	fail := func(kind social.ErrorKind, code string) error {
		return &social.Error{Kind: kind, Code: code, Message: "Buffer: " + msg, HTTPStatus: res.Status}
	}
	switch {
	case res.Status >= 500:
		return fail(social.Retryable, "server_error")
	case body.has("NOT_FOUND"):
		return fail(social.Permanent, codeNotFound)
	case body.has("FORBIDDEN"):
		return fail(social.Permanent, codeForbidden)
	case res.Status < 200 || res.Status >= 300:
		return fail(social.Permanent, "http_error")
	case len(body.Errors) > 0:
		return fail(social.Retryable, "buffer_unexpected")
	case len(body.Data) == 0 || json.Unmarshal(body.Data, out) != nil:
		return adapterkit.Unknown("bad_response", "Buffer sent an answer that cannot be read")
	}
	return nil
}

type channel struct {
	ID             string `json:"id"`
	OrganizationID string `json:"organizationId"`
	Name           string `json:"name"`
	DisplayName    string `json:"displayName"`
	Service        string `json:"service"`
	Type           string `json:"type"`
	Avatar         string `json:"avatar"`
	ServiceID      string `json:"serviceId"`
	Disconnected   bool   `json:"isDisconnected"`
	Locked         bool   `json:"isLocked"`
	QueuePaused    bool   `json:"isQueuePaused"`
}

const channelFields = `id organizationId name displayName service type avatar serviceId isDisconnected isLocked isQueuePaused`

// personal reports an Instagram personal profile, which Buffer can only send a reminder for.
func (c channel) personal() bool { return c.Type == "profile" }

// usable checks that the channel can take a post at all. A lost channel is repaired at Buffer.
func (p *Provider) usable(c channel) *social.Error {
	switch {
	case c.ID == "" || c.Disconnected || c.Locked:
		return &social.Error{Kind: social.AuthExpired, Code: CodeChannelLost, Message: "the channel is disconnected or locked at Buffer: reconnect it there"}
	case c.Service != p.net.service:
		return adapterkit.Permanent(CodeRejected, "the Buffer channel belongs to another network", nil)
	}
	return nil
}

func (p *Provider) info(c channel) social.AccountInfo {
	name := c.DisplayName
	if name == "" {
		name = c.Name
	}
	return social.AccountInfo{ExternalAccountID: c.ID, DisplayName: name, Username: c.Name, AvatarURL: c.Avatar, AccountType: c.Type, NetworkAccountID: c.ServiceID}
}

func (p *Provider) channel(ctx context.Context, key, id string) (channel, error) {
	var out struct {
		Channel channel `json:"channel"`
	}
	err := p.query(ctx, key, `query($channel: ChannelInput!) { channel(input: $channel) { `+channelFields+` } }`,
		map[string]any{"channel": map[string]any{"id": id}}, &out)
	if err != nil && social.AsError(err).Code == codeNotFound {
		return channel{}, p.usable(channel{})
	}
	return out.Channel, err
}

// ValidateAccount implements social.Provider: it reads the channel.
func (p *Provider) ValidateAccount(ctx context.Context, cred social.Credential, acct social.Account) (social.AccountInfo, error) {
	c, err := p.channel(ctx, cred.AccessToken, acct.ExternalAccountID)
	if err != nil {
		return social.AccountInfo{}, err
	}
	if e := p.usable(c); e != nil {
		return social.AccountInfo{}, e
	}
	return p.info(c), nil
}
