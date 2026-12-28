package server_test

// What it takes to use each operation properly: the shape of a good body where the document alone does not give one,
// and the state an operation needs. Everything else comes from the schemas.

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/platform/security"
)

const wsp = "/api/v1/workspaces/{workspaceID}"

func body(req *qaReq) obj { b, _ := req.body.(obj); return b }

func drop(keys ...string) func(map[string]string, *qaReq) {
	return func(_ map[string]string, req *qaReq) {
		for _, k := range keys {
			delete(body(req), k)
		}
	}
}

func put(kv obj) func(map[string]string, *qaReq) {
	return func(_ map[string]string, req *qaReq) {
		for k, v := range kv {
			body(req)[k] = v
		}
	}
}

func unique(prefix string) string { return prefix + strings.ReplaceAll(uuid.NewString(), "-", "")[20:] }

func named(keys ...string) func(map[string]string, *qaReq) {
	return func(_ map[string]string, req *qaReq) {
		for _, k := range keys {
			body(req)[k] = unique("qa_")
		}
	}
}

func all(fs ...func(map[string]string, *qaReq)) func(map[string]string, *qaReq) {
	return func(ids map[string]string, req *qaReq) {
		for _, f := range fs {
			f(ids, req)
		}
	}
}

func rule(ids map[string]string, req *qaReq) {
	put(obj{"trigger_type": "post_failed", "trigger_config": obj{}, "conditions": []any{}, "max_runs_per_hour": 10,
		"actions": []any{obj{"type": "send_notification", "message": "qa"}}})(ids, req)
}

// shapes corrects the sampled request of an operation. It only uses ids, so that the same request can be built for
// another workspace or brand.
var shapes = map[string]func(ids map[string]string, req *qaReq){
	"POST " + wsp + "/brands/{brandID}/posting-slots":                        all(put(obj{"weekdays": []any{1}, "time": "10:30"}), drop("content_kind")),
	"PUT " + wsp + "/brands/{brandID}/posting-schedule":                      func(_ map[string]string, req *qaReq) { req.body = obj{"blackouts": []any{}, "holidays": []any{}} },
	"PUT " + wsp + "/brands/{brandID}/posting-schedule/accounts/{accountID}": lenientRules,
	"POST " + wsp + "/brands/{brandID}/hashtag-sets":                         all(put(obj{"tags": []any{"qa"}}), named("name")),
	"PATCH " + wsp + "/brands/{brandID}/hashtag-sets/{setID}":                all(put(obj{"tags": []any{"qa"}}), named("name")),
	"POST " + wsp + "/billing/checkout":                                      put(obj{"plan_code": "qa-paid"}),
	"POST /webhooks/billing": func(_ map[string]string, req *qaReq) {
		req.body, req.headers = obj{"id": "evt"}, []string{"Stripe-Signature", "qa-signed"}
	},
	"POST " + wsp + "/brands":                    all(drop("publishing_rules", "approval_policy", "ai_settings", "slug", "status"), named("name")),
	"PATCH " + wsp + "/brands/{brandID}":         all(drop("publishing_rules", "approval_policy", "ai_settings", "slug"), named("name")),
	"POST " + wsp + "/campaigns":                 put(obj{"utm_campaign": "qa-campaign"}),
	"PATCH " + wsp + "/campaigns/{campaignID}":   put(obj{"utm_campaign": "qa-campaign"}),
	"POST " + wsp + "/automations":               rule,
	"PUT " + wsp + "/automations/{automationID}": rule,
	"POST " + wsp + "/integrations": all(put(obj{"type": "generic_webhook"}), drop("base_url", "credentials", "config", "admin_api_key", "username",
		"app_password", "spreadsheet_id", "range", "service_account", "column_mapping", "draft_account_ids", "poll_minutes")),
	"POST " + wsp + "/ai/providers": put(obj{"provider": "openai_compatible", "base_url": "https://qa.invalid/v1", "default_model": "m",
		"is_default": true, "enabled": true, "models": []any{obj{"name": "m", "input_usd_per_mtok": 1, "output_usd_per_mtok": 1}}}),
	"PATCH " + wsp + "/ai/providers/{providerID}":   all(drop("provider", "models", "default_model", "api_key", "base_url"), named("name")),
	"POST " + wsp + "/posts":                        drop("media", "content_kind", "platform_overrides", "utm", "expires_at"),
	"POST " + wsp + "/posts/preview":                drop("media", "content_kind", "platform_overrides", "utm", "expires_at"),
	"PATCH " + wsp + "/posts/{postID}":              drop("media", "content_kind", "platform_overrides", "utm", "expires_at", "brand_id", "lock_version", "targets"),
	"POST " + wsp + "/roles":                        named("key", "name"),
	"PATCH " + wsp + "/roles/{roleID}":              all(drop("key"), named("name")),
	"GET " + wsp + "/analytics/posts/{postID}":      func(_ map[string]string, req *qaReq) { req.query.Set("simulated", "true") },
	"POST " + wsp + "/templates":                    all(drop("platform_overrides"), named("name")),
	"PATCH " + wsp + "/templates/{templateID}":      all(drop("platform_overrides"), named("name")),
	"POST " + wsp + "/social-accounts/mock":         all(drop("publish_mode"), named("external_account_id")),
	"PATCH " + wsp + "/social-accounts/{accountID}": drop("publish_mode", "confirm_live", "capability_flags"),
	"PATCH " + wsp + "/media-folders/{folderID}":    all(drop("parent_id"), named("name")),
	"POST " + wsp + "/media-folders":                named("name"),
	"POST " + wsp + "/invitations":                  all(put(obj{"all_brands": true}), drop("brand_ids")),
	"PATCH " + wsp + "/members/{memberID}":          all(put(obj{"all_brands": true}), drop("brand_ids", "status")),
	"POST " + wsp + "/api-keys":                     all(drop("brand_ids"), put(obj{"is_ai_agent": false, "expires_in_days": 30})),
	"POST " + wsp + "/posts/{postID}/schedule": func(_ map[string]string, req *qaReq) {
		req.body = obj{"mode": "at", "at": time.Now().Add(72 * time.Hour).UTC().Format(time.RFC3339)}
	},
	"POST " + wsp + "/event-webhooks":                         named("name"),
	"POST " + wsp + "/brands/{brandID}/websites":              drop("cms_type"),
	"PATCH " + wsp + "/brands/{brandID}/websites/{websiteID}": drop("cms_type"),
	"GET " + wsp + "/analytics/export":                        func(_ map[string]string, req *qaReq) { req.query.Set("format", "csv") },
	"PUT /api/v1/operator/workspaces/{workspaceID}/plan":      put(obj{"plan_code": "qa"}),
	"PUT /api/v1/operator/plans/{code}":                       all(put(obj{"name": "QA plan"}), drop("limits", "features", "price_id")),
	"POST /oauth/register": func(_ map[string]string, req *qaReq) {
		req.body = obj{"client_name": "QA", "redirect_uris": []any{"http://127.0.0.1:9/callback"}, "token_endpoint_auth_method": "none"}
	},
	"POST /api/v1/auth/login": put(obj{"email": "qa-owner@example.com", "password": testPassword}),
}

// cannotSucceed lists the operations whose normal request cannot be answered with success here, and why. Their odd
// requests are still sent, but they say less: the handler may stop early.
var cannotSucceed = map[string]string{
	"GET /api/v1/branding/icon":                                    "no operator branding is configured here",
	"GET /api/v1/branding/logo":                                    "no operator branding is configured here",
	"GET /api/v1/social-accounts/callback/{provider}":              "needs a real platform's OAuth",
	"GET " + wsp + "/social-accounts/connect/{provider}/start":     "needs a real platform's OAuth",
	"POST " + wsp + "/social-accounts/connect/{provider}":          "needs a real platform",
	"POST " + wsp + "/social-accounts/connect/{provider}/start":    "needs a real platform",
	"POST " + wsp + "/social-accounts/connect/{provider}/finish":   "needs a real platform's OAuth",
	"GET " + wsp + "/social-accounts/{accountID}/pinterest-boards": "needs a Pinterest account",
	"GET " + wsp + "/social-accounts/{accountID}/tiktok-creator":   "needs a TikTok account",
	"GET " + wsp + "/link-preview":                                 "needs the network, which the test cuts",
	"POST " + wsp + "/articles/import":                             "needs the network",
	"POST " + wsp + "/ai/generate":                                 "needs a model provider on the network",
	"POST " + wsp + "/integrations/{integrationID}/sync":           "needs an RSS feed on the network",
	"POST " + wsp + "/integrations/{integrationID}/preview":        "needs Google Sheets",
	"POST " + wsp + "/integrations/{integrationID}/activate":       "needs Google Sheets",
	"POST /api/v1/auth/mfa/verify":                                 "needs the second step of a sign-in with 2FA (covered by TestTwoFactorFlow)",
	"POST /api/v1/unsubscribe":                                     "needs the token of a digest e-mail (covered by TestDigestUnsubscribe)",
}

// mailToken is the token of the newest e-mail to the address.
func (r *qaRun) mailToken(to string) string {
	r.q.t.Helper()
	return tokenFrom(r.q.t, r.q.lastEmail(to))
}

func sign(secret string, body []byte) string {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	return "t=" + ts + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

// oauthFlow registers a client and consents for the owner; it returns the request of the consent and the code.
func (r *qaRun) oauthFlow(who principal, consent bool, scopes ...string) (form url.Values, code string) {
	t := r.q.t
	t.Helper()
	redirect := "http://127.0.0.1:9/callback"
	if len(scopes) == 0 {
		scopes = []string{"social:read"}
	}
	var client struct {
		ClientID string `json:"client_id"`
	}
	res := r.q.client().do("POST", "/oauth/register", obj{"client_name": "QA", "redirect_uris": []any{redirect}, "token_endpoint_auth_method": "none"})
	res.expect(t, 201)
	_ = json.Unmarshal(res.Body, &client)
	verifier := strings.Repeat("v", 64)
	sum := sha256.Sum256([]byte(verifier))
	form = url.Values{"response_type": {"code"}, "client_id": {client.ClientID}, "redirect_uri": {redirect}, "scope": {strings.Join(scopes, " ")}, "state": {"s"},
		"resource": {"http://app.test/mcp"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}, "code_verifier": {verifier}}
	if !consent {
		return form, ""
	}
	decision := obj{"approve": true, "workspace_id": r.w.ids["workspaceID"], "brand_ids": nil, "scopes": scopes}
	for k := range form {
		if k != "code_verifier" {
			decision[k] = form.Get(k)
		}
	}
	var out struct {
		Data struct {
			RedirectTo string `json:"redirect_to"`
		} `json:"data"`
	}
	res = who.c.do("POST", "/api/v1/oauth/authorize/decision", decision)
	res.expect(t, 200)
	_ = json.Unmarshal(res.Body, &out)
	u, err := url.Parse(out.Data.RedirectTo)
	if err != nil {
		t.Fatal(err)
	}
	return form, u.Query().Get("code")
}

// prepare brings about the state an operation needs, for the objects of ids (which it may replace), and returns what
// else the request then needs. who may be changed too.
func (r *qaRun) prepare(op qaOp, who *principal, ids map[string]string) func(*qaReq) {
	q := r.q
	t := q.t
	ws, err := uuid.Parse(ids["workspaceID"])
	if err != nil {
		t.Fatal(err)
	}
	owner := r.w.owner.c
	base := "/api/v1/workspaces/" + ids["workspaceID"]
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := q.pool.Exec(context.Background(), sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	approved := func() string {
		id := q.review(owner, ws, ids, unique("qa approved "))
		hash := q.row("SELECT encode(content_hash, 'hex') FROM approval_requests WHERE post_id = $1 AND status = 'pending'", id)
		owner.do("POST", base+"/posts/"+id+"/approve", obj{"content_hash": hash}).expect(t, 200)
		return id
	}
	setQuery := func(k, v string) func(*qaReq) { return func(req *qaReq) { req.query.Set(k, v) } }
	setBody := func(kv obj) func(*qaReq) { return func(req *qaReq) { put(kv)(ids, req) } }
	email := func() string { return "qa-" + uuid.NewString()[:13] + "@example.com" }
	switch strings.Replace(op.name(), wsp, "W", 1) {
	case "POST W/posts/{postID}/approve", "POST W/posts/{postID}/reject", "POST W/posts/{postID}/request-changes", "POST W/posts/{postID}/comments":
		ids["reviewPostID"] = q.review(owner, ws, ids, unique("qa review "))
		if strings.HasSuffix(op.path, "/comments") {
			ids["postID"] = ids["reviewPostID"]
		}
		hash := q.row("SELECT encode(content_hash, 'hex') FROM approval_requests WHERE post_id = $1 AND status = 'pending'", ids["reviewPostID"])
		version := q.row("SELECT post_version_id FROM approval_requests WHERE post_id = $1 AND status = 'pending'", ids["reviewPostID"])
		return func(req *qaReq) {
			b := body(req)
			if _, ok := b["content_hash"]; ok {
				b["content_hash"] = hash
			}
			if _, ok := b["version_id"]; ok {
				b["version_id"] = version
			}
		}
	case "POST W/posts/{postID}/submit":
		ids["postID"] = q.post(owner, ws, ids, unique("qa submit "))
		return setBody(obj{"content_hash": q.row("SELECT encode(v.content_hash, 'hex') FROM posts p JOIN post_versions v ON v.id = p.current_version_id WHERE p.id = $1", ids["postID"]),
			"version_id": q.row("SELECT current_version_id FROM posts WHERE id = $1", ids["postID"])})
	case "POST W/posts/{postID}/revoke", "POST W/posts/{postID}/publish-now", "POST W/posts/{postID}/schedule":
		exec("UPDATE queue_pauses SET resumed_at = now() WHERE workspace_id = $1 AND resumed_at IS NULL", ws)
		// An account of its own: the posting rules keep posts of one account apart.
		ids["accountID"] = q.mk(owner, base+"/social-accounts/mock", obj{"brand_id": ids["brandID"], "display_name": unique("qa ")})
		ids["social_account_id"] = ids["accountID"]
		ids["postID"] = approved()
		seen := obj{"version_id": q.row("SELECT current_version_id FROM posts WHERE id = $1", ids["postID"])}
		if strings.HasSuffix(op.path, "/revoke") {
			seen["content_hash"] = q.row("SELECT encode(content_hash, 'hex') FROM post_versions WHERE id = $1", seen["version_id"])
		}
		return setBody(seen)
	case "POST W/posts/{postID}/cancel":
		ids["postID"] = approved()
		owner.do("POST", base+"/posts/"+ids["postID"]+"/schedule", obj{"mode": "at", "at": time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)}).expect(t, 200)
	case "POST W/posts/{postID}/targets/{targetID}/resolve", "POST W/posts/{postID}/targets/{targetID}/retry", "GET W/analytics/posts/{postID}",
		"POST W/posts/{postID}/targets/{targetID}/delete-published",
		"POST W/posts/{postID}/targets/{targetID}/mark-removed":
		ids["postID"] = approved()
		ids["targetID"] = q.row("SELECT id FROM post_targets WHERE post_id = $1", ids["postID"])
		status := map[bool]string{true: "PUBLISHED", false: "FAILED"}[op.method == "GET" || strings.HasSuffix(op.path, "/delete-published") || strings.HasSuffix(op.path, "/mark-removed")]
		if strings.HasSuffix(op.path, "/resolve") {
			status = "UNKNOWN"
		}
		exec(`UPDATE post_targets SET status = $2, published_at = CASE WHEN $2 = 'PUBLISHED' THEN now() END,
			external_post_id = CASE WHEN $2 = 'PUBLISHED' THEN id::text END, scheduled_at = now() WHERE id = $1`, ids["targetID"], status)
		exec("UPDATE posts SET status = $2 WHERE id = $1", ids["postID"], status)
		return func(req *qaReq) {
			if b := body(req); strings.HasSuffix(op.path, "/resolve") {
				b["published"], b["external_url"] = true, "https://qa.invalid/p"
			}
		}
	case "POST W/posts/{postID}/series", "POST W/posts/{postID}/series/preview", "GET W/series/{seriesID}",
		"POST W/series/{seriesID}/pause", "POST W/series/{seriesID}/resume", "POST W/series/{seriesID}/stop", "POST W/series/{seriesID}/update-content":
		ids["postID"] = approved()
		rule := obj{"kind": "weekly", "start": time.Now().AddDate(0, 0, 1).UTC().Format(time.DateOnly), "time": "09:00", "count": 3}
		if strings.Contains(op.path, "{seriesID}") {
			ids["seriesID"] = q.mk(owner, base+"/posts/"+ids["postID"]+"/series", rule)
		}
		return func(req *qaReq) {
			b := body(req)
			if _, ok := b["version_id"]; ok {
				b["version_id"] = q.row("SELECT current_version_id FROM posts WHERE id = $1", ids["postID"])
			}
			switch {
			case strings.HasSuffix(op.path, "/series") || strings.HasSuffix(op.path, "/preview"):
				for k, v := range rule {
					b[k] = v
				}
				for _, k := range []string{"dates", "interval", "weekdays", "until"} {
					delete(b, k)
				}
			case strings.HasSuffix(op.path, "/pause") || strings.HasSuffix(op.path, "/stop"):
				b["cancel_posts"] = false
			}
		}
	case "POST W/queue/resume":
		ids["pause_id"] = q.row(`INSERT INTO queue_pauses (workspace_id, brand_id, reason, paused_by_type, paused_by_user_id) VALUES ($1, $2, 'qa', 'user', $3) RETURNING id`,
			ws, ids["brandID"], ids["userID"])
	case "PUT W/platform-apps/{family}", "PUT /api/v1/admin/platform-apps/{family}", "DELETE W/platform-apps/{family}", "DELETE /api/v1/admin/platform-apps/{family}":
		keys := obj{"client_id": "qaClient123", "client_secret": "qa-secret"}
		if op.method == "DELETE" {
			path := base + "/platform-apps/x"
			if strings.Contains(op.path, "/admin/") {
				path = "/api/v1/admin/platform-apps/x"
			}
			owner.do("PUT", path, keys).expect(t, 200)
			return nil
		}
		return func(req *qaReq) {
			b := body(req)
			for _, k := range []string{"version", "config_id", "tiktok_audited", "youtube_analytics_approved"} {
				delete(b, k)
			}
			for k, v := range keys {
				b[k] = v
			}
		}
	case "DELETE W/brands/{brandID}": // a brand of its own: the others are still needed
		ids["brandID"] = q.mk(owner, base+"/brands", obj{"name": unique("qa ")})
	case "DELETE W/roles/{roleID}":
		ids["roleID"] = q.mk(owner, base+"/roles", obj{"key": unique("qa_"), "name": unique("qa "), "permissions": []any{"posts.read"}})
	case "DELETE W/social-accounts/{accountID}":
		ids["accountID"] = q.mk(owner, base+"/social-accounts/mock", obj{"brand_id": ids["brandID"], "display_name": unique("qa ")})
	case "POST W/tcas/import":
		return func(req *qaReq) {
			req.query.Set("brand_id", ids["brandID"])
			req.raw, req.contentType = tcasCSV(), "text/csv"
		}
	case "GET W/tcas/programs/{programID}", "POST W/tcas/programs/{programID}/cancel", "POST W/tcas/programs/{programID}/verify":
		owner.do("GET", base+"/tcas/programs", nil).expect(t, 200)
		resImport, err := q.call(owner, "POST", base+"/tcas/import?brand_id="+ids["brandID"], "text/csv",
			tcasCSV())
		if err != nil || resImport.Status >= 300 {
			t.Fatalf("tcas import: %d %s %v", resImport.Status, resImport.Body, err)
		}
		ids["programID"] = q.row("SELECT id FROM tcas_programs ORDER BY id DESC LIMIT 1")
		var got struct {
			Data struct {
				DataVersion string `json:"data_version"`
			} `json:"data"`
		}
		res := owner.do("GET", base+"/tcas/programs/"+ids["programID"], nil)
		res.expect(t, 200)
		_ = json.Unmarshal(res.Body, &got)
		return func(req *qaReq) {
			if b := body(req); b != nil {
				b["data_version"], b["application_end_time"] = got.Data.DataVersion, "18:00"
			}
		}
	case "POST W/media/{mediaID}/complete", "PUT /api/v1/media-files/{token}", "GET /api/v1/media-files/{token}":
		png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\nIDATx\x9cc\x00\x01\x00\x00\x05\x00\x01\r\n-\xb4\x00\x00\x00\x00IEND\xaeB`\x82")
		var up struct {
			Data struct {
				Media  struct{ ID string } `json:"asset"`
				Upload struct {
					URL string `json:"url"`
				} `json:"upload"`
				ID  string `json:"id"`
				URL string `json:"upload_url"`
			} `json:"data"`
		}
		res := owner.do("POST", base+"/media/uploads", obj{"brand_id": ids["brandID"], "filename": "qa.png", "content_type": "image/png", "size_bytes": len(png)})
		res.expect(t, 201)
		if err := json.Unmarshal(res.Body, &up); err != nil {
			t.Fatal(err)
		}
		link := up.Data.Upload.URL + up.Data.URL
		u, err := url.Parse(link)
		if err != nil || !strings.Contains(u.Path, "/media-files/") {
			t.Fatalf("upload answer: %s", res.Body)
		}
		ids["token"] = u.Path[strings.LastIndex(u.Path, "/")+1:]
		ids["mediaID"] = up.Data.Media.ID + up.Data.ID
		if op.method != "PUT" {
			if res, err := q.call(q.client(), "PUT", u.Path+"?"+u.RawQuery, "image/png", png); err != nil || res.Status >= 300 {
				t.Fatalf("upload: %d %s %v", res.Status, res.Body, err)
			}
		}
		if op.method == "GET" { // a download link, not the upload link
			owner.do("POST", base+"/media/"+ids["mediaID"]+"/complete", nil).expect(t, 200)
			var got struct {
				Data struct {
					URL string `json:"url"`
				} `json:"data"`
			}
			res := owner.do("GET", base+"/media/"+ids["mediaID"], nil)
			res.expect(t, 200)
			_ = json.Unmarshal(res.Body, &got)
			if u, err = url.Parse(got.Data.URL); err != nil || !strings.Contains(u.Path, "/media-files/") {
				t.Fatalf("media answer: %s", res.Body)
			}
			ids["token"] = u.Path[strings.LastIndex(u.Path, "/")+1:]
		}
		return func(req *qaReq) {
			if op.method == "PUT" {
				req.raw, req.contentType = png, "image/png"
			}
			if op.path != wsp+"/media/{mediaID}/complete" {
				req.query = u.Query()
			}
		}
	case "POST W/automations/{automationID}/webhook-secret", "POST /webhooks/automations/{automationID}":
		res := owner.do("POST", "/api/v1/workspaces/"+r.w.ids["workspaceID"]+"/automations", obj{"brand_id": r.w.ids["brandID"], "name": unique("qa hook rule "),
			"trigger_type": "webhook_received", "actions": []any{obj{"type": "send_notification", "message": "qa"}}})
		res.expect(t, 201)
		var out struct {
			Data struct {
				ID, Secret string
				Webhook    string `json:"webhook_secret"`
			} `json:"data"`
		}
		_ = json.Unmarshal(res.Body, &out)
		ids["automationID"] = out.Data.ID
		if strings.HasPrefix(op.path, "/webhooks/") {
			*who = principal{name: "signed sender", c: q.client()}
			return func(req *qaReq) {
				req.raw = []byte(`{"title":"qa","text":"qa","url":"https://qa.invalid/x"}`)
				req.headers = []string{"X-DS-Signature", sign(out.Data.Webhook, req.raw)}
			}
		}
	case "POST /webhooks/inbound/{integrationID}":
		res := owner.do("POST", "/api/v1/workspaces/"+r.w.ids["workspaceID"]+"/integrations", obj{"brand_id": r.w.ids["brandID"], "type": "generic_webhook", "name": "qa inbound"})
		res.expect(t, 201)
		var out struct {
			Data struct {
				ID     string `json:"id"`
				Secret string `json:"webhook_secret"`
			} `json:"data"`
		}
		_ = json.Unmarshal(res.Body, &out)
		ids["integrationID"] = out.Data.ID
		*who = principal{name: "signed sender", c: q.client()}
		return func(req *qaReq) {
			req.raw = []byte(`{"event":"article.published","article":{"id":"qa1","url":"https://qa.invalid/n","title":"qa","status":"published"}}`)
			req.headers = []string{"X-DS-Signature", sign(out.Data.Secret, req.raw)}
		}
	case "POST W/event-webhooks/{webhookID}/deliveries/{deliveryID}/redeliver":
		owner.do("POST", base+"/event-webhooks/"+ids["eventWebhookID"]+"/ping", nil).expect(t, 202)
		ids["deliveryID"] = q.row("SELECT id FROM webhook_deliveries WHERE webhook_id = $1 ORDER BY id DESC LIMIT 1", ids["eventWebhookID"])
		exec("UPDATE webhook_deliveries SET status = 'failed' WHERE id = $1", ids["deliveryID"])
	case "GET /metrics":
		return func(req *qaReq) { req.headers = []string{"Authorization", "Bearer " + qaMetricsToken} }
	case "GET /api/v1/invitations/lookup", "POST /api/v1/invitations/accept":
		to := email()
		owner.do("POST", base+"/invitations", obj{"email": to, "role_id": ids["roleID"], "all_brands": true}).expect(t, 201)
		token := r.mailToken(to)
		*who = principal{name: "invited", c: q.client()}
		if op.method == "GET" {
			return setQuery("token", token)
		}
		return setBody(obj{"token": token, "display_name": "qa", "password": testPassword})
	case "GET /api/v1/auth/register/lookup", "POST /api/v1/auth/register/verify":
		to := email()
		q.client().do("POST", "/api/v1/auth/register", obj{"email": to}).expect(t, 202)
		token := r.mailToken(to)
		if op.method == "GET" {
			return setQuery("token", token)
		}
		return setBody(obj{"token": token, "display_name": "qa", "password": testPassword, "workspace_name": unique("qa ")})
	case "POST /api/v1/auth/password/reset", "POST /api/v1/auth/password/reset/revoke-keys":
		to := email()
		_, theirs := q.createUser(to, "reset", unique("qa reset "))
		// With an API key still working, the answer of the reset offers to revoke it.
		q.login(to).do("POST", "/api/v1/workspaces/"+theirs.String()+"/api-keys", obj{"name": "qa", "scopes": []any{"posts.read"}}).expect(t, 201)
		q.client().do("POST", "/api/v1/auth/password/forgot", obj{"email": to}).expect(t, 202)
		token := r.mailToken(to)
		if op.path == "/api/v1/auth/password/reset" {
			return setBody(obj{"token": token, "password": "another long passphrase 42"})
		}
		res := q.client().do("POST", "/api/v1/auth/password/reset", obj{"token": token, "password": "another long passphrase 42"})
		res.expect(t, 200)
		var out struct {
			Data struct {
				Revoke string `json:"revoke_token"`
				Keys   []struct {
					ID string `json:"id"`
				} `json:"api_keys"`
			} `json:"data"`
		}
		_ = json.Unmarshal(res.Body, &out)
		return setBody(obj{"revoke_token": out.Data.Revoke, "key_ids": []any{out.Data.Keys[0].ID}})
	case "POST /api/v1/me/2fa/enable", "POST /api/v1/me/2fa/disable", "POST /api/v1/me/2fa/recovery-codes":
		res := who.c.do("POST", "/api/v1/me/2fa/setup", nil)
		res.expect(t, 200)
		var out struct {
			Data struct{ Secret string } `json:"data"`
		}
		_ = json.Unmarshal(res.Body, &out)
		code := func(offset int64) string {
			c, err := security.TOTPCode(out.Data.Secret, security.TOTPStep(time.Now())+offset)
			if err != nil {
				t.Fatal(err)
			}
			return c
		}
		offset := int64(0)
		if op.path != "/api/v1/me/2fa/enable" {
			who.c.do("POST", "/api/v1/me/2fa/enable", obj{"code": code(0), "password": testPassword}).expect(t, 200)
			offset = 1 // a code works once
		}
		return setBody(obj{"code": code(offset), "password": testPassword})
	case "DELETE /api/v1/me/sessions/{sessionID}":
		address := email()
		q.createUser(address, "sessions", "")
		*who = principal{name: "throwaway user", c: q.login(address)}
		q.login(address)
		ids["sessionID"] = q.row(`SELECT s.id FROM sessions s JOIN users u ON u.id = s.user_id WHERE u.email = $1 AND s.revoked_at IS NULL ORDER BY s.created_at DESC LIMIT 1`, address)
	case "DELETE /api/v1/oauth/grants/{familyID}":
		form, code := r.oauthFlow(r.w.owner, true)
		form.Set("grant_type", "authorization_code")
		form.Set("code", code)
		res, err := q.call(q.client(), "POST", "/oauth/token", "application/x-www-form-urlencoded", []byte(form.Encode()))
		if err != nil || res.Status != 200 {
			t.Fatalf("token: %d %s %v", res.Status, res.Body, err)
		}
		ids["familyID"] = q.row("SELECT family_id FROM oauth_tokens ORDER BY created_at DESC LIMIT 1")
	case "POST /oauth/token", "POST /oauth/revoke":
		form, code := r.oauthFlow(r.w.owner, true)
		form.Set("grant_type", "authorization_code")
		form.Set("code", code)
		if op.path == "/oauth/revoke" {
			form.Set("token", "dsat_unknown")
		}
		return func(req *qaReq) { req.raw = []byte(form.Encode()) }
	case "GET /api/v1/oauth/authorize", "GET /oauth/authorize", "POST /api/v1/oauth/authorize/decision":
		form, _ := r.oauthFlow(r.w.owner, false)
		form.Del("code_verifier")
		if op.method == "GET" {
			return func(req *qaReq) { req.query = form }
		}
		kv := obj{"approve": true, "workspace_id": ids["workspaceID"], "brand_ids": nil, "scopes": []any{"social:read"}}
		for k := range form {
			kv[k] = form.Get(k)
		}
		return func(req *qaReq) { req.body = kv }
	}
	return nil
}

// request is the valid request of an operation as it was last used properly.
func (r *qaRun) request(op qaOp) qaReq {
	ids := r.current[op.name()]
	if ids == nil {
		ids = r.w.ids
	}
	req := r.valid(op, ids)
	if f := r.after[op.name()]; f != nil {
		f(&req)
	}
	return req
}

func tcasCSV() []byte {
	return []byte("university,faculty,program,tcas_year,tcas_round,application_end_date,announcement_url\nQA,Faculty," + unique("p") + ",2570,1,2030-02-01,https://qa.invalid/a\n")
}

// lenientRules saves posting rules that stop nothing the later operations do.
func lenientRules(_ map[string]string, req *qaReq) {
	req.body = obj{"min_interval_minutes": 0, "daily_post_limit": 100, "blackouts": []any{}, "holidays": []any{}}
}
