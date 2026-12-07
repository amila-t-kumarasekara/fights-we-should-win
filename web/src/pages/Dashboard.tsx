import { useState } from "react";
import { Link } from "react-router-dom";
import { api, pct, signed } from "../api";
import { ShareBars, TrendLine } from "../components/Charts";
import FightTable from "../components/FightTable";
import { useApp, useAsync } from "../state";

export default function Dashboard() {
  const { teamId, scope } = useApp();
  const { data: p, error, loading } = useAsync(() => (teamId ? api.profile(teamId, scope) : Promise.resolve(null)), [teamId, scope.year, scope.split]);
  const [metric, setMetric] = useState<"fights_per_game" | "fpae">("fights_per_game");

  if (error) return <div className="error">{error}</div>;
  if (loading || !p) return <div className="loading">Loading team…</div>;
  const t = p.team;
  const bl = p.league_baseline;
  const zoneSW = p.by_zone.filter((z) => z.should_win_lost > 0).sort((a, b) => b.should_win_lost - a.should_win_lost);
  const sd = bl.fpae_per_game_sd || 0.2;
  const z = t.fpae_per_game / sd;

  return (
    <>
      <div className="page-head">
        <div>
          <h1>{t.name}</h1>
          <p>
            {t.leagues} · {scope.year ? `${scope.year} season` : "all seasons"} · {t.series} series, {t.games} games, {t.fights} decided teamfights
          </p>
        </div>
        <Link to="/should-win"><button className="primary">See the {t.should_win_lost} should-win fights →</button></Link>
      </div>

      <div className="grid cols-4">
        <div className="card stat hero">
          <div className="l">Should-win fights lost</div>
          <div className="v">{t.should_win_lost}</div>
          <div className="d">of {t.favored} fights where the model gave {t.name} ≥ 65% before the first kill</div>
        </div>
        <div className="card stat">
          <div className="l">Fight performance above expected (FPAE)</div>
          <div className={`v ${t.fpae >= 0 ? "pos" : "neg"}`}>{signed(t.fpae)}</div>
          <div className="d">
            {signed(t.fpae_per_game, 2)} per game · {Math.abs(z) < 0.5 ? "about league average" : z > 0 ? `${z.toFixed(1)} SD above league` : `${(-z).toFixed(1)} SD below league`}
          </div>
        </div>
        <div className="card stat">
          <div className="l">Teamfight win rate</div>
          <div className="v">{pct(t.win_rate)}</div>
          <div className="d">{t.won} won · expected {t.expected_wins.toFixed(1)} from their setups</div>
        </div>
        <div className="card stat">
          <div className="l">Teamfights per game</div>
          <div className="v">{p.fights_per_game.toFixed(1)}</div>
          <div className="d">League {bl.fights_per_game.toFixed(1)} · favored fights won league-wide {pct(bl.favored_win_rate)}</div>
        </div>
      </div>

      <div className="grid cols-3" style={{ marginTop: 14 }}>
        <div className="card span-2">
          <div className="row" style={{ marginBottom: 10 }}>
            <h3 style={{ margin: 0 }}>Trend by series</h3>
            <div className="spacer" />
            <div className="tabs">
              <button className={metric === "fights_per_game" ? "on" : ""} onClick={() => setMetric("fights_per_game")}>Fights per game</button>
              <button className={metric === "fpae" ? "on" : ""} onClick={() => setMetric("fpae")}>FPAE</button>
            </div>
          </div>
          <TrendLine points={p.trend ?? []} metric={metric} />
        </div>
        <div className="card">
          <h3>Why favored fights were lost</h3>
          <div className="sub">Rule-based tags on all lost teamfights</div>
          {(p.loss_tags ?? []).length === 0 ? (
            <div className="empty">No lost fights in scope.</div>
          ) : (
            <div style={{ display: "grid", gap: 8 }}>
              {(p.loss_tags ?? []).map((tg) => (
                <Link key={tg.tag} to={`/should-win?tag=${tg.tag}`} className="row" style={{ justifyContent: "space-between" }}>
                  <span className="chip tag">{tg.label}</span>
                  <span className="muted">{tg.count} · {pct(tg.share)} of losses</span>
                </Link>
              ))}
            </div>
          )}
        </div>
      </div>

      <div className="grid cols-3" style={{ marginTop: 14 }}>
        <div className="card">
          <h3>Should-win losses by zone</h3>
          {zoneSW.length ? <ShareBars buckets={zoneSW} metric="should_win_lost" /> : <div className="empty">None in scope.</div>}
        </div>
        <div className="card span-2">
          <h3>Where {t.name} fights</h3>
          <div className="sub">Share of teamfights by zone (bar) vs league average (tick), with win rate</div>
          <ShareBars buckets={p.by_zone} />
        </div>
      </div>

      <div className="card" style={{ marginTop: 14 }}>
        <div className="row" style={{ marginBottom: 10 }}>
          <h3 style={{ margin: 0 }}>Most-favored fights lost</h3>
          <div className="spacer" />
          <Link to="/should-win" className="muted">All {t.should_win_lost} →</Link>
        </div>
        <FightTable fights={p.top_should_win} />
      </div>
    </>
  );
}
