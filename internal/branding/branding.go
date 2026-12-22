// Package branding is the name and look of one installation (white label). It is the only place in the code that holds
// the product's name; everything a person reads takes it from here. It is set once at start from BRAND_* variables.
//
// Names that other systems rely on stay as they are whatever the brand: the Mastodon application name (our own posts
// are recognised by it), the MCP implementation name, X-DS-* headers, cookie and token prefixes, encryption contexts.
package branding

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	"golang.org/x/image/webp"
)

// DefaultName is the product's own name.
const DefaultName = "Dream Social"

// Licence and source of the software: always shown, whatever the brand.
const (
	LicenseName = "PolyForm Shield 1.0.0"
	LicenseURL  = "https://polyformproject.org/licenses/shield/1.0.0"
	SourceURL   = "https://github.com/kittithon-p/dream-social"
)

const (
	maxNameRunes   = 40
	maxFooterRunes = 300
	maxImageBytes  = 512 << 10
	maxLogoPixels  = 2048
	maxIconPixels  = 1024
	// The web interface's page backgrounds, against which the brand colour must stand out.
	lightBackground = "#F8FAFC"
	darkBackground  = "#13172A"
)

// Image is an operator's logo or icon.
type Image struct {
	Data        []byte
	ContentType string
}

// Brand is what an operator can change. The zero value of each field means "as shipped".
type Brand struct {
	Name, Color, Foreground  string
	MailFromName, MailFooter string
	TermsURL, PrivacyURL     string
	Logo, Icon               *Image
	// NoIllustrations hides the decorative pictures of the web interface, which carry the look of the shipped product.
	NoIllustrations bool
	named           bool
}

var current atomic.Pointer[Brand]

// Current is the brand in use.
func Current() Brand {
	if b := current.Load(); b != nil {
		return *b
	}
	return Brand{Name: DefaultName}
}

// Name is the name shown to people.
func Name() string { return Current().Name }

// Set makes b the brand of this process.
func Set(b Brand) {
	if b.Name == "" {
		b.Name = DefaultName
	}
	current.Store(&b)
}

// Custom reports whether the operator chose a name or a sender name of their own.
func (b Brand) Custom() bool { return b.named || b.MailFromName != "" }

// SenderName is the display name of outgoing mail.
func (b Brand) SenderName() string {
	if b.MailFromName != "" {
		return b.MailFromName
	}
	return b.Name
}

// line reads a one-line text value.
func line(getenv func(string) string, key string, limit int) (string, error) {
	v := strings.TrimSpace(getenv(key))
	if !utf8.ValidString(v) || utf8.RuneCountInString(v) > limit || strings.ContainsFunc(v, unicode.IsControl) || strings.ContainsAny(v, "<>{}") {
		return "", fmt.Errorf("%s must be one line of at most %d characters without <>{}", key, limit)
	}
	return v, nil
}

func link(getenv func(string) string, key string) (string, error) {
	v := strings.TrimSpace(getenv(key))
	if v == "" {
		return "", nil
	}
	u, err := url.Parse(v)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || len(v) > 500 {
		return "", fmt.Errorf("%s must be an https address", key)
	}
	return u.String(), nil
}

// Load reads and checks the brand. A mistake stops the start with every problem listed.
func Load(getenv func(string) string, open func(string) (io.ReadCloser, error)) (Brand, error) {
	if open == nil {
		open = func(p string) (io.ReadCloser, error) { return os.Open(p) } //nolint:gosec // G304: a file the operator names
	}
	var b Brand
	var errs []error
	keep := func(v string, err error) string {
		if err != nil {
			errs = append(errs, err)
		}
		return v
	}
	b.Name = keep(line(getenv, "BRAND_NAME", maxNameRunes))
	// Authenticator apps read "issuer:account".
	if strings.Contains(b.Name, ":") {
		errs = append(errs, errors.New("BRAND_NAME must not contain a colon"))
	}
	b.named = b.Name != ""
	if b.Name == "" {
		b.Name = DefaultName
	}
	b.MailFromName = keep(line(getenv, "BRAND_MAIL_FROM_NAME", maxNameRunes))
	b.MailFooter = keep(line(getenv, "BRAND_MAIL_FOOTER", maxFooterRunes))
	b.TermsURL = keep(link(getenv, "BRAND_TERMS_URL"))
	b.PrivacyURL = keep(link(getenv, "BRAND_PRIVACY_URL"))
	switch v := strings.ToLower(strings.TrimSpace(getenv("BRAND_ILLUSTRATIONS"))); v {
	case "", "on":
	case "off":
		b.NoIllustrations = true
	default:
		errs = append(errs, errors.New("BRAND_ILLUSTRATIONS must be on or off"))
	}
	if c := strings.TrimSpace(getenv("BRAND_COLOR")); c != "" {
		fg, err := checkColor(c)
		if err != nil {
			errs = append(errs, err)
		} else {
			b.Color, b.Foreground = strings.ToUpper(c), fg
		}
	}
	for _, f := range []struct {
		key    string
		pixels int
		into   **Image
	}{{"BRAND_LOGO_FILE", maxLogoPixels, &b.Logo}, {"BRAND_ICON_FILE", maxIconPixels, &b.Icon}} {
		if path := strings.TrimSpace(getenv(f.key)); path != "" {
			img, err := readImage(open, path, f.pixels)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", f.key, err))
				continue
			}
			*f.into = img
		}
	}
	return b, errors.Join(errs...)
}

// readImage accepts PNG and WebP only (no SVG: it can carry scripts), decoding the whole picture.
func readImage(open func(string) (io.ReadCloser, error), path string, maxPixels int) (*Image, error) {
	f, err := open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxImageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxImageBytes {
		return nil, fmt.Errorf("larger than %d KB", maxImageBytes>>10)
	}
	var config func(io.Reader) (image.Config, error)
	var decode func(io.Reader) (image.Image, error)
	img := &Image{Data: data}
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		img.ContentType, config, decode = "image/png", png.DecodeConfig, png.Decode
	case len(data) > 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		img.ContentType, config, decode = "image/webp", webp.DecodeConfig, webp.Decode
	default:
		return nil, errors.New("not a PNG or WebP file")
	}
	c, err := config(bytes.NewReader(data))
	if err != nil || c.Width < 1 || c.Height < 1 || c.Width > maxPixels || c.Height > maxPixels {
		return nil, fmt.Errorf("must be a picture of at most %d x %d pixels", maxPixels, maxPixels)
	}
	if _, err := decode(bytes.NewReader(data)); err != nil {
		return nil, errors.New("the picture cannot be read")
	}
	return img, nil
}

func luminance(hex string) (float64, bool) {
	if len(hex) != 7 || hex[0] != '#' {
		return 0, false
	}
	n, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		return 0, false
	}
	channel := func(v uint64) float64 {
		c := float64(v&0xff) / 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(n>>16) + 0.7152*channel(n>>8) + 0.0722*channel(n), true
}

func contrast(a, b float64) float64 { return (max(a, b) + 0.05) / (min(a, b) + 0.05) }

// checkColor returns the text colour for buttons of this colour. The colour is also used for links on the light
// background (4.5:1) and for marks and focus rings on the dark one (3:1); in dark mode the web interface mixes it with
// white, so that links are readable there too.
func checkColor(c string) (string, error) {
	l, ok := luminance(c)
	if !ok {
		return "", errors.New("BRAND_COLOR must be written as #RRGGBB")
	}
	fg, text := "#FFFFFF", contrast(l, 1)
	if black := contrast(l, 0); black > text {
		fg, text = "#000000", black
	}
	light, _ := luminance(lightBackground)
	dark, _ := luminance(darkBackground)
	if text < 4.5 || contrast(l, light) < 4.5 || contrast(l, dark) < 3 {
		return "", fmt.Errorf("BRAND_COLOR %s does not have enough contrast: it needs 4.5:1 against %s and 3:1 against %s (now %.1f and %.1f); "+
			"a medium tone works, for example #2563EB", c, lightBackground, darkBackground, contrast(l, light), contrast(l, dark))
	}
	return fg, nil
}
