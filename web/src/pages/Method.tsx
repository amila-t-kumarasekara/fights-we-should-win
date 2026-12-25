import { scaleLinear } from "d3-scale";
import type { ModelMetrics } from "../api";
import { useApp } from "../state";

function Reliability({ model, base }: { model?: ModelMetrics; base?: ModelMetrics }) {
  const S = 300, P = 34;
  const x = scaleLinear().domain([0, 1]).range([P, S - 8]);
  const y = scaleLinear().domain([0, 1]).range([S - P, 8]);
  const line = (m?: ModelMetrics) =>
    (m?.calibration ?? []).map((c, i) => `${i ? "L" : "M"}${x(c.mean_p)},${y(c.win_rate)}`).join(" ");
  return (
    <svg viewBox={`0 0 ${S} ${S}`} style={{ width: "100%", maxWidth: 380 }}>
      {[0, 0.25, 0.5, 0.75, 1].map((t) => (
        <g key={t}>
          <line x1={x(0)} x2={x(1)} y1={y(t)} y2={y(t)} stroke="#263142" />
          <text x={P - 6} y={y(t) + 4} fontSize="10" fill="#5b6778" textAnchor="end">{t * 100}%</text>
          <text x={x(t)} y={S - P + 16} fontSize="10" fill="#5b6778" textAnchor="middle">{t * 100}%</text>
        </g>
      ))}
      <line x1={x(0)} y1={y(0)} x2={x(1)} y2={y(1)} stroke="#8b98a9" strokeDasharray="4 4" />
      <path d={line(base)} fill="none" stroke="#c58a2b" strokeWidth="2" />
      <path d={line(model)} fill="none" stroke="var(--blue)" strokeWidth="2.5" />
      {(model?.calibration ?? []).map((c) => <circle key={c.bin} cx={x(c.mean_p)} cy={y(c.win_rate)} r={3.5} fill="var(--blue)" />)}
      <text x={S / 2} y={S - 4} fontSize="11" fill="#8b98a9" textAnchor="middle">Predicted p(blue wins)</text>
    </svg>
  );
}

export default function Method() {
  const { meta } = useApp();
  const m = meta?.model;
  const mt = m?.metrics;
  const cov = m?.tag_coverage;
  const coefs = (m?.features ?? []).map((f, i) => ({ f, label: m?.labels?.[f] ?? f, c: m?.coef?.[i] ?? 0 })).sort((a, b) => Math.abs(b.c) - Math.abs(a.c));
  const maxC = Math.max(0.1, ...coefs.map((c) => Math.abs(c.c)));
  return (
    <>
      <div className="page-head">
        <div>
          <h1>How it works</h1>
          <p>Every number on every screen comes from this pipeline. Thresholds are starting values; they are shown wherever they matter.</p>
        </div>
      </div>
      <div className="grid cols-3">
        <div className="card stat"><div className="l">Series · games</div><div className="v">{m?.series ?? "–"} · {m?.games ?? "–"}</div><div className="d">LCS, LCK, LEC, LTA · 2025–2026 (GRID)</div></div>
        <div className="card stat"><div className="l">Teamfights detected</div><div className="v">{m?.teamfights?.toLocaleString() ?? "–"}</div><div className="d">of {m?.fights?.toLocaleString() ?? "–"} kill clusters (picks and skirmishes kept separately)</div></div>
        <div className="card stat"><div className="l">Model</div><div className="v" style={{ fontSize: 20 }}>{m?.version ?? "–"}</div><div className="d">L2 logistic regression, standardized features{mt ? `, C=${mt.C}` : ""}</div></div>
      </div>
      <div className="grid cols-2" style={{ marginTop: 14 }}>
        <div className="card">
          <h3>Calibration (out-of-fold, grouped by series)</h3>
          {mt?.oof ? (
            <>
              <Reliability model={mt.oof} base={mt.oof_gold_only} />
              <div className="legend"><span><i style={{ background: "var(--blue)" }} />Full model</span><span><i style={{ background: "#c58a2b" }} />Gold only</span><span>dashed = perfect</span></div>
              <table style={{ marginTop: 12 }}>
                <thead><tr><th>Model</th><th className="num">Log loss</th><th className="num">Brier</th><th className="num">AUC</th><th className="num">Max calib. gap</th></tr></thead>
                <tbody>
                  {[mt.oof, mt.oof_gold_only, mt.heldout, mt.heldout_gold_only].filter(Boolean).map((x) => (
                    <tr key={x!.model}>
                      <td>{x!.model.replace("_", " ")}</td>
                      <td className="num">{x!.log_loss.toFixed(4)}</td>
                      <td className="num">{x!.brier.toFixed(4)}</td>
                      <td className="num">{x!.auc.toFixed(3)}</td>
                      <td className="num">{(100 * x!.max_calibration_gap).toFixed(1)} pts</td>
                    </tr>
                  ))}
                </tbody>
              </table>
              <div className="note">
                Gate 2: beats the gold-only baseline {mt.gate2_beats_baseline ? "✓" : "✗"} · calibration within ±5 points per bin {mt.gate2_calibrated ? "✓" : "✗"}. "heldout" is one 20% split by series; "oof" is 5-fold out-of-fold over every series.
              </div>
            </>
          ) : (
            <div className="empty">Train the model (make train) to see calibration.</div>
          )}
        </div>
        <div className="card">
          <h3>What the model weighs</h3>
          <div className="sub">Standardized coefficients (blue's view); longer = more influence per standard deviation</div>
          <div className="contrib">
            {coefs.map((c) => [
              <span key={c.f + "l"}>{c.label}</span>,
              <div key={c.f + "b"} className="bar"><i style={{ left: c.c >= 0 ? "50%" : `${50 - (Math.abs(c.c) / maxC) * 50}%`, width: `${(Math.abs(c.c) / maxC) * 50}%`, background: c.c >= 0 ? "var(--good)" : "var(--bad)" }} /></div>,
              <span key={c.f + "v"} className="mono" style={{ textAlign: "right" }}>{c.c >= 0 ? "+" : ""}{c.c.toFixed(2)}</span>,
            ])}
          </div>
        </div>
      </div>
      <div className="grid cols-2" style={{ marginTop: 14 }}>
        <div className="card">
          <h3>Fight detection</h3>
          <ol className="insights">
            <li>A kill joins an open fight if it happens within 15 s of that fight's last kill and within 2,500 units of its centroid; otherwise it starts a new fight.</li>
            <li>Participants: killers, assisters, victims, plus anyone whose position (≤ 10 s old) is within 2,500 units of the centroid.</li>
            <li>Teamfight = 3+ kills, or 2 kills with 3+ players per side. Smaller events are stored as picks and skirmishes.</li>
            <li>Outcome = kills + 1.5 per objective taken within 30 s after the fight within 3,000 units. Ties are "even" and left out of training.</li>
            <li>Zones are our own schematic polygons (pits, river, jungle quadrants, lanes, bases).</li>
          </ol>
        </div>
        <div className="card">
          <h3>Loss tags and limits</h3>
          <ul className="insights">
            <li><b>Outnumbered start</b>: fewer players near the fight than the enemy at the first kill.</li>
            <li><b>Late arrival</b>: a teammate joined more than 5 s after the first kill.</li>
            <li><b>Carry caught first</b>: the team's highest net-worth player was the fight's first death.</li>
            <li><b>Ultimates down</b>: 2+ fewer ultimates ready.</li>
            <li><b>Fought off objective</b>: ahead by 1,500+ gold with no live epic objective within 3,000 units.</li>
            <li><b>Overextended</b>: ahead by 1,500+ gold, with the team's average pre-fight position about halfway from the river to the enemy base or deeper.</li>
            <li><b>Objective given up</b>: the enemy took a dragon, elder, baron, herald or Atakhan during the fight or within 60 s after it.</li>
            <li><b>Picked before the fight</b>: shown with <i>Outnumbered start</i> when a teammate died in the 20 s before it and was still dead. It explains the outnumbered start.</li>
          </ul>
          {cov && cov.should_win_lost > 0 && (
            <>
              <h3 style={{ marginTop: 14 }}>Tag coverage, all teams</h3>
              <div className="sub">
                {cov.tagged.toLocaleString()} of {cov.should_win_lost.toLocaleString()} should-win lost teamfights ({Math.round(100 * cov.share)}%) have at least one tag. A fight can have several.
              </div>
              <table style={{ marginTop: 8 }}>
                <tbody>
                  {cov.by_tag.map((t) => (
                    <tr key={t.tag}><td>{t.label}</td><td className="num">{t.count.toLocaleString()}</td><td className="num">{Math.round(100 * t.share)}%</td></tr>
                  ))}
                </tbody>
              </table>
            </>
          )}
          <div className="note">
            Limits: GRID reports positions only at event moments, so replays interpolate between them. It reports an ultimate going on cooldown but never coming back, so readiness is estimated from level and a cooldown since the last cast. Health is as last reported by the feed. "Should-win" = pre-fight p(win) ≥ {meta?.should_win_p ?? 0.65} and lost.
          </div>
        </div>
      </div>
    </>
  );
}
