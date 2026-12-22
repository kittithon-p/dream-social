package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/integrations"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace"
)

// Routes mounts the workspace-scoped routes.
func (s *Service) Routes(r chi.Router) {
	manage := workspace.Require(rbac.PermSettingsManage)
	use := workspace.Require(rbac.PermAiUse)
	r.With(manage).Get("/ai/providers", httpx.Handle(s.handleList))
	r.With(manage).Post("/ai/providers", httpx.Handle(s.handleCreate))
	r.With(manage).Patch("/ai/providers/{providerID}", httpx.Handle(s.handleUpdate))
	r.With(manage).Delete("/ai/providers/{providerID}", httpx.Handle(s.handleDelete))
	r.With(use).Get("/ai/status", httpx.Handle(s.handleStatus))
	r.With(use).Post("/ai/generate", httpx.Handle(s.handleGenerate))
	r.With(workspace.Require(rbac.PermAnalyticsRead)).Get("/ai/usage", httpx.Handle(s.handleUsage))
}

// ProviderDTO never contains the API key.
type ProviderDTO struct {
	ID           uuid.UUID     `json:"id"`
	Provider     string        `json:"provider"`
	Name         string        `json:"name"`
	BaseURL      *string       `json:"base_url"`
	HasAPIKey    bool          `json:"has_api_key"`
	Models       []ModelConfig `json:"models"`
	DefaultModel string        `json:"default_model"`
	IsDefault    bool          `json:"is_default"`
	Enabled      bool          `json:"enabled"`
}

func toDTO(p store.AiProvider) ProviderDTO {
	d := ProviderDTO{ID: p.ID, Provider: p.Provider, Name: p.Name, BaseURL: p.BaseUrl, HasAPIKey: p.ApiKeyEnc != nil, Models: []ModelConfig{},
		DefaultModel: p.DefaultModel, IsDefault: p.IsDefault, Enabled: p.Enabled}
	_ = json.Unmarshal(p.Models, &d.Models)
	return d
}

type providerRequest struct {
	Provider     *string        `json:"provider"`
	Name         *string        `json:"name"`
	BaseURL      *string        `json:"base_url"`
	APIKey       *string        `json:"api_key"` // write only; "" removes it
	Models       *[]ModelConfig `json:"models"`
	DefaultModel *string        `json:"default_model"`
	IsDefault    *bool          `json:"is_default"`
	Enabled      *bool          `json:"enabled"`
}

func host(raw *string) string {
	if raw == nil {
		return ""
	}
	u, err := url.Parse(*raw)
	if err != nil {
		return *raw
	}
	return u.Scheme + "://" + strings.ToLower(u.Host)
}

// encrypted reports that a key sent to raw cannot be read on the public internet.
func (s *Service) encrypted(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := u.Hostname()
	if u.Scheme == "https" || s.allowed.Allows(u.Host) || host == "localhost" || !strings.Contains(host, ".") && !strings.Contains(host, ":") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && (ip.IsLoopback() || ip.IsPrivate())
}

// apply merges the request into p and validates the result.
func (s *Service) apply(p *store.AiProvider, req providerRequest) error {
	oldHost := host(p.BaseUrl)
	if req.Name != nil {
		p.Name = strings.TrimSpace(*req.Name)
	}
	if req.BaseURL != nil {
		p.BaseUrl = nil
		if v := strings.TrimSpace(*req.BaseURL); v != "" {
			p.BaseUrl = &v
		}
	}
	if req.DefaultModel != nil {
		p.DefaultModel = strings.TrimSpace(*req.DefaultModel)
	}
	if req.IsDefault != nil {
		p.IsDefault = *req.IsDefault
	}
	if req.Enabled != nil {
		p.Enabled = *req.Enabled
	}
	v := httpx.Validation{}
	official := officialBaseURL[p.Provider] != ""
	v.Check(official || p.Provider == ProviderCompatible || p.Provider == ProviderLocal, "provider", "openai, anthropic, gemini, openai_compatible or local")
	n := len([]rune(p.Name))
	v.Check(n >= 1 && n <= 80, "name", "required, at most 80 characters")
	if official {
		v.Check(p.BaseUrl == nil, "base_url", "official providers use their own address")
	} else if p.BaseUrl == nil {
		v.Add("base_url", "required")
	} else {
		_, err := safehttp.ValidateURL(*p.BaseUrl)
		v.Check(err == nil, "base_url", "must be an http(s) URL without credentials")
	}
	hasKey := p.ApiKeyEnc != nil
	if req.APIKey != nil {
		hasKey = strings.TrimSpace(*req.APIKey) != ""
	}
	v.Check(!hasKey || p.BaseUrl == nil || s.encrypted(*p.BaseUrl), "base_url", "an API key needs https unless the server is on a private network")
	// A stored key is never sent to a new server.
	v.Check(p.ApiKeyEnc == nil || req.APIKey != nil || oldHost == host(p.BaseUrl), "api_key", "enter the key again when the server changes")
	if req.Models != nil {
		v.Check(len(*req.Models) <= 50, "models", "at most 50 models")
		for _, m := range *req.Models {
			v.Check(m.Name != "" && len(m.Name) <= 100, "models", "every model needs a name")
			for _, price := range []*float64{m.InputUSDPerMTok, m.OutputUSDPerMTok} {
				v.Check(price == nil || (*price >= 0 && *price <= 100_000), "models", "prices must be between 0 and 100000 USD per million tokens")
			}
			v.Check(m.USDTHB == nil || (*m.USDTHB > 0 && *m.USDTHB < 1000), "models", "usd_thb must be a positive exchange rate")
		}
		p.Models, _ = json.Marshal(*req.Models)
	}
	if err := v.Err(); err != nil {
		return err
	}
	if req.APIKey != nil {
		p.ApiKeyEnc = nil
		if k := strings.TrimSpace(*req.APIKey); k != "" {
			enc, err := s.Keys.Encrypt([]byte(k), keyAAD(p.ID))
			if err != nil {
				return err
			}
			p.ApiKeyEnc = &enc
		}
	}
	if official && p.ApiKeyEnc == nil {
		return httpx.Validation{"api_key": "required for this provider"}.Err()
	}
	return nil
}

func (s *Service) handleList(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.q().AIListProviders(r.Context(), identity.AccessFrom(r.Context()).WorkspaceID)
	if err != nil {
		return err
	}
	out := []ProviderDTO{}
	for _, p := range rows {
		out = append(out, toDTO(p))
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func record(ctx context.Context, q *store.Queries, r *http.Request, p store.AiProvider, action string) error {
	return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &p.WorkspaceID, Action: action, TargetType: "ai_provider", TargetID: p.ID.String(),
		Metadata: map[string]any{"provider": p.Provider, "name": p.Name}})
}

// save writes the provider and keeps at most one default.
func (s *Service) save(w http.ResponseWriter, r *http.Request, create bool) error {
	var req providerRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	ws := identity.AccessFrom(ctx).WorkspaceID
	var out store.AiProvider
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) (err error) {
		var p store.AiProvider
		if create {
			p = store.AiProvider{ID: uuid.Must(uuid.NewV7()), WorkspaceID: ws, Models: []byte("[]"), Enabled: true}
			if req.Provider != nil {
				p.Provider = *req.Provider
			}
		} else {
			id, perr := uuid.Parse(chi.URLParam(r, "providerID"))
			if perr != nil {
				return httpx.NotFound("provider not found")
			}
			p, err = q.AIGetProvider(ctx, store.AIGetProviderParams{WorkspaceID: ws, ID: id})
			if db.IsNotFound(err) {
				return httpx.NotFound("provider not found")
			}
			if err != nil {
				return err
			}
			if req.Provider != nil && *req.Provider != p.Provider {
				return httpx.Validation{"provider": "cannot be changed"}.Err()
			}
		}
		if err := s.apply(&p, req); err != nil {
			return err
		}
		if p.IsDefault {
			// Two requests making a default at once would both clear the old one and then collide.
			if err := q.PlanLock(ctx, "ai_default:"+ws.String()); err != nil {
				return err
			}
			if err := q.AIClearDefaultProvider(ctx, store.AIClearDefaultProviderParams{WorkspaceID: ws, KeepID: p.ID}); err != nil {
				return err
			}
		}
		if create {
			out, err = q.AICreateProvider(ctx, store.AICreateProviderParams{ID: p.ID, WorkspaceID: ws, Provider: p.Provider, Name: p.Name, BaseUrl: p.BaseUrl,
				ApiKeyEnc: p.ApiKeyEnc, Models: p.Models, DefaultModel: p.DefaultModel, IsDefault: p.IsDefault, Enabled: p.Enabled})
		} else {
			out, err = q.AIUpdateProvider(ctx, store.AIUpdateProviderParams{Name: p.Name, BaseUrl: p.BaseUrl, ApiKeyEnc: p.ApiKeyEnc, Models: p.Models,
				DefaultModel: p.DefaultModel, IsDefault: p.IsDefault, Enabled: p.Enabled, WorkspaceID: ws, ID: p.ID})
		}
		if err != nil {
			return err
		}
		action := "ai_provider.update"
		if create {
			action = "ai_provider.create"
		}
		return record(ctx, q, r, out, action)
	})
	if err != nil {
		return err
	}
	status := http.StatusOK
	if create {
		status = http.StatusCreated
	}
	httpx.Data(w, status, toDTO(out))
	return nil
}

func (s *Service) handleCreate(w http.ResponseWriter, r *http.Request) error {
	return s.save(w, r, true)
}

func (s *Service) handleUpdate(w http.ResponseWriter, r *http.Request) error {
	return s.save(w, r, false)
}

func (s *Service) handleDelete(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	ws := identity.AccessFrom(ctx).WorkspaceID
	id, err := uuid.Parse(chi.URLParam(r, "providerID"))
	if err != nil {
		return httpx.NotFound("provider not found")
	}
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		p, err := q.AIGetProvider(ctx, store.AIGetProviderParams{WorkspaceID: ws, ID: id})
		if db.IsNotFound(err) {
			return httpx.NotFound("provider not found")
		}
		if err != nil {
			return err
		}
		if _, err := q.AISoftDeleteProvider(ctx, store.AISoftDeleteProviderParams{WorkspaceID: ws, ID: id}); err != nil {
			return err
		}
		return record(ctx, q, r, p, "ai_provider.delete")
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) handleStatus(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.q().AIListProviders(r.Context(), identity.AccessFrom(r.Context()).WorkspaceID)
	if err != nil {
		return err
	}
	_, _, err = pick(rows, "")
	httpx.Data(w, http.StatusOK, map[string]bool{"configured": err == nil})
	return nil
}

func (s *Service) handleGenerate(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		BrandID      uuid.UUID  `json:"brand_id"`
		Task         string     `json:"task"`
		Text         string     `json:"text"`
		Instructions string     `json:"instructions"`
		Platform     string     `json:"platform"`
		ArticleID    *uuid.UUID `json:"article_id"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	if !a.CanAccessBrand(body.BrandID) {
		return httpx.NotFound("brand not found")
	}
	v := httpx.Validation{}
	v.Check(len([]rune(body.Text)) <= maxSourceRunes, "text", "too long")
	v.Check(len([]rune(body.Instructions)) <= 2000, "instructions", "at most 2000 characters")
	v.Check(body.Text != "" || body.Instructions != "" || body.ArticleID != nil, "text", "give text, instructions or an article")
	if err := v.Err(); err != nil {
		return err
	}
	req := Request{WorkspaceID: a.WorkspaceID, BrandID: body.BrandID, Task: body.Task, Text: body.Text, Instructions: body.Instructions, Platform: body.Platform}
	if p := identity.PrincipalFrom(ctx); p != nil {
		req.TrustInput = p.IsSessionUser()
	}
	if body.ArticleID != nil {
		art, err := s.q().IntgGetArticle(ctx, store.IntgGetArticleParams{WorkspaceID: a.WorkspaceID, ID: *body.ArticleID})
		if db.IsNotFound(err) || (err == nil && art.BrandID != body.BrandID) {
			return httpx.NotFound("article not found")
		}
		if err != nil {
			return err
		}
		req.Sources = []string{ArticleSource(art)}
	}
	// A model may take longer than the server's write timeout and the request middleware allow: extend the write
	// deadline for this response only, and end with the provider timeout instead of the request context.
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(s.callLimit() + 30*time.Second)); err != nil {
		httpx.Logger(ctx).WarnContext(ctx, "cannot extend the write deadline for an AI call", "err", err)
	}
	genCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.callLimit()+20*time.Second)
	defer cancel()
	out, err := s.Generate(genCtx, req)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

// ArticleSource is the fact source text of an article.
func ArticleSource(a store.Article) string {
	s := a.Title + "\n" + a.Excerpt + "\n" + a.BodyText + "\n" + integrations.PublicURL(a)
	if a.PublishedAt != nil {
		s += "\npublished " + a.PublishedAt.Format(time.DateOnly)
	}
	return s
}

// UsageRow is spending of one brand, model and task in a month. Costs cover calls with a known price only.
type UsageRow struct {
	BrandID          *uuid.UUID `json:"brand_id"`
	Provider         string     `json:"provider"`
	Model            string     `json:"model"`
	Task             string     `json:"task"`
	Status           string     `json:"status"`
	Calls            int64      `json:"calls"`
	InputTokens      int64      `json:"input_tokens"`
	OutputTokens     int64      `json:"output_tokens"`
	CostUSD          *float64   `json:"cost_usd"` // null = no call has a known price
	CostTHB          *float64   `json:"cost_thb"`
	UnknownCostCalls int64      `json:"unknown_cost_calls"`
}

func (s *Service) handleUsage(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	now := s.Now().UTC()
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	if v := r.URL.Query().Get("month"); v != "" {
		m, err := time.Parse("2006-01", v)
		if err != nil {
			return httpx.Validation{"month": "YYYY-MM"}.Err()
		}
		month = m
	}
	arg := store.AIUsageReportParams{WorkspaceID: a.WorkspaceID, UsageMonth: pgtype.Date{Time: month, Valid: true}, BrandIds: a.BrandFilter()}
	if v := r.URL.Query().Get("brand_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return httpx.Validation{"brand_id": "must be a uuid"}.Err()
		}
		arg.BrandID = &id
	}
	rows, err := s.q().AIUsageReport(ctx, arg)
	if err != nil {
		return err
	}
	out := []UsageRow{}
	amount := func(micros, known int64) *float64 {
		if known <= 0 {
			return nil
		}
		v := float64(micros) / 1e6
		return &v
	}
	for _, x := range rows {
		known := x.Calls - x.UnknownCostCalls
		var thb *float64 // shown only when a display rate was used
		if x.CostThbMicros > 0 {
			thb = amount(x.CostThbMicros, known)
		}
		out = append(out, UsageRow{BrandID: x.BrandID, Provider: x.Provider, Model: x.Model, Task: x.Task, Status: x.Status, Calls: x.Calls,
			InputTokens: x.InputTokens, OutputTokens: x.OutputTokens, CostUSD: amount(x.CostUsdMicros, known), CostTHB: thb,
			UnknownCostCalls: x.UnknownCostCalls})
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}
