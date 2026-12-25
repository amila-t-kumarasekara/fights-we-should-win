package agent

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"fws/internal/tools"
	"github.com/google/jsonschema-go/jsonschema"
)

func clearEnv(t *testing.T) {
	for _, k := range []string{"FWS_LLM_PROVIDER", "FWS_LLM_MODEL", "FWS_AGENT_MODEL", "FWS_AGENT", "FWS_MODEL", "FWS_LLM_BASE_URL",
		"FWS_LLM_API_KEY", "OPENAI_API_KEY", "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN"} {
		t.Setenv(k, "")
	}
}

func TestConfigFromEnv(t *testing.T) {
	clearEnv(t)
	if _, ok, err := ConfigFromEnv(); ok || err != nil {
		t.Fatalf("nothing set: ok=%v err=%v", ok, err)
	}

	t.Setenv("ANTHROPIC_API_KEY", "x")
	c, ok, err := ConfigFromEnv()
	if !ok || err != nil || c.Provider != "anthropic" || c.Model != "claude-opus-5-5" {
		t.Fatalf("anthropic default: %+v ok=%v err=%v", c, ok, err)
	}

	clearEnv(t)
	t.Setenv("FWS_LLM_PROVIDER", "openai")
	if _, ok, err := ConfigFromEnv(); ok || err == nil {
		t.Fatal("openai without model should error")
	}
	t.Setenv("FWS_LLM_MODEL", "llama3.1")
	t.Setenv("FWS_LLM_BASE_URL", "http://localhost:11434/v1/")
	c, ok, err = ConfigFromEnv()
	if !ok || err != nil || c.BaseURL != "http://localhost:11434/v1" || c.APIKey != "" {
		t.Fatalf("openai local: %+v ok=%v err=%v", c, ok, err)
	}

	clearEnv(t)
	t.Setenv("OPENAI_API_KEY", "k")
	t.Setenv("FWS_LLM_MODEL", "some-model")
	c, ok, _ = ConfigFromEnv()
	if !ok || c.Provider != "openai" || c.BaseURL != "https://api.openai.com/v1" || c.APIKey != "k" {
		t.Fatalf("openai auto: %+v", c)
	}

	clearEnv(t)
	t.Setenv("FWS_LLM_PROVIDER", "gemini")
	if _, _, err := ConfigFromEnv(); err == nil {
		t.Fatal("unknown provider should error")
	}
}

// fakeTools is a one-tool registry that records its input.
func fakeTools(got *json.RawMessage) []tools.Tool {
	return []tools.Tool{{
		Name:        "find_fights",
		Description: "find fights",
		Schema:      &jsonschema.Schema{Type: "object", Properties: map[string]*jsonschema.Schema{"team": {Type: "string"}}, Required: []string{"team"}},
		Call: func(_ context.Context, raw json.RawMessage) (any, error) {
			*got = raw
			return map[string]any{"total": 1, "fights": []map[string]any{{"fight_id": "3000374-g4-10", "p_win": 0.94}}}, nil
		},
	}}
}

func TestOpenAICompatibleLoop(t *testing.T) {
	var mu sync.Mutex
	var reqs []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer secret" {
			http.Error(w, `{"error":{"message":"bad request path or auth"}}`, 400)
			return
		}
		b, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(b, &req)
		mu.Lock()
		reqs = append(reqs, req)
		n := len(reqs)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if n == 1 {
			io.WriteString(w, `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","content":null,
				"tool_calls":[{"id":"call_1","type":"function","function":{"name":"find_fights","arguments":"{\"team\":\"Cloud9 Kia\"}"}}]}}]}`)
			return
		}
		io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"Your most favored loss was [fight:3000374-g4-10] at 94%."}}]}`)
	}))
	defer srv.Close()

	var got json.RawMessage
	p := newOpenAI(srv.URL+"/v1", "secret", "test-model")
	c := New(p, fakeTools(&got))
	ans, err := c.Ask(context.Background(), []Turn{{Role: "user", Text: "earlier"}, {Role: "assistant", Text: "reply"}}, "Show our should-win fights", "Cloud9 Kia")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "Cloud9 Kia") {
		t.Errorf("tool input = %s", got)
	}
	if ans.Provider != "openai" || ans.Model != "test-model" || len(ans.ToolCalls) != 1 || ans.ToolCalls[0].Name != "find_fights" {
		t.Errorf("answer meta = %+v", ans)
	}
	if len(ans.Citations) != 1 || ans.Citations[0] != "3000374-g4-10" {
		t.Errorf("citations = %v", ans.Citations)
	}
	if len(reqs) != 2 {
		t.Fatalf("requests = %d", len(reqs))
	}
	// First request: system + 2 history + question, and the tool schema.
	first := reqs[0]
	if msgs := first["messages"].([]any); len(msgs) != 4 || msgs[0].(map[string]any)["role"] != "system" {
		t.Errorf("first messages = %v", msgs)
	}
	if tools := first["tools"].([]any); len(tools) != 1 {
		t.Errorf("tools = %v", tools)
	}
	// Second request ends with the assistant tool call and the tool result.
	msgs := reqs[1]["messages"].([]any)
	last := msgs[len(msgs)-1].(map[string]any)
	prev := msgs[len(msgs)-2].(map[string]any)
	if last["role"] != "tool" || last["tool_call_id"] != "call_1" || !strings.Contains(last["content"].(string), "3000374-g4-10") {
		t.Errorf("tool result message = %v", last)
	}
	if prev["role"] != "assistant" || len(prev["tool_calls"].([]any)) != 1 {
		t.Errorf("assistant tool-call message = %v", prev)
	}
}

func TestOpenAIErrorSurfaces(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(401)
		io.WriteString(w, `{"error":{"message":"invalid api key"}}`)
	}))
	defer srv.Close()
	var got json.RawMessage
	_, err := New(newOpenAI(srv.URL, "", "m"), fakeTools(&got)).Ask(context.Background(), nil, "q", "")
	if err == nil || !strings.Contains(err.Error(), "invalid api key") {
		t.Fatalf("err = %v", err)
	}
}

func TestProviderOptOut(t *testing.T) {
	clearEnv(t)
	t.Setenv("ANTHROPIC_API_KEY", "unused")
	t.Setenv("FWS_MODEL", "model/model.json")
	if c, ok, err := ConfigFromEnv(); err != nil || !ok || c.Model == "model/model.json" {
		t.Fatalf("fight model path used as API model: %v", err)
	}
	t.Setenv("FWS_AGENT", "off")
	if _, ok, err := ConfigFromEnv(); ok || err != nil {
		t.Fatal("FWS_AGENT=off must override all credentials")
	}
}
