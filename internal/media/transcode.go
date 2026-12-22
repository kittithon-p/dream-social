package media

// Conversion of videos in the background (outbox topic media.transcode). The converted file becomes the asset while
// it is still "processing", so nothing can have published the original; the original stays in storage.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/store"
)

// TopicTranscode converts one video. Its tasks run long: give the topic its own queue and worker.
const TopicTranscode = outbox.TopicMediaTranscode

const (
	maxAttempts  = 4
	maxTaskTime  = 28 * time.Minute
	tempPrefix   = "ds-media-"
	staleTempAge = 2 * time.Hour
)

// Video states recorded in metadata.video.status.
const (
	videoOK          = "ok"          // nothing had to change
	videoQueued      = "queued"      // waiting for conversion
	videoConverted   = "converted"   // the asset is the converted file; metadata.original describes the upload
	videoUnconverted = "unconverted" // kept as uploaded although some platforms may refuse it
	videoFailed      = "failed"
)

// videoMessages are the English texts of the reason codes.
var videoMessages = map[string]string{
	"transcoding_disabled": "Video conversion is turned off, so this file is kept as uploaded and some platforms may refuse it.",
	"ffmpeg_missing":       "ffmpeg is not installed, so this video was not checked or converted. Some platforms may refuse it.",
	"converter_limited":    "This server cannot convert HDR video. The file is kept as uploaded and some platforms may refuse it.",
	"too_large":            "This video is too large or too long to convert. The file is kept as uploaded and some platforms may refuse it.",
	"no_disk_space":        "The server ran out of disk space, so the video was not converted. Free up space, then upload it again.",
	"conversion_failed":    "The video could not be converted. The file is kept as uploaded and some platforms may refuse it.",
	"unreadable":           "The video cannot be read. It may be damaged.",
}

// VideoState is metadata.video.
type VideoState struct {
	Status  string `json:"status"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
	Plan    *Plan  `json:"plan,omitempty"`
	// Attempts counts conversions started.
	Attempts int `json:"attempts,omitempty"`
	// DiskSince is when a conversion first found the disk full.
	DiskSince *time.Time `json:"disk_since,omitempty"`
}

func state(status, reason string, p *Plan) VideoState {
	return VideoState{Status: status, Reason: reason, Message: videoMessages[reason], Plan: p}
}

// Original describes the upload a converted asset was made from.
type Original struct {
	StorageKey string `json:"storage_key"`
	MimeType   string `json:"mime_type"`
	SizeBytes  int64  `json:"size_bytes"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
}

// cleanTemp removes what a killed process left behind.
func cleanTemp() {
	dirs, _ := filepath.Glob(filepath.Join(os.TempDir(), tempPrefix+"*"))
	for _, d := range dirs {
		if st, err := os.Stat(d); err == nil && time.Since(st.ModTime()) > staleTempAge {
			_ = os.RemoveAll(d)
		}
	}
}

func freeBytes(dir string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return uint64(st.Bavail) * uint64(st.Bsize), nil //nolint:gosec,unconvert // the field types differ between platforms
}

// download copies an object into a file.
func (s *Service) download(ctx context.Context, key, to string) error {
	rc, err := s.Store.Get(ctx, key)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	f, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // G304: inside our temp directory
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if _, err := io.Copy(f, io.LimitReader(rc, s.Cfg.MaxVideoBytes+1)); err != nil {
		return err
	}
	return f.Close()
}

// HandleTranscodeEvent is the outbox handler of TopicTranscode. It is idempotent.
func (s *Service) HandleTranscodeEvent(ctx context.Context, ev store.OutboxEvent) error {
	var p ProcessPayload
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return fmt.Errorf("media: bad payload: %w", err)
	}
	m, err := s.q().GetMediaAssetByID(ctx, p.AssetID)
	if db.IsNotFound(err) || (err == nil && (m.Status != "processing" || m.DeletedAt != nil)) {
		return nil
	}
	if err != nil {
		return err
	}
	// One conversion at a time in this process, however many tasks the queue hands out.
	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-ctx.Done():
		return ctx.Err()
	}
	meta := map[string]any{}
	_ = json.Unmarshal(m.Metadata, &meta)
	// Attempts are counted on the asset: the outbox counts dispatches, not the retries of one dispatch, and a crash
	// never reaches the code after the conversion.
	attempt := 1
	var shortSince *time.Time // when conversion first found the disk full
	if v, ok := meta["video"].(map[string]any); ok {
		if at, ok := v["disk_since"].(string); ok {
			if t, err := time.Parse(time.RFC3339, at); err == nil {
				shortSince = &t
			}
		}
		if n, ok := v["attempts"].(float64); ok {
			attempt = int(n) + 1
		}
	}
	giveUp := func() error {
		return s.settleVideo(context.WithoutCancel(ctx), m, meta, &processResult{}, state(videoUnconverted, "conversion_failed", nil))
	}
	if attempt > maxAttempts {
		s.Log.ErrorContext(ctx, "video conversion given up", "asset_id", m.ID, "attempts", attempt-1)
		return giveUp()
	}
	meta["video"] = VideoState{Status: videoQueued, Attempts: attempt, DiskSince: shortSince}
	raw, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	if n, err := s.q().MediaRecordAttempt(ctx, store.MediaRecordAttemptParams{Metadata: raw, ID: m.ID}); err != nil || n == 0 {
		return err
	}
	err = s.transcode(ctx, m, meta)
	if errors.Is(err, errNoDiskSpace) {
		return s.waitForDisk(ctx, m, meta, attempt-1, shortSince, err)
	}
	if err != nil && attempt >= maxAttempts {
		// Stop retrying: an asset must not stay "processing" for ever.
		s.Log.ErrorContext(ctx, "video conversion given up", "asset_id", m.ID, "err", err)
		return giveUp()
	}
	return err
}

// diskPatience is how long conversions wait for disk space. The retries of the queue span longer than this, so an
// asset does not stay "processing" for ever.
const diskPatience = 15 * time.Minute

var errNoDiskSpace = errors.New("media: not enough disk space to convert")

// waitForDisk handles a full temporary disk. That is not the file's fault, so it does not use up one of its conversion
// attempts; only a shortage that lasts ends with the file kept as uploaded and a reason that says what happened.
func (s *Service) waitForDisk(ctx context.Context, m store.MediaAsset, meta map[string]any, attempts int, since *time.Time, cause error) error {
	now := s.now().UTC()
	if since == nil {
		since = &now
	}
	if now.Sub(*since) >= diskPatience {
		s.Log.ErrorContext(ctx, "video conversion given up: free disk space on the transcoder, then upload the video again", "asset_id", m.ID, "err", cause)
		return s.settleVideo(context.WithoutCancel(ctx), m, meta, &processResult{}, state(videoUnconverted, "no_disk_space", nil))
	}
	meta["video"] = VideoState{Status: videoQueued, Attempts: attempts, DiskSince: since}
	raw, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	if _, err := s.q().MediaRecordAttempt(context.WithoutCancel(ctx), store.MediaRecordAttemptParams{Metadata: raw, ID: m.ID}); err != nil {
		return err
	}
	return cause
}

// settleVideo ends the processing of an asset without a rendition, keeping what was learned in res.
func (s *Service) settleVideo(ctx context.Context, m store.MediaAsset, meta map[string]any, res *processResult, st VideoState) error {
	for k, v := range res.meta {
		meta[k] = v
	}
	meta["video"] = st
	raw, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	arg := store.MediaFinishProcessingParams{ID: m.ID, Status: "ready", Metadata: raw, Variants: variantsJSON(res.variants)}
	if res.width > 0 {
		w, h, d := int32(res.width), int32(res.height), int32(min(res.durationMs, 1<<31-1)) //nolint:gosec // G115: clamped
		arg.Width, arg.Height, arg.DurationMs = &w, &h, &d
	}
	if st.Status == videoFailed {
		arg.Status, arg.ProcessingError = "failed", &st.Message
	}
	_, err = s.q().MediaFinishProcessing(ctx, arg)
	return err
}

func variantsJSON(v map[string]Variant) []byte {
	if v == nil {
		v = map[string]Variant{}
	}
	raw, _ := json.Marshal(v)
	return raw
}

// transcode does everything that needs ffmpeg for one video: probe, poster and, where needed, conversion.
func (s *Service) transcode(ctx context.Context, m store.MediaAsset, meta map[string]any) error {
	dir, err := os.MkdirTemp("", tempPrefix+"*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	need := uint64(max(m.SizeBytes, 0))*3 + 100<<20
	if free, err := freeBytes(dir); err == nil && free < need {
		return fmt.Errorf("%w (%d MB free, %d MB needed)", errNoDiskSpace, free>>20, need>>20)
	}
	// There is room again: a later shortage is a new one and gets the same patience.
	if v, ok := meta["video"].(VideoState); ok && v.DiskSince != nil {
		v.DiskSince = nil
		meta["video"] = v
		raw, err := json.Marshal(meta)
		if err != nil {
			return err
		}
		if _, err := s.q().MediaRecordAttempt(ctx, store.MediaRecordAttemptParams{Metadata: raw, ID: m.ID}); err != nil {
			return err
		}
	}
	in, out := filepath.Join(dir, "in.mp4"), filepath.Join(dir, "out.mp4")
	if err := s.download(ctx, m.StorageKey, in); err != nil {
		if errors.Is(err, syscall.ENOSPC) {
			return fmt.Errorf("%w: %w", errNoDiskSpace, err)
		}
		return err
	}
	if m.MetadataCleanedAt == nil {
		up := cleanParams(m)
		err := s.cleanCopy(ctx, &up, in)
		var bad *permanentError
		switch {
		case errors.As(err, &bad):
			// Not a file that can be taken apart: the probe below says so, and uncleaned it is never published.
			s.Log.WarnContext(ctx, "video metadata cannot be removed", "asset_id", m.ID, "err", err)
		case err != nil:
			return err
		default:
			if m, err = s.saveCleaned(ctx, up); err != nil {
				return err
			}
		}
	}
	res := processResult{meta: map[string]any{"video_processor": s.Video.Name()}}
	plan, err := s.analyse(ctx, m.StorageKey, in, &res)
	var perm *permanentError
	if errors.As(err, &perm) {
		return s.settleVideo(ctx, m, meta, &res, state(videoFailed, "unreadable", nil))
	}
	if err != nil {
		return err
	}
	if plan == nil {
		st, _ := res.meta["video"].(VideoState)
		return s.settleVideo(ctx, m, meta, &res, st)
	}
	if !s.Video.CanConvert(*plan) {
		return s.settleVideo(ctx, m, meta, &res, state(videoUnconverted, "converter_limited", plan))
	}
	src := res.info
	limit := min(5*time.Minute+time.Duration(src.DurationMs)*10*time.Millisecond, maxTaskTime)
	cctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	if err := s.Video.Convert(cctx, in, out, *plan); err != nil {
		// ffmpeg only reports that it failed or was cut off; a disk that is full now explains it. Checked first: running
		// out of space during the conversion also reads as an interruption.
		if free, ferr := freeBytes(dir); ferr == nil && free < 1<<20 {
			return fmt.Errorf("%w: %w", errNoDiskSpace, err)
		}
		if errors.Is(err, errInterrupted) || cctx.Err() != nil {
			return err
		}
		s.Log.WarnContext(ctx, "video conversion failed", "asset_id", m.ID, "err", err)
		return s.settleVideo(ctx, m, meta, &res, state(videoUnconverted, "conversion_failed", plan))
	}
	got, err := s.Video.Probe(ctx, out)
	if errors.Is(err, errInterrupted) {
		return err
	}
	why := "unreadable output"
	if err == nil {
		why = verify(src, got, *plan)
	}
	if why != "" {
		s.Log.WarnContext(ctx, "converted video refused", "asset_id", m.ID, "problem", why)
		return s.settleVideo(ctx, m, meta, &res, state(videoUnconverted, "conversion_failed", plan))
	}
	return s.swap(ctx, m, meta, &res, out, got, *plan)
}

// swap stores the rendition under a new key and makes it the asset.
func (s *Service) swap(ctx context.Context, m store.MediaAsset, meta map[string]any, res *processResult, file string, info VideoInfo, plan Plan) error {
	f, err := os.Open(file) //nolint:gosec // G304: inside our temp directory
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if st.Size() > s.Cfg.MaxVideoBytes {
		return s.settleVideo(ctx, m, meta, res, state(videoUnconverted, "too_large", &plan))
	}
	key := strings.TrimSuffix(m.StorageKey, path.Ext(m.StorageKey)) + "-" + uuid.NewString()[:8] + ".mp4"
	if err := s.Store.Put(ctx, key, f, st.Size(), "video/mp4"); err != nil {
		return err
	}
	original := Original{StorageKey: m.StorageKey, MimeType: m.MimeType, SizeBytes: m.SizeBytes}
	if m.Width != nil && m.Height != nil {
		original.Width, original.Height = int(*m.Width), int(*m.Height)
	}
	for k, v := range res.meta {
		meta[k] = v
	}
	meta["original"], meta["video"], meta["ffprobe"] = original, state(videoConverted, "", &plan), info
	raw, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	w, h, d := int32(info.Width), int32(info.Height), int32(info.DurationMs) //nolint:gosec // G115: bounded by the input limits
	n, err := s.q().MediaSwapRendition(ctx, store.MediaSwapRenditionParams{NewKey: key, MimeType: "video/mp4", SizeBytes: st.Size(), Width: &w, Height: &h,
		DurationMs: &d, Metadata: raw, Variants: variantsJSON(res.variants), ID: m.ID, OldKey: m.StorageKey})
	if err != nil || n == 0 {
		_ = s.Store.Delete(context.WithoutCancel(ctx), key)
		return err
	}
	s.Log.InfoContext(ctx, "video converted", "asset_id", m.ID, "action", plan.Action, "bytes", st.Size())
	return nil
}

// WarningNoTranscoder is set on a video that has been waiting while no conversion started anywhere: conversion is
// switched on but the transcoder is not running (docker compose --profile video).
const WarningNoTranscoder = "transcoder_not_responding"

const (
	queuedTooLong = 10 * time.Minute
	// idleLimit is longer than the longest conversion, so a busy transcoder is never reported as missing.
	idleLimit = 35 * time.Minute
)

func (s *Service) warning(ctx context.Context, a store.MediaAsset) string {
	if a.Kind != "video" || a.Status != "processing" || !s.Cfg.Transcoding || s.now().Sub(a.UpdatedAt) < queuedTooLong {
		return ""
	}
	var m struct {
		Video VideoState `json:"video"`
	}
	if json.Unmarshal(a.Metadata, &m) != nil || m.Video.Status != videoQueued {
		return ""
	}
	if active, err := s.q().MediaTranscoderActive(ctx, s.now().Add(-idleLimit)); err != nil || active {
		return ""
	}
	return WarningNoTranscoder
}
