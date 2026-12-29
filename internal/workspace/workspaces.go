package workspace

import (
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/auth"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace/slug"
)

// WorkspaceDTO is the API view of a workspace.
type WorkspaceDTO struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	Timezone  string    `json:"timezone"`
	Locale    string    `json:"locale"`
	Currency  string    `json:"currency"`
	PlanCode  string    `json:"plan_code"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func toWorkspaceDTO(w store.Workspace) WorkspaceDTO {
	return WorkspaceDTO{ID: w.ID, Name: w.Name, Slug: w.Slug, Timezone: w.Timezone, Locale: w.Locale, Currency: w.Currency, PlanCode: w.PlanCode, CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt}
}

// AccessDTO tells the web app what the caller may do in the workspace.
type AccessDTO struct {
	RoleKey     string      `json:"role_key"`
	RoleName    string      `json:"role_name"`
	Permissions []string    `json:"permissions"`
	AllBrands   bool        `json:"all_brands"`
	BrandIDs    []uuid.UUID `json:"brand_ids"`
}

var currencyRe = regexp.MustCompile(`^[A-Z]{3}$`)

func (s *Service) handleListPermissions(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.q().ListPermissions(r.Context())
	if err != nil {
		return err
	}
	// Clients show their own text per key; the English one is for scripts and as a fallback.
	out := make([]permissionDTO, len(rows))
	for i, p := range rows {
		out[i] = permissionDTO{Key: p.Key, Category: p.Category, DescriptionEN: p.DescriptionEn}
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

type permissionDTO struct {
	Key           string `json:"key"`
	Category      string `json:"category"`
	DescriptionEN string `json:"description_en"`
}

func (s *Service) handleListWorkspaces(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := identity.PrincipalFrom(ctx)
	out := []WorkspaceDTO{}
	if p.IsMCP() {
		return httpx.Forbidden("session_required", "MCP access tokens cannot call the REST API")
	}
	if p.IsAPIKey() {
		ws, err := s.q().GetWorkspace(ctx, p.APIKeyWorkspaceID)
		if err != nil {
			return err
		}
		httpx.Data(w, http.StatusOK, append(out, toWorkspaceDTO(ws)))
		return nil
	}
	rows, err := s.q().ListWorkspacesForUser(ctx, p.UserID)
	if err != nil {
		return err
	}
	for _, row := range rows {
		out = append(out, toWorkspaceDTO(store.Workspace{ID: row.ID, Name: row.Name, Slug: row.Slug, Timezone: row.Timezone, Locale: row.Locale, Currency: row.Currency, PlanCode: row.PlanCode, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt}))
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

type createWorkspaceRequest struct {
	Name     string `json:"name"`
	Slug     string `json:"slug"`
	Timezone string `json:"timezone"`
	Currency string `json:"currency"`
}

func (s *Service) handleCreateWorkspace(w http.ResponseWriter, r *http.Request) error {
	var req createWorkspaceRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	p := identity.PrincipalFrom(ctx)
	req.Name = strings.TrimSpace(req.Name)
	made := req.Slug == ""
	if made {
		req.Slug = slug.Make(req.Name)
	}
	if req.Timezone == "" {
		req.Timezone = p.Timezone // the creator's own zone
	}
	if req.Timezone == "" {
		req.Timezone = "UTC"
	}
	req.Currency = strings.ToUpper(strings.TrimSpace(req.Currency))
	if req.Currency == "" {
		req.Currency = "USD"
	}
	v := httpx.Validation{}
	v.Check(currencyRe.MatchString(req.Currency), "currency", "must be an ISO 4217 code such as USD")
	v.Check(validText(req.Name, 1, 120), "name", "must be 1-120 characters")
	v.Check(slug.Valid(req.Slug), "slug", "lowercase letters, digits and single dashes, max 60")
	v.Check(auth.ValidTimezone(req.Timezone), "timezone", "must be an IANA time zone")
	if err := v.Err(); err != nil {
		return err
	}
	var ws store.Workspace
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		owner, err := q.GetSystemRoleByKey(ctx, rbac.RoleOwner)
		if err != nil {
			return err
		}
		if err := s.Plans.NewWorkspace(ctx, q, p.UserID); err != nil {
			return err
		}
		// Slugs are shared by the whole installation: one made from the name moves on to the next free number.
		for i := 0; i == 0 || (made && i < 50 && db.IsNotFound(err)); i++ {
			ws, err = q.CreateWorkspace(ctx, store.CreateWorkspaceParams{Name: req.Name, Slug: slug.WithSuffix(req.Slug, i), Timezone: req.Timezone, Locale: locales.Normalize(p.Locale), Currency: req.Currency, CreatedBy: &p.UserID})
		}
		if db.IsNotFound(err) {
			return httpx.Validation{"slug": "already taken"}.Err()
		}
		if err != nil {
			return err
		}
		if _, err := q.AddMember(ctx, store.AddMemberParams{WorkspaceID: ws.ID, UserID: p.UserID, RoleID: owner.ID, AllBrands: true}); err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &ws.ID, Action: "workspace.create", TargetType: "workspace", TargetID: ws.ID.String()})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusCreated, toWorkspaceDTO(ws))
	return nil
}

func (s *Service) handleGetWorkspace(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	ws, err := s.q().GetWorkspace(ctx, a.WorkspaceID)
	if err != nil {
		return err
	}
	brands := a.BrandIDs
	if brands == nil {
		brands = []uuid.UUID{}
	}
	httpx.Data(w, http.StatusOK, map[string]any{"workspace": toWorkspaceDTO(ws), "access": AccessDTO{RoleKey: a.RoleKey, RoleName: a.RoleName, Permissions: a.Permissions(), AllBrands: a.AllBrands, BrandIDs: brands},
		// Lets the client ask about the plan only where there is one, instead of reading a 404 on every load.
		"plans_enabled": s.Plans != nil, "billing_enabled": s.BillingOn})
	return nil
}

type updateWorkspaceRequest struct {
	Name     *string `json:"name"`
	Timezone *string `json:"timezone"`
	Locale   *string `json:"locale"`
	Currency *string `json:"currency"`
}

func (s *Service) handleUpdateWorkspace(w http.ResponseWriter, r *http.Request) error {
	var req updateWorkspaceRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	cur, err := s.q().GetWorkspace(ctx, a.WorkspaceID)
	if err != nil {
		return err
	}
	arg := store.UpdateWorkspaceParams{ID: cur.ID, Name: cur.Name, Timezone: cur.Timezone, Locale: cur.Locale, Currency: cur.Currency}
	v := httpx.Validation{}
	if req.Name != nil {
		arg.Name = strings.TrimSpace(*req.Name)
		v.Check(validText(arg.Name, 1, 120), "name", "must be 1-120 characters")
	}
	if req.Timezone != nil {
		arg.Timezone = *req.Timezone
		v.Check(auth.ValidTimezone(arg.Timezone), "timezone", "must be an IANA time zone")
	}
	if req.Locale != nil {
		arg.Locale = *req.Locale
		code, ok := locales.ResolveEnabled(arg.Locale)
		v.Check(ok, "locale", "must be one of the supported languages")
		arg.Locale = code
	}
	if req.Currency != nil {
		arg.Currency = strings.ToUpper(*req.Currency)
		v.Check(currencyRe.MatchString(arg.Currency), "currency", "must be an ISO 4217 code such as USD")
	}
	if err := v.Err(); err != nil {
		return err
	}
	var ws store.Workspace
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		var err error
		if ws, err = q.UpdateWorkspace(ctx, arg); err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &ws.ID, Action: "workspace.update", TargetType: "workspace", TargetID: ws.ID.String()})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, toWorkspaceDTO(ws))
	return nil
}

func validText(s string, min, max int) bool {
	n := utf8.RuneCountInString(s)
	return n >= min && n <= max
}
