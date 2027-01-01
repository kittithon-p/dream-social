package workspace

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/auth"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/scheduling"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace/slug"
)

// AISettings are per-brand AI instructions (master prompt §7). Budget is in USD per month.
type AISettings struct {
	SystemPrompt      string   `json:"system_prompt"`
	ToneOfVoice       string   `json:"tone_of_voice"`
	TargetAudience    string   `json:"target_audience"`
	ForbiddenWords    []string `json:"forbidden_words"`
	HashtagRules      string   `json:"hashtag_rules"`
	CTARules          string   `json:"cta_rules"`
	LogoRules         string   `json:"logo_rules"`
	ContentGuidelines string   `json:"content_guidelines"`
	Model             string   `json:"model"`
	MonthlyBudgetUSD  float64  `json:"monthly_budget_usd"`
}

// PublishingRules are the per-brand scheduling guard rails (§6.6). Zero values mean "no limit".
type PublishingRules struct {
	MinIntervalMinutes  int  `json:"min_interval_minutes"`
	DailyPostLimit      int  `json:"daily_post_limit"`
	ReelsMinLeadMinutes int  `json:"reels_min_lead_minutes"`
	DuplicateCheck      bool `json:"duplicate_check"`
	BlockExpiredContent bool `json:"block_expired_content"`
}

// ApprovalPolicy configures the brand's approval workflow (§6.9).
//
// RequireDifferentApprover defaults to false because the primary operator is a solo developer who must be able to
// approve their own posts; teams can turn it on so a submitter never approves their own work. AI-agent principals
// can never approve their own submissions unless AllowAISelfApproval is explicitly enabled (master prompt §6.9).
// With Levels > 1 every level must be approved by a different person. ViaAPIKey says what happens to a post a program
// sends with an ordinary API key, one that is not marked as an AI agent (ADR-023).
type ApprovalPolicy struct {
	Mode                     string `json:"mode"` // manual | automatic | risk_based
	Levels                   int    `json:"levels"`
	RequireDifferentApprover bool   `json:"require_different_approver"`
	AllowAISelfApproval      bool   `json:"allow_ai_self_approval"`
	ViaAPIKey                string `json:"via_api_key"` // approve | wait
}

// The values of ApprovalPolicy.ViaAPIKey.
const (
	ViaKeyApprove = "approve" // the key does what its scopes allow, also with text an AI wrote
	ViaKeyWait    = "wait"    // nothing the key does releases a post: a signed-in person approves it
)

// DefaultPublishingRules apply to a new brand until it sets its own (master prompt §6.6).
func DefaultPublishingRules() PublishingRules {
	return PublishingRules{MinIntervalMinutes: 120, DailyPostLimit: 0, ReelsMinLeadMinutes: 45, DuplicateCheck: true, BlockExpiredContent: true}
}

// DefaultApprovalPolicy requires one manual approval; AI agents never approve their own work. What an ordinary API key
// sends is not held.
func DefaultApprovalPolicy() ApprovalPolicy {
	return ApprovalPolicy{Mode: "manual", Levels: 1, ViaAPIKey: ViaKeyApprove}
}

// BrandDTO is the API view of a brand.
type BrandDTO struct {
	ID              uuid.UUID       `json:"id"`
	WorkspaceID     uuid.UUID       `json:"workspace_id"`
	Name            string          `json:"name"`
	Slug            string          `json:"slug"`
	Color           string          `json:"color"`
	Description     string          `json:"description"`
	Timezone        string          `json:"timezone"`
	DefaultLanguage string          `json:"default_language"`
	Status          string          `json:"status"`
	Guidelines      string          `json:"guidelines"`
	AISettings      AISettings      `json:"ai_settings"`
	PublishingRules PublishingRules `json:"publishing_rules"`
	ApprovalPolicy  ApprovalPolicy  `json:"approval_policy"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

func toBrandDTO(b store.Brand) BrandDTO {
	dto := BrandDTO{ID: b.ID, WorkspaceID: b.WorkspaceID, Name: b.Name, Slug: b.Slug, Color: b.Color, Description: b.Description, Timezone: b.Timezone,
		DefaultLanguage: b.DefaultLanguage, Status: b.Status, Guidelines: b.Guidelines, CreatedAt: b.CreatedAt, UpdatedAt: b.UpdatedAt,
		PublishingRules: DefaultPublishingRules(), ApprovalPolicy: DefaultApprovalPolicy()}
	_ = json.Unmarshal(b.AiSettings, &dto.AISettings)
	_ = json.Unmarshal(b.PublishingRules, &dto.PublishingRules)
	_ = json.Unmarshal(b.ApprovalPolicy, &dto.ApprovalPolicy)
	if dto.AISettings.ForbiddenWords == nil {
		dto.AISettings.ForbiddenWords = []string{}
	}
	return dto
}

// brandRequest is shared by create (all fields) and update (pointer = optional).
type brandRequest struct {
	Name            *string          `json:"name"`
	Slug            *string          `json:"slug"`
	Color           *string          `json:"color"`
	Description     *string          `json:"description"`
	Timezone        *string          `json:"timezone"`
	DefaultLanguage *string          `json:"default_language"`
	Status          *string          `json:"status"`
	Guidelines      *string          `json:"guidelines"`
	AISettings      *AISettings      `json:"ai_settings"`
	PublishingRules *PublishingRules `json:"publishing_rules"`
	ApprovalPolicy  *ApprovalPolicy  `json:"approval_policy"`
}

var colorRe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// apply merges req into dto and validates the result.
func (req brandRequest) apply(dto *BrandDTO, creating bool) error {
	v := httpx.Validation{}
	set := func(dst *string, src *string) {
		if src != nil {
			*dst = strings.TrimSpace(*src)
		}
	}
	set(&dto.Name, req.Name)
	set(&dto.Slug, req.Slug)
	set(&dto.Color, req.Color)
	set(&dto.Description, req.Description)
	set(&dto.Timezone, req.Timezone)
	set(&dto.DefaultLanguage, req.DefaultLanguage)
	set(&dto.Guidelines, req.Guidelines)
	if req.Status != nil {
		if creating {
			v.Add("status", "cannot be set on create")
		}
		dto.Status = *req.Status
	}
	if req.AISettings != nil {
		dto.AISettings = *req.AISettings
	}
	if req.PublishingRules != nil {
		dto.PublishingRules = *req.PublishingRules
	}
	if req.ApprovalPolicy != nil {
		p := *req.ApprovalPolicy
		if p.ViaAPIKey == "" { // a page or program that does not know the choice keeps what was chosen
			p.ViaAPIKey = dto.ApprovalPolicy.ViaAPIKey
		}
		dto.ApprovalPolicy = p
	}
	if creating && dto.Slug == "" {
		dto.Slug = slug.Make(dto.Name)
	}
	v.Check(validText(dto.Name, 1, 120), "name", "must be 1-120 characters")
	v.Check(slug.Valid(dto.Slug), "slug", "lowercase letters, digits and single dashes, max 60")
	v.Check(colorRe.MatchString(dto.Color), "color", "must be a hex colour like #354FCC")
	v.Check(validText(dto.Description, 0, 2000), "description", "max 2000 characters")
	v.Check(auth.ValidTimezone(dto.Timezone), "timezone", "must be an IANA time zone")
	language, ok := locales.ContentLanguage(dto.DefaultLanguage)
	v.Check(ok, "default_language", "must be a language tag such as en, th or pt-BR")
	dto.DefaultLanguage = language
	v.Check(dto.Status == "active" || dto.Status == "archived", "status", "must be active or archived")
	v.Check(validText(dto.Guidelines, 0, 20000), "guidelines", "max 20000 characters")
	ai := &dto.AISettings
	for field, val := range map[string]string{"system_prompt": ai.SystemPrompt, "tone_of_voice": ai.ToneOfVoice, "target_audience": ai.TargetAudience,
		"hashtag_rules": ai.HashtagRules, "cta_rules": ai.CTARules, "logo_rules": ai.LogoRules, "content_guidelines": ai.ContentGuidelines} {
		v.Check(validText(val, 0, 8000), "ai_settings."+field, "max 8000 characters")
	}
	v.Check(validText(ai.Model, 0, 100), "ai_settings.model", "max 100 characters")
	v.Check(len(ai.ForbiddenWords) <= 500, "ai_settings.forbidden_words", "max 500 entries")
	v.Check(ai.MonthlyBudgetUSD >= 0 && ai.MonthlyBudgetUSD <= 1_000_000, "ai_settings.monthly_budget_usd", "must be between 0 and 1,000,000")
	if ai.ForbiddenWords == nil {
		ai.ForbiddenWords = []string{}
	}
	pr := dto.PublishingRules
	v.Check(pr.MinIntervalMinutes >= 0 && pr.MinIntervalMinutes <= 7*24*60, "publishing_rules.min_interval_minutes", "must be 0-10080")
	v.Check(pr.DailyPostLimit >= 0 && pr.DailyPostLimit <= 1000, "publishing_rules.daily_post_limit", "must be 0-1000")
	v.Check(pr.ReelsMinLeadMinutes >= 0 && pr.ReelsMinLeadMinutes <= 7*24*60, "publishing_rules.reels_min_lead_minutes", "must be 0-10080")
	ap := dto.ApprovalPolicy
	v.Check(ap.Mode == "manual" || ap.Mode == "automatic" || ap.Mode == "risk_based", "approval_policy.mode", "must be manual, automatic or risk_based")
	v.Check(ap.Levels >= 0 && ap.Levels <= 5, "approval_policy.levels", "must be 0-5")
	v.Check(ap.Mode == "automatic" || ap.Levels >= 1, "approval_policy.levels", "must be at least 1 unless mode is automatic")
	v.Check(ap.ViaAPIKey == ViaKeyApprove || ap.ViaAPIKey == ViaKeyWait, "approval_policy.via_api_key", "must be approve or wait")
	return v.Err()
}

func (dto BrandDTO) jsonFields() (ai, rules, policy json.RawMessage) {
	ai, _ = json.Marshal(dto.AISettings)
	rules, _ = json.Marshal(dto.PublishingRules)
	policy, _ = json.Marshal(dto.ApprovalPolicy)
	return
}

// saveRules copies the brand's scheduling settings to the posting rules the scheduler and publisher read.
func saveRules(ctx context.Context, q *store.Queries, b store.Brand, r PublishingRules) error {
	return scheduling.SaveBrandRules(ctx, q, b.WorkspaceID, b.ID, scheduling.BrandRules{Timezone: b.Timezone, MinIntervalMinutes: r.MinIntervalMinutes,
		DailyPostLimit: r.DailyPostLimit, ReelsMinLeadMinutes: r.ReelsMinLeadMinutes, DuplicateCheck: r.DuplicateCheck, BlockExpiredContent: r.BlockExpiredContent})
}

func (s *Service) handleListBrands(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	rows, err := s.q().ListBrands(ctx, store.ListBrandsParams{WorkspaceID: a.WorkspaceID, BrandIds: a.BrandFilter()})
	if err != nil {
		return err
	}
	out := make([]BrandDTO, 0, len(rows))
	for _, b := range rows {
		out = append(out, toBrandDTO(b))
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

// loadBrand enforces both tenant isolation (workspace in the WHERE clause) and brand isolation (member brand scope).
func (s *Service) loadBrand(r *http.Request, q *store.Queries) (store.Brand, error) {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	id, ok := urlUUID(r, "brandID")
	if !ok || !a.CanAccessBrand(id) {
		return store.Brand{}, httpx.NotFound("brand not found")
	}
	b, err := q.GetBrand(ctx, store.GetBrandParams{WorkspaceID: a.WorkspaceID, ID: id})
	if db.IsNotFound(err) {
		return b, httpx.NotFound("brand not found")
	}
	return b, err
}

func (s *Service) handleGetBrand(w http.ResponseWriter, r *http.Request) error {
	b, err := s.loadBrand(r, s.q())
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, toBrandDTO(b))
	return nil
}

func (s *Service) handleCreateBrand(w http.ResponseWriter, r *http.Request) error {
	var req brandRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	if !a.AllBrands {
		return httpx.Forbidden("brand_scope", "members limited to specific brands cannot create brands")
	}
	ws, err := s.q().GetWorkspace(ctx, a.WorkspaceID)
	if err != nil {
		return err
	}
	dto := BrandDTO{Color: "#354FCC", Timezone: ws.Timezone, DefaultLanguage: ws.Locale, Status: "active", PublishingRules: DefaultPublishingRules(), ApprovalPolicy: DefaultApprovalPolicy(), AISettings: AISettings{ForbiddenWords: []string{}}}
	if err := req.apply(&dto, true); err != nil {
		return err
	}
	if err := personOnly(r, DefaultApprovalPolicy(), dto.ApprovalPolicy); err != nil {
		return err
	}
	ai, rules, policy := dto.jsonFields()
	var b store.Brand
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		var err error
		if err := s.Plans.Check(ctx, q, a.WorkspaceID, plans.Brands, 1); err != nil {
			return err
		}
		b, err = q.CreateBrand(ctx, store.CreateBrandParams{WorkspaceID: a.WorkspaceID, Name: dto.Name, Slug: dto.Slug, Color: dto.Color, Description: dto.Description,
			Timezone: dto.Timezone, DefaultLanguage: dto.DefaultLanguage, Guidelines: dto.Guidelines, AiSettings: ai, PublishingRules: rules, ApprovalPolicy: policy})
		if db.IsUniqueViolation(err, "") {
			return httpx.Validation{"slug": "already used by another brand in this workspace"}.Err()
		}
		if err != nil {
			return err
		}
		if err := saveRules(ctx, q, b, dto.PublishingRules); err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &b.ID, Action: "brand.create", TargetType: "brand", TargetID: b.ID.String(), Metadata: map[string]any{"name": b.Name}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusCreated, toBrandDTO(b))
	return nil
}

func (s *Service) handleUpdateBrand(w http.ResponseWriter, r *http.Request) error {
	var req brandRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	var out store.Brand
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		cur, err := s.loadBrand(r, q)
		if err != nil {
			return err
		}
		dto := toBrandDTO(cur)
		if err := req.apply(&dto, false); err != nil {
			return err
		}
		if err := personOnly(r, toBrandDTO(cur).ApprovalPolicy, dto.ApprovalPolicy); err != nil {
			return err
		}
		ai, rules, policy := dto.jsonFields()
		out, err = q.UpdateBrand(ctx, store.UpdateBrandParams{WorkspaceID: a.WorkspaceID, ID: cur.ID, Name: dto.Name, Slug: dto.Slug, Color: dto.Color, Description: dto.Description,
			Timezone: dto.Timezone, DefaultLanguage: dto.DefaultLanguage, Status: dto.Status, Guidelines: dto.Guidelines, AiSettings: ai, PublishingRules: rules, ApprovalPolicy: policy})
		if db.IsUniqueViolation(err, "") {
			return httpx.Validation{"slug": "already used by another brand in this workspace"}.Err()
		}
		if err != nil {
			return err
		}
		if err := saveRules(ctx, q, out, dto.PublishingRules); err != nil {
			return err
		}
		if out.Status != cur.Status && s.OnBrandArchive != nil {
			if err := s.OnBrandArchive(ctx, q, a.WorkspaceID, cur.ID, out.Status == "archived"); err != nil {
				return err
			}
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &cur.ID, Action: "brand.update", TargetType: "brand", TargetID: cur.ID.String(), Metadata: map[string]any{"fields": changedFields(req)}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, toBrandDTO(out))
	return nil
}

// personOnly keeps the approval policy in the hands of signed-in people: a program that may edit brands must not be able
// to switch off the review of its own posts.
func personOnly(r *http.Request, before, after ApprovalPolicy) error {
	if before == after || identity.PrincipalFrom(r.Context()).IsSessionUser() {
		return nil
	}
	return httpx.Forbidden("session_required", "only a signed-in person can change the approval policy")
}

func changedFields(req brandRequest) []string {
	var out []string
	for name, set := range map[string]bool{"name": req.Name != nil, "slug": req.Slug != nil, "color": req.Color != nil, "description": req.Description != nil,
		"timezone": req.Timezone != nil, "default_language": req.DefaultLanguage != nil, "status": req.Status != nil, "guidelines": req.Guidelines != nil,
		"ai_settings": req.AISettings != nil, "publishing_rules": req.PublishingRules != nil, "approval_policy": req.ApprovalPolicy != nil} {
		if set {
			out = append(out, name)
		}
	}
	return out
}

func (s *Service) handleDeleteBrand(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		b, err := s.loadBrand(r, q)
		if err != nil {
			return err
		}
		if _, err := q.SoftDeleteBrand(ctx, store.SoftDeleteBrandParams{WorkspaceID: a.WorkspaceID, ID: b.ID}); err != nil {
			return err
		}
		if err := audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &b.ID, Action: "brand.delete", TargetType: "brand", TargetID: b.ID.String(), Metadata: map[string]any{"name": b.Name}}); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

// WebsiteDTO is the API view of a website.
type WebsiteDTO struct {
	ID        uuid.UUID `json:"id"`
	BrandID   uuid.UUID `json:"brand_id"`
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	CMSType   string    `json:"cms_type"`
	CreatedAt time.Time `json:"created_at"`
}

func toWebsiteDTO(w store.Website) WebsiteDTO {
	return WebsiteDTO{ID: w.ID, BrandID: w.BrandID, Name: w.Name, URL: w.Url, CMSType: w.CmsType, CreatedAt: w.CreatedAt}
}

type websiteRequest struct {
	Name    *string `json:"name"`
	URL     *string `json:"url"`
	CMSType *string `json:"cms_type"`
}

func (req websiteRequest) apply(dto *WebsiteDTO) error {
	if req.Name != nil {
		dto.Name = strings.TrimSpace(*req.Name)
	}
	if req.URL != nil {
		dto.URL = strings.TrimSpace(*req.URL)
	}
	if req.CMSType != nil {
		dto.CMSType = *req.CMSType
	}
	v := httpx.Validation{}
	v.Check(validText(dto.Name, 1, 120), "name", "must be 1-120 characters")
	u, err := url.Parse(dto.URL)
	v.Check(err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && u.User == nil && len(dto.URL) <= 2048, "url", "must be an absolute http(s) URL without credentials")
	switch dto.CMSType {
	case "none", "ghost", "wordpress", "custom", "rss":
	default:
		v.Add("cms_type", "must be none, ghost, wordpress, custom or rss")
	}
	return v.Err()
}

func (s *Service) handleListWebsites(w http.ResponseWriter, r *http.Request) error {
	q := s.q()
	b, err := s.loadBrand(r, q)
	if err != nil {
		return err
	}
	rows, err := q.ListWebsites(r.Context(), store.ListWebsitesParams{WorkspaceID: b.WorkspaceID, BrandID: b.ID})
	if err != nil {
		return err
	}
	out := make([]WebsiteDTO, 0, len(rows))
	for _, row := range rows {
		out = append(out, toWebsiteDTO(row))
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func (s *Service) handleCreateWebsite(w http.ResponseWriter, r *http.Request) error {
	var req websiteRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	dto := WebsiteDTO{CMSType: "none"}
	if err := req.apply(&dto); err != nil {
		return err
	}
	ctx := r.Context()
	var site store.Website
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		b, err := s.loadBrand(r, q)
		if err != nil {
			return err
		}
		if site, err = q.CreateWebsite(ctx, store.CreateWebsiteParams{WorkspaceID: b.WorkspaceID, BrandID: b.ID, Name: dto.Name, Url: dto.URL, CmsType: dto.CMSType}); err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &b.WorkspaceID, BrandID: &b.ID, Action: "website.create", TargetType: "website", TargetID: site.ID.String(), Metadata: map[string]any{"url": site.Url}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusCreated, toWebsiteDTO(site))
	return nil
}

func (s *Service) loadWebsite(r *http.Request, q *store.Queries, b store.Brand) (store.Website, error) {
	id, ok := urlUUID(r, "websiteID")
	if !ok {
		return store.Website{}, httpx.NotFound("website not found")
	}
	site, err := q.GetWebsite(r.Context(), store.GetWebsiteParams{WorkspaceID: b.WorkspaceID, ID: id})
	if db.IsNotFound(err) || (err == nil && site.BrandID != b.ID) {
		return site, httpx.NotFound("website not found")
	}
	return site, err
}

func (s *Service) handleUpdateWebsite(w http.ResponseWriter, r *http.Request) error {
	var req websiteRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	var out store.Website
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		b, err := s.loadBrand(r, q)
		if err != nil {
			return err
		}
		site, err := s.loadWebsite(r, q, b)
		if err != nil {
			return err
		}
		dto := toWebsiteDTO(site)
		if err := req.apply(&dto); err != nil {
			return err
		}
		if out, err = q.UpdateWebsite(ctx, store.UpdateWebsiteParams{WorkspaceID: b.WorkspaceID, ID: site.ID, Name: dto.Name, Url: dto.URL, CmsType: dto.CMSType}); err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &b.WorkspaceID, BrandID: &b.ID, Action: "website.update", TargetType: "website", TargetID: site.ID.String()})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, toWebsiteDTO(out))
	return nil
}

func (s *Service) handleDeleteWebsite(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		b, err := s.loadBrand(r, q)
		if err != nil {
			return err
		}
		site, err := s.loadWebsite(r, q, b)
		if err != nil {
			return err
		}
		if _, err := q.SoftDeleteWebsite(ctx, store.SoftDeleteWebsiteParams{WorkspaceID: b.WorkspaceID, ID: site.ID}); err != nil {
			return err
		}
		if err := audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &b.WorkspaceID, BrandID: &b.ID, Action: "website.delete", TargetType: "website", TargetID: site.ID.String()}); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}
