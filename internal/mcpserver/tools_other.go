package mcpserver

import (
	"context"
	"strings"

	"github.com/kittithon-p/dream-social/internal/oauthserver"
	"github.com/kittithon-p/dream-social/internal/rbac"
)

// --- media ---------------------------------------------------------------------------------------------------------

type (
	listMediaArgs struct {
		wsArgs
		BrandID  string `json:"brand_id,omitempty"`
		FolderID string `json:"folder_id,omitempty"`
		Kind     string `json:"kind,omitempty" jsonschema:"image, video or gif"`
		Tag      string `json:"tag,omitempty"`
		Query    string `json:"q,omitempty"`
		Cursor   string `json:"cursor,omitempty"`
		Limit    int    `json:"limit,omitempty"`
	}
	mediaIDArgs struct {
		wsArgs
		MediaID string `json:"media_id"`
	}
	uploadArgs struct {
		wsArgs
		idemArgs
		CompleteMediaID string   `json:"complete_media_id,omitempty" jsonschema:"after the PUT succeeded: the asset to verify and process; omit the other fields"`
		BrandID         string   `json:"brand_id,omitempty"`
		Filename        string   `json:"filename,omitempty"`
		ContentType     string   `json:"content_type,omitempty"`
		SizeBytes       int64    `json:"size_bytes,omitempty"`
		Purpose         string   `json:"purpose,omitempty"`
		AltText         string   `json:"alt_text,omitempty"`
		Tags            []string `json:"tags,omitempty"`
	}
)

func (s *Server) registerMediaTools() {
	read := func(name, title, desc string) spec {
		return spec{name: name, title: title, desc: desc, scope: oauthserver.ScopeRead, perm: rbac.PermMediaRead, readOnly: true}
	}
	register(s, tool[listMediaArgs]{spec: read("list_media", "List media", "Search the media library."),
		run: func(ctx context.Context, g *grant, in listMediaArgs) (Result, error) {
			return s.get(ctx, g, "/media", query("brand_id", in.BrandID, "folder_id", in.FolderID, "kind", in.Kind, "tag", in.Tag, "q", in.Query,
				"cursor", in.Cursor, "limit", limit(in.Limit)))
		}})
	register(s, tool[mediaIDArgs]{spec: read("get_media", "Get media", "One media asset with dimensions, variants and a short-lived preview URL."),
		run: func(ctx context.Context, g *grant, in mediaIDArgs) (Result, error) {
			id, err := parseID("media_id", in.MediaID)
			if err != nil {
				return Result{}, err
			}
			return s.get(ctx, g, "/media/"+id.String(), nil)
		}})
	register(s, tool[uploadArgs]{spec: spec{name: "upload_media", title: "Upload media", scope: oauthserver.ScopeDraft, perm: rbac.PermMediaManage, idempotent: true,
		desc: "Get a one-time upload URL for a file you have (PUT the bytes, then call again with complete_media_id). Importing from a URL is not available yet."},
		run: func(ctx context.Context, g *grant, in uploadArgs) (Result, error) {
			if in.CompleteMediaID != "" {
				id, err := parseID("complete_media_id", in.CompleteMediaID)
				if err != nil {
					return Result{}, err
				}
				return s.post(ctx, g, "/media/"+id.String()+"/complete", nil)
			}
			brand, err := parseID("brand_id", in.BrandID)
			if err != nil {
				return Result{}, err
			}
			body := map[string]any{"brand_id": brand, "filename": in.Filename, "content_type": in.ContentType, "size_bytes": in.SizeBytes,
				"purpose": in.Purpose, "alt_text": in.AltText}
			if in.Tags != nil {
				body["tags"] = in.Tags
			}
			res, err := s.post(ctx, g, "/media/uploads", body)
			if err != nil {
				return res, err
			}
			// The signed URL is a credential: it must not be kept in the idempotency table.
			if raw, ok := rawData(res.Data); ok {
				res.Data = secret{raw}
			}
			return res, nil
		}})
}

// --- approval ------------------------------------------------------------------------------------------------------

type (
	approveArgs struct {
		wsArgs
		idemArgs
		confirmArgs
		PostID      string `json:"post_id"`
		Comment     string `json:"comment,omitempty"`
		ContentHash string `json:"content_hash,omitempty" jsonschema:"content_hash of the version you reviewed"`
	}
	commentArgs struct {
		wsArgs
		idemArgs
		PostID  string `json:"post_id"`
		Comment string `json:"comment" jsonschema:"tell the author why"`
	}
	rejectArgs struct {
		wsArgs
		idemArgs
		confirmArgs
		PostID  string `json:"post_id"`
		Comment string `json:"comment" jsonschema:"tell the author why"`
	}
	submitArgs struct {
		wsArgs
		idemArgs
		PostID  string `json:"post_id"`
		Comment string `json:"comment,omitempty"`
	}
)

func (s *Server) decide(ctx context.Context, g *grant, postID, action string, body map[string]string) (Result, error) {
	path, err := postPath(postID, action)
	if err != nil {
		return Result{}, err
	}
	return s.post(ctx, g, path, body)
}

func (s *Server) registerApprovalTools() {
	approve := func(name, title, desc string) spec {
		return spec{name: name, title: title, desc: desc, scope: oauthserver.ScopeApprove, also: []string{oauthserver.ScopeRead},
			perm: rbac.PermPostsApprove, idempotent: true, destructive: name == "approve_post"}
	}
	register(s, tool[workspaceOnly]{spec: spec{name: "list_pending_approvals", title: "List pending approvals", desc: "Posts waiting for approval.",
		scope: oauthserver.ScopeRead, perm: rbac.PermPostsRead, readOnly: true},
		run: func(ctx context.Context, g *grant, _ workspaceOnly) (Result, error) {
			return s.get(ctx, g, "/approvals", nil)
		}})
	register(s, tool[submitArgs]{spec: spec{name: "submit_for_approval", title: "Submit for approval", desc: "Send the current version of a post for approval.",
		scope: oauthserver.ScopeDraft, perm: rbac.PermPostsDraft, idempotent: true},
		run: func(ctx context.Context, g *grant, in submitArgs) (Result, error) {
			return s.decide(ctx, g, in.PostID, "/submit", map[string]string{"comment": in.Comment})
		}})
	register(s, tool[approveArgs]{spec: approve("approve_post", "Approve post", "Approve the pending version. Refused for content an AI created, edited or submitted unless the brand allows it."+noHuman),
		needsToken: always[approveArgs],
		preview: func(ctx context.Context, g *grant, in approveArgs) (previewed, error) {
			return s.previewPost(ctx, g, in.PostID, "approve_post")
		},
		run: func(ctx context.Context, g *grant, in approveArgs) (Result, error) {
			// Approve exactly what was previewed: the handler refuses if the pending version has another hash.
			hash := verifiedHash(ctx)
			if hash == "" || (in.ContentHash != "" && !strings.EqualFold(in.ContentHash, hash)) {
				return Result{}, errMismatch
			}
			return s.decide(ctx, g, in.PostID, "/approve", map[string]string{"comment": in.Comment, "content_hash": hash})
		}})
	register(s, tool[rejectArgs]{spec: approve("reject_post", "Reject post", "Reject the pending version with a reason."),
		preview: func(ctx context.Context, g *grant, in rejectArgs) (previewed, error) {
			return s.previewPost(ctx, g, in.PostID, "reject_post")
		},
		run: func(ctx context.Context, g *grant, in rejectArgs) (Result, error) {
			return s.decide(ctx, g, in.PostID, "/reject", map[string]string{"comment": in.Comment})
		}})
	register(s, tool[commentArgs]{spec: approve("request_changes", "Request changes", "Send a post back to draft with a comment."),
		run: func(ctx context.Context, g *grant, in commentArgs) (Result, error) {
			return s.decide(ctx, g, in.PostID, "/request-changes", map[string]string{"comment": in.Comment})
		}})
}

// --- not available yet ---------------------------------------------------------------------------------------------

// These tools are in the specification but have no backend. They say so instead of returning made-up data.
func (s *Server) registerUnavailableTools() {
	add := func(scope, perm, name, title, what string) {
		register(s, tool[map[string]any]{spec: spec{name: name, title: title, desc: what + " Not available yet: always returns an error.",
			scope: scope, perm: perm, readOnly: true},
			run: func(context.Context, *grant, map[string]any) (Result, error) {
				return Result{}, errTool("not_available", name+" is not available yet in Dream Social; no data was produced")
			}})
	}
	read, draft, schedule := oauthserver.ScopeRead, oauthserver.ScopeDraft, oauthserver.ScopeSchedule
	add(read, rbac.PermAnalyticsRead, "get_post_analytics", "Get post analytics", "Post metrics.")
	add(read, rbac.PermAnalyticsRead, "get_account_analytics", "Get account analytics", "Account metrics.")
	add(read, rbac.PermAnalyticsRead, "get_brand_analytics", "Get brand analytics", "Brand metrics.")
	add(read, rbac.PermAnalyticsRead, "get_top_posts", "Get top posts", "Best performing posts.")
	add(read, rbac.PermAnalyticsRead, "get_best_posting_times", "Get best posting times", "Best times to post.")
	add(read, rbac.PermAnalyticsRead, "get_performance_report", "Get performance report", "Performance report.")
	add(read, rbac.PermAnalyticsRead, "get_api_costs", "Get API and AI costs", "API and AI costs.")
	add(read, rbac.PermAutomationRead, "list_automations", "List automations", "Automations.")
	add(draft, rbac.PermAutomationManage, "create_automation", "Create automation", "Create an automation.")
	add(draft, rbac.PermAutomationManage, "update_automation", "Update automation", "Change an automation.")
	add(schedule, rbac.PermAutomationManage, "pause_automation", "Pause automation", "Pause an automation.")
	add(draft, rbac.PermPostsDraft, "import_article", "Import article", "Import an article.")
	add(draft, rbac.PermAiUse, "generate_social_posts", "Generate social posts", "AI generated captions.")
}
