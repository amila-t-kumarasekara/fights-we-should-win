import { api, mmss, pct, shortDate, zoneName, type FightDetail } from "../api";
import { WhatIf } from "../components/WhatIf";
import { Replay } from "../components/Replay";
import { Contributions, Loader, Tags, useLoad } from "../components/ui";

import { Annotation } from "./Playbook";
type Perspective={teamId:string;ourID:string;start?:number};
export function FightPage({id,...view}:Perspective & {id:string}) {
  const st = useLoad(() => api.fight(id), [id]);
  return (
    <Loader state={st}>
      {() => <FightView f={st.data!} {...view} />}
    </Loader>
  );
}

function FightView({ f, teamId,ourID,start }: Perspective & { f: FightDetail }) {
  const asRed = teamId === f.red_id;
  const us = asRed ? { name: f.red_name, side: "red" } : { name: f.blue_name, side: "blue" };
  const them = asRed ? { name: f.blue_name } : { name: f.red_name };
  const p = asRed ? 1 - f.p_win_blue : f.p_win_blue;
  const won = f.outcome === "even" ? null : f.outcome === us.side;
  const reasons = f.all_reasons.map((r) => ({ ...r, contrib: asRed ? -r.contrib : r.contrib, value: asRed && /diff|depth|x_minute/.test(r.feature) ? -r.value : r.value }));
  const ourTags = asRed ? f.tags_red : f.tags_blue;
  const theirTags = asRed ? f.tags_blue : f.tags_red;
  const kf = asRed ? f.kills_against : f.kills_for;
  const ka = asRed ? f.kills_for : f.kills_against;
  const ft = f.features;
  const pid = new Map(f.participants.map((x) => [x.slot, x]));

  const sideRows = (side: "blue" | "red") => f.players.filter((pl) => pl.side === side).map((pl) => {
    const part = pid.get(pl.slot);
    return (
      <tr key={pl.slot} style={{ opacity: part ? 1 : 0.45 }}>
        <td><span className="dot" style={{ background: side === "blue" ? "var(--blue)" : "var(--red)" }} />{pl.name}</td>
        <td className="muted">{pl.champion}</td>
        <td className="num mono">{part ? `${part.kills}/${part.deaths}/${part.assists}` : "—"}</td>
        <td className="num small">{part ? (part.arrival_t > f.t_start + 5 ? <span className="chip tag">+{Math.round(part.arrival_t - f.t_start)}s</span> : part.near_at_start ? "at start" : "early") : "absent"}</td>
        <td className="num small mono">{part ? `${(part.net_worth / 1000).toFixed(1)}k` : ""}</td>
      </tr>
    );
  });

  return (
    <>
      <div className="head">
        <div>
          <div className="small faint"><a href="#/should-win">← Should-win fights</a> · {f.event} · {f.stage} · {shortDate(f.date)} · Game {f.game_no}</div>
          <h1 style={{ marginTop: 6 }}>{us.name} vs {them.name} at {mmss(f.t_start)}</h1>
          <p>{zoneName(f.zone)} · {f.kind} · {Math.round(f.t_end - f.t_start)}s · fight <span className="mono">{f.fight_id}</span></p>
        </div>
        <div className="row">
          <div className="card stat" style={{ padding: "10px 16px" }}>
            <div className="v" style={{ color: p >= 0.65 ? "var(--accent)" : undefined }}>{pct(p)}</div>
            <div className="l">{us.name} retrospective win estimate</div>
          </div>
          <div className="card stat" style={{ padding: "10px 16px" }}>
            <div className={`v ${won ? "pos" : won === false ? "neg" : ""}`}>{won === null ? "Even" : won ? "Won" : "Lost"}</div>
            <div className="l">kills {kf}–{ka}{(asRed ? f.obj_red : f.obj_blue).length ? ` · took ${(asRed ? f.obj_red : f.obj_blue).join(", ")}` : ""}{(asRed ? f.obj_blue : f.obj_red).length ? ` · gave up ${(asRed ? f.obj_blue : f.obj_red).join(", ")}` : ""}</div>
          </div>
        </div>
      </div>

      <div className="card callout" style={{ marginBottom: 16 }}>{f.explanation}
        {f.nearby_deaths>0&&<div className="warn">Check the boundary · {f.nearby_deaths} nearby {f.nearby_deaths===1?'death':'deaths'} outside this cluster within 20 seconds. Review the chase before attributing the outcome.</div>}
      </div>

      <div className="grid g-main">
        <div className="card"><Replay fight={f} start={start} annotation={time=><Annotation fight={f} teamID={asRed?f.red_id:f.blue_id} ourID={ourID} time={time}/>}/></div>
        <div className="stack">
          <div className="card">
            <h3>Why {us.name} were {p >= 0.5 ? "favored" : "the underdog"}</h3>
            <Contributions reasons={reasons} teamName={us.name} oppName={them.name} />
          </div>
          <WhatIf key={f.fight_id+us.side} fight={f} red={asRed}/>
          <div className="card">
            <h3>Loss tags</h3>
            <div className="stack" style={{ gap: 8 }}>
              <div className="row"><span style={{ width: 110 }} className="muted">{us.name}</span><Tags tags={ourTags} /></div>
              <div className="row"><span style={{ width: 110 }} className="muted">{them.name}</span><Tags tags={theirTags} /></div>
            </div>
          </div>
          <div className="card">
            <h3>Setup around the first kill</h3>
            <table>
              <thead><tr><th></th><th className="num">{f.blue_name}</th><th className="num">{f.red_name}</th></tr></thead>
              <tbody>
                <tr><td>Net worth (−5s)</td><td className="num">{(ft.nw_blue / 1000).toFixed(1)}k</td><td className="num">{(ft.nw_red / 1000).toFixed(1)}k</td></tr>
                <tr><td>Alive</td><td className="num">{ft.alive_blue}</td><td className="num">{ft.alive_red}</td></tr>
                <tr><td>At the fight (−1s)</td><td className="num">{ft.near_blue}</td><td className="num">{ft.near_red}</td></tr>
                <tr><td>Ultimates ready</td><td className="num">{ft.ults_blue}</td><td className="num">{ft.ults_red}</td></tr>
                <tr><td>Dragons (lead)</td><td className="num" colSpan={2}>{ft.drake_diff > 0 ? `${f.blue_name} +${ft.drake_diff}` : ft.drake_diff < 0 ? `${f.red_name} +${-ft.drake_diff}` : "even"}</td></tr>
                <tr><td>Towers (lead)</td><td className="num" colSpan={2}>{ft.tower_diff > 0 ? `${f.blue_name} +${ft.tower_diff}` : ft.tower_diff < 0 ? `${f.red_name} +${-ft.tower_diff}` : "even"}</td></tr>
              </tbody>
            </table>
          </div>
        </div>
      </div>

      <div className="card" style={{ marginTop: 16 }}>
        <h3>Players · K/D/A in this fight · arrival</h3>
        <div className="roster">
          <table><tbody>{sideRows("blue")}</tbody></table>
          <table><tbody>{sideRows("red")}</tbody></table>
        </div>
        <p className="small faint" style={{ marginBottom: 0 }}>"+Ns" marks a player who first came within range more than 5 seconds after the first kill. Faded players never joined.</p>
      </div>
    </>
  );
}
