package integrations

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/idempotency"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace"
)

// Routes mounts the workspace-scoped routes.
func (s *Service) Routes(r chi.Router) {
	manage := workspace.Require(rbac.PermIntegrationsManage)
	r.With(manage).Get("/integrations", httpx.Handle(s.handleList))
	r.With(manage).Post("/integrations", httpx.Handle(s.handleCreate))
	r.With(manage).Get("/integrations/{integrationID}", httpx.Handle(s.handleGet))
	r.With(manage).Patch("/integrations/{integrationID}", httpx.Handle(s.handleUpdate))
	r.With(manage).Delete("/integrations/{integrationID}", httpx.Handle(s.handleDelete))
	r.With(manage).Post("/integrations/{integrationID}/rotate-secret", httpx.Handle(s.handleRotate))
	r.With(manage).Post("/integrations/{integrationID}/revoke-previous-secret", httpx.Handle(s.handleRevokeSecret))
	r.With(manage).Post("/integrations/{integrationID}/test", httpx.Handle(s.handleTest))
	r.With(manage).Post("/integrations/{integrationID}/sync", httpx.Handle(s.handleSync))
	r.With(workspace.Require(rbac.PermPostsRead)).Get("/articles", httpx.Handle(s.handleListArticles))
	r.With(workspace.Require(rbac.PermPostsDraft)).Post("/articles/import", httpx.Handle(s.handleImport))
	r.With(workspace.Require(rbac.PermPostsRead)).Get("/articles/{articleID}", httpx.Handle(s.handleGetArticle))
}

// DTO is an integration without any secret.
type DTO struct {
	ID             uuid.UUID       `json:"id"`
	BrandID        uuid.UUID       `json:"brand_id"`
	WebsiteID      *uuid.UUID      `json:"website_id"`
	Type           string          `json:"type"`
	Name           string          `json:"name"`
	BaseURL        *string         `json:"base_url"`
	Config         json.RawMessage `json:"config"`
	Status         string          `json:"status"`
	HasCredentials bool            `json:"has_credentials"`
	WebhookPath    string          `json:"webhook_path,omitempty"`
	WebhookSecret  string          `json:"webhook_secret,omitempty"` // only in create and rotate responses
	LastSyncedAt   *time.Time      `json:"last_synced_at"`
	LastError      *string         `json:"last_error"`
	CreatedAt      time.Time       `json:"created_at"`
}

func toDTO(i store.Integration) DTO {
	d := DTO{ID: i.ID, BrandID: i.BrandID, WebsiteID: i.WebsiteID, Type: i.Type, Name: i.Name, BaseURL: i.BaseUrl, Config: i.Config, Status: i.Status,
		HasCredentials: i.CredentialsEnc != nil, LastSyncedAt: i.LastSyncedAt, LastError: i.LastError, CreatedAt: i.CreatedAt}
	if i.WebhookSecretEnc != nil {
		d.WebhookPath = "/webhooks/inbound/" + i.ID.String()
	}
	return d
}

// ArticleDTO is one imported article.
type ArticleDTO struct {
	ID            uuid.UUID  `json:"id"`
	BrandID       uuid.UUID  `json:"brand_id"`
	IntegrationID *uuid.UUID `json:"integration_id"`
	URL           string     `json:"url"`
	Title         string     `json:"title"`
	Excerpt       string     `json:"excerpt"`
	BodyText      string     `json:"body_text,omitempty"`
	ImageURL      *string    `json:"feature_image_url"`
	Tags          []string   `json:"tags"`
	Status        string     `json:"status"`
	PublishedAt   *time.Time `json:"published_at"`
	ExpiresAt     *time.Time `json:"expires_at"`
	Revision      int32      `json:"revision"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func toArticleDTO(a store.Article, body bool) ArticleDTO {
	d := ArticleDTO{ID: a.ID, BrandID: a.BrandID, IntegrationID: a.IntegrationID, URL: a.Url, Title: a.Title, Excerpt: a.Excerpt, ImageURL: a.FeatureImageUrl,
		Tags: a.Tags, Status: a.Status, PublishedAt: a.PublishedAt, ExpiresAt: a.ExpiresAt, Revision: a.Revision, UpdatedAt: a.UpdatedAt}
	if body {
		d.BodyText = a.BodyText
	}
	return d
}

type createRequest struct {
	BrandID     uuid.UUID    `json:"brand_id"`
	WebsiteID   *uuid.UUID   `json:"website_id"`
	Type        string       `json:"type"`
	Name        string       `json:"name"`
	BaseURL     string       `json:"base_url"`
	Config      intgConfig   `json:"config"`
	Credentials *Credentials `json:"credentials"`
}

type updateRequest struct {
	Name        *string      `json:"name"`
	BaseURL     *string      `json:"base_url"`
	Config      *intgConfig  `json:"config"`
	Status      *string      `json:"status"`
	Credentials *Credentials `json:"credentials"`
}

var supportedTypes = []string{TypeGhost, TypeWordPress, TypeCustomCMS, TypeRSS, TypeGeneric}

func validate(typ, name string, baseURL string, cred *Credentials, hasCred bool) error {
	v := httpx.Validation{}
	v.Check(slices.Contains(supportedTypes, typ), "type", "must be one of "+strings.Join(supportedTypes, ", "))
	n := len([]rune(strings.TrimSpace(name)))
	v.Check(n >= 1 && n <= 120, "name", "required, at most 120 characters")
	needsURL := typ == TypeGhost || typ == TypeWordPress || typ == TypeRSS
	v.Check(!needsURL || baseURL != "", "base_url", "required for this type")
	if baseURL != "" {
		_, err := safehttp.ValidateURL(baseURL)
		v.Check(err == nil, "base_url", "must be an http(s) URL without credentials")
	}
	if typ == TypeGhost {
		v.Check(hasCred || (cred != nil && cred.AdminAPIKey != ""), "credentials", "a Ghost Admin API key is required")
		if cred != nil {
			_, err := ghostToken(cred.AdminAPIKey, time.Unix(0, 0))
			v.Check(err == nil, "credentials", "the Ghost Admin API key must look like <id>:<secret>")
		}
	}
	if typ == TypeWordPress && cred != nil {
		v.Check(cred.Username != "" && cred.AppPassword != "", "credentials", "username and app_password are both required")
	}
	return v.Err()
}

func (s *Service) encryptCredentials(id uuid.UUID, c *Credentials) (*string, error) {
	if c == nil {
		return nil, nil
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	enc, err := s.Keys.Encrypt(raw, credentialsAAD(id))
	return &enc, err
}

func (s *Service) newSecret(id uuid.UUID) (string, *string, error) {
	secret := security.RandomToken(32)
	enc, err := s.Keys.Encrypt([]byte(secret), webhookSecretAAD(id))
	return secret, &enc, err
}

func (s *Service) load(r *http.Request, q *store.Queries, lock bool) (store.Integration, error) {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	var i store.Integration
	id, err := uuid.Parse(chi.URLParam(r, "integrationID"))
	if err != nil {
		return i, httpx.NotFound("integration not found")
	}
	if lock {
		i, err = q.IntgGetForUpdate(ctx, store.IntgGetForUpdateParams{WorkspaceID: a.WorkspaceID, ID: id})
	} else {
		i, err = q.IntgGet(ctx, store.IntgGetParams{WorkspaceID: a.WorkspaceID, ID: id})
	}
	if db.IsNotFound(err) || (err == nil && !a.CanAccessBrand(i.BrandID)) {
		return i, httpx.NotFound("integration not found")
	}
	return i, err
}

func requireBrand(ctx context.Context, q *store.Queries, brandID uuid.UUID) error {
	a := identity.AccessFrom(ctx)
	if !a.CanAccessBrand(brandID) {
		return httpx.NotFound("brand not found")
	}
	_, err := q.GetBrand(ctx, store.GetBrandParams{WorkspaceID: a.WorkspaceID, ID: brandID})
	if db.IsNotFound(err) {
		return httpx.NotFound("brand not found")
	}
	return err
}

func recordIntg(ctx context.Context, q *store.Queries, r *http.Request, i store.Integration, action string) error {
	return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &i.WorkspaceID, BrandID: &i.BrandID, Action: action, TargetType: "integration",
		TargetID: i.ID.String(), Metadata: map[string]any{"type": i.Type, "name": i.Name}})
}

func (s *Service) handleList(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	rows, err := s.q().IntgList(ctx, store.IntgListParams{WorkspaceID: a.WorkspaceID, BrandIds: a.BrandFilter()})
	if err != nil {
		return err
	}
	out := []DTO{}
	for _, i := range rows {
		out = append(out, toDTO(i))
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) error {
	i, err := s.load(r, s.q(), false)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, toDTO(i))
	return nil
}

func (s *Service) handleCreate(w http.ResponseWriter, r *http.Request) error {
	var req createRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	req.BaseURL = strings.TrimSpace(req.BaseURL)
	if err := validate(req.Type, req.Name, req.BaseURL, req.Credentials, false); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	p := identity.PrincipalFrom(ctx)
	id := uuid.Must(uuid.NewV7())
	cred, err := s.encryptCredentials(id, req.Credentials)
	if err != nil {
		return err
	}
	arg := store.IntgCreateParams{ID: id, WorkspaceID: a.WorkspaceID, BrandID: req.BrandID, WebsiteID: req.WebsiteID, Type: req.Type,
		Name: strings.TrimSpace(req.Name), BaseUrl: strOrNil(req.BaseURL), CredentialsEnc: cred, Status: "active"}
	arg.Config, _ = json.Marshal(req.Config)
	if p != nil {
		arg.CreatedBy = &p.UserID
	}
	secret := ""
	if req.Type == TypeRSS {
		now := s.now()
		arg.NextPollAt = &now
	} else if secret, arg.WebhookSecretEnc, err = s.newSecret(id); err != nil {
		return err
	}
	var i store.Integration
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		if err := requireBrand(ctx, q, req.BrandID); err != nil {
			return err
		}
		if req.WebsiteID != nil {
			site, err := q.GetWebsite(ctx, store.GetWebsiteParams{WorkspaceID: a.WorkspaceID, ID: *req.WebsiteID})
			if db.IsNotFound(err) || (err == nil && site.BrandID != req.BrandID) {
				return httpx.Validation{"website_id": "not a website of this brand"}.Err()
			}
			if err != nil {
				return err
			}
		}
		if i, err = q.IntgCreate(ctx, arg); err != nil {
			return err
		}
		return recordIntg(ctx, q, r, i, "integration.create")
	})
	if err != nil {
		return err
	}
	out := toDTO(i)
	if secret != "" {
		idempotency.MarkSensitive(w)
		out.WebhookSecret = secret
	}
	httpx.Data(w, http.StatusCreated, out)
	return nil
}

func updateParams(i store.Integration) store.IntgUpdateParams {
	return store.IntgUpdateParams{Name: i.Name, BaseUrl: i.BaseUrl, Config: i.Config, Status: i.Status, WebsiteID: i.WebsiteID, CredentialsEnc: i.CredentialsEnc,
		WebhookSecretEnc: i.WebhookSecretEnc, WebhookSecretPrevEnc: i.WebhookSecretPrevEnc,
		WebhookSecretPrevExpiresAt: i.WebhookSecretPrevExpiresAt, NextPollAt: i.NextPollAt, WorkspaceID: i.WorkspaceID, ID: i.ID}
}

func sameHost(a, b string) bool {
	ua, errA := url.Parse(a)
	ub, errB := url.Parse(b)
	return errA == nil && errB == nil && ua.Scheme == ub.Scheme && strings.EqualFold(ua.Host, ub.Host)
}

func (s *Service) handleUpdate(w http.ResponseWriter, r *http.Request) error {
	var req updateRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	var out store.Integration
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		i, err := s.load(r, q, true)
		if err != nil {
			return err
		}
		oldURL := ""
		if i.BaseUrl != nil {
			oldURL = *i.BaseUrl
		}
		newURL := oldURL
		if req.BaseURL != nil {
			newURL = strings.TrimSpace(*req.BaseURL)
		}
		// Stored credentials are never sent to another server: moving the integration needs them again.
		if i.CredentialsEnc != nil && req.Credentials == nil && !sameHost(oldURL, newURL) {
			return httpx.Validation{"credentials": "enter the credentials again when the server changes"}.Err()
		}
		if req.Name != nil {
			i.Name = strings.TrimSpace(*req.Name)
		}
		if err := validate(i.Type, i.Name, newURL, req.Credentials, i.CredentialsEnc != nil); err != nil {
			return err
		}
		if newURL != oldURL {
			i.BaseUrl = strOrNil(newURL)
		}
		if req.Config != nil {
			i.Config, _ = json.Marshal(req.Config)
		}
		if req.Status != nil {
			if *req.Status != "active" && *req.Status != "paused" {
				return httpx.Validation{"status": "must be active or paused"}.Err()
			}
			i.Status = *req.Status
		}
		if req.Credentials != nil {
			if i.CredentialsEnc, err = s.encryptCredentials(i.ID, req.Credentials); err != nil {
				return err
			}
		}
		if i.Type == TypeRSS {
			now := s.now()
			i.NextPollAt = &now
		}
		if out, err = q.IntgUpdate(ctx, updateParams(i)); err != nil {
			return err
		}
		return recordIntg(ctx, q, r, out, "integration.update")
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, toDTO(out))
	return nil
}

func (s *Service) handleRotate(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	var out DTO
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		i, err := s.load(r, q, true)
		if err != nil {
			return err
		}
		if i.WebhookSecretEnc == nil {
			return httpx.Conflict("no_webhook", "this integration has no webhook secret")
		}
		secret, enc, err := s.newSecret(i.ID)
		if err != nil {
			return err
		}
		// The previous secret stays valid for a day so the sender can be reconfigured without a gap, unless it leaked
		// and must stop working now.
		i.WebhookSecretPrevEnc, i.WebhookSecretEnc = i.WebhookSecretEnc, enc
		expires := s.now().Add(previousSecretTTL)
		i.WebhookSecretPrevExpiresAt = &expires
		if r.URL.Query().Get("revoke_previous") == "true" {
			i.WebhookSecretPrevEnc, i.WebhookSecretPrevExpiresAt = nil, nil
		}
		if i, err = q.IntgUpdate(ctx, updateParams(i)); err != nil {
			return err
		}
		out = toDTO(i)
		out.WebhookSecret = secret
		return recordIntg(ctx, q, r, i, "integration.rotate_secret")
	})
	if err != nil {
		return err
	}
	idempotency.MarkSensitive(w)
	httpx.Data(w, http.StatusOK, out)
	return nil
}

// handleRevokeSecret stops the previous webhook secret immediately.
func (s *Service) handleRevokeSecret(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	var out DTO
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		i, err := s.load(r, q, true)
		if err != nil {
			return err
		}
		i.WebhookSecretPrevEnc, i.WebhookSecretPrevExpiresAt = nil, nil
		if i, err = q.IntgUpdate(ctx, updateParams(i)); err != nil {
			return err
		}
		out = toDTO(i)
		return recordIntg(ctx, q, r, i, "integration.revoke_secret")
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func (s *Service) handleDelete(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		i, err := s.load(r, q, true)
		if err != nil {
			return err
		}
		if _, err := q.IntgSoftDelete(ctx, store.IntgSoftDeleteParams{WorkspaceID: i.WorkspaceID, ID: i.ID}); err != nil {
			return err
		}
		return recordIntg(ctx, q, r, i, "integration.delete")
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// TestResult is the answer of the connection test.
type TestResult struct {
	Connected bool   `json:"connected"`
	Name      string `json:"name,omitempty"`
	Error     string `json:"error,omitempty"`
}

func (s *Service) handleTest(w http.ResponseWriter, r *http.Request) error {
	i, err := s.load(r, s.q(), false)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, s.test(r.Context(), i))
	return nil
}

func (s *Service) test(ctx context.Context, i store.Integration) TestResult {
	fail := func(msg string) TestResult { return TestResult{Error: msg} }
	switch i.Type {
	case TypeGhost, TypeWordPress:
		path := "/ghost/api/admin/site/"
		if i.Type == TypeWordPress {
			path = "/wp-json/"
			if i.CredentialsEnc != nil {
				path = "/wp-json/wp/v2/users/me"
			}
		}
		status, body, err := s.cmsGet(ctx, i, path, nil)
		if err != nil {
			return fail("cannot reach the server")
		}
		var res struct {
			Name string `json:"name"`
			Site struct {
				Title string `json:"title"`
			} `json:"site"`
		}
		if status != http.StatusOK || json.Unmarshal(body, &res) != nil {
			return fail("the server answered HTTP " + strconv.Itoa(status) + "; check the URL and credentials")
		}
		if i.Type == TypeGhost {
			// The site endpoint is public: read one post to prove the key works.
			status, _, err = s.cmsGet(ctx, i, "/ghost/api/admin/posts/", url.Values{"limit": {"1"}})
			if err != nil || status != http.StatusOK {
				return fail("the Admin API key was not accepted")
			}
		}
		if res.Site.Title != "" {
			res.Name = res.Site.Title
		}
		return TestResult{Connected: true, Name: res.Name}
	case TypeRSS:
		probe := i
		probe.Etag, probe.LastModified = nil, nil
		if _, _, _, err := s.fetchFeed(ctx, probe); err != nil {
			return fail("cannot read the feed")
		}
		return TestResult{Connected: true}
	}
	return fail("this type only receives webhooks; send a test delivery from the source")
}

func (s *Service) handleSync(w http.ResponseWriter, r *http.Request) error {
	i, err := s.load(r, s.q(), false)
	if err != nil {
		return err
	}
	if i.Type != TypeRSS || i.Status == "paused" {
		return httpx.Conflict("sync_not_supported", "only active RSS integrations can be synced")
	}
	res, err := s.poll(r.Context(), i)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, res)
	return nil
}

func (s *Service) handleListArticles(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	arg := store.IntgListArticlesParams{WorkspaceID: a.WorkspaceID, BrandIds: a.BrandFilter(), RowLimit: 50}
	q := r.URL.Query()
	v := httpx.Validation{}
	parse := func(name string) *uuid.UUID {
		if q.Get(name) == "" {
			return nil
		}
		id, err := uuid.Parse(q.Get(name))
		v.Check(err == nil, name, "must be a uuid")
		return &id
	}
	arg.BrandID, arg.CursorID = parse("brand_id"), parse("cursor")
	arg.Status = strOrNil(q.Get("status"))
	if err := v.Err(); err != nil {
		return err
	}
	rows, err := s.q().IntgListArticles(ctx, arg)
	if err != nil {
		return err
	}
	out := []ArticleDTO{}
	for _, x := range rows {
		out = append(out, toArticleDTO(x, false))
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func (s *Service) handleGetArticle(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	id, err := uuid.Parse(chi.URLParam(r, "articleID"))
	if err != nil {
		return httpx.NotFound("article not found")
	}
	x, err := s.q().IntgGetArticle(ctx, store.IntgGetArticleParams{WorkspaceID: a.WorkspaceID, ID: id})
	if db.IsNotFound(err) || (err == nil && !a.CanAccessBrand(x.BrandID)) {
		return httpx.NotFound("article not found")
	}
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, toArticleDTO(x, true))
	return nil
}

func (s *Service) handleImport(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		BrandID uuid.UUID `json:"brand_id"`
		URL     string    `json:"url"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	if err := requireBrand(ctx, s.q(), req.BrandID); err != nil {
		return err
	}
	res, err := s.Fetcher.Get(ctx, strings.TrimSpace(req.URL))
	if errors.Is(err, safehttp.ErrBlocked) {
		return httpx.Unprocessable("ssrf_blocked", "this address is not allowed")
	}
	if err != nil || res.StatusCode != http.StatusOK {
		return httpx.Unprocessable("fetch_failed", "the page could not be read")
	}
	final := *res.FinalURL
	final.Fragment = ""
	meta := safehttp.ParseOpenGraph(res.Body, &final)
	in := Incoming{URL: final.String(), Title: meta.Title, Excerpt: meta.Description, ImageURL: meta.ImageURL, Body: htmlText(string(res.Body)), Status: "published"}
	var out store.Article
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		if out, _, err = s.upsertArticle(ctx, q, source{workspaceID: a.WorkspaceID, brandID: req.BrandID}, in); err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &req.BrandID, Action: "article.import",
			TargetType: "article", TargetID: out.ID.String()})
	})
	var bad errInvalidArticle
	if errors.As(err, &bad) {
		return httpx.Unprocessable("no_article", bad.Error())
	}
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusCreated, toArticleDTO(out, true))
	return nil
}
