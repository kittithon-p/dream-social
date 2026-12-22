// Package media implements the brand media library: direct-to-storage uploads with presigned URLs, magic-byte
// validation, size limits, SHA-256 duplicate detection, thumbnails and resized variants (worker, outbox topic
// media.process), folders, tags, search and usage history. Every asset belongs to exactly one brand.
package media

import (
	"cmp"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/config"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
	"github.com/kittithon-p/dream-social/internal/platform/storage"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace"
)

// TopicProcess is the outbox topic whose handler generates thumbnails/variants and probes videos.
const TopicProcess = "media.process"

// Config holds the media limits (from config.MediaConfig).
type Config struct {
	MaxImageBytes  int64         // default 20 MiB
	MaxVideoBytes  int64         // default 1 GiB
	URLTTL         time.Duration // default signed GET lifetime (MEDIA_URL_TTL, default 6h)
	UploadTTL      time.Duration // presigned PUT lifetime, default 15m
	MaxImagePixels int64         // decompression-bomb guard, default 40 MP
	// DeletedRetention is how long the files of deleted media are kept (MEDIA_DELETED_RETENTION); 0 means 168h.
	DeletedRetention time.Duration
	// Transcoding queues videos for the transcoder (VIDEO_TRANSCODING). Off: videos are only inspected.
	Transcoding bool
}

func (c *Config) defaults() {
	if c.MaxImageBytes <= 0 {
		c.MaxImageBytes = 20 << 20
	}
	if c.MaxVideoBytes <= 0 {
		c.MaxVideoBytes = 1 << 30
	}
	if c.URLTTL <= 0 {
		c.URLTTL = 6 * time.Hour
	}
	if c.UploadTTL <= 0 {
		c.UploadTTL = 15 * time.Minute
	}
	if c.MaxImagePixels <= 0 {
		c.MaxImagePixels = defaultMaxImagePixels
	}
}

// ConfigFrom maps the application config.
func ConfigFrom(c config.MediaConfig) Config {
	return Config{MaxImageBytes: c.MaxImageBytes, MaxVideoBytes: c.MaxVideoBytes, URLTTL: c.URLTTL, Transcoding: c.Transcoding, DeletedRetention: c.DeletedRetention}
}

// Service holds dependencies of the media API and worker handler.
type Service struct {
	Pool  *pgxpool.Pool
	Store storage.Storage
	Cfg   Config
	Video VideoProcessor
	Log   *slog.Logger
	// Plans holds the limits of a hosted installation; nil (the normal case) allows everything.
	Plans *plans.Guard
	now   func() time.Time
	// Fetcher downloads imported pictures; nil uses the protected defaults. Tests set it.
	Fetcher *safehttp.Client
	slot    chan struct{} // held while converting
	// imageSlot is held while a picture is decoded; decoding is a test hook called while it is held.
	imageSlot chan struct{}
	decoding  func() (done func())
}

// New builds the service. video may be nil (NewVideoProcessor() picks ffmpeg when installed, else a no-op).
func New(pool *pgxpool.Pool, st storage.Storage, cfg Config, video VideoProcessor, log *slog.Logger) *Service {
	cfg.defaults()
	if video == nil {
		video = NewVideoProcessor()
	}
	cleanTemp()
	if log == nil {
		log = slog.Default()
	}
	return &Service{Pool: pool, Store: st, Cfg: cfg, Video: video, Log: log, now: time.Now, slot: make(chan struct{}, 1), imageSlot: make(chan struct{}, 1)}
}

// OpenStorage builds the configured driver. publicBaseURL is the origin browsers use to reach /api (APP_URL) and
// signingKey signs local URLs (derive it with storage.DeriveSigningKey from the active encryption key or
// MEDIA_SIGNING_KEY).
func OpenStorage(ctx context.Context, c config.MediaConfig, publicBaseURL string, signingKey []byte) (storage.Storage, error) {
	switch c.Driver {
	case "", storage.DriverLocal:
		return storage.NewLocal(c.LocalDir, publicBaseURL, signingKey)
	case storage.DriverS3, storage.DriverR2:
		return storage.NewS3(ctx, storage.S3Config{Bucket: c.Bucket, Region: c.Region, Endpoint: c.Endpoint, AccessKeyID: c.AccessKeyID,
			SecretAccessKey: c.SecretKey, ForcePathStyle: c.ForcePathStyle})
	}
	return nil, fmt.Errorf("media: unknown MEDIA_DRIVER %q", c.Driver)
}

func (s *Service) q() *store.Queries { return store.New(s.Pool) }

// Routes mounts the workspace-scoped media routes (caller mounts under /api/v1/workspaces/{workspaceID} after
// workspace.Resolve).
func (s *Service) Routes(r chi.Router) {
	r.With(workspace.Require(rbac.PermMediaRead)).Get("/media", httpx.Handle(s.handleList))
	r.With(workspace.Require(rbac.PermMediaManage)).Post("/media/uploads", httpx.Handle(s.handleCreateUpload))
	r.With(workspace.Require(rbac.PermMediaRead)).Get("/media/{mediaID}", httpx.Handle(s.handleGet))
	r.With(workspace.Require(rbac.PermMediaManage)).Patch("/media/{mediaID}", httpx.Handle(s.handleUpdate))
	r.With(workspace.Require(rbac.PermMediaManage)).Delete("/media/{mediaID}", httpx.Handle(s.handleDelete))
	r.With(workspace.Require(rbac.PermMediaManage)).Post("/media/{mediaID}/complete", httpx.Handle(s.handleComplete))
	r.With(workspace.Require(rbac.PermMediaRead)).Get("/media/{mediaID}/usage", httpx.Handle(s.handleUsage))
	r.With(workspace.Require(rbac.PermMediaRead)).Get("/media-folders", httpx.Handle(s.handleListFolders))
	r.With(workspace.Require(rbac.PermMediaManage)).Post("/media-folders", httpx.Handle(s.handleCreateFolder))
	r.With(workspace.Require(rbac.PermMediaManage)).Patch("/media-folders/{folderID}", httpx.Handle(s.handleUpdateFolder))
	r.With(workspace.Require(rbac.PermMediaManage)).Delete("/media-folders/{folderID}", httpx.Handle(s.handleDeleteFolder))
}

// FileRoutes mounts GET/PUT /api/v1/media-files/{token} (absolute path) on the ROOT router, outside the /api/v1
// sub-router: these URLs are fetched by browsers and social platforms without a session or CSRF header, and the HMAC
// token in the URL is the only credential. With S3 the routes exist (so the route tree and OpenAPI stay identical)
// but answer 404, because S3 serves presigned URLs itself.
func (s *Service) FileRoutes(r chi.Router) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, httpx.NotFound("signed local URLs are not used with this storage driver"))
	})
	if l, ok := s.Store.(*storage.Local); ok {
		h = l.ServeHTTP
	}
	r.Get("/api/v1/media-files/{token}", h)
	r.Put("/api/v1/media-files/{token}", h)
}

// FileHandler returns the local signed-URL handler, or nil for S3.
func (s *Service) FileHandler() http.Handler {
	if l, ok := s.Store.(*storage.Local); ok {
		return l
	}
	return nil
}

// RegisterHandlers adds the media outbox handlers (call from internal/jobs).
func (s *Service) RegisterHandlers(m map[string]outbox.Handler) {
	m[TopicClean] = s.handleCleanEvent
	m[TopicProcess] = s.HandleProcessEvent
	m[TopicTranscode] = s.HandleTranscodeEvent
}

// SignedURL returns a GET URL for a stored object (publishing engine: providers that pull media by URL).
func (s *Service) SignedURL(ctx context.Context, storageKey string, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		ttl = s.Cfg.URLTTL
	}
	return s.Store.PresignGet(ctx, storageKey, ttl)
}

// Open streams a stored object (publishing engine: providers that need the bytes).
func (s *Service) Open(ctx context.Context, storageKey string) (io.ReadCloser, error) {
	return s.Store.Get(ctx, storageKey)
}

// Variant is one derivative stored under thumbnails/.
type Variant struct {
	Key       string `json:"key"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	MimeType  string `json:"mime_type"`
	SizeBytes int    `json:"size_bytes"`
	URL       string `json:"url,omitempty"`
}

// AssetDTO is the API view of a media asset. URLs are signed and expire at url_expires_at.
type AssetDTO struct {
	ID              uuid.UUID          `json:"id"`
	BrandID         uuid.UUID          `json:"brand_id"`
	FolderID        *uuid.UUID         `json:"folder_id"`
	Kind            string             `json:"kind"`
	Purpose         string             `json:"purpose"`
	Status          string             `json:"status"`
	StorageDriver   string             `json:"storage_driver"`
	StorageKey      string             `json:"storage_key"`
	OriginalName    string             `json:"original_name"`
	MimeType        string             `json:"mime_type"`
	SizeBytes       int64              `json:"size_bytes"`
	Width           *int32             `json:"width"`
	Height          *int32             `json:"height"`
	DurationMs      *int32             `json:"duration_ms"`
	SHA256          string             `json:"sha256"`
	DuplicateOf     *uuid.UUID         `json:"duplicate_of"`
	AltText         string             `json:"alt_text"`
	Tags            []string           `json:"tags"`
	Metadata        json.RawMessage    `json:"metadata"`
	Variants        map[string]Variant `json:"variants"`
	ProcessingError *string            `json:"processing_error"`
	// Warning is a code about the installation, such as "transcoder_not_responding".
	Warning string `json:"warning,omitempty"`
	// PurgeAfterHours is how long after deleting the files are removed for good.
	PurgeAfterHours int        `json:"purge_after_hours"`
	URL             *string    `json:"url"`
	ThumbnailURL    *string    `json:"thumbnail_url"`
	URLExpiresAt    *time.Time `json:"url_expires_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

func (s *Service) toDTO(ctx context.Context, a store.MediaAsset, ttl time.Duration) AssetDTO {
	dto := AssetDTO{ID: a.ID, BrandID: a.BrandID, FolderID: a.FolderID, Kind: a.Kind, Purpose: a.Purpose, Status: a.Status, StorageDriver: a.StorageDriver,
		StorageKey: a.StorageKey, OriginalName: a.OriginalName, MimeType: a.MimeType, SizeBytes: a.SizeBytes, Width: a.Width, Height: a.Height,
		DurationMs: a.DurationMs, DuplicateOf: a.DuplicateOf, AltText: a.AltText, Tags: a.Tags, Metadata: a.Metadata, ProcessingError: a.ProcessingError, Warning: s.warning(ctx, a), PurgeAfterHours: int(cmp.Or(s.Cfg.DeletedRetention, DefaultDeletedRetention).Hours()),
		CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt, Variants: map[string]Variant{}}
	if len(a.Sha256) > 0 {
		dto.SHA256 = hex.EncodeToString(a.Sha256)
	}
	if dto.Tags == nil {
		dto.Tags = []string{}
	}
	_ = json.Unmarshal(a.Variants, &dto.Variants)
	if a.Status != "ready" && a.Status != "processing" {
		return dto
	}
	if ttl <= 0 {
		ttl = s.Cfg.URLTTL
	}
	exp := s.now().Add(ttl).UTC().Truncate(time.Second)
	// A file is shown to nobody while it still carries metadata.
	if u, err := s.Store.PresignGet(ctx, a.StorageKey, ttl); err == nil && a.MetadataCleanedAt != nil {
		dto.URL, dto.URLExpiresAt = &u, &exp
	}
	for name, v := range dto.Variants {
		if u, err := s.Store.PresignGet(ctx, v.Key, ttl); err == nil {
			v.URL = u
			dto.Variants[name] = v
			if name == "thumbnail" {
				dto.ThumbnailURL = &u
			}
		}
	}
	return dto
}

// allowed content types and their kind/extension.
var mimeInfo = map[string]struct{ kind, ext string }{
	"image/jpeg":      {"image", "jpg"},
	"image/png":       {"image", "png"},
	"image/webp":      {"image", "webp"},
	"image/gif":       {"gif", "gif"},
	"video/mp4":       {"video", "mp4"},
	"video/quicktime": {"video", "mov"},
}

func normalizeMIME(ct string) string {
	ct = strings.ToLower(strings.TrimSpace(ct))
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = strings.TrimSpace(ct[:i])
	}
	if ct == "image/jpg" || ct == "image/pjpeg" {
		return "image/jpeg"
	}
	return ct
}

// sameMediaType reports whether a detected type satisfies the declared one (mp4 and mov share the ISO container).
func sameMediaType(declared, detected string) bool {
	if declared == detected {
		return true
	}
	isVideo := func(s string) bool { return s == "video/mp4" || s == "video/quicktime" }
	return isVideo(declared) && isVideo(detected)
}

func (s *Service) maxBytes(kind string) int64 {
	if kind == "video" {
		return s.Cfg.MaxVideoBytes
	}
	return s.Cfg.MaxImageBytes
}
