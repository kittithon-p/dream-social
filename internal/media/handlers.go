package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/storage"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
)

var errAssetNotFound = httpx.NotFound("media not found")

func urlUUID(r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	return id, err == nil
}

// loadBrand enforces tenant + brand isolation (404 for brands the caller cannot see).
func loadBrand(r *http.Request, q *store.Queries, a *rbac.Access, id uuid.UUID) (store.Brand, error) {
	if !a.CanAccessBrand(id) {
		return store.Brand{}, httpx.NotFound("brand not found")
	}
	b, err := q.GetBrand(r.Context(), store.GetBrandParams{WorkspaceID: a.WorkspaceID, ID: id})
	if db.IsNotFound(err) {
		return b, httpx.NotFound("brand not found")
	}
	return b, err
}

// loadAsset loads an asset of the caller's workspace and brands.
func (s *Service) loadAsset(r *http.Request, q *store.Queries) (store.MediaAsset, error) {
	a := identity.AccessFrom(r.Context())
	id, ok := urlUUID(r, "mediaID")
	if !ok {
		return store.MediaAsset{}, errAssetNotFound
	}
	m, err := q.GetMediaAsset(r.Context(), store.GetMediaAssetParams{WorkspaceID: a.WorkspaceID, ID: id})
	if db.IsNotFound(err) || (err == nil && !a.CanAccessBrand(m.BrandID)) {
		return store.MediaAsset{}, errAssetNotFound
	}
	return m, err
}

func userPtr(r *http.Request) *uuid.UUID {
	if p := identity.PrincipalFrom(r.Context()); p != nil && p.UserID != uuid.Nil {
		id := p.UserID
		return &id
	}
	return nil
}

// urlTTL reads ?url_ttl=<seconds> (60s..7d), defaulting to MEDIA_URL_TTL. Meta/Threads fetch media by URL long after
// the container is created, so the publishing engine and the UI can ask for a longer lifetime per call.
func (s *Service) urlTTL(r *http.Request) (time.Duration, error) {
	v := r.URL.Query().Get("url_ttl")
	if v == "" {
		return s.Cfg.URLTTL, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 60 || n > 7*24*3600 {
		return 0, httpx.Validation{"url_ttl": "must be 60-604800 seconds"}.Err()
	}
	return time.Duration(n) * time.Second, nil
}

func cleanTags(tags []string, v httpx.Validation) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, t := range tags {
		t = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(t), "#"))
		if t == "" {
			continue
		}
		if utf8.RuneCountInString(t) > 50 {
			v.Add("tags", "each tag must be at most 50 characters")
			continue
		}
		k := strings.ToLower(t)
		if !seen[k] {
			seen[k] = true
			out = append(out, t)
		}
	}
	if len(out) > 30 {
		v.Add("tags", "at most 30 tags")
	}
	return out
}

func (s *Service) checkFolder(r *http.Request, q *store.Queries, wsID, brandID uuid.UUID, folderID *uuid.UUID, v httpx.Validation) {
	if folderID == nil {
		return
	}
	f, err := q.GetMediaFolder(r.Context(), store.GetMediaFolderParams{WorkspaceID: wsID, ID: *folderID})
	if err != nil || f.BrandID != brandID {
		v.Add("folder_id", "folder not found in this brand")
	}
}

type uploadRequest struct {
	BrandID     uuid.UUID  `json:"brand_id"`
	Filename    string     `json:"filename"`
	ContentType string     `json:"content_type"`
	SizeBytes   int64      `json:"size_bytes"`
	Purpose     string     `json:"purpose"`
	FolderID    *uuid.UUID `json:"folder_id"`
	AltText     string     `json:"alt_text"`
	Tags        []string   `json:"tags"`
}

// UploadDTO tells the client how to send the bytes.
type UploadDTO struct {
	Method    string            `json:"method"`
	URL       string            `json:"url"`
	Headers   map[string]string `json:"headers"`
	ExpiresAt time.Time         `json:"expires_at"`
}

func (s *Service) handleCreateUpload(w http.ResponseWriter, r *http.Request) error {
	var req uploadRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	v := httpx.Validation{}
	ct := normalizeMIME(req.ContentType)
	info, okType := mimeInfo[ct]
	v.Check(okType, "content_type", "must be image/jpeg, image/png, image/webp, image/gif, video/mp4 or video/quicktime")
	req.Filename = strings.TrimSpace(path.Base(strings.ReplaceAll(req.Filename, "\\", "/")))
	v.Check(req.Filename != "" && req.Filename != "." && req.Filename != "/" && utf8.RuneCountInString(req.Filename) <= 255, "filename", "must be 1-255 characters")
	if okType {
		limit := s.maxBytes(info.kind)
		v.Check(req.SizeBytes > 0 && req.SizeBytes <= limit, "size_bytes", fmt.Sprintf("must be 1-%d bytes for %s", limit, info.kind))
	}
	if req.Purpose == "" {
		req.Purpose = map[string]string{"image": "image", "gif": "image", "video": "video"}[info.kind]
	}
	switch req.Purpose {
	case "poster", "image", "thumbnail":
		v.Check(info.kind != "video", "purpose", "videos must use purpose video or reel")
	case "reel", "video":
		v.Check(info.kind == "video", "purpose", "only videos can use purpose video or reel")
	default:
		v.Add("purpose", "must be poster, reel, image, video or thumbnail")
	}
	v.Check(utf8.RuneCountInString(req.AltText) <= 1000, "alt_text", "max 1000 characters")
	tags := cleanTags(req.Tags, v)
	q := s.q()
	brand, err := loadBrand(r, q, a, req.BrandID)
	if err != nil {
		return err
	}
	s.checkFolder(r, q, a.WorkspaceID, brand.ID, req.FolderID, v)
	if err := v.Err(); err != nil {
		return err
	}
	loc, err := time.LoadLocation(brand.Timezone)
	if err != nil {
		loc = time.UTC
	}
	key, err := storage.Key(req.Purpose, s.now(), loc, uuid.Must(uuid.NewV7()), info.ext)
	if err != nil {
		return err
	}
	key = storage.IncomingPrefix + key // see handleComplete
	var asset store.MediaAsset
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		if err := s.Plans.Check(ctx, q, a.WorkspaceID, plans.Storage, float64(req.SizeBytes)); err != nil {
			return err
		}
		var err error
		asset, err = q.CreateMediaAsset(ctx, store.CreateMediaAssetParams{WorkspaceID: a.WorkspaceID, BrandID: brand.ID, FolderID: req.FolderID, Kind: info.kind,
			Purpose: req.Purpose, Status: "uploading", StorageDriver: s.Store.Driver(), Bucket: s.Store.Bucket(), StorageKey: key, OriginalName: req.Filename,
			MimeType: ct, SizeBytes: req.SizeBytes, AltText: strings.TrimSpace(req.AltText), Tags: tags, Metadata: json.RawMessage(`{"declared_mime":"` + ct + `"}`),
			UploadedBy: userPtr(r)})
		if err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &brand.ID, Action: "media.upload_start", TargetType: "media_asset",
			TargetID: asset.ID.String(), Metadata: map[string]any{"filename": req.Filename, "size_bytes": req.SizeBytes, "content_type": ct}})
	})
	if err != nil {
		return err
	}
	u, headers, err := s.Store.PresignPut(ctx, key, ct, req.SizeBytes, s.Cfg.UploadTTL)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusCreated, map[string]any{"asset": s.toDTO(ctx, asset, 0),
		"upload": UploadDTO{Method: http.MethodPut, URL: u, Headers: headers, ExpiresAt: s.now().Add(s.Cfg.UploadTTL).UTC().Truncate(time.Second)}})
	return nil
}

// quarantine marks the asset unusable and returns the 422 shown to the client.
func (s *Service) quarantine(r *http.Request, m store.MediaAsset, detected, code string) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		if _, err := q.QuarantineMedia(ctx, store.QuarantineMediaParams{ProcessingError: &code, MimeType: detected, WorkspaceID: a.WorkspaceID, ID: m.ID}); err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &m.BrandID, Action: "media.quarantine", TargetType: "media_asset",
			TargetID: m.ID.String(), Metadata: map[string]any{"code": code, "declared_mime": m.MimeType, "detected_mime": detected}})
	})
	if err != nil {
		return err
	}
	e := httpx.Unprocessable(code, locales.English("errors.codes", code, nil))
	e.Details = map[string]string{"detected_mime": detected, "declared_mime": m.MimeType}
	e.Params = map[string]any{"detected_mime": detected, "declared_mime": m.MimeType}
	return e
}

// completeTimeout bounds checking one upload, including the server-side copy of up to 5 GB.
const completeTimeout = 10 * time.Minute

func (s *Service) handleComplete(w http.ResponseWriter, r *http.Request) error {
	// The copy below takes as long as the file is large, longer than an ordinary request may: a video that could only be
	// copied partway would fail the same way on every retry.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(completeTimeout + time.Minute))
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), completeTimeout)
	defer cancel()
	r = r.WithContext(ctx)
	a := identity.AccessFrom(ctx)
	m, err := s.loadAsset(r, s.q())
	if err != nil {
		return err
	}
	unlock, err := lockUpload(ctx, m.ID)
	if err != nil {
		return err
	}
	defer unlock()
	// Read again: whoever held the lock may have finished this upload.
	if m, err = s.loadAsset(r, s.q()); err != nil {
		return err
	}
	switch m.Status {
	case "uploading":
	case "processing", "ready":
		httpx.Data(w, http.StatusOK, map[string]any{"asset": s.toDTO(ctx, m, 0), "duplicate": s.duplicateInfo(r, m)})
		return nil
	default:
		return httpx.Conflict("media_not_uploading", "this upload was already rejected or failed")
	}
	obj, err := s.Store.Stat(ctx, m.StorageKey)
	if errors.Is(err, storage.ErrNotFound) {
		return httpx.Conflict("upload_missing", "the file has not been uploaded yet")
	}
	if err != nil {
		return err
	}
	// The upload URL stays valid for a while and could replace the file after the check below. So the checks run on a
	// copy under a key of its own, which no URL can write to, and that copy becomes the asset. Every call takes a new
	// key: a second call cannot overwrite what the first one is checking.
	uploaded := m.StorageKey
	kept := false
	if rest, ok := strings.CutPrefix(uploaded, storage.IncomingPrefix); ok && obj.Size == m.SizeBytes {
		key := path.Join(path.Dir(rest), uuid.Must(uuid.NewV7()).String()+path.Ext(rest))
		if err := s.Store.Copy(ctx, uploaded, key); err != nil {
			return err
		}
		m.StorageKey = key
		defer func() {
			if !kept {
				_ = s.Store.Delete(context.WithoutCancel(ctx), key)
			}
		}()
		if obj, err = s.Store.Stat(ctx, key); err != nil {
			return err
		}
	}
	head, err := s.Store.ReadHead(ctx, m.StorageKey, 512)
	if err != nil {
		return err
	}
	detected := DetectMIME(head)
	info, allowed := mimeInfo[detected]
	if !allowed || !sameMediaType(m.MimeType, detected) {
		return s.quarantine(r, m, detected, "media_type_mismatch")
	}
	if obj.Size != m.SizeBytes {
		return s.quarantine(r, m, detected, "size_mismatch")
	}
	if obj.Size > s.maxBytes(info.kind) {
		return s.quarantine(r, m, detected, "file_too_large")
	}
	upd := store.MarkMediaUploadedParams{Kind: info.kind, MimeType: detected, SizeBytes: obj.Size, WorkspaceID: a.WorkspaceID, ID: m.ID}
	meta := map[string]any{"declared_mime": m.MimeType, "detected_mime": detected}
	var dup *store.MediaAsset
	mimeType, size, cleaned := detected, obj.Size, false
	if info.kind != "video" {
		// Images are small enough (≤ MEDIA_MAX_IMAGE_MB) to hash and inspect inline, so duplicates are reported now.
		rc, err := s.Store.Get(ctx, m.StorageKey)
		if err != nil {
			return err
		}
		data, err := io.ReadAll(io.LimitReader(rc, s.Cfg.MaxImageBytes+1))
		_ = rc.Close()
		if err != nil {
			return err
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return s.quarantine(r, m, detected, "image_unreadable")
		}
		if int64(cfg.Width)*int64(cfg.Height) > s.Cfg.MaxImagePixels {
			return s.quarantine(r, m, detected, "image_too_many_pixels")
		}
		sum := sha256.Sum256(data)
		upd.Sha256 = sum[:]
		wd, ht := int32(cfg.Width), int32(cfg.Height) //nolint:gosec // G115: bounded by MaxImagePixels above
		upd.Width, upd.Height = &wd, &ht
		if d, err := s.q().FindDuplicateMedia(ctx, store.FindDuplicateMediaParams{BrandID: m.BrandID, Sha256: upd.Sha256, ID: m.ID}); err == nil {
			dup = &d
			upd.DuplicateOf = &d.ID
		} else if !db.IsNotFound(err) {
			return err
		}
		// Personal metadata goes before the file can be seen by anybody. The duplicate check above compares what was
		// uploaded.
		out, err := s.cleanPicture(ctx, data, detected)
		if err != nil {
			if ctx.Err() != nil {
				return err
			}
			return s.quarantine(r, m, detected, "image_unreadable")
		}
		if !bytes.Equal(out.data, data) {
			if out.turned {
				if cfg, _, err = image.DecodeConfig(bytes.NewReader(out.data)); err != nil {
					return err
				}
				wd, ht = int32(cfg.Width), int32(cfg.Height) //nolint:gosec // G115: the same pixels as before
			}
			key := m.StorageKey
			if out.mime != detected {
				key = cleanedKey(m.StorageKey, out.mime)
				defer func() {
					if !kept {
						_ = s.Store.Delete(context.WithoutCancel(ctx), key)
					}
				}()
			}
			if err := s.Store.Put(ctx, key, bytes.NewReader(out.data), int64(len(out.data)), out.mime); err != nil {
				return err
			}
			if key != m.StorageKey && m.StorageKey != uploaded {
				_ = s.Store.Delete(context.WithoutCancel(ctx), m.StorageKey)
			}
			m.StorageKey, mimeType, size = key, out.mime, int64(len(out.data))
		}
		cleaned = true
		upd.MimeType, upd.SizeBytes = mimeType, size
	}
	upd.Metadata, _ = json.Marshal(meta)
	var out store.MediaAsset
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		var err error
		out, err = q.MarkMediaUploaded(ctx, upd)
		if db.IsNotFound(err) {
			return httpx.Conflict("media_not_uploading", "this upload was already completed")
		}
		if err != nil {
			return err
		}
		if m.StorageKey != uploaded {
			if err := q.SetMediaStorageKey(ctx, store.SetMediaStorageKeyParams{ID: m.ID, StorageKey: m.StorageKey}); err != nil {
				return err
			}
			out.StorageKey = m.StorageKey
		}
		if cleaned {
			if _, err := q.MediaSetCleaned(ctx, store.MediaSetCleanedParams{ID: m.ID, OldKey: out.StorageKey, StorageKey: out.StorageKey, MimeType: mimeType,
				SizeBytes: size, Width: upd.Width, Height: upd.Height}); err != nil {
				return err
			}
			now := s.now()
			out.MetadataCleanedAt = &now
		}
		if _, err := outbox.Enqueue(ctx, q, &a.WorkspaceID, TopicProcess, ProcessPayload{AssetID: m.ID}, time.Time{}); err != nil {
			return err
		}
		md := map[string]any{"mime_type": detected, "size_bytes": obj.Size}
		if dup != nil {
			md["duplicate_of"] = dup.ID.String()
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &m.BrandID, Action: "media.upload_complete", TargetType: "media_asset",
			TargetID: m.ID.String(), Metadata: md})
	})
	if err != nil {
		return err
	}
	if m.StorageKey != uploaded {
		kept = true
		_ = s.Store.Delete(ctx, uploaded)
	}
	httpx.Data(w, http.StatusOK, map[string]any{"asset": s.toDTO(ctx, out, 0), "duplicate": dupDTO(dup)})
	return nil
}

// DuplicateDTO tells the client the same file already exists in the brand library (a warning, not a block).
type DuplicateDTO struct {
	ID           uuid.UUID `json:"id"`
	OriginalName string    `json:"original_name"`
	// The text is issueCodes[code] in the web dictionary.
	Code   string         `json:"code"`
	Params map[string]any `json:"params,omitempty"`
}

func dupDTO(d *store.MediaAsset) *DuplicateDTO {
	if d == nil {
		return nil
	}
	return &DuplicateDTO{ID: d.ID, OriginalName: d.OriginalName, Code: "duplicate_media", Params: map[string]any{"name": d.OriginalName}}
}

func (s *Service) duplicateInfo(r *http.Request, m store.MediaAsset) *DuplicateDTO {
	if m.DuplicateOf == nil {
		return nil
	}
	d, err := s.q().GetMediaAsset(r.Context(), store.GetMediaAssetParams{WorkspaceID: m.WorkspaceID, ID: *m.DuplicateOf})
	if err != nil {
		return nil
	}
	return dupDTO(&d)
}

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) error {
	ttl, err := s.urlTTL(r)
	if err != nil {
		return err
	}
	m, err := s.loadAsset(r, s.q())
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, s.toDTO(r.Context(), m, ttl))
	return nil
}

func (s *Service) handleList(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	qs := r.URL.Query()
	v := httpx.Validation{}
	arg := store.ListMediaAssetsParams{WorkspaceID: a.WorkspaceID, BrandIds: a.BrandFilter(), RowLimit: 51}
	limit := 50
	if s := qs.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		v.Check(err == nil && n >= 1 && n <= 200, "limit", "must be 1-200")
		if err == nil && n >= 1 && n <= 200 {
			limit = n
			arg.RowLimit = int32(n + 1) //nolint:gosec // G115: 1-200
		}
	}
	parseID := func(name string) *uuid.UUID {
		if s := qs.Get(name); s != "" {
			id, err := uuid.Parse(s)
			if err != nil {
				v.Add(name, "invalid id")
				return nil
			}
			return &id
		}
		return nil
	}
	arg.BrandID, arg.FolderID, arg.CursorID = parseID("brand_id"), parseID("folder_id"), parseID("cursor")
	if arg.BrandID != nil && !a.CanAccessBrand(*arg.BrandID) {
		return httpx.NotFound("brand not found")
	}
	if k := qs.Get("kind"); k != "" {
		v.Check(k == "image" || k == "video" || k == "gif", "kind", "must be image, video or gif")
		arg.Kind = &k
	}
	if t := strings.TrimPrefix(strings.TrimSpace(qs.Get("tag")), "#"); t != "" {
		arg.Tag = &t
	}
	if s := strings.TrimSpace(qs.Get("q")); s != "" {
		v.Check(utf8.RuneCountInString(s) <= 100, "q", "max 100 characters")
		s = strings.NewReplacer("%", "\\%", "_", "\\_").Replace(s)
		arg.Search = &s
	}
	if err := v.Err(); err != nil {
		return err
	}
	rows, err := s.q().ListMediaAssets(ctx, arg)
	if err != nil {
		return err
	}
	var next *string
	if len(rows) > limit {
		rows = rows[:limit]
		c := rows[len(rows)-1].ID.String()
		next = &c
	}
	out := make([]AssetDTO, 0, len(rows))
	for _, m := range rows {
		out = append(out, s.toDTO(ctx, m, 0))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"data": out, "next_cursor": next})
	return nil
}

type updateRequest struct {
	AltText  *string         `json:"alt_text"`
	Tags     *[]string       `json:"tags"`
	FolderID json.RawMessage `json:"folder_id"` // uuid, null (move to root) or absent (unchanged)
}

func (s *Service) handleUpdate(w http.ResponseWriter, r *http.Request) error {
	var req updateRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	var out store.MediaAsset
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		m, err := s.loadAsset(r, q)
		if err != nil {
			return err
		}
		v := httpx.Validation{}
		alt, tags, folder := m.AltText, m.Tags, m.FolderID
		if req.AltText != nil {
			alt = strings.TrimSpace(*req.AltText)
			v.Check(utf8.RuneCountInString(alt) <= 1000, "alt_text", "max 1000 characters")
		}
		if req.Tags != nil {
			tags = cleanTags(*req.Tags, v)
		}
		if len(req.FolderID) > 0 {
			if string(req.FolderID) == "null" {
				folder = nil
			} else {
				var id uuid.UUID
				if err := json.Unmarshal(req.FolderID, &id); err != nil {
					v.Add("folder_id", "must be a uuid or null")
				} else {
					folder = &id
					s.checkFolder(r, q, a.WorkspaceID, m.BrandID, folder, v)
				}
			}
		}
		if err := v.Err(); err != nil {
			return err
		}
		out, err = q.UpdateMediaAsset(ctx, store.UpdateMediaAssetParams{AltText: alt, Tags: tags, FolderID: folder, WorkspaceID: a.WorkspaceID, ID: m.ID})
		if err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &m.BrandID, Action: "media.update", TargetType: "media_asset", TargetID: m.ID.String(),
			Metadata: map[string]any{"alt_text": req.AltText != nil, "tags": req.Tags != nil, "folder": len(req.FolderID) > 0}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, s.toDTO(ctx, out, 0))
	return nil
}

func (s *Service) handleDelete(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		m, err := s.loadAsset(r, q)
		if err != nil {
			return err
		}
		n, err := q.SoftDeleteMediaAsset(ctx, store.SoftDeleteMediaAssetParams{WorkspaceID: a.WorkspaceID, ID: m.ID})
		if err != nil {
			return err
		}
		if n == 0 {
			e := httpx.Conflict("media_in_use", locales.English("errors.codes", "media_in_use", nil))
			return e
		}
		if err := audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &m.BrandID, Action: "media.delete", TargetType: "media_asset",
			TargetID: m.ID.String(), Metadata: map[string]any{"original_name": m.OriginalName}}); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

// UsageDTO is one post that used the asset.
type UsageDTO struct {
	PostID    uuid.UUID `json:"post_id"`
	Title     string    `json:"title"`
	Status    string    `json:"status"`
	VersionNo int32     `json:"version_no"`
}

func (s *Service) handleUsage(w http.ResponseWriter, r *http.Request) error {
	q := s.q()
	m, err := s.loadAsset(r, q)
	if err != nil {
		return err
	}
	rows, err := q.MediaUsage(r.Context(), m.ID)
	if err != nil {
		return err
	}
	out := make([]UsageDTO, 0, len(rows))
	for _, u := range rows {
		out = append(out, UsageDTO{PostID: u.PostID, Title: u.Title, Status: u.Status, VersionNo: u.VersionNo})
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}
