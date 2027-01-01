// Package idempotency implements the Idempotency-Key header for mutating requests (IETF draft
// draft-ietf-httpapi-idempotency-key-header). A replay with the same key and body returns the stored response; the same
// key with a different body is rejected; a concurrent duplicate gets 409 while the first is still running.
package idempotency

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Header is the request header name.
const Header = "Idempotency-Key"

// sensitiveHeader marks a response that carries a one-time secret (API key token, recovery codes, TOTP secret). Such
// responses are never stored: a replay gets 409 idempotency_secret_not_replayable instead of the secret, so secrets
// never rest in the idempotency table. The header is stripped before the response leaves the server.
const sensitiveHeader = "X-Ds-Sensitive-Response"

// MarkSensitive must be called by handlers before writing a response that contains a secret.
func MarkSensitive(w http.ResponseWriter) { w.Header().Set(sensitiveHeader, "1") }

// TTL is how long a key is remembered.
const TTL = 24 * time.Hour

const maxStoredBody = 256 << 10

type recorder struct {
	http.ResponseWriter
	status    int
	sensitive bool
	buf       bytes.Buffer
}

// Unwrap lets http.ResponseController reach the connection (deadlines, flushing).
func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (r *recorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
		if r.Header().Get(sensitiveHeader) != "" {
			r.sensitive = true
			r.Header().Del(sensitiveHeader)
		}
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.WriteHeader(http.StatusOK)
	}
	if !r.sensitive && r.buf.Len() < maxStoredBody {
		r.buf.Write(b)
	}
	return r.ResponseWriter.Write(b)
}

// Middleware applies to POST/PATCH/PUT/DELETE requests that carry the header and an authenticated principal.
func Middleware(pool *pgxpool.Pool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := r.Header.Get(Header)
			p := identity.PrincipalFrom(r.Context())
			if key == "" || p == nil || r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
				next.ServeHTTP(w, r)
				return
			}
			if len(key) < 8 || len(key) > 255 {
				httpx.WriteError(w, r, httpx.BadRequest("invalid_idempotency_key", "Idempotency-Key must be 8-255 characters"))
				return
			}
			body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, httpx.MaxBodyBytes))
			if err != nil {
				httpx.WriteError(w, r, &httpx.Error{Status: http.StatusRequestEntityTooLarge, Code: "body_too_large", Message: "request body is too large"})
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			h := sha256.New()
			h.Write([]byte(r.Method + " " + r.URL.Path + "\n"))
			h.Write(body)
			hash := h.Sum(nil)
			ctx := r.Context()
			q := store.New(pool)
			scope := p.IdempotencyScope()
			row, err := q.InsertIdempotencyKey(ctx, store.InsertIdempotencyKeyParams{Scope: scope, Key: key, Method: r.Method, Path: r.URL.Path, RequestHash: hash, ExpiresAt: time.Now().Add(TTL)})
			if db.IsNotFound(err) { // key already exists
				existing, err := q.GetIdempotencyKey(ctx, store.GetIdempotencyKeyParams{Scope: scope, Key: key})
				if db.IsNotFound(err) { // released in between: the first request failed in a way that may be retried
					httpx.WriteError(w, r, httpx.Conflict("idempotency_in_progress", "a request with this Idempotency-Key is still being processed"))
					return
				}
				if err != nil {
					httpx.WriteError(w, r, err)
					return
				}
				replay(w, r, existing, hash)
				return
			}
			if err != nil {
				httpx.WriteError(w, r, err)
				return
			}
			rec := &recorder{ResponseWriter: w}
			// A handler that panics never returns here: its key is released like that of any other 500, and the panic goes on.
			returned := false
			defer func() {
				if !returned {
					_ = q.DeleteIdempotencyKey(context.WithoutCancel(ctx), row.ID)
				}
			}()
			next.ServeHTTP(rec, r)
			returned = true
			// A slow handler can outlive the request context; the key must still be completed or released.
			ctx = context.WithoutCancel(ctx)
			// Only definitive outcomes are cached; 5xx and 429 release the key so the client can retry.
			if rec.status >= 500 || rec.status == http.StatusTooManyRequests || rec.status == 0 {
				_ = q.DeleteIdempotencyKey(ctx, row.ID)
				return
			}
			stored := rec.buf.Bytes()
			if rec.sensitive {
				stored = nil // keep the key reserved (duplicates are still blocked) without persisting the secret
			}
			headers, _ := json.Marshal(map[string]any{"Content-Type": w.Header().Get("Content-Type"), "sensitive": rec.sensitive})
			status := int32(rec.status) //nolint:gosec // G115: HTTP status codes are 100-599
			_ = q.CompleteIdempotencyKey(ctx, store.CompleteIdempotencyKeyParams{ID: row.ID, StatusCode: &status, ResponseBody: stored, ResponseHeaders: headers})
		})
	}
}

func replay(w http.ResponseWriter, r *http.Request, row store.IdempotencyKey, hash []byte) {
	if !bytes.Equal(row.RequestHash, hash) {
		httpx.WriteError(w, r, httpx.Unprocessable("idempotency_key_reused", "this Idempotency-Key was already used with a different request"))
		return
	}
	if row.State != "completed" || row.StatusCode == nil {
		httpx.WriteError(w, r, httpx.Conflict("idempotency_in_progress", "a request with this Idempotency-Key is still being processed"))
		return
	}
	var meta struct {
		ContentType string `json:"Content-Type"`
		Sensitive   bool   `json:"sensitive"`
	}
	_ = json.Unmarshal(row.ResponseHeaders, &meta)
	if meta.Sensitive {
		httpx.WriteError(w, r, httpx.Conflict("idempotency_secret_not_replayable", "this request already succeeded; its one-time secret cannot be shown again"))
		return
	}
	if meta.ContentType != "" {
		w.Header().Set("Content-Type", meta.ContentType)
	}
	w.Header().Set("Idempotent-Replayed", "true")
	w.WriteHeader(int(*row.StatusCode))
	_, _ = w.Write(row.ResponseBody)
}
