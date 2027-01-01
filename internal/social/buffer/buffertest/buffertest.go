// Package buffertest is a stand-in for Buffer's API and upload service, shared by the tests of the adapter, the
// engine and the connection. Nothing here talks to Buffer.
package buffertest

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Channel is a channel of the fake account.
type Channel struct {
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

// Instagram returns a healthy business channel.
func Instagram(id, org, name string) *Channel {
	return &Channel{ID: id, OrganizationID: org, Name: name, DisplayName: name, Service: "instagram", Type: "business", ServiceID: "ig-" + name}
}

// Post is a stored post.
type Post struct {
	ID                 string
	ChannelID          string
	Status             string
	SchedulingType     string
	NotificationStatus string
	Error              string
	Link               string
	Input              map[string]any // what createPost was asked
	Assets             []string
	CreatedAt          time.Time
}

// Upload is a file the upload service received.
type Upload struct {
	ID       string
	Filename string
	Org      string
	Size     int64
	Bytes    []byte
	Parts    int
	Status   string
}

// Reply is a canned answer. Drop cuts the connection without one.
type Reply struct {
	Status int
	Body   string
	Header map[string]string
	Drop   bool
}

// GraphQLError is a top-level GraphQL error with the given code.
func GraphQLError(status int, code string) Reply {
	return Reply{Status: status, Body: `{"errors":[{"message":"refused: ` + code + `","extensions":{"code":"` + code + `"}}]}`}
}

// Server is the fake. Change its fields only before a request or while holding no request in flight (use Lock).
type Server struct {
	URL    string
	Client *http.Client

	mu            sync.Mutex
	Key           string // the only key that is accepted
	Organizations []string
	Channels      []*Channel
	AtLimit       bool
	Missing       []string // permissions the key lacks
	Posts         []*Post
	Uploads       []*Upload
	NewStatus     string // status of a created post, "sent" by default
	HideLists     int    // this many list requests do not show any post yet
	Processing    bool   // uploaded files stay "processing" for one read
	SameAssetID   bool   // every upload is answered with the same asset id (nobody has proved Buffer never does)
	// Override answers one operation (createPost, post, posts, channel, precheck, channels, account, assets, upload)
	// instead of the fake; n counts the calls of that operation from 1. A createPost override with Stored creates the
	// post first.
	Override func(op string, n int) (reply *Reply, stored bool)
	counts   map[string]int
	seen     []string // every request: method, path, operation
}

// New starts a fake with one organization and one Instagram channel "ch1".
func New(t testing.TB) *Server {
	s := &Server{Key: "bk-test-key-123456", Organizations: []string{"org1"}, Channels: []*Channel{Instagram("ch1", "org1", "bakery")},
		NewStatus: "sent", counts: map[string]int{}}
	srv := httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(srv.Close)
	s.URL, s.Client = srv.URL, &http.Client{Timeout: 5 * time.Second}
	return s
}

// Lock runs fn with the fake held still.
func (s *Server) Lock(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn()
}

// Count returns how often an operation was asked.
func (s *Server) Count(op string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.counts[op]
}

// Requests returns "METHOD path operation" of every request.
func (s *Server) Requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.seen)
}

func operation(query string) string {
	for _, op := range []struct{ mark, name string }{
		{"createPost(", "createPost"}, {"dailyPostingLimits(", "precheck"}, {"posts(", "posts"}, {"post(input", "post"},
		{"assets(", "assets"}, {"channels(", "channels"}, {"channel(input", "channel"}, {"account", "account"},
	} {
		if strings.Contains(query, op.mark) {
			return op.name
		}
	}
	return "?"
}

var scopes = map[string]string{"account": "account:read", "channels": "account:read", "channel": "account:read", "precheck": "account:read",
	"posts": "posts:read", "post": "posts:read", "createPost": "posts:write", "assets": "assets:read", "upload": "assets:write"}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var gql struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}
	op := "upload"
	if !strings.HasPrefix(r.URL.Path, "/uploads") {
		_ = json.Unmarshal(body, &gql)
		op = operation(gql.Query)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seen = append(s.seen, r.Method+" "+r.URL.Path+" "+op)
	s.counts[op]++
	if r.Header.Get("Authorization") != "Bearer "+s.Key {
		send(w, GraphQLError(http.StatusUnauthorized, "UNAUTHORIZED"))
		return
	}
	if s.Override != nil {
		if reply, stored := s.Override(op, s.counts[op]); reply != nil {
			if stored {
				s.create(gql.Variables)
			}
			send(w, *reply)
			return
		}
	}
	if slices.Contains(s.Missing, scopes[op]) {
		if op == "upload" {
			send(w, Reply{Status: http.StatusForbidden, Body: `{"error":"insufficient_scope","requiredScopes":["assets:write"]}`})
			return
		}
		send(w, GraphQLError(http.StatusOK, "INSUFFICIENT_SCOPE"))
		return
	}
	if op == "upload" {
		s.upload(w, r, body)
		return
	}
	s.graphql(w, op, gql.Variables)
}

func send(w http.ResponseWriter, r Reply) {
	if r.Drop {
		panic(http.ErrAbortHandler) // closes the connection without an answer
	}
	for k, v := range r.Header {
		w.Header().Set(k, v)
	}
	w.WriteHeader(r.Status)
	_, _ = io.WriteString(w, r.Body)
}

func data(w http.ResponseWriter, v map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": v})
}

// input reads variables.<name> (and deeper keys).
func input(vars map[string]any, path ...string) any {
	var v any = vars
	for _, k := range path {
		m, _ := v.(map[string]any)
		v = m[k]
	}
	return v
}

func (s *Server) channel(id any) *Channel {
	for _, c := range s.Channels {
		if c.ID == id {
			return c
		}
	}
	return nil
}

// create stores the post a createPost asks for; nil when the channel does not exist.
func (s *Server) create(vars map[string]any) *Post {
	in, _ := input(vars, "input").(map[string]any)
	c := s.channel(in["channelId"])
	if c == nil {
		return nil
	}
	p := &Post{ID: fmt.Sprintf("post%d", len(s.Posts)+1), ChannelID: c.ID, Status: s.NewStatus, SchedulingType: "automatic", Input: in, CreatedAt: time.Now()}
	p.Link = "https://www.instagram.com/p/" + p.ID + "/"
	assets, _ := in["assets"].([]any)
	for _, a := range assets {
		for _, file := range a.(map[string]any) {
			p.Assets = append(p.Assets, fmt.Sprint(file.(map[string]any)["id"]))
		}
	}
	s.Posts = append(s.Posts, p)
	return p
}

func view(p *Post) map[string]any {
	text, _ := p.Input["text"].(string)
	v := map[string]any{"id": p.ID, "status": p.Status, "channelId": p.ChannelID, "schedulingType": p.SchedulingType,
		"text": text, "createdAt": p.CreatedAt.UTC().Format(time.RFC3339Nano)}
	if p.NotificationStatus != "" {
		v["notificationStatus"] = p.NotificationStatus
	}
	if p.Status == "sent" {
		v["externalLink"], v["sentAt"] = p.Link, p.CreatedAt.UTC().Format(time.RFC3339)
	}
	if p.Status == "error" {
		v["error"] = map[string]any{"message": p.Error}
	}
	assets := []map[string]any{}
	for _, a := range p.Assets {
		assets = append(assets, map[string]any{"id": a})
	}
	v["assets"] = assets
	return v
}

func (s *Server) graphql(w http.ResponseWriter, op string, vars map[string]any) {
	switch op {
	case "account":
		orgs := []map[string]any{}
		for _, o := range s.Organizations {
			orgs = append(orgs, map[string]any{"id": o})
		}
		data(w, map[string]any{"account": map[string]any{"organizations": orgs}})
	case "channels":
		list := []*Channel{}
		for _, c := range s.Channels {
			if c.OrganizationID == input(vars, "input", "organizationId") {
				list = append(list, c)
			}
		}
		data(w, map[string]any{"channels": list})
	case "channel", "precheck":
		c := s.channel(input(vars, "channel", "id"))
		if c == nil {
			send(w, GraphQLError(http.StatusOK, "NOT_FOUND"))
			return
		}
		out := map[string]any{"channel": c}
		if op == "precheck" {
			out["dailyPostingLimits"] = []map[string]any{{"channelId": c.ID, "isAtLimit": s.AtLimit}}
		}
		data(w, out)
	case "createPost":
		p := s.create(vars)
		if p == nil {
			data(w, map[string]any{"createPost": map[string]any{"__typename": "NotFoundError", "message": "channel not found"}})
			return
		}
		data(w, map[string]any{"createPost": map[string]any{"__typename": "PostActionSuccess", "post": map[string]any{"id": p.ID, "status": p.Status}}})
	case "post":
		for _, p := range s.Posts {
			if p.ID == input(vars, "input", "id") {
				data(w, map[string]any{"post": view(p)})
				return
			}
		}
		send(w, GraphQLError(http.StatusOK, "NOT_FOUND"))
	case "posts":
		// Two posts a page, so that reading every page matters.
		edges := []map[string]any{}
		from, _ := strconv.Atoi(fmt.Sprint(input(vars, "after")))
		next := false
		if s.HideLists > 0 {
			s.HideLists--
		} else {
			for i := from; i < len(s.Posts); i++ {
				if len(edges) == 2 {
					next = true
					break
				}
				edges = append(edges, map[string]any{"node": view(s.Posts[i])})
			}
		}
		data(w, map[string]any{"posts": map[string]any{"edges": edges, "pageInfo": map[string]any{"hasNextPage": next, "endCursor": strconv.Itoa(from + len(edges))}}})
	case "assets":
		ids, _ := input(vars, "input", "ids").([]any)
		edges := []map[string]any{}
		for _, id := range ids {
			for _, u := range s.Uploads {
				if u.ID == id {
					edges = append(edges, map[string]any{"node": map[string]any{"id": u.ID, "status": u.Status}})
					if u.Status == "processing" {
						u.Status = "ready"
					}
				}
			}
		}
		data(w, map[string]any{"assets": map[string]any{"edges": edges}})
	default:
		send(w, Reply{Status: http.StatusBadRequest, Body: `{"errors":[{"message":"unknown query"}]}`})
	}
}

// upload speaks the part of the tus protocol the adapter uses.
func (s *Server) upload(w http.ResponseWriter, r *http.Request, body []byte) {
	if r.Header.Get("Tus-Resumable") != "1.0.0" {
		send(w, Reply{Status: http.StatusPreconditionFailed})
		return
	}
	var u *Upload
	switch r.Method {
	case http.MethodPost:
		meta := map[string]string{}
		for _, pair := range strings.Split(r.Header.Get("Upload-Metadata"), ",") {
			if k, v, ok := strings.Cut(strings.TrimSpace(pair), " "); ok {
				meta[k] = decode(v)
			}
		}
		if meta["filename"] == "" || meta["organizationId"] == "" {
			send(w, Reply{Status: http.StatusBadRequest, Body: "filename and organizationId are required"})
			return
		}
		size, _ := strconv.ParseInt(r.Header.Get("Upload-Length"), 10, 64)
		u = &Upload{ID: fmt.Sprintf("asset%d", len(s.Uploads)+1), Filename: meta["filename"], Org: meta["organizationId"], Size: size, Status: "ready"}
		if s.SameAssetID {
			u.ID = "asset1"
		}
		if s.Processing {
			u.Status = "processing"
		}
		s.Uploads = append(s.Uploads, u)
		w.Header().Set("Location", "/uploads/"+u.ID)
	case http.MethodPatch:
		for _, x := range s.Uploads {
			if "/uploads/"+x.ID == r.URL.Path {
				u = x
			}
		}
		if u == nil || r.Header.Get("Upload-Offset") != strconv.Itoa(len(u.Bytes)) {
			send(w, Reply{Status: http.StatusConflict})
			return
		}
	}
	if len(body) > 0 {
		u.Bytes = append(u.Bytes, body...)
		u.Parts++
	}
	switch {
	case int64(len(u.Bytes)) < u.Size && r.Method == http.MethodPost:
		w.WriteHeader(http.StatusCreated)
	case int64(len(u.Bytes)) < u.Size:
		w.WriteHeader(http.StatusNoContent)
	default:
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": u.ID, "status": u.Status})
	}
}

func decode(v string) string {
	b, _ := base64.StdEncoding.DecodeString(v)
	return string(b)
}
