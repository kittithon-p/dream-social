package server_test

// The QA round over every operation of api/openapi.yaml. Expected of every request, however odd: no server error,
// nothing of another workspace, the documented statuses and error format, and answers that match their schema.
//
//	go test -run TestQA ./internal/server/             a sample of the odd requests (every run)
//	QA_LONG=1 go test -timeout 60m -run TestQA ./internal/server/    all of them

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
)

type qaReq struct {
	params      map[string]string // path parameters, already escaped
	query       url.Values
	rawQuery    string // used as it is when set
	body        any    // encoded as JSON unless raw is set
	raw         []byte
	hasBody     bool
	contentType string
	headers     []string
}

type qaRun struct {
	q        *qaEnv
	spec     *qaSpec
	w        *qaWorld
	long     bool
	mu       sync.Mutex
	findings map[string]string
	requests int
}

func TestQA(t *testing.T) {
	q := newQAEnv(t)
	r := &qaRun{q: q, spec: loadSpec(t), w: newQAWorld(q), long: os.Getenv("QA_LONG") != "", findings: map[string]string{}}
	before := r.otherWorkspace(t)
	for _, op := range r.spec.ops {
		if skipped[op.name()] != "" {
			continue
		}
		r.anonymous(op)
		r.isolation(op)
		r.permissions(op)
		r.odd(op)
		r.twice(op)
	}
	for table, sum := range r.otherWorkspace(t) {
		if before[table] != sum {
			t.Errorf("the other workspace changed: %s", table)
		}
	}
	t.Logf("%d operations, %d requests, %d findings", len(r.spec.ops), r.requests, len(r.findings))
	for _, k := range slices.Sorted(maps.Keys(r.findings)) {
		t.Errorf("%s\n      %s", k, r.findings[k])
	}
}

// skipped operations and why.
var skipped = map[string]string{}

// otherWorkspace sums up every row of the other workspace.
func (r *qaRun) otherWorkspace(t *testing.T) map[string]string {
	t.Helper()
	rows, err := r.q.pool.Query(context.Background(), `SELECT table_name FROM information_schema.columns c JOIN information_schema.tables USING (table_schema, table_name)
		WHERE table_schema = 'public' AND column_name = 'workspace_id' AND table_type = 'BASE TABLE'`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, n)
	}
	out := map[string]string{}
	for _, n := range tables {
		out[n] = r.q.row(fmt.Sprintf("SELECT count(*) || ' ' || COALESCE(md5(string_agg(x::text, ',' ORDER BY x::text)), '') FROM %q x WHERE workspace_id = $1", n), r.w.other["workspaceID"])
	}
	return out
}

// --- building requests ----------------------------------------------------------------------------------------------

func pathNames(path string) []string {
	var out []string
	for _, part := range strings.Split(path, "/") {
		if strings.HasPrefix(part, "{") {
			out = append(out, strings.Trim(part, "{}"))
		}
	}
	return out
}

func pathID(op qaOp, name string, ids map[string]string) string {
	switch {
	case name == "webhookID" && strings.Contains(op.path, "event-webhooks"):
		return ids["eventWebhookID"]
	case name == "webhookID":
		return ids["automationWebhookID"]
	case name == "postID" && (strings.HasSuffix(op.path, "/approve") || strings.HasSuffix(op.path, "/reject") || strings.HasSuffix(op.path, "/request-changes")):
		return ids["reviewPostID"]
	case name == "keyID" || name == "apiKeyID":
		return ids["keyID"]
	}
	if v := ids[name]; v != "" {
		return v
	}
	return uuid.NewString()
}

// bodyIDs are the values the sampler puts into properties of these names.
func bodyIDs(ids map[string]string) map[string]any {
	out := map[string]any{
		"timezone": "Asia/Bangkok", "locale": "en", "language": "en", "default_language": "en", "color": "#112233", "currency": "THB", "slug": "qa-slug",
		"url": "https://qa.invalid/x", "base_url": "https://qa.invalid/v1", "link_url": "https://qa.invalid/x", "external_url": "https://qa.invalid/x",
		"password": testPassword, "current_password": testPassword, "new_password": "another long passphrase 42", "code": "000000",
		"from": "2026-01-01", "to": "2026-02-01", "local_date": "2030-01-02", "local_time": "10:30", "ends_on": "2030-02-01", "starts_on": "2030-01-01",
		"slugs": []any{"qa"}, "events": []any{"post.published"}, "scopes": []any{"posts.read"}, "permissions": []any{"posts.read"},
		"targets":   []any{obj{"social_account_id": ids["social_account_id"]}},
		"brand_ids": []any{ids["brandID"]}, "key_ids": []any{ids["keyID"]}, "ids": []any{ids["ids"]}, "external_account_ids": []any{"qa"},
	}
	for _, k := range []string{"brand_id", "campaign_id", "social_account_id", "role_id", "folder_id", "parent_id", "media_asset_id", "article_id", "post_id",
		"website_id", "webhook_id", "workspace_id", "user_id", "pause_id"} {
		out[k] = ids[k]
	}
	return out
}

// valid is a request that should be accepted, as far as the document tells.
func (r *qaRun) valid(op qaOp, ids map[string]string) qaReq {
	req := qaReq{params: map[string]string{}, query: url.Values{}}
	for _, n := range pathNames(op.path) {
		req.params[n] = pathID(op, n, ids)
	}
	for _, p := range op.params {
		if p["in"] == "query" && p["required"] == true {
			name := fmt.Sprint(p["name"])
			req.query.Set(name, fmt.Sprint(r.spec.sample(p["schema"].(obj), name, bodyIDs(ids), 1)))
		}
	}
	switch {
	case op.body == nil && op.bodyType == "":
	case op.bodyType == "application/x-www-form-urlencoded":
		form := url.Values{}
		if body, ok := r.spec.sample(op.body, "", bodyIDs(ids), 0).(obj); ok {
			for k, v := range body {
				form.Set(k, fmt.Sprint(v))
			}
		}
		req.raw, req.hasBody, req.contentType = []byte(form.Encode()), true, op.bodyType
	case op.bodyType != "application/json":
		req.raw, req.hasBody, req.contentType = []byte("qa,data\n1,2\n"), true, op.bodyType
	default:
		req.body, req.hasBody, req.contentType = r.spec.sample(op.body, "", bodyIDs(ids), 0), true, "application/json"
	}
	return req
}

func (r *qaRun) send(op qaOp, who principal, req qaReq) (resp, bool) {
	path := op.path
	for n, v := range req.params {
		path = strings.ReplaceAll(path, "{"+n+"}", v)
	}
	if req.rawQuery != "" {
		path += "?" + req.rawQuery
	} else if len(req.query) > 0 {
		path += "?" + req.query.Encode()
	}
	var body []byte
	if req.hasBody {
		body = req.raw
		if body == nil {
			body, _ = json.Marshal(req.body)
		}
	}
	res, err := r.q.call(who.c, op.method, path, req.contentType, body, req.headers...)
	r.mu.Lock()
	r.requests++
	r.mu.Unlock()
	if err != nil {
		r.find(op, "no answer", fmt.Sprintf("%s: %v", who.name, err))
		return res, false
	}
	return res, true
}

func (r *qaRun) find(op qaOp, what, detail string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := op.name() + ": " + what
	if _, ok := r.findings[k]; !ok {
		if len(detail) > 700 {
			detail = detail[:700] + "…"
		}
		r.findings[k] = detail
	}
}

var generic = []int{400, 401, 403, 404, 405, 413, 415, 422, 429}

// check holds every answer to the rules that apply to all requests.
func (r *qaRun) check(op qaOp, who principal, label string, req qaReq, res resp) {
	sent := req.raw
	if sent == nil && req.hasBody {
		sent, _ = json.Marshal(req.body)
	}
	if len(sent) > 250 {
		sent = sent[:250]
	}
	detail := fmt.Sprintf("%s, %s, query %q, body %q -> %d %.300s", who.name, label, cmpOr(req.rawQuery, req.query.Encode()), sent, res.Status, res.Body)
	if who.name != "other owner" && strings.Contains(string(res.Body), marker) {
		r.find(op, "shows data of the other workspace", detail)
	}
	if res.Status >= 500 && (res.Status != 503 || op.path != "/readyz") && !documented(op, res.Status) {
		r.find(op, "server error "+strconv.Itoa(res.Status)+" "+res.code(), detail+" | "+r.q.logs.matching(res.Header.Get("X-Request-ID")))
		return
	}
	if res.Status >= 400 {
		var body struct {
			Error     any    `json:"error"`
			RequestID string `json:"request_id"`
		}
		isJSON := json.Unmarshal(res.Body, &body) == nil
		switch {
		case strings.HasPrefix(op.path, "/api/v1/") && !strings.Contains(op.path, "media-files"):
			e, _ := body.Error.(obj)
			if !isJSON || e["code"] == nil || e["message"] == nil || body.RequestID == "" {
				r.find(op, "error without the documented envelope", detail)
			}
		case strings.HasPrefix(op.path, "/oauth/") && op.method == "POST":
			if !isJSON || body.Error == nil {
				r.find(op, "error without an error field", detail)
			}
		}
	}
	// Documented for every change with an Idempotency-Key, in the description of the document.
	replayed := len(req.headers) > 0 && req.headers[0] == "Idempotency-Key" && strings.HasPrefix(res.code(), "idempotency_")
	if !documented(op, res.Status) && !slices.Contains(generic, res.Status) && res.Status < 500 && !replayed {
		r.find(op, fmt.Sprintf("undocumented status %d %s", res.Status, res.code()), detail)
	}
	if res.Status < 300 {
		response, _ := op.raw["responses"].(obj)[strconv.Itoa(res.Status)].(obj)
		if response == nil {
			return
		}
		content, _ := r.spec.deref(response)["content"].(obj)
		if j, ok := content["application/json"].(obj); ok {
			if schema, ok := j["schema"].(obj); ok {
				var value any
				if err := json.Unmarshal(res.Body, &value); err != nil {
					r.find(op, "answer is not JSON", detail)
				} else if msg := r.spec.validate(schema, value, "body", 0); msg != "" {
					r.find(op, "answer does not match the schema", msg+" | "+detail)
				}
			}
		}
	}
}

func documented(op qaOp, status int) bool {
	responses, _ := op.raw["responses"].(obj)
	_, ok := responses[strconv.Itoa(status)]
	return ok
}

func (r *qaRun) try(op qaOp, who principal, label string, req qaReq) (resp, bool) {
	res, ok := r.send(op, who, req)
	if ok {
		r.check(op, who, label, req, res)
	}
	return res, ok
}

// --- who may ---------------------------------------------------------------------------------------------------------

// account says whether the operation acts on the signed-in account itself and would cut the principal off.
func account(op qaOp) bool {
	return strings.HasPrefix(op.path, "/api/v1/me") || strings.HasPrefix(op.path, "/api/v1/auth") || strings.HasPrefix(op.path, "/api/v1/invitations")
}

// actor is the principal that may do the operation: the owner, or somebody of no consequence for account operations.
func (r *qaRun) actor(op qaOp) principal {
	switch {
	case op.public:
		return principal{name: "anonymous", c: r.q.client()}
	case account(op):
		email := "qa-" + uuid.NewString()[:13] + "@example.com"
		r.q.createUser(email, "throwaway", "")
		return principal{name: "throwaway user", c: r.q.login(email), perms: []string{}}
	}
	return r.w.owner
}

func (r *qaRun) anonymous(op qaOp) {
	if op.public {
		return
	}
	req := r.valid(op, r.w.ids)
	res, ok := r.try(op, principal{name: "anonymous", c: r.q.client()}, "not signed in", req)
	if ok && res.Status != 401 && res.Status != 403 && res.Status != 404 {
		r.find(op, "answers a request without credentials", fmt.Sprintf("%d %.300s", res.Status, res.Body))
	}
}

// isolation: our owner asks for what belongs to the other workspace.
func (r *qaRun) isolation(op qaOp) {
	names := pathNames(op.path)
	if op.public || account(op) {
		return
	}
	deny := func(label string, req qaReq, mustFail bool) {
		res, ok := r.try(op, r.w.owner, label, req)
		if ok && mustFail && res.Status < 300 {
			r.find(op, label+" is accepted", fmt.Sprintf("%d %.300s", res.Status, res.Body))
		}
	}
	if slices.Contains(names, "workspaceID") {
		deny("the other workspace", r.valid(op, r.w.other), true)
	}
	mixed := r.valid(op, r.w.ids)
	theirs := false
	for _, n := range names {
		if v := pathID(op, n, r.w.other); n != "workspaceID" && n != "provider" && n != "code" && n != "token" && v != pathID(op, n, r.w.ids) {
			mixed.params[n], theirs = v, true
		}
	}
	// A list with a foreign id may be answered with nothing; a change or a read of one thing must fail.
	if theirs {
		deny("an id of the other workspace in the path", mixed, true)
	}
	if body, ok := r.valid(op, r.w.ids).body.(obj); ok {
		for _, k := range slices.Sorted(maps.Keys(body)) {
			foreign, ok := bodyIDs(r.w.other)[k]
			if !ok || !strings.HasSuffix(k, "_id") && !strings.HasSuffix(k, "_ids") && k != "ids" && k != "targets" {
				continue
			}
			req := r.valid(op, r.w.ids)
			req.body.(obj)[k] = foreign
			// Marking notifications read skips what is not yours, without an error.
			deny("a "+k+" of the other workspace", req, k != "ids")
		}
	}
	for _, p := range op.params {
		name := fmt.Sprint(p["name"])
		if foreign, ok := r.w.other[name]; ok && p["in"] == "query" {
			req := r.valid(op, r.w.ids)
			req.query.Set(name, foreign)
			deny("?"+name+" of the other workspace", req, false)
		}
	}
}

// permissions: everybody who lacks the permission of the operation is refused.
func (r *qaRun) permissions(op qaOp) {
	for _, who := range r.w.others {
		lacks := op.permission != "" && !who.has(op.permission)
		sessionOnly := op.sessionOnly && who.apiKey
		if !lacks && !sessionOnly {
			// Allowed by the document: it must still answer properly. Changes are left to the owner.
			if op.method == "GET" && !op.public && !account(op) {
				r.try(op, who, "allowed read", r.valid(op, r.w.ids))
			}
			continue
		}
		res, ok := r.try(op, who, "without the permission", r.valid(op, r.w.ids))
		if ok && res.Status != 401 && res.Status != 403 && res.Status != 404 {
			r.find(op, "is not refused without the permission "+op.permission, fmt.Sprintf("%s: %d %.300s", who.name, res.Status, res.Body))
		}
	}
}

// --- odd requests ----------------------------------------------------------------------------------------------------

type mutation struct {
	label string
	apply func(*qaReq)
}

var oddStrings = map[string]string{
	"empty": "", "spaces": "   ", "a zero byte": "a\x00b", "bidi and emoji": "\u202eabc\u2066 👩‍👩‍👧‍👦 \ufeff\u200b é̂̃ ' OR 1=1 --<script>%s{{.}}../",
	"very long": strings.Repeat("ก", 70_000), "a newline header": "x\r\nSet-Cookie: a=b",
}

func (r *qaRun) mutations(op qaOp) []mutation {
	var out []mutation
	// pick keeps all cases in the long run, else a changing few, so that together the operations cover every kind.
	seed := 0
	for _, c := range op.name() {
		seed = (seed*31 + int(c)) % 9973
	}
	pick := func(group []mutation, n int) {
		if r.long || len(group) <= n {
			out = append(out, group...)
			return
		}
		for i := range n {
			out = append(out, group[(seed+i*(len(group)/n+1))%len(group)])
		}
		seed++
	}
	base := r.valid(op, r.w.ids)
	for name, v := range map[string]string{"User-Agent": "qa\xff\xfe", "Accept-Language": strings.Repeat("th,", 2000), "X-Request-ID": "a b\xff",
		"If-Match": "\"junk\"", "Idempotency-Key": "k\xff\xfe-12345678", "Origin": "https://evil.example.com", "Content-Encoding": "gzip"} {
		if name == "Origin" && op.method == "GET" {
			continue
		}
		out = append(out, mutation{"header " + name + " is odd", func(q *qaReq) { q.headers = []string{name, v} }})
	}
	sortMutations(out)
	if !r.long {
		out = []mutation{out[len(op.path)%len(out)], out[len(out)-1]} // two of them, one always User-Agent
	}
	for _, n := range pathNames(op.path) {
		var group []mutation
		for label, v := range map[string]string{"not an id": "abc", "the nil id": uuid.Nil.String(), "a zero byte": "%00", "bad UTF-8": "%ff%fe",
			"a long segment": strings.Repeat("a", 3000), "dots": "..%2F..%2Fetc"} {
			group = append(group, mutation{n + " is " + label, func(q *qaReq) { q.params[n] = v }})
		}
		sortMutations(group)
		pick(group, 2)
	}
	queryNames := []string{}
	for _, p := range op.params {
		if p["in"] == "query" {
			queryNames = append(queryNames, fmt.Sprint(p["name"]))
		}
	}
	if op.method == "GET" {
		queryNames = append(queryNames, "limit", "cursor", "brand_id", "q", "from")
	}
	slices.Sort(queryNames)
	for _, n := range slices.Compact(queryNames) {
		var group []mutation
		for label, v := range map[string]string{"junk": "abc", "negative": "-1", "huge": "99999999999999999999999", "zero": "0", "a zero byte": "%00",
			"bad UTF-8": "%ff%fe", "very long": strings.Repeat("a", 8000), "bidi": url.QueryEscape("\u202e👩‍👩‍👧"), "a far date": "999999-99-99",
			"the year 9999": "9999-12-31", "an array": "a&" + n + "=b", "brackets": "%27%22%3B--"} {
			group = append(group, mutation{"?" + n + " is " + label, func(q *qaReq) { q.rawQuery = strings.TrimPrefix(q.query.Encode()+"&"+n+"="+v, "&") }})
		}
		sortMutations(group)
		pick(group, 2)
	}
	if !base.hasBody {
		return out
	}
	var whole []mutation
	rawBody := func(label, contentType, body string) {
		whole = append(whole, mutation{label, func(q *qaReq) {
			q.raw = []byte(body)
			if contentType != "" {
				q.contentType = contentType
			}
		}})
	}
	switch op.bodyType {
	case "application/x-www-form-urlencoded":
		rawBody("form fields with a zero byte", "", "grant_type=%00&client_id=%00&token=%00&code=%00&redirect_uri=%00&refresh_token=%00")
		rawBody("form fields with bad UTF-8", "", "grant_type=refresh_token&client_id=%ff%fe&token=%ff&refresh_token=%ff")
	case "text/csv":
		rawBody("CSV with a zero byte", "", "university,faculty,program,round,year\na\x00,b,c,1,2570\n")
	}
	rawBody("not JSON", "", "{")
	rawBody("no body", "", "")
	rawBody("null", "", "null")
	rawBody("an array", "", "[1,2]")
	rawBody("a string", "", `"x"`)
	rawBody("deeply nested", "", strings.Repeat("[", 100_000))
	rawBody("trailing data", "", `{}{}`)
	rawBody("text/plain", "text/plain", "{}")
	rawBody("a huge body", "", `{"x":"`+strings.Repeat("a", 3<<20)+`"}`)
	rawBody("a lone surrogate", "", `{"name":"\ud800","title":"\udfff","caption":"\ud800"}`)
	rawBody("bad UTF-8 bytes", "", "{\"name\":\"\xff\xfe\",\"title\":\"\xc3\"}")
	out = append(out, whole...)
	if _, ok := base.body.(obj); !ok {
		return out
	}
	set := func(k string, v any) func(*qaReq) {
		return func(q *qaReq) {
			c := maps.Clone(q.body.(obj))
			c[k] = v
			q.body = c
		}
	}
	out = append(out, mutation{"an unknown field", set("qa_unknown", "x")})
	props, _ := op.body["properties"].(obj)
	for _, k := range slices.Sorted(maps.Keys(props)) {
		var group []mutation
		values := map[string]any{"a number": 12345, "a boolean": true, "null": nil, "an object": obj{"a": obj{"b": "c"}}, "an array": []any{1, "a", nil},
			"a huge number": json.Number("1e308"), "a negative number": -1, "2^63": json.Number("9223372036854775808"), "a fraction": 1.5,
			"a string": "x", "many items": slices.Repeat([]any{"a"}, 5000), "an array of nulls": []any{nil, nil}, "an array of objects": []any{obj{}}}
		for label, s := range oddStrings {
			values[label] = s
			values[label+" in a list"] = []any{s}
		}
		for label, v := range values {
			group = append(group, mutation{k + " is " + label, set(k, v)})
		}
		group = append(group, mutation{k + " is missing", func(q *qaReq) {
			c := maps.Clone(q.body.(obj))
			delete(c, k)
			q.body = c
		}})
		// Nested objects (settings, rules): odd values one level down.
		if p, ok := props[k].(obj); ok {
			if inner, ok := r.spec.deref(p)["properties"].(obj); ok {
				for _, ik := range slices.Sorted(maps.Keys(inner)) {
					group = append(group, mutation{k + "." + ik + " is huge", set(k, obj{ik: json.Number("1e308")})},
						mutation{k + "." + ik + " holds a zero byte", set(k, obj{ik: "a\x00b"})}, mutation{k + "." + ik + " is a list with a zero byte", set(k, obj{ik: []any{"a\x00b"}})})
				}
			}
		}
		sortMutations(group)
		pick(group, 3)
	}
	return out
}

func sortMutations(m []mutation) {
	slices.SortFunc(m, func(a, b mutation) int { return strings.Compare(a.label, b.label) })
}

func (r *qaRun) odd(op qaOp) {
	who := r.actor(op)
	r.try(op, who, "a normal request", r.valid(op, r.w.ids))
	for _, m := range r.mutations(op) {
		req := r.valid(op, r.w.ids)
		m.apply(&req)
		res, ok := r.try(op, who, m.label, req)
		// The session ended (the document's own operations do that): go on with a new one.
		if ok && res.Status == 401 && !op.public {
			who = r.actor(op)
		}
	}
}

// twice sends the same change several times at once, with and without an idempotency key.
func (r *qaRun) twice(op qaOp) {
	if op.method == "GET" {
		return
	}
	who := r.actor(op)
	for _, key := range []string{"qa-" + uuid.NewString(), ""} {
		req := r.valid(op, r.w.ids)
		if key != "" {
			req.headers = []string{"Idempotency-Key", key}
		}
		var wg sync.WaitGroup
		for range 6 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				r.try(op, who, "sent six times at once", req)
			}()
		}
		wg.Wait()
		r.try(op, who, "sent again", req)
	}
}
