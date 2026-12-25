import { useState } from "react";
import { api, mmss, shortDate, zoneName } from "../api";
import type { Ctx } from "../App";
import { Loader, PBar, Result, Tags, TAG_LABELS, useLoad } from "../components/ui";
import { scopeLabel } from "./Dashboard";

const ZONES = ["baron_pit", "dragon_pit", "river", "top_lane", "mid_lane", "bot_lane", "blue_top_jungle", "blue_bot_jungle", "red_top_jungle", "red_bot_jungle", "blue_base", "red_base"];

export function ShouldWin({ ctx }: { ctx: Ctx }) {
  const team = ctx.team!;
  const params = new URLSearchParams(location.hash.split("?")[1] || "");
  const [zone, setZone] = useState(params.get("zone") || "");
  const [tag, setTag] = useState(params.get("tag") || "");
  const [mode, setMode] = useState<"should" | "all-lost" | "steals">("should");
  const [opp, setOpp] = useState("");

  const filter = mode === "should" ? { shouldWin: true } : mode === "all-lost" ? { outcome: "lost" } : { outcome: "won", maxP: 0.35 };
  const st = useLoad(
    () => api.fights(team.team_id, { ...ctx.scope, ...filter, zone, tag, opp, limit: 300 })
      .then((rows) => (mode === "steals" ? [...rows].reverse() : rows)),
    [team.team_id, JSON.stringify(ctx.scope), zone, tag, mode, opp],
  );
  const opponents = ctx.teams.filter((t) => t.team_id !== team.team_id && t.leagues.some((l) => team.leagues.includes(l)));

  return (
    <>
      <div className="head">
        <div>
          <h1>{mode === "should" ? "Fights we should have won" : mode === "steals" ? "Fights we stole" : "Every lost fight"}</h1>
          <p>{team.name} {scopeLabel(ctx)}. {mode === "should" ? "Favored at 65% or more by the review model, then lost." : mode === "steals" ? "Won as an underdog (35% or less)." : "Sorted by how favored the team was."}</p>
        </div>
      </div>
      <div className="card" style={{ marginBottom: 16 }}>
        <div className="row">
          <select value={mode} onChange={(e) => setMode(e.target.value as typeof mode)}>
            <option value="should">Should-win losses</option>
            <option value="all-lost">All lost fights</option>
            <option value="steals">Underdog wins</option>
          </select>
          <select value={zone} onChange={(e) => setZone(e.target.value)}>
            <option value="">All zones</option>
            {ZONES.map((z) => <option key={z} value={z}>{zoneName(z)}</option>)}
          </select>
          <select value={tag} onChange={(e) => setTag(e.target.value)}>
            <option value="">Any loss tag</option>
            {Object.entries(TAG_LABELS).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
          </select>
          <select value={opp} onChange={(e) => setOpp(e.target.value)}>
            <option value="">Any opponent</option>
            {opponents.map((t) => <option key={t.team_id} value={t.team_id}>{t.name}</option>)}
          </select>
          <span className="spacer" />
          {st.data && <span className="muted">{st.data.length} fights</span>}
        </div>
      </div>
      <Loader state={st}>
        {() => st.data!.length === 0 ? <div className="card empty">No fights match these filters.</div> : (
          <div className="card flush">
            <table>
              <thead>
                <tr><th>Date</th><th>Opponent</th><th>Game time</th><th>Zone</th><th style={{ width: 150 }}>Win estimate</th><th>Result</th><th>Kills</th><th>Why favored</th><th>Loss tags</th></tr>
              </thead>
              <tbody>
                {st.data!.map((f) => (
                  <tr key={f.fight_id} className="click" onClick={() => (location.hash = `#/fight/${f.fight_id}?team=${f.team_id}`)}>
                    <td className="small">{shortDate(f.date)}<div className="faint">{f.stage} · G{f.game_no}</div></td>
                    <td>{f.opp_name}<div className="small faint">{f.side} side{f.game_won ? " · won game" : " · lost game"}</div></td>
                    <td className="mono">{mmss(f.t_start)}</td>
                    <td style={{ textTransform: "capitalize" }}>{zoneName(f.zone)}</td>
                    <td><PBar p={f.p_win} /></td>
                    <td><Result won={f.won} /></td>
                    <td className="mono">{f.kills_for}–{f.kills_against}</td>
                    <td className="small muted">{(f.reasons || []).filter((r) => r.contrib > 0.1).slice(0, 2).map((r) => r.label).join(", ") || "—"}</td>
                    <td><Tags tags={f.tags} /></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Loader>
    </>
  );
}
