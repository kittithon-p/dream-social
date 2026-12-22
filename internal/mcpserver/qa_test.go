package mcpserver_test

// The permission part of the QA round for every MCP tool: without the OAuth scope, without the role permission, for a
// brand the token was not granted and for another workspace. Arguments are made from each tool's input schema.

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kittithon-p/dream-social/internal/posts/apitest"
)

const qaMarker = "QAMAIN"

// qaArg is a schema-valid value; ids gives values for properties by name.
func qaArg(schema map[string]any, name string, ids map[string]any, depth int) any {
	if v, ok := ids[name]; ok {
		return v
	}
	if e, _ := schema["enum"].([]any); len(e) > 0 {
		return e[0]
	}
	kind, _ := schema["type"].(string)
	if list, ok := schema["type"].([]any); ok {
		for _, k := range list {
			if k != "null" {
				kind, _ = k.(string)
			}
		}
	}
	switch kind {
	case "object":
		out := map[string]any{}
		required, _ := schema["required"].([]any)
		props, _ := schema["properties"].(map[string]any)
		for k, p := range props {
			// Everything of the top level that names something, and what is required.
			if _, known := ids[k]; slices.Contains(required, any(k)) || known && depth == 0 {
				out[k] = qaArg(p.(map[string]any), k, ids, depth+1)
			}
		}
		return out
	case "array":
		if item, ok := schema["items"].(map[string]any); ok && depth < 3 {
			return []any{qaArg(item, strings.TrimSuffix(name, "s"), ids, depth+1)}
		}
		return []any{}
	case "integer", "number":
		return 1
	case "boolean":
		return false
	}
	switch {
	case strings.HasSuffix(name, "_id"):
		return uuid.NewString()
	case name == "idempotency_key":
		return key()
	case strings.HasSuffix(name, "_at") || name == "at":
		return time.Now().Add(72 * time.Hour).UTC().Format(time.RFC3339)
	case name == "from":
		return "2026-01-01"
	case name == "to":
		return "2026-02-01"
	case strings.Contains(name, "url"):
		return "https://qa.invalid/x"
	}
	return "qa " + name
}

func TestQAToolPermissions(t *testing.T) {
	f := newMCP(t)
	full, _ := f.token(allScopes, nil)
	admin := f.connect(full, "2025-06-18")

	// Something of brand A to ask for.
	post := admin.ok("create_draft", with(f.content(qaMarker+" secret plan"), "idempotency_key", key()))
	var made struct {
		Post struct {
			ID string `json:"id"`
		} `json:"post"`
		ID string `json:"id"`
	}
	_ = json.Unmarshal(post.Data, &made)
	postID := made.Post.ID + made.ID
	if postID == "" {
		t.Fatalf("no post id in %s", post.Data)
	}
	ids := map[string]any{"workspace_id": f.owner.WS.String(), "brand_id": f.owner.BrandA.String(), "post_id": postID, "social_account_id": f.account.String(),
		"brand_ids": []any{f.owner.BrandA.String()}, "targets": []any{map[string]any{"social_account_id": f.account.String(), "content_format": "feed"}}}

	listed, err := admin.s.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if listed.NextCursor != "" || len(listed.Tools) < 40 {
		t.Fatalf("%d tools listed", len(listed.Tools))
	}
	args := func(tool *mcp.Tool, ids map[string]any) map[string]any {
		raw, _ := json.Marshal(tool.InputSchema)
		var schema map[string]any
		_ = json.Unmarshal(raw, &schema)
		out, _ := qaArg(schema, "", ids, 0).(map[string]any)
		return out
	}
	call := func(s session, tool *mcp.Tool, ids map[string]any) out {
		a := args(tool, ids)
		res, err := s.s.CallTool(t.Context(), &mcp.CallToolParams{Name: tool.Name, Arguments: a})
		// A missing scope is answered by HTTP (403 with a challenge, so that the client can ask for it).
		if err != nil && strings.Contains(err.Error(), "Forbidden") {
			return out{code: "insufficient_scope"}
		}
		if err != nil {
			t.Fatalf("%s %v: %v", tool.Name, a, err)
		}
		var o out
		if len(res.Content) > 0 {
			if tc, ok := res.Content[0].(*mcp.TextContent); ok {
				o.text = tc.Text
			}
		}
		structured, _ := json.Marshal(res.StructuredContent)
		o.Data = structured
		if res.IsError {
			o.code, _, _ = strings.Cut(o.text, ":")
		}
		// This fixture stands in for, or does not mount, the handlers behind these three.
		if o.code == "internal_error" && !slices.Contains([]string{"get_account_status", "get_media", "list_social_accounts"}, tool.Name) {
			t.Errorf("%s: internal error for %v", tool.Name, a)
		}
		return o
	}
	readOnly := func(tool *mcp.Tool) bool { return tool.Annotations != nil && tool.Annotations.ReadOnlyHint }
	// Everything that is data, without the logs of the refusals themselves.
	state := func() string {
		var s string
		if err := f.env.Pool.QueryRow(t.Context(), `SELECT concat_ws(' ', (SELECT md5(string_agg(x::text, ',' ORDER BY x::text)) FROM posts x),
			(SELECT md5(string_agg(x::text, ',' ORDER BY x::text)) FROM post_targets x), (SELECT md5(string_agg(x::text, ',' ORDER BY x::text)) FROM campaigns x),
			(SELECT md5(string_agg(x::text, ',' ORDER BY x::text)) FROM automations x), (SELECT md5(string_agg(x::text, ',' ORDER BY x::text)) FROM articles x),
			(SELECT md5(string_agg(x::text, ',' ORDER BY x::text)) FROM queue_pauses x), (SELECT md5(string_agg(x::text, ',' ORDER BY x::text)) FROM approval_requests x))`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	before := state()

	// Without social:read nothing can be read (a token may still hold only the scope of a change).
	noRead, _ := f.token(slices.DeleteFunc(slices.Clone(allScopes), func(s string) bool { return s == "social:read" }), nil)
	for _, tool := range listed.Tools {
		if !readOnly(tool) {
			continue
		}
		a := maps.Clone(ids)
		a["workspace_id"] = uuid.NewString() // nothing happens even if it got through
		if o := call(f.connect(noRead, "2025-06-18"), tool, a); o.code != "insufficient_scope" {
			t.Errorf("%s: without social:read: %q %s", tool.Name, o.code, o.text)
		}
	}
	// A tool that changes something needs more than reading.
	readToken, _ := f.token([]string{"social:read"}, nil)
	for _, tool := range listed.Tools {
		if readOnly(tool) {
			continue
		}
		if o := call(f.connect(readToken, "2025-06-18"), tool, ids); o.code != "insufficient_scope" {
			t.Errorf("%s: with social:read only: %q %s", tool.Name, o.code, o.text)
		}
	}

	// A token for brand B: nothing of brand A, neither read nor changed.
	brandB, _ := f.token(allScopes, []uuid.UUID{f.owner.BrandB})
	limited := f.connect(brandB, "2025-06-18")
	for _, tool := range listed.Tools {
		o := call(limited, tool, ids)
		if strings.Contains(o.text+string(o.Data), qaMarker) {
			t.Errorf("%s: shows brand A to a token of brand B: %s", tool.Name, o.text)
		}
		raw, _ := json.Marshal(args(tool, ids))
		namesA := strings.Contains(string(raw), f.owner.BrandA.String()) || strings.Contains(string(raw), postID) || strings.Contains(string(raw), f.account.String())
		if namesA && !readOnly(tool) && o.code == "" {
			t.Errorf("%s: a token of brand B changed something of brand A: %s", tool.Name, o.text)
		}
	}

	// Another workspace is not there.
	elsewhere := maps.Clone(ids)
	elsewhere["workspace_id"] = f.env.NewOwner("other@example.com", nil).WS.String()
	for _, tool := range listed.Tools {
		if _, ok := args(tool, elsewhere)["workspace_id"]; !ok {
			continue
		}
		if o := call(admin, tool, elsewhere); o.code != "not_found" {
			t.Errorf("%s: another workspace: %q %s", tool.Name, o.code, o.text)
		}
	}

	// The token never gives more than the person's role: as a viewer nothing can be changed.
	f.exec(`UPDATE workspace_members SET role_id = (SELECT id FROM roles WHERE workspace_id IS NULL AND key = $3) WHERE workspace_id = $1 AND user_id = $2`,
		f.owner.WS, f.owner.UserID, apitest.RoleViewer)
	viewer := f.connect(full, "2025-06-18")
	for _, tool := range listed.Tools {
		if readOnly(tool) {
			continue
		}
		if o := call(viewer, tool, ids); o.code != "forbidden" {
			t.Errorf("%s: as a viewer: %q %s", tool.Name, o.code, o.text)
		}
	}
	if state() != before {
		t.Error("a refused call changed data")
	}
}
