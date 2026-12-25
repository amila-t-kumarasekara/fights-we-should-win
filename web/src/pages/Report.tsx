import { useNavigate, useSearchParams } from "react-router-dom";
import { api, pct, signed } from "../api";
import { Columns, ShareBars } from "../components/Charts";
import FightTable from "../components/FightTable";
import MapSchematic, { sx, sy } from "../components/MapSchematic";
import { useApp, useAsync } from "../state";

export default function Report() {
  const { teamId, teamName, teams } = useApp();
  const nav = useNavigate();
  const [sp, setSp] = useSearchParams();
  const opponents = teams.filter((t) => t.team_id !== teamId);
  const oppId = sp.get("opp") ?? opponents.find((t) => t.name.includes("Liquid"))?.team_id ?? opponents[0]?.team_id ?? "";
  const lastN = Number(sp.get("lastN") ?? 10);
  const set = (k: string, v: string) => {
    const n = new URLSearchParams(sp);
    n.set(k, v);
    setSp(n, { replace: true });
  };
  const { data: r, error, loading } = useAsync(
    () => (oppId ? api.report(oppId, teamId, { last_n: lastN }) : Promise.resolve(null)),
    [oppId, teamId, lastN],
  );

  return (
    <>
      <div className="page-head">
        <div>
          <h1>Opponent report</h1>
          <p>Where and when they fight, and how they convert their setups. Last {lastN} series; league baselines from the same league.</p>
          {r && (
            <p className="print-only">
              {r.opponent.team.name} · prepared for {teamName} · {new Date().toISOString().slice(0, 10)} · fights-we-should-win
            </p>
          )}
        </div>
        <div className="row no-print">
          <select value={oppId} onChange={(e) => set("opp", e.target.value)} aria-label="Opponent">
            {opponents.map((t) => <option key={t.team_id} value={t.team_id}>{t.name}</option>)}
          </select>
          <select value={String(lastN)} onChange={(e) => set("lastN", e.target.value)} aria-label="Series window">
            {[5, 10, 20, 50].map((n) => <option key={n} value={n}>Last {n} series</option>)}
          </select>
          <button onClick={() => window.print()}>Print brief</button>
        </div>
      </div>
      {error && <div className="error">{error}</div>}
      {(loading || !r) && !error && <div className="loading">Building report…</div>}
      {r && (
        <>
          <div className="grid cols-4">
            <div className="card stat">
              <div className="l">{r.opponent.team.name} FPAE</div>
              <div className={`v ${r.opponent.team.fpae >= 0 ? "pos" : "neg"}`}>{signed(r.opponent.team.fpae)}</div>
              <div className="d">{signed(r.opponent.team.fpae_per_game, 2)} per game · rank {r.fpae_rank || "–"} of {r.league_teams} in {r.opponent.team.leagues}</div>
            </div>
            <div className="card stat">
              <div className="l">Teamfight win rate</div>
              <div className="v">{pct(r.opponent.team.win_rate)}</div>
              <div className="d">{r.opponent.team.fights} fights · expected {pct(r.opponent.team.fights ? r.opponent.team.expected_wins / r.opponent.team.fights : 0)}</div>
            </div>
            <div className="card stat">
              <div className="l">Teamfights per game</div>
              <div className="v">{r.opponent.fights_per_game.toFixed(1)}</div>
              <div className="d">League {r.opponent.league_baseline.fights_per_game.toFixed(1)}</div>
            </div>
            <div className="card stat">
              <div className="l">Head-to-head vs {teamName}</div>
              {r.head_to_head && r.head_to_head.fights > 0 ? (
                <>
                  <div className="v">{r.head_to_head.our_wins}–{r.head_to_head.fights - r.head_to_head.our_wins}</div>
                  <div className="d">our fights won over {r.head_to_head.series} series · our FPAE {signed(r.head_to_head.our_fpae)}</div>
                </>
              ) : (
                <div className="d" style={{ marginTop: 10 }}>No teamfights between these teams in the data.</div>
              )}
            </div>
          </div>

          <div className="grid cols-3" style={{ marginTop: 14 }}>
            <div className="card">
              <h3>Key takeaways</h3>
              {(r.insights ?? []).length ? (
                <ul className="insights">{(r.insights ?? []).map((s) => <li key={s}>{s}</li>)}</ul>
              ) : (
                <div className="empty">Not enough fights for insights.</div>
              )}
              {(r.opponent.picks ?? []).length > 0 && (
                <>
                  <h3 style={{ marginTop: 18 }}>Most picked</h3>
                  <div className="chips">
                    {(r.opponent.picks ?? []).map((p) => (
                      <span key={p.champion} className="chip">{p.champion} <span className="faint">{p.games} · {pct(p.win_rate)}</span></span>
                    ))}
                  </div>
                </>
              )}
            </div>
            <div className="card">
              <h3>Where they fight</h3>
              <div className="map-wrap">
                <MapSchematic>
                  {(r.opponent.heat ?? []).map((h) => (
                    <circle key={h.fight_id} cx={sx(h.x)} cy={sy(h.y)} r={9} style={{ cursor: "pointer" }}
                      fill={h.result === "won" ? "rgba(60,207,145,0.55)" : h.result === "lost" ? "rgba(255,107,107,0.55)" : "rgba(139,152,169,0.5)"}
                      stroke={h.result === "lost" && h.p_win >= 0.65 ? "var(--accent)" : "none"} strokeWidth={3}
                      onClick={() => nav(`/fights/${h.fight_id}`)}>
                      <title>{`${h.fight_id}: ${h.result}, p(win) ${pct(h.p_win)}`}</title>
                    </circle>
                  ))}
                </MapSchematic>
              </div>
              <div className="legend">
                <span><i style={{ background: "var(--good)" }} />won</span>
                <span><i style={{ background: "var(--bad)" }} />lost</span>
                <span><i style={{ border: "2px solid var(--accent)" }} />lost while favored</span>
              </div>
            </div>
            <div className="card">
              <h3>Zones vs league</h3>
              <ShareBars buckets={r.opponent.by_zone} />
            </div>
          </div>

          <div className="grid cols-2" style={{ marginTop: 14 }}>
            <div className="card">
              <h3>When they fight</h3>
              <div className="sub">Share of teamfights by game minute (bars) vs league (line)</div>
              <Columns buckets={r.opponent.by_minute} value={(b) => b.share} league={(b) => b.league_share} fmt={(v) => pct(v)} />
            </div>
            <div className="card">
              <h3>Win rate by gold state</h3>
              <div className="sub">Fight win rate (bars) vs league (line)</div>
              <Columns buckets={r.opponent.by_gold_state} value={(b) => b.win_rate} league={(b) => b.league_win_rate} fmt={(v) => pct(v)} />
            </div>
          </div>

          {r.head_to_head && (r.head_to_head.recent ?? []).length > 0 && (
            <div className="card" style={{ marginTop: 14 }}>
              <h3>Recent fights: {teamName} vs {r.opponent.team.name}</h3>
              <FightTable fights={r.head_to_head.recent ?? []} />
            </div>
          )}
          <div className="card" style={{ marginTop: 14 }}>
            <h3>{r.opponent.team.name}'s should-win fights lost</h3>
            <FightTable fights={r.opponent.top_should_win} />
          </div>
        </>
      )}
    </>
  );
}
