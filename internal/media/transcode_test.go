package media_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"

	"github.com/kittithon-p/dream-social/internal/media"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/storage"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/store"
)

// hevc is a phone video: it needs a full conversion.
var hevc = media.VideoInfo{DurationMs: 10_000, Width: 1080, Height: 1920, VideoCodec: "hevc", AudioCodec: "aac", FrameRate: "30/1", BaseFrameRate: "30/1",
	PixelFormat: "yuv420p", AudioRate: 48000, AudioChannels: 2, FastStart: true}

// fakeVideo stands in for ffmpeg so that every way a conversion can end is reachable.
type fakeVideo struct {
	in, out    media.VideoInfo
	convertErr error
	converted  int
	probed     int
	crash      bool
}

func (f *fakeVideo) Name() string { return "fake" }
func (f *fakeVideo) Probe(_ context.Context, p string) (media.VideoInfo, error) {
	f.probed++
	if strings.HasSuffix(p, "out.mp4") {
		return f.out, nil
	}
	return f.in, nil
}
func (f *fakeVideo) Thumbnail(context.Context, string) ([]byte, error) {
	return nil, media.ErrProbeUnavailable
}
func (f *fakeVideo) CanConvert(media.Plan) bool { return true }
func (f *fakeVideo) Convert(_ context.Context, _, out string, _ media.Plan) error {
	f.converted++
	if f.crash {
		panic("out of memory")
	}
	if f.convertErr != nil {
		return f.convertErr
	}
	return os.WriteFile(out, []byte("converted"), 0o600)
}

func converted() media.VideoInfo {
	o := hevc
	o.VideoCodec = "h264"
	return o
}

type videoEnv struct {
	*mediaEnv
	t     *testing.T
	owner apitest.Owner
	video *fakeVideo
	asset media.AssetDTO
}

func newVideoEnv(t *testing.T, transcoding bool, v *fakeVideo) *videoEnv {
	me := &mediaEnv{}
	me.Env = apitest.New(t, func(e *apitest.Env, m apitest.Mounts) {
		local, err := storage.NewLocal(t.TempDir(), e.URL, bytes.Repeat([]byte{3}, 32))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = local.Close() })
		me.local = local
		me.svc = media.New(e.Pool, local, media.Config{MaxVideoBytes: 8 << 20, Transcoding: transcoding}, v, slog.New(slog.NewTextHandler(io.Discard, nil)))
		me.svc.Routes(m.WS)
		me.svc.FileRoutes(m.Root)
	})
	o := me.NewOwner("owner@example.com", nil)
	a := apitest.Data[completeResp](me.upload(o.C, o.WS, o.BrandA, "reel.mp4", "video/mp4", mp4Head("isom")).Expect(200)).Asset
	return &videoEnv{mediaEnv: me, t: t, owner: o, video: v, asset: a}
}

func (e *videoEnv) get() (media.AssetDTO, map[string]any) {
	e.t.Helper()
	a := apitest.Data[media.AssetDTO](e.owner.C.Do("GET", apitest.WS(e.owner.WS, "/media/"+e.asset.ID.String()), nil).Expect(200))
	var meta map[string]any
	_ = json.Unmarshal(a.Metadata, &meta)
	v, _ := meta["video"].(map[string]any)
	return a, v
}

func (e *videoEnv) transcode() error {
	payload, _ := json.Marshal(media.ProcessPayload{AssetID: e.asset.ID})
	return e.svc.HandleTranscodeEvent(context.Background(), store.OutboxEvent{ID: uuid.New(), Topic: media.TopicTranscode, Payload: payload})
}

func (e *videoEnv) queued() int {
	e.t.Helper()
	var n int
	if err := e.Pool.QueryRow(context.Background(), "SELECT count(*) FROM outbox_events WHERE topic = $1", media.TopicTranscode).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *videoEnv) process() {
	e.t.Helper()
	for range 2 { // delivered at least once
		if err := e.svc.Process(context.Background(), e.asset.ID); err != nil {
			e.t.Fatal(err)
		}
	}
}

func TestTranscodingOffOnlyWarns(t *testing.T) {
	e := newVideoEnv(t, false, &fakeVideo{in: hevc})
	e.process()
	a, v := e.get()
	if a.Status != "ready" || v["status"] != "unconverted" || v["reason"] != "transcoding_disabled" || e.queued() != 0 || e.video.converted != 0 {
		t.Fatalf("asset %s video %v queued %d", a.Status, v, e.queued())
	}
}

func TestConversionReplacesTheFileOnce(t *testing.T) {
	e := newVideoEnv(t, true, &fakeVideo{in: hevc, out: converted()})
	e.process()
	a, v := e.get()
	if a.Status != "processing" || v["status"] != "queued" || e.queued() != 1 || e.video.probed != 0 {
		t.Fatalf("the process without ffmpeg must only queue: %s %v probed %d", a.Status, v, e.video.probed)
	}
	for range 2 {
		if err := e.transcode(); err != nil {
			t.Fatal(err)
		}
	}
	got, v := e.get()
	if got.Status != "ready" || v["status"] != "converted" || got.StorageKey == a.StorageKey || !strings.HasSuffix(got.StorageKey, ".mp4") ||
		got.SizeBytes != int64(len("converted")) || e.video.converted != 1 || got.SHA256 == "" {
		t.Fatalf("converted = %+v %v (%d conversions)", got, v, e.video.converted)
	}
	if rc, err := e.local.Get(context.Background(), a.StorageKey); err != nil {
		t.Fatal("the original is gone: ", err)
	} else {
		_ = rc.Close()
	}
}

// ffmpeg reports success when a limit cuts its output: the result is measured and refused.
func TestCutOffConversionIsNeverUsed(t *testing.T) {
	short := converted()
	short.DurationMs = 6_000
	silent := converted()
	silent.AudioCodec = ""
	small := converted()
	small.Width = 540
	for name, out := range map[string]media.VideoInfo{"duration": short, "audio lost": silent, "size": small} {
		t.Run(name, func(t *testing.T) {
			e := newVideoEnv(t, true, &fakeVideo{in: hevc, out: out})
			e.process()
			if err := e.transcode(); err != nil {
				t.Fatal(err)
			}
			got, v := e.get()
			if got.Status != "ready" || v["status"] != "unconverted" || got.StorageKey != e.asset.StorageKey {
				t.Fatalf("a bad conversion was used: %+v %v", got, v)
			}
		})
	}
}

// run delivers the queued conversion event through the real outbox processor, as Asynq does on every retry.
func (e *videoEnv) run() (err error) {
	e.t.Helper()
	var id uuid.UUID
	if err := e.Pool.QueryRow(context.Background(), "SELECT id FROM outbox_events WHERE topic = $1", media.TopicTranscode).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	handlers := map[string]outbox.Handler{}
	e.svc.RegisterHandlers(handlers)
	proc := &outbox.Processor{Pool: e.Pool, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Handlers: handlers}
	payload, _ := json.Marshal(outbox.TaskPayload{EventID: id})
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("crashed: %v", p)
		}
	}()
	return proc.ProcessTask(context.Background(), asynq.NewTask(outbox.TaskType, payload))
}

// A transcoder that is killed, times out, runs out of disk or crashes leaves the asset unusable, not half converted;
// after four starts the upload is kept with a warning instead of staying "processing" for ever.
func TestInterruptedOrCrashingConversionIsGivenUp(t *testing.T) {
	for name, v := range map[string]*fakeVideo{
		"interrupted": {in: hevc, convertErr: fmt.Errorf("killed: %w", media.ErrInterrupted)},
		"crash":       {in: hevc, crash: true},
	} {
		t.Run(name, func(t *testing.T) {
			e := newVideoEnv(t, true, v)
			e.process()
			for range 3 {
				if err := e.run(); err == nil {
					t.Fatal("must be retried")
				}
				if a, _ := e.get(); a.Status != "processing" || a.StorageKey != e.asset.StorageKey {
					t.Fatalf("asset = %+v", a)
				}
			}
			err := e.run() // fourth start
			if v.crash {
				if err == nil {
					t.Fatal("expected the crash")
				}
				err = e.run() // the next delivery gives up without converting
			}
			if err != nil {
				t.Fatal(err)
			}
			a, got := e.get()
			if a.Status != "ready" || got["reason"] != "conversion_failed" || a.StorageKey != e.asset.StorageKey || v.converted != 4 {
				t.Fatalf("given up = %s %v after %d conversions", a.Status, got, v.converted)
			}
		})
	}
}

// Containers run read-only: queueing a video must not need a temp directory.
func TestQueueingWritesNoTempFile(t *testing.T) {
	e := newVideoEnv(t, true, &fakeVideo{in: hevc})
	t.Setenv("TMPDIR", "/nonexistent")
	e.process()
	if a, v := e.get(); v["status"] != "queued" || a.SHA256 == "" || e.queued() != 1 {
		t.Fatalf("%+v %v", a, v)
	}
}

// Conversions are apart from everything that sends posts: their own queue, which the main worker does not consume.
func TestConversionsHaveTheirOwnQueue(t *testing.T) {
	if q := outbox.QueueFor(media.TopicTranscode); q != outbox.QueueMedia || q == outbox.QueueFor(outbox.TopicEmailSend) || q == outbox.QueueFor("anything.else") {
		t.Fatalf("queue = %s", q)
	}
	raw, err := os.ReadFile("../../docker-compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	compose := string(raw)
	for _, want := range []string{"WORKER_QUEUES: critical,default,low", "WORKER_QUEUES: media", "profiles: [video]", "mem_limit:"} {
		if !strings.Contains(compose, want) {
			t.Errorf("docker-compose.yml lost %q", want)
		}
	}
}

func TestWarnsWhenNoTranscoderPicksUpWork(t *testing.T) {
	e := newVideoEnv(t, true, &fakeVideo{in: hevc, out: converted()})
	e.process()
	if a, _ := e.get(); a.Warning != "" {
		t.Fatalf("warned at once: %q", a.Warning)
	}
	e.svc.SetClock(func() time.Time { return time.Now().Add(time.Hour) })
	if a, _ := e.get(); a.Warning != media.WarningNoTranscoder {
		t.Fatalf("warning = %q", a.Warning)
	}
	if err := e.transcode(); err != nil {
		t.Fatal(err)
	}
	if a, _ := e.get(); a.Warning != "" {
		t.Fatalf("still warns after conversion: %q", a.Warning)
	}
}

// A full temporary disk is not the file's fault: it must not use up the conversion attempts, and a shortage that lasts
// ends with a reason that says so.
func TestFullDiskDoesNotUseUpConversionAttempts(t *testing.T) {
	v := &fakeVideo{in: hevc, out: converted()}
	e := newVideoEnv(t, true, v)
	e.process()
	resize := func(size int64) {
		if _, err := e.Pool.Exec(context.Background(), "UPDATE media_assets SET size_bytes = $2 WHERE id = $1", e.asset.ID, size); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Now()
	e.svc.SetClock(func() time.Time { return start })
	resize(1 << 55) // more than any disk has free
	for range 6 {
		if err := e.run(); err == nil {
			t.Fatal("must be retried")
		}
		if a, got := e.get(); a.Status != "processing" || got["attempts"] != nil {
			t.Fatalf("after a full disk: %s %v", a.Status, got)
		}
	}
	// Room again, and the conversion is cut off for another reason: the old shortage is forgotten.
	resize(1000)
	v.convertErr = fmt.Errorf("killed: %w", media.ErrInterrupted)
	if err := e.run(); err == nil {
		t.Fatal("must be retried")
	}
	if _, got := e.get(); got["disk_since"] != nil {
		t.Fatalf("the shortage is still remembered: %v", got)
	}
	v.convertErr = nil
	resize(1 << 55)
	if err := e.run(); err == nil {
		t.Fatal("must be retried")
	}
	v.converted = 0
	e.svc.SetClock(func() time.Time { return start.Add(16 * time.Minute) })
	if err := e.run(); err != nil {
		t.Fatal(err)
	}
	if a, got := e.get(); a.Status != "ready" || got["reason"] != "no_disk_space" || v.converted != 0 {
		t.Fatalf("given up = %s %v", a.Status, got)
	}
}
