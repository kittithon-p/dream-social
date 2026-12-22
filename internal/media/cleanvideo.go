package media

// Personal metadata of MP4 and QuickTime files sits in "udta" and "meta" boxes (the place a phone records its
// location) and in XMP "uuid" boxes. They are turned into "free" boxes filled with zeros, so that no byte of the
// video moves and no offset changes. Creation times are cleared.

import (
	"encoding/binary"
	"io"
)

var xmpUUID = [16]byte{0xbe, 0x7a, 0xcf, 0xcb, 0x97, 0xa9, 0x42, 0xe8, 0x9c, 0x71, 0x99, 0x94, 0x91, 0xe3, 0xaf, 0xac}

type readWriterAt interface {
	io.ReaderAt
	io.WriterAt
}

// cleanMP4 blanks metadata in place and reports whether anything changed.
func cleanMP4(f readWriterAt, size int64) (bool, error) {
	changed := false
	return changed, walkBoxes(f, 0, size, 0, &changed)
}

func walkBoxes(f readWriterAt, from, to int64, depth int, changed *bool) error {
	if depth > 6 {
		return errMalformed
	}
	for at := from; at+8 <= to; {
		var h [16]byte
		if _, err := f.ReadAt(h[:8], at); err != nil {
			return err
		}
		n, head := int64(binary.BigEndian.Uint32(h[:4])), int64(8)
		switch n {
		case 0:
			n = to - at
		case 1:
			if _, err := f.ReadAt(h[8:], at+8); err != nil {
				return err
			}
			n, head = int64(binary.BigEndian.Uint64(h[8:])), 16 //nolint:gosec // G115: checked below
		}
		if n < head || n > to-at {
			return errMalformed
		}
		body, end := at+head, at+n
		drop := false
		switch string(h[4:8]) {
		case "udta", "meta":
			drop = true
		case "uuid":
			var id [16]byte
			if end-body >= 16 {
				if _, err := f.ReadAt(id[:], body); err != nil {
					return err
				}
				drop = id == xmpUUID
			}
		case "moov", "trak", "mdia":
			if err := walkBoxes(f, body, end, depth+1, changed); err != nil {
				return err
			}
		case "mvhd", "tkhd", "mdhd":
			if err := clearTimes(f, body, end, changed); err != nil {
				return err
			}
		}
		if drop {
			if _, err := f.WriteAt([]byte("free"), at+4); err != nil {
				return err
			}
			zero := make([]byte, 64<<10)
			for p := body; p < end; p += int64(len(zero)) {
				if _, err := f.WriteAt(zero[:min(int64(len(zero)), end-p)], p); err != nil {
					return err
				}
			}
			*changed = true
		}
		at = end
	}
	return nil
}

// clearTimes zeroes the creation and modification time of a header box.
func clearTimes(f readWriterAt, body, end int64, changed *bool) error {
	var v [1]byte
	if end-body < 20 {
		return nil
	}
	if _, err := f.ReadAt(v[:], body); err != nil {
		return err
	}
	n := int64(8)
	if v[0] == 1 {
		n = 16
	}
	old := make([]byte, n)
	if _, err := f.ReadAt(old, body+4); err != nil {
		return err
	}
	for _, b := range old {
		if b != 0 {
			*changed = true
			_, err := f.WriteAt(make([]byte, n), body+4)
			return err
		}
	}
	return nil
}
