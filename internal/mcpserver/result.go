package mcpserver

import (
	"context"
	"errors"
	"log/slog"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kittithon-p/dream-social/internal/platform/httpx"
)

// Result is the structured output of every tool.
type Result struct {
	Data any  `json:"data" jsonschema:"the tool's result"`
	Meta Meta `json:"meta"`
}

// Meta carries paging, preview and replay information.
type Meta struct {
	NextCursor            string `json:"next_cursor,omitempty"`
	DryRun                bool   `json:"dry_run,omitempty"`
	IdempotentReplay      bool   `json:"idempotent_replay,omitempty"`
	ConfirmationToken     string `json:"confirmation_token,omitempty"`
	ConfirmationExpiresAt string `json:"confirmation_expires_at,omitempty"`
}

// toolError is a business error the model can act on. Codes match the REST API's.
type toolError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

func (e *toolError) Error() string { return e.Code + ": " + e.Message }

// serverError is a 5xx from a handler: reported with its code, and the idempotency key is released.
type serverError struct{ toolError }

func errTool(code, message string) error { return &toolError{Code: code, Message: message} }

var errNotFound = errTool("not_found", "not found")

// mapError turns an API error from a service called directly into a tool error.
func mapError(err error) error {
	var he *httpx.Error
	if errors.As(err, &he) && he.Status < 500 {
		return &toolError{Code: he.Code, Message: he.Message}
	}
	return err
}

// errorResult turns an error into an MCP tool execution error. Unexpected errors are logged and not disclosed.
func errorResult(ctx context.Context, tool string, err error) *mcp.CallToolResult {
	var (
		te *toolError
		se *serverError
	)
	switch {
	case errors.As(err, &se):
		slog.ErrorContext(ctx, "mcp tool failed", "tool", tool, "code", se.Code)
		te = &se.toolError
	case errors.As(err, &te):
	default:
		slog.ErrorContext(ctx, "mcp tool failed", "tool", tool, "error", err)
		te = &toolError{Code: "internal_error", Message: "the request could not be completed"}
	}
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: te.Error() + detailText(te.Details)}},
		Meta: mcp.Meta{"dreamsocial/error": te}}
}
