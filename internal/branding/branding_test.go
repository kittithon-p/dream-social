package branding

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func files(t *testing.T) func(string) (io.ReadCloser, error) {
	t.Helper()
	var small, big bytes.Buffer
	if err := png.Encode(&small, image.NewRGBA(image.Rect(0, 0, 64, 64))); err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(&big, image.NewRGBA(image.Rect(0, 0, 1200, 1200))); err != nil {
		t.Fatal(err)
	}
	m := fstest.MapFS{"ok.png": {Data: small.Bytes()}, "big.png": {Data: big.Bytes()}, "x.svg": {Data: []byte("<svg><script/></svg>")},
		"broken.png": {Data: small.Bytes()[:30]}}
	return func(p string) (io.ReadCloser, error) { return fs.FS(m).Open(p) }
}

func TestAsShipped(t *testing.T) {
	b, err := Load(env(nil), nil)
	if err != nil || b.Name != DefaultName || b.Custom() || b.Color != "" || b.SenderName() != DefaultName {
		t.Fatal(b, err)
	}
}

func TestOperatorBrand(t *testing.T) {
	b, err := Load(env(map[string]string{"BRAND_NAME": "Acme Desk", "BRAND_COLOR": "#2563eb", "BRAND_ICON_FILE": "ok.png",
		"BRAND_TERMS_URL": "https://example.com/terms", "BRAND_MAIL_FOOTER": "Acme, 1 Road"}), files(t))
	if err != nil {
		t.Fatal(err)
	}
	if b.Name != "Acme Desk" || !b.Custom() || b.Color != "#2563EB" || b.Foreground != "#FFFFFF" || b.Icon == nil || b.Icon.ContentType != "image/png" {
		t.Fatalf("%+v", b)
	}
	Set(b)
	t.Cleanup(func() { Set(Brand{}) })
	rec := httptest.NewRecorder()
	Info(rec, httptest.NewRequest(http.MethodGet, "/api/v1/branding", nil))
	for _, want := range []string{"Acme Desk", "/api/v1/branding/icon", "PolyForm Shield", "github.com"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Error("missing", want, rec.Body.String())
		}
	}
	icon := httptest.NewRecorder()
	Icon(icon, httptest.NewRequest(http.MethodGet, "/", nil))
	if icon.Code != 200 || icon.Header().Get("Content-Type") != "image/png" || icon.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error(icon.Code, icon.Header())
	}
	logo := httptest.NewRecorder()
	Logo(logo, httptest.NewRequest(http.MethodGet, "/", nil))
	if logo.Code != 404 {
		t.Error("a logo nobody set", logo.Code)
	}
}

func TestIllustrationsSwitch(t *testing.T) {
	for value, off := range map[string]bool{"": false, "on": false, "OFF": true} {
		b, err := Load(env(map[string]string{"BRAND_ILLUSTRATIONS": value}), nil)
		if err != nil || b.NoIllustrations != off {
			t.Errorf("%q: %v %v", value, b.NoIllustrations, err)
		}
	}
	if _, err := Load(env(map[string]string{"BRAND_ILLUSTRATIONS": "none"}), nil); err == nil {
		t.Error("an unknown value")
	}
}

func TestMistakesStopTheStart(t *testing.T) {
	bad := map[string]string{"BRAND_NAME": "two\nlines", "BRAND_COLOR": "#FFFF00", "BRAND_LOGO_FILE": "x.svg", "BRAND_ICON_FILE": "big.png",
		"BRAND_TERMS_URL": "http://example.com", "BRAND_PRIVACY_URL": "javascript:alert(1)", "BRAND_MAIL_FOOTER": strings.Repeat("a", 301)}
	_, err := Load(env(bad), files(t))
	if err == nil {
		t.Fatal("accepted")
	}
	for key := range bad {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("%s not reported: %v", key, err)
		}
	}
	for _, c := range []string{"red", "#12345", "#000000", "#FFFFFF", "#3B82F6"} {
		if _, err := Load(env(map[string]string{"BRAND_COLOR": c}), nil); err == nil {
			t.Error("colour", c)
		}
	}
	if _, err := Load(env(map[string]string{"BRAND_NAME": "Acme: Desk"}), nil); err == nil {
		t.Error("a colon in the name")
	}
	if _, err := Load(env(map[string]string{"BRAND_LOGO_FILE": "broken.png"}), files(t)); err == nil {
		t.Error("a truncated picture")
	}
	if _, err := Load(env(map[string]string{"BRAND_LOGO_FILE": "/does/not/exist"}), func(p string) (io.ReadCloser, error) { return os.Open(p) }); err == nil {
		t.Error("a missing file")
	}
}
