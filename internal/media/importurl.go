package media

// Pictures that come from an address rather than an upload, such as the picture of an article. They pass the same
// checks as an upload: the address may not lead inside the network, the content must be a picture of a kind the
// library takes, size and pixel limits apply, and personal metadata is removed before the file is stored.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
	"github.com/kittithon-p/dream-social/internal/platform/storage"
	"github.com/kittithon-p/dream-social/internal/store"
)

const importTimeout = 30 * time.Second

// ImportImage downloads a picture into the library of a brand and returns it ready for use. A picture the brand
// already has (the same bytes) is returned instead of a second copy.
func (s *Service) ImportImage(ctx context.Context, workspaceID, brandID uuid.UUID, rawURL, altText string) (store.MediaAsset, error) {
	var none store.MediaAsset
	fetcher := s.Fetcher
	if fetcher == nil {
		fetcher = safehttp.New(safehttp.Options{MaxBodyBytes: s.Cfg.MaxImageBytes, Timeout: importTimeout})
	}
	res, err := fetcher.Get(ctx, rawURL)
	if err != nil {
		return none, fmt.Errorf("media: cannot download the picture: %w", err)
	}
	switch {
	case res.StatusCode != http.StatusOK:
		return none, fmt.Errorf("media: cannot download the picture: status %d", res.StatusCode)
	case res.Truncated || int64(len(res.Body)) > s.Cfg.MaxImageBytes:
		return none, errors.New("media: the picture is larger than the upload limit")
	}
	mime := DetectMIME(res.Body[:min(len(res.Body), 512)])
	info, ok := mimeInfo[mime]
	if !ok || info.kind == "video" {
		return none, errors.New("media: the address does not lead to a JPEG, PNG, WebP or GIF picture")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(res.Body))
	if err != nil || int64(cfg.Width)*int64(cfg.Height) > s.Cfg.MaxImagePixels {
		return none, errors.New("media: the picture cannot be read or has too many pixels")
	}
	sum := sha256.Sum256(res.Body)
	// The same picture already in the library: nothing is stored twice.
	if d, err := s.q().FindDuplicateMedia(ctx, store.FindDuplicateMediaParams{BrandID: brandID, Sha256: sum[:], ID: uuid.Nil}); err == nil {
		if (d.Status == "ready" || d.Status == "processing") && d.DeletedAt == nil {
			return d, nil
		}
	} else if !db.IsNotFound(err) {
		return none, err
	}
	out, err := s.cleanPicture(ctx, res.Body, mime, true)
	if err != nil {
		return none, fmt.Errorf("media: cannot read the picture: %w", err)
	}
	if cfg, _, err = image.DecodeConfig(bytes.NewReader(out.data)); err != nil {
		return none, err
	}
	brand, err := s.q().GetBrand(ctx, store.GetBrandParams{WorkspaceID: workspaceID, ID: brandID})
	if err != nil {
		return none, err
	}
	loc, err := time.LoadLocation(brand.Timezone)
	if err != nil {
		loc = time.UTC
	}
	ext := strings.TrimPrefix(cleanExtension[out.mime], ".")
	key, err := storage.Key("image", s.now(), loc, uuid.Must(uuid.NewV7()), ext)
	if err != nil {
		return none, err
	}
	if err := s.Store.Put(ctx, key, bytes.NewReader(out.data), int64(len(out.data)), out.mime); err != nil {
		return none, err
	}
	name := "picture." + ext
	if u, err := url.Parse(res.FinalURL.String()); err == nil && path.Base(u.Path) != "/" && path.Base(u.Path) != "." {
		name = clipName(path.Base(u.Path))
	}
	var asset store.MediaAsset
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		if err := s.Plans.Check(ctx, q, workspaceID, plans.Storage, float64(len(out.data))); err != nil {
			return err
		}
		var err error
		asset, err = q.CreateMediaAsset(ctx, store.CreateMediaAssetParams{WorkspaceID: workspaceID, BrandID: brandID, Kind: info.kind, Purpose: "image", Status: "processing",
			StorageDriver: s.Store.Driver(), Bucket: s.Store.Bucket(), StorageKey: key, OriginalName: name, MimeType: out.mime, SizeBytes: int64(len(out.data)),
			AltText: clipName(altText), Tags: []string{"article"}, Metadata: json.RawMessage(`{"imported":true}`)})
		if err != nil {
			return err
		}
		w, h := int32(cfg.Width), int32(cfg.Height) //nolint:gosec // G115: bounded by MaxImagePixels
		if err := q.SetMediaHash(ctx, store.SetMediaHashParams{ID: asset.ID, Sha256: sum[:]}); err != nil {
			return err
		}
		if _, err := q.MediaSetCleaned(ctx, store.MediaSetCleanedParams{ID: asset.ID, OldKey: key, StorageKey: key, MimeType: out.mime, SizeBytes: asset.SizeBytes,
			Width: &w, Height: &h, ExtraStale: []string{}}); err != nil {
			return err
		}
		// Queued with the row, so that the picture is finished even if the step below fails.
		if _, err := outbox.Enqueue(ctx, q, &workspaceID, TopicProcess, ProcessPayload{AssetID: asset.ID}, time.Time{}); err != nil {
			return err
		}
		return audit.Record(ctx, q, "media import", audit.Entry{WorkspaceID: &workspaceID, BrandID: &brandID, Action: "media.import", TargetType: "media_asset",
			TargetID: asset.ID.String(), Metadata: map[string]any{"host": res.FinalURL.Host, "size_bytes": asset.SizeBytes}})
	})
	if err != nil {
		_ = s.Store.Delete(context.WithoutCancel(ctx), key)
		return none, err
	}
	// Thumbnail and sizes at once: the draft that waits for this picture is checked against its measurements.
	if err := s.Process(ctx, asset.ID); err != nil {
		s.Log.WarnContext(ctx, "an imported picture will be processed by the worker", "asset_id", asset.ID, "err", err)
	}
	return s.q().GetMediaAssetByID(ctx, asset.ID)
}

func clipName(s string) string {
	s = strings.ToValidUTF8(strings.TrimSpace(s), "")
	if r := []rune(s); len(r) > 200 {
		return string(r[:200])
	}
	return s
}
