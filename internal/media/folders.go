package media

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/store"
)

// FolderDTO is the API view of a media folder.
type FolderDTO struct {
	ID        uuid.UUID  `json:"id"`
	BrandID   uuid.UUID  `json:"brand_id"`
	ParentID  *uuid.UUID `json:"parent_id"`
	Name      string     `json:"name"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

func toFolderDTO(f store.MediaFolder) FolderDTO {
	return FolderDTO{ID: f.ID, BrandID: f.BrandID, ParentID: f.ParentID, Name: f.Name, CreatedAt: f.CreatedAt, UpdatedAt: f.UpdatedAt}
}

var errFolderNotFound = httpx.NotFound("folder not found")

func validFolderName(name string) bool {
	return name != "" && utf8.RuneCountInString(name) <= 120 && !strings.ContainsAny(name, "/\\")
}

func (s *Service) loadFolder(r *http.Request, q *store.Queries) (store.MediaFolder, error) {
	a := identity.AccessFrom(r.Context())
	id, ok := urlUUID(r, "folderID")
	if !ok {
		return store.MediaFolder{}, errFolderNotFound
	}
	f, err := q.GetMediaFolder(r.Context(), store.GetMediaFolderParams{WorkspaceID: a.WorkspaceID, ID: id})
	if db.IsNotFound(err) || (err == nil && !a.CanAccessBrand(f.BrandID)) {
		return f, errFolderNotFound
	}
	return f, err
}

func (s *Service) handleListFolders(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	brandID, err := uuid.Parse(r.URL.Query().Get("brand_id"))
	if err != nil {
		return httpx.Validation{"brand_id": "required"}.Err()
	}
	q := s.q()
	if _, err := loadBrand(r, q, a, brandID); err != nil {
		return err
	}
	rows, err := q.ListMediaFolders(ctx, store.ListMediaFoldersParams{WorkspaceID: a.WorkspaceID, BrandID: brandID})
	if err != nil {
		return err
	}
	out := make([]FolderDTO, 0, len(rows))
	for _, f := range rows {
		out = append(out, toFolderDTO(f))
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

type folderRequest struct {
	BrandID  uuid.UUID       `json:"brand_id"`
	Name     *string         `json:"name"`
	ParentID json.RawMessage `json:"parent_id"`
}

func parseParent(raw json.RawMessage, cur *uuid.UUID, v httpx.Validation) *uuid.UUID {
	if len(raw) == 0 {
		return cur
	}
	if string(raw) == "null" {
		return nil
	}
	var id uuid.UUID
	if err := json.Unmarshal(raw, &id); err != nil {
		v.Add("parent_id", "must be a uuid or null")
		return cur
	}
	return &id
}

func folderConflict(err error) error {
	if db.IsUniqueViolation(err, "") {
		return httpx.Validation{"name": "a folder with this name already exists here"}.Err()
	}
	if db.IsForeignKeyViolation(err) {
		return httpx.Validation{"parent_id": "parent folder not found in this brand"}.Err()
	}
	return err
}

func (s *Service) handleCreateFolder(w http.ResponseWriter, r *http.Request) error {
	var req folderRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	var out store.MediaFolder
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		b, err := loadBrand(r, q, a, req.BrandID)
		if err != nil {
			return err
		}
		v := httpx.Validation{}
		name := ""
		if req.Name != nil {
			name = strings.TrimSpace(*req.Name)
		}
		v.Check(validFolderName(name), "name", "must be 1-120 characters without / or \\")
		parent := parseParent(req.ParentID, nil, v)
		if parent != nil {
			if p, err := q.GetMediaFolder(ctx, store.GetMediaFolderParams{WorkspaceID: a.WorkspaceID, ID: *parent}); err != nil || p.BrandID != b.ID {
				v.Add("parent_id", "parent folder not found in this brand")
			}
		}
		if err := v.Err(); err != nil {
			return err
		}
		out, err = q.CreateMediaFolder(ctx, store.CreateMediaFolderParams{WorkspaceID: a.WorkspaceID, BrandID: b.ID, ParentID: parent, Name: name, CreatedBy: userPtr(r)})
		if err != nil {
			return folderConflict(err)
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &b.ID, Action: "media_folder.create", TargetType: "media_folder",
			TargetID: out.ID.String(), Metadata: map[string]any{"name": name}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusCreated, toFolderDTO(out))
	return nil
}

func (s *Service) handleUpdateFolder(w http.ResponseWriter, r *http.Request) error {
	var req folderRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	var out store.MediaFolder
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		f, err := s.loadFolder(r, q)
		if err != nil {
			return err
		}
		v := httpx.Validation{}
		name := f.Name
		if req.Name != nil {
			name = strings.TrimSpace(*req.Name)
			v.Check(validFolderName(name), "name", "must be 1-120 characters without / or \\")
		}
		parent := parseParent(req.ParentID, f.ParentID, v)
		if parent != nil {
			p, err := q.GetMediaFolder(ctx, store.GetMediaFolderParams{WorkspaceID: a.WorkspaceID, ID: *parent})
			switch {
			case err != nil || p.BrandID != f.BrandID:
				v.Add("parent_id", "parent folder not found in this brand")
			default:
				// Re-parenting under itself or a descendant would create a cycle.
				ancestors, err := q.MediaFolderAncestors(ctx, *parent)
				if err != nil {
					return err
				}
				v.Check(!slices.Contains(ancestors, f.ID), "parent_id", "a folder cannot be moved into itself or its subfolder")
			}
		}
		if err := v.Err(); err != nil {
			return err
		}
		out, err = q.UpdateMediaFolder(ctx, store.UpdateMediaFolderParams{Name: name, ParentID: parent, WorkspaceID: a.WorkspaceID, ID: f.ID})
		if err != nil {
			return folderConflict(err)
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &f.BrandID, Action: "media_folder.update", TargetType: "media_folder",
			TargetID: f.ID.String(), Metadata: map[string]any{"name": name}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, toFolderDTO(out))
	return nil
}

// handleDeleteFolder soft-deletes the folder and its subfolders; their assets move to the brand root (files are kept).
func (s *Service) handleDeleteFolder(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		f, err := s.loadFolder(r, q)
		if err != nil {
			return err
		}
		ids, err := q.MediaFolderDescendants(ctx, store.MediaFolderDescendantsParams{WorkspaceID: a.WorkspaceID, FolderID: f.ID})
		if err != nil {
			return err
		}
		if err := q.ClearMediaFolderAssets(ctx, store.ClearMediaFolderAssetsParams{WorkspaceID: a.WorkspaceID, FolderIds: ids}); err != nil {
			return err
		}
		if _, err := q.SoftDeleteMediaFolders(ctx, store.SoftDeleteMediaFoldersParams{WorkspaceID: a.WorkspaceID, Ids: ids}); err != nil {
			return err
		}
		if err := audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &f.BrandID, Action: "media_folder.delete", TargetType: "media_folder",
			TargetID: f.ID.String(), Metadata: map[string]any{"name": f.Name, "folders": len(ids)}}); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}
