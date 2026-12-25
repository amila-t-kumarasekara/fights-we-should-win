import { useSearchParams } from "react-router-dom";
import { api } from "../api";
import FightTable from "../components/FightTable";
import { useApp, useAsync } from "../state";

const ZONES: [string, string][] = [
  ["", "Any zone"],
  ["dragon_pit,bot_river", "Around Dragon"],
  ["baron_pit,top_river", "Around Baron"],
  ["dragon_pit", "Dragon pit"],
  ["baron_pit", "Baron pit"],
  ["top_lane", "Top lane"],
  ["mid_lane", "Mid lane"],
  ["bot_lane", "Bot lane"],
  ["blue_jungle_top,blue_jungle_bot,red_jungle_top,red_jungle_bot", "Jungle"],
  ["blue_base,red_base", "Bases"],
];

const TAGS: [string, string][] = [
  ["", "Any reason"],
  ["outnumbered_start", "Outnumbered start"],
  ["late_arrival", "Late arrival"],
  ["carry_caught_first", "Carry caught first"],
  ["ults_down", "Ultimates down"],
  ["fought_off_objective", "Fought off objective"],
  ["overextended", "Overextended"],
  ["objective_given_up", "Objective given up"],
  ["picked_before", "Picked before the fight"],
];

const MINUTES: [string, string][] = [
  ["", "Any time"],
  ["0-15", "0–15 min"],
  ["15-25", "15–25 min"],
  ["25-999", "25+ min"],
];

const MODES: [string, string][] = [
  ["should", "Should-win, lost"],
  ["lost", "All lost"],
  ["won-underdog", "Won as underdog"],
  ["all", "All fights"],
];

export default function ShouldWin() {
  const { teamId, teamName, scope, teams, meta } = useApp();
  const [sp, setSp] = useSearchParams();
  const zone = sp.get("zone") ?? "";
  const tag = sp.get("tag") ?? "";
  const minutes = sp.get("min") ?? "";
  const vs = sp.get("vs") ?? "";
  const mode = sp.get("mode") ?? "should";
  const minP = Number(sp.get("minP") ?? (meta?.should_win_p ?? 0.65));
  const set = (k: string, v: string) => {
    const n = new URLSearchParams(sp);
    if (v) n.set(k, v);
    else n.delete(k);
    setSp(n, { replace: true });
  };
  const [lo, hi] = minutes ? minutes.split("-").map(Number) : [0, 0];

  const filter: Record<string, string | number | boolean | undefined> = {
    zone, tag, vs, minMinute: lo, maxMinute: hi === 999 ? 0 : hi, limit: 300,
  };
  if (mode === "should") Object.assign(filter, { outcome: "lost", minP });
  if (mode === "lost") Object.assign(filter, { outcome: "lost", sort: "p_desc" });
  if (mode === "won-underdog") Object.assign(filter, { outcome: "won", maxP: 0.35, sort: "p_asc" });
  if (mode === "all") Object.assign(filter, { sort: "date_desc" });

  const { data, error, loading } = useAsync(
    () => (teamId ? api.fights(teamId, scope, filter) : Promise.resolve(null)),
    [teamId, scope.year, scope.split, zone, tag, minutes, vs, mode, minP],
  );

  return (
    <>
      <div className="page-head">
        <div>
          <h1>{mode === "should" ? `Fights ${teamName} should have won` : `${teamName} fights`}</h1>
          <p>
            {mode === "should"
              ? `Teamfights where ${teamName}'s pre-fight win chance was at least ${Math.round(minP * 100)}% and they lost, most favored first. Click a fight to replay it.`
              : "Teamfights from your team's point of view. Click a fight to replay it."}
          </p>
        </div>
      </div>
      <div className="card" style={{ marginBottom: 14 }}>
        <div className="row">
          <select value={mode} onChange={(e) => set("mode", e.target.value)} aria-label="Which fights">
            {MODES.map(([v, l]) => <option key={v} value={v}>{l}</option>)}
          </select>
          {mode === "should" && (
            <label className="row muted" style={{ gap: 6 }}>
              p(win) ≥
              <input type="range" min={0.5} max={0.95} step={0.05} value={minP} onChange={(e) => set("minP", e.target.value)} />
              <b style={{ color: "var(--text)", width: 36 }}>{Math.round(minP * 100)}%</b>
            </label>
          )}
          <select value={zone} onChange={(e) => set("zone", e.target.value)} aria-label="Zone">
            {ZONES.map(([v, l]) => <option key={v} value={v}>{l}</option>)}
          </select>
          <select value={tag} onChange={(e) => set("tag", e.target.value)} aria-label="Loss reason">
            {TAGS.map(([v, l]) => <option key={v} value={v}>{l}</option>)}
          </select>
          <select value={minutes} onChange={(e) => set("min", e.target.value)} aria-label="Game time">
            {MINUTES.map(([v, l]) => <option key={v} value={v}>{l}</option>)}
          </select>
          <select value={vs} onChange={(e) => set("vs", e.target.value)} aria-label="Opponent">
            <option value="">Any opponent</option>
            {teams.filter((t) => t.team_id !== teamId).map((t) => <option key={t.team_id} value={t.team_id}>{t.name}</option>)}
          </select>
          <div className="spacer" />
          <span className="muted">{data ? `${data.total} fights` : ""}</span>
        </div>
      </div>
      <div className="card">
        {error && <div className="error">{error}</div>}
        {loading && <div className="loading">Loading fights…</div>}
        {data && <FightTable fights={data.fights} />}
      </div>
    </>
  );
}
