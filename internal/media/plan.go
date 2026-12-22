package media

// What a video needs to be accepted everywhere. One rendition serves all platforms because the destinations are not
// known at upload time; the targets come from docs/SOCIAL_API_MATRIX.md and docs/research/meta-apis.md. Duration, file
// size and aspect ratio limits are not fixed here (nothing is trimmed or cropped): the post validator reports those.

import (
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	maxSide       = 1920
	minFrameRate  = 23.0
	maxFrameRate  = 60.0
	maxBitRate    = 25_000_000
	maxAudioRate  = 48_000
	durationSlack = 500 // ms a converted file may differ from its source

	// Sources beyond these are kept as they are: decoding them is not worth the memory and time.
	maxInputSide     = 4096
	maxInputPixels   = 4096 * 2304
	maxInputDuration = 30 * time.Minute
)

// Actions of a plan, from nothing to a full re-encode.
const (
	ActionNone      = ""
	ActionRemux     = "remux"     // copy both streams into a clean MP4
	ActionAudio     = "audio"     // copy the picture, re-encode the sound
	ActionTranscode = "transcode" // re-encode
)

// Plan says what to do with a video and why.
type Plan struct {
	Action  string   `json:"action"`
	Reasons []string `json:"reasons,omitempty"`
	// Target picture of a transcode.
	Width       int     `json:"width,omitempty"`
	Height      int     `json:"height,omitempty"`
	FrameRate   float64 `json:"frame_rate,omitempty"`
	HDR         bool    `json:"hdr,omitempty"`
	Deinterlace bool    `json:"deinterlace,omitempty"`
}

// rate parses an ffprobe fraction such as "30000/1001".
func rate(s string) float64 {
	n, d, ok := strings.Cut(s, "/")
	a, err := strconv.ParseFloat(n, 64)
	if err != nil {
		return 0
	}
	if !ok {
		return a
	}
	b, err := strconv.ParseFloat(d, 64)
	if err != nil || b == 0 {
		return 0
	}
	return a / b
}

// pixelAspect returns width/height of one pixel, 1 when unknown.
func pixelAspect(s string) float64 {
	v := rate(strings.Replace(s, ":", "/", 1))
	if v <= 0 {
		return 1
	}
	return v
}

// TooLarge reports a source that is not decoded at all.
func (i VideoInfo) TooLarge() bool {
	return i.Width > maxInputSide || i.Height > maxInputSide || i.Width*i.Height > maxInputPixels ||
		time.Duration(i.DurationMs)*time.Millisecond > maxInputDuration
}

func even(v float64) int { return max(2, int(math.Round(v/2))*2) }

// PlanFor decides what the video needs.
func PlanFor(i VideoInfo) Plan {
	var video, audio, container []string
	add := func(list *[]string, bad bool, reason string) {
		if bad {
			*list = append(*list, reason)
		}
	}
	fps, base := rate(i.FrameRate), rate(i.BaseFrameRate)
	hdr := i.ColorTransfer == "smpte2084" || i.ColorTransfer == "arib-std-b67"
	interlaced := i.FieldOrder != "" && i.FieldOrder != "progressive" && i.FieldOrder != "unknown"
	aspect := pixelAspect(i.PixelAspect)
	add(&video, i.VideoCodec != "h264", "video_codec")
	add(&video, i.PixelFormat != "yuv420p", "pixel_format")
	add(&video, hdr, "hdr")
	add(&video, interlaced, "interlaced")
	add(&video, math.Abs(aspect-1) > 0.001, "pixel_aspect")
	add(&video, max(i.Width, i.Height) > maxSide, "resolution")
	add(&video, i.Width%2 != 0 || i.Height%2 != 0, "odd_dimensions")
	add(&video, fps > maxFrameRate+0.01 || (fps > 0 && fps < minFrameRate), "frame_rate")
	add(&video, fps > 0 && base > 0 && math.Abs(base-fps)/fps > 0.02, "variable_frame_rate")
	add(&video, i.BitRate > maxBitRate, "bit_rate")
	add(&audio, i.AudioCodec != "" && i.AudioCodec != "aac", "audio_codec")
	add(&audio, i.AudioRate > maxAudioRate, "audio_sample_rate")
	add(&audio, i.AudioChannels > 2, "audio_channels")
	add(&container, i.Brand == "qt", "container")
	add(&container, !i.FastStart, "moov_at_end")
	add(&container, i.EditList, "edit_list")
	add(&container, i.UserMetadata, "metadata")
	add(&container, i.ExtraStreams, "extra_streams")
	p := Plan{Reasons: append(append(video, audio...), container...)}
	switch {
	case len(video) > 0:
		p.Action = ActionTranscode
		w, h := float64(i.Width)*aspect, float64(i.Height)
		if s := maxSide / max(w, h); s < 1 {
			w, h = w*s, h*s
		}
		p.Width, p.Height, p.HDR, p.Deinterlace = even(w), even(h), hdr, interlaced
		p.FrameRate = fps
		switch {
		case fps > maxFrameRate:
			p.FrameRate = maxFrameRate
		case fps < minFrameRate:
			p.FrameRate = 30
		}
	case len(audio) > 0:
		p.Action = ActionAudio
	case len(container) > 0:
		p.Action = ActionRemux
	}
	return p
}

// verify reports why a converted file must not replace its source. ffmpeg exits successfully when a safety limit cut
// the output short, so the result is measured, not assumed.
func verify(src, out VideoInfo, p Plan) string {
	switch {
	case out.VideoCodec != "h264":
		return "codec"
	case out.ExtraStreams || out.UserMetadata:
		return "metadata left in"
	case (src.AudioCodec == "") != (out.AudioCodec == ""):
		return "audio track"
	case p.Action == ActionTranscode && out.Rotation%360 != 0:
		return "rotation"
	case p.Action != ActionTranscode && (out.Rotation-src.Rotation)%360 != 0:
		return "rotation"
	case src.DurationMs-out.DurationMs > durationSlack || out.DurationMs-src.DurationMs > durationSlack:
		return "duration"
	case p.Action == ActionTranscode && (out.Width != p.Width || out.Height != p.Height):
		return "dimensions"
	case p.Action != ActionTranscode && (out.Width != src.Width || out.Height != src.Height):
		return "dimensions"
	}
	return ""
}
