package media

// Personal metadata of MP4 and QuickTime files: "udta", "meta" and "uuid" boxes (location, camera serial numbers,
// XMP, signed manifests), creation times, and whole tracks that are neither picture nor sound (the location tracks of
// action cameras, drones and phones). Boxes become "free" boxes of zeros and the samples of a dropped track are
// zeroed where they lie, so no byte of picture or sound moves and no offset changes.

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
)

const (
	maxBoxes     = 20_000
	maxTableSize = 64 << 20
	maxSamples   = 8_000_000
)

// sphericalUUID marks a 360° video: it is needed to show the picture.
var sphericalUUID = []byte{0xff, 0xcc, 0x82, 0x63, 0xf8, 0x55, 0x4a, 0x93, 0x88, 0x14, 0x58, 0x7a, 0x02, 0x52, 0x1f, 0xdd}

type readWriterAt interface {
	io.ReaderAt
	io.WriterAt
}

type mp4Box struct {
	kind          string
	at, body, end int64
}

type mp4Cleaner struct {
	ctx        context.Context
	f          readWriterAt
	size       int64
	boxes      int
	fragmented bool
	changed    bool
}

// cleanMP4 removes the metadata in place and reports whether anything changed. It refuses a file it cannot follow.
func cleanMP4(ctx context.Context, f readWriterAt, size int64) (bool, error) {
	c := &mp4Cleaner{ctx: ctx, f: f, size: size}
	top, tail, err := c.children(0, size, true)
	if err != nil {
		return false, err
	}
	for _, b := range top {
		c.fragmented = c.fragmented || b.kind == "moof"
	}
	for _, b := range top {
		if err := c.box(b, 0, ""); err != nil {
			return false, err
		}
	}
	// Bytes after the last box belong to nothing that plays.
	return c.changed, c.zero(tail, size)
}

// children lists the boxes between from and to. At the top level what does not parse as a box is the tail.
func (c *mp4Cleaner) children(from, to int64, top bool) ([]mp4Box, int64, error) {
	var out []mp4Box
	at := from
	for at+8 <= to {
		if c.boxes++; c.boxes > maxBoxes {
			return nil, 0, errMalformed
		}
		if err := c.ctx.Err(); err != nil {
			return nil, 0, err
		}
		var h [16]byte
		if _, err := c.f.ReadAt(h[:8], at); err != nil {
			return nil, 0, err
		}
		if top && len(out) > 0 && binary.BigEndian.Uint32(h[4:8]) == 0 {
			break // padding after the last box, not a box
		}
		n, head := int64(binary.BigEndian.Uint32(h[:4])), int64(8)
		switch n {
		case 0:
			n = to - at
		case 1:
			if at+16 > to {
				n = 0
				break
			}
			if _, err := c.f.ReadAt(h[8:], at+8); err != nil {
				return nil, 0, err
			}
			n, head = int64(binary.BigEndian.Uint64(h[8:])), 16 //nolint:gosec // G115: checked below
		}
		if n < head || n > to-at {
			if top && len(out) > 0 {
				break
			}
			return nil, 0, errMalformed
		}
		out = append(out, mp4Box{kind: string(h[4:8]), at: at, body: at + head, end: at + n})
		at += n
	}
	return out, at, nil
}

// zero clears a range, writing only where something is there.
func (c *mp4Cleaner) zero(from, to int64) error {
	buf := make([]byte, min(64<<10, max(to-from, 0)))
	empty := make([]byte, len(buf))
	for p := from; p < to; p += int64(len(buf)) {
		n := min(int64(len(buf)), to-p)
		if _, err := c.f.ReadAt(buf[:n], p); err != nil {
			return err
		}
		if bytes.Equal(buf[:n], empty[:n]) {
			continue
		}
		if _, err := c.f.WriteAt(empty[:n], p); err != nil {
			return err
		}
		c.changed = true
	}
	return nil
}

// drop turns a box into free space.
func (c *mp4Cleaner) drop(b mp4Box) error {
	if _, err := c.f.WriteAt([]byte("free"), b.at+4); err != nil {
		return err
	}
	c.changed = true
	return c.zero(b.body, b.end)
}

// The boxes of the file itself and of the movie box that playing needs. Anything else there is dropped: cameras
// write their own, such as the "gps " box of dashcams.
var (
	topBoxes   = map[string]bool{"ftyp": true, "moov": true, "mdat": true, "moof": true, "mfra": true, "wide": true, "pdin": true, "sidx": true, "ssix": true, "styp": true, "pnot": true}
	movieBoxes = map[string]bool{"mvhd": true, "trak": true, "mvex": true, "iods": true, "rmra": true, "clip": true, "matt": true, "pssh": true}
)

func (c *mp4Cleaner) box(b mp4Box, depth int, parent string) error {
	switch b.kind {
	case "udta", "meta", "uuid", "free", "skip":
	default:
		if (parent == "" && !topBoxes[b.kind]) || (parent == "moov" && !movieBoxes[b.kind]) {
			if b.kind == "cmov" {
				return errMalformed // a compressed movie box cannot be looked into
			}
			return c.drop(b)
		}
	}
	if depth > 6 {
		return errMalformed
	}
	switch b.kind {
	case "udta", "meta":
		return c.drop(b)
	case "free", "skip":
		return c.zero(b.body, b.end)
	case "uuid":
		var id [16]byte
		if b.end-b.body >= 16 {
			if _, err := c.f.ReadAt(id[:], b.body); err != nil {
				return err
			}
		}
		if bytes.Equal(id[:], sphericalUUID) {
			return nil
		}
		return c.drop(b)
	case "mvhd", "tkhd", "mdhd":
		return c.clearTimes(b)
	case "trak":
		handler, err := c.handler(b)
		if err != nil {
			return err
		}
		if handler != "vide" && handler != "soun" {
			if c.fragmented {
				return errMalformed // part of its samples lie in fragments this code does not follow
			}
			if err := c.zeroSamples(b); err != nil {
				return err
			}
			return c.drop(b)
		}
	case "moov", "mdia", "moof", "traf":
	default:
		return nil
	}
	kids, _, err := c.children(b.body, b.end, false)
	if err != nil {
		return err
	}
	for _, k := range kids {
		if err := c.box(k, depth+1, b.kind); err != nil {
			return err
		}
	}
	return nil
}

// find follows a path of box types below b.
func (c *mp4Cleaner) find(b mp4Box, path ...string) (mp4Box, bool, error) {
	for _, kind := range path {
		kids, _, err := c.children(b.body, b.end, false)
		if err != nil {
			return b, false, err
		}
		found := false
		for _, k := range kids {
			if k.kind == kind {
				b, found = k, true
				break
			}
		}
		if !found {
			return b, false, nil
		}
	}
	return b, true, nil
}

// handler is the media type of a track; "" when it does not say.
func (c *mp4Cleaner) handler(trak mp4Box) (string, error) {
	h, ok, err := c.find(trak, "mdia", "hdlr")
	if err != nil || !ok || h.end-h.body < 12 {
		return "", err
	}
	var v [4]byte
	_, err = c.f.ReadAt(v[:], h.body+8)
	return string(v[:]), err
}

// table reads the body of a sample table box.
func (c *mp4Cleaner) table(stbl mp4Box, kind string) ([]byte, error) {
	b, ok, err := c.find(stbl, kind)
	if err != nil || !ok {
		return nil, err
	}
	if b.end-b.body > maxTableSize || b.end-b.body < 8 {
		return nil, errMalformed
	}
	out := make([]byte, b.end-b.body)
	_, err = c.f.ReadAt(out, b.body)
	return out, err
}

// zeroSamples clears the data of a track where it lies in the file.
func (c *mp4Cleaner) zeroSamples(trak mp4Box) error {
	stbl, ok, err := c.find(trak, "mdia", "minf", "stbl")
	if err != nil || !ok {
		return errMalformed // its data cannot be found, so it cannot be cleared
	}
	var tables [4][]byte
	for i, kind := range []string{"stsz", "stsc", "stco", "co64"} {
		if tables[i], err = c.table(stbl, kind); err != nil {
			return err
		}
	}
	sizes, runs, offsets, wide := tables[0], tables[1], tables[2], false
	if offsets == nil {
		offsets, wide = tables[3], true
	}
	be := binary.BigEndian
	if len(sizes) < 12 || runs == nil || offsets == nil {
		return errMalformed
	}
	fixed, count := int64(be.Uint32(sizes[4:])), int(be.Uint32(sizes[8:]))
	if count == 0 {
		return nil
	}
	if count < 0 || count > maxSamples || (fixed == 0 && len(sizes) < 12+4*count) {
		return errMalformed
	}
	entry := 4
	if wide {
		entry = 8
	}
	chunks, nruns := int(be.Uint32(offsets[4:])), int(be.Uint32(runs[4:]))
	if chunks < 0 || chunks > (len(offsets)-8)/entry || nruns < 1 || nruns > (len(runs)-8)/12 {
		return errMalformed
	}
	sample, run := 0, 0
	for chunk := 1; chunk <= chunks && sample < count; chunk++ {
		if err := c.ctx.Err(); err != nil {
			return err
		}
		for run+1 < nruns && int(be.Uint32(runs[8+12*(run+1):])) <= chunk {
			run++
		}
		off := int64(0)
		if wide {
			off = int64(be.Uint64(offsets[8+8*(chunk-1):])) //nolint:gosec // G115: checked below
		} else {
			off = int64(be.Uint32(offsets[8+4*(chunk-1):]))
		}
		length := int64(0)
		for i := 0; i < int(be.Uint32(runs[8+12*run+4:])) && sample < count; i, sample = i+1, sample+1 {
			if fixed != 0 {
				length += fixed
			} else {
				length += int64(be.Uint32(sizes[12+4*sample:]))
			}
		}
		if off < 0 || length < 0 || off > c.size-length {
			return errMalformed
		}
		if err := c.zero(off, off+length); err != nil {
			return err
		}
	}
	if sample < count {
		return errMalformed
	}
	return nil
}

// clearTimes zeroes the creation and modification time of a header box.
func (c *mp4Cleaner) clearTimes(b mp4Box) error {
	var v [1]byte
	if b.end-b.body < 20 {
		return nil
	}
	if _, err := c.f.ReadAt(v[:], b.body); err != nil {
		return err
	}
	n := int64(8)
	if v[0] == 1 {
		n = 16
	}
	return c.zero(b.body+4, b.body+4+n)
}
