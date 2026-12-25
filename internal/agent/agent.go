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

	"fws/internal/tools"
)

const systemPrompt = `You are the fight analyst for a professional League of Legends coaching staff. You answer questions about teamfights using the tools provided, which read a database of every fight in the 2025-2026 LCK, LEC, LTA and LCS seasons, each scored with a retrospective fight model.

Key terms:
- p_win: the team's estimated chance to win the fight, estimated retrospectively using gold and ultimates at -5s, players at -1s, the first death location and objective proximity around the opening positions. Never present it as a live prediction.
- Should-win fight: p_win >= 0.65 and the team lost it.
- FPAE (fight performance above expected): actual fight wins minus expected wins. Positive means the team wins more fights than its setups predict.
- Loss tags (rule-based): outnumbered_start, late_arrival, carry_caught_first, ultimates_down, fought_off_objective, isolated_carry, enemy_base, objective_conceded, two_early_deaths, picked_before, overextended, objective_given_up.

Rules:
- Every number you state must come from a tool result in this conversation. Never estimate or invent numbers, players, dates or fights.
- When you mention a specific fight, cite it as [fight:<fight_id>] using the exact ID from a tool result. Cite 2-5 representative fights for any pattern you claim.
- For draft questions use scout_draft. Report game counts separately from fight records. Treat patterns as associations and flag small samples.
- If a search returns nothing, say so plainly and suggest a broader filter.
- Resolve team names with list_teams when unsure. Default to teamfights. If the user says "this split" or "this year" without naming one, use the most recent event for that team from the tool results and say which one you used.
- Keep answers short and practical for a coach: lead with the answer, then the evidence, then one or two suggestions for review. Use plain sentences and short bullet lists; no tables.`

var citeRe = regexp.MustCompile(`\[fight:([A-Za-z0-9-]+)\]`)

// maxSteps bounds the tool loop.
const maxSteps = 10

// Turn is one chat message.
type Turn struct {
	Role string `json:"role"` // user or assistant
	Text string `json:"text"`
}

// ToolCall records a tool the agent used, for the UI trace.
type ToolCall struct {
	Name    string          `json:"name"`
	Input   json.RawMessage `json:"input"`
	Error   string          `json:"error,omitempty"`
	OK      bool            `json:"ok"`
	Summary string          `json:"summary"`
	MS      int64           `json:"ms"`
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
	byName map[string]tools.Tool
}

// New creates a coach over a provider and the tool registry.
func New(p Provider, registry []tools.Tool) *Coach {
	c := &Coach{p: p, byName: map[string]tools.Tool{}}
	for _, t := range registry {
		c.byName[t.Name] = t
		var schema map[string]any
		raw, err := json.Marshal(t.Schema)
		if err != nil || json.Unmarshal(raw, &schema) != nil || schema == nil {
			panic("invalid tool schema: " + t.Name)
		}
		c.defs = append(c.defs, ToolDef{Name: t.Name, Description: t.Description, Schema: schema})
	}
	return c
}

// Provider returns the configured backend name and model.
func (c *Coach) Provider() (string, string) { return c.p.Name(), c.p.Model() }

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
				tc.Summary = "Tool error"
			} else {
				tc.OK = true
				tc.Summary = fmt.Sprintf("%d ms", tc.MS)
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
	out, err := t.Call(ctx, raw)
	if err != nil {
		return fmt.Sprintf("tool error: %v", err), true
	}
	b, err := json.Marshal(out)
	if err != nil {
		return fmt.Sprintf("tool error: %v", err), true
	}
	return string(b), false
}
