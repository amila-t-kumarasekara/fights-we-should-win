package agent

import (
	"context"
	"encoding/json"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// anthropicProvider talks to the Claude API with the official Go SDK.
// Credentials come from ANTHROPIC_API_KEY / ANTHROPIC_AUTH_TOKEN.
type anthropicProvider struct {
	client anthropic.Client
	model  string
}

func newAnthropic(model string) *anthropicProvider {
	return &anthropicProvider{client: anthropic.NewClient(), model: model}
}

func (p *anthropicProvider) Name() string  { return "anthropic" }
func (p *anthropicProvider) Model() string { return p.model }

func (p *anthropicProvider) Start(system string, tools []ToolDef, history []Turn, question string) Session {
	s := &anthropicSession{p: p, system: system}
	for _, t := range tools {
		props, _ := t.Schema["properties"].(map[string]any)
		var req []string
		if keys, ok := t.Schema["required"].([]any); ok {
			for _, key := range keys {
				if name, ok := key.(string); ok {
					req = append(req, name)
				}
			}
		}
		tp := anthropic.BetaToolParam{
			Name:        t.Name,
			Description: anthropic.String(t.Description),
			InputSchema: anthropic.BetaToolInputSchemaParam{Properties: props, Required: req},
		}
		s.tools = append(s.tools, anthropic.BetaToolUnionParam{OfTool: &tp})
	}
	for _, h := range history {
		if h.Role == "assistant" {
			s.msgs = append(s.msgs, anthropic.BetaMessageParam{OfAssistant: &anthropic.BetaAssistantMessageParam{
				Content: []anthropic.BetaContentBlockParamUnion{anthropic.NewBetaTextBlock(h.Text)},
			}})
		} else {
			s.msgs = append(s.msgs, anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(h.Text)))
		}
	}
	s.msgs = append(s.msgs, anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(question)))
	return s
}

type anthropicSession struct {
	p      *anthropicProvider
	system string
	tools  []anthropic.BetaToolUnionParam
	msgs   []anthropic.BetaMessageParam
}

func (s *anthropicSession) Next(ctx context.Context) (*Step, error) {
	resp, err := s.p.client.Beta.Messages.New(ctx, anthropic.BetaMessageNewParams{
		Model:        s.p.model,
		MaxTokens:    16000,
		System:       []anthropic.BetaTextBlockParam{{Text: s.system, CacheControl: anthropic.NewBetaCacheControlEphemeralParam()}},
		Messages:     s.msgs,
		Tools:        s.tools,
		OutputConfig: anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffortMedium},
		// Server-side refusal fallback: a declined request is re-served by a fallback model in the same call.
		Betas:     []anthropic.AnthropicBeta{"server-side-fallback-2026-07-01"},
		Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
	})
	if err != nil {
		return nil, err
	}
	if resp.StopReason == anthropic.BetaStopReasonRefusal {
		return &Step{Refused: true}, nil
	}
	// Keep the full assistant turn (thinking blocks included) in the transcript.
	s.msgs = append(s.msgs, resp.ToParam())
	st := &Step{}
	for _, block := range resp.Content {
		switch b := block.AsAny().(type) {
		case anthropic.BetaTextBlock:
			st.Text += b.Text
		case anthropic.BetaToolUseBlock:
			st.Calls = append(st.Calls, Call{ID: b.ID, Name: b.Name, Input: json.RawMessage(b.JSON.Input.Raw())})
		}
	}
	if resp.StopReason != anthropic.BetaStopReasonToolUse {
		st.Calls = nil
	}
	return st, nil
}

func (s *anthropicSession) AddResults(results []ToolResult) {
	blocks := make([]anthropic.BetaContentBlockParamUnion, 0, len(results))
	for _, r := range results {
		blocks = append(blocks, anthropic.NewBetaToolResultBlock(r.CallID, r.Content, r.IsError))
	}
	s.msgs = append(s.msgs, anthropic.NewBetaUserMessage(blocks...))
}
