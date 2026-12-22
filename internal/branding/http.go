package branding

import (
	"bytes"
	"encoding/json"
	"net/http"
	"time"
)

// Public is what anyone may read, signed in or not.
type Public struct {
	Name            string `json:"name"`
	Color           string `json:"color,omitempty"`
	ColorForeground string `json:"color_foreground,omitempty"`
	LogoURL         string `json:"logo_url,omitempty"`
	IconURL         string `json:"icon_url,omitempty"`
	TermsURL        string `json:"terms_url,omitempty"`
	PrivacyURL      string `json:"privacy_url,omitempty"`
	Illustrations   bool   `json:"illustrations"`
	LicenseName     string `json:"license_name"`
	LicenseURL      string `json:"license_url"`
	SourceURL       string `json:"source_url"`
}

// Info serves the brand.
func Info(w http.ResponseWriter, _ *http.Request) {
	b := Current()
	out := Public{Name: b.Name, Color: b.Color, ColorForeground: b.Foreground, TermsURL: b.TermsURL, PrivacyURL: b.PrivacyURL,
		Illustrations: !b.NoIllustrations,
		LicenseName:   LicenseName, LicenseURL: LicenseURL, SourceURL: SourceURL}
	if b.Logo != nil {
		out.LogoURL = "/api/v1/branding/logo"
	}
	if b.Icon != nil {
		out.IconURL = "/api/v1/branding/icon"
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=60")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": out})
}

func serve(w http.ResponseWriter, r *http.Request, img *Image) {
	if img == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", img.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=300")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(img.Data))
}

// Logo serves the operator's logo.
func Logo(w http.ResponseWriter, r *http.Request) { serve(w, r, Current().Logo) }

// Icon serves the operator's icon.
func Icon(w http.ResponseWriter, r *http.Request) { serve(w, r, Current().Icon) }
