package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif" // register decoders for image.Decode
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/storage"
	"github.com/kittithon-p/dream-social/internal/store"
)

// ProcessPayload is the media.process outbox payload.
type ProcessPayload struct {
	AssetID uuid.UUID `json:"asset_id"`
}

// Preset is a resized variant (cover crop, JPEG). Sources smaller than the preset are cropped to the preset's aspect
// ratio without upscaling.
type Preset struct {
	Name          string
	Width, Height int
}

// Presets are the sizes from master prompt §6.8.
var Presets = []Preset{{"1080x1350", 1080, 1350}, {"1080x1080", 1080, 1080}, {"1080x1920", 1080, 1920}, {"1600x900", 1600, 900}}

// ThumbnailMax is the longest side of the "thumbnail" variant.
const ThumbnailMax = 400

// HandleProcessEvent is the outbox handler for TopicProcess. It is idempotent: assets that are not in "processing"
// are skipped, and derivative keys are deterministic so a retry overwrites the same objects.
func (s *Service) HandleProcessEvent(ctx context.Context, ev store.OutboxEvent) error {
	var p ProcessPayload
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return fmt.Errorf("media: bad payload: %w", err)
	}
	return s.Process(ctx, p.AssetID)
}

// Process generates derivatives for one asset and marks it ready (or failed).
func (s *Service) Process(ctx context.Context, assetID uuid.UUID) error {
	q := s.q()
	m, err := q.GetMediaAssetByID(ctx, assetID)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if m.Status != "processing" {
		return nil
	}
	// Before anything else reads the file: the metadata goes. A file that cannot be taken apart fails here.
	// Where a transcoder does the video work it also does the cleaning: queueing needs no temporary file.
	if cleaned, err := s.cleanBeforeProcessing(ctx, m); err != nil {
		var perm *permanentError
		if !errors.As(err, &perm) {
			return err
		}
		msg := perm.Error()
		return q.SetMediaProcessed(ctx, store.SetMediaProcessedParams{ID: m.ID, Status: "failed", ProcessingError: &msg, Width: m.Width, Height: m.Height,
			DurationMs: m.DurationMs, DuplicateOf: m.DuplicateOf, Metadata: m.Metadata, Variants: m.Variants})
	} else {
		m = cleaned
	}
	meta := map[string]any{}
	_ = json.Unmarshal(m.Metadata, &meta)
	var res processResult
	if m.Kind == "video" {
		if v, _ := meta["video"].(map[string]any); v["status"] == videoQueued {
			return nil // the conversion task has it
		}
		res, err = s.processVideo(ctx, m)
	} else {
		res, err = s.processImage(ctx, m)
	}
	upd := store.SetMediaProcessedParams{ID: m.ID, Status: "ready", Width: m.Width, Height: m.Height, DurationMs: m.DurationMs, DuplicateOf: m.DuplicateOf}
	if err != nil {
		var perm *permanentError
		if !errors.As(err, &perm) {
			return err // transient (storage/network): retried by the outbox
		}
		msg := perm.Error()
		upd.Status, upd.ProcessingError = "failed", &msg
	}
	if res.convert && upd.Status == "ready" {
		upd.Status = "processing"
	}
	if res.width > 0 {
		w, h := int32(res.width), int32(res.height) //nolint:gosec // G115: image/video dimensions
		upd.Width, upd.Height = &w, &h
	}
	if res.durationMs > 0 {
		d := int32(min(res.durationMs, 1<<31-1)) //nolint:gosec // G115: clamped
		upd.DurationMs = &d
	}
	if res.duplicateOf != nil {
		upd.DuplicateOf = res.duplicateOf
	}
	for k, v := range res.meta {
		meta[k] = v
	}
	upd.Metadata, _ = json.Marshal(meta)
	if res.variants == nil {
		res.variants = map[string]Variant{}
	}
	upd.Variants, _ = json.Marshal(res.variants)
	if err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		if len(res.sha) > 0 && len(m.Sha256) == 0 {
			if err := q.SetMediaHash(ctx, store.SetMediaHashParams{ID: m.ID, Sha256: res.sha, DuplicateOf: upd.DuplicateOf}); err != nil {
				return err
			}
		}
		if err := q.SetMediaProcessed(ctx, upd); err != nil {
			return err
		}
		if upd.Status != "processing" {
			return nil
		}
		_, err := outbox.Enqueue(ctx, q, &m.WorkspaceID, TopicTranscode, ProcessPayload{AssetID: m.ID}, time.Time{})
		return err
	}); err != nil {
		return err
	}
	s.Log.InfoContext(ctx, "media processed", "asset_id", m.ID, "status", upd.Status, "variants", len(res.variants))
	return nil
}

type processResult struct {
	width, height, durationMs int
	variants                  map[string]Variant
	meta                      map[string]any
	sha                       []byte
	duplicateOf               *uuid.UUID
	convert                   bool // leave the asset processing and queue it for the transcoder
	info                      VideoInfo
}

// permanentError marks failures a retry cannot fix (corrupt file).
type permanentError struct{ msg string }

func (e *permanentError) Error() string { return e.msg }

// Permanent tells other packages that trying again cannot help.
func (e *permanentError) Permanent() bool { return true }

func (s *Service) processImage(ctx context.Context, m store.MediaAsset) (result processResult, failure error) {
	// One picture at a time in this process, from reading the file to the last variant: see imagemem.go.
	select {
	case s.imageSlot <- struct{}{}:
		defer func() { <-s.imageSlot }()
	case <-ctx.Done():
		return processResult{}, ctx.Err()
	}
	if s.decoding != nil {
		defer s.decoding()()
	}
	rc, err := s.Store.Get(ctx, m.StorageKey)
	if err != nil {
		return processResult{}, err
	}
	data, err := io.ReadAll(io.LimitReader(rc, s.Cfg.MaxImageBytes+1))
	_ = rc.Close()
	if err != nil {
		return processResult{}, err
	}
	res := processResult{meta: map[string]any{}}
	if len(m.Sha256) == 0 {
		sum := sha256.Sum256(data)
		res.sha = sum[:]
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || int64(cfg.Width)*int64(cfg.Height) > s.Cfg.MaxImagePixels {
		return res, &permanentError{"image cannot be decoded or is too large"}
	}
	takeBack, err := s.countImageAttempt(ctx, m, &res)
	if err != nil {
		return res, err
	}
	defer func() {
		var perm *permanentError
		if failure != nil && !errors.As(failure, &perm) {
			takeBack()
		}
	}()
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return res, &permanentError{"image cannot be decoded: " + err.Error()}
	}
	res.width, res.height = img.Bounds().Dx(), img.Bounds().Dy()
	presets := Presets
	if m.Kind == "gif" {
		presets = nil // animated GIFs keep their animation; only a still thumbnail is generated
	}
	res.variants, err = s.renderVariants(ctx, m.StorageKey, shrink(img), presets)
	return res, err
}

func (s *Service) renderVariants(ctx context.Context, key string, img image.Image, presets []Preset) (map[string]Variant, error) {
	out := map[string]Variant{}
	put := func(name string, dst image.Image) error {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 85}); err != nil {
			return err
		}
		vk := storage.VariantKey(key, name, "jpg")
		if err := s.Store.Put(ctx, vk, bytes.NewReader(buf.Bytes()), int64(buf.Len()), "image/jpeg"); err != nil {
			return err
		}
		out[name] = Variant{Key: vk, Width: dst.Bounds().Dx(), Height: dst.Bounds().Dy(), MimeType: "image/jpeg", SizeBytes: buf.Len()}
		return nil
	}
	if err := put("thumbnail", Thumbnail(img, ThumbnailMax)); err != nil {
		return nil, err
	}
	for _, p := range presets {
		if err := put(p.Name, Cover(img, p.Width, p.Height)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Thumbnail scales img to fit within max×max (never upscaling) on a white background.
func Thumbnail(img image.Image, maxSide int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > maxSide || h > maxSide {
		if w >= h {
			w, h = maxSide, max(1, h*maxSide/w)
		} else {
			w, h = max(1, w*maxSide/h), maxSide
		}
	}
	return scale(img, b, w, h)
}

// Cover crops img to the aspect ratio of tw×th around its centre and scales it to tw×th, or to the largest size of
// that aspect the source supports without upscaling.
func Cover(img image.Image, tw, th int) image.Image {
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()
	cw, ch := sw, sh
	if sw*th > sh*tw { // source is wider than the target: crop width
		cw = max(1, sh*tw/th)
	} else {
		ch = max(1, sw*th/tw)
	}
	x0, y0 := b.Min.X+(sw-cw)/2, b.Min.Y+(sh-ch)/2
	crop := image.Rect(x0, y0, x0+cw, y0+ch)
	ow, oh := tw, th
	if cw < tw { // no upscaling
		ow, oh = cw, max(1, cw*th/tw)
	}
	return scale(img, crop, ow, oh)
}

func scale(src image.Image, sr image.Rectangle, w, h int) image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, sr, draw.Over, nil)
	return dst
}

// errTempFile marks a server that cannot write the temporary copy a video is inspected from.
const errTempFile = "the server cannot write temporary files, so the video could not be inspected (check the TMPDIR of the worker)"

func (s *Service) processVideo(ctx context.Context, m store.MediaAsset) (processResult, error) {
	res := processResult{meta: map[string]any{"video_processor": s.Video.Name()}}
	// Read from the file itself first: it works without ffprobe, which overrides it where it runs.
	if info, ok, err := s.objectInfo(ctx, m.StorageKey); err != nil {
		return res, err
	} else if ok {
		res.width, res.height, res.durationMs = info.Width, info.Height, info.DurationMs
	}
	// Without local ffmpeg work to do, nothing is written to disk: containers run read-only.
	_, noTools := s.Video.(Noop)
	local := !noTools && !s.Cfg.Transcoding
	var tmp string
	if local {
		// One video at a time: this bounds the temp space to MEDIA_MAX_VIDEO_MB.
		select {
		case s.slot <- struct{}{}:
			defer func() { <-s.slot }()
		case <-ctx.Done():
			return res, ctx.Err()
		}
		dir, err := os.MkdirTemp("", tempPrefix+"*")
		if err != nil {
			s.Log.ErrorContext(ctx, "cannot create a temp directory", "err", err)
			return res, &permanentError{errTempFile}
		}
		defer func() { _ = os.RemoveAll(dir) }()
		tmp = filepath.Join(dir, "in.mp4")
		if err := s.download(ctx, m.StorageKey, tmp); err != nil {
			var disk *os.PathError
			if errors.As(err, &disk) && disk.Op == "write" {
				s.Log.ErrorContext(ctx, "cannot write a temp file", "err", err)
				return res, &permanentError{errTempFile}
			}
			return res, err
		}
	}
	if len(m.Sha256) == 0 {
		var err error
		if res.sha, err = s.hashObject(ctx, m.StorageKey); err != nil {
			return res, err
		}
		if d, err := s.q().FindDuplicateMedia(ctx, store.FindDuplicateMediaParams{BrandID: m.BrandID, Sha256: res.sha, ID: m.ID}); err == nil {
			res.duplicateOf = &d.ID
		} else if !db.IsNotFound(err) {
			return res, err
		}
	}
	if noTools && !s.Cfg.Transcoding {
		res.meta["ffprobe"] = "unavailable"
		res.meta["video"] = state(videoUnconverted, "ffmpeg_missing", nil)
		return res, nil
	}
	if s.Cfg.Transcoding {
		// The transcoder has ffmpeg and its own memory limit; this process does not open the file.
		res.meta["video"], res.convert = state(videoQueued, "", nil), true
		return res, nil
	}
	plan, err := s.analyse(ctx, m.StorageKey, tmp, &res)
	if err != nil || plan == nil {
		return res, err
	}
	res.meta["video"] = state(videoUnconverted, "transcoding_disabled", plan)
	return res, nil
}

// analyse probes a downloaded video and renders its poster into res. It returns the plan when the video needs work
// that may be done; nil means res already says how it ended.
func (s *Service) analyse(ctx context.Context, key, file string, res *processResult) (*Plan, error) {
	info, err := s.Video.Probe(ctx, file)
	switch {
	case errors.Is(err, ErrProbeUnavailable):
		res.meta["ffprobe"] = "unavailable"
		res.meta["video"] = state(videoUnconverted, "ffmpeg_missing", nil)
		return nil, nil
	case errors.Is(err, errInterrupted):
		return nil, err
	case err != nil:
		res.meta["video"] = state(videoFailed, "unreadable", nil)
		return nil, &permanentError{videoMessages["unreadable"]}
	}
	res.meta["ffprobe"] = info
	res.info, res.width, res.height, res.durationMs = info, info.Width, info.Height, info.DurationMs
	plan := PlanFor(info)
	if info.TooLarge() {
		// Not even a poster: the point of the limit is not to decode this file.
		res.meta["video"] = state(videoUnconverted, "too_large", &plan)
		if plan.Action == ActionNone {
			res.meta["video"] = state(videoOK, "", nil)
		}
		return nil, nil
	}
	if err := s.poster(ctx, key, file, res); err != nil {
		return nil, err
	}
	if plan.Action == ActionNone {
		res.meta["video"] = state(videoOK, "", nil)
		return nil, nil
	}
	return &plan, nil
}

// poster stores a still frame and its thumbnail; a video without one is still usable.
func (s *Service) poster(ctx context.Context, key, file string, res *processResult) error {
	frame, err := s.Video.Thumbnail(ctx, file)
	if errors.Is(err, errInterrupted) {
		return err
	}
	if err != nil {
		return nil //nolint:nilerr // no poster
	}
	img, _, err := image.Decode(bytes.NewReader(frame))
	if err != nil {
		return nil //nolint:nilerr // no poster
	}
	if res.variants, err = s.renderVariants(ctx, key, img, nil); err != nil {
		return err
	}
	vk := storage.VariantKey(key, "poster", "jpg")
	if err := s.Store.Put(ctx, vk, bytes.NewReader(frame), int64(len(frame)), "image/jpeg"); err != nil {
		return err
	}
	res.variants["poster"] = Variant{Key: vk, Width: img.Bounds().Dx(), Height: img.Bounds().Dy(), MimeType: "image/jpeg", SizeBytes: len(frame)}
	return nil
}

func (s *Service) hashObject(ctx context.Context, key string) ([]byte, error) {
	rc, err := s.Store.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	h := sha256.New()
	_, err = io.Copy(h, io.LimitReader(rc, s.Cfg.MaxVideoBytes+1))
	return h.Sum(nil), err
}
