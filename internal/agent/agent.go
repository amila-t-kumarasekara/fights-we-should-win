// Package agent runs the coach agent: an LLM with the same fight tools the MCP
// server exposes. Numbers come only from tool results and every claim cites fight ids.
// The LLM backend is an adapter (see provider.go): Anthropic Claude or any
// OpenAI-compatible Chat Completions endpoint. The app works fully without one.
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/amilak/fights-we-should-win/internal/mcpserver"
)

const systemPrompt = `You are the analyst inside "Fights We Should Win", a League of Legends coaching tool built on GRID esports data
(LCS, LCK, LEC, LTA; 2025-2026 seasons). You answer coaching staff questions about teamfights.

How the data works:
- A teamfight is a cluster of 3+ kills (or 2 kills with 3+ players per side) close in time and space.
- Each fight has p_win: the team's pre-fight win chance from a calibrated logistic model (gold, levels, numbers, ultimates, dragons, position).
- "Should-win" = p_win >= 0.65 and the team lost the fight. FPAE = actual fight wins minus expected wins.
- Loss tags are rule-based: outnumbered start (with "picked before the fight" when a pick caused it), late arrival, carry caught first, ultimates down, fought off objective, overextended, objective given up. A lost fight can have several tags or none.
- Ultimate readiness is estimated from cooldowns because the feed does not report it directly; positions exist only at event moments.

Rules:
- Use the tools for every number. Never invent or estimate statistics; if a tool did not return it, do not state it.
- Cite fights by writing their ids in square brackets, e.g. [3000374-g4-10]. Cite every fight you describe.
- If a filter returns nothing, say so plainly and suggest a broader filter.
- "Our team"/"we" means the team in the context line when one is given.
- Be concise and concrete: a short answer, then 2-5 bullet points a coach can act on. No preamble.`

// maxSteps bounds the tool loop.
const maxSteps = 10

// Turn is one chat message.
type Turn struct {
	Role string `json:"role"` // user or assistant
	Text string `json:"text"`
}

// ToolCall records a tool the agent used, for the UI trace.
type ToolCall struct {
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
	Error string          `json:"error,omitempty"`
	MS    int64           `json:"ms"`
}

// Answer is the agent's reply.
type Answer struct {
	Text      string     `json:"text"`
	Citations []string   `json:"citations"`
	ToolCalls []ToolCall `json:"tool_calls"`
	Provider  string     `json:"provider"`
	Model     string     `json:"model"`
}

// Coach is the agent.
type Coach struct {
	p      Provider
	defs   []ToolDef
	byName map[string]mcpserver.Tool
}

// New creates a coach over a provider and the tool registry.
func New(p Provider, tools []mcpserver.Tool) *Coach {
	c := &Coach{p: p, byName: map[string]mcpserver.Tool{}}
	for _, t := range tools {
		c.byName[t.Name] = t
		c.defs = append(c.defs, ToolDef{Name: t.Name, Description: t.Description, Schema: t.Schema})
	}
	return c
}

// Provider returns the configured backend name and model.
func (c *Coach) Provider() (string, string) { return c.p.Name(), c.p.Model() }

var citeRe = regexp.MustCompile(`\[(\d+-g\d+-\d+)\]`)

// Ask runs the tool loop for one question.
func (c *Coach) Ask(ctx context.Context, history []Turn, question, teamContext string) (*Answer, error) {
	var hist []Turn
	for _, h := range history {
		if strings.TrimSpace(h.Text) != "" {
			hist = append(hist, h)
		}
	}
	q := question
	if teamContext != "" {
		q = "Context: our team is " + teamContext + ".\n\n" + question
	}
	s := c.p.Start(systemPrompt, c.defs, hist, q)

	ans := &Answer{Provider: c.p.Name(), Model: c.p.Model(), Citations: []string{}, ToolCalls: []ToolCall{}}
	for step := 0; ; step++ {
		st, err := s.Next(ctx)
		if err != nil {
			return nil, err
		}
		if st.Refused {
			ans.Text = "The model declined to answer this question."
			return ans, nil
		}
		ans.Text = strings.TrimSpace(st.Text) // keep only the final turn's text
		if len(st.Calls) == 0 {
			break
		}
		if step+1 >= maxSteps {
			if ans.Text == "" {
				ans.Text = "I could not finish this answer within the tool-call limit; try a narrower question."
			}
			break
		}
		results := make([]ToolResult, 0, len(st.Calls))
		for _, call := range st.Calls {
			start := time.Now()
			out, isErr := c.run(ctx, call.Name, call.Input)
			tc := ToolCall{Name: call.Name, Input: call.Input, MS: time.Since(start).Milliseconds()}
			if isErr {
				tc.Error = out
			}
			ans.ToolCalls = append(ans.ToolCalls, tc)
			results = append(results, ToolResult{CallID: call.ID, Content: out, IsError: isErr})
		}
		s.AddResults(results)
	}
	seen := map[string]bool{}
	for _, m := range citeRe.FindAllStringSubmatch(ans.Text, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			ans.Citations = append(ans.Citations, m[1])
		}
	}
	return ans, nil
}

func (c *Coach) run(ctx context.Context, name string, raw json.RawMessage) (string, bool) {
	t, ok := c.byName[name]
	if !ok {
		return "unknown tool " + name, true
	}
	if len(raw) > 0 && !json.Valid(raw) {
		return "INVALID_JSON: tool input was not valid JSON", true
	}
	out, err := t.Run(ctx, raw)
	if err != nil {
		return fmt.Sprintf("tool error: %v", err), true
	}
	b, err := json.Marshal(out)
	if err != nil {
		return fmt.Sprintf("tool error: %v", err), true
	}
	return string(b), false
}
