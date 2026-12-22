package media

// These run real ffmpeg and are skipped where it is not installed.

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func ffmpegTools(t *testing.T) FFmpeg {
	t.Helper()
	f, ok := NewVideoProcessor().(FFmpeg)
	if !ok || f.FFmpeg == "" {
		t.Skip("ffmpeg not installed")
	}
	return f
}

// sample makes a test clip: 2 seconds of picture and tone with the given extra output options.
func sample(t *testing.T, f FFmpeg, name, size string, extra ...string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), name)
	args := []string{"-v", "error", "-f", "lavfi", "-i", "testsrc=size=" + size + ":rate=30:duration=2", "-f", "lavfi", "-i", "sine=duration=2"}
	args = append(args, extra...)
	if b, err := exec.Command(f.FFmpeg, append(args, out)...).CombinedOutput(); err != nil { //nolint:gosec // test
		t.Skipf("cannot build the sample: %v %s", err, b)
	}
	return out
}

func convert(t *testing.T, f FFmpeg, in string) (VideoInfo, VideoInfo, Plan) {
	t.Helper()
	ctx := context.Background()
	src, err := f.Probe(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	p := PlanFor(src)
	out := filepath.Join(t.TempDir(), "out.mp4")
	if err := f.Convert(ctx, in, out, p); err != nil {
		t.Fatal(err)
	}
	got, err := f.Probe(ctx, out)
	if err != nil {
		t.Fatal(err)
	}
	if why := verify(src, got, p); why != "" {
		t.Fatalf("refused: %s (%+v -> %+v, %+v)", why, src, got, p)
	}
	if again := PlanFor(got); again.Action != ActionNone {
		t.Fatalf("the result still needs %+v: %+v", again, got)
	}
	return src, got, p
}

func TestFFmpegConversions(t *testing.T) {
	f := ffmpegTools(t)
	t.Run("hevc 10 bit 4k", func(t *testing.T) {
		_, got, p := convert(t, f, sample(t, f, "a.mov", "2560x1440", "-c:v", "libx265", "-pix_fmt", "yuv420p10le", "-c:a", "aac"))
		if p.Action != ActionTranscode || got.Width != 1920 || got.Height != 1080 {
			t.Fatalf("%+v %+v", p, got)
		}
	})
	t.Run("quicktime with location and moov at the end", func(t *testing.T) {
		src, got, p := convert(t, f, sample(t, f, "b.mov", "640x360", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-ar", "44100", "-metadata", "location=+13.7563+100.5018/"))
		if p.Action != ActionRemux || !src.UserMetadata || got.UserMetadata || !got.FastStart || got.EditList {
			t.Fatalf("%+v %+v %+v", p, src, got)
		}
	})
	t.Run("rotation is kept", func(t *testing.T) {
		base := sample(t, f, "c.mp4", "640x360", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac")
		rotated := filepath.Join(t.TempDir(), "r.mov")
		if b, err := exec.Command(f.FFmpeg, "-v", "error", "-display_rotation", "90", "-i", base, "-c", "copy", rotated).CombinedOutput(); err != nil { //nolint:gosec // test
			t.Skipf("cannot rotate: %v %s", err, b)
		}
		src, got, p := convert(t, f, rotated)
		if src.Width != 360 || got.Width != 360 || got.Height != 640 {
			t.Fatalf("%+v: %dx%d -> %dx%d", p, src.Width, src.Height, got.Width, got.Height)
		}
	})
	t.Run("broken files are refused", func(t *testing.T) {
		whole, err := os.ReadFile(sample(t, f, "d.mp4", "320x240", "-c:v", "libx264", "-c:a", "aac"))
		if err != nil {
			t.Fatal(err)
		}
		cut := filepath.Join(t.TempDir(), "cut.mp4")
		if err := os.WriteFile(cut, whole[:len(whole)/3], 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := f.Probe(context.Background(), cut); err == nil || errors.Is(err, errInterrupted) {
			t.Fatalf("truncated file: %v", err)
		}
	})
	t.Run("a playlist is not followed", func(t *testing.T) {
		list := filepath.Join(t.TempDir(), "list.mp4")
		if err := os.WriteFile(list, []byte("#EXTM3U\n#EXTINF:2,\nfile:///etc/passwd\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if info, err := f.Probe(context.Background(), list); err == nil {
			t.Fatalf("a playlist was read: %+v", info)
		}
	})
	t.Run("a killed conversion is not a broken file", func(t *testing.T) {
		in := sample(t, f, "e.mp4", "1280x720", "-c:v", "libx265", "-c:a", "aac")
		src, err := f.Probe(context.Background(), in)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
		defer cancel()
		err = f.Convert(ctx, in, filepath.Join(t.TempDir(), "out.mp4"), PlanFor(src))
		if !errors.Is(err, errInterrupted) || !strings.Contains(err.Error(), "ffmpeg") {
			t.Fatalf("err = %v", err)
		}
	})
}
