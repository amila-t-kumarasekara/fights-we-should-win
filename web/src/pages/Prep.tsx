import {Playbook, SaveAdvice} from "./Playbook";
import {RotationPanel} from "./Rotation";
import {PairEvidence} from "../components/PairEvidence";
import {interval} from "../evidence";
import {Draft} from "./Draft";
import {useState} from "react";
import {
  champions,
  mmss,
  scouting,
  zoneName,
  type Example,
  type Pattern,
  type Results,
  type Scout
} from "../api";
import type {Ctx} from "../App";
import {Loader, useLoad} from "../components/ui";

export function Prep({ctx, id, view}: { ctx: Ctx; id?: string; view: string }) {
  const team = ctx.team!;
  const opponents = ctx.teams.filter(t => t.team_id !== team.team_id)
    .sort((a, b) => Number(b.leagues.some(l => team.leagues.includes(l))) - Number(a.leagues.some(l => team.leagues.includes(l))) || b.last_played.localeCompare(a.last_played));
  const opp = opponents.find(t => t.team_id === id) ?? opponents[0];
  const pool = useLoad(champions, []);
  if (!opp) return <div className="empty">No opponents in this dataset.</div>;
  const match = {demo:ctx.meta?.model_version==="demo-v1",team: team.name, opponent: opp.name, us: team.team_id, them: opp.team_id};
  return <div className="stack">
    <div className="head prep-head">
      <div><h3>Match preparation</h3><h1>{team.name} <span className="muted">vs</span> {opp.name}</h1></div>
      <label className="field">Opponent<select value={opp.team_id}
                                               onChange={e => location.hash = `#/${view}/${e.target.value}`}>
        {opponents.map(t => <option key={t.team_id} value={t.team_id}>{t.name}</option>)}
      </select></label>
    </div>
    <div className="row prep-tabs">
      {Object.entries({
        scout: "Draft intelligence",
        challenge: "Historical challenge",
        draft: "Fearless draft",
        playbook: "Playbook"
      }).map(([key, title]) =>
        <a className={view === key ? "active" : ""} key={key} href={`#/${key}/${opp.team_id}`}>{title}</a>)}
      <a href={`#/report/${opp.team_id}`}>Fight report ↗</a>
    </div>
    <Loader state={pool}>{() => <div key={team.team_id + ":" + opp.team_id + ":" + view}>
      {view === "playbook" ? <Playbook match={match} pool={pool.data!}/> : view === "draft" ?
        <Draft match={match} pool={pool.data!}/> :
        <ScoutPanel match={match} pool={pool.data!} challenge={view === "challenge"}/>}
    </div>}</Loader>
  </div>;
}

export type Match = { team: string; opponent: string; us: string; them: string; demo?:boolean };

export function filmURL(e: Example, team: string) {
  return `#/fight/${e.id}?team=${team}`;
}

function Films({examples, team}: { examples: Example[]; team: string }) {
  return <div className="row films">{examples.map(e =>
    <a href={filmURL(e, team)} key={e.id} title={`${e.date} · Game ${e.game} · ${zoneName(e.zone)}`}>
      <span aria-hidden>▶</span> G{e.game} · {mmss(e.time)} · {e.won === null ? "Even" : e.won ? "W" : "L"}
    </a>)}</div>
}

function RecordBar({r}: { r: Results }) {
  return <div>
    <div className="outcomes" aria-hidden>{[r.wins, r.losses, r.even].map((v, i) => v > 0 &&
      <i key={i} style={{flex: v, background: ["var(--win)", "var(--loss)", "var(--ink-3)"][i]}}/>)}</div>
    <div className="small muted">{r.wins} won · {r.losses} lost · {r.even} even</div>
  </div>
}

function Rankings({scout, match}: { scout: Scout; match: Match }) {
  const groups = {
    openers: "First two picks",
    first: "First pick",
    picks: "Picks",
    bans: "Bans",
    pairs: "Champion pairs",
    players: "Player pairs",
    zones: "Fight zones"
  };
  const [tab, setTab] = useState<keyof typeof groups>("openers");
  const [search, setSearch] = useState("");
  const [max, setMax] = useState(6);
  const items = scout[tab].filter(p => zoneName(p.name).toLowerCase().includes(search.toLowerCase()));
  return <section className="card stack">
    <div className="row">
      <h2>{match.opponent} tendencies</h2><span className="spacer"/>
      <input type="search" placeholder="Filter results" aria-label="Filter results" value={search}
             onChange={e => setSearch(e.target.value)}/>
    </div>
    <div className="row tight">{(Object.keys(groups) as (keyof typeof groups)[]).map(key =>
      <button className="btn" aria-pressed={tab === key} key={key} onClick={() => {
        setTab(key);
        setMax(6);
        setSearch("")
      }}>{groups[key]}</button>)}</div>
    <div className="small muted">Teamfights from {match.opponent}’s perspective
      · {tab === "players" ? "Pairs share a roster. Results include all fights in those games." : tab === "zones" ? "Only fights in this zone." : "Results cover games with each draft pattern."} Select
      a time to watch.
    </div>
    {items.slice(0, max).map((p: Pattern) => <div className="rankitem" key={p.name}>
      <div><b>{zoneName(p.name)}</b>
        <div className="small muted">{p.games} of {scout.games} games</div>
      </div>
      <RecordBar r={p}/><Films examples={p.examples} team={match.them}/>
    </div>)}
    {!items.length && <div className="empty">No matching results.</div>}
    {items.length > max && <button className="btn" onClick={() => setMax(max + 12)}>Show more</button>}
  </section>
}

const defaults = {
  lastN: 10,
  patch: "",
  game: 0,
  order: "",
  side: "",
  h2h: false,
  champion: "",
  status: "open",
  challenge: ""
};

function ScoutPanel({match, pool, challenge}: { match: Match; pool: string[]; challenge: boolean }) {
  const [filters, set] = useState({...defaults,lastN:challenge?3:10});
  const [guess, predict] = useState("");
  const [reveal, show] = useState(false);
  const choices = useLoad(() => challenge ? scouting(match.them, {vs: match.us, meetings: true}) : Promise.resolve(null), [challenge,match.them,match.us]);
  const target = challenge ? filters.challenge || choices.data?.meetings[0]?.id : "";
  const q = {
    ...filters,
    challenge: target,
    vs: match.us,
    reveal,
    game: challenge ? 1 : filters.game,
    h2h: challenge || filters.h2h
  };
  const st = useLoad(() => challenge && !target ? Promise.resolve(null) : scouting(match.them, q), [filters, match.them, match.us, target, reveal]);
  const compare = useLoad(()=>q.champion?Promise.all(["open","banned"].map(status=>
    scouting(match.them,{...q,status,reveal:false}))):Promise.resolve(null),[filters,match.them,match.us,target]);
  const change = (x: Partial<typeof defaults>) => {
    set({...filters, ...x});
    predict("");
    show(false)
  };
  if (challenge && !target) return <div
    className="card">{choices.error || (choices.loading ? "Loading meetings…" : "No Game 1 meetings yet. Choose a different opponent.")}</div>;
  const r = st.data;
  return <div className="stack">
    {challenge && <section className="card row hero-panel">
      <div><h2>Call their opening pair</h2>
        <div>Use earlier head-to-head Game 1s (UTC). The selected series stays hidden until reveal.</div>
        {import.meta.env.MODE !== "practice" && !match.demo&&<div className="small muted">Practice only. A repeat pair in the last three meetings gave 6 calls in 294 tests. Just 1 repeated again.</div>}
      </div>
      <span className="spacer"/>
      <label className="field">Meeting<select value={target} onChange={e => change({
        ...defaults,lastN:challenge?3:10,
        challenge: e.target.value
      })}>
        {choices.data?.meetings.map(m => <option key={m.id} value={m.id}>{m.date}</option>)}
      </select></label>
    </section>}
    <div className="card filters">
      <label className="field">Series<select value={filters.lastN}
                                             onChange={e => change({lastN: +e.target.value, patch: ""})}>
        {[3, 4, 5, 10, 20, 50, 100].map(n => <option key={n} value={n}>Last {n}</option>)}</select></label>
      {!challenge && <>
        <label className="field">Matchup<select value={filters.h2h ? "yes" : "no"} onChange={e => change({
          h2h: e.target.value === "yes",
          patch: ""
        })}>
          <option value="no">All rivals</option>
          <option value="yes">Head-to-head</option>
        </select></label>
        <label className="field">Game<select value={filters.game}
                                             onChange={e => change({game: +e.target.value, patch: ""})}>
          <option value={0}>All games</option>
          {[1, 2, 3, 4, 5].map(n => <option key={n} value={n}>Game {n}</option>)}</select></label>
      </>}
      <label className="field">Patch<select value={filters.patch}
                                            onChange={e => change({patch: e.target.value})}>
        <option value="">Any patch</option>
        {r?.patches.map(v => <option key={v}>{v}</option>)}</select></label>
      <label className="field">Rival draft order<select value={filters.order}
                                                        onChange={e => change({order: e.target.value})}>
        <option value="">Either</option>
        <option value="first">First pick</option>
        <option value="second">Second pick</option>
      </select></label>
      <label className="field">Rival side<select value={filters.side}
                                                 onChange={e => change({side: e.target.value})}>
        <option value="">Either</option>
        <option value="blue">Blue</option>
        <option value="red">Red</option>
      </select></label>
      <label className="field">Champion<select value={filters.champion}
                                               onChange={e => change({champion: e.target.value})}>
        <option value="">Any champion</option>
        {pool.map(c => <option key={c}>{c}</option>)}</select></label>
      {filters.champion && <label className="field">Draft condition<select value={filters.status}
                                                                           onChange={e => change({status: e.target.value})}>
        <option value="open">Unbanned &amp; unlocked</option>
        <option value="banned">Banned against rival</option>
        <option value="picked">Picked by rival</option>
      </select></label>}
      <button className="btn" onClick={() => change({...defaults,lastN:challenge?3:10, challenge: filters.challenge})}>Clear
        filters
      </button>
    </div>
    {st.error ? <div className="err">{st.error}</div> : st.loading || !r ?
      <div className="loading">Checking drafts…</div> :
      <>
        <div className="row"><h2>{r.games} matching {r.games===1?"game":"games"} · {r.series} series</h2>
          {r.games < 5 && <span className="chip tag">Small sample</span>}
          <span className="muted small">Past associations only. Fight results include even trades.</span>
        </div>
        {challenge && <section className="card stack">
          <div className="row">
            <label className="field">Your call for {r.target?.date}<select value={guess} disabled={reveal}
                                                                           onChange={e => predict(e.target.value)}>
              <option value="">Choose an opener</option>
              {r.openers.map(p => <option key={p.name}>{p.name}</option>)}
              <option value="other">A different opening</option>
            </select></label>
            <button className="btn primary" disabled={!guess || !r.games}
                    onClick={() => show(!reveal)}>{reveal ? "Hide result" : "Reveal actual draft"}</button>
          </div>
          {r.actual && <div className="stack" aria-live="polite">
            <h3>{match.opponent} · actual draft and teamfight results</h3>
            <h2>{(guess === "other" ? !r.openers.some(p => p.name === r.actual!.picks.slice(0, 2).join(" → ")) : guess === r.actual.picks.slice(0, 2).join(" → ")) ? "Correct call" : "Different opener"} · {match.opponent} picked {r.actual.first ? "first" : "second"}</h2>
            <div><b>{r.actual.picks.slice(0, 2).join(" → ")}</b> · {r.actual.picks.slice(2).join(" · ")}<br/>
              {match.team} bans · {(r.actual.against || []).join(", ")}</div>
            <RecordBar r={r.actual}/><Films examples={r.actual.examples || []} team={match.them}/>
          </div>}
        </section>}
        {q.champion && <section className="card stack">
          <div className="row"><h2>Ban decision · {q.champion}</h2><span className="muted">Opening pair frequency · 95% Wilson intervals</span></div>
          {compare.loading?"Comparing openings…":compare.error?<span role="alert">{compare.error}</span>:compare.data&&<>
            <div className="grid g2">{compare.data.map((rival,i)=>
              <PairEvidence key={i} pairs={rival.openers} total={rival.games}
                label={(i?"Banned against ":"Left open for ")+match.opponent}
                film={p=><Films examples={p.examples.slice(0,2)} team={match.them}/>}/>
            )}</div>
            <div className="muted">{compare.data.some(d=>d.games<5)?"Thin evidence. Test both lines in scrims. ":""}The intervals describe observed opening pairs. Bans, patches and opponent strength can change together.</div>
          </>}
        </section>}
        {r.games === 0 ?
          <div className="card empty">No games match this selection. Broaden the filters or pick
            another meeting.</div> : <>
            <div className="row"><h2>How to beat {match.opponent}</h2><span className="muted small">Ideas to test in scrims</span><span
              className="spacer"/>
              <SaveAdvice match={match} items={r.advice} scope={[
                match.opponent, q.h2h ? "Head-to-head" : "All rivals", "last " + q.lastN + " series", q.game ? "G" + q.game : "", q.order && q.order + " pick", q.side,
                q.patch && "patch " + q.patch, q.champion && q.champion + " " + q.status, r.target && "before " + r.target.date,
              ].filter(Boolean).join(" · ")}/></div>
            <div className="grid g3">{r.advice.map((a, i) => <section className="card suggestion"
                                                                      key={a.title}>
              <h3>0{i + 1} &nbsp; / &nbsp; {a.title}</h3><b>{a.evidence}</b>{i===0&&r.openers[0]&&<span className="small muted">95% opening frequency interval · {interval(r.openers[0].games,r.games)}</span>}<p>{a.action}</p>
              <Films examples={a.examples.slice(0, 2)} team={match.them}/>
            </section>)}</div>
            {!!r.rotations?.length && <RotationPanel key={JSON.stringify(q)} rows={r.rotations} team={match.opponent}/>}
            <Rankings scout={r} match={match}/>
          </>}
      </>}
  </div>
}
