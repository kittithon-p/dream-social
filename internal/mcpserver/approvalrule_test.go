package mcpserver_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/oauthserver"
	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/store"
)

// The brand does not allow AI self-approval (default): an MCP client holding social:approve may decide on content only
// people touched, and never on content any AI client created, edited, submitted or passed on by duplication.
func TestAIApprovalRule(t *testing.T) {
	var ap *approval.Service
	var ps *posts.Service
	env := apitest.New(t, func(e *apitest.Env, m apitest.Mounts) {
		ap = approval.New(e.Pool, nil, nil)
		ps = posts.New(e.Pool, ap, nil, nil)
		ps.Routes(m.WS)
		ap.Routes(m.WS)
	})
	o := env.NewOwner("owner@example.com", nil)
	acct, err := env.Q().CreateSocialAccount(t.Context(), store.CreateSocialAccountParams{WorkspaceID: o.WS, BrandID: o.BrandA, Provider: "mock",
		ExternalAccountID: "1", DisplayName: "Mock", PublishMode: "validate_only", CapabilityFlags: []byte("{}")})
	if err != nil {
		t.Fatal(err)
	}

	// The same routes as called by an MCP client of the owner, whatever its client_id.
	mcp := func(method, path string, body any) apitest.Resp {
		t.Helper()
		a, err := oauthserver.LoadAccess(context.Background(), env.Q(), o.WS, o.UserID)
		if err != nil {
			t.Fatal(err)
		}
		r := chi.NewRouter()
		r.Route("/api/v1/workspaces/{workspaceID}", func(r chi.Router) {
			ps.Routes(r)
			ap.Routes(r)
		})
		ctx := identity.WithPrincipal(t.Context(), &identity.Principal{Kind: identity.KindMCP, UserID: o.UserID, MCPClientID: "dcr_" + uuid.NewString(), IsAIAgent: true})
		ctx = identity.WithAccess(ctx, oauthserver.RestrictScopes(a, []string{oauthserver.ScopeRead, oauthserver.ScopeDraft, oauthserver.ScopeApprove}))
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequestWithContext(ctx, method, path, &buf)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return apitest.Resp{T: t, Status: rec.Code, Header: rec.Header(), Body: rec.Body.Bytes()}
	}

	content := func(title string) map[string]any {
		return map[string]any{"brand_id": o.BrandA, "title": title, "caption": title + " เปิดรับสมัครแล้ว",
			"targets": []map[string]any{{"social_account_id": acct.ID, "content_format": "feed"}}}
	}
	postID := func(r apitest.Resp) uuid.UUID {
		return apitest.Data[struct {
			Post posts.PostDTO `json:"post"`
		}](r).Post.ID
	}
	path := func(id uuid.UUID, action string) string { return apitest.WS(o.WS, "/posts/"+id.String()+action) }
	human := func(title string) uuid.UUID {
		return postID(o.C.Do(http.MethodPost, apitest.WS(o.WS, "/posts"), content(title)).Expect(http.StatusCreated))
	}
	submit := func(id uuid.UUID) { o.C.Do(http.MethodPost, path(id, "/submit"), nil).Expect(http.StatusOK) }
	refused := func(id uuid.UUID) {
		t.Helper()
		mcp(http.MethodPost, path(id, "/approve"), nil).ExpectErr(http.StatusForbidden, "ai_self_approval_forbidden")
		mcp(http.MethodPost, path(id, "/reject"), map[string]any{"comment": "no"}).ExpectErr(http.StatusForbidden, "ai_self_approval_forbidden")
		mcp(http.MethodPost, path(id, "/request-changes"), map[string]any{"comment": "no"}).ExpectErr(http.StatusForbidden, "ai_self_approval_forbidden")
	}

	t.Run("created by an AI client", func(t *testing.T) {
		id := postID(mcp(http.MethodPost, apitest.WS(o.WS, "/posts"), content("ai created")).Expect(http.StatusCreated))
		submit(id)
		refused(id)
	})
	t.Run("edited by an AI client, then by a person", func(t *testing.T) {
		id := human("ai edited")
		mcp(http.MethodPatch, path(id, ""), map[string]any{"caption": "AI wrote this"}).Expect(http.StatusOK)
		o.C.Do(http.MethodPatch, path(id, ""), map[string]any{"title": "touched up by a person"}).Expect(http.StatusOK)
		submit(id)
		refused(id)
	})
	aiSubmitted := human("ai submitted")
	t.Run("submitted by an AI client", func(t *testing.T) {
		mcp(http.MethodPost, path(aiSubmitted, "/submit"), nil).Expect(http.StatusOK)
		refused(aiSubmitted)
	})
	t.Run("person duplicates AI content", func(t *testing.T) {
		src := postID(mcp(http.MethodPost, apitest.WS(o.WS, "/posts"), content("ai source")).Expect(http.StatusCreated))
		id := postID(o.C.Do(http.MethodPost, path(src, "/duplicate"), map[string]any{}).Expect(http.StatusCreated))
		submit(id)
		refused(id)
	})
	t.Run("AI agent API key stays blocked", func(t *testing.T) {
		id := human("key")
		submit(id)
		env.AsKey(o.WS, o.UserID, []string{"posts.read", "posts.approve"}, true).Do(http.MethodPost, path(id, "/approve"), nil).
			ExpectErr(http.StatusForbidden, "ai_agent_cannot_approve")
	})
	t.Run("people only", func(t *testing.T) {
		id := human("people only")
		submit(id)
		mcp(http.MethodPost, path(id, "/approve"), nil).Expect(http.StatusOK)
		var actorType, via string
		if err := env.Pool.QueryRow(t.Context(), `SELECT h.actor_type, h.via FROM approval_history h JOIN approval_requests q ON q.id = h.approval_request_id
			WHERE q.post_id = $1 AND h.action = 'approved'`, id).Scan(&actorType, &via); err != nil || actorType != "mcp_oauth" || via != "mcp" {
			t.Fatalf("history = %q via %q, %v", actorType, via, err)
		}
		var audited string
		if err := env.Pool.QueryRow(t.Context(), "SELECT actor_type FROM audit_logs WHERE action = 'post.approval.approved' AND target_id = $1", id.String()).
			Scan(&audited); err != nil || audited != "mcp_oauth" {
			t.Fatalf("audit actor = %q, %v", audited, err)
		}
	})
	// A person can still approve what an AI submitted.
	o.C.Do(http.MethodPost, path(aiSubmitted, "/approve"), nil).Expect(http.StatusOK)

	// Where the brand waits for a person for what an ordinary API key sends, no MCP client and no AI agent approves what
	// such a key created, edited or submitted, or a copy of it, although a person wrote every word.
	t.Run("a person's text sent through a key to a brand that waits", func(t *testing.T) {
		scopes := []string{"posts.read", "posts.draft"}
		key := env.AsKey(o.WS, o.UserID, scopes, false)
		agent := env.AsKey(o.WS, o.UserID, []string{"posts.read", "posts.approve"}, true)
		policy := func(patch string) {
			t.Helper()
			if _, err := env.Pool.Exec(t.Context(), "UPDATE brands SET approval_policy = approval_policy || $2::jsonb WHERE id = $1", o.BrandA, patch); err != nil {
				t.Fatal(err)
			}
		}
		defer policy(`{"allow_ai_self_approval": false, "via_api_key": "approve"}`)
		ways := map[string]func() uuid.UUID{
			"created": func() uuid.UUID {
				id := postID(key.Do(http.MethodPost, apitest.WS(o.WS, "/posts"), content("key created")).Expect(http.StatusCreated))
				submit(id)
				return id
			},
			"edited": func() uuid.UUID {
				id := human("key edited")
				key.Do(http.MethodPatch, path(id, ""), map[string]any{"caption": "Typed in a program"}).Expect(http.StatusOK)
				submit(id)
				return id
			},
			"submitted": func() uuid.UUID {
				id := human("key submitted")
				key.Do(http.MethodPost, path(id, "/submit"), nil).Expect(http.StatusOK)
				return id
			},
			"duplicated": func() uuid.UUID {
				src := postID(key.Do(http.MethodPost, apitest.WS(o.WS, "/posts"), content("key source")).Expect(http.StatusCreated))
				id := postID(o.C.Do(http.MethodPost, path(src, "/duplicate"), map[string]any{}).Expect(http.StatusCreated))
				submit(id)
				return id
			},
		}
		status := func(id uuid.UUID) (s string) {
			t.Helper()
			if err := env.Pool.QueryRow(t.Context(), "SELECT status FROM posts WHERE id = $1", id).Scan(&s); err != nil {
				t.Fatal(err)
			}
			return s
		}
		for name, send := range ways {
			t.Run(name, func(t *testing.T) {
				policy(`{"allow_ai_self_approval": false, "via_api_key": "wait"}`)
				id := send()
				mcp(http.MethodPost, path(id, "/approve"), nil).ExpectErr(http.StatusForbidden, "person_approval_required")
				// Where AI may approve its own work, that is still not work of the AI.
				policy(`{"allow_ai_self_approval": true}`)
				again := send()
				mcp(http.MethodPost, path(again, "/approve"), nil).ExpectErr(http.StatusForbidden, "person_approval_required")
				agent.Do(http.MethodPost, path(again, "/approve"), nil).ExpectErr(http.StatusForbidden, "person_approval_required")
				// Nor does submitting it again let an AI release it where the brand approves by itself.
				policy(`{"mode": "automatic"}`)
				defer policy(`{"mode": "manual"}`)
				o.C.Do(http.MethodPost, path(again, "/reject"), map[string]any{"comment": "not yet"}).Expect(http.StatusOK)
				mcp(http.MethodPost, path(again, "/submit"), nil).Expect(http.StatusOK)
				if got := status(again); got != "PENDING_REVIEW" {
					t.Errorf("after an MCP client submitted it: %s", got)
				}
				// Once the brand approves at once, what was sent before is decided as before.
				policy(`{"via_api_key": "approve"}`)
				mcp(http.MethodPost, path(again, "/approve"), nil).Expect(http.StatusOK)
				policy(`{"via_api_key": "wait"}`)
				o.C.Do(http.MethodPost, path(id, "/approve"), nil).Expect(http.StatusOK)
			})
		}
	})

	// Where AI may approve its own work but the brand waits for a person for what is sent through an API key, an MCP client
	// decides on what MCP clients submitted, not on what a key sent.
	t.Run("sent through an API key to a brand that waits for a person", func(t *testing.T) {
		if _, err := env.Pool.Exec(t.Context(), `UPDATE brands SET approval_policy = approval_policy || '{"allow_ai_self_approval": true, "via_api_key": "wait"}' WHERE id = $1`, o.BrandA); err != nil {
			t.Fatal(err)
		}
		draft := []string{"posts.read", "posts.draft", "posts.schedule"}
		sent := postID(env.AsKey(o.WS, o.UserID, draft, true).Do(http.MethodPost, apitest.WS(o.WS, "/posts"), content("sent by a key")).Expect(http.StatusCreated))
		env.AsKey(o.WS, o.UserID, draft, false).Do(http.MethodPost, path(sent, "/submit"), nil).Expect(http.StatusOK)
		mcp(http.MethodPost, path(sent, "/approve"), nil).ExpectErr(http.StatusForbidden, "person_approval_required")
		o.C.Do(http.MethodPost, path(sent, "/approve"), nil).Expect(http.StatusOK)
		own := postID(mcp(http.MethodPost, apitest.WS(o.WS, "/posts"), content("written over MCP")).Expect(http.StatusCreated))
		mcp(http.MethodPost, path(own, "/submit"), nil).Expect(http.StatusOK)
		mcp(http.MethodPost, path(own, "/approve"), nil).Expect(http.StatusOK)
	})
}
