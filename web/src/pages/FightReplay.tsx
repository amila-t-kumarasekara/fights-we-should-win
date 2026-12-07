import { Link, useParams, useSearchParams } from "react-router-dom";
import { api, mmss } from "../api";
import FightView from "../components/FightView";
import { useApp, useAsync } from "../state";

export default function FightReplay() {
  const { id = "" } = useParams();
  const [sp] = useSearchParams();
  const { teamId } = useApp();
  const { data: d, error, loading } = useAsync(() => api.fight(id), [id]);

  if (error) return <div className="error">{error}</div>;
  if (loading || !d) return <div className="loading">Loading fight…</div>;
  const qSide = sp.get("side");
  const side: "blue" | "red" =
    qSide === "blue" || qSide === "red" ? qSide : d.red.team_id === teamId ? "red" : "blue";
  const me = d[side];
  const shouldWin = me.p_win >= 0.65 && d.outcome !== side && d.outcome !== "even";

  return (
    <>
      <div className="page-head">
        <div>
          <div className="row" style={{ gap: 8 }}>
            <span className="mono muted">{d.fight_id}</span>
            {shouldWin && <span className="chip tag">Should-win fight</span>}
          </div>
          <h1 style={{ marginTop: 4 }}>
            <span style={{ color: "var(--blue)" }}>{d.blue.name}</span> <span className="faint">vs</span>{" "}
            <span style={{ color: "var(--red)" }}>{d.red.name}</span>
          </h1>
          <p>
            {d.split} · {d.stage} · {d.date} · Game {d.game_no} · {mmss(d.t_start)}–{mmss(d.t_end)} · {d.zone_label}
            {d.objective_up && ` · ${d.objective_up} up nearby`}
          </p>
        </div>
        <div className="row">
          {d.prev_fight_id && <Link to={`/fights/${d.prev_fight_id}?side=${side}`}><button>← Previous fight</button></Link>}
          {d.next_fight_id && <Link to={`/fights/${d.next_fight_id}?side=${side}`}><button>Next fight →</button></Link>}
        </div>
      </div>
      <FightView d={d} side={side} />
    </>
  );
}
