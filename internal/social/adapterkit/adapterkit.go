// Package adapterkit holds helpers shared by the real provider adapters in internal/social/<provider>: app
// configuration, HTTP calls with error classification and secret redaction, write-ahead provider state for
// resume/reconcile, OAuth/PKCE helpers, media reading and caption matching. It defines no platform endpoints.
package adapterkit

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
	"github.com/kittithon-p/dream-social/internal/social"
)

// Config is the app-level configuration of one provider adapter. Per-account secrets (page tokens, channel
// secrets, app passwords) never live here: they arrive as social.Credential.
type Config struct {
	ClientID     string // app id / client id / client key
	ClientSecret string // app secret / client secret
	// RedirectBase is the public APP_URL; OAuth redirect URIs are passed explicitly to AuthorizeURL/Exchange.
	RedirectBase string
	// BaseURL replaces the scheme+host of EVERY API/upload host the adapter calls (official paths are kept). Empty
	// means the official hosts. Tests point it at an httptest server.
	BaseURL string
	// AuthURL overrides the browser authorization endpoint (full URL without query).
	AuthURL string
	// Version is the API version where the platform versions its API (Graph v27.0, Linkedin-Version 202611).
	Version      string
	PollInterval time.Duration // media/container status polling interval (adapter default when zero)
	PollTimeout  time.Duration // maximum time to wait for processing (adapter default when zero)
	Now          func() time.Time
	Extra        map[string]string // provider specific settings (e.g. default Mastodon instance)
}

// Host returns BaseURL when set, otherwise def (an official scheme+host).
func (c Config) Host(def string) string {
	if c.BaseURL != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return def
}

// AuthEndpoint returns AuthURL when set, otherwise def.
func (c Config) AuthEndpoint(def string) string {
	if c.AuthURL != "" {
		return c.AuthURL
	}
	return def
}

// VersionOr returns Version or def.
func (c Config) VersionOr(def string) string {
	if c.Version != "" {
		return c.Version
	}
	return def
}

// Clock returns the current UTC time.
func (c Config) Clock() time.Time {
	if c.Now != nil {
		return c.Now().UTC()
	}
	return time.Now().UTC()
}

// Interval returns the poll interval or def.
func (c Config) Interval(def time.Duration) time.Duration {
	if c.PollInterval > 0 {
		return c.PollInterval
	}
	return def
}

// MaxWait returns the poll timeout or def.
func (c Config) MaxWait(def time.Duration) time.Duration {
	if c.PollTimeout > 0 {
		return c.PollTimeout
	}
	return def
}

// Poll waits for check using the configured interval/timeout (defaults def interval / def maxWait).
func (c Config) Poll(ctx context.Context, interval, maxWait time.Duration, check func(ctx context.Context) (bool, error)) error {
	return social.Poll(ctx, c.Interval(interval), c.MaxWait(maxWait), check)
}

// ---------------------------------------------------------------------------------------------------------------
// HTTP

// Mapper converts a non-2xx response into a provider error.
type Mapper func(res social.Response) *social.Error

// HTTP sends requests for one adapter call. Map classifies non-2xx responses (DefaultError when nil) and every
// error is redacted of Secrets before it is returned.
type HTTP struct {
	Client  *http.Client
	Map     Mapper
	Secrets []string
	Header  http.Header // added to every request (Authorization, version headers ...)
	// Observe (optional) sees every request that was made and its outcome, for usage accounting.
	Observe func(req *http.Request, res social.Response, err error)
}

// Do sends req. Statuses in accept (in addition to 2xx) are returned without error.
func (h HTTP) Do(req *http.Request, accept ...int) (social.Response, error) {
	for k, vs := range h.Header {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	res, err := social.Do(h.Client, req)
	if h.Observe != nil {
		h.Observe(req, res, err)
	}
	if err != nil {
		if errors.Is(err, safehttp.ErrBlocked) {
			err = Permanent("blocked_address", "this server address is not allowed: it must be a public https host", err)
		}
		return res, Redacted(err, h.Secrets...)
	}
	if (res.Status >= 200 && res.Status < 300) || slices.Contains(accept, res.Status) {
		return res, nil
	}
	m := h.Map
	if m == nil {
		m = DefaultError
	}
	return res, Redacted(m(res), h.Secrets...)
}

// JSON sends a JSON request (body may be nil) and decodes a 2xx response into out (when non-nil).
func (h HTTP) JSON(ctx context.Context, method, rawURL string, body, out any, hdr http.Header) (social.Response, error) {
	req, err := social.NewJSONRequest(ctx, method, rawURL, body)
	if err != nil {
		return social.Response{}, Permanent("bad_request", "could not build request", err)
	}
	return h.send(req, hdr, out)
}

// Form sends an application/x-www-form-urlencoded request and decodes the response into out.
func (h HTTP) Form(ctx context.Context, method, rawURL string, form url.Values, out any, hdr http.Header) (social.Response, error) {
	req, err := social.NewFormRequest(ctx, method, rawURL, form)
	if err != nil {
		return social.Response{}, Permanent("bad_request", "could not build request", err)
	}
	return h.send(req, hdr, out)
}

// Get sends a GET with query parameters and decodes the response into out.
func (h HTTP) Get(ctx context.Context, rawURL string, q url.Values, out any, hdr http.Header) (social.Response, error) {
	if len(q) > 0 {
		sep := "?"
		if strings.Contains(rawURL, "?") {
			sep = "&"
		}
		rawURL += sep + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return social.Response{}, Permanent("bad_request", "could not build request", err)
	}
	req.Header.Set("Accept", "application/json")
	return h.send(req, hdr, out)
}

// Raw sends a request with an arbitrary body and content type.
func (h HTTP) Raw(ctx context.Context, method, rawURL, contentType string, body []byte, out any, hdr http.Header, accept ...int) (social.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, bytes.NewReader(body))
	if err != nil {
		return social.Response{}, Permanent("bad_request", "could not build request", err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for k, vs := range hdr {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	res, err := h.Do(req, accept...)
	if err != nil {
		return res, err
	}
	if out != nil && len(bytes.TrimSpace(res.Body)) > 0 && res.Status >= 200 && res.Status < 300 {
		return res, Decode(res, out)
	}
	return res, nil
}

func (h HTTP) send(req *http.Request, hdr http.Header, out any) (social.Response, error) {
	for k, vs := range hdr {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	res, err := h.Do(req)
	if err != nil {
		return res, err
	}
	if out != nil && len(bytes.TrimSpace(res.Body)) > 0 {
		return res, Decode(res, out)
	}
	return res, nil
}

// Decode decodes a JSON body using json.Number for numbers (ids may exceed 2^53).
func Decode(res social.Response, v any) error {
	dec := json.NewDecoder(bytes.NewReader(res.Body))
	dec.UseNumber()
	if err := dec.Decode(v); err != nil {
		return &social.Error{Kind: social.Unknown, Code: "bad_response", Message: "provider returned a response that could not be decoded", HTTPStatus: res.Status, Err: err}
	}
	return nil
}

// Bearer returns an Authorization: Bearer header.
func Bearer(token string) http.Header {
	return http.Header{"Authorization": {"Bearer " + token}}
}

// DefaultError classifies a non-2xx response by status, extracting a human message from common body shapes.
func DefaultError(res social.Response) *social.Error {
	return social.ClassifyHTTP(res.Status, res.Header, "", BodyMessage(res.Body))
}

// BodyMessage extracts a message from common JSON error shapes; falls back to the (truncated) raw body.
func BodyMessage(body []byte) string {
	var m map[string]any
	if err := json.Unmarshal(body, &m); err == nil {
		for _, k := range []string{"message", "error_description", "detail", "title", "error_message"} {
			if s, ok := m[k].(string); ok && s != "" {
				return s
			}
		}
		if e, ok := m["error"].(map[string]any); ok {
			if s, ok := e["message"].(string); ok && s != "" {
				return s
			}
		}
		if s, ok := m["error"].(string); ok && s != "" {
			return s
		}
	}
	s := strings.TrimSpace(string(body))
	if len(s) > 300 {
		s = s[:300]
	}
	if s == "" {
		return "empty response"
	}
	return s
}

// Redacted returns err as *social.Error with every secret removed from its message and wrapped error text.
func Redacted(err error, secrets ...string) error {
	if err == nil {
		return nil
	}
	e := social.AsError(err)
	cp := *e
	cp.Message = social.Redact(cp.Message, secrets...)
	cp.Err = redactErr(cp.Err, secrets)
	return &cp
}

type redactedError struct {
	msg   string
	cause error
}

func (r *redactedError) Error() string { return r.msg }
func (r *redactedError) Unwrap() error { return r.cause }

func redactErr(err error, secrets []string) error {
	if err == nil {
		return nil
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		cp := *ue
		cp.URL = social.Redact(ue.URL, secrets...)
		cp.Err = redactErr(ue.Err, secrets)
		return &cp
	}
	msg := err.Error()
	for _, s := range secrets {
		if len(s) >= 6 && strings.Contains(msg, s) {
			// Keep context errors reachable for errors.Is without exposing the original text.
			var cause error
			switch {
			case errors.Is(err, context.DeadlineExceeded):
				cause = context.DeadlineExceeded
			case errors.Is(err, context.Canceled):
				cause = context.Canceled
			}
			return &redactedError{msg: social.Redact(msg, secrets...), cause: cause}
		}
	}
	return err
}

// Permanent builds a permanent error.
func Permanent(code, msg string, err error) *social.Error {
	return &social.Error{Kind: social.Permanent, Code: code, Message: msg, Err: err}
}

// Unknown builds an unknown-outcome error (the engine reconciles before any retry).
func Unknown(code, msg string) *social.Error {
	return &social.Error{Kind: social.Unknown, Code: code, Message: msg}
}

// Retryable builds a transient error.
func Retryable(code, msg string) *social.Error {
	return &social.Error{Kind: social.Retryable, Code: code, Message: msg}
}

// ---------------------------------------------------------------------------------------------------------------
// Capabilities

// MediaKinds lists the kinds of the request's media.
func MediaKinds(media []social.Media) []string {
	out := make([]string, 0, len(media))
	for _, m := range media {
		out = append(out, m.Kind)
	}
	return out
}

// Capability maps a request to the capability-matrix key it needs (text, image, video, carousel, reels_short ...).
func Capability(req social.PublishRequest) string {
	return social.FormatCapability(req.Format, MediaKinds(req.Media))
}

// NotSupported returns the Permanent not_supported error for a platform capability, with the dictionary's English reason.
func NotSupported(platform, capability string) *social.Error {
	reason, ok := locales.Text(locales.Default, "capabilityReasons", platform+"."+capability, nil, "")
	if !ok {
		reason = fmt.Sprintf("%s does not support %s through its official API", platform, capability)
	}
	return &social.Error{Kind: social.Permanent, Code: "not_supported", Message: reason}
}

// Require returns NotSupported unless capability is one of allowed.
func Require(platform, capability string, allowed ...string) error {
	if slices.Contains(allowed, capability) {
		return nil
	}
	return NotSupported(platform, capability)
}

// ---------------------------------------------------------------------------------------------------------------
// Provider state (write-ahead checkpoints)

// State is the provider_state of a publish attempt: the PriorState of earlier attempts merged with ids created
// by this one. Save persists it through PublishRequest.Checkpoint BEFORE the next remote step.
type State struct {
	values map[string]any
	save   func(context.Context, map[string]any) error
	// earlier is true while the "request sent" marker comes from an earlier attempt, whose answer was lost.
	earlier bool
}

// NewState starts from req.PriorState.
func NewState(req social.PublishRequest) *State {
	v := make(map[string]any, len(req.PriorState)+4)
	maps.Copy(v, req.PriorState)
	s := &State{values: v, save: req.Checkpoint}
	s.earlier = s.Str(keyCreateSent) != ""
	return s
}

// Str returns a string value ("" when absent).
func (s *State) Str(k string) string {
	switch x := s.values[k].(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case bool:
		return strconv.FormatBool(x)
	}
	return ""
}

// List returns a string list value ([]string or []any after a JSON round trip).
func (s *State) List(k string) []string {
	switch x := s.values[k].(type) {
	case []string:
		return slices.Clone(x)
	case []any:
		out := make([]string, 0, len(x))
		for _, v := range x {
			if str, ok := v.(string); ok {
				out = append(out, str)
			}
		}
		return out
	}
	return nil
}

// Time returns an RFC 3339 time value.
func (s *State) Time(k string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339Nano, s.Str(k))
	return t, err == nil
}

// Values returns a copy of the state.
func (s *State) Values() map[string]any { return maps.Clone(s.values) }

// Save merges kv and checkpoints the whole state.
func (s *State) Save(ctx context.Context, kv map[string]any) error {
	maps.Copy(s.values, kv)
	return s.flush(ctx)
}

// Delete removes keys and checkpoints.
func (s *State) Delete(ctx context.Context, keys ...string) error {
	for _, k := range keys {
		delete(s.values, k)
	}
	return s.flush(ctx)
}

func (s *State) flush(ctx context.Context) error {
	if s.save == nil {
		return nil
	}
	if err := s.save(ctx, maps.Clone(s.values)); err != nil {
		return &social.Error{Kind: social.Retryable, Code: "checkpoint_failed", Message: "could not persist provider state before the next step", Err: err}
	}
	return nil
}

// Begin records the reconciliation marker (first attempt start time and normalized caption hash) before the
// first remote call of an attempt.
func (s *State) Begin(ctx context.Context, now time.Time, caption string) error {
	kv := map[string]any{"caption_sha256": CaptionHash(caption)}
	if _, ok := s.Time("started_at"); !ok {
		kv["started_at"] = now.UTC().Format(time.RFC3339Nano)
	}
	return s.Save(ctx, kv)
}

// StartedAt returns the attempt start marker.
func (s *State) StartedAt() (time.Time, bool) { return s.Time("started_at") }

// ---------------------------------------------------------------------------------------------------------------
// Matching for reconciliation

var urlRe = regexp.MustCompile(`https?://\S+`)

// NormalizeText lowercases, removes URLs (platforms shorten/expand them) and collapses whitespace.
func NormalizeText(s string) string {
	s = html.UnescapeString(s)
	s = urlRe.ReplaceAllString(s, " ")
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// CaptionHash is sha256(NormalizeText(caption)) in hex.
func CaptionHash(s string) string {
	sum := sha256.Sum256([]byte(NormalizeText(s)))
	return hex.EncodeToString(sum[:])
}

var tagRe = regexp.MustCompile(`<[^>]*>`)

// StripHTML converts simple HTML (Mastodon status content) to text.
func StripHTML(s string) string {
	s = strings.NewReplacer("<br>", " ", "<br/>", " ", "<br />", " ", "</p>", " ").Replace(s)
	return html.UnescapeString(tagRe.ReplaceAllString(s, ""))
}

// TextMatches reports whether a remote post text is the caption we sent (after normalization). A long common
// prefix also matches because platforms may truncate or append text.
func TextMatches(remote, caption string) bool {
	a, b := NormalizeText(remote), NormalizeText(caption)
	if a == b {
		return true
	}
	n := min(len(a), len(b))
	return n >= 40 && a[:n] == b[:n]
}

// ReconcileSkew is the tolerance before the attempt start when matching remote creation times.
const ReconcileSkew = 2 * time.Minute

// InWindow reports whether a remote creation time can belong to an attempt started at started.
func InWindow(created, started time.Time) bool {
	return !created.Before(started.Add(-ReconcileSkew))
}

// ---------------------------------------------------------------------------------------------------------------
// Media

// OpenMedia opens the bytes of a stored media item.
func OpenMedia(ctx context.Context, m social.Media) (io.ReadCloser, error) {
	if m.Open == nil {
		return nil, Permanent("media_unavailable", "media bytes are not available for upload", nil)
	}
	rc, err := m.Open(ctx)
	if err != nil {
		return nil, &social.Error{Kind: social.Retryable, Code: "media_read_failed", Message: "could not read the media file from storage", Err: err}
	}
	return rc, nil
}

// ReadMedia reads a whole media item, refusing anything larger than max bytes (0 = no limit beyond 2 GiB).
func ReadMedia(ctx context.Context, m social.Media, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = 2 << 30
	}
	if m.SizeBytes > maxBytes {
		return nil, Permanent("media_too_large", fmt.Sprintf("media is %d bytes, the platform limit is %d", m.SizeBytes, maxBytes), nil)
	}
	rc, err := OpenMedia(ctx, m)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	b, err := io.ReadAll(io.LimitReader(rc, maxBytes+1))
	if err != nil {
		return nil, &social.Error{Kind: social.Retryable, Code: "media_read_failed", Message: "could not read the media file from storage", Err: err}
	}
	if int64(len(b)) > maxBytes {
		return nil, Permanent("media_too_large", fmt.Sprintf("media exceeds the platform limit of %d bytes", maxBytes), nil)
	}
	return b, nil
}

// MimeOr returns the media mime type or def.
func MimeOr(m social.Media, def string) string {
	if m.MimeType != "" {
		return m.MimeType
	}
	return def
}

// RequireURL returns the public URL of a media item for pull-based platforms.
func RequireURL(m social.Media) (string, error) {
	if m.URL == "" {
		return "", Permanent("media_url_required", "this platform downloads media from a public HTTPS URL, but none is available", nil)
	}
	return m.URL, nil
}

// ---------------------------------------------------------------------------------------------------------------
// Options

// OptString returns a string option.
func OptString(opts map[string]any, k string) string {
	switch v := opts[k].(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	}
	return ""
}

// OptBool returns a boolean option.
func OptBool(opts map[string]any, k string) (value, ok bool) {
	switch v := opts[k].(type) {
	case bool:
		return v, true
	case string:
		b, err := strconv.ParseBool(v)
		return b, err == nil
	}
	return false, false
}

// OptTime parses a time option given as RFC 3339 text or unix seconds.
func OptTime(opts map[string]any, k string) (time.Time, bool) {
	s := OptString(opts, k)
	if s == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC(), true
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
		return time.Unix(n, 0).UTC(), true
	}
	return time.Time{}, false
}

// OptStrings returns a string list option.
func OptStrings(opts map[string]any, k string) []string {
	switch v := opts[k].(type) {
	case []string:
		return v
	case []any:
		var out []string
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case string:
		if v == "" {
			return nil
		}
		return strings.Split(v, ",")
	}
	return nil
}

// ---------------------------------------------------------------------------------------------------------------
// OAuth

// PKCEChallenge returns the S256 code challenge for a verifier.
func PKCEChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// Token is the common OAuth 2.0 token response.
type Token struct {
	AccessToken           string      `json:"access_token"`
	RefreshToken          string      `json:"refresh_token"`
	ExpiresIn             json.Number `json:"expires_in"`
	RefreshExpiresIn      json.Number `json:"refresh_expires_in"`
	RefreshTokenExpiresIn json.Number `json:"refresh_token_expires_in"`
	Scope                 string      `json:"scope"`
	TokenType             string      `json:"token_type"`
}

// Credential converts the token response.
func (t Token) Credential(now time.Time) social.Credential {
	c := social.Credential{AccessToken: t.AccessToken, RefreshToken: t.RefreshToken, Scopes: SplitScopes(t.Scope)}
	if n, err := t.ExpiresIn.Int64(); err == nil && n > 0 {
		at := now.Add(time.Duration(n) * time.Second)
		c.ExpiresAt = &at
	}
	rn := t.RefreshExpiresIn
	if rn == "" {
		rn = t.RefreshTokenExpiresIn
	}
	if n, err := rn.Int64(); err == nil && n > 0 {
		at := now.Add(time.Duration(n) * time.Second)
		c.RefreshExpiresAt = &at
	}
	return c
}

// SplitScopes splits a space- or comma-separated scope string.
func SplitScopes(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == ',' })
}

// NoTokenError is returned when a token endpoint answers 2xx without an access token.
func NoTokenError() *social.Error {
	return &social.Error{Kind: social.AuthExpired, Code: "no_access_token", Message: "token endpoint returned no access token"}
}

// ---------------------------------------------------------------------------------------------------------------
// Ids

// RandomHex returns n random bytes hex-encoded.
func RandomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// UUIDFromKey returns key when it already is a UUID, otherwise a deterministic RFC 9562 version-8 UUID derived
// from sha256(key) (stable across retries of the same idempotency key). An empty key yields a random UUID.
func UUIDFromKey(key string) string {
	if uuidRe.MatchString(key) {
		return strings.ToLower(key)
	}
	var b [16]byte
	if key == "" {
		_, _ = rand.Read(b[:])
	} else {
		sum := sha256.Sum256([]byte(key))
		copy(b[:], sum[:16])
	}
	b[6] = (b[6] & 0x0f) | 0x80 // version 8
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 9562 variant
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}
