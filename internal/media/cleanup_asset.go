package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/storage"
	"github.com/kittithon-p/dream-social/internal/store"
)

// TopicClean cleans an asset that was stored before metadata was removed on upload.
const TopicClean = "media.clean"

var cleanExtension = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp", "image/gif": ".gif"}

// cleanedKey is a key of its own beside key, with the extension of mime.
func cleanedKey(key, mime string) string {
	ext := cleanExtension[mime]
	if ext == "" {
		ext = path.Ext(key)
	}
	return strings.TrimSuffix(path.Dir(key), "/") + "/" + uuid.Must(uuid.NewV7()).String() + ext
}

// cleanPicture removes the metadata of a picture, one picture at a time (see imagemem.go). The api passes mayTurn
// false: it never decodes a picture.
func (s *Service) cleanPicture(ctx context.Context, data []byte, mime string, mayTurn bool) (cleanedImage, error) {
	select {
	case s.imageSlot <- struct{}{}:
		defer func() { <-s.imageSlot }()
	case <-ctx.Done():
		return cleanedImage{}, ctx.Err()
	}
	return cleanImage(data, mime, s.Cfg.MaxImageBytes, mayTurn)
}

// Clean makes sure the file of an asset carries no personal metadata and returns the asset as it then is. It does
// nothing when that was done before. Pictures and videos that cannot be taken apart are an error: they are not
// published as they are.
func (s *Service) Clean(ctx context.Context, assetID uuid.UUID) (store.MediaAsset, error) {
	m, err := s.q().GetMediaAssetByID(ctx, assetID)
	if err != nil || m.MetadataCleanedAt != nil || m.PurgedAt != nil || (m.Status != "ready" && m.Status != "processing") {
		return m, err
	}
	unlock, err := lockUpload(ctx, m.ID)
	if err != nil {
		return m, err
	}
	defer unlock()
	if m, err = s.q().GetMediaAssetByID(ctx, assetID); err != nil || m.MetadataCleanedAt != nil {
		return m, err
	}
	up := cleanParams(m)
	if m.Kind == "video" {
		err = s.cleanVideo(ctx, &up)
	} else {
		err = s.cleanStoredPicture(ctx, &up)
	}
	if errors.Is(err, storage.ErrNotFound) {
		// For example after restoring a backup that names files removed since: no later try can bring it back.
		return m, errFileGone
	}
	if err != nil {
		return m, err
	}
	return s.saveCleaned(ctx, up)
}

// saveCleaned records the cleaned file. The replaced one stays until the links to it have run out; the purge removes it.
func (s *Service) saveCleaned(ctx context.Context, up store.MediaSetCleanedParams) (store.MediaAsset, error) {
	var m store.MediaAsset
	n, err := s.q().MediaSetCleaned(ctx, up)
	if err != nil {
		return m, err
	}
	if n == 0 {
		if up.StorageKey != up.OldKey {
			_ = s.Store.Delete(context.WithoutCancel(ctx), up.StorageKey)
		}
		return m, fmt.Errorf("media: asset %s changed while it was cleaned", up.ID)
	}
	return s.q().GetMediaAssetByID(ctx, up.ID)
}

func cleanParams(m store.MediaAsset) store.MediaSetCleanedParams {
	up := store.MediaSetCleanedParams{ID: m.ID, OldKey: m.StorageKey, StorageKey: m.StorageKey, MimeType: m.MimeType, SizeBytes: m.SizeBytes, Width: m.Width, Height: m.Height,
		ExtraStale: []string{}}
	// The upload a video was converted from before the cleaning existed still has its metadata.
	var meta struct {
		Original *Original `json:"original"`
	}
	if json.Unmarshal(m.Metadata, &meta) == nil && meta.Original != nil && meta.Original.StorageKey != "" && meta.Original.StorageKey != m.StorageKey {
		up.ExtraStale = append(up.ExtraStale, meta.Original.StorageKey)
	}
	return up
}

func (s *Service) cleanStoredPicture(ctx context.Context, up *store.MediaSetCleanedParams) error {
	rc, err := s.Store.Get(ctx, up.OldKey)
	if err != nil {
		return err
	}
	data, err := io.ReadAll(io.LimitReader(rc, s.Cfg.MaxImageBytes+1))
	_ = rc.Close()
	if err != nil {
		return err
	}
	out, err := s.cleanPicture(ctx, data, up.MimeType, true)
	if err != nil {
		return &permanentError{"the metadata of this picture cannot be removed: " + err.Error()}
	}
	if bytes.Equal(out.data, data) {
		return nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(out.data))
	if err != nil {
		return &permanentError{"the cleaned picture cannot be read"}
	}
	w, h := int32(cfg.Width), int32(cfg.Height) //nolint:gosec // G115: bounded by MaxImagePixels
	if out.swaps {
		w, h = h, w // the picture keeps its tag and is shown turned
	}
	up.Width, up.Height, up.MimeType, up.SizeBytes = &w, &h, out.mime, int64(len(out.data))
	up.StorageKey = cleanedKey(up.OldKey, out.mime)
	return s.Store.Put(ctx, up.StorageKey, bytes.NewReader(out.data), up.SizeBytes, up.MimeType)
}

// cleanVideo works on a copy on disk.
func (s *Service) cleanVideo(ctx context.Context, up *store.MediaSetCleanedParams) error {
	// One video on disk at a time.
	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-ctx.Done():
		return ctx.Err()
	}
	dir, err := os.MkdirTemp("", tempPrefix+"*")
	if err != nil {
		s.Log.ErrorContext(ctx, "cannot create a temp directory", "err", err)
		return &permanentError{errTempFile}
	}
	defer func() { _ = os.RemoveAll(dir) }()
	tmp := filepath.Join(dir, "video")
	if err := s.download(ctx, up.OldKey, tmp); err != nil {
		return err
	}
	return s.cleanCopy(ctx, up, tmp)
}

// cleanCopy cleans the local copy of a video and stores it under a new key when something had to be removed.
func (s *Service) cleanCopy(ctx context.Context, up *store.MediaSetCleanedParams, file string) error {
	f, err := os.OpenFile(file, os.O_RDWR, 0o600) //nolint:gosec // G304: a file in our own temp directory
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	changed, err := cleanMP4(ctx, f, st.Size())
	if err != nil {
		return &permanentError{"the metadata of this video cannot be removed: " + err.Error()}
	}
	if !changed {
		return nil
	}
	up.StorageKey = cleanedKey(up.OldKey, up.MimeType)
	up.SizeBytes = st.Size()
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return s.Store.Put(ctx, up.StorageKey, f, up.SizeBytes, up.MimeType)
}

// errFileGone: the row names a file the storage does not have.
var errFileGone = &permanentError{"the file is gone"}

// handleCleanEvent is the outbox handler of TopicClean. One task works through files one after the other, so that
// cleaning never holds more than one of the worker's slots, however many files wait.
func (s *Service) handleCleanEvent(ctx context.Context, _ store.OutboxEvent) error {
	// Files that failed for a reason that may pass, since the last one that worked.
	var failed []uuid.UUID
	var last error
	worked := false
	giveBack := func() error {
		errs := []error{last}
		for _, id := range failed {
			errs = append(errs, s.q().MediaCleanGiveBack(context.WithoutCancel(ctx), id))
		}
		return errors.Join(errs...)
	}
	for started := time.Now(); time.Since(started) < cleanRun && ctx.Err() == nil; {
		rows, err := s.q().MediaClaimUncleaned(ctx, 1)
		if err != nil {
			last = err
			return giveBack()
		}
		if len(rows) == 0 {
			break
		}
		begun := time.Now()
		_, err = s.Clean(ctx, rows[0].ID)
		var bad *permanentError
		switch {
		case err == nil, db.IsNotFound(err):
			failed, worked = nil, true // storage works: what failed before keeps its attempt
		case errors.As(err, &bad) && (worked || !errors.Is(err, errFileGone)):
			// This file cannot be cleaned and stays unpublishable; the others go on.
			s.Log.ErrorContext(ctx, "media could not be cleaned and will not be published until it is", "asset_id", rows[0].ID, "err", err)
		default:
			s.Log.WarnContext(ctx, "media could not be cleaned yet", "asset_id", rows[0].ID, "err", err)
			last = err
			// A file that takes longer than a whole run is its own problem and keeps the attempt.
			if time.Since(begun) < cleanRun {
				failed = append(failed, rows[0].ID)
			}
			// Nothing but failures: storage or the database is in trouble, which says nothing about the files.
			if len(failed) >= cleanGiveUp {
				return giveBack()
			}
		}
	}
	if len(failed) > 0 {
		return giveBack()
	}
	return nil
}

// cleanGiveUp failures in a row end a cleaning task; it is tried again later.
const cleanGiveUp = 3

// cleanRun is how long one cleaning task goes on taking new files.
const cleanRun = 5 * time.Minute

// QueueCleaning queues one cleaning task when files still carry metadata and none is waiting or running. The
// scheduler calls it; files stored before an update are worked through this way.
func (s *Service) QueueCleaning(ctx context.Context) error {
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		if n, err := q.MediaCleanPending(ctx); err != nil || n > 0 {
			return err
		}
		if left, err := q.MediaUncleanedExists(ctx); err != nil || !left {
			return err
		}
		_, err := outbox.Enqueue(ctx, q, nil, TopicClean, struct{}{}, time.Time{})
		return err
	})
}

// cleanBeforeProcessing leaves videos to the transcoder where there is one: queueing needs no temporary file.
func (s *Service) cleanBeforeProcessing(ctx context.Context, m store.MediaAsset) (store.MediaAsset, error) {
	if m.Kind == "video" && s.Cfg.Transcoding {
		return m, nil
	}
	return s.Clean(ctx, m.ID)
}
