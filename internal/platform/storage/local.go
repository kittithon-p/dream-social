package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// LocalFilesPath is the API route prefix that serves and accepts signed local URLs ("/api/v1/media-files/{token}").
const LocalFilesPath = "/api/v1/media-files/"

// Local stores objects under a directory (development only; config rejects it in production). Signed URLs point at
// LocalFilesPath and are verified with an HMAC, so the handler needs no session.
type Local struct {
	root    *os.Root
	dir     string
	baseURL string // public origin, e.g. http://localhost:3000 (the web app proxies /api to the API)
	key     []byte
	now     func() time.Time
}

// DeriveSigningKey derives the URL-signing key from a master secret (e.g. the active ENCRYPTION_KEYS entry) so the
// signing key is never the encryption key itself.
func DeriveSigningKey(master []byte) []byte {
	m := hmac.New(sha256.New, master)
	m.Write([]byte("dream-social media url signing v1"))
	return m.Sum(nil)
}

// NewLocal opens (creating if needed) dir. signingKey must be at least 32 bytes.
func NewLocal(dir, publicBaseURL string, signingKey []byte) (*Local, error) {
	if len(signingKey) < 32 {
		return nil, errors.New("storage: local signing key must be at least 32 bytes")
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("storage: create %s: %w", dir, err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("storage: open %s: %w", dir, err)
	}
	return &Local{root: root, dir: dir, baseURL: strings.TrimRight(publicBaseURL, "/"), key: signingKey, now: time.Now}, nil
}

// SetClock overrides the clock (tests).
func (l *Local) SetClock(now func() time.Time) { l.now = now }

// Driver implements Storage.
func (*Local) Driver() string { return DriverLocal }

// Bucket implements Storage.
func (*Local) Bucket() string { return "local" }

// Close releases the root directory handle.
func (l *Local) Close() error { return l.root.Close() }

// Put implements Storage. The file is written to a temporary name and renamed, so readers never see partial files.
func (l *Local) Put(_ context.Context, key string, r io.Reader, size int64, _ string) error {
	if !ValidKey(key) {
		return fmt.Errorf("storage: invalid key %q", key)
	}
	if err := l.root.MkdirAll(path.Dir(key), 0o750); err != nil {
		return err
	}
	tmp := path.Dir(key) + "/.upload-" + uuid.NewString()
	f, err := l.root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	src := r
	if size >= 0 {
		src = io.LimitReader(r, size+1)
	}
	n, err := io.Copy(f, src)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && size >= 0 && n != size {
		err = fmt.Errorf("storage: wrote %d bytes, expected %d", n, size)
	}
	if err != nil {
		_ = l.root.Remove(tmp)
		return err
	}
	return l.root.Rename(tmp, key)
}

func (l *Local) open(key string) (*os.File, error) {
	if !ValidKey(key) {
		return nil, ErrNotFound
	}
	f, err := l.root.Open(key)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	return f, err
}

// Get implements Storage.
func (l *Local) Get(_ context.Context, key string) (io.ReadCloser, error) { return l.open(key) }

// ReadHead implements Storage.
func (l *Local) ReadHead(_ context.Context, key string, n int64) ([]byte, error) {
	f, err := l.open(key)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, n))
}

// Stat implements Storage.
func (l *Local) Stat(_ context.Context, key string) (Object, error) {
	f, err := l.open(key)
	if err != nil {
		return Object{}, err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return Object{}, err
	}
	return Object{Key: key, Size: st.Size(), ContentType: mime.TypeByExtension(path.Ext(key))}, nil
}

// Copy implements Storage.
func (l *Local) Copy(ctx context.Context, src, dst string) error {
	f, err := l.open(src)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	return l.Put(ctx, dst, f, st.Size(), "")
}

// Delete implements Storage; deleting a missing object is not an error.
func (l *Local) Delete(_ context.Context, key string) error {
	if !ValidKey(key) {
		return nil
	}
	err := l.root.Remove(key)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

type signedClaims struct {
	Method      string `json:"m"`
	Key         string `json:"k"`
	Exp         int64  `json:"e"`
	ContentType string `json:"ct,omitempty"`
	Size        int64  `json:"sz,omitempty"`
}

func (l *Local) sign(c signedClaims) string {
	raw, _ := json.Marshal(c)
	payload := base64.RawURLEncoding.EncodeToString(raw)
	m := hmac.New(sha256.New, l.key)
	m.Write([]byte(payload))
	return payload + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// errBadToken covers malformed, tampered and expired tokens alike.
var errBadToken = errors.New("storage: invalid or expired signed URL")

func (l *Local) verify(token, method string) (signedClaims, error) {
	var c signedClaims
	payload, sig, ok := strings.Cut(token, ".")
	if !ok {
		return c, errBadToken
	}
	want := hmac.New(sha256.New, l.key)
	want.Write([]byte(payload))
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(got, want.Sum(nil)) {
		return c, errBadToken
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil || json.Unmarshal(raw, &c) != nil {
		return c, errBadToken
	}
	if c.Method != method || l.now().Unix() > c.Exp || !ValidKey(c.Key) {
		return c, errBadToken
	}
	return c, nil
}

// PresignGet implements Storage.
func (l *Local) PresignGet(_ context.Context, key string, ttl time.Duration) (string, error) {
	if !ValidKey(key) {
		return "", fmt.Errorf("storage: invalid key %q", key)
	}
	return l.baseURL + LocalFilesPath + l.sign(signedClaims{Method: http.MethodGet, Key: key, Exp: l.now().Add(ttl).Unix()}), nil
}

// PresignPut implements Storage.
func (l *Local) PresignPut(_ context.Context, key, contentType string, size int64, ttl time.Duration) (string, map[string]string, error) {
	if !ValidKey(key) {
		return "", nil, fmt.Errorf("storage: invalid key %q", key)
	}
	tok := l.sign(signedClaims{Method: http.MethodPut, Key: key, Exp: l.now().Add(ttl).Unix(), ContentType: contentType, Size: size})
	return l.baseURL + LocalFilesPath + tok, map[string]string{"Content-Type": contentType}, nil
}

// ServeHTTP handles GET and PUT on LocalFilesPath + token. Mount it at "/api/v1/media-files/{token}" outside the
// session/CSRF middleware: the HMAC token is the only credential and authorizes exactly one object (and, for PUT, one
// content type and size).
func (l *Local) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		c, err := l.verify(token, http.MethodGet)
		if err != nil {
			writeErr(w, http.StatusForbidden, "invalid_signature", err.Error())
			return
		}
		f, err := l.open(c.Key)
		if err != nil {
			writeErr(w, http.StatusNotFound, "not_found", "object not found")
			return
		}
		defer func() { _ = f.Close() }()
		st, err := f.Stat()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "internal_error", "cannot read object")
			return
		}
		ct := mime.TypeByExtension(path.Ext(c.Key))
		if ct == "" {
			ct = "application/octet-stream"
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Disposition", "inline")
		w.Header().Set("Cache-Control", "private, max-age=300")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; media-src 'self'; sandbox")
		http.ServeContent(w, r, "", st.ModTime(), f)
	case http.MethodPut:
		c, err := l.verify(token, http.MethodPut)
		if err != nil {
			writeErr(w, http.StatusForbidden, "invalid_signature", err.Error())
			return
		}
		if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != c.ContentType {
			writeErr(w, http.StatusBadRequest, "content_type_mismatch", "Content-Type must be "+c.ContentType)
			return
		}
		if r.ContentLength >= 0 && r.ContentLength != c.Size {
			writeErr(w, http.StatusBadRequest, "size_mismatch", "Content-Length must be "+strconv.FormatInt(c.Size, 10))
			return
		}
		body := http.MaxBytesReader(w, r.Body, c.Size)
		if err := l.Put(r.Context(), c.Key, body, c.Size, c.ContentType); err != nil {
			writeErr(w, http.StatusBadRequest, "upload_failed", "upload did not match the declared size")
			return
		}
		w.WriteHeader(http.StatusOK)
	default:
		w.Header().Set("Allow", "GET, HEAD, PUT")
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	var b bytes.Buffer
	_ = json.NewEncoder(&b).Encode(map[string]any{"error": map[string]string{"code": code, "message": msg}})
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(b.Bytes())
}
