package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Provider is an LLM backend adapter. The agent loop in agent.go is
// provider-neutral; each adapter keeps its own native transcript so
// provider-specific content (e.g. Claude thinking blocks) round-trips intact.
type Provider interface {
	Name() string  // "anthropic" or "openai"
	Model() string // model id sent to the API
	// Start opens a conversation with the system prompt, tools, prior chat
	// turns and the new user question.
	Start(system string, tools []ToolDef, history []Turn, question string) Session
}

// Session is one in-flight agent conversation.
type Session interface {
	// Next asks the model for its next turn.
	Next(ctx context.Context) (*Step, error)
	// AddResults returns tool results for the calls in the last Step.
	AddResults(results []ToolResult)
}

// ToolDef is a provider-neutral tool definition (JSON Schema input).
type ToolDef struct {
	Name        string
	Description string
	Schema      map[string]any
}

// Call is a tool call requested by the model.
type Call struct {
	ID    string
	Name  string
	Input json.RawMessage
}

// ToolResult answers one Call.
type ToolResult struct {
	CallID  string
	Content string
	IsError bool
}

// Step is one model turn.
type Step struct {
	Text    string
	Calls   []Call
	Refused bool // the provider declined to answer
}

// Config selects and configures a provider. See ConfigFromEnv.
type Config struct {
	Provider string // anthropic | openai
	Model    string
	BaseURL  string // openai: e.g. https://api.openai.com/v1, http://localhost:11434/v1
	APIKey   string
}

// ConfigFromEnv reads the coach configuration:
//
//	FWS_LLM_PROVIDER  anthropic | openai   (default: anthropic if ANTHROPIC_API_KEY/ANTHROPIC_AUTH_TOKEN is set,
//	                                         otherwise openai if FWS_LLM_BASE_URL or OPENAI_API_KEY is set)
//	FWS_LLM_MODEL     model id             (anthropic default claude-opus-5-5; required for openai)
//	FWS_LLM_BASE_URL  OpenAI-compatible base URL (default https://api.openai.com/v1)
//	FWS_LLM_API_KEY   API key for the OpenAI-compatible endpoint (falls back to OPENAI_API_KEY;
//	                  may be empty for local servers such as Ollama)
//
// FWS_AGENT_MODEL is accepted as an alias. FWS_MODEL names the fight model file. The Anthropic
// adapter reads its key from ANTHROPIC_API_KEY / ANTHROPIC_AUTH_TOKEN.
// It returns ok=false when no provider is configured.
func ConfigFromEnv() (Config, bool, error) {
	c := Config{
		Provider: strings.ToLower(strings.TrimSpace(os.Getenv("FWS_LLM_PROVIDER"))),
		Model:    firstEnv("FWS_LLM_MODEL", "FWS_AGENT_MODEL"),
		BaseURL:  os.Getenv("FWS_LLM_BASE_URL"),
		APIKey:   firstEnv("FWS_LLM_API_KEY", "OPENAI_API_KEY"),
	}
	if os.Getenv("FWS_AGENT") == "off" {
		return Config{}, false, nil
	}
	hasAnthropic := os.Getenv("ANTHROPIC_API_KEY") != "" || os.Getenv("ANTHROPIC_AUTH_TOKEN") != ""
	if c.Provider == "" {
		switch {
		case hasAnthropic:
			c.Provider = "anthropic"
		case c.BaseURL != "" || c.APIKey != "":
			c.Provider = "openai"
		default:
			return c, false, nil
		}
	}
	switch c.Provider {
	case "anthropic", "claude":
		c.Provider = "anthropic"
		if !hasAnthropic {
			return c, false, fmt.Errorf("FWS_LLM_PROVIDER=anthropic but ANTHROPIC_API_KEY is not set")
		}
		if c.Model == "" {
			c.Model = "claude-opus-5-5"
		}
	case "openai", "openai-compatible", "openai_compatible":
		c.Provider = "openai"
		if c.BaseURL == "" {
			c.BaseURL = "https://api.openai.com/v1"
		}
		c.BaseURL = strings.TrimRight(c.BaseURL, "/")
		if c.Model == "" {
			return c, false, fmt.Errorf("FWS_LLM_PROVIDER=openai needs FWS_LLM_MODEL (the model id your endpoint serves)")
		}
	default:
		return c, false, fmt.Errorf("unknown FWS_LLM_PROVIDER %q (use anthropic or openai)", c.Provider)
	}
	return c, true, nil
}

// NewProvider builds the adapter for a config.
func NewProvider(c Config) (Provider, error) {
	switch c.Provider {
	case "anthropic":
		return newAnthropic(c.Model), nil
	case "openai":
		return newOpenAI(c.BaseURL, c.APIKey, c.Model), nil
	}
	return nil, fmt.Errorf("unknown provider %q", c.Provider)
}

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}
