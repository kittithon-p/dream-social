package ai

// Provider adapters. The request and response shapes follow the official API references listed in README.md.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
)

// Provider types (ai_providers.provider).
const (
	ProviderOpenAI     = "openai"
	ProviderAnthropic  = "anthropic"
	ProviderGemini     = "gemini"
	ProviderCompatible = "openai_compatible"
	ProviderLocal      = "local"
)

var officialBaseURL = map[string]string{
	ProviderOpenAI:    "https://api.openai.com/v1",
	ProviderAnthropic: "https://api.anthropic.com/v1",
	ProviderGemini:    "https://generativelanguage.googleapis.com/v1beta",
}

// Prompt is one text generation request.
type Prompt struct {
	Model           string
	System          string
	User            string
	MaxOutputTokens int
}

// Completion is the answer. Token counts are -1 when the provider does not report them.
type Completion struct {
	Text         string
	InputTokens  int
	OutputTokens int
	Truncated    bool
}

// Provider generates text.
type Provider interface {
	Generate(ctx context.Context, p Prompt) (Completion, error)
}

// ErrProvider is a failed provider call. Its message never contains the request or the API key.
var ErrProvider = errors.New("ai: provider call failed")

// errNotBilled marks failures where the provider certainly did no billable work: no connection was made or it answered
// with an error status. Every other failure may have been billed and keeps counting against the budget.
var errNotBilled = fmt.Errorf("%w (not billed)", ErrProvider)

type httpProvider struct {
	kind   string
	base   string
	key    string
	client *http.Client
}

const maxResponse = 2 << 20

func (h httpProvider) post(ctx context.Context, path string, header map[string]string, body, out any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(h.base, "/")+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := h.client.Do(req)
	if err != nil {
		var op *net.OpError
		if errors.Is(err, safehttp.ErrBlocked) || (errors.As(err, &op) && op.Op == "dial") {
			return fmt.Errorf("%w: cannot reach the server", errNotBilled)
		}
		return fmt.Errorf("%w: no answer from the server", ErrProvider)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return fmt.Errorf("%w: reading the answer", ErrProvider)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: HTTP %d", errNotBilled, resp.StatusCode)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%w: unreadable answer", ErrProvider)
	}
	return nil
}

func count(p *int) int {
	if p == nil {
		return -1
	}
	return *p
}

func (h httpProvider) Generate(ctx context.Context, p Prompt) (Completion, error) {
	var c Completion
	var err error
	switch h.kind {
	case ProviderOpenAI:
		c, err = h.responses(ctx, p)
	case ProviderAnthropic:
		c, err = h.messages(ctx, p)
	case ProviderGemini:
		c, err = h.generateContent(ctx, p)
	default:
		c, err = h.chatCompletions(ctx, p)
	}
	if err == nil && strings.TrimSpace(c.Text) == "" {
		return c, fmt.Errorf("%w: the answer has no text", ErrProvider)
	}
	return c, err
}

func (h httpProvider) bearer() map[string]string {
	if h.key == "" {
		return nil
	}
	return map[string]string{"Authorization": "Bearer " + h.key}
}

// responses calls the OpenAI Responses API.
func (h httpProvider) responses(ctx context.Context, p Prompt) (Completion, error) {
	var res struct {
		Status string `json:"status"`
		Output []struct {
			Type    string `json:"type"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
		Usage struct {
			Input  *int `json:"input_tokens"`
			Output *int `json:"output_tokens"`
		} `json:"usage"`
	}
	err := h.post(ctx, "/responses", h.bearer(), map[string]any{"model": p.Model, "instructions": p.System, "input": p.User,
		"max_output_tokens": p.MaxOutputTokens, "store": false}, &res)
	c := Completion{InputTokens: count(res.Usage.Input), OutputTokens: count(res.Usage.Output), Truncated: res.Status == "incomplete"}
	for _, o := range res.Output {
		for _, part := range o.Content {
			if part.Type == "output_text" {
				c.Text += part.Text
			}
		}
	}
	return c, err
}

// chatCompletions calls an OpenAI-compatible server (including local ones).
func (h httpProvider) chatCompletions(ctx context.Context, p Prompt) (Completion, error) {
	var res struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			Input  *int `json:"prompt_tokens"`
			Output *int `json:"completion_tokens"`
		} `json:"usage"`
	}
	err := h.post(ctx, "/chat/completions", h.bearer(), map[string]any{"model": p.Model, "max_tokens": p.MaxOutputTokens,
		"messages": []map[string]string{{"role": "system", "content": p.System}, {"role": "user", "content": p.User}}}, &res)
	c := Completion{InputTokens: count(res.Usage.Input), OutputTokens: count(res.Usage.Output)}
	if len(res.Choices) > 0 {
		c.Text, c.Truncated = res.Choices[0].Message.Content, res.Choices[0].FinishReason == "length"
	}
	return c, err
}

// messages calls the Anthropic Messages API.
func (h httpProvider) messages(ctx context.Context, p Prompt) (Completion, error) {
	var res struct {
		StopReason string `json:"stop_reason"`
		Content    []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Usage struct {
			Input      *int `json:"input_tokens"`
			Output     *int `json:"output_tokens"`
			CacheWrite int  `json:"cache_creation_input_tokens"`
			CacheRead  int  `json:"cache_read_input_tokens"`
		} `json:"usage"`
	}
	err := h.post(ctx, "/messages", map[string]string{"x-api-key": h.key, "anthropic-version": "2023-06-01"},
		map[string]any{"model": p.Model, "max_tokens": p.MaxOutputTokens, "system": p.System,
			"messages": []map[string]string{{"role": "user", "content": p.User}}}, &res)
	c := Completion{InputTokens: count(res.Usage.Input), OutputTokens: count(res.Usage.Output), Truncated: res.StopReason == "max_tokens"}
	if c.InputTokens >= 0 {
		c.InputTokens += res.Usage.CacheWrite + res.Usage.CacheRead
	}
	for _, part := range res.Content {
		if part.Type == "text" {
			c.Text += part.Text
		}
	}
	return c, err
}

// generateContent calls the Gemini API.
func (h httpProvider) generateContent(ctx context.Context, p Prompt) (Completion, error) {
	type parts struct {
		Parts []map[string]string `json:"parts"`
	}
	var res struct {
		Candidates []struct {
			FinishReason string `json:"finishReason"`
			Content      struct {
				Parts []struct {
					Text    string `json:"text"`
					Thought bool   `json:"thought"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		Usage struct {
			Input    *int `json:"promptTokenCount"`
			Output   *int `json:"candidatesTokenCount"`
			Thoughts int  `json:"thoughtsTokenCount"`
		} `json:"usageMetadata"`
	}
	model := strings.TrimPrefix(p.Model, "models/")
	err := h.post(ctx, "/models/"+url.PathEscape(model)+":generateContent", map[string]string{"x-goog-api-key": h.key}, map[string]any{
		"systemInstruction": parts{Parts: []map[string]string{{"text": p.System}}},
		"contents":          []any{map[string]any{"role": "user", "parts": []map[string]string{{"text": p.User}}}},
		"generationConfig":  map[string]any{"maxOutputTokens": p.MaxOutputTokens},
	}, &res)
	c := Completion{InputTokens: count(res.Usage.Input), OutputTokens: count(res.Usage.Output)}
	if c.OutputTokens >= 0 {
		c.OutputTokens += res.Usage.Thoughts // thinking is billed as output
	}
	if len(res.Candidates) > 0 {
		c.Truncated = res.Candidates[0].FinishReason == "MAX_TOKENS"
		for _, part := range res.Candidates[0].Content.Parts {
			if !part.Thought {
				c.Text += part.Text
			}
		}
	}
	return c, err
}
