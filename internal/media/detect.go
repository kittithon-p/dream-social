package media

import (
	"bytes"
	"net/http"
)

// DetectMIME identifies a file from its first bytes (at least 512 recommended). It never trusts names or the
// client-declared type. Explicit checks cover containers net/http does not classify precisely (QuickTime, MP4
// brands, WebP, GIF); everything else falls back to http.DetectContentType.
func DetectMIME(head []byte) string {
	switch {
	case len(head) >= 3 && head[0] == 0xFF && head[1] == 0xD8 && head[2] == 0xFF:
		return "image/jpeg"
	case bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case bytes.HasPrefix(head, []byte("GIF87a")), bytes.HasPrefix(head, []byte("GIF89a")):
		return "image/gif"
	case len(head) >= 16 && bytes.Equal(head[0:4], []byte("RIFF")) && bytes.Equal(head[8:12], []byte("WEBP")) && bytes.HasPrefix(head[12:], []byte("VP8")):
		return "image/webp"
	case len(head) >= 12 && bytes.Equal(head[4:8], []byte("ftyp")):
		return ftypMIME(head)
	case len(head) >= 8 && (bytes.Equal(head[4:8], []byte("moov")) || bytes.Equal(head[4:8], []byte("mdat")) ||
		bytes.Equal(head[4:8], []byte("wide")) || bytes.Equal(head[4:8], []byte("free"))):
		return "video/quicktime"
	}
	return http.DetectContentType(head)
}

func ftypMIME(head []byte) string {
	major := string(head[8:12])
	switch major {
	case "qt  ":
		return "video/quicktime"
	case "isom", "iso2", "iso4", "iso5", "iso6", "mp41", "mp42", "avc1", "dash", "M4V ", "M4VP", "MSNV", "f4v ", "mmp4":
		return "video/mp4"
	case "avif":
		return "image/avif"
	case "heic", "heix", "hevc", "mif1", "msf1":
		return "image/heic"
	case "M4A ", "M4B ":
		return "audio/mp4"
	}
	return "application/octet-stream"
}
