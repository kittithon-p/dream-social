package media

import (
	"context"
	"encoding/json"
	"image"
	"math"

	"golang.org/x/image/draw"

	"github.com/kittithon-p/dream-social/internal/store"
)

// Decoding is what costs memory: a 40 megapixel picture, which can be a very small file, takes 160 MB as 8-bit RGBA
// and up to three times that in the worst formats. One is decoded at a time, so that the worst case of this process
// does not grow with WORKER_CONCURRENCY or the number of uploads.
const (
	defaultMaxImagePixels = 40_000_000
	// workingPixels is what the variants are made from; the largest preset is 2 megapixels.
	workingPixels    = 12_000_000
	maxImageAttempts = 3
)

// countImageAttempt records that this process is about to decode m and gives up after maxImageAttempts: a picture that
// kills the worker must not be tried for ever. Only a killed process should leave its mark, so the caller runs the
// returned function when processing comes back with an ordinary error (storage that is down for a moment).
func (s *Service) countImageAttempt(ctx context.Context, m store.MediaAsset, res *processResult) (takeBack func(), err error) {
	meta := map[string]any{}
	_ = json.Unmarshal(m.Metadata, &meta)
	n, _ := meta["image_attempts"].(float64)
	if n >= maxImageAttempts {
		s.Log.ErrorContext(ctx, "image processing given up", "asset_id", m.ID, "attempts", int(n))
		return nil, &permanentError{"image cannot be decoded or is too large"}
	}
	record := func(ctx context.Context, n float64) error {
		meta["image_attempts"] = n
		raw, err := json.Marshal(meta)
		if err != nil {
			return err
		}
		_, err = s.q().MediaRecordAttempt(ctx, store.MediaRecordAttemptParams{Metadata: raw, ID: m.ID})
		return err
	}
	res.meta["image_attempts"] = n + 1
	return func() {
		if err := record(context.WithoutCancel(ctx), n); err != nil {
			s.Log.WarnContext(ctx, "cannot take back an image attempt", "asset_id", m.ID, "err", err)
		}
	}, record(ctx, n+1)
}

// shrink returns img, or a copy of about workingPixels when it is larger. The high-quality scaler needs a buffer that
// grows with the height of its source, so large pictures are first reduced with one that needs none.
func shrink(img image.Image) image.Image {
	b := img.Bounds()
	pixels := float64(b.Dx()) * float64(b.Dy())
	if pixels <= workingPixels {
		return img
	}
	f := math.Sqrt(workingPixels / pixels)
	dst := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(b.Dx())*f)), max(1, int(float64(b.Dy())*f))))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst
}
