import { scaleLinear } from "d3-scale";
import { useState } from "react";
import type { Bucket, SeriesPoint } from "../api";
import { pct, signed } from "../api";

/** Horizontal bars: team share vs league share for each bucket, with win rate. */
export function ShareBars({ buckets, metric = "share" }: { buckets: Bucket[]; metric?: "share" | "should_win_lost" }) {
  const rows = buckets.filter((b) => b.fights > 0 || (b.league_share ?? 0) > 0);
  const max =
    metric === "share"
      ? Math.max(0.01, ...rows.map((b) => Math.max(b.share, b.league_share ?? 0)))
      : Math.max(1, ...rows.map((b) => b.should_win_lost));
  const x = scaleLinear().domain([0, max]).range([0, 100]);
  return (
    <div style={{ display: "grid", gap: 7 }}>
      {rows.map((b) => (
        <div key={b.key} style={{ display: "grid", gridTemplateColumns: "130px 1fr 92px", gap: 10, alignItems: "center", fontSize: 13 }}>
          <span className="muted" style={{ whiteSpace: "nowrap", overflow: "hidden", textOverflow: "ellipsis" }}>{b.label}</span>
          <div style={{ position: "relative", height: 16 }}>
            {metric === "share" ? (
              <>
                <div style={{ position: "absolute", left: 0, top: 3, height: 10, width: `${x(b.share)}%`, background: "var(--blue)", borderRadius: 3 }} />
                {b.league_share !== undefined && (
                  <div title={`League ${pct(b.league_share)}`} style={{ position: "absolute", left: `${x(b.league_share)}%`, top: 0, bottom: 0, width: 2, background: "var(--muted)" }} />
                )}
              </>
            ) : (
              <div style={{ position: "absolute", left: 0, top: 3, height: 10, width: `${x(b.should_win_lost)}%`, background: "var(--accent)", borderRadius: 3 }} />
            )}
          </div>
          <span style={{ textAlign: "right", fontVariantNumeric: "tabular-nums" }}>
            {metric === "share" ? (
              <>
                {pct(b.share)} <span className="faint">· {b.fights ? pct(b.win_rate) : "–"} W</span>
              </>
            ) : (
              <>
                {b.should_win_lost} <span className="faint">of {b.fights}</span>
              </>
            )}
          </span>
        </div>
      ))}
    </div>
  );
}

/** Vertical bars by bucket with a league marker. */
export function Columns({ buckets, value, league, fmt }: {
  buckets: Bucket[];
  value: (b: Bucket) => number;
  league?: (b: Bucket) => number | undefined;
  fmt: (v: number) => string;
}) {
  const vals = buckets.flatMap((b) => [value(b), league?.(b) ?? 0]);
  const max = Math.max(0.0001, ...vals);
  const y = scaleLinear().domain([0, max]).range([0, 120]);
  return (
    <div>
      <div style={{ display: "flex", alignItems: "flex-end", gap: 8, height: 150 }}>
        {buckets.map((b) => {
          const lv = league?.(b);
          return (
            <div key={b.key} style={{ flex: 1, display: "flex", flexDirection: "column", alignItems: "center", gap: 4 }}>
              <span style={{ fontSize: 12, fontVariantNumeric: "tabular-nums" }}>{fmt(value(b))}</span>
              <div style={{ position: "relative", width: "70%", height: 120 }}>
                <div style={{ position: "absolute", bottom: 0, left: 0, right: 0, height: y(value(b)), background: "var(--blue)", borderRadius: "4px 4px 0 0" }} />
                {lv !== undefined && (
                  <div title={`League ${fmt(lv)}`} style={{ position: "absolute", left: -4, right: -4, bottom: y(lv), height: 2, background: "var(--text)", opacity: 0.55 }} />
                )}
              </div>
            </div>
          );
        })}
      </div>
      <div style={{ display: "flex", gap: 8, marginTop: 6 }}>
        {buckets.map((b) => (
          <span key={b.key} className="muted" style={{ flex: 1, textAlign: "center", fontSize: 11 }}>{b.label}</span>
        ))}
      </div>
    </div>
  );
}

/** Per-series trend line (fights per game or FPAE). */
export function TrendLine({ points, metric }: { points: SeriesPoint[]; metric: "fights_per_game" | "fpae" }) {
  const [hover, setHover] = useState<number | null>(null);
  if (points.length === 0) return <div className="empty">No series in scope.</div>;
  const W = 600, H = 170, P = 28;
  const vals = points.map((p) => p[metric]);
  const lo = Math.min(0, ...vals), hi = Math.max(1, ...vals);
  const x = scaleLinear().domain([0, Math.max(1, points.length - 1)]).range([P, W - 10]);
  const y = scaleLinear().domain([lo, hi]).nice().range([H - 20, 10]);
  const d = points.map((p, i) => `${i ? "L" : "M"}${x(i)},${y(p[metric])}`).join(" ");
  const h = hover !== null ? points[hover] : null;
  return (
    <div>
      <svg viewBox={`0 0 ${W} ${H}`} style={{ width: "100%", height: "auto" }} onMouseLeave={() => setHover(null)}>
        {y.ticks(4).map((t) => (
          <g key={t}>
            <line x1={P} x2={W - 10} y1={y(t)} y2={y(t)} stroke="#263142" strokeDasharray={t === 0 ? "" : "3 4"} />
            <text x={P - 6} y={y(t) + 4} fontSize="10" fill="#5b6778" textAnchor="end">{t}</text>
          </g>
        ))}
        <path d={d} fill="none" stroke="var(--blue)" strokeWidth="2" />
        {points.map((p, i) => (
          <circle key={p.series_id} cx={x(i)} cy={y(p[metric])} r={hover === i ? 5 : 3}
            fill={metric === "fpae" ? (p.fpae >= 0 ? "var(--good)" : "var(--bad)") : "var(--blue)"}
            onMouseEnter={() => setHover(i)} style={{ cursor: "pointer" }} />
        ))}
      </svg>
      <div className="muted" style={{ fontSize: 12, minHeight: 18 }}>
        {h ? `${h.date} vs ${h.opponent}: ${h.fights} fights in ${h.games} games · ${h.fights_per_game.toFixed(1)}/game · FPAE ${signed(h.fpae)}` : "Hover a series for details."}
      </div>
    </div>
  );
}
