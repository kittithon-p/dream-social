package media

// ffprobe and ffmpeg. Every input is hostile: no shell, fixed arguments, the demuxer is forced to MP4/MOV and only
// local files may be opened, the environment is empty and the whole process group dies with its context.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// ErrProbeUnavailable is returned by processors that cannot do the work (ffmpeg not installed).
var ErrProbeUnavailable = errors.New("media: video processing unavailable")

// errInterrupted marks failures that say nothing about the file: killed, timed out, out of disk or memory.
var errInterrupted = errors.New("media: video processing interrupted")

// VideoInfo is what the worker records about a video. Width and height are as displayed (after rotation).
type VideoInfo struct {
	DurationMs    int    `json:"duration_ms"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	VideoCodec    string `json:"video_codec,omitempty"`
	AudioCodec    string `json:"audio_codec,omitempty"`
	FrameRate     string `json:"frame_rate,omitempty"`
	BaseFrameRate string `json:"base_frame_rate,omitempty"`
	FormatName    string `json:"format_name,omitempty"`
	Brand         string `json:"brand,omitempty"`
	PixelFormat   string `json:"pixel_format,omitempty"`
	PixelAspect   string `json:"pixel_aspect,omitempty"`
	FieldOrder    string `json:"field_order,omitempty"`
	ColorTransfer string `json:"color_transfer,omitempty"`
	BitRate       int    `json:"bit_rate,omitempty"`
	AudioRate     int    `json:"audio_rate,omitempty"`
	AudioChannels int    `json:"audio_channels,omitempty"`
	Rotation      int    `json:"rotation,omitempty"`
	FastStart     bool   `json:"fast_start"`
	EditList      bool   `json:"edit_list,omitempty"`
	// UserMetadata is set when the file carries tags such as the place it was recorded.
	UserMetadata bool `json:"user_metadata,omitempty"`
	// ExtraStreams is set when there is more than one picture and one sound track, or chapters: cameras record the
	// position in such tracks.
	ExtraStreams bool `json:"extra_streams,omitempty"`
}

// VideoProcessor inspects videos, renders a poster frame and converts them.
type VideoProcessor interface {
	Name() string
	Probe(ctx context.Context, path string) (VideoInfo, error)
	// Thumbnail returns a JPEG frame, or ErrProbeUnavailable.
	Thumbnail(ctx context.Context, path string) ([]byte, error)
	// CanConvert reports whether Convert is able to carry out the plan.
	CanConvert(p Plan) bool
	// Convert writes an MP4 to out according to the plan.
	Convert(ctx context.Context, in, out string, p Plan) error
}

// NewVideoProcessor returns FFmpeg when ffprobe is on PATH, otherwise Noop.
func NewVideoProcessor() VideoProcessor {
	probe, err := exec.LookPath("ffprobe")
	if err != nil {
		return Noop{}
	}
	f := FFmpeg{FFprobe: probe, Timeout: 2 * time.Minute}
	if ff, err := exec.LookPath("ffmpeg"); err == nil {
		f.FFmpeg = ff
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		out, _ := run(ctx, ff, "-hide_banner", "-filters")
		f.ToneMap = bytes.Contains(out, []byte(" zscale ")) && bytes.Contains(out, []byte(" tonemap "))
	}
	return f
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

// CanConvert implements VideoProcessor.
func (Noop) CanConvert(Plan) bool { return false }

// Convert implements VideoProcessor.
func (Noop) Convert(context.Context, string, string, Plan) error { return ErrProbeUnavailable }

// FFmpeg runs the ffmpeg tools found at start-up.
type FFmpeg struct {
	FFprobe string
	FFmpeg  string
	// ToneMap is set when the build can turn HDR into SDR.
	ToneMap bool
	// Timeout of probing and posters; conversions use the caller's deadline.
	Timeout time.Duration
}

// Name implements VideoProcessor.
func (FFmpeg) Name() string { return "ffmpeg" }

// limited keeps the first max bytes written to it.
type limited struct {
	buf bytes.Buffer
	max int
}

func (l *limited) Write(p []byte) (int, error) {
	if room := l.max - l.buf.Len(); room > 0 {
		l.buf.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

// run executes one tool at low priority and returns its standard output.
func run(ctx context.Context, bin string, args ...string) ([]byte, error) {
	// G204: the binary comes from exec.LookPath, the arguments are fixed apart from paths of our own temp files.
	cmd := exec.CommandContext(ctx, bin, args...) //nolint:gosec // see above
	out, stderr := &limited{max: 8 << 20}, &limited{max: 4 << 10}
	cmd.Stdout, cmd.Stderr = out, stderr
	cmd.Env = []string{}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("%w: %w", errInterrupted, err)
	}
	_ = syscall.Setpriority(syscall.PRIO_PROCESS, cmd.Process.Pid, 10)
	err := cmd.Wait()
	if err == nil {
		return out.buf.Bytes(), nil
	}
	msg := strings.TrimSpace(stderr.buf.String())
	var exit *exec.ExitError
	killed := errors.As(err, &exit) && exit.ExitCode() == -1
	if ctx.Err() != nil || killed || strings.Contains(msg, "No space left") || strings.Contains(msg, "Cannot allocate memory") {
		return nil, fmt.Errorf("%w: %w", errInterrupted, err)
	}
	return nil, fmt.Errorf("%w: %.300s", err, msg)
}

// input are the options that must precede every input file. Uploads are MP4 or MOV only, so nothing else is read,
// which shuts out playlists and other formats that can point at further files or addresses.
func input(path string) []string {
	return []string{"-protocol_whitelist", "file", "-f", "mov", "-enable_drefs", "0", "-use_absolute_path", "0", "-i", "file:" + path}
}

func (f FFmpeg) deadline(ctx context.Context) (context.Context, context.CancelFunc) {
	t := f.Timeout
	if t <= 0 {
		t = 2 * time.Minute
	}
	return context.WithTimeout(ctx, t)
}

// Probe implements VideoProcessor.
func (f FFmpeg) Probe(ctx context.Context, path string) (VideoInfo, error) {
	ctx, cancel := f.deadline(ctx)
	defer cancel()
	args := append([]string{"-v", "error", "-print_format", "json", "-show_format", "-show_streams", "-show_chapters"}, input(path)...)
	out, err := run(ctx, f.FFprobe, args...)
	if err != nil {
		return VideoInfo{}, fmt.Errorf("ffprobe: %w", err)
	}
	info, err := parseFFprobe(out)
	if err != nil {
		return info, err
	}
	layout, err := readLayout(path)
	info.FastStart, info.EditList = layout.FastStart, layout.EditList
	return info, err
}

// harmlessTags describe the container itself.
var harmlessTags = map[string]bool{"major_brand": true, "minor_version": true, "compatible_brands": true, "encoder": true}

func parseFFprobe(raw []byte) (VideoInfo, error) {
	var doc struct {
		Chapters []json.RawMessage `json:"chapters"`
		Streams  []struct {
			CodecType     string `json:"codec_type"`
			CodecName     string `json:"codec_name"`
			Width         int    `json:"width"`
			Height        int    `json:"height"`
			AvgFrameRate  string `json:"avg_frame_rate"`
			RFrameRate    string `json:"r_frame_rate"`
			PixFmt        string `json:"pix_fmt"`
			SAR           string `json:"sample_aspect_ratio"`
			FieldOrder    string `json:"field_order"`
			ColorTransfer string `json:"color_transfer"`
			SampleRate    string `json:"sample_rate"`
			Channels      int    `json:"channels"`
			Tags          struct {
				Rotate string `json:"rotate"`
			} `json:"tags"`
			Disposition struct {
				AttachedPic int `json:"attached_pic"`
			} `json:"disposition"`
			SideDataList []struct {
				Rotation int `json:"rotation"`
			} `json:"side_data_list"`
		} `json:"streams"`
		Format struct {
			Duration   string            `json:"duration"`
			FormatName string            `json:"format_name"`
			BitRate    string            `json:"bit_rate"`
			Tags       map[string]string `json:"tags"`
		} `json:"format"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return VideoInfo{}, fmt.Errorf("ffprobe: bad json: %w", err)
	}
	info := VideoInfo{FormatName: doc.Format.FormatName, Brand: strings.TrimSpace(doc.Format.Tags["major_brand"])}
	if d, err := strconv.ParseFloat(doc.Format.Duration, 64); err == nil && d >= 0 && d < 1e7 {
		info.DurationMs = int(d * 1000)
	}
	info.BitRate, _ = strconv.Atoi(doc.Format.BitRate)
	for k := range doc.Format.Tags {
		if !harmlessTags[strings.ToLower(k)] {
			info.UserMetadata = true
		}
	}
	info.ExtraStreams = len(doc.Chapters) > 0
	for _, s := range doc.Streams {
		switch {
		case s.CodecType == "video" && info.VideoCodec == "" && s.Disposition.AttachedPic == 0:
			info.VideoCodec, info.Width, info.Height, info.FrameRate, info.BaseFrameRate = s.CodecName, s.Width, s.Height, s.AvgFrameRate, s.RFrameRate
			info.PixelFormat, info.PixelAspect, info.FieldOrder, info.ColorTransfer = s.PixFmt, s.SAR, s.FieldOrder, s.ColorTransfer
			rot := 0
			if v, err := strconv.Atoi(s.Tags.Rotate); err == nil {
				rot = v
			}
			for _, sd := range s.SideDataList {
				if sd.Rotation != 0 {
					rot = sd.Rotation
				}
			}
			info.Rotation = rot
			if rot%180 != 0 { // portrait phone videos are stored landscape with a rotation flag
				info.Width, info.Height = info.Height, info.Width
				if n, d, ok := strings.Cut(info.PixelAspect, ":"); ok {
					info.PixelAspect = d + ":" + n
				}
			}
		case s.CodecType == "audio" && info.AudioCodec == "":
			info.AudioCodec, info.AudioChannels = s.CodecName, s.Channels
			info.AudioRate, _ = strconv.Atoi(s.SampleRate)
		default:
			info.ExtraStreams = true
		}
	}
	if info.VideoCodec == "" || info.Width <= 0 || info.Height <= 0 {
		return info, errors.New("ffprobe: no video stream")
	}
	return info, nil
}

// Thumbnail implements VideoProcessor: the frame at one second (the first for shorter videos), longest side 1920.
func (f FFmpeg) Thumbnail(ctx context.Context, path string) ([]byte, error) {
	if f.FFmpeg == "" {
		return nil, ErrProbeUnavailable
	}
	ctx, cancel := f.deadline(ctx)
	defer cancel()
	var last error
	for _, at := range []string{"1", "0"} {
		args := []string{"-v", "error", "-nostdin", "-threads", "2", "-ss", at}
		args = append(args, input(path)...)
		args = append(args, "-map", "0:v:0", "-frames:v", "1", "-vf", "scale='if(gt(iw,ih),min(1920,iw),-2)':'if(gt(iw,ih),-2,min(1920,ih))'",
			"-f", "image2", "-c:v", "mjpeg", "-q:v", "3", "pipe:1")
		out, err := run(ctx, f.FFmpeg, args...)
		if err == nil && len(out) > 0 {
			return out, nil
		}
		last = err
	}
	return nil, fmt.Errorf("ffmpeg poster: %w", errors.Join(last, errors.New("no frame")))
}

// CanConvert implements VideoProcessor.
func (f FFmpeg) CanConvert(p Plan) bool { return f.FFmpeg != "" && (!p.HDR || f.ToneMap) }

func convertArgs(in, out string, p Plan) []string {
	args := []string{"-v", "error", "-nostdin", "-y", "-threads", "2"}
	args = append(args, input(in)...)
	// Only the first picture and sound track; no subtitles, data tracks, chapters or tags (phones record positions).
	args = append(args, "-map", "0:v:0", "-map", "0:a:0?", "-sn", "-dn", "-map_metadata", "-1", "-map_metadata:s:v", "-1",
		"-map_metadata:s:a", "-1", "-map_chapters", "-1")
	switch p.Action {
	case ActionTranscode:
		var filters []string
		if p.Deinterlace {
			filters = append(filters, "bwdif")
		}
		if p.HDR {
			filters = append(filters, "zscale=t=linear:npl=100", "format=gbrpf32le", "zscale=p=bt709", "tonemap=tonemap=hable:desat=0",
				"zscale=t=bt709:m=bt709:r=tv")
		}
		filters = append(filters, fmt.Sprintf("scale=%d:%d", p.Width, p.Height), "setsar=1", "format=yuv420p")
		args = append(args, "-vf", strings.Join(filters, ","))
		if p.FrameRate > 0 {
			args = append(args, "-r", strconv.FormatFloat(p.FrameRate, 'f', 3, 64))
		}
		gop := strconv.Itoa(max(int(p.FrameRate*2), 48))
		args = append(args, "-c:v", "libx264", "-preset", "veryfast", "-crf", "22", "-maxrate", "20M", "-bufsize", "40M", "-profile:v", "high",
			"-g", gop, "-flags", "+cgop", "-c:a", "aac", "-b:a", "128k", "-ar", "48000", "-ac", "2")
	case ActionAudio:
		args = append(args, "-c:v", "copy", "-c:a", "aac", "-b:a", "128k", "-ar", "48000", "-ac", "2")
	default:
		args = append(args, "-c", "copy")
	}
	// -t and -fs are only a safety net above the limits checked before: a cut output is refused by verify.
	return append(args, "-t", strconv.Itoa(int((maxInputDuration + time.Minute).Seconds())), "-fs", "4G",
		"-use_editlist", "0", "-map_metadata", "-1", "-map_chapters", "-1", "-movflags", "+faststart", "-f", "mp4", "file:"+out)
}

// Convert implements VideoProcessor.
func (f FFmpeg) Convert(ctx context.Context, in, out string, p Plan) error {
	if !f.CanConvert(p) {
		return ErrProbeUnavailable
	}
	if _, err := run(ctx, f.FFmpeg, convertArgs(in, out, p)...); err != nil {
		return fmt.Errorf("ffmpeg: %w", err)
	}
	return nil
}
