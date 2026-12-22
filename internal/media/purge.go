package media

// Deleting media removes the row from view at once; the files stay for MEDIA_DELETED_RETENTION and are then removed
// for good. Uploads that were never completed are cleared as well. Every step can be repeated after a crash: objects
// are deleted first (deleting a missing object is not an error) and the row is marked afterwards.

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"time"

	"github.com/kittithon-p/dream-social/internal/platform/storage"
	"github.com/kittithon-p/dream-social/internal/store"
)

// uploadKey is incoming/ followed by a key as storage.Key builds it, or a temp file of the local driver next to it.
var uploadKey = regexp.MustCompile(`^incoming/(posters|reels|images|videos|thumbnails)/\d{4}-\d{2}/(\.upload-[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.[a-z0-9]{2,5})$`)

const (
	// DefaultDeletedRetention is how long the files of deleted media are kept.
	DefaultDeletedRetention = 168 * time.Hour
	// abandonAfter is far beyond the life of an upload URL.
	abandonAfter = 24 * time.Hour
	purgeBatch   = 50
)

// objectKeys lists every object that belongs to an asset: the file, the upload it was converted from and its images.
func objectKeys(m store.MediaAsset) []string {
	keys := []string{m.StorageKey}
	var meta struct {
		Original *Original `json:"original"`
	}
	if json.Unmarshal(m.Metadata, &meta) == nil && meta.Original != nil {
		keys = append(keys, meta.Original.StorageKey)
	}
	var variants map[string]Variant
	if json.Unmarshal(m.Variants, &variants) == nil {
		for _, v := range variants {
			keys = append(keys, v.Key)
		}
	}
	keys = append(keys, m.StaleKeys...)
	slices.Sort(keys)
	return slices.DeleteFunc(slices.Compact(keys), func(k string) bool { return k == "" })
}

func (s *Service) deleteObjects(ctx context.Context, m store.MediaAsset) error {
	for _, key := range objectKeys(m) {
		if err := s.Store.Delete(ctx, key); err != nil && !errors.Is(err, storage.ErrNotFound) {
			return err
		}
	}
	return nil
}

// Purge removes one batch of each kind. The scheduler calls it every few minutes. An asset whose objects cannot be
// deleted stays unmarked and is tried again.
func (s *Service) Purge(ctx context.Context) error {
	q := s.q()
	retention := s.Cfg.DeletedRetention
	if retention <= 0 {
		retention = DefaultDeletedRetention
	}
	now := s.now()
	abandoned, err := q.MediaAbandonUploads(ctx, store.MediaAbandonUploadsParams{CreatedBefore: now.Add(-abandonAfter), StorageDriver: s.Store.Driver(),
		Bucket: s.Store.Bucket(), RowLimit: purgeBatch})
	if err != nil {
		return err
	}
	var errs []error
	remove := func(m store.MediaAsset) {
		if err := s.deleteObjects(ctx, m); err != nil {
			s.Log.WarnContext(ctx, "media files could not be removed", "asset_id", m.ID, "err", err)
			errs = append(errs, err)
			return
		}
		if err := q.MediaMarkPurged(ctx, m.ID); err != nil {
			errs = append(errs, err)
		}
	}
	for _, m := range abandoned {
		remove(m)
	}
	refused, err := q.MediaRefusedUploads(ctx, store.MediaRefusedUploadsParams{CreatedBefore: now.Add(-abandonAfter), StorageDriver: s.Store.Driver(),
		Bucket: s.Store.Bucket(), RowLimit: purgeBatch})
	if err != nil {
		return err
	}
	for _, m := range refused {
		remove(m)
	}
	before := now.Add(-retention)
	due, err := q.MediaPurgeCandidates(ctx, store.MediaPurgeCandidatesParams{DeletedBefore: &before, StorageDriver: s.Store.Driver(), Bucket: s.Store.Bucket(),
		RowLimit: purgeBatch})
	if err != nil {
		return err
	}
	for _, m := range due {
		remove(m)
	}
	errs = append(errs, s.purgeStale(ctx, now), s.purgeIncoming(ctx, now))
	return errors.Join(errs...)
}

// purgeIncoming removes objects under incoming/ that no upload in progress owns, for example one written again with a
// still valid URL after the upload was completed.
func (s *Service) purgeIncoming(ctx context.Context, now time.Time) error {
	lister, ok := s.Store.(storage.Lister)
	if !ok {
		return nil
	}
	keys, err := lister.List(ctx, storage.IncomingPrefix, now.Add(-abandonAfter), 10*purgeBatch)
	// The bucket may be shared: only keys of the exact shape of our uploads are ever touched.
	keys = slices.DeleteFunc(keys, func(k string) bool { return !uploadKey.MatchString(k) })
	if err != nil || len(keys) == 0 {
		return err
	}
	used, err := s.q().MediaKeysInUse(ctx, store.MediaKeysInUseParams{Bucket: s.Store.Bucket(), Keys: keys})
	if err != nil {
		return err
	}
	for _, k := range keys {
		if !slices.Contains(used, k) {
			if err := s.Store.Delete(ctx, k); err != nil && !errors.Is(err, storage.ErrNotFound) {
				return err
			}
		}
	}
	return nil
}

// purgeStale removes replaced files once no link signed for them can still be in use.
func (s *Service) purgeStale(ctx context.Context, now time.Time) error {
	before := now.Add(-s.Cfg.URLTTL)
	rows, err := s.q().MediaStale(ctx, store.MediaStaleParams{StaleBefore: &before, StorageDriver: s.Store.Driver(), Bucket: s.Store.Bucket(), RowLimit: purgeBatch})
	if err != nil {
		return err
	}
	var errs []error
rows:
	for _, m := range rows {
		for _, key := range m.StaleKeys {
			if key == m.StorageKey {
				continue
			}
			if err := s.Store.Delete(ctx, key); err != nil && !errors.Is(err, storage.ErrNotFound) {
				errs = append(errs, err)
				continue rows // still remembered, tried again
			}
		}
		errs = append(errs, s.q().MediaClearStale(ctx, store.MediaClearStaleParams{ID: m.ID, StaleKeys: m.StaleKeys}))
	}
	return errors.Join(errs...)
}
