package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"time"
)

// ErrProbeUnavailable is returned by processors that cannot inspect videos (ffprobe not installed).
var ErrProbeUnavailable = errors.New("media: video probing unavailable")

// VideoInfo is what the worker records about a video.
type VideoInfo struct {
	DurationMs int    `json:"duration_ms"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	VideoCodec string `json:"video_codec,omitempty"`
	AudioCodec string `json:"audio_codec,omitempty"`
	FrameRate  string `json:"frame_rate,omitempty"`
	FormatName string `json:"format_name,omitempty"`
}

// VideoProcessor inspects videos and renders a poster frame. Implementations: FFmpeg (when the binaries exist) and
// Noop (marks the asset ready with metadata.ffprobe = "unavailable").
type VideoProcessor interface {
	Name() string
	Probe(ctx context.Context, path string) (VideoInfo, error)
	// Thumbnail returns a JPEG frame, or ErrProbeUnavailable.
	Thumbnail(ctx context.Context, path string) ([]byte, error)
}

// NewVideoProcessor returns FFmpeg when ffprobe is on PATH, otherwise Noop.
func NewVideoProcessor() VideoProcessor {
	probe, err := exec.LookPath("ffprobe")
	if err != nil {
		return Noop{}
	}
	ff, _ := exec.LookPath("ffmpeg")
	return FFmpeg{FFprobe: probe, FFmpeg: ff, Timeout: 2 * time.Minute}
}

// Noop is used when FFmpeg is not installed.
type Noop struct{}

// Name implements VideoProcessor.
func (Noop) Name() string { return "noop" }

// Probe implements VideoProcessor.
func (Noop) Probe(context.Context, string) (VideoInfo, error) {
	return VideoInfo{}, ErrProbeUnavailable
}

// Thumbnail implements VideoProcessor.
func (Noop) Thumbnail(context.Context, string) ([]byte, error) { return nil, ErrProbeUnavailable }

// FFmpeg shells out to ffprobe/ffmpeg with argument arrays (no shell) restricted to the local file protocol.
type FFmpeg struct {
	FFprobe string
	FFmpeg  string
	Timeout time.Duration
}

// Name implements VideoProcessor.
func (FFmpeg) Name() string { return "ffmpeg" }

func (f FFmpeg) ctx(ctx context.Context) (context.Context, context.CancelFunc) {
	t := f.Timeout
	if t <= 0 {
		t = 2 * time.Minute
	}
	return context.WithTimeout(ctx, t)
}

// Probe implements VideoProcessor.
func (f FFmpeg) Probe(ctx context.Context, path string) (VideoInfo, error) {
	ctx, cancel := f.ctx(ctx)
	defer cancel()
	// G204: the binary path comes from exec.LookPath at startup and the file path is a temp file we created.
	cmd := exec.CommandContext(ctx, f.FFprobe, "-v", "error", "-protocol_whitelist", "file", "-print_format", "json", "-show_format", "-show_streams", "file:"+path) //nolint:gosec // see above
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		return VideoInfo{}, fmt.Errorf("ffprobe: %w: %.200s", err, stderr.String())
	}
	return parseFFprobe(out.Bytes())
}

func parseFFprobe(raw []byte) (VideoInfo, error) {
	var doc struct {
		Streams []struct {
			CodecType    string `json:"codec_type"`
			CodecName    string `json:"codec_name"`
			Width        int    `json:"width"`
			Height       int    `json:"height"`
			AvgFrameRate string `json:"avg_frame_rate"`
			Tags         struct {
				Rotate string `json:"rotate"`
			} `json:"tags"`
			SideDataList []struct {
				Rotation int `json:"rotation"`
			} `json:"side_data_list"`
		} `json:"streams"`
		Format struct {
			Duration   string `json:"duration"`
			FormatName string `json:"format_name"`
		} `json:"format"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return VideoInfo{}, fmt.Errorf("ffprobe: bad json: %w", err)
	}
	var info VideoInfo
	info.FormatName = doc.Format.FormatName
	if d, err := strconv.ParseFloat(doc.Format.Duration, 64); err == nil && d >= 0 {
		info.DurationMs = int(d * 1000)
	}
	for _, s := range doc.Streams {
		switch s.CodecType {
		case "video":
			if info.VideoCodec != "" {
				continue
			}
			info.VideoCodec, info.Width, info.Height, info.FrameRate = s.CodecName, s.Width, s.Height, s.AvgFrameRate
			rot := 0
			if v, err := strconv.Atoi(s.Tags.Rotate); err == nil {
				rot = v
			}
			for _, sd := range s.SideDataList {
				if sd.Rotation != 0 {
					rot = sd.Rotation
				}
			}
			if rot%180 != 0 { // portrait phone videos are stored landscape with a rotation flag
				info.Width, info.Height = info.Height, info.Width
			}
		case "audio":
			if info.AudioCodec == "" {
				info.AudioCodec = s.CodecName
			}
		}
	}
	if info.VideoCodec == "" {
		return info, errors.New("ffprobe: no video stream")
	}
	return info, nil
}

// Thumbnail implements VideoProcessor (frame at 1s, longest side 640px).
func (f FFmpeg) Thumbnail(ctx context.Context, path string) ([]byte, error) {
	if f.FFmpeg == "" {
		return nil, ErrProbeUnavailable
	}
	ctx, cancel := f.ctx(ctx)
	defer cancel()
	cmd := exec.CommandContext(ctx, f.FFmpeg, "-v", "error", "-protocol_whitelist", "file,pipe", "-ss", "1", "-i", "file:"+path, "-frames:v", "1", //nolint:gosec // G204: binary from LookPath, path is our temp file
		"-vf", "scale='min(640,iw)':-2", "-f", "image2", "-c:v", "mjpeg", "pipe:1")
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil || out.Len() == 0 {
		return nil, fmt.Errorf("ffmpeg thumbnail: %w: %.200s", err, stderr.String())
	}
	return out.Bytes(), nil
}
