package oauthserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/store"
)

const (
	maxCIMDBytes   = 64 << 10
	minCIMDTTL     = 5 * time.Minute
	maxCIMDTTL     = 24 * time.Hour
	defaultCIMDTTL = time.Hour
)

// errUnknownClient is returned for unknown, disabled or unresolvable clients.
var errUnknownClient = errors.New("oauthserver: unknown client")

// ValidRedirectURI enforces the OAuth 2.1 / MCP rule: https with a host, or http on a loopback host; no fragment and
// no user info.
func ValidRedirectURI(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Fragment != "" || u.User != nil || u.Host == "" || len(raw) > 2048 {
		return false
	}
	switch u.Scheme {
	case "https":
		return true
	case "http":
		h := u.Hostname()
		if h == "localhost" {
			return true
		}
		ip := net.ParseIP(h)
		return ip != nil && ip.IsLoopback()
	}
	return false
}

func validHTTPSURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && len(raw) <= 2048
}

func optString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// --- Dynamic Client Registration (RFC 7591) ------------------------------------------------------------------------

// clip cuts s to at most max characters.
func clip(s string, max int) string {
	if r := []rune(s); len(r) > max {
		return string(r[:max])
	}
	return s
}

type dcrRequest struct {
	RedirectURIs            []string `json:"redirect_uris"`
	ClientName              string   `json:"client_name"`
	ClientURI               string   `json:"client_uri"`
	LogoURI                 string   `json:"logo_uri"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	ApplicationType         string   `json:"application_type"`
	Scope                   string   `json:"scope"`
	SoftwareID              string   `json:"software_id"`
	SoftwareVersion         string   `json:"software_version"`
}

// DCRResponse is the RFC 7591 §3.2.1 client information response (public client: no secret).
type DCRResponse struct {
	ClientID                string   `json:"client_id"`
	ClientIDIssuedAt        int64    `json:"client_id_issued_at"`
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	ApplicationType         string   `json:"application_type,omitempty"`
	ClientURI               string   `json:"client_uri,omitempty"`
	LogoURI                 string   `json:"logo_uri,omitempty"`
}

// validateClientMetadata applies the rules shared by DCR and CIMD. It returns an RFC 7591 error code and message.
func validateClientMetadata(redirects []string, authMethod string, grants, responses []string) (string, string) {
	if len(redirects) == 0 || len(redirects) > 20 {
		return "invalid_redirect_uri", "redirect_uris must list 1 to 20 URIs"
	}
	for _, u := range redirects {
		if !ValidRedirectURI(u) {
			return "invalid_redirect_uri", "redirect URI must use https, or http on localhost/127.0.0.1/[::1], without a fragment: " + u
		}
	}
	if authMethod != "" && authMethod != "none" {
		return "invalid_client_metadata", "only public clients are supported (token_endpoint_auth_method none with PKCE S256)"
	}
	for _, g := range grants {
		if g != "authorization_code" && g != "refresh_token" {
			return "invalid_client_metadata", "unsupported grant_type " + strconv.Quote(g)
		}
	}
	for _, rt := range responses {
		if rt != "code" {
			return "invalid_client_metadata", "unsupported response_type " + strconv.Quote(rt)
		}
	}
	return "", ""
}

func (s *Service) handleRegister(w http.ResponseWriter, r *http.Request) {
	if s.limited(w, r, ruleRegister, clientIP(r)) {
		return
	}
	var req dcrRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	if err := dec.Decode(&req); err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_client_metadata", "body must be a JSON client metadata document")
		return
	}
	req.RedirectURIs = uniqueStrings(req.RedirectURIs)
	if code, msg := validateClientMetadata(req.RedirectURIs, req.TokenEndpointAuthMethod, req.GrantTypes, req.ResponseTypes); code != "" {
		writeOAuthError(w, http.StatusBadRequest, code, msg)
		return
	}
	if (req.ClientURI != "" && !validHTTPSURL(req.ClientURI)) || (req.LogoURI != "" && !validHTTPSURL(req.LogoURI)) {
		writeOAuthError(w, http.StatusBadRequest, "invalid_client_metadata", "client_uri and logo_uri must be https URLs")
		return
	}
	name := strings.TrimSpace(req.ClientName)
	if len([]rune(name)) > 200 {
		name = string([]rune(name)[:200])
	}
	// Free text from an unauthenticated caller is bounded before it is stored or echoed.
	req.ApplicationType, req.SoftwareID = clip(req.ApplicationType, 40), clip(req.SoftwareID, 200)
	req.SoftwareVersion, req.Scope = clip(req.SoftwareVersion, 100), clip(req.Scope, 1000)
	meta, _ := json.Marshal(map[string]any{"application_type": req.ApplicationType, "software_id": req.SoftwareID,
		"software_version": req.SoftwareVersion, "grant_types": uniqueStrings(req.GrantTypes), "scope": req.Scope})
	var ip *netip.Addr
	if a := httpx.ClientIP(r.Context()); a.IsValid() {
		ip = &a
	}
	ctx := r.Context()
	var c store.OauthClient
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		var err error
		c, err = q.CreateOAuthClient(ctx, store.CreateOAuthClientParams{ClientID: "dcr_" + security.RandomToken(24), ClientName: name,
			RedirectUris: req.RedirectURIs, CreatedVia: "dcr", ClientUri: optString(req.ClientURI), LogoUri: optString(req.LogoURI), Metadata: meta,
			RegistrationIp: ip})
		if err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{Action: "oauth.client_registered", TargetType: "oauth_client", TargetID: c.ClientID,
			Metadata: map[string]any{"client_name": name, "created_via": "dcr", "redirect_uris": req.RedirectURIs}})
	})
	if httpx.Unstorable(err) {
		writeOAuthError(w, http.StatusBadRequest, "invalid_client_metadata", "the metadata contains characters that are not allowed")
		return
	}
	if err != nil {
		slog.ErrorContext(ctx, "oauth client registration failed", "error", err)
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "registration failed")
		return
	}
	writeJSON(w, http.StatusCreated, DCRResponse{ClientID: c.ClientID, ClientIDIssuedAt: c.CreatedAt.Unix(), ClientName: c.ClientName,
		RedirectURIs: c.RedirectUris, GrantTypes: []string{"authorization_code", "refresh_token"}, ResponseTypes: []string{"code"},
		TokenEndpointAuthMethod: "none", ApplicationType: req.ApplicationType, ClientURI: req.ClientURI, LogoURI: req.LogoURI})
}

// --- Client ID Metadata Documents ----------------------------------------------------------------------------------

// IsCIMDClientID reports whether client_id is a CIMD URL: https with a host and a non-root path.
func IsCIMDClientID(id string) bool {
	u, err := url.Parse(id)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && u.Fragment == "" && u.Path != "" && u.Path != "/"
}

type cimdDocument struct {
	ClientID                string   `json:"client_id"`
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	ClientURI               string   `json:"client_uri"`
	LogoURI                 string   `json:"logo_uri"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
}

// cacheTTL derives the CIMD cache lifetime from Cache-Control (clamped to [5m, 24h], default 1h).
func cacheTTL(h http.Header) time.Duration {
	cc := strings.ToLower(h.Get("Cache-Control"))
	if strings.Contains(cc, "no-store") || strings.Contains(cc, "no-cache") {
		return minCIMDTTL
	}
	for _, part := range strings.Split(cc, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if ok && k == "max-age" {
			if n, err := strconv.Atoi(v); err == nil {
				return min(max(time.Duration(n)*time.Second, minCIMDTTL), maxCIMDTTL)
			}
		}
	}
	return defaultCIMDTTL
}

// fetchCIMD downloads and validates a metadata document through the SSRF-safe fetcher.
func (s *Service) fetchCIMD(ctx context.Context, clientID string) (cimdDocument, time.Duration, error) {
	var doc cimdDocument
	res, err := s.Fetcher.Get(ctx, clientID)
	if err != nil {
		return doc, 0, fmt.Errorf("fetch client metadata: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		return doc, 0, fmt.Errorf("client metadata answered HTTP %d", res.StatusCode)
	}
	if res.Truncated || len(res.Body) > maxCIMDBytes {
		return doc, 0, errors.New("client metadata document is too large")
	}
	if err := json.Unmarshal(res.Body, &doc); err != nil {
		return doc, 0, errors.New("client metadata is not valid JSON")
	}
	if doc.ClientID != clientID {
		return doc, 0, errors.New("client_id in the metadata document does not match its URL")
	}
	doc.RedirectURIs = uniqueStrings(doc.RedirectURIs)
	if code, msg := validateClientMetadata(doc.RedirectURIs, doc.TokenEndpointAuthMethod, doc.GrantTypes, doc.ResponseTypes); code != "" {
		return doc, 0, errors.New(msg)
	}
	if !validHTTPSURL(doc.ClientURI) {
		doc.ClientURI = ""
	}
	if !validHTTPSURL(doc.LogoURI) {
		doc.LogoURI = ""
	}
	if n := []rune(strings.TrimSpace(doc.ClientName)); len(n) > 200 {
		doc.ClientName = string(n[:200])
	}
	return doc, cacheTTL(res.Header), nil
}

// ResolveClient returns a registered client, fetching (and caching) a CIMD document when client_id is a URL.
func (s *Service) ResolveClient(ctx context.Context, q *store.Queries, clientID string) (store.OauthClient, error) {
	c, err := q.GetOAuthClient(ctx, clientID)
	switch {
	case err == nil && (c.CreatedVia != "cimd" || (c.MetadataExpiresAt != nil && c.MetadataExpiresAt.After(s.now()))):
		return c, nil
	case err != nil && !db.IsNotFound(err):
		return c, err
	case err != nil && (!IsCIMDClientID(clientID) || s.Fetcher == nil):
		return c, errUnknownClient
	}
	if s.Fetcher == nil {
		return c, errUnknownClient
	}
	doc, ttl, ferr := s.fetchCIMD(ctx, clientID)
	if ferr != nil {
		return c, fmt.Errorf("%w: %w", errUnknownClient, ferr)
	}
	meta, _ := json.Marshal(doc)
	exp := s.now().Add(ttl)
	c, err = q.UpsertCIMDClient(ctx, store.UpsertCIMDClientParams{ClientID: clientID, ClientName: doc.ClientName, RedirectUris: doc.RedirectURIs,
		ClientUri: optString(doc.ClientURI), LogoUri: optString(doc.LogoURI), Metadata: meta, MetadataExpiresAt: &exp})
	if db.IsNotFound(err) { // a non-CIMD client already owns this id
		return c, errUnknownClient
	}
	return c, err
}

// redirectRegistered reports whether uri exactly matches one of the client's registered redirect URIs.
func redirectRegistered(c store.OauthClient, uri string) bool {
	return slices.Contains(c.RedirectUris, uri)
}
