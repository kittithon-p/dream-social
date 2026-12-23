// Package apitest is a small integration-test harness for the content API packages (media, posts, approval,
// socialaccounts, notify). It serves the packages' routes behind the real workspace.Resolve middleware with a test
// authenticator, on a throw-away PostgreSQL database from testdb (loopback only).
package apitest

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/auth"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/testutil/testdb"
	"github.com/kittithon-p/dream-social/internal/workspace"
	"github.com/kittithon-p/dream-social/internal/workspace/slug"
)

// Env is one test server + database.
type Env struct {
	T    testing.TB
	Pool *pgxpool.Pool
	Keys *security.Keyring
	Srv  *httptest.Server
	URL  string

	mu         sync.Mutex
	handler    http.Handler
	principals map[string]*identity.Principal
}

// Mounts receives the router pieces the content packages mount on.
type Mounts struct {
	WS   chi.Router // /api/v1/workspaces/{workspaceID} after workspace.Resolve
	API  chi.Router // /api/v1 behind authentication (non-workspace routes such as OAuth callbacks)
	Root chi.Router // root router without authentication (signed media URLs: media.Service.FileRoutes)
}

// New starts the server; mount is called once the base URL is known.
func New(t testing.TB, mount func(e *Env, m Mounts)) *Env {
	t.Helper()
	pool := testdb.New(t)
	keys, err := security.NewKeyring(map[string][]byte{"v1": bytes.Repeat([]byte{9}, 32)}, "v1")
	if err != nil {
		t.Fatal(err)
	}
	e := &Env{T: t, Pool: pool, Keys: keys, principals: map[string]*identity.Principal{}}
	e.Srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		h := e.handler
		e.mu.Unlock()
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(e.Srv.Close)
	e.URL = e.Srv.URL
	wsSvc := &workspace.Service{Pool: pool, Keys: keys, AppURL: e.URL}
	r := chi.NewRouter()
	r.Route("/api/v1", func(api chi.Router) {
		authed := chi.NewRouter()
		authed.Use(e.authenticate)
		var wsr chi.Router
		authed.Route("/workspaces/{workspaceID}", func(r chi.Router) {
			r.Use(wsSvc.Resolve)
			wsr = r
		})
		mount(e, Mounts{WS: wsr, API: authed, Root: r})
		api.Mount("/", authed)
	})
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, httpx.NotFound("route not found"))
	})
	e.handler = r
	return e
}

func (e *Env) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Test ")
		e.mu.Lock()
		p := e.principals[tok]
		e.mu.Unlock()
		if p == nil {
			httpx.WriteError(w, r, httpx.Unauthorized("unauthenticated", "test principal missing"))
			return
		}
		next.ServeHTTP(w, r.WithContext(identity.WithPrincipal(r.Context(), p)))
	})
}

// Q returns queries on the pool.
func (e *Env) Q() *store.Queries { return store.New(e.Pool) }

// User creates a user.
func (e *Env) User(email, name string) uuid.UUID {
	e.T.Helper()
	u, err := e.Q().CreateUser(context.Background(), store.CreateUserParams{Email: email, DisplayName: name, Locale: "th", Timezone: "Asia/Bangkok"})
	if err != nil {
		e.T.Fatal(err)
	}
	return u.ID
}

// Workspace creates a workspace owned by owner.
func (e *Env) Workspace(owner uuid.UUID, name string) uuid.UUID {
	e.T.Helper()
	ws, err := auth.CreateWorkspaceWithOwner(context.Background(), e.Q(), name, slug.Make(name), "Asia/Bangkok", "th", owner)
	if err != nil {
		e.T.Fatal(err)
	}
	return ws.ID
}

// Member adds user to ws with a system role; brands nil = all brands.
func (e *Env) Member(ws, user uuid.UUID, roleKey string, brands []uuid.UUID) {
	e.T.Helper()
	ctx := context.Background()
	q := e.Q()
	role, err := q.GetSystemRoleByKey(ctx, roleKey)
	if err != nil {
		e.T.Fatal(err)
	}
	m, err := q.AddMember(ctx, store.AddMemberParams{WorkspaceID: ws, UserID: user, RoleID: role.ID, AllBrands: brands == nil})
	if err != nil {
		e.T.Fatal(err)
	}
	for _, b := range brands {
		if err := q.AddMemberBrand(ctx, store.AddMemberBrandParams{MemberID: m.ID, BrandID: b, WorkspaceID: ws}); err != nil {
			e.T.Fatal(err)
		}
	}
}

// Brand creates a brand; policy is the approval_policy JSON (nil = default manual, 1 level).
func (e *Env) Brand(ws uuid.UUID, name string, policy map[string]any) uuid.UUID {
	e.T.Helper()
	if policy == nil {
		policy = map[string]any{"mode": "manual", "levels": 1}
	}
	pol, _ := json.Marshal(policy)
	b, err := e.Q().CreateBrand(context.Background(), store.CreateBrandParams{WorkspaceID: ws, Name: name, Slug: slug.Make(name) + "-" + uuid.NewString()[:6], Color: "#354FCC",
		Timezone: "Asia/Bangkok", DefaultLanguage: "th", AiSettings: []byte("{}"), PublishingRules: []byte(`{"min_interval_minutes":120}`), ApprovalPolicy: pol})
	if err != nil {
		e.T.Fatal(err)
	}
	return b.ID
}

// Website adds a website to a brand (used by risk-based approval: links to own websites are low risk).
func (e *Env) Website(ws, brand uuid.UUID, url string) {
	e.T.Helper()
	if _, err := e.Q().CreateWebsite(context.Background(), store.CreateWebsiteParams{WorkspaceID: ws, BrandID: brand, Name: "site", Url: url, CmsType: "none"}); err != nil {
		e.T.Fatal(err)
	}
}

// Client sends requests as one principal.
type Client struct {
	e     *Env
	token string
	P     *identity.Principal
}

// As returns a client for a session user.
func (e *Env) As(user uuid.UUID) *Client {
	return e.client(&identity.Principal{Kind: identity.KindUser, UserID: user, Locale: "th", Timezone: "Asia/Bangkok"})
}

// AsOperator is As for the person who runs the installation.
func (e *Env) AsOperator(user uuid.UUID) *Client {
	return e.client(&identity.Principal{Kind: identity.KindUser, UserID: user, IsSuperAdmin: true, Locale: "th", Timezone: "Asia/Bangkok"})
}

// AsKey returns a client for an API key created by user (scopes are intersected with the creator's permissions by
// workspace.Resolve, exactly like production).
func (e *Env) AsKey(ws, creator uuid.UUID, scopes []string, aiAgent bool) *Client {
	e.T.Helper()
	ctx := context.Background()
	k, err := e.Q().CreateAPIKey(ctx, store.CreateAPIKeyParams{WorkspaceID: ws, Name: "test key", Prefix: uuid.NewString()[:12], SecretHash: []byte("x"),
		Scopes: scopes, IsAiAgent: aiAgent, CreatedBy: creator})
	if err != nil {
		e.T.Fatal(err)
	}
	return e.client(&identity.Principal{Kind: identity.KindAPIKey, UserID: creator, APIKeyID: k.ID, APIKeyName: k.Name, APIKeyWorkspaceID: ws,
		APIKeyScopes: scopes, IsAIAgent: aiAgent})
}

func (e *Env) client(p *identity.Principal) *Client {
	tok := uuid.NewString()
	e.mu.Lock()
	e.principals[tok] = p
	e.mu.Unlock()
	return &Client{e: e, token: tok, P: p}
}

// Resp is a buffered response.
type Resp struct {
	T      testing.TB
	Status int
	Header http.Header
	Body   []byte
}

// Do sends a JSON request (body nil = none). Paths starting with "/" are relative to the server.
func (c *Client) Do(method, path string, body any, headers ...string) Resp {
	c.e.T.Helper()
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, _ := http.NewRequestWithContext(context.Background(), method, c.e.URL+path, rdr)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Test "+c.token)
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	return send(c.e.T, req)
}

// Raw sends an arbitrary request without authentication (e.g. a presigned upload).
func (e *Env) Raw(method, url string, body []byte, headers map[string]string) Resp {
	e.T.Helper()
	req, _ := http.NewRequestWithContext(context.Background(), method, url, bytes.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	return send(e.T, req)
}

func send(t testing.TB, req *http.Request) Resp {
	t.Helper()
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", req.Method, req.URL, err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return Resp{T: t, Status: res.StatusCode, Header: res.Header, Body: b}
}

// Expect fails unless the status matches.
func (r Resp) Expect(status int) Resp {
	r.T.Helper()
	if r.Status != status {
		r.T.Fatalf("status = %d, want %d; body: %s", r.Status, status, r.Body)
	}
	return r
}

// Code returns error.code.
func (r Resp) Code() string {
	var b struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(r.Body, &b)
	return b.Error.Code
}

// ExpectErr checks status and error code.
func (r Resp) ExpectErr(status int, code string) Resp {
	r.T.Helper()
	r.Expect(status)
	if got := r.Code(); got != code {
		r.T.Fatalf("error code = %q, want %q; body: %s", got, code, r.Body)
	}
	return r
}

// Data decodes {"data": T}.
func Data[T any](r Resp) T {
	r.T.Helper()
	var b struct {
		Data T `json:"data"`
	}
	if err := json.Unmarshal(r.Body, &b); err != nil {
		r.T.Fatalf("decode %s: %v", r.Body, err)
	}
	return b.Data
}

// WS builds /api/v1/workspaces/<ws><rest>.
func WS(ws uuid.UUID, rest string) string { return "/api/v1/workspaces/" + ws.String() + rest }

// Eventually polls fn for up to d.
func Eventually(t testing.TB, d time.Duration, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("condition not met in time")
}

// Owner is a convenience fixture: a workspace with an owner and two brands.
type Owner struct {
	UserID, WS, BrandA, BrandB uuid.UUID
	C                          *Client
}

// NewOwner creates the fixture.
func (e *Env) NewOwner(email string, policy map[string]any) Owner {
	u := e.User(email, "Owner")
	ws := e.Workspace(u, "WS "+email)
	return Owner{UserID: u, WS: ws, BrandA: e.Brand(ws, "SunnyBooks", policy), BrandB: e.Brand(ws, "Green4Living", policy), C: e.As(u)}
}

// RoleEditor etc. re-export rbac role keys for brevity in tests.
const (
	RoleEditor   = rbac.RoleEditor
	RoleReviewer = rbac.RoleReviewer
	RoleManager  = rbac.RoleManager
	RoleViewer   = rbac.RoleViewer
	RoleAIAgent  = "ai_agent"
)
