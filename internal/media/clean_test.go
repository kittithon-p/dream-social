package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"runtime"
	"slices"
	"testing"
)

// place stands for every piece of personal data put into the test files.
const place = "13.7563N-100.5018E"

// exifBlock is a little TIFF with an orientation and a GPS directory whose map datum holds the place.
func exifBlock(orientation int) []byte {
	le := binary.LittleEndian
	b := []byte("II*\x00\x08\x00\x00\x00")
	entry := func(tag, typ uint16, count, value uint32) {
		b = le.AppendUint16(le.AppendUint16(b, tag), typ)
		b = le.AppendUint32(le.AppendUint32(b, count), value)
	}
	b = le.AppendUint16(b, 2)
	entry(0x0112, 3, 1, uint32(orientation)) //nolint:gosec // G115: 1-8
	entry(0x8825, 4, 1, 38)                  // GPS directory
	b = le.AppendUint32(b, 0)
	b = le.AppendUint16(b, 1)
	entry(0x0012, 2, uint32(len(place)+1), 56)
	b = le.AppendUint32(b, 0)
	return append(append(b, place...), 0)
}

func jpegSegment(marker byte, body []byte) []byte {
	return append([]byte{0xFF, marker, byte((len(body) + 2) >> 8), byte(len(body) + 2)}, body...)
}

// picture is 4x2: red on the left half, blue on the right.
func picture() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 16, 8))
	for y := range 8 {
		for x := range 16 {
			c := color.RGBA{255, 0, 0, 255}
			if x >= 8 {
				c = color.RGBA{0, 0, 255, 255}
			}
			img.Set(x, y, c)
		}
	}
	return img
}

var profile = []byte("ICC_PROFILE\x00\x01\x01the-colour-profile")

func jpegWithMetadata(t *testing.T, orientation int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, picture(), &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	plain := buf.Bytes()
	return slices.Concat(plain[:2],
		jpegSegment(0xE1, append([]byte("Exif\x00\x00"), exifBlock(orientation)...)),
		jpegSegment(0xE1, []byte("http://ns.adobe.com/xap/1.0/\x00<x:xmpmeta>"+place+"</x:xmpmeta>")),
		jpegSegment(0xE2, []byte("MPF\x00"+place)),
		jpegSegment(0xE2, profile),
		jpegSegment(0xED, []byte("Photoshop 3.0\x00"+place)),
		jpegSegment(0xE0, []byte("JFXX\x00"+place)),
		jpegSegment(0xFE, []byte("comment "+place)),
		plain[2:],
		[]byte("\xFF\xD8 a second picture or the video of a motion photo at "+place))
}

func clean(t *testing.T, data []byte, mime string) cleanedImage {
	t.Helper()
	if !bytes.Contains(data, []byte(place)) {
		t.Fatal("the fixture holds no metadata")
	}
	out, err := cleanImage(data, mime, 20<<20, true)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out.data, []byte(place)) {
		t.Fatalf("%s: metadata survived", mime)
	}
	again, err := cleanImage(out.data, out.mime, 20<<20, true)
	if err != nil || !bytes.Equal(again.data, out.data) {
		t.Fatalf("%s: cleaning again changed the file (%v)", mime, err)
	}
	return out
}

func pixels(t *testing.T, data []byte) image.Image {
	t.Helper()
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func isRed(img image.Image, x, y int) bool {
	r, _, b, _ := img.At(x, y).RGBA()
	return r > 0xC000 && b < 0x4000
}

func TestCleanJPEG(t *testing.T) {
	data := jpegWithMetadata(t, 1)
	out := clean(t, data, "image/jpeg")
	if out.turned || !bytes.Contains(out.data, profile) || len(out.data) >= len(data) {
		t.Fatal("upright picture: profile lost or file rebuilt")
	}
	// Not re-encoded: the picture data is the same bytes.
	scan := data[bytes.Index(data, []byte{0xFF, 0xDA}):bytes.LastIndex(data, []byte{0xFF, 0xD9})]
	if !bytes.Contains(out.data, scan) {
		t.Fatal("picture data changed")
	}
}

func TestCleanJPEGAppliesOrientation(t *testing.T) {
	data := jpegWithMetadata(t, 6) // turn a quarter clockwise
	out := clean(t, data, "image/jpeg")
	img := pixels(t, out.data)
	if !out.turned || img.Bounds().Dx() != 8 || img.Bounds().Dy() != 16 || !isRed(img, 4, 2) || isRed(img, 4, 13) {
		t.Fatal("not turned", img.Bounds())
	}
	if !bytes.Contains(out.data, profile) || bytes.Contains(out.data, []byte("Exif")) {
		t.Fatal("profile lost or EXIF kept")
	}
}

// Every orientation puts the red half where a viewer would have shown it.
func TestTurnEveryOrientation(t *testing.T) {
	// Where the middle of the red half ends up, as fractions of the result.
	want := map[int][2]float64{2: {.75, .5}, 3: {.75, .5}, 4: {.25, .5}, 5: {.5, .25}, 6: {.5, .25}, 7: {.5, .75}, 8: {.5, .75}}
	for o, p := range want {
		img := turn(picture(), o)
		b := img.Bounds()
		if !isRed(img, int(p[0]*float64(b.Dx())), int(p[1]*float64(b.Dy()))) {
			t.Error("orientation", o)
		}
	}
}

func pngWithMetadata(t *testing.T, orientation int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, picture()); err != nil {
		t.Fatal(err)
	}
	plain := buf.Bytes()
	return slices.Concat(plain[:33],
		pngChunk("iCCP", []byte("icc\x00\x00colour")),
		pngChunk("tEXt", []byte("Comment\x00"+place)),
		pngChunk("iTXt", []byte("XML:com.adobe.xmp\x00\x00\x00\x00\x00<x:xmpmeta>"+place)),
		pngChunk("zTXt", []byte("Raw profile type exif\x00"+place)),
		pngChunk("eXIf", exifBlock(orientation)),
		pngChunk("prVt", []byte(place)),
		plain[33:],
		[]byte(place))
}

func TestCleanPNG(t *testing.T) {
	out := clean(t, pngWithMetadata(t, 1), "image/png")
	if !bytes.Contains(out.data, []byte("iCCP")) || !isRed(pixels(t, out.data), 1, 1) {
		t.Fatal("picture or profile lost")
	}
	turned := clean(t, pngWithMetadata(t, 8), "image/png")
	img := pixels(t, turned.data)
	if !turned.turned || img.Bounds().Dy() != 16 || isRed(img, 4, 2) || !isRed(img, 4, 13) || !bytes.Contains(turned.data, []byte("iCCP")) {
		t.Fatal("not turned", img.Bounds())
	}
}

// onePixel is the smallest lossless WebP.
var onePixel = []byte("\x2f\x00\x00\x00\x10\x07\x10\x11\x11\x88\x88\xfe\x07\x00")

func webpWithMetadata(orientation int) []byte {
	return webpFile([]riffChunk{
		{"VP8X", []byte{0x2C, 0, 0, 0, 0, 0, 0, 0, 0, 0}},
		{"ICCP", []byte("colour")},
		{"VP8L", onePixel[:13]},
		{"EXIF", exifBlock(orientation)},
		{"XMP ", []byte("<x:xmpmeta>" + place)},
		{"JUNK", []byte(place)},
	})
}

func TestCleanWebP(t *testing.T) {
	out := clean(t, webpWithMetadata(1), "image/webp")
	if out.mime != "image/webp" || out.data[20]&0x0C != 0 || !bytes.Contains(out.data, []byte("colour")) {
		t.Fatal("flags or profile", out.data)
	}
	pixels(t, out.data)
	// Go cannot write WebP, so a turned picture changes its format.
	turned := clean(t, webpWithMetadata(3), "image/webp")
	if turned.mime == "image/webp" || !turned.turned || !bytes.Contains(turned.data, []byte("colour")) && !bytes.Contains(turned.data, []byte("iCCP")) {
		t.Fatal(turned.mime)
	}
	pixels(t, turned.data)
}

func TestCleanGIF(t *testing.T) {
	frame := image.NewPaletted(image.Rect(0, 0, 4, 4), color.Palette{color.Black, color.White})
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &gif.GIF{Image: []*image.Paletted{frame, frame}, Delay: []int{10, 10}}); err != nil {
		t.Fatal(err)
	}
	plain := buf.Bytes()
	sub := func(label byte, parts ...string) []byte {
		out := []byte{0x21, label}
		for _, p := range parts {
			out = append(append(out, byte(len(p))), p...)
		}
		return append(out, 0)
	}
	body := 13 + 3*2
	if plain[10]&0x80 == 0 {
		body = 13
	}
	data := slices.Concat(plain[:body], sub(0xFE, "made at "+place), sub(0xFF, "XMP DataXMP", "<x:xmpmeta>"+place), plain[body:], []byte(place))
	out := clean(t, data, "image/gif")
	g, err := gif.DecodeAll(bytes.NewReader(out.data))
	if err != nil || len(g.Image) != 2 || !bytes.Contains(out.data, []byte("NETSCAPE2.0")) {
		t.Fatal("frames or loop lost", err)
	}
}

func atom(kind string, parts ...[]byte) []byte {
	body := slices.Concat(parts...)
	return append(append(binary.BigEndian.AppendUint32(nil, uint32(len(body)+8)), kind...), body...) //nolint:gosec // G115: tiny
}

// xmpUUID is the box id XMP is stored under.
var xmpUUID = [16]byte{0xbe, 0x7a, 0xcf, 0xcb, 0x97, 0xa9, 0x42, 0xe8, 0x9c, 0x71, 0x99, 0x94, 0x91, 0xe3, 0xaf, 0xac}

func mp4WithMetadata() []byte {
	times := []byte{0, 0, 0, 0, 0xDE, 0xAD, 0xBE, 0xEF, 0xDE, 0xAD, 0xBE, 0xEF}
	header := atom("mvhd", times, make([]byte, 88))
	location := atom("udta", atom("\xa9xyz", []byte(place)))
	return slices.Concat(
		atom("ftyp", []byte("isom")),
		atom("moov", header, atom("trak", atom("tkhd", times, make([]byte, 72)), atom("mdia", atom("hdlr", make([]byte, 8), []byte("vide"), make([]byte, 13))), location), location, atom("meta", []byte("com.apple.quicktime.location.ISO6709 "+place))),
		atom("uuid", xmpUUID[:], []byte(place)),
		atom("mdat", []byte("the-video-itself")))
}

func TestCleanMP4(t *testing.T) {
	data := mp4WithMetadata()
	f, err := os.CreateTemp(t.TempDir(), "v")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Write(data); err != nil {
		t.Fatal(err)
	}
	changed, err := cleanMP4(context.Background(), f, int64(len(data)))
	if err != nil || !changed {
		t.Fatal(changed, err)
	}
	out, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != len(data) || bytes.Contains(out, []byte(place)) || bytes.Contains(out, []byte{0xDE, 0xAD, 0xBE, 0xEF}) || bytes.Index(out, []byte("the-video-itself")) != bytes.Index(data, []byte("the-video-itself")) {
		t.Fatal("metadata survived or bytes moved")
	}
	if changed, err := cleanMP4(context.Background(), f, int64(len(data))); err != nil || changed {
		t.Fatal("second run", changed, err)
	}
}

// A damaged file is refused, never passed on as it is.
func TestCleanRefusesDamagedFiles(t *testing.T) {
	for mime, data := range map[string][]byte{"image/jpeg": {0xFF, 0xD8, 0xFF, 0xE1, 0xFF, 0xFF}, "image/png": pngSignature, "image/webp": []byte("RIFF\x04\x00\x00\x00WEBP"),
		"image/gif": []byte("GIF89a")} {
		if _, err := cleanImage(data, mime, 1<<20, true); err == nil {
			t.Error(mime)
		}
	}
}

// A location track (GoPro, DJI, Android, iPhone) is cleared where its samples lie; picture and sound stay.
func TestCleanMP4DropsDataTracks(t *testing.T) {
	be := binary.BigEndian.AppendUint32
	u32 := func(v ...uint32) []byte {
		var b []byte
		for _, x := range v {
			b = be(b, x)
		}
		return b
	}
	ftyp := atom("ftyp", []byte("isom"))
	frames := []byte("the-video-frames")
	secret := []byte(place)
	mdat := atom("mdat", frames, secret)
	at := uint32(len(ftyp) + 8) //nolint:gosec // G115: tiny
	track := func(handler string, offset, size uint32) []byte {
		return atom("trak", atom("mdia", atom("hdlr", u32(0, 0), []byte(handler), make([]byte, 13)),
			atom("minf", atom("stbl", atom("stsz", u32(0, size, 1)), atom("stsc", u32(0, 1, 1, 1, 1)), atom("stco", u32(0, 1, offset))))))
	}
	other := atom("uuid", []byte("camera-serial-id"), []byte("SN123456"))
	data := slices.Concat(ftyp, mdat, atom("moov", track("vide", at, uint32(len(frames))), track("meta", at+uint32(len(frames)), uint32(len(secret)))), other, []byte("tail "+place))
	f, err := os.CreateTemp(t.TempDir(), "v")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Write(data); err != nil {
		t.Fatal(err)
	}
	if changed, err := cleanMP4(context.Background(), f, int64(len(data))); err != nil || !changed {
		t.Fatal(changed, err)
	}
	out, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != len(data) || bytes.Contains(out, secret) || bytes.Contains(out, []byte("SN123456")) || !bytes.Contains(out, frames) || !bytes.Contains(out, []byte("vide")) {
		t.Fatalf("%q", out)
	}
	if changed, err := cleanMP4(context.Background(), f, int64(len(data))); err != nil || changed {
		t.Fatal("second run", changed, err)
	}
}

// Files made to use up memory: a turned 16-bit picture, one of 40 megapixels in the api, and millions of markers.
func TestCleanStaysWithinMemory(t *testing.T) {
	big := func(img image.Image) []byte {
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		b := buf.Bytes()
		return slices.Concat(b[:33], pngChunk("eXIf", exifBlock(6)), b[33:])
	}
	deep := big(image.NewRGBA64(image.Rect(0, 0, 8000, 5000)))
	flat := big(image.NewRGBA(image.Rect(0, 0, 8000, 5000)))
	markers := append([]byte{0xFF, 0xD8}, bytes.Repeat([]byte{0xFF, 0xD0}, 10<<20)...)
	allocated := func(f func()) uint64 {
		var a, b runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&a)
		f()
		runtime.ReadMemStats(&b)
		return (b.TotalAlloc - a.TotalAlloc) >> 20
	}
	// The api never decodes; the worker leaves a picture that is too large to turn with its tag.
	for _, c := range []struct {
		name    string
		data    []byte
		turn    bool
		pending bool
	}{{"16-bit in the api", deep, false, false}, {"16-bit in the worker", deep, true, false}, {"8-bit in the api", flat, false, true}} {
		var out cleanedImage
		mb := allocated(func() {
			var err error
			if out, err = cleanImage(c.data, "image/png", 20<<20, c.turn); err != nil {
				t.Fatal(err)
			}
		})
		if mb > 50 || out.turned || out.pending != c.pending {
			t.Fatalf("%s: %d MB allocated, turned %v pending %v", c.name, mb, out.turned, out.pending)
		}
	}
	mb := allocated(func() {
		if _, err := cleanImage(markers, "image/jpeg", 20<<20, false); err == nil {
			t.Fatal("millions of markers accepted")
		}
	})
	if mb > 20 {
		t.Fatal("markers", mb, "MB")
	}
}

// A turned picture is encoded again. It may come out larger than the upload, but never larger than a picture may be:
// every later read stops at that size.
func TestATurnedPictureStaysWithinTheSizeLimit(t *testing.T) {
	noise := image.NewRGBA(image.Rect(0, 0, 400, 300))
	r := uint32(1)
	for i := range noise.Pix {
		r = r*1664525 + 1013904223
		noise.Pix[i] = byte(r >> 24)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, noise, &jpeg.Options{Quality: 60}); err != nil {
		t.Fatal(err)
	}
	plain := buf.Bytes()
	data := slices.Concat(plain[:2], jpegSegment(0xE1, append([]byte("Exif\x00\x00"), exifBlock(6)...)), jpegSegment(0xE2, profile), plain[2:])
	limit := int64(len(data)) * 11 / 10
	out, err := cleanImage(data, "image/jpeg", limit, true)
	if err != nil {
		t.Fatal(err)
	}
	if !out.turned || int64(len(out.data)) > limit {
		t.Fatalf("turned %v, %d bytes, want at most %d", out.turned, len(out.data), limit)
	}
	if b := pixels(t, out.data).Bounds(); b.Dx() != 300 || b.Dy() != 400 {
		t.Fatal("not turned", b)
	}
}
