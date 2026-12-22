// Package httpx holds the HTTP conventions shared by every handler: JSON envelopes, typed API errors, request decoding,
// request IDs, client IP resolution and access logging.
package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/security"
)

// Error is an API error rendered as {"error":{code,message,details},"request_id":...}.
type Error struct {
	Status  int               `json:"-"`
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Details map[string]string `json:"details,omitempty"`
	// Params fill the text the client shows for Code (apps/web/i18n); Message is English, for developers.
	Params map[string]any `json:"params,omitempty"`
	// RetryAfter (seconds) is sent as the Retry-After header for 429/503 responses.
	RetryAfter int `json:"-"`
}

func (e *Error) Error() string { return fmt.Sprintf("%d %s: %s", e.Status, e.Code, e.Message) }

// Constructors for the common error classes. Codes are stable identifiers the web app translates.
func BadRequest(code, msg string) *Error {
	return &Error{Status: http.StatusBadRequest, Code: code, Message: msg}
}
func Unauthorized(code, msg string) *Error {
	return &Error{Status: http.StatusUnauthorized, Code: code, Message: msg}
}
func Forbidden(code, msg string) *Error {
	return &Error{Status: http.StatusForbidden, Code: code, Message: msg}
}
func NotFound(msg string) *Error {
	return &Error{Status: http.StatusNotFound, Code: "not_found", Message: msg}
}
func Conflict(code, msg string) *Error {
	return &Error{Status: http.StatusConflict, Code: code, Message: msg}
}
func Unprocessable(code, msg string) *Error {
	return &Error{Status: http.StatusUnprocessableEntity, Code: code, Message: msg}
}
func TooManyRequests(msg string) *Error {
	return &Error{Status: http.StatusTooManyRequests, Code: "rate_limited", Message: msg}
}

// Validation collects field errors. Call Err() at the end: it is nil when no field failed.
type Validation map[string]string

// Add records msg for field unless the field already has an error.
func (v Validation) Add(field, msg string) {
	if _, ok := v[field]; !ok {
		v[field] = msg
	}
}

// Check records msg for field when ok is false.
func (v Validation) Check(ok bool, field, msg string) {
	if !ok {
		v.Add(field, msg)
	}
}

// Err converts the collected field errors into a 422 validation_failed error, or nil.
func (v Validation) Err() error {
	if len(v) == 0 {
		return nil
	}
	return &Error{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Message: "one or more fields are invalid", Details: v}
}

// MaxBodyBytes is the default limit for JSON request bodies.
const MaxBodyBytes = 1 << 20

// DecodeJSON strictly decodes exactly one JSON object into dst (unknown fields rejected).
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	if ct := r.Header.Get("Content-Type"); ct != "" && !strings.HasPrefix(strings.ToLower(ct), "application/json") {
		return &Error{Status: http.StatusUnsupportedMediaType, Code: "unsupported_media_type", Message: "Content-Type must be application/json"}
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		switch {
		case errors.As(err, &maxErr):
			return &Error{Status: http.StatusRequestEntityTooLarge, Code: "body_too_large", Message: "request body is too large"}
		case errors.Is(err, io.EOF):
			return BadRequest("invalid_json", "request body must not be empty")
		default:
			return BadRequest("invalid_json", "request body is not valid JSON: "+err.Error())
		}
	}
	if dec.More() {
		return BadRequest("invalid_json", "request body must contain a single JSON object")
	}
	return nil
}

// WriteJSON writes v with the given status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

// Data wraps a single resource or list as {"data": v}.
func Data(w http.ResponseWriter, status int, v any) { WriteJSON(w, status, map[string]any{"data": v}) }

// Unstorable says whether PostgreSQL refused text of the request: a zero byte or broken encoding.
func Unstorable(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == "22021" || pgErr.Code == "22P05")
}

// WriteError renders err. Unknown errors become a 500 without leaking internals and are logged.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var apiErr *Error
	if errors.Is(err, security.ErrBusy) {
		apiErr = &Error{Status: http.StatusTooManyRequests, Code: "rate_limited", Message: "the server is busy, try again", RetryAfter: 5}
	}
	// Text that PostgreSQL cannot store (a zero byte, broken encoding) is the caller's mistake, wherever it came from:
	// bodies, query parameters and headers.
	if apiErr == nil && Unstorable(err) {
		// The text may also have come from a CMS or a platform, so this stays visible.
		Logger(r.Context()).WarnContext(r.Context(), "text that cannot be stored", "err", err, "path", r.URL.Path)
		apiErr = &Error{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Message: "the request contains characters that cannot be stored (such as a zero byte)"}
	}
	if apiErr == nil && !errors.As(err, &apiErr) {
		if errors.Is(err, context.Canceled) {
			return // client went away
		}
		Logger(r.Context()).ErrorContext(r.Context(), "unhandled error", "err", err, "path", r.URL.Path)
		apiErr = &Error{Status: http.StatusInternalServerError, Code: "internal_error", Message: "an unexpected error occurred"}
		if db.IsUnavailable(err) {
			apiErr = &Error{Status: http.StatusServiceUnavailable, Code: "service_unavailable", Message: "a service this needs is not reachable, try again shortly", RetryAfter: 5}
		}
	}
	if apiErr.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(apiErr.RetryAfter))
	} else if apiErr.Status == http.StatusTooManyRequests {
		w.Header().Set("Retry-After", "60")
	}
	WriteJSON(w, apiErr.Status, map[string]any{"error": apiErr, "request_id": RequestID(r.Context())})
}

// HandlerFunc is an http handler that returns an error; Handle adapts it to http.HandlerFunc.
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

// Handle adapts h, rendering any returned error.
func Handle(h HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			WriteError(w, r, err)
		}
	}
}

type ctxKey int

const (
	requestIDKey ctxKey = iota
	loggerKey
	clientIPKey
)

// RequestID returns the request id stored by the RequestID middleware.
func RequestID(ctx context.Context) string {
	s, _ := ctx.Value(requestIDKey).(string)
	return s
}

// Logger returns the request-scoped logger, or slog.Default().
func Logger(ctx context.Context) *slog.Logger {
	if l, ok := ctx.Value(loggerKey).(*slog.Logger); ok {
		return l
	}
	return slog.Default()
}

// WithLogger stores a logger in ctx.
func WithLogger(ctx context.Context, l *slog.Logger) context.Context {
	return context.WithValue(ctx, loggerKey, l)
}

// Coded is an API error whose text clients take from errors.codes in the web dictionary; message is its English.
func Coded(status int, code string, params map[string]any) *Error {
	return &Error{Status: status, Code: code, Message: locales.English("errors.codes", code, params), Params: params}
}
