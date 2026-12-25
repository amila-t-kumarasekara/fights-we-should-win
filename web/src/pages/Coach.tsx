import { Fragment, useEffect, useRef, useState } from "react";
import {answer} from "../localCoach";
import { api, type AgentAnswer, type TeamSummary } from "../api";
import type { Ctx } from "../App";

interface Msg { role: "user" | "assistant"; text: string; answer?: AgentAnswer; error?: string }

const draftKey = "fws.coach.draft";

export function Coach({ctx,opponent}:{ctx:Ctx;opponent?:TeamSummary}) {
  const [external,enable]=useState(false);
  const [rival,select]=useState(opponent?.team_id??"");
  const other=ctx.teams.find(t=>t.team_id===rival);
  const team = ctx.team!;
  const [msgs, setMsgs] = useState<Msg[]>([]);
  const [q, setQ] = useState(() => { try { return sessionStorage.getItem(draftKey) || ""; } catch { return ""; } });
  const [busy, setBusy] = useState(false);
  const end = useRef<HTMLDivElement>(null);
  useEffect(() => { try { sessionStorage.setItem(draftKey, q); } catch { /* ignore */ } }, [q]);
  useEffect(() => { end.current?.scrollIntoView({ behavior: "smooth" }); }, [msgs, busy]);

  const suggestions = [
    `What does ${other?.name} open in Game 1?`,
    "Which backup pick should we protect from bans?",
    "How do they set up for first dragon?",
    "Where do they fight in Game 2?",
    "Why did we lose favored fights?"
  ];

  const ask = async (question: string) => {
    if (!other || !question.trim() || busy) return;
    const history = msgs.filter((m) => !m.error).map((m) => ({ role: m.role, text: m.text }));
    setMsgs((m) => [...m, { role: "user", text: question }]);
    setQ("");
    setBusy(true);
    try {
      const a = external ? await api.ask(question, history, team.name, other.name) : await answer(question,team.team_id,other.team_id,other.name);
      setMsgs((m) => [...m, { role: "assistant", text: a.text, answer: a }]);
    } catch (e) {
      setMsgs((m) => [...m, { role: "assistant", text: "", error: String((e as Error).message || e) }]);
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <div className="head">
        <div>
          <h1>Ask the coach</h1>
          <p>{external?"This sends questions, chat history and retrieved match data to the configured provider. Use an authorized account with data retention and training disabled.":"Local model · Ask about openings, bans, fight locations, first dragon or our favored losses. Answers use the last ten meetings for scouting."}</p>
        </div>
        <label className="field">Opponent<select disabled={busy} value={rival} onChange={e=>{select(e.target.value); setMsgs([])}}>
          {ctx.teams.filter(t=>t.team_id!==team.team_id).map(t=><option key={t.team_id} value={t.team_id}>{t.name}</option>)}
        </select></label>
      </div>
      {ctx.agent && <label><input type="checkbox" checked={external} disabled={busy} onChange={e=>{enable(e.target.checked);setMsgs([])}}/> Use {ctx.agent} and send questions and retrieved data to this provider</label>}
      <div className="chat">
        {msgs.length === 0 && (
          <div className="suggest">{suggestions.map((s) => <button key={s} disabled={!other || busy} onClick={() => ask(s)}>{s}</button>)}</div>
        )}
        {msgs.map((m, i) => (
          <div key={i} className={`msg ${m.role}`}>
            {m.error ? <span className="err">{m.error}</span> : m.role === "assistant" ? <Cited text={m.text} team={external || m.answer?.tool_calls[0]?.name==="fight review" ? team.team_id : other?.team_id??team.team_id} /> : m.text}
            {m.answer && (
              <div className="tools">
                {m.answer.tool_calls.map((t, j) => <span key={j} className="chip" title={JSON.stringify(t.input)}>{t.ok ? "✓" : "✗"} {t.name} · {t.summary}</span>)}
                {m.answer.stop_note && <span className="chip tag">{m.answer.stop_note}</span>}
              </div>
            )}
          </div>
        ))}
        {busy && <div className="msg assistant faint">Looking through the fights…</div>}
        <div ref={end} />
      </div>
      <div className="composer">
        <textarea rows={2} value={q} placeholder={`Ask about ${team.name} or any opponent…`} onChange={(e) => setQ(e.target.value)}
          onKeyDown={(e) => { if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); void ask(q); } }} />
        <button className="btn primary" disabled={!other || busy || !q.trim()} onClick={() => ask(q)}>Ask</button>
      </div>
    </>
  );
}

/** Renders [fight:ID] citations as links to the replay. */
function Cited({ text, team }: { text: string; team: string }) {
  const parts = text.split(/(\[fight:[A-Za-z0-9-]+])/g);
  return (
    <>
      {parts.map((p, i) => {
        const m = p.match(/^\[fight:([A-Za-z0-9-]+)]$/);
        if (m) return <a key={i} className="cite" href={`#/fight/${m[1]}?team=${team}`}>{m[1]}</a>;
        return <Fragment key={i}>{p.split(/(\*\*[^*]+\*\*)/g).map((s, j) => s.startsWith("**") ? <b key={j}>{s.slice(2, -2)}</b> : s)}</Fragment>;
      })}
    </>
  );
}
