import {useState} from "react";
import {DraftAudit} from "./DraftAudit";
import {complete, composition, lanes, recommend, type Pool} from "../planner";
import {draftPool} from "../api";
import {useLoad} from "../components/ui";
import {
  choose,
  emptyGame,
  finish,
  locks,
  selections,
  turn,
  undo,
  validSeries,
  winner,
  type Series
} from "../draft";
import {keyFor, useSaved, warning} from "../storage";
import type {Match} from "./Prep";

export function useDraft(match: Match, pool: string[]) {
  return useSaved<Series>(keyFor(match.us, match.them, "draft"), [emptyGame()], s => validSeries(s, pool));
}

export function Summary({series, match}: { series: Series; match: Match }) {
  return <div className="stack">{series.map((g, i) => <div key={i} className="plan-game">
    <h3>Game {i + 1} · {g.first ? match.team : match.opponent} first
      pick {g.winner && " · " + (g.winner === "us" ? match.team : match.opponent) + " wins"}</h3>
    {[true, false].map(us => <div key={String(us)}>
      <b>{us ? match.team : match.opponent} ({g.blue === us ? "blue" : "red"})</b> · {selections(g, us, false).join(", ") || "No picks"}
      <div className="muted small">Bans · {selections(g, us, true).join(", ") || "—"}</div>
    </div>)}
  </div>)}</div>
}

export function Draft({match, pool}: { match: Match; pool: string[] }) {
  const [s, save, failed] = useDraft(match, pool);
  const [filter, search] = useState("");
  const [reset, confirmReset] = useState(false);
  const g = s.at(-1)!;
  const t = turn(g);
  const locked = locks(s);
  const win = winner(s);
  const stats = useLoad(() => draftPool(match.us, match.them, s.length), [s.length]);
  const evidence = stats.loading ? undefined : stats.data;
  const trends = evidence ? recommend(s,evidence,pool).slice(0,4) : [];
  const available = pool.filter(c => !locked.includes(c) && !g.actions.includes(c));
  const names = available.filter(c => c.toLowerCase().includes(filter.toLowerCase()));
  const name = (us: boolean) => us ? match.team : match.opponent;
  function commit(next: Series) {
    save(next);
    search("");
    confirmReset(false)
  }

  function pick(c: string) {
    commit(choose(s, c))
  }

  function fill(){
    if (evidence) commit(complete(s,evidence,pool));
  }

  return <div className="stack">
    <section className="card hero-panel stack">
      <div className="row"><h3>Fearless · Best of five</h3><span className="spacer"/>
        <b>{name(true)} {s.filter(v => v.winner === "us").length} – {s.filter(v => v.winner === "them").length} {name(false)}</b>
      </div>
      <div className="row">
        <h1
          aria-live="polite">{win ? name(win === "us") + " win the series" : `Game ${s.length} · ${t ? name(t.us) + (t.ban ? " ban" : " pick") : "Record practice winner"}`}</h1>
        <span className="spacer"/>
        <button className="btn" disabled={s.length === 1 && !g.actions.length}
                onClick={() => commit(undo(s))}>Undo
        </button>
        {reset ? <>
            <button className="btn" onClick={() => confirmReset(false)}>Cancel</button>
            <button className="btn" onClick={() => commit([emptyGame()])}>Clear all five games</button>
          </> :
          <button className="btn" onClick={() => confirmReset(true)}>Reset series</button>}
      </div>
      <div className="steps" aria-label={g.actions.length + " of 20 turns"}>
        {Array.from({length: 20}, (_, i) => {
          const a = turn(g, i)!;
          return <span key={i} className={g.actions.length === i ? "now" : ""} style={{
            background: g.blue === a.us ? "var(--blue)" : "var(--red)",
            opacity: i > g.actions.length ? 0.22 : 1
          }} title={name(a.us) + " · " + (a.ban ? "Ban" : "Pick") + " · " + (g.actions[i] || "Pending")}/>
        })}
      </div>
      <div className="row">
        {!g.actions.length && (["first", "blue"] as const).map(k => <label key={k}
                                                                           className="field">{k === "first" ? "First pick" : "Blue side"}
          <select value={String(g[k])}
                  onChange={e => commit([...s.slice(0, -1), {...g, [k]: e.target.value === "true"}])}>
            <option value="true">{name(true)}</option>
            <option value="false">{name(false)}</option>
          </select></label>)}
        <span className="small muted">{g.actions.length}/20 actions · {locked.length} Fearless locks · Both teams lose access to earlier picks. Bans reset each game.</span>
        <span className="spacer"/><a
        href={`#/playbook/${match.them}`}>{failed ? warning : "Saved locally · View playbook →"}</a>
      </div>
    </section>
    <div className="grid g2">{[true, false].map(us => <section key={String(us)} className="card draft-side"
                                                               style={{borderTopColor: g.blue === us ? "var(--blue)" : "var(--red)"}}>
      <div className="row"><h2>{name(us)}</h2><span
        className="chip">{g.blue === us ? "Blue" : "Red"} · {us === g.first ? "First" : "Second"} pick</span>
      </div>
      {[true, false].map(ban => <div key={String(ban)}><h3>{ban ? "Bans" : "Picks"}</h3>
        <div className="slots">
          {Array.from({length: 20}, (_, i) => {
            const a = turn(g, i)!;
            return a.us === us && a.ban === ban ?
              <span className={i === g.actions.length ? "live" : ""} key={i}>
          <small>{i + 1}</small>{g.actions[i] || (i === g.actions.length ? "Next" : "—")}</span> : null
          })}</div>
      </div>)}
    {evidence && <Coverage game={g} us={us} evidence={evidence}/>}
    </section>)}</div>
    {import.meta.env.MODE !== "practice" && !match.demo && <DraftAudit key={s.length} late={s.length===5}/>}
    {t ? <section className="card stack">
      <div className="row"><h2>Available champions · {available.length}</h2><span className="spacer"/>
        <input type="search" value={filter} aria-label="Search champions" placeholder="Search champions"
               onChange={e => search(e.target.value)}/>
        <button className="btn" disabled={!trends.length} onClick={fill}>Fill remaining turns</button>
      </div>
      {stats.error && <div role="alert">Role history unavailable. Rebuild an older cache with make data. Manual selection is available.</div>}
      {evidence && !filter && <>
        <div className="row"><h3>{t.ban ? "Deny " + name(!t.us) : "Fit for " + name(t.us)}</h3>
          <span className="muted">Game {s.length} sample · {match.team} {evidence.samples[0]} · {match.opponent} {evidence.samples[1]}</span>
          {Math.min(...evidence.samples)<5 && <span className="chip tag">Thin sample · using broader pools</span>}
        </div>
        <div className="grid g4">{trends.map(p=><button key={p.name} className="candidate" onClick={()=>pick(p.name)}>
          <strong>{p.name}</strong> · {lanes[p.role]}<div>{p.source}</div>
          <small>G{s.length} {p.same} · Team {p.team} · Field {p.field}</small>
          <div className="small">Recent {t.ban?"bans":"picks"} · {p.count}</div>
        </button>)}</div>
        {!trends.length && <p role="status">No supported fit. Review earlier turns or choose manually.</p>}
        <span className="small muted">Roles are inferred from early positions and gold in real games. Counts show starts in this role. Recent counts cover the last {Math.min(evidence.games,100)} field games. Bans target opponent comfort. Auto-fill stops if no supported role remains.</span>
      </>}
      <div className="pool">{names.map(c => <button key={c} className="btn"
                                                    onClick={() => pick(c)}>{c}</button>)}</div>
      {!names.length &&
        <div className="empty">No available match. Check bans, picks and Fearless locks.</div>}
    </section> : !win &&
      <div className="card row"><b>Practice winner</b>{(["us", "them"] as const).map(k => <button key={k}
                                                                                                  className="btn primary"
                                                                                                  onClick={() => commit(finish(s, k))}>{name(k === "us")} wins</button>)}
      </div>}
    {!!locked.length && <div className="card"><h3>Locked from earlier games</h3>
      <div className="row tight">{locked.map(c => <span className="chip" key={c}>{c}</span>)}</div>
    </div>}
    {s.length > 1 &&
      <section className="card"><h3>Earlier drafts</h3><Summary series={s.slice(0, -1)} match={match}/>
      </section>}
  </div>
}
function Coverage({game, us, evidence}:{game:Series[number];us:boolean;evidence:Pool}){
  const {slots,missing,unplaced,unfamiliar}=composition(game,us,evidence);
  const positions=[...slots.entries()];
  const supported=positions.filter(([n,i])=>evidence.champions[n].team[us?0:1][i]>0);
  return <div className="coverage">
    <div className="slots">{lanes.map((l,i)=>{
      const pick=positions.find(([,role])=>role===i)?.[0];
      return <span key={l} className={pick?"assigned":""}><small>{l}</small>{pick||"Open"}</span>
    })}</div>
    <div className="small muted">{missing.length ? "Need "+missing.join(", ") : "All five roles covered"} · {supported.length} backed by team history</div>
    {!!unfamiliar.length && <div className="warn">Check comfort · fewer than 3 team starts on {unfamiliar.join(", ")}</div>}
    {!!unplaced.length && <div role="alert" className="warn">Role conflict · {unplaced.join(", ")}. Revisit the last pick.</div>}
  </div>
}
