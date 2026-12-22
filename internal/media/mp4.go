package media

// Just enough of the ISO base media format to see what ffprobe does not report.

import (
	"encoding/binary"
	"io"
	"os"
)

const maxMoov = 32 << 20

type mp4Layout struct {
	FastStart bool // moov comes before the media data
	EditList  bool
}

// readLayout scans the top level boxes of an MP4 or MOV file.
func readLayout(path string) (mp4Layout, error) {
	var out mp4Layout
	f, err := os.Open(path) //nolint:gosec // G304: our own temp file
	if err != nil {
		return out, err
	}
	defer func() { _ = f.Close() }()
	var off int64
	sawData := false
	for range 1000 {
		var h [16]byte
		if _, err := f.ReadAt(h[:8], off); err != nil {
			return out, nil //nolint:nilerr // end of file
		}
		size, header := int64(binary.BigEndian.Uint32(h[:4])), int64(8)
		if size == 1 {
			if _, err := f.ReadAt(h[8:], off+8); err != nil {
				return out, nil //nolint:nilerr // truncated
			}
			size, header = int64(binary.BigEndian.Uint64(h[8:])), 16 //nolint:gosec // G115: checked below
		}
		switch string(h[4:8]) {
		case "mdat":
			sawData = true
		case "moov":
			out.FastStart = !sawData
			if n := size - header; n > 0 && n <= maxMoov {
				buf := make([]byte, n)
				if _, err := io.ReadFull(io.NewSectionReader(f, off+header, n), buf); err == nil {
					out.EditList = hasBox(buf, 0)
				}
			}
			return out, nil
		}
		if size < header || off+size < off {
			return out, nil
		}
		off += size
	}
	return out, nil
}

// hasBox looks for an edit list inside moov (moov > trak > edts > elst).
func hasBox(b []byte, depth int) bool {
	for len(b) >= 8 && depth < 4 {
		size := int(binary.BigEndian.Uint32(b[:4]))
		if size < 8 || size > len(b) {
			return false
		}
		switch string(b[4:8]) {
		case "elst":
			return true
		case "trak", "edts":
			if hasBox(b[8:size], depth+1) {
				return true
			}
		}
		b = b[size:]
	}
	return false
}
