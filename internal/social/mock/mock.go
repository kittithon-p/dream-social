// Package mock is a simulated social provider for development and tests. It never talks to a network. It is
// rejected by social.NewRegistry when the mock is not allowed (production), and its posts are clearly fake
// (URLs under https://mock.dreamsocial.invalid/).
//
// Behaviour is scripted through the caption (or Options["mock"]) so tests and manual QA can trigger every path:
//
//	#mock:ok              publish succeeds (default)
//	#mock:fail            permanent failure (e.g. content rejected)
//	#mock:retry=N         the first N calls fail with a retryable 503
//	#mock:ratelimit       429 with Retry-After 60
//	#mock:auth            401 token expired
//	#mock:timeout         the post IS created but the response is lost (UNKNOWN; Reconcile finds it)
//	#mock:lost            the request is lost before the provider acts (UNKNOWN; Reconcile reports not found)
//	#mock:comment-fail    the post succeeds but the first comment fails
package mock

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
)

// Post is a post the mock "published".
type Post struct {
	ID             string
	AccountID      string
	Caption        string
	Format         string
	MediaCount     int
	FirstComment   string
	IdempotencyKey string
	At             time.Time
}

// Provider is the mock adapter. It is safe for concurrent use.
type Provider struct {
	mu      sync.Mutex
	posts   map[string]Post   // id -> post
	byKey   map[string]string // idempotency key -> id
	calls   map[string]int    // idempotency key -> publish calls
	delay   time.Duration
	nextID  int
	CallLog []string
}

// New returns an empty mock provider.
func New() *Provider {
	return &Provider{posts: map[string]Post{}, byKey: map[string]string{}, calls: map[string]int{}}
}

// SetDelay simulates provider latency.
func (p *Provider) SetDelay(d time.Duration) { p.mu.Lock(); p.delay = d; p.mu.Unlock() }

// Key implements social.Provider.
func (*Provider) Key() string { return social.Mock }

func directive(req social.PublishRequest) (string, int) {
	src := req.Caption
	if v, ok := req.Options["mock"].(string); ok {
		src = "#mock:" + v
	}
	i := strings.Index(src, "#mock:")
	if i < 0 {
		return "ok", 0
	}
	d := strings.Fields(src[i+len("#mock:"):])[0]
	if name, n, ok := strings.Cut(d, "="); ok {
		count, _ := strconv.Atoi(n)
		return name, count
	}
	return d, 0
}

// Publish implements social.Provider.
func (p *Provider) Publish(ctx context.Context, _ social.Credential, req social.PublishRequest) (social.PublishResult, error) {
	p.mu.Lock()
	delay := p.delay
	p.calls[req.IdempotencyKey]++
	call := p.calls[req.IdempotencyKey]
	p.CallLog = append(p.CallLog, "publish:"+req.IdempotencyKey)
	p.mu.Unlock()
	if delay > 0 {
		select {
		case <-ctx.Done():
			return social.PublishResult{}, &social.Error{Kind: social.Unknown, Code: "timeout", Message: "context ended", Err: ctx.Err()}
		case <-time.After(delay):
		}
	}
	if req.Checkpoint != nil {
		if err := req.Checkpoint(ctx, map[string]any{"mock_step": "container_created"}); err != nil {
			return social.PublishResult{}, err
		}
	}
	mode, n := directive(req)
	switch mode {
	case "fail":
		return social.PublishResult{}, &social.Error{Kind: social.Permanent, Code: "content_rejected", Message: "mock: content rejected", HTTPStatus: 400}
	case "retry":
		if call <= n {
			return social.PublishResult{}, &social.Error{Kind: social.Retryable, Code: "http_503", Message: "mock: service unavailable", HTTPStatus: 503}
		}
	case "ratelimit":
		return social.PublishResult{}, &social.Error{Kind: social.RateLimited, Code: "http_429", Message: "mock: rate limited", HTTPStatus: 429, RetryAfter: time.Minute}
	case "auth":
		return social.PublishResult{}, &social.Error{Kind: social.AuthExpired, Code: "token_expired", Message: "mock: token expired", HTTPStatus: 401}
	case "lost":
		return social.PublishResult{}, &social.Error{Kind: social.Unknown, Code: "timeout", Message: "mock: no response (request lost)"}
	}
	p.mu.Lock()
	if id, dup := p.byKey[req.IdempotencyKey]; dup && req.IdempotencyKey != "" {
		post := p.posts[id]
		p.mu.Unlock()
		return social.PublishResult{ExternalID: post.ID, URL: url(post.ID), PublishedAt: post.At}, nil
	}
	p.nextID++
	id := fmt.Sprintf("mock_%06d", p.nextID)
	post := Post{ID: id, AccountID: req.Account.ExternalAccountID, Caption: req.Caption, Format: req.Format, MediaCount: len(req.Media),
		FirstComment: req.FirstComment, IdempotencyKey: req.IdempotencyKey, At: time.Now().UTC()}
	p.posts[id] = post
	if req.IdempotencyKey != "" {
		p.byKey[req.IdempotencyKey] = id
	}
	p.mu.Unlock()
	if mode == "timeout" {
		return social.PublishResult{}, &social.Error{Kind: social.Unknown, Code: "timeout", Message: "mock: published but the response was lost"}
	}
	res := social.PublishResult{ExternalID: id, URL: url(id), PublishedAt: post.At}
	if req.FirstComment != "" {
		if mode == "comment-fail" {
			res.FirstCommentErr = &social.Error{Kind: social.Permanent, Code: "comment_rejected", Message: "mock: first comment rejected"}
		} else {
			res.FirstCommentID = id + "_c1"
		}
	}
	return res, nil
}

// Reconcile implements social.Provider: the mock can always answer definitively.
func (p *Provider) Reconcile(_ context.Context, _ social.Credential, req social.PublishRequest) (social.ReconcileResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.CallLog = append(p.CallLog, "reconcile:"+req.IdempotencyKey)
	if id, ok := p.byKey[req.IdempotencyKey]; ok {
		return social.ReconcileResult{Found: true, ExternalID: id, URL: url(id), Definitive: true}, nil
	}
	return social.ReconcileResult{Found: false, Definitive: true}, nil
}

// ValidateAccount implements social.Provider.
func (*Provider) ValidateAccount(_ context.Context, _ social.Credential, acct social.Account) (social.AccountInfo, error) {
	return social.AccountInfo{ExternalAccountID: acct.ExternalAccountID, DisplayName: "Mock " + acct.ExternalAccountID, AccountType: "mock"}, nil
}

// Delete implements social.Deleter.
func (p *Provider) Delete(_ context.Context, _ social.Credential, _ social.Account, externalID string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.posts[externalID]; !ok {
		return &social.Error{Kind: social.Permanent, Code: "not_found", Message: "mock: post not found", HTTPStatus: 404}
	}
	delete(p.posts, externalID)
	return nil
}

// DeleteComment implements social.CommentDeleter.
func (p *Provider) DeleteComment(_ context.Context, _ social.Credential, _ social.Account, postID, _ string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	post, ok := p.posts[postID]
	if !ok || post.FirstComment == "" {
		return &social.Error{Kind: social.Permanent, Code: "not_found", Message: "mock: comment not found", HTTPStatus: 404}
	}
	post.FirstComment = ""
	p.posts[postID] = post
	return nil
}

// Posts returns the published posts (for tests).
func (p *Provider) Posts() []Post {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]Post, 0, len(p.posts))
	for _, v := range p.posts {
		out = append(out, v)
	}
	return out
}

// PublishCalls returns how many times Publish ran for an idempotency key.
func (p *Provider) PublishCalls(key string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls[key]
}

func url(id string) string { return "https://mock.dreamsocial.invalid/p/" + id }
