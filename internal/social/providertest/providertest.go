// Package providertest holds the httptest stub-server helpers shared by the provider adapter tests. Nothing here
// talks to a real platform.
package providertest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
)

// Request is a recorded request.
type Request struct {
	Method string
	Path   string
	Query  url.Values
	Header http.Header
	Body   []byte
	Form   url.Values        // url-encoded or multipart fields
	Files  map[string][]byte // multipart files by field name
}

// JSON decodes the body.
func (r Request) JSON(t testing.TB) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(r.Body, &m); err != nil {
		t.Fatalf("%s %s: body is not JSON: %v (%s)", r.Method, r.Path, err, r.Body)
	}
	return m
}

// Handler answers one request; n is the 1-based number of calls to this route so far.
type Handler func(w http.ResponseWriter, r Request, n int)

// Server is a stub API server recording every request.
type Server struct {
	URL    string
	Client *http.Client
	t      testing.TB
	srv    *httptest.Server
	mu     sync.Mutex
	routes map[string]Handler
	counts map[string]int
	reqs   []Request
}

// New starts a stub server closed at test cleanup.
func New(t testing.TB) *Server {
	s := &Server{t: t, routes: map[string]Handler{}, counts: map[string]int{}}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	s.URL = s.srv.URL
	s.Client = &http.Client{Timeout: 5 * time.Second}
	t.Cleanup(s.srv.Close)
	return s
}

// On registers the handler for method + exact (decoded) path.
func (s *Server) On(method, path string, h Handler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.routes[method+" "+path] = h
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	rec := Request{Method: r.Method, Path: r.URL.Path, Query: r.URL.Query(), Header: r.Header.Clone(), Body: body}
	ct, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	switch ct {
	case "application/x-www-form-urlencoded":
		rec.Form, _ = url.ParseQuery(string(body))
	case "multipart/form-data":
		rec.Form, rec.Files = url.Values{}, map[string][]byte{}
		mr := multipart.NewReader(bytes.NewReader(body), params["boundary"])
		for {
			p, err := mr.NextPart()
			if err != nil {
				break
			}
			b, _ := io.ReadAll(p)
			if p.FileName() != "" {
				rec.Files[p.FormName()] = b
			} else {
				rec.Form.Add(p.FormName(), string(b))
			}
		}
	}
	key := r.Method + " " + r.URL.Path
	s.mu.Lock()
	s.reqs = append(s.reqs, rec)
	s.counts[key]++
	n := s.counts[key]
	h, ok := s.routes[key]
	s.mu.Unlock()
	if !ok {
		s.t.Errorf("unexpected request %s %s?%s", r.Method, r.URL.Path, r.URL.RawQuery)
		JSON(w, http.StatusNotFound, map[string]any{"error": "no stub for " + key})
		return
	}
	h(w, rec, n)
}

// Requests returns the recorded requests for method + path.
func (s *Server) Requests(method, path string) []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Request
	for _, r := range s.reqs {
		if r.Method == method && r.Path == path {
			out = append(out, r)
		}
	}
	return out
}

// Count returns how many times method + path was called.
func (s *Server) Count(method, path string) int { return len(s.Requests(method, path)) }

// Last returns the last request for method + path (fails the test when there is none).
func (s *Server) Last(method, path string) Request {
	s.t.Helper()
	rs := s.Requests(method, path)
	if len(rs) == 0 {
		s.t.Fatalf("no request %s %s", method, path)
	}
	return rs[len(rs)-1]
}

// All returns every recorded request.
func (s *Server) All() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.reqs...)
}

// AssertNoTokenInURLs fails when a secret appears in any recorded request line except where allowed (query/form
// parameters some platforms require, e.g. Graph access_token). It is used to check nothing leaks into paths.
func (s *Server) AssertNoSecretInPaths(t testing.TB, secrets ...string) {
	t.Helper()
	for _, r := range s.All() {
		for _, sec := range secrets {
			if strings.Contains(r.Path, sec) {
				t.Errorf("secret found in request path %s", r.Path)
			}
		}
	}
}

// JSON writes v as JSON with status.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// Reply answers every call with status + v.
func Reply(status int, v any) Handler {
	return func(w http.ResponseWriter, _ Request, _ int) { JSON(w, status, v) }
}

// Seq answers call n with hs[n-1] (the last handler repeats).
func Seq(hs ...Handler) Handler {
	return func(w http.ResponseWriter, r Request, n int) {
		i := min(n, len(hs)) - 1
		hs[i](w, r, n)
	}
}

// Checkpoints records PublishRequest.Checkpoint calls.
type Checkpoints struct {
	mu     sync.Mutex
	States []map[string]any
}

// Func is the Checkpoint callback.
func (c *Checkpoints) Func() func(context.Context, map[string]any) error {
	return func(_ context.Context, st map[string]any) error {
		c.mu.Lock()
		defer c.mu.Unlock()
		// Round-trip through JSON like the engine does (provider_state is jsonb).
		raw, _ := json.Marshal(st)
		var cp map[string]any
		_ = json.Unmarshal(raw, &cp)
		c.States = append(c.States, cp)
		return nil
	}
}

// Last returns the last checkpointed state (empty map when none).
func (c *Checkpoints) Last() map[string]any {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.States) == 0 {
		return map[string]any{}
	}
	return c.States[len(c.States)-1]
}

// Image is an image media item available both by URL and by bytes.
func Image(u string) social.Media {
	data := []byte("\xff\xd8\xff\xe0 fake jpeg bytes")
	return social.Media{AssetID: "img1", Kind: "image", MimeType: "image/jpeg", URL: u, SizeBytes: int64(len(data)), Width: 1080, Height: 1080,
		AltText: "alt text", Open: opener(data)}
}

// Video is a video media item available both by URL and by bytes.
func Video(u string, data []byte) social.Media {
	if data == nil {
		data = []byte("fake mp4 bytes for tests")
	}
	return social.Media{AssetID: "vid1", Kind: "video", MimeType: "video/mp4", URL: u, SizeBytes: int64(len(data)), Width: 1080, Height: 1920,
		DurationMs: 15000, Open: opener(data)}
}

func opener(data []byte) func(context.Context) (io.ReadCloser, error) {
	return func(context.Context) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil }
}

// Kind asserts err is a *social.Error of kind.
func Kind(t testing.TB, err error, kind social.ErrorKind) {
	t.Helper()
	_ = KindError(t, err, kind)
}

// KindError asserts err is a *social.Error of kind and returns it.
func KindError(t testing.TB, err error, kind social.ErrorKind) *social.Error {
	t.Helper()
	if err == nil {
		t.Fatalf("expected %s error, got nil", kind)
	}
	var e *social.Error
	if !errors.As(err, &e) {
		t.Fatalf("expected *social.Error, got %T: %v", err, err)
	}
	if e.Kind != kind {
		t.Fatalf("expected kind %s, got %s (%v)", kind, e.Kind, e)
	}
	return e
}

// NotSupported asserts err is the Permanent not_supported error with a Thai reason.
func NotSupported(t testing.TB, err error) {
	t.Helper()
	e := KindError(t, err, social.Permanent)
	if e.Code != "not_supported" || e.Message == "" {
		t.Fatalf("expected not_supported with a reason, got %v", e)
	}
}

// NoSecret fails when a secret appears in the error text (message or wrapped errors).
func NoSecret(t testing.TB, err error, secrets ...string) {
	t.Helper()
	if err == nil {
		return
	}
	text := err.Error()
	for u := errors.Unwrap(err); u != nil; u = errors.Unwrap(u) {
		text += " | " + u.Error()
	}
	for _, s := range secrets {
		if s != "" && strings.Contains(text, s) {
			t.Fatalf("secret leaked in error: %s", text)
		}
	}
}

// Equal fails when got != want.
func Equal[T comparable](t testing.TB, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("%s: got %v, want %v", what, got, want)
	}
}

// ErrorMapping runs call once per canned failure installed on method+path: 401 (body echoing secrets[0]) →
// AuthExpired, 429 + Retry-After: 7 → RateLimited(7s), 500 → Retryable, and a server that never answers in time →
// Unknown. setup registers any routes the call needs before the failing one.
func ErrorMapping(t *testing.T, method, path string, setup func(s *Server), call func(s *Server) error, secrets ...string) {
	t.Helper()
	echo := ""
	if len(secrets) > 0 {
		echo = secrets[0]
	}
	cases := []struct {
		name    string
		h       Handler
		kind    social.ErrorKind
		retry   time.Duration
		timeout bool
	}{
		{"unauthorized", Reply(http.StatusUnauthorized, map[string]any{"message": "invalid token " + echo, "error": map[string]any{"message": "invalid token " + echo}}), social.AuthExpired, 0, false},
		{"rate_limited", func(w http.ResponseWriter, _ Request, _ int) {
			w.Header().Set("Retry-After", "7")
			JSON(w, http.StatusTooManyRequests, map[string]any{"message": "slow down"})
		}, social.RateLimited, 7 * time.Second, false},
		{"server_error", Reply(http.StatusInternalServerError, map[string]any{"message": "boom"}), social.Retryable, 0, false},
		{"timeout", func(w http.ResponseWriter, _ Request, _ int) {
			time.Sleep(400 * time.Millisecond)
			JSON(w, http.StatusOK, map[string]any{})
		}, social.Unknown, 0, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := New(t)
			if setup != nil {
				setup(s)
			}
			s.On(method, path, c.h)
			if c.timeout {
				s.Client.Timeout = 100 * time.Millisecond
			}
			err := call(s)
			e := KindError(t, err, c.kind)
			if c.retry > 0 && e.RetryAfter != c.retry {
				t.Fatalf("RetryAfter = %s, want %s", e.RetryAfter, c.retry)
			}
			NoSecret(t, err, secrets...)
		})
	}
}
