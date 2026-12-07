import { useEffect, useMemo, useRef, useState } from "react";
import type { FightDetail, PlayerInFight } from "../api";
import { mmss, pct, signed } from "../api";
import MapSchematic, { MAP, sx, sy } from "./MapSchematic";
import { Tags } from "./FightTable";

type Key = { t: number; x: number; y: number };

/** Position keyframes per player: pre-fight snapshot, then every kill they took part in. */
function keyframes(d: FightDetail): Map<string, { p: PlayerInFight; keys: Key[] }> {
  const out = new Map<string, { p: PlayerInFight; keys: Key[] }>();
  const t0 = d.t_start - 5;
  for (const p of d.players) {
    const keys: Key[] = [];
    if (p.pre_x || p.pre_y) keys.push({ t: t0, x: p.pre_x, y: p.pre_y });
    out.set(p.player_id, { p, keys });
  }
  for (const k of d.kills) {
    out.get(k.killer_id)?.keys.push({ t: k.t, x: k.kx, y: k.ky });
    out.get(k.victim_id)?.keys.push({ t: k.t, x: k.vx, y: k.vy });
  }
  for (const v of out.values()) v.keys.sort((a, b) => a.t - b.t);
  return out;
}

function posAt(keys: Key[], t: number): Key | null {
  if (!keys.length) return null;
  if (t <= keys[0].t) return keys[0];
  for (let i = 1; i < keys.length; i++) {
    if (t <= keys[i].t) {
      const a = keys[i - 1], b = keys[i];
      const f = (t - a.t) / Math.max(0.001, b.t - a.t);
      return { t, x: a.x + (b.x - a.x) * f, y: a.y + (b.y - a.y) * f };
    }
  }
  return keys[keys.length - 1];
}

const initials = (s: string) => s.replace(/[^A-Za-z]/g, "").slice(0, 3) || "?";

export interface FightViewProps {
  d: FightDetail;
  side: "blue" | "red";
  hidden?: boolean; // hide names and the result (fan mode before reveal)
  autoplay?: boolean;
  onEnd?: () => void;
}

export default function FightView({ d, side, hidden = false, autoplay = false, onEnd }: FightViewProps) {
  const t0 = d.t_start - 5;
  const t1 = d.t_end + 4;
  const [t, setT] = useState(hidden ? t0 : t0);
  const [playing, setPlaying] = useState(autoplay);
  const [zoom, setZoom] = useState(true);
  const raf = useRef<number | null>(null);
  const kf = useMemo(() => keyframes(d), [d]);

  useEffect(() => {
    setT(t0);
    setPlaying(autoplay);
  }, [d.fight_id, autoplay]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    if (!playing) return;
    let last = performance.now();
    const step = (now: number) => {
      const dt = (now - last) / 1000;
      last = now;
      setT((cur) => {
        const nt = cur + dt * 1.5;
        if (nt >= t1) {
          setPlaying(false);
          onEnd?.();
          return t1;
        }
        return nt;
      });
      raf.current = requestAnimationFrame(step);
    };
    raf.current = requestAnimationFrame(step);
    return () => {
      if (raf.current) cancelAnimationFrame(raf.current);
    };
  }, [playing, t1, onEnd]);

  const name = (s: "blue" | "red") => (hidden ? (s === "blue" ? "Blue team" : "Red team") : d[s].name);
  const pl = (n: string) => (hidden ? "" : n);
  const me = d[side];
  const other = d[side === "blue" ? "red" : "blue"];
  const sign = side === "blue" ? 1 : -1;
  const won = d.outcome === side;

  // Zoomed view box around the fight.
  const span = 4200;
  const vb = zoom
    ? (() => {
        const w = (span / MAP) * 1000;
        const cx = Math.min(1000 - w / 2, Math.max(w / 2, sx(d.cx)));
        const cy = Math.min(1000 - w / 2, Math.max(w / 2, sy(d.cy)));
        return `${cx - w / 2} ${cy - w / 2} ${w} ${w}`;
      })()
    : "0 0 1000 1000";
  const scale = zoom ? span / MAP : 1;
  const r = 15 * scale + 4;

  const deaths = new Map(d.kills.map((k) => [k.victim_id, k.t]));
  const contribs = d.contributions.slice(0, 9);
  const maxLogit = Math.max(0.2, ...contribs.map((c) => Math.abs(c.logit)));

  return (
    <div className="grid cols-2">
      <div className="card">
        <div className="row" style={{ marginBottom: 10 }}>
          <h3 style={{ margin: 0 }}>Replay</h3>
          <div className="spacer" />
          <button onClick={() => setZoom(!zoom)}>{zoom ? "Full map" : "Zoom to fight"}</button>
        </div>
        <div className="map-wrap">
          <svg viewBox={vb} style={{ width: "100%", height: "100%" }}>
            <MapSchematic labels={!zoom} />
            <circle cx={sx(d.cx)} cy={sy(d.cy)} r={(2500 / MAP) * 1000} fill="rgba(245,184,65,0.05)" stroke="rgba(245,184,65,0.35)" strokeDasharray="6 6" strokeWidth={2 * scale + 0.5} />
            {(d.objectives ?? []).filter((o) => o.t <= t).map((o, i) => (
              <g key={i}>
                <rect x={sx(o.x) - r} y={sy(o.y) - r} width={2 * r} height={2 * r} rx={4 * scale + 1} fill={o.side === "blue" ? "var(--blue)" : "var(--red)"} opacity="0.85" />
                <text x={sx(o.x)} y={sy(o.y) + r * 0.35} fontSize={r * 0.9} textAnchor="middle" fill="#fff" fontWeight="700">{o.type.slice(0, 1).toUpperCase()}</text>
              </g>
            ))}
            {d.kills.filter((k) => k.t <= t).map((k) => (
              <g key={k.seq} opacity={t - k.t < 2 ? 1 : 0.55}>
                <line x1={sx(k.kx)} y1={sy(k.ky)} x2={sx(k.vx)} y2={sy(k.vy)} stroke={k.killer_side === "blue" ? "var(--blue)" : "var(--red)"} strokeWidth={3 * scale + 1} strokeDasharray={`${6 * scale + 2} ${4 * scale + 2}`} />
              </g>
            ))}
            {[...kf.values()].map(({ p, keys }) => {
              const pos = posAt(keys, t);
              if (!pos) return null;
              const dead = (deaths.get(p.player_id) ?? Infinity) <= t;
              const col = p.side === "blue" ? "var(--blue)" : "var(--red)";
              return (
                <g key={p.player_id} transform={`translate(${sx(pos.x)},${sy(pos.y)})`} opacity={dead ? 0.55 : 1}>
                  <circle r={r} fill={dead ? "#0d1117" : col} stroke={col} strokeWidth={2 * scale + 0.6} />
                  {dead ? (
                    <path d={`M${-r * 0.55},${-r * 0.55} L${r * 0.55},${r * 0.55} M${r * 0.55},${-r * 0.55} L${-r * 0.55},${r * 0.55}`} stroke={col} strokeWidth={2.4 * scale + 0.8} />
                  ) : (
                    <text y={r * 0.33} fontSize={r * 0.85} textAnchor="middle" fill="#fff" fontWeight="700">{initials(p.champion)}</text>
                  )}
                  {p.ult_ready && !dead && <circle cx={r * 0.8} cy={-r * 0.8} r={r * 0.3} fill="var(--accent)" />}
                </g>
              );
            })}
          </svg>
        </div>
        <div className="timeline" style={{ marginTop: 10 }}>
          <button onClick={() => (t >= t1 ? (setT(t0), setPlaying(true)) : setPlaying(!playing))}>{playing ? "Pause" : t >= t1 ? "Replay" : "Play"}</button>
          <input type="range" min={t0} max={t1} step={0.1} value={t} onChange={(e) => { setPlaying(false); setT(Number(e.target.value)); }} aria-label="Fight time" />
          <span className="mono">{mmss(t)}</span>
        </div>
        <div className="legend">
          <span><i style={{ background: "var(--blue)" }} />{name("blue")}</span>
          <span><i style={{ background: "var(--red)" }} />{name("red")}</span>
          <span><i style={{ background: "var(--accent)" }} />ult ready (est.)</span>
          <span>dashed ring = 2,500-unit fight radius</span>
        </div>
        <div className="note">Positions exist only at event moments in the GRID feed; movement between them is interpolated.</div>
      </div>

      <div className="grid" style={{ alignContent: "start" }}>
        <div className="card">
          <h3>Before the first kill</h3>
          {hidden ? (
            <div className="muted">The model's call and its reasons are revealed after you pick a side.</div>
          ) : (
          <>
          <div className="row" style={{ alignItems: "stretch", marginBottom: 12 }}>
            {(["blue", "red"] as const).map((s) => (
              <div key={s} style={{ flex: 1, padding: 10, borderRadius: 8, background: s === "blue" ? "var(--blue-soft)" : "var(--red-soft)" }}>
                <div style={{ fontWeight: 650 }}>{name(s)}</div>
                <div style={{ fontSize: 26, fontWeight: 700 }}>{pct(d[s].p_win)}</div>
                <div className="muted" style={{ fontSize: 12 }}>pre-fight win chance</div>
              </div>
            ))}
          </div>
          <h3 style={{ marginTop: 6 }}>Why the model {d[side].p_win >= 0.5 ? "favored" : "doubted"} {name(side)}</h3>
          <div className="contrib">
            {contribs.map((c) => {
              const v = c.logit * sign;
              const w = (Math.abs(v) / maxLogit) * 50;
              return [
                <span key={c.feature + "l"} title={c.feature}>{c.label}</span>,
                <div key={c.feature + "b"} className="bar">
                  <i style={{ left: v >= 0 ? "50%" : `${50 - w}%`, width: `${w}%`, background: v >= 0 ? "var(--good)" : "var(--bad)" }} />
                </div>,
                <span key={c.feature + "v"} className="mono" style={{ textAlign: "right" }}>{fmtFeature(c.feature, c.value * (isDiff(c.feature) ? sign : 1))}</span>,
              ];
            })}
          </div>
          <div className="note">Bars are each feature's push on the log-odds for {name(side)} (green helps, red hurts); values are from {name(side)}'s side.</div>
          </>
          )}
        </div>

        <div className="card">
          <div className="row">
            <h3 style={{ margin: 0 }}>Outcome</h3>
            <div className="spacer" />
            {!hidden && <span className={`chip ${won ? "won" : d.outcome === "even" ? "" : "lost"}`}>{d.outcome === "even" ? "even" : won ? `${name(side)} won` : `${name(side)} lost`}</span>}
          </div>
          {!hidden && (
            <>
              <dl className="kv" style={{ marginTop: 10 }}>
                <dt>Score</dt>
                <dd>{name("blue")} {d.blue.kills} kills{d.blue.objectives ? ` + ${d.blue.objectives}` : ""} · {name("red")} {d.red.kills} kills{d.red.objectives ? ` + ${d.red.objectives}` : ""}</dd>
                <dt>Likely reason</dt>
                <dd>{d.outcome !== side && d.outcome !== "even" ? <Tags labels={me.tag_labels} /> : <Tags labels={other.tag_labels} />}</dd>
              </dl>
              <div className="feed" style={{ marginTop: 12 }}>
                {d.kills.map((k) => (
                  <div key={k.seq} className={`k ${k.t <= t ? "on" : ""}`}>
                    <span className="mono muted">{mmss(k.t)}</span>
                    <span>
                      <b style={{ color: k.killer_side === "blue" ? "var(--blue)" : "var(--red)" }}>{k.killer_champion || "Execution"}</b>
                      {pl(k.killer) && <span className="muted"> ({k.killer})</span>} killed{" "}
                      <b style={{ color: k.victim_side === "blue" ? "var(--blue)" : "var(--red)" }}>{k.victim_champion}</b>
                      {pl(k.victim) && <span className="muted"> ({k.victim})</span>}
                      {!hidden && k.assists.length > 0 && <span className="faint"> · +{k.assists.join(", ")}</span>}
                    </span>
                  </div>
                ))}
              </div>
            </>
          )}
          {hidden && <div className="muted" style={{ marginTop: 8 }}>Hidden until you call it.</div>}
        </div>
      </div>

      <div className="card span-2">
        <h3>Players</h3>
        <div style={{ overflowX: "auto" }}>
          <table>
            <thead>
              <tr>
                <th>Side</th><th>Champion</th>{!hidden && <th>Player</th>}<th className="num">Net worth</th><th className="num">Level</th>
                <th>Ult (est.)</th><th className="num">HP</th><th>At start</th><th className="num">Joined</th><th>Died</th>
              </tr>
            </thead>
            <tbody>
              {d.players.map((p) => (
                <tr key={p.player_id}>
                  <td><span className={`chip ${p.side}`}>{p.side}</span></td>
                  <td>{p.champion}</td>
                  {!hidden && <td className="muted">{p.name}</td>}
                  <td className="num">{(p.net_worth / 1000).toFixed(1)}k</td>
                  <td className="num">{p.level}</td>
                  <td>{p.ult_ready ? "ready" : <span className="faint">down</span>}</td>
                  <td className="num">{p.hp_pct >= 0 ? pct(p.hp_pct) : "–"}</td>
                  <td>{p.near_at_start ? "in range" : <span className="faint">away</span>}</td>
                  <td className="num">{signed(p.joined_t - d.t_start)}s</td>
                  <td>{!hidden && p.died ? mmss(p.died_t) : !hidden ? <span className="faint">—</span> : "?"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <div className="note">
          Fight = kills within {d.thresholds.join_gap_s}s and {d.thresholds.join_radius} units of each other; features are read {d.thresholds.pre_fight_s}s before the first kill; "late arrival" = joined more than {d.thresholds.late_arrival_s}s after it. Model {d.model_version}.
        </div>
      </div>
    </div>
  );
}

const isDiff = (f: string) => f.endsWith("_diff") || f.endsWith("_diff_k") || f === "nw_ratio";

function fmtFeature(f: string, v: number): string {
  if (f === "nw_diff_k") return `${signed(v)}k`;
  if (f === "nw_ratio") return signed(v * 100) + "%";
  if (f === "game_minute") return `${v.toFixed(1)}m`;
  if (f === "hp_diff") return signed(v * 100, 0) + "%";
  if (isDiff(f)) return signed(v, f === "level_diff" ? 1 : 0);
  if (f.startsWith("obj_") || f.startsWith("zone_") || f.startsWith("soul_")) return v ? "yes" : "no";
  return v.toFixed(1);
}
