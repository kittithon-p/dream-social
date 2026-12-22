package posts

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/posts/compose"
	"github.com/kittithon-p/dream-social/internal/store"
)

// CampaignDTO is the API view of a campaign.
type CampaignDTO struct {
	ID          uuid.UUID `json:"id"`
	BrandID     uuid.UUID `json:"brand_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Color       string    `json:"color"`
	Status      string    `json:"status"`
	StartsOn    *string   `json:"starts_on"`
	EndsOn      *string   `json:"ends_on"`
	UTMCampaign *string   `json:"utm_campaign"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func dateStr(d pgtype.Date) *string {
	if !d.Valid {
		return nil
	}
	s := d.Time.Format("2006-01-02")
	return &s
}

func toCampaignDTO(c store.Campaign) CampaignDTO {
	return CampaignDTO{ID: c.ID, BrandID: c.BrandID, Name: c.Name, Description: c.Description, Color: c.Color, Status: c.Status, StartsOn: dateStr(c.StartsOn),
		EndsOn: dateStr(c.EndsOn), UTMCampaign: c.UtmCampaign, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt}
}

type campaignRequest struct {
	BrandID     uuid.UUID   `json:"brand_id"`
	Name        *string     `json:"name"`
	Description *string     `json:"description"`
	Color       *string     `json:"color"`
	Status      *string     `json:"status"`
	StartsOn    opt[string] `json:"starts_on"`
	EndsOn      opt[string] `json:"ends_on"`
	UTMCampaign opt[string] `json:"utm_campaign"`
}

var (
	colorRe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
	utmRe   = regexp.MustCompile(`^[A-Za-z0-9._~-]{1,100}$`)
)

func (req campaignRequest) apply(c *store.Campaign) error {
	v := httpx.Validation{}
	if req.Name != nil {
		c.Name = strings.TrimSpace(*req.Name)
	}
	v.Check(c.Name != "" && utf8.RuneCountInString(c.Name) <= 120, "name", "must be 1-120 characters")
	if req.Description != nil {
		c.Description = strings.TrimSpace(*req.Description)
	}
	v.Check(utf8.RuneCountInString(c.Description) <= 2000, "description", "max 2000 characters")
	if req.Color != nil {
		c.Color = *req.Color
	}
	v.Check(colorRe.MatchString(c.Color), "color", "must be #RRGGBB")
	if req.Status != nil {
		c.Status = *req.Status
	}
	v.Check(c.Status == "planned" || c.Status == "active" || c.Status == "completed" || c.Status == "archived", "status", "must be planned, active, completed or archived")
	date := func(o opt[string], dst *pgtype.Date, field string) {
		if !o.Set {
			return
		}
		if o.Null || o.V == "" {
			*dst = pgtype.Date{}
			return
		}
		t, err := time.Parse("2006-01-02", o.V)
		if err != nil {
			v.Add(field, "must be YYYY-MM-DD")
			return
		}
		*dst = pgtype.Date{Time: t, Valid: true}
	}
	date(req.StartsOn, &c.StartsOn, "starts_on")
	date(req.EndsOn, &c.EndsOn, "ends_on")
	if c.StartsOn.Valid && c.EndsOn.Valid {
		v.Check(!c.EndsOn.Time.Before(c.StartsOn.Time), "ends_on", "must be on or after starts_on")
	}
	if req.UTMCampaign.Set {
		c.UtmCampaign = nil
		if !req.UTMCampaign.Null && strings.TrimSpace(req.UTMCampaign.V) != "" {
			u := strings.TrimSpace(req.UTMCampaign.V)
			v.Check(utmRe.MatchString(u), "utm_campaign", "1-100 characters of A-Z a-z 0-9 . _ ~ -")
			c.UtmCampaign = &u
		}
	}
	return v.Err()
}

func (s *Service) loadCampaign(r *http.Request, q *store.Queries) (store.Campaign, error) {
	a := identity.AccessFrom(r.Context())
	id, ok := urlUUID(r, "campaignID")
	if !ok {
		return store.Campaign{}, httpx.NotFound("campaign not found")
	}
	c, err := q.GetCampaign(r.Context(), store.GetCampaignParams{WorkspaceID: a.WorkspaceID, ID: id})
	if db.IsNotFound(err) || (err == nil && !a.CanAccessBrand(c.BrandID)) {
		return c, httpx.NotFound("campaign not found")
	}
	return c, err
}

func (s *Service) handleListCampaigns(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	v := httpx.Validation{}
	brands, err := brandFilter(r, v)
	if err != nil {
		return err
	}
	if err := v.Err(); err != nil {
		return err
	}
	rows, err := s.q().ListCampaigns(ctx, store.ListCampaignsParams{WorkspaceID: a.WorkspaceID, BrandIds: brands})
	if err != nil {
		return err
	}
	out := make([]CampaignDTO, 0, len(rows))
	for _, c := range rows {
		out = append(out, toCampaignDTO(c))
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func (s *Service) handleGetCampaign(w http.ResponseWriter, r *http.Request) error {
	c, err := s.loadCampaign(r, s.q())
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, toCampaignDTO(c))
	return nil
}

func (s *Service) handleCreateCampaign(w http.ResponseWriter, r *http.Request) error {
	var req campaignRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	c := store.Campaign{Color: "#354FCC", Status: "active"}
	if err := req.apply(&c); err != nil {
		return err
	}
	var out store.Campaign
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		b, err := loadBrand(ctx, q, req.BrandID)
		if err != nil {
			return err
		}
		_, uid, _ := actorFields(ctx)
		out, err = q.CreateCampaign(ctx, store.CreateCampaignParams{WorkspaceID: a.WorkspaceID, BrandID: b.ID, Name: c.Name, Description: c.Description, Color: c.Color,
			Status: c.Status, StartsOn: c.StartsOn, EndsOn: c.EndsOn, UtmCampaign: c.UtmCampaign, CreatedBy: uid})
		if err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &b.ID, Action: "campaign.create", TargetType: "campaign",
			TargetID: out.ID.String(), Metadata: map[string]any{"name": out.Name}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusCreated, toCampaignDTO(out))
	return nil
}

func (s *Service) handleUpdateCampaign(w http.ResponseWriter, r *http.Request) error {
	var req campaignRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	var out store.Campaign
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		c, err := s.loadCampaign(r, q)
		if err != nil {
			return err
		}
		if req.BrandID != uuid.Nil && req.BrandID != c.BrandID {
			return httpx.Validation{"brand_id": "a campaign cannot move to another brand"}.Err()
		}
		if err := req.apply(&c); err != nil {
			return err
		}
		out, err = q.UpdateCampaign(ctx, store.UpdateCampaignParams{Name: c.Name, Description: c.Description, Color: c.Color, Status: c.Status, StartsOn: c.StartsOn,
			EndsOn: c.EndsOn, UtmCampaign: c.UtmCampaign, WorkspaceID: a.WorkspaceID, ID: c.ID})
		if err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &c.BrandID, Action: "campaign.update", TargetType: "campaign",
			TargetID: c.ID.String(), Metadata: map[string]any{"name": out.Name}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, toCampaignDTO(out))
	return nil
}

func (s *Service) handleDeleteCampaign(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		c, err := s.loadCampaign(r, q)
		if err != nil {
			return err
		}
		if _, err := q.SoftDeleteCampaign(ctx, store.SoftDeleteCampaignParams{WorkspaceID: a.WorkspaceID, ID: c.ID}); err != nil {
			return err
		}
		if err := audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &c.BrandID, Action: "campaign.delete", TargetType: "campaign",
			TargetID: c.ID.String(), Metadata: map[string]any{"name": c.Name}}); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

// TemplateDTO is the API view of a content template.
type TemplateDTO struct {
	ID                uuid.UUID                   `json:"id"`
	BrandID           *uuid.UUID                  `json:"brand_id"`
	Name              string                      `json:"name"`
	Body              string                      `json:"body"`
	PlatformOverrides map[string]compose.Override `json:"platform_overrides"`
	Hashtags          []string                    `json:"hashtags"`
	CreatedAt         time.Time                   `json:"created_at"`
	UpdatedAt         time.Time                   `json:"updated_at"`
}

func toTemplateDTO(t store.ContentTemplate) TemplateDTO {
	d := TemplateDTO{ID: t.ID, BrandID: t.BrandID, Name: t.Name, Body: t.Body, Hashtags: t.Hashtags, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
		PlatformOverrides: map[string]compose.Override{}}
	_ = json.Unmarshal(t.PlatformOverrides, &d.PlatformOverrides)
	if d.Hashtags == nil {
		d.Hashtags = []string{}
	}
	return d
}

type templateRequest struct {
	BrandID           *uuid.UUID                   `json:"brand_id"` // null/absent = shared by every brand (needs access to all brands)
	Name              *string                      `json:"name"`
	Body              *string                      `json:"body"`
	PlatformOverrides *map[string]compose.Override `json:"platform_overrides"`
	Hashtags          *[]string                    `json:"hashtags"`
}

func (req templateRequest) apply(t *store.ContentTemplate) error {
	v := httpx.Validation{}
	if req.Name != nil {
		t.Name = strings.TrimSpace(*req.Name)
	}
	v.Check(t.Name != "" && utf8.RuneCountInString(t.Name) <= 120, "name", "must be 1-120 characters")
	if req.Body != nil {
		t.Body = *req.Body
	}
	v.Check(utf8.RuneCountInString(t.Body) <= 70000, "body", "max 70000 characters")
	if req.PlatformOverrides != nil {
		raw, _ := json.Marshal(*req.PlatformOverrides)
		t.PlatformOverrides = raw
	}
	if len(t.PlatformOverrides) == 0 {
		t.PlatformOverrides = []byte("{}")
	}
	if req.Hashtags != nil {
		t.Hashtags = compose.NormalizeHashtags(*req.Hashtags)
	}
	if t.Hashtags == nil {
		t.Hashtags = []string{}
	}
	v.Check(len(t.Hashtags) <= 60, "hashtags", "at most 60 hashtags")
	return v.Err()
}

func (s *Service) loadTemplate(r *http.Request, q *store.Queries) (store.ContentTemplate, error) {
	a := identity.AccessFrom(r.Context())
	id, ok := urlUUID(r, "templateID")
	if !ok {
		return store.ContentTemplate{}, httpx.NotFound("template not found")
	}
	t, err := q.GetTemplate(r.Context(), store.GetTemplateParams{WorkspaceID: a.WorkspaceID, ID: id})
	if db.IsNotFound(err) || (err == nil && t.BrandID != nil && !a.CanAccessBrand(*t.BrandID)) {
		return t, httpx.NotFound("template not found")
	}
	return t, err
}

func (s *Service) handleListTemplates(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	v := httpx.Validation{}
	brands, err := brandFilter(r, v)
	if err != nil {
		return err
	}
	if err := v.Err(); err != nil {
		return err
	}
	rows, err := s.q().ListTemplates(ctx, store.ListTemplatesParams{WorkspaceID: a.WorkspaceID, BrandIds: brands})
	if err != nil {
		return err
	}
	out := make([]TemplateDTO, 0, len(rows))
	for _, t := range rows {
		out = append(out, toTemplateDTO(t))
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func (s *Service) handleGetTemplate(w http.ResponseWriter, r *http.Request) error {
	t, err := s.loadTemplate(r, s.q())
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, toTemplateDTO(t))
	return nil
}

func templateConflict(err error) error {
	if db.IsUniqueViolation(err, "") {
		return httpx.Validation{"name": "a template with this name already exists"}.Err()
	}
	return err
}

func (s *Service) handleCreateTemplate(w http.ResponseWriter, r *http.Request) error {
	var req templateRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	t := store.ContentTemplate{}
	if err := req.apply(&t); err != nil {
		return err
	}
	var out store.ContentTemplate
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		if req.BrandID != nil {
			if _, err := loadBrand(ctx, q, *req.BrandID); err != nil {
				return err
			}
		} else if !a.AllBrands {
			return httpx.Forbidden("brand_scope", "members limited to specific brands must choose a brand")
		}
		_, uid, _ := actorFields(ctx)
		var err error
		out, err = q.CreateTemplate(ctx, store.CreateTemplateParams{WorkspaceID: a.WorkspaceID, BrandID: req.BrandID, Name: t.Name, Body: t.Body,
			PlatformOverrides: t.PlatformOverrides, Hashtags: t.Hashtags, CreatedBy: uid})
		if err != nil {
			return templateConflict(err)
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: req.BrandID, Action: "template.create", TargetType: "content_template",
			TargetID: out.ID.String(), Metadata: map[string]any{"name": out.Name}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusCreated, toTemplateDTO(out))
	return nil
}

func (s *Service) handleUpdateTemplate(w http.ResponseWriter, r *http.Request) error {
	var req templateRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	var out store.ContentTemplate
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		t, err := s.loadTemplate(r, q)
		if err != nil {
			return err
		}
		if t.BrandID == nil && !a.AllBrands {
			return httpx.Forbidden("brand_scope", "shared templates can only be changed by members with access to every brand")
		}
		if req.BrandID != nil && (t.BrandID == nil || *req.BrandID != *t.BrandID) {
			return httpx.Validation{"brand_id": "a template cannot move to another brand"}.Err()
		}
		if err := req.apply(&t); err != nil {
			return err
		}
		out, err = q.UpdateTemplate(ctx, store.UpdateTemplateParams{Name: t.Name, Body: t.Body, PlatformOverrides: t.PlatformOverrides, Hashtags: t.Hashtags,
			WorkspaceID: a.WorkspaceID, ID: t.ID})
		if err != nil {
			return templateConflict(err)
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: t.BrandID, Action: "template.update", TargetType: "content_template",
			TargetID: t.ID.String(), Metadata: map[string]any{"name": out.Name}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, toTemplateDTO(out))
	return nil
}

func (s *Service) handleDeleteTemplate(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		t, err := s.loadTemplate(r, q)
		if err != nil {
			return err
		}
		if t.BrandID == nil && !a.AllBrands {
			return httpx.Forbidden("brand_scope", "shared templates can only be deleted by members with access to every brand")
		}
		if _, err := q.SoftDeleteTemplate(ctx, store.SoftDeleteTemplateParams{WorkspaceID: a.WorkspaceID, ID: t.ID}); err != nil {
			return err
		}
		if err := audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: t.BrandID, Action: "template.delete", TargetType: "content_template",
			TargetID: t.ID.String(), Metadata: map[string]any{"name": t.Name}}); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}
