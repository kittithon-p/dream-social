package media

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestPlanFor(t *testing.T) {
	ok := VideoInfo{DurationMs: 5000, Width: 1080, Height: 1920, VideoCodec: "h264", AudioCodec: "aac", FrameRate: "30/1", BaseFrameRate: "30/1",
		PixelFormat: "yuv420p", PixelAspect: "1:1", AudioRate: 48000, AudioChannels: 2, FastStart: true}
	with := func(change func(*VideoInfo)) VideoInfo {
		v := ok
		change(&v)
		return v
	}
	for name, c := range map[string]struct {
		in     VideoInfo
		action string
		reason string
	}{
		"fits":         {ok, ActionNone, ""},
		"no sound":     {with(func(v *VideoInfo) { v.AudioCodec = "" }), ActionNone, ""},
		"hevc":         {with(func(v *VideoInfo) { v.VideoCodec = "hevc" }), ActionTranscode, "video_codec"},
		"10 bit":       {with(func(v *VideoInfo) { v.PixelFormat = "yuv420p10le" }), ActionTranscode, "pixel_format"},
		"4k":           {with(func(v *VideoInfo) { v.Width, v.Height = 3840, 2160 }), ActionTranscode, "resolution"},
		"120 fps":      {with(func(v *VideoInfo) { v.FrameRate, v.BaseFrameRate = "120/1", "120/1" }), ActionTranscode, "frame_rate"},
		"variable":     {with(func(v *VideoInfo) { v.FrameRate = "2997/110" }), ActionTranscode, "variable_frame_rate"},
		"interlaced":   {with(func(v *VideoInfo) { v.FieldOrder = "tt" }), ActionTranscode, "interlaced"},
		"anamorphic":   {with(func(v *VideoInfo) { v.PixelAspect = "4:3" }), ActionTranscode, "pixel_aspect"},
		"bit rate":     {with(func(v *VideoInfo) { v.BitRate = 40_000_000 }), ActionTranscode, "bit_rate"},
		"mp3 sound":    {with(func(v *VideoInfo) { v.AudioCodec = "mp3" }), ActionAudio, "audio_codec"},
		"quicktime":    {with(func(v *VideoInfo) { v.Brand = "qt" }), ActionRemux, "container"},
		"moov at end":  {with(func(v *VideoInfo) { v.FastStart = false }), ActionRemux, "moov_at_end"},
		"edit list":    {with(func(v *VideoInfo) { v.EditList = true }), ActionRemux, "edit_list"},
		"data track":   {with(func(v *VideoInfo) { v.ExtraStreams = true }), ActionRemux, "extra_streams"},
		"gps position": {with(func(v *VideoInfo) { v.UserMetadata = true }), ActionRemux, "metadata"},
	} {
		p := PlanFor(c.in)
		if p.Action != c.action || (c.reason != "" && !slices.Contains(p.Reasons, c.reason)) {
			t.Errorf("%s: %+v", name, p)
		}
	}
	if p := PlanFor(with(func(v *VideoInfo) { v.Width, v.Height, v.VideoCodec = 3840, 2160, "hevc" })); p.Width != 1920 || p.Height != 1080 {
		t.Errorf("target = %dx%d", p.Width, p.Height)
	}
	if p := PlanFor(with(func(v *VideoInfo) { v.FrameRate, v.BaseFrameRate = "15/1", "15/1" })); p.FrameRate != 30 {
		t.Errorf("slow video = %v fps", p.FrameRate)
	}
}

func box(name string, body ...byte) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(8+len(body))) //nolint:gosec // test data
	return append(append(b, name...), body...)
}

func TestReadLayout(t *testing.T) {
	write := func(parts ...[]byte) string {
		p := filepath.Join(t.TempDir(), "v.mp4")
		if err := os.WriteFile(p, slices.Concat(parts...), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	moov := box("moov", box("trak", box("edts", box("elst", 0, 0, 0, 0)...)...)...)
	got, err := readLayout(write(box("ftyp"), box("mdat", 1, 2, 3), moov))
	if err != nil || got.FastStart || !got.EditList {
		t.Fatalf("moov at the end with an edit list: %+v %v", got, err)
	}
	got, err = readLayout(write(box("ftyp"), box("moov", box("trak")...), box("mdat", 1)))
	if err != nil || !got.FastStart || got.EditList {
		t.Fatalf("fast start: %+v %v", got, err)
	}
	// Sizes that lie end the scan instead of looping or reading past the file.
	for _, bad := range [][]byte{{0, 0, 0, 3, 'm', 'o', 'o', 'v'}, {255, 255, 255, 255, 'm', 'd', 'a', 't'}, {0, 0, 0, 1, 'm', 'd', 'a', 't', 255, 255, 255, 255, 255, 255, 255, 255}} {
		if _, err := readLayout(write(bad)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestVerifyRotationAndExtraStreams(t *testing.T) {
	src := VideoInfo{VideoCodec: "h264", DurationMs: 1000, Width: 100, Height: 100, Rotation: 180}
	if why := verify(src, VideoInfo{VideoCodec: "h264", DurationMs: 1000, Width: 100, Height: 100}, Plan{Action: ActionRemux}); why != "rotation" {
		t.Fatalf("a lost half turn passed: %q", why)
	}
	for _, raw := range []string{
		`{"streams":[{"codec_type":"video","codec_name":"h264","width":2,"height":2},{"codec_type":"data"}]}`,
		`{"streams":[{"codec_type":"video","codec_name":"h264","width":2,"height":2}],"chapters":[{}]}`,
	} {
		if i, err := parseFFprobe([]byte(raw)); err != nil || !i.ExtraStreams {
			t.Fatalf("%s: %+v %v", raw, i, err)
		}
	}
}
