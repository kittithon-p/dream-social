// Package errtrack reports backend errors to Sentry, or a compatible server such as GlitchTip, when SENTRY_DSN is set.
//
// It reads the log: every record at error level (recovered panics included) becomes an event. An event holds only the
// log message, which is a constant in the source (a test enforces it), the Go types of the error, the functions, files
// and lines of our own stack, the route pattern (for ErrorContext) and identifiers that are UUIDs or codes. Error texts, panic values,
// request data, host and user names are never included.
package errtrack

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/platform/tracing"
)

const (
	modulePath  = "github.com/kittithon-p/dream-social/"
	queueSize   = 64
	perMessage  = 5  // events of one message and place each minute
	perMinute   = 60 // events in total each minute
	maxFrames   = 40
	closeWithin = 3 * time.Second
)

// Reporter sends events in the background. A nil Reporter does nothing.
type Reporter struct {
	endpoint, auth, environment, release, service string

	client *http.Client
	queue  chan []byte
	done   chan struct{}
	closed atomic.Bool
	log    *slog.Logger // local only: must not be the logger this reporter wraps

	mu     sync.Mutex
	window time.Time
	total  int
	seen   map[string]int
	warned time.Time
}

// New returns nil when SENTRY_DSN is not set. The DSN is a secret and is never logged.
func New(getenv func(string) string, service, release string, local *slog.Logger) (*Reporter, error) {
	dsn := strings.TrimSpace(getenv("SENTRY_DSN"))
	if dsn == "" {
		return nil, nil
	}
	u, err := url.Parse(dsn)
	if err != nil || u.User == nil || u.User.Username() == "" || u.Host == "" {
		return nil, errors.New("SENTRY_DSN is not a DSN of the form https://key@host/project")
	}
	path := strings.Trim(u.Path, "/")
	prefix, project := "", path
	if i := strings.LastIndex(path, "/"); i >= 0 {
		prefix, project = "/"+path[:i], path[i+1:]
	}
	if project == "" {
		return nil, errors.New("SENTRY_DSN has no project")
	}
	endpoint := u.Scheme + "://" + u.Host + prefix + "/api/" + url.PathEscape(project) + "/envelope/"
	client, err := tracing.ExporterClient(endpoint)
	if err != nil {
		return nil, fmt.Errorf("SENTRY_DSN: %w", err)
	}
	r := &Reporter{endpoint: endpoint, auth: "Sentry sentry_version=7, sentry_client=dreamsocial/1, sentry_key=" + u.User.Username(),
		environment: strings.TrimSpace(getenv("SENTRY_ENVIRONMENT")), release: release, service: service,
		client: client, queue: make(chan []byte, queueSize), done: make(chan struct{}), log: local, seen: map[string]int{}}
	go r.run()
	return r, nil
}

// Close sends what is queued, for at most three seconds.
func (r *Reporter) Close() {
	if r == nil || r.closed.Swap(true) {
		return
	}
	r.mu.Lock()
	close(r.queue)
	r.mu.Unlock()
	select {
	case <-r.done:
	case <-time.After(closeWithin):
	}
}

func (r *Reporter) run() {
	defer close(r.done)
	for body := range r.queue {
		if err := r.send(body); err != nil && r.log != nil && time.Since(r.warned) >= time.Minute {
			r.warned = time.Now()
			r.log.Warn("errors could not be reported", "error_type", fmt.Sprintf("%T", err))
		}
	}
}

func (r *Reporter) send(body []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), tracing.ExportTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-sentry-envelope")
	req.Header.Set("X-Sentry-Auth", r.auth)
	res, err := r.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	if res.StatusCode >= http.StatusMultipleChoices {
		return errors.New("the error tracker refused the event")
	}
	return nil
}

// Logger wraps log so that its error records are also reported. With a nil Reporter it returns log itself.
func (r *Reporter) Logger(log *slog.Logger) *slog.Logger {
	if r == nil {
		return log
	}
	return slog.New(&handler{next: log.Handler(), r: r})
}

type handler struct {
	next    slog.Handler
	r       *Reporter
	attrs   []slog.Attr
	grouped bool
}

func (h *handler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	c := *h
	c.next = h.next.WithAttrs(attrs)
	if !h.grouped {
		c.attrs = append(append([]slog.Attr(nil), h.attrs...), attrs...)
	}
	return &c
}

func (h *handler) WithGroup(name string) slog.Handler {
	c := *h
	c.next = h.next.WithGroup(name)
	c.grouped = true // names inside a group mean something else: none of them are sent
	return &c
}

func (h *handler) Handle(ctx context.Context, rec slog.Record) error {
	if rec.Level >= slog.LevelError {
		h.r.capture(ctx, rec, h.attrs, h.grouped)
	}
	return h.next.Handle(ctx, rec)
}

type frame struct {
	Function string `json:"function"`
	Filename string `json:"filename"`
	Line     int    `json:"lineno"`
	InApp    bool   `json:"in_app"`
}

// stack is our own part of the call stack, oldest first as Sentry expects. No source lines and no variables.
func stack() []frame {
	pcs := make([]uintptr, 64)
	n := runtime.Callers(3, pcs)
	frames := runtime.CallersFrames(pcs[:n])
	var out []frame
	for {
		f, more := frames.Next()
		if name, ok := strings.CutPrefix(f.Function, modulePath); ok && !strings.HasPrefix(name, "internal/platform/errtrack.(") &&
			!strings.HasPrefix(name, "internal/platform/logging.") && len(out) < maxFrames {
			out = append(out, frame{Function: name, Filename: relative(f.File), Line: f.Line, InApp: true})
		}
		if !more {
			break
		}
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// ours reports whether the log call at pc is in this repository.
func ours(pc uintptr) bool {
	f, _ := runtime.CallersFrames([]uintptr{pc}).Next()
	return pc != 0 && (strings.HasPrefix(f.Function, modulePath) || strings.HasPrefix(f.Function, "main."))
}

// relative drops the directories above the repository, which can name the person who built the binary.
func relative(file string) string {
	for _, dir := range []string{"/internal/", "/cmd/"} {
		if i := strings.LastIndex(file, dir); i >= 0 {
			return file[i+1:]
		}
	}
	return file[strings.LastIndex(file, "/")+1:]
}

// errorTypes names the types in an error chain; the texts stay here.
func errorTypes(err error) string {
	var out []string
	for i := 0; err != nil && i < 8; i++ {
		out = append(out, fmt.Sprintf("%T", err))
		err = errors.Unwrap(err)
	}
	return strings.Join(out, " <- ")
}

var idKeys = map[string]bool{"request_id": true, "workspace_id": true, "post_id": true, "target_id": true, "job_id": true, "event_id": true, "account_id": true}
var codeKeys = map[string]bool{"provider": true, "code": true, "kind": true, "status": true}

func (r *Reporter) capture(ctx context.Context, rec slog.Record, with []slog.Attr, grouped bool) {
	tags := map[string]string{"service": r.service}
	detail := ""
	read := func(a slog.Attr) {
		v := a.Value.Resolve()
		switch {
		case idKeys[a.Key]:
			// the value must be a UUID: a request id, for one, can be chosen by the caller
			if id, err := uuid.Parse(v.String()); err == nil {
				tags[a.Key] = id.String()
			}
		case codeKeys[a.Key] && v.Kind() == slog.KindString:
			tags[a.Key] = tracing.Code(v.String())
		case a.Key == "topic" && v.Kind() == slog.KindString:
			tags[a.Key] = tracing.Code(strings.ReplaceAll(v.String(), ".", "_"))
		case a.Key == "err" || a.Key == "error":
			if err, ok := v.Any().(error); ok {
				detail = errorTypes(err)
			}
		case a.Key == "value" && rec.Message == "panic": // only the type of what was thrown
			if err, ok := v.Any().(error); ok {
				detail = errorTypes(err)
			} else {
				detail = fmt.Sprintf("%T", v.Any())
			}
		}
	}
	for _, a := range with {
		read(a)
	}
	if !grouped {
		rec.Attrs(func(a slog.Attr) bool { read(a); return true })
	}
	if ctx != nil {
		if rc := chi.RouteContext(ctx); rc != nil && rc.RoutePattern() != "" {
			tags["route"] = rc.RoutePattern()
		}
	}
	frames := stack()
	// The source test covers only our own log calls; a dependency logging through the default logger may put anything
	// into its message.
	message := rec.Message
	if !ours(rec.PC) {
		message = "error in a dependency"
	}
	place := message
	if len(frames) > 0 {
		top := frames[len(frames)-1]
		place += fmt.Sprintf("@%s:%d", top.Filename, top.Line)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed.Load() {
		return
	}
	if time.Since(r.window) >= time.Minute {
		r.window, r.total, r.seen = time.Now(), 0, map[string]int{}
	}
	if r.total >= perMinute || r.seen[place] >= perMessage {
		return
	}
	r.total++
	r.seen[place]++

	eventID := strings.ReplaceAll(uuid.NewString(), "-", "")
	event := map[string]any{
		"event_id": eventID, "timestamp": rec.Time.UTC().Format(time.RFC3339), "platform": "go", "level": "error",
		"logger": r.service, "release": r.release, "tags": tags,
		"exception": map[string]any{"values": []map[string]any{{"type": message, "value": detail,
			"stacktrace": map[string]any{"frames": frames}}}},
	}
	if r.environment != "" {
		event["environment"] = r.environment
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return
	}
	body := fmt.Appendf(nil, "{\"event_id\":%q}\n{\"type\":\"event\",\"length\":%d}\n", eventID, len(payload))
	body = append(append(body, payload...), '\n')
	select {
	case r.queue <- body:
	default: // full: drop rather than wait
	}
}
