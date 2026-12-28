package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/hashtags"
	"github.com/kittithon-p/dream-social/internal/oauthserver"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
)

const (
	maxListLimit = 50
	// soon is how close a scheduled time must be to need a confirmation token.
	soon = 15 * time.Minute

	noHuman = " The confirmation_token proves the action was previewed, not that a person agreed: show the dry_run result to the user first."
)

type grant = oauthserver.Grant

func (s *Server) registerTools() {
	s.registerWorkspaceTools()
	s.registerPostTools()
	s.registerCalendarTools()
	s.registerMediaTools()
	s.registerApprovalTools()
	s.registerPlanningTools()
	s.registerAnalyticsTools()
	s.registerAutomationTools()
	s.registerContentTools()
}

// --- helpers -------------------------------------------------------------------------------------------------------

func parseID(field, v string) (uuid.UUID, error) {
	id, err := uuid.Parse(v)
	if err != nil {
		return id, &toolError{Code: "validation_failed", Message: field + " must be a UUID"}
	}
	return id, nil
}

// postPath builds a post route from a parsed id, so an argument can never reach another route.
func postPath(postID, action string) (string, error) {
	id, err := parseID("post_id", postID)
	if err != nil {
		return "", err
	}
	return "/posts/" + id.String() + action, nil
}

// query keeps the non-empty values; limit is clamped.
func query(kv ...string) url.Values {
	v := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] != "" {
			v.Set(kv[i], kv[i+1])
		}
	}
	return v
}

func limit(n int) string {
	if n <= 0 || n > maxListLimit {
		n = maxListLimit
	}
	return strconv.Itoa(n)
}

func toResult(res response, err error) (Result, error) {
	if err != nil {
		return Result{}, err
	}
	out := Result{Data: res.Data}
	if res.Data == nil {
		out.Data = map[string]any{"ok": true}
	}
	if res.Sensitive {
		out.Data = secret{res.Data}
	}
	if res.NextCursor != nil {
		out.Meta.NextCursor = *res.NextCursor
	}
	return out, nil
}

func (s *Server) get(ctx context.Context, g *grant, path string, q url.Values) (Result, error) {
	return toResult(s.invoke(ctx, g, http.MethodGet, path, q, nil))
}

func (s *Server) post(ctx context.Context, g *grant, path string, body any) (Result, error) {
	return toResult(s.invoke(ctx, g, http.MethodPost, path, nil, body))
}

// --- post state ----------------------------------------------------------------------------------------------------

type postState struct {
	Post struct {
		ID                uuid.UUID  `json:"id"`
		BrandID           uuid.UUID  `json:"brand_id"`
		Title             string     `json:"title"`
		Status            string     `json:"status"`
		CurrentVersionID  *uuid.UUID `json:"current_version_id"`
		ApprovedVersionID *uuid.UUID `json:"approved_version_id"`
	} `json:"post"`
	Version *struct {
		Caption     string `json:"caption"`
		ContentHash string `json:"content_hash"`
		Targets     []struct {
			ID          uuid.UUID  `json:"id"`
			AccountName string     `json:"account_name"`
			Provider    string     `json:"provider"`
			PublishMode string     `json:"publish_mode"`
			Status      string     `json:"status"`
			ScheduledAt *time.Time `json:"scheduled_at"`
		} `json:"targets"`
	} `json:"version"`
	Issues json.RawMessage `json:"issues"`
}

// loadPost reads a post through the API (brand isolation applies) and returns the state a confirmation is bound to:
// the version, the status and every target's status.
func (s *Server) loadPost(ctx context.Context, g *grant, postID string) (postState, string, error) {
	var p postState
	path, err := postPath(postID, "")
	if err != nil {
		return p, "", err
	}
	res, err := s.invoke(ctx, g, http.MethodGet, path, nil, nil)
	if err != nil {
		return p, "", err
	}
	if err := json.Unmarshal(res.Data, &p); err != nil {
		return p, "", err
	}
	state := []string{p.Post.Status}
	if p.Version != nil {
		state = append(state, p.Version.ContentHash)
		for _, t := range p.Version.Targets {
			at := ""
			if t.ScheduledAt != nil {
				at = t.ScheduledAt.UTC().Format(time.RFC3339Nano)
			}
			state = append(state, t.ID.String()+"="+t.Status+"@"+at)
		}
	}
	if p.Post.CurrentVersionID != nil {
		state = append(state, p.Post.CurrentVersionID.String())
	}
	slices.Sort(state)
	return p, strings.Join(state, ","), nil
}

func (s *Server) previewPost(ctx context.Context, g *grant, postID, action string, warnings ...string) (previewed, error) {
	p, state, err := s.loadPost(ctx, g, postID)
	if err != nil {
		return previewed{}, err
	}
	data := map[string]any{"action": action, "post": p.Post, "version": p.Version, "issues": p.Issues,
		"note": "preview only: the real call still applies every scheduling, approval and platform rule"}
	if len(warnings) > 0 {
		data["warnings"] = warnings
	}
	// An account can have a text, a first comment or a link of its own: whoever confirms has to see what goes out.
	if p.Post.CurrentVersionID != nil && !slices.Contains([]string{"update_draft", "cancel_post"}, action) {
		path, err := postPath(postID, "/preview")
		if err != nil {
			return previewed{}, err
		}
		res, err := s.invoke(ctx, g, http.MethodGet, path, query("version_id", p.Post.CurrentVersionID.String()), nil)
		if err != nil {
			return previewed{}, err
		}
		data["outgoing"] = res.Data
	}
	out := previewed{Data: data, State: state}
	if p.Version != nil {
		out.ContentHash = p.Version.ContentHash
	}
	if p.Post.CurrentVersionID != nil {
		out.VersionID = p.Post.CurrentVersionID.String()
	}
	return out, nil
}

// --- workspace -----------------------------------------------------------------------------------------------------

type (
	noArgs        struct{}
	workspaceOnly struct{ wsArgs }
	brandArgs     struct {
		wsArgs
		BrandID string `json:"brand_id" jsonschema:"brand id from list_brands"`
	}
	brandFilterArgs struct {
		wsArgs
		BrandID string `json:"brand_id,omitempty"`
	}
	accountArgs struct {
		wsArgs
		SocialAccountID string `json:"social_account_id"`
	}
)

func (s *Server) brand(ctx context.Context, g *grant, brandID string) (store.Brand, error) {
	id, err := parseID("brand_id", brandID)
	if err != nil {
		return store.Brand{}, err
	}
	b, err := store.New(s.cfg.Pool).GetBrand(ctx, store.GetBrandParams{WorkspaceID: g.WorkspaceID, ID: id})
	if isNotFound(err) || (err == nil && !g.Access.CanAccessBrand(id)) {
		return store.Brand{}, errNotFound
	}
	return b, err
}

func brandSummary(b store.Brand) map[string]any {
	return map[string]any{"id": b.ID, "name": b.Name, "slug": b.Slug, "timezone": b.Timezone, "default_language": b.DefaultLanguage}
}

func (s *Server) registerWorkspaceTools() {
	read := func(name, title, desc, perm string) spec {
		return spec{name: name, title: title, desc: desc, scope: oauthserver.ScopeRead, perm: perm, readOnly: true}
	}
	register(s, tool[noArgs]{spec: read("list_workspaces", "List workspaces", "The workspace this connection was granted, with your role and time zone.", rbac.PermWorkspaceRead),
		run: func(ctx context.Context, g *grant, _ noArgs) (Result, error) {
			w, err := store.New(s.cfg.Pool).GetWorkspace(ctx, g.WorkspaceID)
			if err != nil {
				return Result{}, err
			}
			return Result{Data: []map[string]any{{"id": w.ID, "name": w.Name, "slug": w.Slug, "timezone": w.Timezone, "role": g.Access.RoleKey}}}, nil
		}})
	register(s, tool[workspaceOnly]{spec: read("list_brands", "List brands", "Brands this connection can access.", rbac.PermBrandsRead),
		run: func(ctx context.Context, g *grant, _ workspaceOnly) (Result, error) {
			rows, err := store.New(s.cfg.Pool).ListBrands(ctx, store.ListBrandsParams{WorkspaceID: g.WorkspaceID, BrandIds: g.Access.BrandFilter()})
			if err != nil {
				return Result{}, err
			}
			out := make([]map[string]any, 0, len(rows))
			for _, b := range rows {
				out = append(out, brandSummary(b))
			}
			return Result{Data: out}, nil
		}})
	register(s, tool[brandArgs]{spec: read("get_brand", "Get brand", "A brand's publishing rules, approval policy, AI writing settings and saved hashtag sets.", rbac.PermBrandsRead),
		run: func(ctx context.Context, g *grant, in brandArgs) (Result, error) {
			b, err := s.brand(ctx, g, in.BrandID)
			if err != nil {
				return Result{}, err
			}
			out := brandSummary(b)
			out["publishing_rules"] = b.PublishingRules
			out["approval_policy"] = b.ApprovalPolicy
			out["ai_settings"] = b.AiSettings
			sets, err := store.New(s.cfg.Pool).ListHashtagSets(ctx, store.ListHashtagSetsParams{WorkspaceID: b.WorkspaceID, BrandID: b.ID})
			if err != nil {
				return Result{}, err
			}
			saved := make([]hashtags.Set, 0, len(sets))
			for _, set := range sets {
				saved = append(saved, hashtags.From(set))
			}
			out["hashtag_sets"] = saved
			return Result{Data: out}, nil
		}})
	register(s, tool[brandFilterArgs]{spec: read("list_social_accounts", "List social accounts", "Connected social accounts with status and capabilities.", rbac.PermSocialAccountsRead),
		run: func(ctx context.Context, g *grant, in brandFilterArgs) (Result, error) {
			return s.get(ctx, g, "/social-accounts", query("brand_id", in.BrandID))
		}})
	register(s, tool[accountArgs]{spec: read("get_account_status", "Get account status", "Health and publish mode of one social account.", rbac.PermSocialAccountsRead),
		run: func(ctx context.Context, g *grant, in accountArgs) (Result, error) {
			id, err := parseID("social_account_id", in.SocialAccountID)
			if err != nil {
				return Result{}, err
			}
			return s.get(ctx, g, "/social-accounts/"+id.String(), nil)
		}})
}
