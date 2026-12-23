package media

// Width, height and length of an MP4 or MOV file, read from its own boxes: without ffprobe a video would otherwise
// go out with no shape (platforms then crop it) and escape the length and format checks.

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/platform/storage"
	"github.com/kittithon-p/dream-social/internal/store"
)

type boxInfo struct {
	Width, Height, DurationMs int // as displayed: a phone video stored sideways is already turned
}

// readBoxInfo reads the file as a stream up to its movie box, wherever that is, without a temp file.
func readBoxInfo(r io.Reader) (boxInfo, bool) {
	var h [16]byte
	for range maxBoxes {
		if _, err := io.ReadFull(r, h[:8]); err != nil {
			return boxInfo{}, false
		}
		n, head := uint64(binary.BigEndian.Uint32(h[:4])), uint64(8)
		if n == 1 {
			if _, err := io.ReadFull(r, h[8:]); err != nil {
				return boxInfo{}, false
			}
			n, head = binary.BigEndian.Uint64(h[8:]), 16
		}
		if string(h[4:8]) == "moov" {
			if n != 0 && (n < head || n-head > maxMoov) {
				return boxInfo{}, false
			}
			limit := uint64(maxMoov)
			if n != 0 {
				limit = n - head
			}
			moov, err := io.ReadAll(io.LimitReader(r, int64(limit))) //nolint:gosec // G115: at most maxMoov
			if err != nil {
				return boxInfo{}, false
			}
			return parseMoov(moov)
		}
		if n < head || n-head > 1<<40 {
			return boxInfo{}, false
		}
		if _, err := io.CopyN(io.Discard, r, int64(n-head)); err != nil { //nolint:gosec // G115: checked above
			return boxInfo{}, false
		}
	}
	return boxInfo{}, false
}

// boxes calls fn with the type and body of each box in b.
func boxes(b []byte, fn func(kind string, body []byte)) {
	for n := 0; len(b) >= 8 && n < maxBoxes; n++ {
		size := uint64(binary.BigEndian.Uint32(b[:4]))
		head := uint64(8)
		if size == 1 && len(b) >= 16 {
			size, head = binary.BigEndian.Uint64(b[8:16]), 16
		}
		if size == 0 {
			size = uint64(len(b))
		}
		if size < head || size > uint64(len(b)) {
			return
		}
		fn(string(b[4:8]), b[head:size])
		b = b[size:]
	}
}

// child is the body of the first box along a path below b; nil when there is none.
func child(b []byte, path ...string) []byte {
	for _, want := range path {
		var found []byte
		boxes(b, func(kind string, body []byte) {
			if kind == want && found == nil {
				found = body
			}
		})
		if found == nil {
			return nil
		}
		b = found
	}
	return b
}

func parseMoov(moov []byte) (boxInfo, bool) {
	var out boxInfo
	if h := child(moov, "mvhd"); len(h) >= 20 {
		scale, length := uint64(binary.BigEndian.Uint32(h[12:])), uint64(binary.BigEndian.Uint32(h[16:]))
		if h[0] == 1 && len(h) >= 32 {
			scale, length = uint64(binary.BigEndian.Uint32(h[20:])), binary.BigEndian.Uint64(h[24:])
		}
		// Unknown lengths are all ones; anything beyond a day is not believed.
		if scale > 0 && length/scale < 86_400 {
			out.DurationMs = int(length * 1000 / scale) //nolint:gosec // G115: less than a day
		}
	}
	boxes(moov, func(kind string, trak []byte) {
		if kind != "trak" || out.Width > 0 {
			return
		}
		if hdlr := child(trak, "mdia", "hdlr"); len(hdlr) < 12 || string(hdlr[8:12]) != "vide" {
			return
		}
		out.Width, out.Height = trackSize(trak)
	})
	return out, out.Width > 0 && out.Height > 0
}

// trackSize is the presentation size of a picture track, turned as its matrix says.
func trackSize(trak []byte) (int, int) {
	var w, h int
	turned := false
	if t := child(trak, "tkhd"); len(t) >= 84 {
		matrix := 40
		if t[0] == 1 {
			matrix = 52
		}
		if len(t) >= matrix+44 {
			fixed := func(at int) int32 { return int32(binary.BigEndian.Uint32(t[at:])) } //nolint:gosec // G115: signed 16.16
			abs := func(v int32) int64 { return max(int64(v), -int64(v)) }
			turned = abs(fixed(matrix+4)) > abs(fixed(matrix))
			w, h = int(binary.BigEndian.Uint32(t[matrix+36:])>>16), int(binary.BigEndian.Uint32(t[matrix+40:])>>16)
		}
	}
	if w == 0 || h == 0 {
		// The size of the coded picture, from the first sample description.
		if d := child(trak, "mdia", "minf", "stbl", "stsd"); len(d) >= 44 {
			w, h = int(binary.BigEndian.Uint16(d[40:])), int(binary.BigEndian.Uint16(d[42:]))
		}
	}
	if turned {
		w, h = h, w
	}
	return w, h
}

// objectInfo reads the boxes of a stored video.
func (s *Service) objectInfo(ctx context.Context, key string) (boxInfo, bool, error) {
	rc, err := s.Store.Get(ctx, key)
	if err != nil {
		return boxInfo{}, false, err
	}
	defer func() { _ = rc.Close() }()
	info, ok := readBoxInfo(io.LimitReader(rc, s.Cfg.MaxVideoBytes+1))
	return info, ok, nil
}

// DescribeVideo fills in the shape and length of a video uploaded without them, and returns the asset as it is then.
// A file that does not say is marked so that it is not read again.
func (s *Service) DescribeVideo(ctx context.Context, assetID uuid.UUID) (store.MediaAsset, error) {
	m, err := s.q().GetMediaAssetByID(ctx, assetID)
	if err != nil || m.Kind != "video" || m.Width != nil {
		return m, err
	}
	var meta map[string]any
	if json.Unmarshal(m.Metadata, &meta) == nil && meta["video_boxes"] != nil {
		return m, nil
	}
	info, ok, err := s.objectInfo(ctx, m.StorageKey)
	// A file that is gone is marked as read too, or the newest of them would be asked about for ever and older videos
	// never.
	if errors.Is(err, storage.ErrNotFound) {
		ok, err = false, nil
	}
	if err != nil {
		return m, err
	}
	arg := store.SetMediaVideoInfoParams{ID: m.ID, StorageKey: m.StorageKey, Readable: ok}
	if ok {
		w, h := int32(info.Width), int32(info.Height) //nolint:gosec // G115: 16 bit each
		arg.Width, arg.Height = &w, &h
		if info.DurationMs > 0 {
			d := int32(info.DurationMs) //nolint:gosec // G115: less than a day
			arg.DurationMs = &d
		}
	}
	if err := s.q().SetMediaVideoInfo(ctx, arg); err != nil {
		return m, err
	}
	return s.q().GetMediaAssetByID(ctx, assetID)
}

// DescribeVideos (scheduler job "media_describe") catches up on videos uploaded before this was read.
func (s *Service) DescribeVideos(ctx context.Context) error {
	ids, err := s.q().ListUndescribedVideos(ctx, 20)
	if err != nil {
		return err
	}
	var failed error
	for _, id := range ids {
		if _, err := s.DescribeVideo(ctx, id); err != nil {
			failed = errors.Join(failed, err) // one unreadable object must not stop the others
		}
	}
	return failed
}
