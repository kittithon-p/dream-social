package buffer

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
)

// One request of the upload service carries at most 100 MB; a larger file goes in parts that stay under that.
const (
	defaultSingleMax = 100_000_000
	defaultPartSize  = 48 << 20
)

var extensions = map[string]string{
	"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp", "image/gif": ".gif",
	"video/mp4": ".mp4", "video/quicktime": ".mov", "video/webm": ".webm",
}

type asset struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

// assets returns the Buffer file of every medium, uploading the ones an earlier attempt has not. Buffer deletes a
// file that no post uses after seven days, so saved ids are checked first.
func (p *Provider) assets(ctx context.Context, key, org string, st *adapterkit.State, media []social.Media) ([]string, error) {
	ids := st.List(keyAssetIDs)
	if len(ids) != len(media) {
		ids = make([]string, len(media))
	}
	status, err := p.assetStatus(ctx, key, org, ids)
	if err != nil {
		return nil, err
	}
	pending := false
	for i, m := range media {
		switch status[ids[i]] {
		case "ready":
			continue
		case "processing":
			pending = true
			continue
		}
		a, err := p.upload(ctx, key, org, m)
		if err != nil {
			return nil, err
		}
		ids[i] = a.ID
		if err := st.Save(ctx, map[string]any{keyAssetIDs: slices.Clone(ids)}); err != nil {
			return nil, err
		}
		pending = pending || a.Status != "ready"
	}
	if !pending {
		return ids, nil
	}
	err = p.cfg.Poll(ctx, 3*time.Second, 5*time.Minute, func(ctx context.Context) (bool, error) {
		status, err := p.assetStatus(ctx, key, org, ids)
		if err != nil {
			return false, err
		}
		for _, id := range ids {
			switch status[id] {
			case "ready":
			case "processing":
				return false, nil
			default:
				return false, adapterkit.Retryable("media_processing_failed", "Buffer could not process a file: it is uploaded again")
			}
		}
		return true, nil
	})
	return ids, err
}

// assetStatus reads the state of saved files; a file Buffer no longer has is not in the map.
func (p *Provider) assetStatus(ctx context.Context, key, org string, ids []string) (map[string]string, error) {
	saved := slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return id == "" })
	status := map[string]string{}
	if len(saved) == 0 {
		return status, nil
	}
	var out struct {
		Assets struct {
			Edges []struct {
				Node asset `json:"node"`
			} `json:"edges"`
		} `json:"assets"`
	}
	err := p.query(ctx, key, `query($input: AssetsInput!) { assets(input: $input) { edges { node { id status } } } }`,
		map[string]any{"input": map[string]any{"organizationId": org, "ids": saved}}, &out)
	for _, e := range out.Assets.Edges {
		status[e.Node.ID] = e.Node.Status
	}
	return status, err
}

// upload sends one file to Buffer's upload service (the tus protocol), in one request or in parts.
func (p *Provider) upload(ctx context.Context, key, org string, m social.Media) (asset, error) {
	var none asset
	if m.SizeBytes <= 0 {
		return none, adapterkit.Permanent("media_unavailable", "the size of the media file is not known", nil)
	}
	file, err := adapterkit.OpenMedia(ctx, m)
	if err != nil {
		return none, err
	}
	defer func() { _ = file.Close() }()

	endpoint := p.cfg.Host(uploadURL) + "/uploads"
	b64 := base64.StdEncoding.EncodeToString
	hdr := http.Header{}
	hdr.Set("Upload-Length", strconv.FormatInt(m.SizeBytes, 10))
	hdr.Set("Upload-Metadata", "filename "+b64([]byte(m.AssetID+extensions[m.MimeType]))+",organizationId "+b64([]byte(org)))
	if m.SizeBytes <= p.singleMax {
		hdr.Set("Content-Type", "application/offset+octet-stream")
		res, err := p.tus(ctx, key, http.MethodPost, endpoint, hdr, file, m.SizeBytes)
		if err != nil {
			return none, err
		}
		return uploaded(res, http.StatusCreated)
	}
	res, err := p.tus(ctx, key, http.MethodPost, endpoint, hdr, nil, 0)
	if err != nil {
		return none, err
	}
	location, err := sameHost(endpoint, res.Header.Get("Location"))
	if res.Status != http.StatusCreated || err != nil {
		return none, adapterkit.Retryable("upload_failed", "Buffer did not start the upload")
	}
	for offset := int64(0); ; {
		n := min(p.partSize, m.SizeBytes-offset)
		hdr := http.Header{}
		hdr.Set("Content-Type", "application/offset+octet-stream")
		hdr.Set("Upload-Offset", strconv.FormatInt(offset, 10))
		res, err := p.tus(ctx, key, http.MethodPatch, location, hdr, file, n)
		if err != nil {
			return none, err
		}
		if offset += n; offset >= m.SizeBytes {
			return uploaded(res, http.StatusOK)
		}
		if res.Status != http.StatusNoContent {
			return none, adapterkit.Retryable("upload_failed", "Buffer did not take a part of the file")
		}
	}
}

// sameHost resolves the upload address Buffer names; the key is sent to the upload service only.
func sameHost(endpoint, location string) (string, error) {
	base, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	u, err := base.Parse(location)
	if err != nil || location == "" || u.Scheme != base.Scheme || u.Host != base.Host {
		return "", adapterkit.Retryable("upload_failed", "Buffer named no usable upload address")
	}
	return u.String(), nil
}

// tus sends one request of the upload service with the next size bytes of body.
func (p *Provider) tus(ctx context.Context, key, method, rawURL string, hdr http.Header, body io.Reader, size int64) (social.Response, error) {
	var r io.Reader = http.NoBody
	if size > 0 {
		r = io.NopCloser(io.LimitReader(body, size))
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, r)
	if err != nil {
		return social.Response{}, adapterkit.Permanent("request_failed", "could not build the request", err)
	}
	req.ContentLength = size
	req.Header = hdr.Clone()
	req.Header.Set("Tus-Resumable", "1.0.0")
	req.Header.Set("Authorization", "Bearer "+key)
	res, err := social.Do(p.uploads, req)
	if err != nil {
		return res, adapterkit.Redacted(err, key)
	}
	if res.Status >= 200 && res.Status < 300 {
		return res, nil
	}
	return res, uploadError(res, key)
}

func uploadError(res social.Response, key string) *social.Error {
	msg := social.Redact(adapterkit.BodyMessage(res.Body), key)
	e := &social.Error{Kind: social.Retryable, Code: "upload_failed", Message: "Buffer upload: " + msg, HTTPStatus: res.Status}
	switch {
	case res.Status == http.StatusUnauthorized:
		e.Kind, e.Code = social.AuthExpired, CodeKeyRefused
	case res.Status == http.StatusForbidden && insufficientScope(res.Body):
		e.Kind, e.Code = social.AuthExpired, CodeKeyScope
	case res.Status == http.StatusTooManyRequests:
		limited := social.ClassifyHTTP(res.Status, res.Header, "rate_limited", e.Message)
		return limited
	case res.Status == http.StatusBadRequest, res.Status == http.StatusForbidden, res.Status == http.StatusRequestEntityTooLarge,
		res.Status == http.StatusUnsupportedMediaType:
		e.Kind, e.Code = social.Permanent, "media_rejected"
	}
	return e
}

func uploaded(res social.Response, status int) (asset, error) {
	var a asset
	if res.Status != status || json.Unmarshal(res.Body, &a) != nil || a.ID == "" {
		return asset{}, adapterkit.Retryable("upload_failed", "Buffer did not confirm the upload")
	}
	return a, nil
}
