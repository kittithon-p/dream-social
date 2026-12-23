package media

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func isoBox(kind string, parts ...[]byte) []byte {
	body := bytes.Join(parts, nil)
	out := binary.BigEndian.AppendUint32(nil, uint32(8+len(body))) //nolint:gosec // G115: test data
	return append(append(out, kind...), body...)
}

func be32(v ...uint32) (out []byte) {
	for _, x := range v {
		out = binary.BigEndian.AppendUint32(out, x)
	}
	return out
}

// movie builds the boxes a phone writes: the movie box after the picture data, a sound track first, and the picture
// stored w x h with the given matrix.
func movie(w, h uint32, a, b, c, d uint32) []byte {
	mvhd := isoBox("mvhd", be32(0, 0, 0, 600, 600*15), make([]byte, 80))
	track := func(handler string, tw, th uint32) []byte {
		tkhd := isoBox("tkhd", be32(7, 0, 0, 1, 0, 0, 0, 0, 0, 0), be32(a, b, 0, c, d, 0, 0, 0, 0x40000000), be32(tw<<16, th<<16))
		return isoBox("trak", tkhd, isoBox("mdia", isoBox("hdlr", be32(0, 0), []byte(handler), make([]byte, 13))))
	}
	return bytes.Join([][]byte{isoBox("ftyp", []byte("isom")), isoBox("mdat", make([]byte, 4096)), isoBox("moov", mvhd, track("soun", 0, 0), track("vide", w, h))}, nil)
}

func TestReadsShapeAndLengthFromTheFile(t *testing.T) {
	const one, minus = 0x00010000, 0xffff0000
	for name, c := range map[string]struct {
		file          []byte
		width, height int
	}{
		"portrait":          {movie(720, 1280, one, 0, 0, one), 720, 1280},
		"landscape":         {movie(1280, 720, one, 0, 0, one), 1280, 720},
		"phone turned 90":   {movie(1920, 1080, 0, one, minus, 0), 1080, 1920},
		"phone turned 270":  {movie(1920, 1080, 0, minus, one, 0), 1080, 1920},
		"phone upside down": {movie(1920, 1080, minus, 0, 0, minus), 1920, 1080},
	} {
		got, ok := readBoxInfo(bytes.NewReader(c.file))
		if !ok || got.Width != c.width || got.Height != c.height || got.DurationMs != 15000 {
			t.Fatalf("%s: %+v %v", name, got, ok)
		}
	}
	for _, bad := range [][]byte{nil, []byte("not a video at all"), movie(0, 0, one, 0, 0, one), movie(720, 1280, one, 0, 0, one)[:4200]} {
		if got, ok := readBoxInfo(bytes.NewReader(bad)); ok {
			t.Fatalf("read %+v from a broken file", got)
		}
	}
}
