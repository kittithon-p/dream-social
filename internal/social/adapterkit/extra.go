package adapterkit

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/textproto"
	"strings"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
)

// State keys shared by every adapter.
const (
	KeyPostID         = "post_id"
	KeyPostURL        = "post_url"
	KeyFirstCommentID = "first_comment_id"
)

// Result returns the post recorded by an earlier attempt of the same target (ok is false when none was recorded).
func (s *State) Result(now time.Time) (social.PublishResult, bool) {
	id := s.Str(KeyPostID)
	if id == "" {
		return social.PublishResult{}, false
	}
	return social.PublishResult{ExternalID: id, URL: s.Str(KeyPostURL), PublishedAt: now, FirstCommentID: s.Str(KeyFirstCommentID)}, true
}

// Published checkpoints the created post (so a retry or reconcile never creates it again) and returns the result.
func (s *State) Published(ctx context.Context, now time.Time, id, postURL string) (social.PublishResult, error) {
	res := social.PublishResult{ExternalID: id, URL: postURL, PublishedAt: now}
	if err := s.Save(ctx, map[string]any{KeyPostID: id, KeyPostURL: postURL}); err != nil {
		// The post exists: report success; the engine records the external id from the result.
		return res, nil
	}
	return res, nil
}

// Found builds the reconcile answer for a post recorded in the state.
func (s *State) Found() (social.ReconcileResult, bool) {
	id := s.Str(KeyPostID)
	if id == "" {
		return social.ReconcileResult{}, false
	}
	return social.ReconcileResult{Found: true, ExternalID: id, URL: s.Str(KeyPostURL), Definitive: true}, true
}

// NotFound is the definitive "not published, safe to retry" reconcile answer.
func NotFound() social.ReconcileResult { return social.ReconcileResult{Definitive: true} }

// SafeToRepeat is the answer for a request that carries a key the platform remembers: repeating it cannot post twice.
func SafeToRepeat() social.ReconcileResult {
	return social.ReconcileResult{Definitive: true, RepeatSafe: true}
}

// NotListed is the not-found answer for a post that is missing from a list of recent posts: the list may lag, so the
// engine re-checks for a while before retrying.
func NotListed() social.ReconcileResult {
	return social.ReconcileResult{Definitive: true, Listed: true}
}

// Inconclusive is the reconcile answer when the platform cannot tell (a human resolves the target).
func Inconclusive() social.ReconcileResult { return social.ReconcileResult{} }

// FirstComment posts the first comment once (its id is checkpointed). A failure never fails the post: it is reported
// in res.FirstCommentErr.
func FirstComment(ctx context.Context, st *State, res *social.PublishResult, post func(ctx context.Context) (string, error)) {
	if id := st.Str(KeyFirstCommentID); id != "" {
		res.FirstCommentID = id
		return
	}
	id, err := post(ctx)
	if err != nil {
		res.FirstCommentErr = social.AsError(err)
		return
	}
	res.FirstCommentID = id
	_ = st.Save(ctx, map[string]any{KeyFirstCommentID: id})
}

// FilePart is the file of a multipart/form-data body.
type FilePart struct {
	Field    string
	FileName string
	MimeType string
	Data     []byte
}

// Multipart builds a multipart/form-data body from ordered fields followed by an optional file.
func Multipart(fields [][2]string, file *FilePart) (contentType string, body []byte, err error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for _, f := range fields {
		if err := mw.WriteField(f[0], f[1]); err != nil {
			return "", nil, err
		}
	}
	if file != nil {
		h := make(textproto.MIMEHeader)
		name := strings.NewReplacer(`"`, "", "\r", "", "\n", "").Replace(file.FileName)
		h.Set("Content-Disposition", `form-data; name="`+file.Field+`"; filename="`+name+`"`)
		h.Set("Content-Type", file.MimeType)
		pw, err := mw.CreatePart(h)
		if err != nil {
			return "", nil, err
		}
		if _, err := pw.Write(file.Data); err != nil {
			return "", nil, err
		}
	}
	if err := mw.Close(); err != nil {
		return "", nil, err
	}
	return mw.FormDataContentType(), buf.Bytes(), nil
}

// FileName returns a file name for a media item (asset id + extension from the mime type).
func FileName(m social.Media) string {
	ext := ".bin"
	switch m.MimeType {
	case "image/jpeg":
		ext = ".jpg"
	case "image/png":
		ext = ".png"
	case "image/gif":
		ext = ".gif"
	case "image/webp":
		ext = ".webp"
	case "video/mp4":
		ext = ".mp4"
	case "video/quicktime":
		ext = ".mov"
	}
	name := m.AssetID
	if name == "" {
		name = "media"
	}
	return name + ext
}

// Truncate cuts s to at most n runes.
func Truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// Title derives a title from the first line of a caption (max n runes).
func Title(caption string, n int) string {
	line, _, _ := strings.Cut(strings.TrimSpace(caption), "\n")
	return Truncate(strings.TrimSpace(line), n)
}
