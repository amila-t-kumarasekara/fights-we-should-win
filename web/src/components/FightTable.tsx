import { useNavigate } from "react-router-dom";
import type { FightRow } from "../api";
import { pct, signed } from "../api";

export function PBar({ p }: { p: number }) {
  return (
    <div className="pcell">
      <div className="pbar"><i style={{ width: pct(p), background: p >= 0.65 ? "var(--accent)" : p <= 0.35 ? "var(--muted)" : "#9aa7b8" }} /></div>
      <b>{pct(p)}</b>
    </div>
  );
}

export function ResultChip({ r }: { r: string }) {
  return <span className={`chip ${r === "won" ? "won" : r === "lost" ? "lost" : ""}`}>{r}</span>;
}

export function Tags({ labels }: { labels: string[] }) {
  if (!labels.length) return <span className="faint">—</span>;
  return (
    <div className="chips">
      {labels.map((l) => (
        <span key={l} className="chip tag">{l}</span>
      ))}
    </div>
  );
}

export default function FightTable({ fights, showTeam = false }: { fights: FightRow[]; showTeam?: boolean }) {
  const nav = useNavigate();
  if (!fights.length) return <div className="empty">No fights match these filters.</div>;
  return (
    <div style={{ overflowX: "auto" }}>
      <table>
        <thead>
          <tr>
            <th>Pre-fight p(win)</th>
            <th>Result</th>
            {showTeam && <th>Team</th>}
            <th>Opponent</th>
            <th>Date · game</th>
            <th className="num">Min</th>
            <th>Zone</th>
            <th className="num">Gold</th>
            <th className="num">Kills</th>
            <th>Likely reason</th>
          </tr>
        </thead>
        <tbody>
          {fights.map((f) => (
            <tr key={f.fight_id + f.side} className="click" onClick={() => nav(`/fights/${f.fight_id}?side=${f.side}`)}>
              <td><PBar p={f.p_win} /></td>
              <td><ResultChip r={f.result} /></td>
              {showTeam && <td>{f.team_name}</td>}
              <td>
                {f.opponent_name} <span className={`chip ${f.side}`} style={{ marginLeft: 4 }}>{f.side}</span>
              </td>
              <td className="muted">{f.date} · G{f.game_no}</td>
              <td className="num">{f.minute.toFixed(1)}</td>
              <td>{f.zone_label}</td>
              <td className={`num ${f.gold_lead_k >= 0 ? "pos" : "neg"}`}>{signed(f.gold_lead_k)}k</td>
              <td className="num">{f.kills_for}–{f.kills_against}</td>
              <td><Tags labels={f.tag_labels} /></td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
