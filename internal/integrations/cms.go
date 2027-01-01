package integrations

// Read access to Ghost (Admin API) and WordPress (REST API).

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/kittithon-p/dream-social/internal/store"
)

const maxCMSBody = 4 << 20

var (
	errGone      = errors.New("integrations: article no longer exists in the CMS")
	errNotPublic = errors.New("integrations: article is not public")
	errRedirect  = errors.New("integrations: the base URL redirects elsewhere; set it to the final https address")
)

// Credentials are stored encrypted as one JSON document; which fields are used depends on the integration type.
type Credentials struct {
	AdminAPIKey string `json:"admin_api_key,omitempty"` // Ghost: "<id>:<hex secret>"
	Username    string `json:"username,omitempty"`      // WordPress application password
	AppPassword string `json:"app_password,omitempty"`
	// ServiceAccount is the Google key file as entered; only the address and private key are kept from it.
	ServiceAccount string `json:"service_account,omitempty"`
	ClientEmail    string `json:"client_email,omitempty"`
	PrivateKey     string `json:"private_key,omitempty"`
}

func (s *Service) credentials(intg store.Integration) (Credentials, error) {
	var c Credentials
	if intg.CredentialsEnc == nil {
		return c, nil
	}
	raw, err := s.Keys.Decrypt(*intg.CredentialsEnc, credentialsAAD(intg.ID))
	if err != nil {
		return c, err
	}
	return c, json.Unmarshal(raw, &c)
}

// ghostToken builds the short-lived JWT of the Ghost Admin API.
func ghostToken(adminKey string, now time.Time) (string, error) {
	id, secret, ok := strings.Cut(adminKey, ":")
	key, err := hex.DecodeString(secret)
	if !ok || id == "" || err != nil || len(key) == 0 {
		return "", errors.New("the Ghost Admin API key must look like <id>:<secret>")
	}
	enc := func(v any) string {
		b, _ := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(b)
	}
	head := enc(map[string]string{"alg": "HS256", "typ": "JWT", "kid": id})
	claims := enc(map[string]any{"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(), "aud": "/admin/"})
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(head + "." + claims))
	return head + "." + claims + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

// cmsGet performs an authenticated GET against the configured CMS and returns the status and body.
func (s *Service) cmsGet(ctx context.Context, intg store.Integration, path string, query url.Values) (int, []byte, error) {
	if intg.BaseUrl == nil {
		return 0, nil, errors.New("the integration has no base URL")
	}
	u := strings.TrimRight(*intg.BaseUrl, "/") + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, nil, err
	}
	cred, err := s.credentials(intg)
	if err != nil {
		return 0, nil, err
	}
	if (cred.AdminAPIKey != "" || cred.AppPassword != "") && req.URL.Scheme != "https" && !s.AllowInsecureCMS {
		return 0, nil, errors.New("refusing to send CMS credentials over plain http")
	}
	switch {
	case intg.Type == TypeGhost:
		tok, err := ghostToken(cred.AdminAPIKey, s.now())
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Authorization", "Ghost "+tok)
		req.Header.Set("Accept-Version", "v5.0")
	case cred.Username != "":
		req.SetBasicAuth(cred.Username, cred.AppPassword)
	}
	req.Header.Set("Accept", "application/json")
	// Redirects are not followed: net/http would repeat the Authorization header to another scheme, port or subdomain.
	client := *s.Fetcher.HTTPClient()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return resp.StatusCode, nil, errRedirect
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxCMSBody))
	return resp.StatusCode, body, err
}

// fetchCMS loads one article by its CMS id. errGone and errNotPublic are returned only for the explicit answers of the
// CMS, never for a bare 404 or 401 that a wrong base URL or a firewall could produce.
func (s *Service) fetchCMS(ctx context.Context, intg store.Integration, id string) (Incoming, error) {
	if !externalIDPattern.MatchString(id) {
		return Incoming{}, errInvalidArticle("invalid article id")
	}
	if intg.Type == TypeGhost {
		return s.fetchGhost(ctx, intg, id)
	}
	return s.fetchWordPress(ctx, intg, id)
}

func (s *Service) fetchGhost(ctx context.Context, intg store.Integration, id string) (Incoming, error) {
	status, body, err := s.cmsGet(ctx, intg, "/ghost/api/admin/posts/"+id+"/", url.Values{"formats": {"html"}, "include": {"tags"}})
	if err != nil {
		return Incoming{}, err
	}
	var res struct {
		Errors []struct {
			Type      string `json:"type"`
			ErrorType string `json:"errorType"`
		} `json:"errors"`
		Posts []struct {
			ID            string     `json:"id"`
			Title         string     `json:"title"`
			URL           string     `json:"url"`
			HTML          string     `json:"html"`
			CustomExcerpt *string    `json:"custom_excerpt"`
			Excerpt       *string    `json:"excerpt"`
			FeatureImage  *string    `json:"feature_image"`
			Status        string     `json:"status"`
			PublishedAt   *time.Time `json:"published_at"`
			UpdatedAt     *time.Time `json:"updated_at"`
			Tags          []struct {
				Name string `json:"name"`
			} `json:"tags"`
		} `json:"posts"`
	}
	jerr := json.Unmarshal(body, &res)
	if status == http.StatusNotFound && jerr == nil && len(res.Errors) > 0 && (res.Errors[0].Type == "NotFoundError" || res.Errors[0].ErrorType == "NotFoundError") {
		return Incoming{}, errGone
	}
	if status != http.StatusOK || jerr != nil || len(res.Posts) != 1 {
		return Incoming{}, fmt.Errorf("integrations: unexpected Ghost answer (HTTP %d)", status)
	}
	p := res.Posts[0]
	in := Incoming{ExternalID: p.ID, URL: p.URL, Title: p.Title, Body: htmlText(p.HTML), PublishedAt: p.PublishedAt, UpdatedAt: p.UpdatedAt}
	switch p.Status {
	case "published", "sent":
		in.Status = "published"
	case "scheduled":
		in.Status = "scheduled"
	default:
		in.Status = "draft"
	}
	if p.CustomExcerpt != nil {
		in.Excerpt = *p.CustomExcerpt
	} else if p.Excerpt != nil {
		in.Excerpt = *p.Excerpt
	}
	// Ghost gives title and excerpt as text; only the body is read from HTML.
	in.asReadBefore = &[3]string{in.Title, in.Excerpt, plainText(p.HTML, true)}
	if p.FeatureImage != nil {
		in.ImageURL = *p.FeatureImage
	}
	for _, t := range p.Tags {
		in.Tags = append(in.Tags, t.Name)
	}
	return in, nil
}

type wpRendered struct {
	Rendered string `json:"rendered"`
}

func wpTime(s string) *time.Time {
	t, err := time.ParseInLocation("2006-01-02T15:04:05", s, time.UTC)
	if err != nil {
		return nil
	}
	return &t
}

func (s *Service) fetchWordPress(ctx context.Context, intg store.Integration, id string) (Incoming, error) {
	status, body, err := s.cmsGet(ctx, intg, "/wp-json/wp/v2/posts/"+id, url.Values{"_embed": {"1"}})
	if err != nil {
		return Incoming{}, err
	}
	var p struct {
		Code        string     `json:"code"`
		ID          int64      `json:"id"`
		Link        string     `json:"link"`
		Title       wpRendered `json:"title"`
		Excerpt     wpRendered `json:"excerpt"`
		Content     wpRendered `json:"content"`
		Status      any        `json:"status"`
		DateGMT     string     `json:"date_gmt"`
		ModifiedGMT string     `json:"modified_gmt"`
		Embedded    struct {
			Media []struct {
				SourceURL string `json:"source_url"`
			} `json:"wp:featuredmedia"`
			Terms [][]struct {
				Name string `json:"name"`
			} `json:"wp:term"`
		} `json:"_embedded"`
	}
	jerr := json.Unmarshal(body, &p)
	switch {
	case status == http.StatusNotFound && p.Code == "rest_post_invalid_id":
		return Incoming{}, errGone
	case (status == http.StatusUnauthorized || status == http.StatusForbidden) && p.Code == "rest_forbidden" && intg.CredentialsEnc == nil:
		return Incoming{}, errNotPublic
	case status != http.StatusOK || jerr != nil || p.ID == 0:
		return Incoming{}, fmt.Errorf("integrations: unexpected WordPress answer (HTTP %d)", status)
	}
	in := Incoming{ExternalID: id, URL: p.Link, PublishedAt: wpTime(p.DateGMT), UpdatedAt: wpTime(p.ModifiedGMT)}
	in.readHTML(p.Title.Rendered, p.Excerpt.Rendered, p.Content.Rendered)
	switch p.Status {
	case "publish":
		in.Status = "published"
	case "future":
		in.Status = "scheduled"
	default:
		in.Status = "draft"
	}
	if len(p.Embedded.Media) > 0 {
		in.ImageURL = p.Embedded.Media[0].SourceURL
	}
	for _, group := range p.Embedded.Terms {
		for _, t := range group {
			in.Tags = append(in.Tags, t.Name)
		}
	}
	return in, nil
}

// readHTML takes title, excerpt and body from the HTML a source gave.
func (in *Incoming) readHTML(title, excerpt, body string) {
	in.Title, in.Excerpt, in.Body = htmlText(title), htmlText(excerpt), htmlText(body)
	in.asReadBefore = &[3]string{plainText(title, true), plainText(excerpt, true), plainText(body, true)}
}

// htmlText reduces the HTML of an article body to plain text, one line per block element.
func htmlText(s string) string { return plainText(s, false) }

// plainText also leaves out, for a whole web page, what stands around the article: its header, side column and footer.
func plainText(s string, page bool) string {
	z := html.NewTokenizer(strings.NewReader(s))
	var b strings.Builder
	skip := 0
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		switch tt {
		case html.TextToken:
			if skip == 0 {
				b.Write(z.Text())
			}
		case html.StartTagToken, html.EndTagToken, html.SelfClosingTagToken:
			name, _ := z.TagName()
			tag := string(name)
			if page && (tag == "header" || tag == "footer" || tag == "aside") {
				tag = "nav"
			}
			switch tag {
			case "script", "style", "nav", "noscript", "title":
				if tt == html.StartTagToken {
					skip++
				} else if tt == html.EndTagToken && skip > 0 {
					skip--
				}
			case "p", "br", "div", "li", "h1", "h2", "h3", "h4", "tr":
				b.WriteByte('\n')
			case "header", "footer", "aside":
				b.WriteByte('\n')
			}
		}
	}
	var lines []string
	for _, l := range strings.Split(b.String(), "\n") {
		if l = strings.Join(strings.Fields(l), " "); l != "" {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, "\n")
}
