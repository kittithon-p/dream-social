// Package storage abstracts object storage for the media library: a local filesystem driver for development and an
// S3-compatible driver (AWS S3, Cloudflare R2, MinIO). Objects are private; reads go through short-lived signed URLs.
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Driver names stored in media_assets.storage_driver.
const (
	DriverLocal = "local"
	DriverS3    = "s3"
	DriverR2    = "r2"
)

// ErrNotFound is returned when an object does not exist.
var ErrNotFound = errors.New("storage: object not found")

// Object describes a stored object.
type Object struct {
	Key         string
	Size        int64
	ContentType string
}

// Storage is implemented by every driver. Keys are slash-separated relative paths produced by Key.
type Storage interface {
	// Driver returns "local", "s3" or "r2"; Bucket the bucket (or local root label) recorded with each asset.
	Driver() string
	Bucket() string
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	// ReadHead returns at most n bytes from the start of the object (magic-byte sniffing without a full download).
	ReadHead(ctx context.Context, key string, n int64) ([]byte, error)
	Stat(ctx context.Context, key string) (Object, error)
	Delete(ctx context.Context, key string) error
	// Copy duplicates an object inside the store.
	Copy(ctx context.Context, src, dst string) error
	// PresignGet returns a URL that reads the object until ttl elapses.
	PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)
	// PresignPut returns a URL (and headers the client must send) that uploads exactly size bytes of contentType.
	PresignPut(ctx context.Context, key, contentType string, size int64, ttl time.Duration) (string, map[string]string, error)
}

// Purposes map to the bucket layout (master prompt §6.8).
var purposeDirs = map[string]string{"poster": "posters", "reel": "reels", "image": "images", "video": "videos", "thumbnail": "thumbnails"}

// Key builds "<purpose>s/YYYY-MM/<uuid>.<ext>" with the month taken in loc (the brand time zone).
func Key(purpose string, at time.Time, loc *time.Location, id uuid.UUID, ext string) (string, error) {
	dir, ok := purposeDirs[purpose]
	if !ok {
		return "", fmt.Errorf("storage: unknown purpose %q", purpose)
	}
	if loc == nil {
		loc = time.UTC
	}
	ext = strings.TrimPrefix(strings.ToLower(ext), ".")
	if ext == "" || strings.ContainsAny(ext, "/\\. ") {
		return "", fmt.Errorf("storage: invalid extension %q", ext)
	}
	return dir + "/" + at.In(loc).Format("2006-01") + "/" + id.String() + "." + ext, nil
}

// VariantKey derives a derivative key under thumbnails/, e.g. thumbnails/2026-12/<uuid>-1080x1350.jpg.
func VariantKey(originalKey, variant, ext string) string {
	parts := strings.Split(originalKey, "/")
	month := "unknown"
	if len(parts) >= 3 {
		month = parts[len(parts)-2]
	}
	base := strings.TrimSuffix(path.Base(originalKey), path.Ext(originalKey))
	return "thumbnails/" + month + "/" + base + "-" + variant + "." + ext
}

// Uploads are written under IncomingPrefix, the only place an upload URL can write to. A checked file is copied to a
// key that no URL was ever signed for, so it cannot be replaced after its check.
const IncomingPrefix = "incoming/"

// ValidKey rejects keys that could escape the storage root or confuse URL handling.
func ValidKey(key string) bool {
	if key == "" || len(key) > 512 || strings.HasPrefix(key, "/") || strings.Contains(key, "\\") || strings.ContainsAny(key, "?#%") {
		return false
	}
	for _, seg := range strings.Split(key, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	for _, r := range key {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}
