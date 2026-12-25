import {DraftAudit} from "./DraftAudit";
import type { Meta } from "../api";

/** Methodology, model quality and the calibration plot. */
export function ModelPage({ meta }: { meta?: Meta }) {
  if (!meta) return <div className="loading">Loading…</div>;
  if(meta.model_version==="demo-v1") return <section className="card stack"><h1>Practice model</h1><p>This demo generates fictional games and uses hand-set weights for gold, time, player proximity and available ultimates. All estimates are illustrative.</p><p>The local GRID build uses a fitted model and shows its held-out evaluation and calibration here.</p></section>;
  const h = meta.holdout;
  if (!h?.model) return <section className="card"><h1>How it works</h1><p>Model metrics are unavailable. Check the model file used to start the API.</p></section>;
  const W = 360, pad = 36;
  const sx = (v: number) => pad + v * (W - pad * 1.5);
  const sy = (v: number) => W - pad - v * (W - pad * 1.5);
  return (
    <>
      <div className="head">
        <div>
          <h1>How it works</h1>
          <p>From GRID event feeds to retrospective win estimates for teamfight review.</p>
        </div>
      </div>
      {import.meta.env.MODE !== "practice" && <div style={{marginBottom:16}}><DraftAudit/></div>}
      {h.temporal&&<section className="card hero-panel stack" style={{marginBottom:16}}>
        <h3>Forward test · {h.temporal.train_series} earlier series to train, {h.temporal.test_series} later series to test</h3>
        <div className="grid g3">
          <div><h2>{h.temporal.model.n.toLocaleString()} later fights</h2>From {h.temporal.cutoff.slice(0,10)} UTC</div>
          <div><h2>{h.temporal.model.log_loss.toFixed(4)} log loss</h2>Gold alone {h.temporal.gold_only.log_loss} · lower is better</div>
          <div><h2>{h.temporal.model.auc} AUC</h2>Gold alone {h.temporal.gold_only.auc} · higher is better</div>
        </div>
        <span className="muted">The location of the first death is known after the fact. Use these estimates for film review.</span>
      </section>}
      <section className="card stack">
        <h2>Review signals</h2>
        <p>{meta.counts.tagged_losses} of {meta.counts.favored_losses} favored teamfight losses have a review tag. A fight can have more than one.</p>
        <div className="row">{Object.entries(meta.tag_labels).map(([tag,label])=><span key={tag} className="chip">{label} · {meta.review_tags?.[tag] ?? 0}</span>)}</div>
        <p className="small muted">A prior pick flags a player still down after dying in the previous 20 seconds when their team starts outnumbered. An epic objective can be lost anywhere during the fight or in the next minute. Check the replay for intentional trades.</p>
      </section>
      <div className="grid g2">
        <div className="card">
          <h3>Pipeline</h3>
          <ol style={{ margin: 0, paddingLeft: 18, display: "flex", flexDirection: "column", gap: 8 }}>
            <li><b>Replay.</b> Each GRID series feed is streamed once; partial states are merged into a live copy of all ten players (position, gold, health, level, ultimate) at every event, about once a second.</li>
            <li><b>Detect fights.</b> Kills within 15 s and 2,500 units of an open fight join it. Participants are killers, assisters, victims and anyone within range. Teamfights have 3+ kills, or 2+ kills with 3+ players per side.</li>
            <li><b>Label.</b> Each side scores its kills plus 1.5 per objective taken within 30 s and 3,000 units after the fight.</li>
            <li><b>Features.</b> Gold, levels and ultimates come from 5 seconds before the first kill. Player counts use the preceding second. The first death anchors the location. Objective proximity uses the earlier positions of nearby players when available.</li>
            <li><b>Model.</b> L2 logistic regression on standardized features, split by series so no series is in both train and test. Every prediction splits into readable per-feature contributions.</li>
            <li><b>Tags.</b> Review signals include two opening deaths within 5 seconds, fighting inside the enemy base, conceding nearby objectives, and an early carry death with no living ally within 1,400 units at the economic snapshot.</li>
          </ol>
        </div>
        <div className="card">
          <h3>Calibration (5-fold, series-grouped, out-of-fold)</h3>
          <svg viewBox={`0 0 ${W} ${W}`} style={{ width: "100%", maxWidth: 420, height: "auto" }}>
            <line x1={sx(0)} y1={sy(0)} x2={sx(1)} y2={sy(1)} stroke="var(--ink-3)" strokeDasharray="4 4" />
            {[0, 0.25, 0.5, 0.75, 1].map((v) => (
              <g key={v} fontSize={10} fill="var(--ink-3)">
                <text x={sx(v)} y={W - pad + 16} textAnchor="middle">{v * 100}%</text>
                <text x={pad - 6} y={sy(v) + 3} textAnchor="end">{v * 100}%</text>
              </g>
            ))}
            <polyline fill="none" stroke="var(--accent)" strokeWidth={2} points={h.calibration.map((b) => `${sx(b.mean_p)},${sy(b.win_rate)}`).join(" ")} />
            {h.calibration.map((b) => <circle key={b.lo} cx={sx(b.mean_p)} cy={sy(b.win_rate)} r={3 + Math.sqrt(b.n) / 8} fill="var(--accent)" opacity={0.8}><title>{`${(b.mean_p * 100).toFixed(0)}% predicted → ${(b.win_rate * 100).toFixed(0)}% observed (n=${b.n})`}</title></circle>)}
            <text x={W / 2} y={W - 4} textAnchor="middle" fontSize={11} fill="var(--ink-2)">predicted win chance</text>
          </svg>
          <p className="small muted" style={{ marginBottom: 0 }}>Largest gap between predicted and observed win rate in any bin with 100+ fights: <b>{(h.max_calibration_gap * 100).toFixed(1)} points</b>.</p>
        </div>
      </div>
      <div className="card" style={{ marginTop: 16 }}>
        <h3>Held-out quality</h3>
        <div style={{overflowX:"auto"}}><table>
          <thead><tr><th>Model</th><th className="num">Log loss ↓</th><th className="num">Brier ↓</th><th className="num">AUC ↑</th><th className="num">Fights</th></tr></thead>
          <tbody>
            <tr><td>Gold lead only (baseline)</td><td className="num">{h.gold_only.log_loss}</td><td className="num">{h.gold_only.brier}</td><td className="num">{h.gold_only.auc}</td><td className="num">{h.gold_only.n}</td></tr>
            <tr><td><b>Full model</b> (20% of series held out)</td><td className="num"><b>{h.model.log_loss}</b></td><td className="num"><b>{h.model.brier}</b></td><td className="num"><b>{h.model.auc}</b></td><td className="num">{h.model.n}</td></tr>
            <tr><td>Full model, 5-fold out-of-fold</td><td className="num">{h.oof.log_loss}</td><td className="num">{h.oof.brier}</td><td className="num">{h.oof.auc}</td><td className="num">{h.oof.n}</td></tr>
          </tbody>
        </table></div>
        <p className="small muted">Trained on {meta.trained_on.fights.toLocaleString()} decided teamfights and skirmishes from {meta.trained_on.series} series. Model version <span className="mono">{meta.model_version}</span>.</p>
        <h3 style={{ marginTop: 16 }}>Limits</h3>
        <ul className="small muted" style={{ margin: 0, paddingLeft: 18 }}>
          <li>Positions exist only at GRID event moments, so replays interpolate between samples.</li>
          <li>Health refreshes only on full states and respawns, so it is shown as context but left out of the model.</li>
          <li>"Players at the fight" is measured one second before the first kill: it captures who showed up, which is partly a decision made during the engage.</li>
          <li>These estimates are for film review only. Thresholds (15 s, 2,500 units, 65%) are starting values; fight boundaries are heuristics, not ground truth.</li>
        </ul>
      </div>
    </>
  );
}
