import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { mmss, type FightDetail, type FramePlayer } from "../api";
import { RiftMap, px, py } from "./RiftMap";

const abbr = (s: string) => (s || "?").replace(/[^A-Za-z]/g, "").slice(0, 3);

interface Props {
  fight: FightDetail;
  anonymous?: boolean; // fan mode: hide team and player names
  freezeAtStart?: boolean; // fan mode: show only the setup until revealed
  autoPlay?: boolean;
  start?: number;
  annotation?: (time:number)=>ReactNode;
}

/**
 * Animated replay on the schematic map. Positions exist only at GRID event
 * moments (about once a second during fights), so movement is linearly
 * interpolated between samples.
 */
export function Replay({ fight, anonymous, freezeAtStart, autoPlay, start, annotation }: Props) {
  const frames = fight.frames || [];
  const t0 = frames.length ? frames[0].t : fight.t_start - 15;
  const t1 = frames.length ? frames[frames.length - 1].t : fight.t_end + 5;
  const startT = Math.min(t1, Math.max(t0, start ?? fight.t_start - 5));
  const [t, setT] = useState(startT);
  const [playing, setPlaying] = useState(!!autoPlay);
  const raf = useRef<number>();
  const last = useRef<number>();

  useEffect(() => { setT(startT); setPlaying(!!autoPlay); }, [fight.fight_id,startT,autoPlay]);

  useEffect(() => {
    if (!playing || freezeAtStart) return;
    const step = (now: number) => {
      if (last.current !== undefined) {
        const dt = ((now - last.current) / 1000) * 2; // 2x speed
        setT((cur) => {
          const nt = cur + dt;
          if (nt >= t1) { setPlaying(false); return t1; }
          return nt;
        });
      }
      last.current = now;
      raf.current = requestAnimationFrame(step);
    };
    raf.current = requestAnimationFrame(step);
    return () => { if (raf.current) cancelAnimationFrame(raf.current); last.current = undefined; };
  }, [playing, t1, freezeAtStart]);

  const shownT = freezeAtStart ? startT : t;
  const positions = useMemo(() => interpolate(frames, shownT), [frames, shownT]);
  const kills = fight.kills.filter((k) => k.t <= shownT);
  const deadAt = new Set(kills.map((k) => k.victim));
  const playerBy = new Map(fight.players.map((p) => [p.slot, p]));
  const fx = fight.x, fy = fight.y;

  return (
    <div>
      <div className="mapwrap">
        <RiftMap>
          {/* fight radius */}
          <circle cx={px(fx)} cy={py(fy)} r={(2500 / 15000) * 1000} fill="none" stroke="var(--warn)" strokeWidth={2} strokeDasharray="6 6" opacity={0.7} />
          {/* objectives taken around the fight */}
          {(fight.objectives || []).filter((o) => o.t <= shownT && o.x).map((o, i) => (
            <g key={i} transform={`translate(${px(o.x)},${py(o.y)})`}>
              <rect x={-12} y={-12} width={24} height={24} rx={5} transform="rotate(45)" fill={o.side === "blue" ? "var(--blue)" : o.side === "red" ? "var(--red)" : "var(--ink-3)"} opacity={0.85} />
              <text y={4} textAnchor="middle" fontSize={11} fill="#fff" fontWeight={700}>{o.type.slice(0, 2).toUpperCase()}</text>
            </g>
          ))}
          {/* kill lines */}
          {kills.map((k, i) => (
            <g key={i} opacity={0.9}>
              {k.killer >= 0 && <line x1={px(k.kx)} y1={py(k.ky)} x2={px(k.vx)} y2={py(k.vy)} stroke={k.victim < 5 ? "var(--red)" : "var(--blue)"} strokeWidth={2} strokeDasharray="3 3" />}
              <g transform={`translate(${px(k.vx)},${py(k.vy)})`} stroke={k.victim < 5 ? "var(--blue)" : "var(--red)"} strokeWidth={4} strokeLinecap="round">
                <line x1={-9} y1={-9} x2={9} y2={9} /><line x1={-9} y1={9} x2={9} y2={-9} />
              </g>
            </g>
          ))}
          {/* players */}
          {positions.map((p) => {
            const info = playerBy.get(p.s);
            const blue = p.s < 5;
            const dead = !p.a || deadAt.has(p.s);
            return (
              <g key={p.s} transform={`translate(${px(p.x)},${py(p.y)})`} opacity={dead ? 0.3 : 1} style={{ transition: "opacity .3s" }}>
                <circle r={19} fill={blue ? "var(--blue)" : "var(--red)"} stroke={p.u && !dead ? "#fbbf24" : "var(--panel)"} strokeWidth={p.u && !dead ? 4 : 2} />
                <text y={5} textAnchor="middle" fontSize={13} fontWeight={700} fill="#fff">{abbr(info?.champion || "")}</text>
                <title>{anonymous ? info?.champion : `${info?.name} (${info?.champion})`}{p.u ? " · ult ready" : ""} · {Math.round(p.nw)} gold</title>
              </g>
            );
          })}
        </RiftMap>
      </div>
      {!freezeAtStart && (
        <>
          <div className="controls">
            <button className="btn" onClick={() => { if (t >= t1) setT(startT); setPlaying(!playing); }}>{playing ? "Pause" : t >= t1 ? "Replay" : "Play"}</button>
            <input aria-label="Replay time" type="range" min={t0} max={t1} step={0.1} value={t} onChange={(e) => { setPlaying(false); setT(+e.target.value); }} />
            <span className="mono small" style={{ width: 48 }}>{mmss(t)}</span>
          </div>
          <div className="timeline">
            {fight.kills.map((k, i) => (
              <span key={i} className="k" title={`${mmss(k.t)} ${playerBy.get(k.victim)?.champion} died`}
                style={{ left: `${((k.t - t0) / Math.max(1, t1 - t0)) * 100}%`, background: k.victim < 5 ? "var(--blue)" : "var(--red)" }} />
            ))}
          </div>
        </>
      )}
      {annotation?.(shownT)}
      <div className="legend">
        <span><i style={{ background: "var(--blue)", borderRadius: 9 }} />{anonymous ? "Blue" : fight.blue_name}</span>
        <span><i style={{ background: "var(--red)", borderRadius: 9 }} />{anonymous ? "Red" : fight.red_name}</span>
        <span><i style={{ background: "transparent", border: "3px solid #fbbf24", borderRadius: 9 }} />Ultimate ready</span>
        <span><i style={{ background: "transparent", border: "2px dashed var(--warn)", borderRadius: 9 }} />Fight radius</span>
        <span className="faint">Positions are sampled at game events (~1/s) and interpolated.</span>
      </div>
    </div>
  );
}

function interpolate(frames: { t: number; p: FramePlayer[] }[], t: number): FramePlayer[] {
  if (!frames.length) return [];
  let i = frames.findIndex((f) => f.t > t);
  if (i === -1) return frames[frames.length - 1].p;
  if (i === 0) return frames[0].p;
  const a = frames[i - 1], b = frames[i];
  const w = (t - a.t) / Math.max(1e-6, b.t - a.t);
  const bm = new Map(b.p.map((p) => [p.s, p]));
  return a.p.map((pa) => {
    const pb = bm.get(pa.s);
    if (!pb || !pa.a || !pb.a) return pa;
    return { ...pa, x: pa.x + (pb.x - pa.x) * w, y: pa.y + (pb.y - pa.y) * w };
  });
}
