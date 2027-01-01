-- MCP server (internal/mcpserver) and the AI approval rule (internal/approval).

-- name: PostTouchedByAI :one
-- True when an AI client or an automation created, edited or submitted this post, or a post whose content it was duplicated from.
WITH RECURSIVE chain AS (
  SELECT p.id, p.duplicated_from FROM posts p WHERE p.workspace_id = @workspace_id AND p.id = @post_id
  UNION
  SELECT p.id, p.duplicated_from FROM posts p JOIN chain c ON p.id = c.duplicated_from WHERE p.workspace_id = @workspace_id
)
SELECT (
  EXISTS (SELECT 1 FROM posts p JOIN chain c ON c.id = p.id LEFT JOIN api_keys k ON k.id = p.created_by_api_key_id
          WHERE p.created_by_type IN ('mcp_oauth', 'automation') OR k.is_ai_agent)
  OR EXISTS (SELECT 1 FROM post_versions v JOIN chain c ON c.id = v.post_id LEFT JOIN api_keys k ON k.id = v.created_by_api_key_id
          WHERE v.created_by_type IN ('mcp_oauth', 'automation') OR k.is_ai_agent)
  OR EXISTS (SELECT 1 FROM approval_requests r JOIN chain c ON c.id = r.post_id LEFT JOIN api_keys k ON k.id = r.submitted_by_api_key_id
          WHERE r.submitted_by_type IN ('mcp_oauth', 'automation') OR k.is_ai_agent)
)::boolean AS touched;

-- name: PostSentByOrdinaryKey :one
-- True when an API key that is not an AI agent created, edited or submitted this post or a post it was duplicated from, or
-- set up or last changed the series or rule that made one of them. A deleted key leaves no id and counts as ordinary.
WITH RECURSIVE chain AS (
  SELECT p.id, p.duplicated_from FROM posts p WHERE p.workspace_id = @workspace_id AND p.id = @post_id
  UNION
  SELECT p.id, p.duplicated_from FROM posts p JOIN chain c ON p.id = c.duplicated_from WHERE p.workspace_id = @workspace_id
)
SELECT (
  EXISTS (SELECT 1 FROM posts p JOIN chain c ON c.id = p.id LEFT JOIN api_keys k ON k.id = p.created_by_api_key_id
          WHERE (p.created_by_type = 'api_key' OR p.created_by_api_key_id IS NOT NULL) AND k.is_ai_agent IS NOT TRUE)
  OR EXISTS (SELECT 1 FROM post_versions v JOIN chain c ON c.id = v.post_id LEFT JOIN api_keys k ON k.id = v.created_by_api_key_id
          WHERE (v.created_by_type = 'api_key' OR v.created_by_api_key_id IS NOT NULL) AND k.is_ai_agent IS NOT TRUE)
  OR EXISTS (SELECT 1 FROM approval_requests r JOIN chain c ON c.id = r.post_id LEFT JOIN api_keys k ON k.id = r.submitted_by_api_key_id
          WHERE (r.submitted_by_type = 'api_key' OR r.submitted_by_api_key_id IS NOT NULL) AND k.is_ai_agent IS NOT TRUE)
  OR EXISTS (SELECT 1 FROM post_occurrences o JOIN chain c ON c.id = o.post_id JOIN post_series s ON s.id = o.series_id
          WHERE s.by_api_key)
  OR EXISTS (SELECT 1 FROM posts p JOIN chain c ON c.id = p.id WHERE p.by_key_rule)
)::boolean AS sent;
