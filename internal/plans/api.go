package plans

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/store"
)

// API serves the plan pages. Its routes are always mounted and answer 404 while plans are off.
type API struct {
	Pool  *pgxpool.Pool
	Guard *Guard
}

// WorkspaceRoutes mounts the workspace's own view below /workspaces/{workspaceID}, behind workspace.Resolve and the
// permission to read the workspace.
func (a *API) WorkspaceRoutes(r chi.Router) {
	r.Get("/plan", httpx.Handle(a.handleOwn))
}

// OperatorRoutes mounts /operator below the authenticated API root.
func (a *API) OperatorRoutes(r chi.Router) {
	r.Route("/operator", func(r chi.Router) {
		r.Use(a.operatorOnly)
		r.Get("/plans", httpx.Handle(a.handlePlans))
		r.Put("/plans/{code}", httpx.Handle(a.handleSave))
		r.Delete("/plans/{code}", httpx.Handle(a.handleArchive))
		r.Get("/workspaces", httpx.Handle(a.handleWorkspaces))
		r.Put("/workspaces/{workspaceID}/plan", httpx.Handle(a.handleAssign))
		r.Delete("/workspaces/{workspaceID}/plan", httpx.Handle(a.handleUnassign))
	})
}

// operatorOnly admits super admins signed in with a browser session: no API key and no AI client, whoever made it.
func (a *API) operatorOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := identity.PrincipalFrom(r.Context())
		if a.Guard == nil || !p.IsSessionUser() || !p.IsSuperAdmin {
			httpx.WriteError(w, r, httpx.NotFound("route not found"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *API) q() *store.Queries { return store.New(a.Pool) }

func (a *API) handleOwn(w http.ResponseWriter, r *http.Request) error {
	if a.Guard == nil {
		return httpx.NotFound("route not found")
	}
	ctx := r.Context()
	out, err := a.Guard.Overview(ctx, a.q(), identity.AccessFrom(ctx).WorkspaceID)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func (a *API) handlePlans(w http.ResponseWriter, r *http.Request) error {
	out, err := List(r.Context(), a.q())
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func (a *API) handleSave(w http.ResponseWriter, r *http.Request) error {
	var d Definition
	if err := httpx.DecodeJSON(w, r, &d); err != nil {
		return err
	}
	code := chi.URLParam(r, "code")
	if v := d.Validate(code); len(v) > 0 {
		return httpx.Validation(v).Err()
	}
	ctx := r.Context()
	var out Info
	err := db.InTx(ctx, a.Pool, func(q *store.Queries) (err error) {
		if out, err = Save(ctx, q, code, d); db.IsUniqueViolation(err, "") {
			return httpx.Validation{"price_id": "used by another plan"}.Err()
		} else if err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{Action: "plan.save", TargetType: "plan", TargetID: code,
			Metadata: map[string]any{"limits": out.Limits, "features": out.Features}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func (a *API) handleArchive(w http.ResponseWriter, r *http.Request) error {
	ctx, code := r.Context(), chi.URLParam(r, "code")
	err := db.InTx(ctx, a.Pool, func(q *store.Queries) error {
		n, err := q.PlanArchive(ctx, code)
		if err != nil {
			return err
		}
		if n == 0 {
			return httpx.NotFound("plan not found")
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{Action: "plan.archive", TargetType: "plan", TargetID: code})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// WorkspaceRow is one workspace on the operator page.
type WorkspaceRow struct {
	ID                 uuid.UUID `json:"id"`
	Name               string    `json:"name"`
	Slug               string    `json:"slug"`
	Override           *string   `json:"override_plan"`
	Subscription       *string   `json:"subscription_plan"`
	SubscriptionStatus *string   `json:"subscription_status"`
	Plan               Overview  `json:"plan"`
}

func (a *API) handleWorkspaces(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	var search *string
	if s := strings.TrimSpace(r.URL.Query().Get("q")); s != "" {
		// The query matches with ILIKE: what is typed is text, not a pattern.
		s = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
		search = &s
	}
	rows, err := a.q().PlanWorkspaces(ctx, store.PlanWorkspacesParams{Search: search, RowLimit: 50})
	if err != nil {
		return err
	}
	out := []WorkspaceRow{}
	for _, x := range rows {
		o, err := a.Guard.Overview(ctx, a.q(), x.ID)
		if err != nil {
			return err
		}
		out = append(out, WorkspaceRow{ID: x.ID, Name: x.Name, Slug: x.Slug, Override: x.OverrideCode, Subscription: x.SubscriptionCode,
			SubscriptionStatus: x.SubscriptionStatus, Plan: o})
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

// change applies an operator's decision about one workspace and records it there.
func (a *API) change(w http.ResponseWriter, r *http.Request, action string, meta map[string]any, apply func(q *store.Queries, id uuid.UUID) error) error {
	ctx := r.Context()
	id, err := uuid.Parse(chi.URLParam(r, "workspaceID"))
	if err != nil {
		return httpx.NotFound("workspace not found")
	}
	err = db.InTx(ctx, a.Pool, func(q *store.Queries) error {
		if _, err := q.GetWorkspace(ctx, id); db.IsNotFound(err) {
			return httpx.NotFound("workspace not found")
		} else if err != nil {
			return err
		}
		if err := apply(q, id); err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &id, Action: action, TargetType: "workspace", TargetID: id.String(), Metadata: meta})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *API) handleAssign(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		PlanCode string `json:"plan_code"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	return a.change(w, r, "plan.assign", map[string]any{"plan_code": req.PlanCode}, func(q *store.Queries, id uuid.UUID) error {
		err := Assign(r.Context(), q, id, req.PlanCode)
		if errors.Is(err, errNoPlan) {
			return httpx.Validation{"plan_code": "no such plan"}.Err()
		}
		return err
	})
}

// handleUnassign drops the override only: a subscription or the default applies again.
func (a *API) handleUnassign(w http.ResponseWriter, r *http.Request) error {
	return a.change(w, r, "plan.unassign", nil, func(q *store.Queries, id uuid.UUID) error {
		_, err := q.PlanOverrideDelete(r.Context(), id)
		return err
	})
}
