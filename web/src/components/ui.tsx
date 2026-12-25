import { useEffect, useState, type ReactNode } from "react";
import { mmss, pct, shortDate, zoneName, type Bucket, type FightRow, type Reason } from "../api";

export const TAG_LABELS: Record<string, string> = {
  outnumbered_start: "Outnumbered start",
  late_arrival: "Late arrival",
  carry_caught_first: "Carry caught first",
  ultimates_down: "Ultimates down",
  fought_off_objective: "Fought off objective",
  isolated_carry: "Isolated carry",
  enemy_base: "Inside enemy base",
  objective_conceded: "Objective conceded",
  two_early_deaths: "Two early deaths",
};

export function useLoad<T>(fn: () => Promise<T>, deps: unknown[]): { data?: T; error?: string; loading: boolean } {
  const [state, set] = useState<{ data?: T; error?: string; loading: boolean }>({ loading: true });
  useEffect(() => {
    let live = true;
    set((s) => ({ ...s, loading: true, error: undefined }));
    fn().then((data) => live && set({ data, loading: false }), (e) => live && set({ error: String(e.message || e), loading: false }));
    return () => { live = false; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, deps);
  return state;
}

export function Loader({ state, children }: { state: { error?: string; loading: boolean; data?: unknown }; children: () => ReactNode }) {
  if (state.error) return <div className="err">{state.error}</div>;
  if (state.loading && !state.data) return <div className="loading">Loading…</div>;
  return <>{children()}</>;
}

export function Tags({ tags }: { tags: string[] }) {
  if (!tags?.length) return <span className="faint small">—</span>;
  return <span className="row" style={{ gap: 4 }}>{tags.map((t) => <span key={t} className="chip tag">{TAG_LABELS[t] || t}</span>)}</span>;
}

export function Result({ won }: { won: boolean | null }) {
  if (won === null) return <span className="chip">Even</span>;
  return won ? <span className="chip win">Won</span> : <span className="chip loss">Lost</span>;
}

export function PBar({ p }: { p: number }) {
  return (
    <span className="pcell">
      <span className="pbar" style={{ flex: 1 }}><i style={{ width: pct(p), background: p >= 0.65 ? "var(--accent)" : p <= 0.35 ? "var(--ink-3)" : "color-mix(in srgb, var(--accent) 55%, var(--ink-3))" }} /></span>
      <b>{pct(p)}</b>
    </span>
  );
}

export function FightCard({ f }: { f: FightRow }) {
  return (
    <a className="fcard" href={`#/fight/${f.fight_id}?team=${f.team_id}`}>
      <div className="t">
        <span>{f.team_name} vs {f.opp_name}</span>
        <span style={{ color: f.won ? "var(--win)" : f.won === false ? "var(--loss)" : "var(--ink-2)" }}>{pct(f.p_win)} → {f.won ? "won" : f.won === false ? "lost" : "even"}</span>
      </div>
      <div className="m">{shortDate(f.date)} · G{f.game_no} · {mmss(f.t_start)} · {zoneName(f.zone)} · kills {f.kills_for}–{f.kills_against}</div>
      {f.tags.length > 0 && <div className="tags"><Tags tags={f.tags} /></div>}
    </a>
  );
}

export function Stat({ v, l, tone, hero }: { v: ReactNode; l: ReactNode; tone?: "pos" | "neg"; hero?: boolean }) {
  return (
    <div className={`card stat${hero ? " hero" : ""}`}>
      <div className={`v ${tone || ""}`}>{v}</div>
      <div className="l">{l}</div>
    </div>
  );
}

/** Horizontal bars: team share of fights per bucket against the league. */
export function ShareBars({ buckets, label = zoneName, onPick }: { buckets: Bucket[]; label?: (k: string) => string; onPick?: (k: string) => void }) {
  const max = Math.max(0.01, ...buckets.map((b) => Math.max(b.share, b.league_share)));
  return (
    <div>
      <div className="legend" style={{ marginBottom: 8 }}>
        <span><i style={{ background: "var(--accent)" }} />Team share of fights</span>
        <span><i style={{ background: "var(--ink-3)" }} />League share</span>
        <span>FPAE = wins above expected</span>
      </div>
      <table>
        <tbody>
          {buckets.map((b) => (
            <tr key={b.key} className={onPick ? "click" : ""} onClick={() => onPick?.(b.key)}>
              <td style={{ width: 130, textTransform: "capitalize" }}>{label(b.key)}</td>
              <td>
                <div style={{ position: "relative", height: 18 }}>
                  <div style={{ position: "absolute", top: 2, height: 7, width: `${(b.share / max) * 100}%`, background: "var(--accent)", borderRadius: 3 }} />
                  <div style={{ position: "absolute", top: 11, height: 4, width: `${(b.league_share / max) * 100}%`, background: "var(--ink-3)", borderRadius: 3 }} />
                </div>
              </td>
              <td className="num small" style={{ width: 70 }}>{b.fights} fights</td>
              <td className="num small" style={{ width: 60 }}>{b.fights ? pct(b.win_rate) : "—"}</td>
              <td className="num small" style={{ width: 60, color: b.fpae > 0.5 ? "var(--win)" : b.fpae < -0.5 ? "var(--loss)" : "var(--ink-2)", fontWeight: 600 }}>{b.fights ? (b.fpae >= 0 ? "+" : "") + b.fpae.toFixed(1) : ""}</td>
              <td className="num small" style={{ width: 54 }}>{b.should_win_lost ? <span className="chip loss">{b.should_win_lost}</span> : ""}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** Model contributions as diverging bars (log-odds toward the team). */
export function Contributions({ reasons, teamName, oppName }: { reasons: Reason[]; teamName: string; oppName: string }) {
  const max = Math.max(0.3, ...reasons.map((r) => Math.abs(r.contrib)));
  return (
    <div>
      <div className="row small faint" style={{ justifyContent: "space-between", marginBottom: 6, paddingLeft: 158, paddingRight: 62 }}>
        <span>← favors {oppName}</span><span>favors {teamName} →</span>
      </div>
      {reasons.map((r) => {
        const w = (Math.abs(r.contrib) / max) * 50;
        const pos = r.contrib >= 0;
        return (
          <div key={r.feature} className="contrib" title={`value ${r.value}`}>
            <span>{r.label} <span className="faint small mono">{fmtVal(r)}</span></span>
            <span className="bar"><i style={{ left: pos ? "50%" : `${50 - w}%`, width: `${w}%`, background: pos ? "var(--win)" : "var(--loss)" }} /></span>
            <span className="small mono" style={{ textAlign: "right" }}>{r.contrib >= 0 ? "+" : ""}{r.contrib.toFixed(2)}</span>
          </div>
        );
      })}
      <p className="small faint" style={{ marginBottom: 0 }}>Bars are log-odds contributions relative to an average fight; the largest effects are shown.</p>
    </div>
  );
}

function fmtVal(r: Reason) {
  switch (r.feature) {
    case "nw_diff_k": return `${r.value >= 0 ? "+" : ""}${r.value.toFixed(1)}k`;
    case "minute": return `${r.value.toFixed(0)}m`;
    case "nw_x_minute": return "";
    default: return r.value === 0 || r.value === 1 ? "" : `${r.value >= 0 ? "+" : ""}${r.value.toFixed(1)}`;
  }
}

/** Simple line+bar chart of per-series values. */
export function TrendChart({ points }: { points: { x: string; y: number; bar: number; label: string }[] }) {
  const W = 640, H = 170, pad = 28;
  if (!points.length) return <div className="empty">No series in scope</div>;
  const ys = points.map((p) => p.y);
  const lo = Math.min(-1, ...ys), hi = Math.max(1, ...ys);
  const bmax = Math.max(1, ...points.map((p) => p.bar));
  const xs = (i: number) => pad + (i * (W - pad * 2)) / Math.max(1, points.length - 1);
  const bw = Math.max(3, (W - pad * 2) / points.length - 4);
  let cum = 0;
  const cumPts = points.map((p) => (cum += p.y));
  const clo = Math.min(lo, ...cumPts), chi = Math.max(hi, ...cumPts);
  const cy = (v: number) => pad / 2 + ((chi - v) * (H - pad * 1.5)) / (chi - clo);
  return (
    <svg viewBox={`0 0 ${W} ${H}`} style={{ width: "100%", height: "auto" }}>
      {points.map((p, i) => (
        <rect key={i} x={xs(i) - bw / 2} width={bw} y={H - pad - (p.bar / bmax) * 40} height={(p.bar / bmax) * 40} fill="color-mix(in srgb, var(--loss) 35%, transparent)" rx={2}>
          <title>{p.label}</title>
        </rect>
      ))}
      <line x1={pad} x2={W - pad} y1={cy(0)} y2={cy(0)} stroke="var(--line)" />
      <polyline fill="none" stroke="var(--accent)" strokeWidth={2.5} points={cumPts.map((v, i) => `${xs(i)},${cy(v)}`).join(" ")} />
      {cumPts.map((v, i) => <circle key={i} cx={xs(i)} cy={cy(v)} r={3} fill="var(--accent)"><title>{points[i].label}</title></circle>)}
      <text x={pad} y={H - 6} fontSize={11} fill="var(--ink-3)">{points[0].x}</text>
      <text x={W - pad} y={H - 6} fontSize={11} fill="var(--ink-3)" textAnchor="end">{points[points.length - 1].x}</text>
      <text x={W - pad} y={cy(cumPts[cumPts.length - 1]) - 8} fontSize={12} fill="var(--accent)" textAnchor="end" fontWeight={700}>{cumPts[cumPts.length - 1] >= 0 ? "+" : ""}{cumPts[cumPts.length - 1].toFixed(1)}</text>
    </svg>
  );
}
