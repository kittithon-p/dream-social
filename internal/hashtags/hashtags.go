// Package hashtags keeps the saved hashtag sets of a brand (FR-CMP-006).
package hashtags

import (
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/posts/compose"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace"
)

// Limits of what one brand can store.
const (
	maxSets    = 50
	maxTags    = 60
	maxName    = 60
	maxTagSize = 100
)

// API serves the hashtag sets.
type API struct{ Pool *pgxpool.Pool }

// Routes are mounted under /api/v1/workspaces/{workspaceID}.
func (a *API) Routes(r chi.Router) {
	read := workspace.Require(rbac.PermBrandsRead)
	manage := workspace.Require(rbac.PermBrandsManage)
	r.With(read).Get("/brands/{brandID}/hashtag-sets", httpx.Handle(a.handleList))
	r.With(manage).Post("/brands/{brandID}/hashtag-sets", httpx.Handle(a.handleCreate))
	r.With(manage).Patch("/brands/{brandID}/hashtag-sets/{setID}", httpx.Handle(a.handleUpdate))
	r.With(manage).Delete("/brands/{brandID}/hashtag-sets/{setID}", httpx.Handle(a.handleDelete))
}

// Set is one saved group. Tags are stored without the #.
type Set struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Tags      []string  `json:"tags"`
	UpdatedAt time.Time `json:"updated_at"`
}

// From converts a stored row.
func From(s store.HashtagSet) Set {
	return Set{ID: s.ID, Name: s.Name, Tags: s.Tags, UpdatedAt: s.UpdatedAt}
}

type request struct {
	Name string   `json:"name"`
	Tags []string `json:"tags"`
}

func (req *request) check() error {
	v := httpx.Validation{}
	req.Name = strings.TrimSpace(req.Name)
	v.Check(req.Name != "" && utf8.RuneCountInString(req.Name) <= maxName && !strings.ContainsFunc(req.Name, unicode.IsControl), "name", "1-60 characters on one line")
	req.Tags = compose.NormalizeHashtags(req.Tags)
	v.Check(len(req.Tags) > 0 && len(req.Tags) <= maxTags, "tags", "1-60 hashtags")
	for _, t := range req.Tags {
		v.Check(utf8.RuneCountInString(t) <= maxTagSize && !strings.ContainsAny(t, "#<>") && !strings.ContainsFunc(t, unicode.IsControl), "tags", "a hashtag is at most 100 characters without # < >")
	}
	return v.Err()
}

func brandFor(r *http.Request, q *store.Queries) (store.Brand, error) {
	access := identity.AccessFrom(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "brandID"))
	if err != nil || !access.CanAccessBrand(id) {
		return store.Brand{}, httpx.NotFound("brand not found")
	}
	b, err := q.GetBrand(r.Context(), store.GetBrandParams{WorkspaceID: access.WorkspaceID, ID: id})
	if db.IsNotFound(err) {
		return b, httpx.NotFound("brand not found")
	}
	return b, err
}

func (a *API) handleList(w http.ResponseWriter, r *http.Request) error {
	q := store.New(a.Pool)
	b, err := brandFor(r, q)
	if err != nil {
		return err
	}
	rows, err := q.ListHashtagSets(r.Context(), store.ListHashtagSetsParams{WorkspaceID: b.WorkspaceID, BrandID: b.ID})
	if err != nil {
		return err
	}
	out := make([]Set, 0, len(rows))
	for _, row := range rows {
		out = append(out, From(row))
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

// change runs fn in a transaction on the brand of the request and records it.
func (a *API) change(r *http.Request, action string, fn func(q *store.Queries, b store.Brand) (uuid.UUID, string, error)) error {
	ctx := r.Context()
	return db.InTx(ctx, a.Pool, func(q *store.Queries) error {
		b, err := brandFor(r, q)
		if err != nil {
			return err
		}
		id, name, err := fn(q, b)
		if db.IsUniqueViolation(err, "") {
			return httpx.Validation{"name": "this brand already has a set with this name"}.Err()
		}
		if err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &b.WorkspaceID, BrandID: &b.ID, Action: action, TargetType: "hashtag_set",
			TargetID: id.String(), Metadata: map[string]any{"name": name}})
	})
}

func (a *API) handleCreate(w http.ResponseWriter, r *http.Request) error {
	var req request
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := req.check(); err != nil {
		return err
	}
	var out Set
	err := a.change(r, "brand.hashtag_set_create", func(q *store.Queries, b store.Brand) (uuid.UUID, string, error) {
		n, err := q.CountHashtagSets(r.Context(), b.ID)
		if err != nil {
			return uuid.Nil, "", err
		}
		if n >= maxSets {
			return uuid.Nil, "", httpx.Validation{"name": "a brand can have at most 50 sets"}.Err()
		}
		row, err := q.CreateHashtagSet(r.Context(), store.CreateHashtagSetParams{WorkspaceID: b.WorkspaceID, BrandID: b.ID, Name: req.Name, Tags: req.Tags})
		out = From(row)
		return row.ID, row.Name, err
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusCreated, out)
	return nil
}

var errNotFound = httpx.NotFound("hashtag set not found")

func (a *API) handleUpdate(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(chi.URLParam(r, "setID"))
	if err != nil {
		return errNotFound
	}
	var req request
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := req.check(); err != nil {
		return err
	}
	var out Set
	err = a.change(r, "brand.hashtag_set_update", func(q *store.Queries, b store.Brand) (uuid.UUID, string, error) {
		row, err := q.UpdateHashtagSet(r.Context(), store.UpdateHashtagSetParams{WorkspaceID: b.WorkspaceID, BrandID: b.ID, ID: id, Name: req.Name, Tags: req.Tags})
		if db.IsNotFound(err) {
			return uuid.Nil, "", errNotFound
		}
		out = From(row)
		return row.ID, row.Name, err
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func (a *API) handleDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(chi.URLParam(r, "setID"))
	if err != nil {
		return errNotFound
	}
	err = a.change(r, "brand.hashtag_set_delete", func(q *store.Queries, b store.Brand) (uuid.UUID, string, error) {
		n, err := q.DeleteHashtagSet(r.Context(), store.DeleteHashtagSetParams{WorkspaceID: b.WorkspaceID, BrandID: b.ID, ID: id})
		if err == nil && n == 0 {
			return uuid.Nil, "", errNotFound
		}
		return id, "", err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
