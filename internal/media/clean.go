package media

// Removal of personal metadata (EXIF with GPS, XMP, IPTC, comments, camera serial numbers) from files before they
// can leave the server. The picture data is copied byte for byte; only the containers are rewritten. The one
// exception is a picture whose EXIF says it must be turned: the turn is applied, because the instruction goes away
// with the metadata.

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"slices"
)

var errMalformed = errors.New("media: malformed file")

// cleanedImage is a picture without metadata.
type cleanedImage struct {
	data   []byte
	mime   string
	turned bool // pixels were rotated or mirrored: width and height may have swapped
	// pending means the picture still has to be turned; its file says so in an orientation-only tag.
	pending bool
	swaps   bool // the pending turn swaps width and height
}

// Limits against files made to use up memory: how many pieces a file may have, and how large the buffer of a turned
// picture may be (a second buffer of about the same size holds the decoded picture).
const (
	maxJPEGSegments = 5000
	maxPNGChunks    = 100_000
	maxWebPChunks   = 10_000
	maxTurnBytes    = 200 << 20
)

// canTurn reports whether the picture is small enough to be turned in memory.
func canTurn(data []byte) bool {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return false
	}
	bpp := 4
	switch cfg.ColorModel {
	case color.GrayModel:
		bpp = 1
	case color.Gray16Model:
		bpp = 2
	case color.RGBA64Model, color.NRGBA64Model:
		bpp = 8
	}
	if _, ok := cfg.ColorModel.(color.Palette); ok {
		bpp = 1
	}
	return int64(cfg.Width)*int64(cfg.Height)*int64(bpp) <= maxTurnBytes
}

// cleanImage returns the picture without metadata. With mayTurn false nothing is decoded: a picture that has to be
// turned keeps an orientation-only tag and is reported as pending. maxBytes bounds a re-encoded picture.
func cleanImage(data []byte, mime string, maxBytes int64, mayTurn bool) (cleanedImage, error) {
	switch mime {
	case "image/jpeg":
		return cleanJPEG(data, maxBytes, mayTurn)
	case "image/png":
		return cleanPNG(data, mayTurn)
	case "image/webp":
		return cleanWebP(data, maxBytes, mayTurn)
	case "image/gif":
		out, err := cleanGIF(data)
		return cleanedImage{data: out, mime: mime}, err
	}
	return cleanedImage{}, errMalformed
}

// exifOrientation reads tag 0x0112 of a TIFF block; 1 (upright) when there is none.
func exifOrientation(tiff []byte) int {
	tiff = bytes.TrimPrefix(tiff, []byte("Exif\x00\x00"))
	if len(tiff) < 8 {
		return 1
	}
	var bo binary.ByteOrder = binary.LittleEndian
	if string(tiff[:2]) == "MM" {
		bo = binary.BigEndian
	}
	off := int(bo.Uint32(tiff[4:8]))
	if off < 8 || off+2 > len(tiff) {
		return 1
	}
	for i := range int(bo.Uint16(tiff[off:])) {
		e := off + 2 + i*12
		if e+12 > len(tiff) {
			break
		}
		if bo.Uint16(tiff[e:]) == 0x0112 {
			if v := int(bo.Uint16(tiff[e+8:])); v >= 1 && v <= 8 {
				return v
			}
		}
	}
	return 1
}

// orientationOnly is a TIFF block that says nothing but how to turn the picture, for the cases where the pixels
// cannot be turned without loss of colour or animation.
func orientationOnly(o int) []byte {
	t := []byte{'M', 'M', 0, 42, 0, 0, 0, 8, 0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, byte(o), 0, 0, 0, 0, 0, 0} //nolint:gosec // G115: bounded lengths and values
	return t
}

// turn applies an EXIF orientation. The result keeps grey pictures grey and 16-bit pictures 16-bit.
func turn(src image.Image, o int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	r := image.Rect(0, 0, dw, dh)
	// at is where the pixel (x, y) of the source goes.
	at := func(x, y int) (int, int) {
		switch o {
		case 2:
			return w - 1 - x, y
		case 3:
			return w - 1 - x, h - 1 - y
		case 4:
			return x, h - 1 - y
		case 5:
			return y, x
		case 6:
			return h - 1 - y, x
		case 7:
			return h - 1 - y, w - 1 - x
		case 8:
			return y, w - 1 - x
		}
		return x, y
	}
	// The result is written straight from the decoded picture, without another copy of it in memory.
	if ycc, ok := src.(*image.YCbCr); ok {
		out := image.NewRGBA(r)
		for y := range h {
			for x := range w {
				c := ycc.YCbCrAt(b.Min.X+x, b.Min.Y+y)
				dx, dy := at(x, y)
				p := out.Pix[dy*out.Stride+dx*4:]
				p[0], p[1], p[2] = color.YCbCrToRGB(c.Y, c.Cb, c.Cr)
				p[3] = 0xFF
			}
		}
		return out
	}
	move := func(in []byte, inStride int, out []byte, outStride, size int) {
		for y := range h {
			for x := range w {
				dx, dy := at(x, y)
				copy(out[dy*outStride+dx*size:], in[y*inStride+x*size:y*inStride+x*size+size])
			}
		}
	}
	switch p := src.(type) {
	case *image.Gray:
		out := image.NewGray(r)
		move(p.Pix, p.Stride, out.Pix, out.Stride, 1)
		return out
	case *image.Gray16:
		out := image.NewGray16(r)
		move(p.Pix, p.Stride, out.Pix, out.Stride, 2)
		return out
	case *image.Paletted:
		out := image.NewPaletted(r, p.Palette)
		move(p.Pix, p.Stride, out.Pix, out.Stride, 1)
		return out
	case *image.NRGBA:
		out := image.NewNRGBA(r)
		move(p.Pix, p.Stride, out.Pix, out.Stride, 4)
		return out
	case *image.RGBA:
		out := image.NewRGBA(r)
		move(p.Pix, p.Stride, out.Pix, out.Stride, 4)
		return out
	case *image.NRGBA64:
		out := image.NewNRGBA64(r)
		move(p.Pix, p.Stride, out.Pix, out.Stride, 8)
		return out
	case *image.RGBA64:
		out := image.NewRGBA64(r)
		move(p.Pix, p.Stride, out.Pix, out.Stride, 8)
		return out
	}
	out := image.NewNRGBA(r)
	for y := range h {
		for x := range w {
			dx, dy := at(x, y)
			out.Set(dx, dy, src.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return out
}

// encodeJPEG picks the best quality whose result is not larger than the file it replaces. A picture that no good quality
// gets that small stays larger, but goes on down until it is within maxBytes: every later read stops there.
func encodeJPEG(img image.Image, was int, maxBytes int64) ([]byte, error) {
	var out []byte
	for _, q := range []int{96, 94, 92, 90, 87, 80, 70, 60, 50, 40} {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: q}); err != nil {
			return nil, err
		}
		out = buf.Bytes()
		if (maxBytes <= 0 || int64(len(out)) <= maxBytes) && (len(out) <= was || q <= 87) {
			break
		}
	}
	return out, nil
}

type segment struct {
	marker byte
	data   []byte // the whole segment, marker included
}

// jpegSegments splits a JPEG into its segments and ends at the first end-of-image marker: what follows it (further
// pictures, the video of a motion photo) has metadata of its own and is not part of this picture.
func jpegSegments(data []byte) ([]segment, error) {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return nil, errMalformed
	}
	out := []segment{{0xD8, data[:2]}}
	i := 2
	for i+1 < len(data) {
		if len(out) > maxJPEGSegments {
			return nil, errMalformed
		}
		if data[i] != 0xFF { // padding some cameras leave between segments
			i++
			continue
		}
		marker := data[i+1]
		switch {
		case marker == 0xFF: // fill byte
			i++
			continue
		case marker == 0xD9:
			return append(out, segment{marker, data[i : i+2]}), nil
		case marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7):
			out, i = append(out, segment{marker, data[i : i+2]}), i+2
			continue
		}
		if i+4 > len(data) {
			return nil, errMalformed
		}
		end := i + 2 + int(binary.BigEndian.Uint16(data[i+2:]))
		if end > len(data) || end < i+4 {
			return nil, errMalformed
		}
		if marker == 0xDA { // the scan runs to the next marker that is not a restart or a stuffed byte
			for end+1 < len(data) && (data[end] != 0xFF || data[end+1] == 0 || (data[end+1] >= 0xD0 && data[end+1] <= 0xD7) || data[end+1] == 0xFF) {
				end++
			}
			if end+1 >= len(data) {
				end = len(data) // cut off without an end marker
			}
		}
		out, i = append(out, segment{marker, data[i:end]}), end
	}
	return append(out, segment{0xD9, []byte{0xFF, 0xD9}}), nil
}

// keepJPEG says whether a segment is part of the picture: everything that is not an application or comment segment,
// and of those the JFIF header, the colour profile and Adobe's colour transform.
func keepJPEG(s segment) bool {
	body := []byte{}
	if len(s.data) > 4 {
		body = s.data[4:]
	}
	switch {
	case s.marker == 0xE0:
		return bytes.HasPrefix(body, []byte("JFIF\x00")) // not JFXX, which holds a thumbnail
	case s.marker == 0xE2:
		return bytes.HasPrefix(body, []byte("ICC_PROFILE\x00"))
	case s.marker == 0xEE:
		return bytes.HasPrefix(body, []byte("Adobe"))
	case (s.marker >= 0xE0 && s.marker <= 0xEF) || s.marker == 0xFE:
		return false
	}
	return true
}

func app1Exif(tiff []byte) []byte {
	body := append([]byte("Exif\x00\x00"), tiff...)
	return append([]byte{0xFF, 0xE1, byte((len(body) + 2) >> 8), byte(len(body) + 2)}, body...) //nolint:gosec // G115: bounded lengths and values
}

func cleanJPEG(data []byte, maxBytes int64, mayTurn bool) (cleanedImage, error) {
	segs, err := jpegSegments(data)
	if err != nil {
		return cleanedImage{}, err
	}
	o := 1
	var kept, profile []segment
	for _, s := range segs {
		if s.marker == 0xE1 && len(s.data) > 10 && string(s.data[4:10]) == "Exif\x00\x00" && o == 1 {
			o = exifOrientation(s.data[10:])
		}
		if !keepJPEG(s) {
			continue
		}
		// A JFIF header may carry a thumbnail of its own; keep the fixed part only.
		if s.marker == 0xE0 && len(s.data) > 18 {
			h := slices.Clone(s.data[:18])
			h[2], h[3], h[16], h[17] = 0, 16, 0, 0
			s.data = h
		}
		if s.marker == 0xE2 {
			profile = append(profile, s)
		}
		kept = append(kept, s)
	}
	join := func(list []segment) []byte {
		var b bytes.Buffer
		for _, s := range list {
			b.Write(s.data)
		}
		return b.Bytes()
	}
	if o == 1 {
		return cleanedImage{data: join(kept), mime: "image/jpeg"}, nil
	}
	// keepTag says how to turn the picture instead of turning it.
	keepTag := func(pending bool) cleanedImage {
		tagged := slices.Insert(slices.Clone(kept), 1, segment{0xE1, app1Exif(orientationOnly(o))})
		return cleanedImage{data: join(tagged), mime: "image/jpeg", pending: pending, swaps: o >= 5}
	}
	if !canTurn(data) {
		return keepTag(false), nil
	}
	if !mayTurn {
		return keepTag(true), nil
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return cleanedImage{}, err
	}
	if _, cmyk := img.(*image.CMYK); cmyk {
		// Go would write it as RGB and lose the print colours.
		return keepTag(false), nil
	}
	out, err := encodeJPEG(turn(img, o), len(data), maxBytes-int64(len(join(profile))))
	if err != nil {
		return cleanedImage{}, err
	}
	return cleanedImage{data: withProfile(out, join(profile)), mime: "image/jpeg", turned: true}, nil
}

// withProfile puts colour profile segments right after the start marker of a freshly encoded JPEG.
func withProfile(data, segments []byte) []byte {
	return slices.Concat(data[:2], segments, data[2:])
}

var pngSignature = []byte("\x89PNG\r\n\x1a\n")

// pngKeep are the chunks that make up the picture, its colours, size and animation. Text, EXIF, times and vendor
// chunks are not among them.
var pngKeep = map[string]bool{"IHDR": true, "PLTE": true, "IDAT": true, "IEND": true, "tRNS": true, "cHRM": true, "gAMA": true, "iCCP": true,
	"sBIT": true, "sRGB": true, "cICP": true, "bKGD": true, "pHYs": true, "acTL": true, "fcTL": true, "fdAT": true}

// pngColour are the chunks carried over to a turned picture.
var pngColour = map[string]bool{"cHRM": true, "gAMA": true, "iCCP": true, "sRGB": true, "cICP": true, "pHYs": true}

func pngChunk(kind string, body []byte) []byte {
	out := make([]byte, 8, 12+len(body))
	binary.BigEndian.PutUint32(out, uint32(len(body))) //nolint:gosec // G115: bounded by the image size limit
	copy(out[4:], kind)
	out = append(out, body...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(out[4:]))
}

func cleanPNG(data []byte, mayTurn bool) (cleanedImage, error) {
	if !bytes.HasPrefix(data, pngSignature) {
		return cleanedImage{}, errMalformed
	}
	kept := slices.Clone(pngSignature)
	var colour []byte
	o, animated, end := 1, false, false
	chunks := 0
	for i := len(pngSignature); i+12 <= len(data) && !end; {
		if chunks++; chunks > maxPNGChunks {
			return cleanedImage{}, errMalformed
		}
		n := int(binary.BigEndian.Uint32(data[i:]))
		if n < 0 || n > len(data)-i-12 {
			return cleanedImage{}, errMalformed
		}
		kind, chunk := string(data[i+4:i+8]), data[i:i+12+n]
		switch kind {
		case "eXIf":
			o = exifOrientation(data[i+8 : i+8+n])
		case "acTL":
			animated = true
		case "IEND":
			end = true
		}
		if pngKeep[kind] {
			kept = append(kept, chunk...)
		}
		if pngColour[kind] {
			colour = append(colour, chunk...)
		}
		i += 12 + n
	}
	if !end {
		return cleanedImage{}, errMalformed
	}
	if o == 1 {
		return cleanedImage{data: kept, mime: "image/png"}, nil
	}
	const afterHeader = 8 + 25 // signature and IHDR
	if len(kept) < afterHeader {
		return cleanedImage{}, errMalformed
	}
	if animated || !mayTurn || !canTurn(data) {
		return cleanedImage{data: slices.Concat(kept[:afterHeader], pngChunk("eXIf", orientationOnly(o)), kept[afterHeader:]), mime: "image/png",
			pending: !animated && canTurn(data), swaps: o >= 5}, nil
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return cleanedImage{}, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, turn(img, o)); err != nil {
		return cleanedImage{}, err
	}
	out := buf.Bytes()
	return cleanedImage{data: slices.Concat(out[:afterHeader], colour, out[afterHeader:]), mime: "image/png", turned: true}, nil
}

type riffChunk struct {
	kind string
	body []byte
}

func webpFile(chunks []riffChunk) []byte {
	var body bytes.Buffer
	body.WriteString("WEBP")
	for _, c := range chunks {
		body.WriteString(c.kind)
		_ = binary.Write(&body, binary.LittleEndian, uint32(len(c.body))) //nolint:gosec // G115: bounded by the image size limit
		body.Write(c.body)
		if len(c.body)%2 == 1 {
			body.WriteByte(0)
		}
	}
	out := binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(body.Len())) //nolint:gosec // G115: as above
	return append(out, body.Bytes()...)
}

func cleanWebP(data []byte, maxBytes int64, mayTurn bool) (cleanedImage, error) {
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return cleanedImage{}, errMalformed
	}
	var kept []riffChunk
	var profile []byte
	o, animated := 1, false
	for i := 12; i+8 <= len(data); {
		if len(kept) > maxWebPChunks {
			return cleanedImage{}, errMalformed
		}
		n := int(binary.LittleEndian.Uint32(data[i+4:]))
		if n < 0 || n > len(data)-i-8 {
			return cleanedImage{}, errMalformed
		}
		c := riffChunk{string(data[i : i+4]), data[i+8 : i+8+n]}
		switch c.kind {
		case "EXIF":
			o = exifOrientation(c.body)
		case "ANIM":
			animated = true
			kept = append(kept, c)
		case "ICCP":
			profile = c.body
			kept = append(kept, c)
		case "VP8 ", "VP8L", "VP8X", "ALPH", "ANMF":
			kept = append(kept, c)
		}
		i += 8 + n + n%2
	}
	if len(kept) == 0 {
		return cleanedImage{}, errMalformed
	}
	var exif []byte
	turns := o != 1 && !animated && canTurn(data)
	if o != 1 && (!turns || !mayTurn) {
		exif = orientationOnly(o)
		kept = append(kept, riffChunk{"EXIF", exif})
	}
	for i, c := range kept {
		if c.kind == "VP8X" && len(c.body) > 0 {
			body := slices.Clone(c.body)
			body[0] &^= 0x0C // no EXIF, no XMP
			if exif != nil {
				body[0] |= 0x08
			}
			kept[i].body = body
		}
	}
	if o == 1 || !turns || !mayTurn {
		return cleanedImage{data: webpFile(kept), mime: "image/webp", pending: turns, swaps: o >= 5}, nil
	}
	// Go cannot write WebP: a turned still picture becomes a JPEG, or a PNG when parts of it are transparent.
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return cleanedImage{}, err
	}
	turned := turn(img, o)
	if op, ok := turned.(interface{ Opaque() bool }); ok && !op.Opaque() {
		var buf bytes.Buffer
		if err := png.Encode(&buf, turned); err != nil {
			return cleanedImage{}, err
		}
		out := buf.Bytes()
		if profile != nil {
			var z bytes.Buffer
			zw := zlib.NewWriter(&z)
			_, _ = zw.Write(profile)
			if err := zw.Close(); err != nil {
				return cleanedImage{}, err
			}
			out = slices.Concat(out[:33], pngChunk("iCCP", append([]byte("icc\x00\x00"), z.Bytes()...)), out[33:])
		}
		return cleanedImage{data: out, mime: "image/png", turned: true}, nil
	}
	out, err := encodeJPEG(turned, int(maxBytes), maxBytes-int64(len(profile)))
	if err != nil {
		return cleanedImage{}, err
	}
	var segments []byte
	const part = 65519 // largest piece of a profile in one segment
	total := (len(profile) + part - 1) / part
	for i := range total {
		piece := profile[i*part : min((i+1)*part, len(profile))]
		n := len(piece) + 16
		segments = append(segments, 0xFF, 0xE2, byte(n>>8), byte(n))                      //nolint:gosec // G115: bounded lengths and values
		segments = append(append(segments, "ICC_PROFILE\x00"...), byte(i+1), byte(total)) //nolint:gosec // G115: a profile has few parts
		segments = append(segments, piece...)
	}
	return cleanedImage{data: withProfile(out, segments), mime: "image/jpeg", turned: true}, nil
}

// cleanGIF drops comments and application data other than the loop count and a colour profile; XMP is application
// data too. What follows the trailer is cut off.
func cleanGIF(data []byte) ([]byte, error) {
	if len(data) < 13 || (string(data[:6]) != "GIF87a" && string(data[:6]) != "GIF89a") {
		return nil, errMalformed
	}
	i := 13
	if data[10]&0x80 != 0 {
		i += 3 << (data[10]&7 + 1)
	}
	if i > len(data) {
		return nil, errMalformed
	}
	out := slices.Clone(data[:i])
	// blocks returns the index after the data sub-blocks that start at j.
	blocks := func(j int) int {
		for j < len(data) && data[j] != 0 {
			j += 1 + int(data[j])
		}
		return j + 1
	}
	for i < len(data) {
		start := i
		switch data[i] {
		case 0x3B:
			return append(out, 0x3B), nil
		case 0x2C: // picture
			if i+10 > len(data) {
				return nil, errMalformed
			}
			j := i + 10
			if data[i+9]&0x80 != 0 {
				j += 3 << (data[i+9]&7 + 1)
			}
			i = blocks(j + 1) // after the minimum code size
		case 0x21: // extension
			if i+2 > len(data) {
				return nil, errMalformed
			}
			label := data[i+1]
			i = blocks(i + 2)
			keep := label == 0xF9 || label == 0x01 // graphic control, plain text
			if label == 0xFF && start+14 <= len(data) {
				switch string(data[start+3 : start+14]) {
				case "NETSCAPE2.0", "ANIMEXTS1.0", "ICCRGBG1012":
					keep = true
				}
			}
			if !keep {
				continue
			}
		default:
			return nil, errMalformed
		}
		if i > len(data) {
			return nil, errMalformed
		}
		out = append(out, data[start:i]...)
	}
	return append(out, 0x3B), nil
}
