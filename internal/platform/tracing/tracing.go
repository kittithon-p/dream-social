// Package tracing sends OpenTelemetry traces that follow a post from the API through the queue to the worker and the
// platform. It does nothing unless OTEL_EXPORTER_OTLP_ENDPOINT is set.
//
// What leaves the server is an allow-list: span names are fixed words or route patterns, attributes come only from the
// constructors in this package, errors are reported as a Go type and never with their text, and the resource describing
// the process is written by hand (no host name, command line, user or OTEL_RESOURCE_ATTRIBUTES).
package tracing

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// linkAfter is how old the request behind a job may be for the job to join its trace. Older work (a post scheduled for
// next week, a late retry) starts a trace of its own that links back, because backends handle traces that last days badly.
const linkAfter = time.Hour

var current atomic.Pointer[sdktrace.TracerProvider]

// Enabled reports whether traces are being sent.
func Enabled() bool { return current.Load() != nil }

// Setup switches tracing on when OTEL_EXPORTER_OTLP_ENDPOINT is set. The returned function flushes and switches it off;
// it gives up after three seconds. OTEL_EXPORTER_OTLP_HEADERS (a secret) is read by the exporter itself.
func Setup(ctx context.Context, getenv func(string) string, service, version string, log *slog.Logger) (func(), error) {
	endpoint := strings.TrimSpace(getenv("OTEL_EXPORTER_OTLP_ENDPOINT"))
	if endpoint == "" {
		return func() {}, nil
	}
	ratio := 1.0
	if v := strings.TrimSpace(getenv("OTEL_TRACES_SAMPLER_ARG")); v != "" {
		r, err := strconv.ParseFloat(v, 64)
		if err != nil || r < 0 || r > 1 {
			return nil, errors.New("OTEL_TRACES_SAMPLER_ARG must be a number from 0 to 1")
		}
		ratio = r
	}
	client, err := ExporterClient(endpoint)
	if err != nil {
		return nil, fmt.Errorf("OTEL_EXPORTER_OTLP_ENDPOINT: %w", err)
	}
	// The endpoint is the base address, as the OpenTelemetry specification defines it for this variable.
	exporter, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpointURL(strings.TrimRight(endpoint, "/")+"/v1/traces"),
		otlptracehttp.WithHTTPClient(client), otlptracehttp.WithRetry(otlptracehttp.RetryConfig{Enabled: false}))
	if err != nil {
		return nil, errors.New("tracing: the exporter could not be created")
	}
	attrs := []attribute.KeyValue{attribute.String("service.name", "dreamsocial-"+service), attribute.String("service.version", version)}
	if env := strings.TrimSpace(getenv("SENTRY_ENVIRONMENT")); env != "" {
		attrs = append(attrs, attribute.String("deployment.environment.name", env))
	}
	res := resource.NewSchemaless(attrs...)
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(ratio))),
		sdktrace.WithBatcher(cleanExporter{exporter, res}, sdktrace.WithMaxQueueSize(2048), sdktrace.WithExportTimeout(ExportTimeout)))
	otel.SetErrorHandler(quietErrors(log))
	current.Store(provider)
	return func() {
		current.CompareAndSwap(provider, nil)
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = provider.Shutdown(ctx)
	}, nil
}

// cleanExporter replaces the resource of every span with the hand-written one: the SDK otherwise merges in whatever
// OTEL_RESOURCE_ATTRIBUTES holds.
type cleanExporter struct {
	sdktrace.SpanExporter
	res *resource.Resource
}

type cleanSpan struct {
	sdktrace.ReadOnlySpan
	res *resource.Resource
}

func (s cleanSpan) Resource() *resource.Resource { return s.res }

// Events is empty: we add none, and the one the SDK adds by itself holds a panic value with its text.
func (cleanSpan) Events() []sdktrace.Event { return nil }

func (e cleanExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	out := make([]sdktrace.ReadOnlySpan, len(spans))
	for i, s := range spans {
		out[i] = cleanSpan{s, e.res}
	}
	return e.SpanExporter.ExportSpans(ctx, out)
}

// quietErrors logs exporter trouble at most once a minute, without its text: that can hold the address and headers.
func quietErrors(log *slog.Logger) otel.ErrorHandler {
	var mu sync.Mutex
	var last time.Time
	return otel.ErrorHandlerFunc(func(err error) {
		mu.Lock()
		defer mu.Unlock()
		if log == nil || time.Since(last) < time.Minute {
			return
		}
		last = time.Now()
		log.Warn("traces could not be sent", "error_type", fmt.Sprintf("%T", err))
	})
}

// Span is one step of a trace. The zero value does nothing.
type Span struct{ s trace.Span }

// Set adds attributes.
func (s Span) Set(attrs ...Attr) {
	if s.s != nil {
		s.s.SetAttributes(values(attrs)...)
	}
}

// Fail marks the step as failed with the type of the error; the error text never leaves the server.
func (s Span) Fail(err error) {
	if s.s == nil || err == nil {
		return
	}
	s.s.SetStatus(codes.Error, "")
	s.s.SetAttributes(attribute.String("error.type", fmt.Sprintf("%T", err)))
}

// End finishes the step.
func (s Span) End() {
	if s.s != nil {
		s.s.End()
	}
}

func values(attrs []Attr) []attribute.KeyValue {
	out := make([]attribute.KeyValue, len(attrs))
	for i, a := range attrs {
		out[i] = a.kv
	}
	return out
}

func start(ctx context.Context, p *sdktrace.TracerProvider, stepName string, opts ...trace.SpanStartOption) (context.Context, Span) {
	ctx, s := p.Tracer("dreamsocial").Start(ctx, stepName, opts...)
	return ctx, Span{s}
}

// Start begins a step inside the trace of ctx. stepName must be a constant.
func Start(ctx context.Context, stepName string, attrs ...Attr) (context.Context, Span) {
	p := current.Load()
	if p == nil {
		return ctx, Span{}
	}
	return start(ctx, p, stepName, trace.WithAttributes(values(attrs)...))
}

var propagator = propagation.TraceContext{}

// Traceparent is what is stored with queued work so that the process that runs it can continue the trace; nil when
// tracing is off or this trace is not sampled. It is never sent to a platform or any other outside service.
func Traceparent(ctx context.Context) *string {
	if !Enabled() || !trace.SpanContextFromContext(ctx).IsSampled() {
		return nil
	}
	carrier := propagation.MapCarrier{}
	propagator.Inject(ctx, carrier)
	if v := carrier.Get("traceparent"); v != "" {
		return &v
	}
	return nil
}

// Resume begins the step that runs queued work: inside the trace that queued it when that was recent, else in a new
// trace that links to it. queued is when the work was created.
func Resume(ctx context.Context, traceparent *string, queued time.Time, stepName string, attrs ...Attr) (context.Context, Span) {
	p := current.Load()
	if p == nil {
		return ctx, Span{}
	}
	opts := []trace.SpanStartOption{trace.WithAttributes(values(attrs)...)}
	if traceparent != nil {
		parent := propagator.Extract(context.Background(), propagation.MapCarrier{"traceparent": *traceparent})
		if sc := trace.SpanContextFromContext(parent); sc.IsValid() {
			if time.Since(queued) <= linkAfter {
				ctx = trace.ContextWithRemoteSpanContext(ctx, sc)
			} else {
				opts = append(opts, trace.WithNewRoot(), trace.WithLinks(trace.Link{SpanContext: sc}))
			}
		}
	}
	return start(ctx, p, stepName, opts...)
}
