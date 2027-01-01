package social

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Provider keys stored in social_accounts.provider. They match the capability matrix keys except that YouTube Shorts
// is a content format of the youtube provider (capability key youtube_shorts).
const (
	Facebook       = "facebook"
	Instagram      = "instagram"
	Threads        = "threads"
	X              = "x"
	TikTok         = "tiktok"
	YouTube        = "youtube"
	LinkedIn       = "linkedin"
	Pinterest      = "pinterest"
	LineOA         = "line_oa"
	GoogleBusiness = "google_business"
	Bluesky        = "bluesky"
	Mastodon       = "mastodon"
	// BufferIG is an Instagram account reached through a Buffer channel.
	BufferIG = "buffer_ig"
	Mock     = "mock"
)

// Network is the social network a provider posts to. The rules of a post (length, media, hashtags, links) are the
// network's, whichever way the account is connected.
func Network(provider string) string {
	if provider == BufferIG {
		return Instagram
	}
	return provider
}

// AllProviders lists every real provider key (mock excluded).
var AllProviders = []string{Facebook, Instagram, Threads, X, TikTok, YouTube, LinkedIn, Pinterest, LineOA, GoogleBusiness, Bluesky, Mastodon, BufferIG}

// Content formats of a post target.
const (
	FormatFeed      = "feed"
	FormatReel      = "reel"
	FormatStory     = "story"
	FormatCarousel  = "carousel"
	FormatVideo     = "video"
	FormatShort     = "short"
	FormatText      = "text"
	FormatPin       = "pin"
	FormatBroadcast = "broadcast"
)

// Credential is the decrypted secret material of one connected account. It never leaves the worker process and is
// never logged (String redacts it).
type Credential struct {
	AccessToken      string
	RefreshToken     string
	Extra            map[string]string // page token, DPoP key, channel secret, instance client secret ...
	Scopes           []string
	ExpiresAt        *time.Time
	RefreshExpiresAt *time.Time
	// AppID is the platform app the tokens were issued to (nil = the environment's). Storage keeps it with them.
	AppID *uuid.UUID
}

// String implements fmt.Stringer without exposing secrets.
func (Credential) String() string { return "social.Credential{REDACTED}" }

// GoString implements fmt.GoStringer without exposing secrets.
func (c Credential) GoString() string { return c.String() }

// NeedsRefresh reports whether the access token expires within skew.
func (c Credential) NeedsRefresh(now time.Time, skew time.Duration) bool {
	return c.ExpiresAt != nil && c.ExpiresAt.Before(now.Add(skew))
}

// Account identifies the connected account a request is for.
type Account struct {
	ID                uuidString // internal social_accounts.id
	ExternalAccountID string     // page id, ig user id, channel id, DID, acct@instance
	InstanceURL       string     // Mastodon instance / Bluesky PDS (https://...)
	Username          string
	Flags             map[string]bool // capability_flags, e.g. tiktok.direct_post_audited
}

// uuidString keeps this package free of a uuid dependency for adapters.
type uuidString = string

// Media is one attachment, already validated and stored. Providers that pull from a URL use URL (a signed URL valid
// long enough for the provider to fetch it); providers that need bytes call Open.
type Media struct {
	AssetID    string
	Kind       string // image | video | gif
	MimeType   string
	URL        string
	PreviewURL string // small JPEG still (image thumbnail or video poster) behind the same kind of signed URL; may be empty
	SizeBytes  int64
	Width      int
	Height     int
	DurationMs int
	AltText    string
	Open       func(ctx context.Context) (io.ReadCloser, error)
}

// PublishRequest is everything a provider needs to publish one post target.
type PublishRequest struct {
	Account        Account
	Format         string
	Caption        string // final caption for this platform (overrides already applied, UTM already appended)
	FirstComment   string
	LinkURL        string
	Media          []Media
	Options        map[string]any // provider specific: board_id, privacy_level, title, scheduled_publish_time ...
	IdempotencyKey string         // stable per target attempt series; sent where the provider supports it
	// PriorState is the provider_state persisted by an earlier attempt (container ids, upload ids). Adapters must
	// resume from it instead of creating duplicates.
	PriorState map[string]any
	// Checkpoint persists intermediate provider state before the next remote step, so a crash or timeout can be
	// reconciled without re-creating the post.
	Checkpoint func(ctx context.Context, state map[string]any) error
}

// PriorState keys shared by the adapters and the engine. StateCreateSent marks that the post-creating request was sent
// without a known outcome. When a person chooses to send the target again, the engine copies that marker to
// StateResendFor: an adapter that otherwise refuses to repeat the request may repeat it while the two are equal.
const (
	StateCreateSent = "create_sent_at"
	StateResendFor  = "resend_for"
	// StateSearchKey identifies the request (channel, files, text) of an adapter that may have to look for its post,
	// and StateTakenPosts lists the posts the engine found to belong to another target.
	StateSearchKey  = "search_key"
	StateTakenPosts = "taken_posts"
)

// CodeResendNeedsConfirmation is the error code of an adapter that will not repeat a request with an unknown outcome:
// a person has to check the platform and then retry that one target (or resolve it).
const CodeResendNeedsConfirmation = "resend_needs_confirmation"

// PublishResult describes a published post.
type PublishResult struct {
	ExternalID      string
	URL             string
	PublishedAt     time.Time
	FirstCommentID  string
	FirstCommentErr *Error // first comment failure does not fail the post
	// Searched marks a post recognised by its content, not by an id the platform gave for this request.
	Searched bool
}

// ReconcileResult answers "was this actually published?" after an UNKNOWN outcome.
type ReconcileResult struct {
	Found      bool
	ExternalID string
	URL        string
	// Definitive is false when the provider gives no reliable way to tell (e.g. TikTok private posts); the target
	// then stays UNKNOWN for a human to resolve instead of being retried blindly.
	Definitive bool
	// Listed marks a definitive not-found that was inferred from a list of recent posts. Lists can lag behind a publish,
	// so the engine keeps checking for its settling window before it sends the post again.
	Listed bool
	// RepeatSafe means the platform was not asked whether the post exists: it may, and only sending the very same
	// request again is harmless (the platform recognises it). Running out of attempts therefore says nothing about
	// whether the post is online.
	RepeatSafe bool
	// PublishedAt is the platform's own time of the found post; zero when it does not say.
	PublishedAt time.Time
	// Reason is a status code for a person when the platform answered but nothing is settled, so the target stays
	// UNKNOWN (e.g. the post waits for an approval there). Empty keeps the engine's own wording.
	Reason string
	// Searched has the same meaning as in PublishResult.
	Searched bool
}

// AccountInfo is returned when connecting or validating an account.
type AccountInfo struct {
	ExternalAccountID string
	DisplayName       string
	Username          string
	AvatarURL         string
	AccountType       string
	InstanceURL       string
	// NetworkAccountID is the id of the account at the network, where ExternalAccountID is a relay's id of it.
	NetworkAccountID string
	// Unavailable is the error code saying why this account is shown but cannot be connected; empty when it can be.
	Unavailable string
	Credential  *Credential // per-account credential when the provider issues one (Facebook page tokens)
}

// HealthCheckCosts are the platforms left out of the periodic account check because reading an account costs money.
var HealthCheckCosts = []string{X}

// Provider is implemented by every platform adapter and by the mock provider.
type Provider interface {
	Key() string
	// Publish performs the publish sequence. It must return *Error for every failure so the engine can decide between
	// retry, re-auth, give up and UNKNOWN.
	Publish(ctx context.Context, cred Credential, req PublishRequest) (PublishResult, error)
	// Reconcile checks whether a previous attempt that ended UNKNOWN actually created the post.
	Reconcile(ctx context.Context, cred Credential, req PublishRequest) (ReconcileResult, error)
	// ValidateAccount confirms the credential still works for the account.
	ValidateAccount(ctx context.Context, cred Credential, acct Account) (AccountInfo, error)
}

// Refresher is implemented by providers whose tokens expire and can be refreshed.
type Refresher interface {
	Refresh(ctx context.Context, cred Credential) (Credential, error)
}

// Deleter is implemented by providers whose API can delete a published post.
type Deleter interface {
	Delete(ctx context.Context, cred Credential, acct Account, externalID string) error
}

// CommentDeleter is implemented by providers whose API can delete the first comment we added under a post.
type CommentDeleter interface {
	DeleteComment(ctx context.Context, cred Credential, acct Account, postID, commentID string) error
}

// OAuthConnector is implemented by providers connected through an OAuth authorization-code flow.
type OAuthConnector interface {
	AuthorizeURL(state, codeVerifier, redirectURI string) string
	// Exchange trades the code for credentials and returns the accounts the user may connect (e.g. every Facebook page).
	Exchange(ctx context.Context, code, codeVerifier, redirectURI string) (Credential, []AccountInfo, error)
}

// ErrorKind classifies provider failures for the publishing engine.
type ErrorKind string

// Error kinds.
const (
	Retryable   ErrorKind = "retryable"    // transient: retry with backoff
	RateLimited ErrorKind = "rate_limited" // retry after RetryAfter, mark account rate_limited
	AuthExpired ErrorKind = "auth_expired" // refresh token or ask the user to reconnect; never blind-retry
	Permanent   ErrorKind = "permanent"    // invalid content/permission: fail the target
	Unknown     ErrorKind = "unknown"      // request may have succeeded: reconcile before any retry
)

// Error is the typed error every adapter returns.
type Error struct {
	Kind       ErrorKind
	Code       string // stable code, e.g. media_not_ready, duplicate_content, token_expired
	Message    string // platform message, must not contain secrets
	HTTPStatus int
	RetryAfter time.Duration
	Err        error
}

func (e *Error) Error() string {
	if e.HTTPStatus != 0 {
		return fmt.Sprintf("%s %s (http %d): %s", e.Kind, e.Code, e.HTTPStatus, e.Message)
	}
	return fmt.Sprintf("%s %s: %s", e.Kind, e.Code, e.Message)
}

func (e *Error) Unwrap() error { return e.Err }

// AsError extracts *Error; anything else is treated as Unknown (the safe default: reconcile, never blind-retry).
func AsError(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &Error{Kind: Unknown, Code: "timeout", Message: "request timed out before a response was received", Err: err}
	}
	return &Error{Kind: Unknown, Code: "unclassified", Message: "unclassified error", Err: err}
}

// ClassifyHTTP maps an HTTP status to an error kind. sent reports whether the request may have reached the provider:
// a transport failure after sending is Unknown, before sending is Retryable.
func ClassifyHTTP(status int, header http.Header, code, message string) *Error {
	e := &Error{HTTPStatus: status, Code: code, Message: message}
	switch {
	case status == http.StatusTooManyRequests:
		e.Kind = RateLimited
		e.RetryAfter = ParseRetryAfter(header, time.Now())
	case status == http.StatusUnauthorized:
		e.Kind = AuthExpired
	case status == http.StatusRequestTimeout, status == http.StatusGatewayTimeout:
		e.Kind = Unknown
	case status >= 500:
		e.Kind = Retryable
	default:
		e.Kind = Permanent
	}
	if e.Code == "" {
		e.Code = "http_" + strconv.Itoa(status)
	}
	return e
}

// ParseRetryAfter reads Retry-After (seconds or HTTP date); zero when absent.
func ParseRetryAfter(h http.Header, now time.Time) time.Duration {
	v := strings.TrimSpace(h.Get("Retry-After"))
	if v == "" {
		return 0
	}
	if s, err := strconv.Atoi(v); err == nil && s >= 0 {
		return time.Duration(s) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil && t.After(now) {
		return t.Sub(now)
	}
	return 0
}

// Registry maps provider keys to adapters.
type Registry struct{ providers map[string]Provider }

// NewRegistry builds a registry. allowMock must be false in production so the mock can never publish there.
func NewRegistry(allowMock bool, providers ...Provider) (*Registry, error) {
	r := &Registry{providers: map[string]Provider{}}
	for _, p := range providers {
		if p.Key() == Mock && !allowMock {
			return nil, errors.New("social: mock provider is not allowed in this environment")
		}
		if _, dup := r.providers[p.Key()]; dup {
			return nil, fmt.Errorf("social: provider %q registered twice", p.Key())
		}
		r.providers[p.Key()] = p
	}
	return r, nil
}

// Get returns the adapter for key.
func (r *Registry) Get(key string) (Provider, bool) {
	p, ok := r.providers[key]
	return p, ok
}

// Keys lists the registered providers.
func (r *Registry) Keys() []string {
	out := make([]string, 0, len(r.providers))
	for k := range r.providers {
		out = append(out, k)
	}
	return out
}

// CapabilityKey maps a provider + content format to the capability-matrix platform key.
func CapabilityKey(provider, format string) string {
	if provider == YouTube && format == FormatShort {
		return "youtube_shorts"
	}
	return provider
}

// FormatCapability maps a content format to the capability that must be enabled for it.
func FormatCapability(format string, mediaKinds []string) string {
	switch format {
	case FormatReel, FormatShort:
		return "reels_short"
	case FormatStory:
		return "stories"
	case FormatCarousel:
		return "carousel"
	case FormatVideo:
		return "video"
	case FormatText, FormatBroadcast:
		if len(mediaKinds) == 0 {
			return "text"
		}
	}
	for _, k := range mediaKinds {
		if k == "video" {
			return "video"
		}
	}
	if len(mediaKinds) > 1 {
		return "carousel"
	}
	if len(mediaKinds) == 1 {
		return "image"
	}
	return "text"
}
