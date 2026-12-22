package safehttp

import (
	"bytes"
	"context"
	"fmt"
	"mime"
	"net/url"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// LinkPreview is the OpenGraph/Twitter-card summary of a page.
type LinkPreview struct {
	URL         string `json:"url"`
	FinalURL    string `json:"final_url"`
	Title       string `json:"title"`
	Description string `json:"description"`
	ImageURL    string `json:"image_url"`
	SiteName    string `json:"site_name"`
	StatusCode  int    `json:"status_code"`
}

// ErrNotHTML is returned when the URL does not serve an HTML document.
var ErrNotHTML = fmt.Errorf("safehttp: response is not HTML")

// Preview fetches rawURL with the client's protections and parses its OpenGraph metadata. Only http(s) image URLs are
// returned; relative ones are resolved against the final URL.
func (c *Client) Preview(ctx context.Context, rawURL string) (LinkPreview, error) {
	res, err := c.Get(ctx, rawURL)
	if err != nil {
		return LinkPreview{}, err
	}
	out := LinkPreview{URL: rawURL, FinalURL: res.FinalURL.String(), StatusCode: res.StatusCode}
	if res.StatusCode >= 400 {
		return out, fmt.Errorf("safehttp: page returned HTTP %d", res.StatusCode)
	}
	if mt, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type")); mt != "text/html" && mt != "application/xhtml+xml" {
		return out, ErrNotHTML
	}
	parseOpenGraph(res.Body, res.FinalURL, &out)
	return out, nil
}

// ParseOpenGraph extracts preview fields from an HTML document (exported for importers that already have the body).
func ParseOpenGraph(body []byte, base *url.URL) LinkPreview {
	var out LinkPreview
	parseOpenGraph(body, base, &out)
	return out
}

func parseOpenGraph(body []byte, base *url.URL, out *LinkPreview) {
	z := html.NewTokenizer(bytes.NewReader(body))
	meta := map[string]string{}
	var title string
	inTitle := false
	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			finishPreview(meta, title, base, out)
			return
		case html.StartTagToken, html.SelfClosingTagToken:
			tn, hasAttr := z.TagName()
			switch atom.Lookup(tn) {
			case atom.Title:
				inTitle = title == ""
			case atom.Body:
				finishPreview(meta, title, base, out) // metadata lives in <head>
				return
			case atom.Meta:
				var key, content string
				for hasAttr {
					var k, v []byte
					k, v, hasAttr = z.TagAttr()
					switch strings.ToLower(string(k)) {
					case "property", "name":
						if key == "" || strings.HasPrefix(strings.ToLower(string(v)), "og:") {
							key = strings.ToLower(string(v))
						}
					case "content":
						content = string(v)
					}
				}
				if key != "" && content != "" {
					if _, dup := meta[key]; !dup {
						meta[key] = content
					}
				}
			}
		case html.TextToken:
			if inTitle {
				title += string(z.Text())
			}
		case html.EndTagToken:
			if tn, _ := z.TagName(); atom.Lookup(tn) == atom.Title {
				inTitle = false
			}
		}
	}
}

func finishPreview(meta map[string]string, title string, base *url.URL, out *LinkPreview) {
	first := func(keys ...string) string {
		for _, k := range keys {
			if v := strings.TrimSpace(meta[k]); v != "" {
				return v
			}
		}
		return ""
	}
	out.Title = clip(first("og:title", "twitter:title"), 300)
	if out.Title == "" {
		out.Title = clip(strings.Join(strings.Fields(title), " "), 300)
	}
	out.Description = clip(first("og:description", "twitter:description", "description"), 1000)
	out.SiteName = clip(first("og:site_name"), 200)
	if img := first("og:image:secure_url", "og:image", "og:image:url", "twitter:image", "twitter:image:src"); img != "" {
		if u, err := url.Parse(img); err == nil {
			if base != nil {
				u = base.ResolveReference(u)
			}
			if (u.Scheme == "https" || u.Scheme == "http") && u.User == nil && len(u.String()) <= 2048 {
				out.ImageURL = u.String()
			}
		}
	}
}

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
