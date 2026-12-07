package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// openaiProvider talks to any OpenAI-compatible Chat Completions endpoint
// (POST {base}/chat/completions with function tools): OpenAI, Azure/OpenRouter-style
// gateways, vLLM, Ollama, LM Studio, llama.cpp server, etc.
type openaiProvider struct {
	baseURL string
	apiKey  string
	model   string
	http    *http.Client
}

func newOpenAI(baseURL, apiKey, model string) *openaiProvider {
	return &openaiProvider{baseURL: baseURL, apiKey: apiKey, model: model, http: &http.Client{Timeout: 3 * time.Minute}}
}

func (p *openaiProvider) Name() string  { return "openai" }
func (p *openaiProvider) Model() string { return p.model }

// Wire types for the Chat Completions API.
type oaMessage struct {
	Role       string       `json:"role"`
	Content    *string      `json:"content"`
	ToolCalls  []oaToolCall `json:"tool_calls,omitempty"`
	ToolCallID string       `json:"tool_call_id,omitempty"`
}

type oaToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type oaTool struct {
	Type     string `json:"type"`
	Function struct {
		Name        string         `json:"name"`
		Description string         `json:"description"`
		Parameters  map[string]any `json:"parameters"`
	} `json:"function"`
}

type oaRequest struct {
	Model      string      `json:"model"`
	Messages   []oaMessage `json:"messages"`
	Tools      []oaTool    `json:"tools,omitempty"`
	ToolChoice string      `json:"tool_choice,omitempty"`
}

type oaResponse struct {
	Choices []struct {
		Message      oaMessage `json:"message"`
		FinishReason string    `json:"finish_reason"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func strPtr(s string) *string { return &s }

func (p *openaiProvider) Start(system string, tools []ToolDef, history []Turn, question string) Session {
	s := &openaiSession{p: p}
	for _, t := range tools {
		var ot oaTool
		ot.Type = "function"
		ot.Function.Name, ot.Function.Description, ot.Function.Parameters = t.Name, t.Description, t.Schema
		s.tools = append(s.tools, ot)
	}
	s.msgs = append(s.msgs, oaMessage{Role: "system", Content: strPtr(system)})
	for _, h := range history {
		role := "user"
		if h.Role == "assistant" {
			role = "assistant"
		}
		s.msgs = append(s.msgs, oaMessage{Role: role, Content: strPtr(h.Text)})
	}
	s.msgs = append(s.msgs, oaMessage{Role: "user", Content: strPtr(question)})
	return s
}

type openaiSession struct {
	p     *openaiProvider
	tools []oaTool
	msgs  []oaMessage
}

func (s *openaiSession) Next(ctx context.Context) (*Step, error) {
	body, err := json.Marshal(oaRequest{Model: s.p.model, Messages: s.msgs, Tools: s.tools, ToolChoice: "auto"})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.p.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if s.p.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+s.p.apiKey)
	}
	resp, err := s.p.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("openai-compatible endpoint: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	var out oaResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("openai-compatible endpoint returned %s: %.300s", resp.Status, raw)
	}
	if resp.StatusCode >= 300 || out.Error != nil {
		msg := resp.Status
		if out.Error != nil {
			msg = out.Error.Message
		}
		return nil, fmt.Errorf("openai-compatible endpoint: %s", msg)
	}
	if len(out.Choices) == 0 {
		return nil, fmt.Errorf("openai-compatible endpoint returned no choices")
	}
	m := out.Choices[0].Message
	m.Role = "assistant"
	st := &Step{Refused: out.Choices[0].FinishReason == "content_filter"}
	if m.Content != nil {
		st.Text = *m.Content
	}
	for i := range m.ToolCalls {
		tc := &m.ToolCalls[i]
		if tc.ID == "" { // some local servers omit ids
			tc.ID = fmt.Sprintf("call_%d_%d", len(s.msgs), i)
		}
		if tc.Type == "" {
			tc.Type = "function"
		}
		args := strings.TrimSpace(tc.Function.Arguments)
		if args == "" {
			args = "{}"
		}
		st.Calls = append(st.Calls, Call{ID: tc.ID, Name: tc.Function.Name, Input: json.RawMessage(args)})
	}
	s.msgs = append(s.msgs, m)
	return st, nil
}

func (s *openaiSession) AddResults(results []ToolResult) {
	for _, r := range results {
		content := r.Content
		if r.IsError {
			content = "ERROR: " + content
		}
		s.msgs = append(s.msgs, oaMessage{Role: "tool", ToolCallID: r.CallID, Content: strPtr(content)})
	}
}
