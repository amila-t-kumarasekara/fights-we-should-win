import { useEffect, useRef, useState } from "react";
import { useNavigate } from "react-router-dom";
import { api, type CoachAnswer } from "../api";
import { useApp } from "../state";

interface Msg {
  role: "user" | "assistant";
  text: string;
  answer?: CoachAnswer;
  error?: boolean;
}

const SUGGESTIONS = [
  "Show our should-win fights around Baron this split.",
  "How does Team Liquid fight when they're behind on drakes?",
  "Which reason costs us the most favored fights, and in which zone?",
  "Compare us with our next opponent on fights after 25 minutes.",
];

function Cited({ text }: { text: string }) {
  const nav = useNavigate();
  const parts = text.split(/(\[\d+-g\d+-\d+\])/g);
  return (
    <>
      {parts.map((p, i) => {
        const m = p.match(/^\[(\d+-g\d+-\d+)\]$/);
        return m ? (
          <span key={i} className="cite" role="link" tabIndex={0} onClick={() => nav(`/fights/${m[1]}`)}
            onKeyDown={(e) => e.key === "Enter" && nav(`/fights/${m[1]}`)}>{m[1]}</span>
        ) : (
          <span key={i}>{p}</span>
        );
      })}
    </>
  );
}

export default function Coach() {
  const { teamName, meta } = useApp();
  const [msgs, setMsgs] = useState<Msg[]>(() => {
    try {
      return JSON.parse(sessionStorage.getItem("fws.chat") ?? "[]");
    } catch {
      return [];
    }
  });
  const [input, setInput] = useState("");
  const [busy, setBusy] = useState(false);
  const end = useRef<HTMLDivElement>(null);

  useEffect(() => {
    end.current?.scrollIntoView({ behavior: "smooth" });
    try {
      sessionStorage.setItem("fws.chat", JSON.stringify(msgs.slice(-30)));
    } catch {
      /* ignore */
    }
  }, [msgs]);

  const send = async (q: string) => {
    if (!q.trim() || busy) return;
    const history = msgs.filter((m) => !m.error).map((m) => ({ role: m.role, text: m.text }));
    setMsgs((m) => [...m, { role: "user", text: q }]);
    setInput("");
    setBusy(true);
    try {
      const a = await api.coach(q, history, teamName);
      setMsgs((m) => [...m, { role: "assistant", text: a.text || "(no answer)", answer: a }]);
    } catch (e) {
      setMsgs((m) => [...m, { role: "assistant", text: (e as Error).message, error: true }]);
    } finally {
      setBusy(false);
    }
  };

  const disabled = meta && !meta.agent_enabled;
  return (
    <>
      <div className="page-head">
        <div>
          <h1>Ask the coach</h1>
          <p>
            An agent that answers with the same tools the MCP server exposes. Every number comes from a tool call; every fight it mentions is a clickable citation.
            {meta?.agent?.enabled && <span className="faint"> Model: {meta.agent.provider === "openai" ? "OpenAI-compatible" : "Anthropic"} · {meta.agent.model}</span>}
          </p>
        </div>
        {msgs.length > 0 && <button onClick={() => setMsgs([])}>New conversation</button>}
      </div>
      {disabled && (
        <div className="error" style={{ marginBottom: 14 }}>
          The coach agent is off because no LLM is configured. Set <span className="mono">ANTHROPIC_API_KEY</span> for Claude, or{" "}
          <span className="mono">FWS_LLM_PROVIDER=openai</span> with <span className="mono">FWS_LLM_BASE_URL</span>, <span className="mono">FWS_LLM_MODEL</span>{" "}
          and <span className="mono">FWS_LLM_API_KEY</span> for any OpenAI-compatible endpoint, then restart the server. Every other screen works without it, and the same tools are available to any MCP client at <span className="mono">/mcp</span>.
        </div>
      )}
      {!disabled && (
        <div className="note" style={{ marginTop: 0, marginBottom: 10 }}>
          Data notice: to answer, the agent sends your question and the tool results it reads (fight rows, team and player names from the GRID
          data) to {meta?.agent?.provider === "openai" ? "the configured OpenAI-compatible endpoint" : "the Anthropic API"}. The GRID data is licensed
          for this hackathon only; use a provider account whose data-retention settings you have checked, or a local model.
        </div>
      )}
      <div className="card chat">
        <div className="msgs">
          {msgs.length === 0 && (
            <div className="empty">
              <p>Ask about {teamName || "any team"}'s fights, an opponent, or the whole league.</p>
              <div className="suggest" style={{ justifyContent: "center" }}>
                {SUGGESTIONS.map((s) => <button key={s} onClick={() => send(s)} disabled={!!disabled}>{s}</button>)}
              </div>
            </div>
          )}
          {msgs.map((m, i) => (
            <div key={i} className={`msg ${m.role}`} style={m.error ? { borderColor: "var(--bad)" } : undefined}>
              {m.role === "assistant" ? <Cited text={m.text} /> : m.text}
              {m.answer && m.answer.tool_calls.length > 0 && (
                <div className="trace">
                  Tools: {m.answer.tool_calls.map((t) => `${t.name}${t.error ? " (error)" : ""}`).join(" → ")} · {m.answer.provider} {m.answer.model}
                </div>
              )}
            </div>
          ))}
          {busy && <div className="msg assistant muted">Looking through the fights…</div>}
          <div ref={end} />
        </div>
        <form className="composer" onSubmit={(e) => { e.preventDefault(); send(input); }}>
          <textarea value={input} onChange={(e) => setInput(e.target.value)} placeholder={`e.g. "Which of our should-win fights were lost at dragon?"`}
            onKeyDown={(e) => { if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); send(input); } }} disabled={!!disabled} />
          <button className="primary" disabled={busy || !input.trim() || !!disabled}>Ask</button>
        </form>
      </div>
    </>
  );
}
