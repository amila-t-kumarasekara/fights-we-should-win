import { useEffect, useMemo, useState } from "react";
import { api, type Meta, type Scope, type TeamSummary } from "./api";
import { Prep } from "./pages/Prep";
import { Dashboard } from "./pages/Dashboard";
import { ShouldWin } from "./pages/ShouldWin";
import { FightPage } from "./pages/Fight";
import { Report } from "./pages/Report";
import { Trial } from "./pages/Trial";
import { Coach } from "./pages/Coach";
import { Fan } from "./pages/Fan";
import { ModelPage } from "./pages/Model";

function useHash() {
  const [h, set] = useState(location.hash || "#/");
  useEffect(() => {
    const on = () => { set(location.hash || "#/"); window.scrollTo(0, 0); };
    addEventListener("hashchange", on);
    return () => removeEventListener("hashchange", on);
  }, []);
  return h;
}

const store = {
  get: (k: string) => { try { return localStorage.getItem(k) || ""; } catch { return ""; } },
  set: (k: string, v: string) => { try { localStorage.setItem(k, v); } catch { /* private mode */ } },
};

export interface Ctx {
  team: TeamSummary | undefined;
  teams: TeamSummary[];
  scope: Scope;
  meta?: Meta;
  agent: string;
}

export function App() {
  const hash = useHash();
  const [loadError,setLoadError]=useState("");
  const [teams, setTeams] = useState<TeamSummary[]>([]);
  const [teamId, setTeamId] = useState(store.get("fws.team"));
  const [scopeKey, setScopeKey] = useState(store.get("fws.scope") || "year:2026");
  const [meta, setMeta] = useState<Meta>();
  const [agent, setAgent] = useState("");

  useEffect(() => {
    api.teams().then(list=>{setTeams(list);if(!list.length)setLoadError("No teams found. Load a scored database.");}).catch(()=>setLoadError("Could not connect to the team service. Reload to try again."));
    api.meta().then((m) => { setMeta(m.meta); setAgent(m.agent ? [m.provider, m.agent_model].filter(Boolean).join(" · ") : ""); }).catch(() => {});
  }, []);

  // Default to Cloud9 Kia, the team this tool was built for.
  useEffect(() => {
    if (teams.length && !teams.some(t=>t.team_id===teamId)) {
      const c9 = (import.meta.env.MODE === "practice" ? undefined : teams.find((t) => t.name === "Cloud9 Kia")) || teams[0];
      setTeamId(c9.team_id);
    }
  }, [teams, teamId]);
  useEffect(() => { if (teamId) store.set("fws.team", teamId); }, [teamId]);
  useEffect(() => { store.set("fws.scope", scopeKey); }, [scopeKey]);

  const scope: Scope = useMemo(() => {
    const [k, v] = scopeKey.split(/:(.*)/s);
    if (k === "year") return { year: +v };
    if (k === "event") return { event: v };
    if (k === "lastN") return { lastN: +v };
    return {};
  }, [scopeKey]);

  const demo=meta?.model_version==="demo-v1";
  const team = teams.find((t) => t.team_id === teamId);
  const ctx: Ctx = { team, teams, scope, meta, agent };
  const [path, query] = hash.slice(1).split("?");
  const params = new URLSearchParams(query || "");
  const parts = path.split("/").filter(Boolean);

  const oppKey="fws.opponent."+teamId;
  const inPrep=["scout","challenge","draft","playbook","report"].includes(parts[0]);
  const candidate=inPrep && parts[1] || store.get(oppKey);
  const opponent=teams.find(t=>t.team_id===candidate && t!==team) ??
    (import.meta.env.MODE!=="practice" && team?.name==="Cloud9 Kia"?teams.find(t=>t.name==="LYON"):undefined) ??
    teams.filter(t=>t!==team && t.leagues.some(l=>team?.leagues.includes(l))).sort((a,b)=>b.last_played.localeCompare(a.last_played))[0] ?? teams.find(t=>t!==team);
  const opponentId=opponent?.team_id;
  useEffect(()=>{
    if(inPrep && team && opponentId)store.set(oppKey,opponentId);
  },[inPrep,team,opponentId,oppKey]);
  const teamEvents = useMemo(() => {
    if (!meta || !team) return [];
    return meta.events.filter((e) => team.leagues.includes(e.league));
  }, [meta, team]);

  let page;
  switch (parts[0]) {
    case "should-win": page = <ShouldWin ctx={ctx} />; break;
    case "fight": page = <FightPage key={hash+teamId} id={parts[1]} teamId={params.get("team") || teamId} ourID={teamId} start={Number(params.get("t")) || undefined} />; break;
    case "scout": case "challenge": case "draft": case "playbook":
      page = <Prep ctx={ctx} id={opponentId} view={parts[0]}/>; break;
    case "report": page = <Report key={teamId+opponentId} ctx={ctx} oppId={opponentId} />; break;
    case "trial": page = <Trial />; break;
    case "coach": page = <Coach key={teamId+opponentId} ctx={ctx} opponent={opponent}/>; break;
    case "fan": page = <Fan />; break;
    case "model": page = <ModelPage meta={meta} />; break;
    default: page = <Dashboard ctx={ctx} />;
  }
  const on = (p: string) => ((parts[0] || "") === p ? "on" : "");

  return (
    <div className="shell">
      <aside className="side">
        <div className="brand">
          <svg width="28" height="28" viewBox="0 0 32 32" aria-hidden><rect width="32" height="32" rx="7" fill="var(--accent)" /><path d="M8 22 L16 8 L24 22 Z" fill="none" stroke="#fff" strokeWidth="2.5" strokeLinejoin="round" /><circle cx="16" cy="18" r="2.5" fill="#fbbf24" /></svg>
          <div>Fights We Should Win<small>Scouting &amp; draft prep</small></div>
        </div>
        <div>
          <label htmlFor="team">Team</label>
          <select id="team" value={teamId} onChange={(e) => setTeamId(e.target.value)}>
            {teams.map((t) => <option key={t.team_id} value={t.team_id}>{t.name}</option>)}
          </select>
        </div>
        {["","should-win"].includes(parts[0] || "") && <div>
          <label htmlFor="scope">Scope</label>
          <select id="scope" value={scopeKey} onChange={(e) => setScopeKey(e.target.value)}>
            <option value="year:2026">2026 season</option>
            {!demo&&<option value="year:2025">2025 season</option>}
            <option value="lastN:10">Last 10 series</option>
            <option value="all:">All data</option>
            {teamEvents.map((e) => <option key={e.event} value={`event:${e.event}`}>{e.event}</option>)}
          </select>
        </div>}
        <nav className="nav">
          <a className={on("")} href="#/">Team dashboard</a>
          <a className={on("should-win")} href="#/should-win">Should-win fights</a>
          <a className={on("scout")||on("challenge")} href="#/scout">Draft intelligence</a>
          <a className={on("draft")} href="#/draft">Fearless draft</a>
          <a className={on("playbook")} href="#/playbook">Playbook</a>
          <a className={on("report")} href="#/report">Opponent report</a>
          <a className={on("coach")} href="#/coach">Ask the coach</a>
          <a className={on("fan")} href="#/fan">Call the Fight</a>
          <a className={on("trial")} href="#/trial">Coach study</a>
          <a className={on("model")} href="#/model">How it works</a>
        </nav>
        <div className="foot">
          {meta && <>{meta.counts.teamfights.toLocaleString()} teamfights · {meta.counts.games.toLocaleString()} games<br />Model {meta.model_version}<br /></>}
          {demo?"Fictional practice games.":"Match data provided by GRID."} Not endorsed by Riot Games.
        </div>
      </aside>
      <main>{demo&&<div className="card callout" style={{marginBottom:16}}><b>Practice league</b> · Fictional teams and illustrative estimates. <a href="#/challenge">Try the opening draft challenge</a></div>}{team || parts[0] === "trial" || parts[0] === "fan" || parts[0] === "model" ? page : <div className={loadError?"err":"loading"}>{loadError||"Loading teams…"}</div>}</main>
    </div>
  );
}
