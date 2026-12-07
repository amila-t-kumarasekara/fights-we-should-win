import { useCallback, useEffect, useState } from "react";
import { api, pct, signed, type FightDetail } from "../api";
import FightView from "../components/FightView";
import { useApp } from "../state";

interface Board {
  played: number;
  you: number;
  model: number;
  streak: number;
  best: number;
}

const EMPTY: Board = { played: 0, you: 0, model: 0, streak: 0, best: 0 };

function loadBoard(): Board {
  try {
    return { ...EMPTY, ...JSON.parse(localStorage.getItem("fws.fan") ?? "{}") };
  } catch {
    return EMPTY;
  }
}

/** "Call the Fight": a real pro setup with names hidden. Guess, then watch the replay. */
export default function FanMode() {
  const { teams, scope } = useApp();
  const [d, setD] = useState<FightDetail | null>(null);
  const [guess, setGuess] = useState<"blue" | "red" | null>(null);
  const [board, setBoard] = useState<Board>(loadBoard);
  const [err, setErr] = useState<string | null>(null);

  const next = useCallback(async () => {
    setGuess(null);
    setD(null);
    setErr(null);
    try {
      const pool = teams.filter((t) => t.fights > 20);
      if (!pool.length) return;
      const team = pool[Math.floor(Math.random() * pool.length)];
      const page = await api.fights(team.team_id, scope, { sort: "date_desc", limit: 200 });
      const decided = page.fights.filter((f) => f.result !== "even");
      if (!decided.length) return next();
      const f = decided[Math.floor(Math.random() * decided.length)];
      setD(await api.fight(f.fight_id));
    } catch (e) {
      setErr((e as Error).message);
    }
  }, [teams, scope]);

  useEffect(() => {
    if (teams.length && !d) next();
  }, [teams.length]); // eslint-disable-line react-hooks/exhaustive-deps

  const call = (side: "blue" | "red") => {
    if (!d || guess) return;
    setGuess(side);
    const modelPick = d.blue.p_win >= 0.5 ? "blue" : "red";
    const right = d.outcome === side;
    const nb: Board = {
      played: board.played + 1,
      you: board.you + (right ? 1 : 0),
      model: board.model + (d.outcome === modelPick ? 1 : 0),
      streak: right ? board.streak + 1 : 0,
      best: Math.max(board.best, right ? board.streak + 1 : 0),
    };
    setBoard(nb);
    try {
      localStorage.setItem("fws.fan", JSON.stringify(nb));
    } catch {
      /* ignore */
    }
  };

  const f = d?.features ?? {};
  return (
    <>
      <div className="page-head">
        <div>
          <h1>Call the Fight</h1>
          <p>A real pro teamfight, names hidden. Read the setup, call the winner, then watch it play out. Can you beat the model?</p>
        </div>
        <div className="row">
          <span className="chip">You {board.you}/{board.played}</span>
          <span className="chip">Model {board.model}/{board.played}</span>
          <span className="chip tag">Streak {board.streak} · best {board.best}</span>
          <button onClick={() => { setBoard(EMPTY); try { localStorage.removeItem("fws.fan"); } catch { /* ignore */ } }}>Reset</button>
        </div>
      </div>
      {err && <div className="error">{err}</div>}
      {!d && !err && <div className="loading">Finding a fight…</div>}
      {d && (
        <>
          <div className="card" style={{ marginBottom: 14 }}>
            <div className="grid cols-3" style={{ alignItems: "center" }}>
              <dl className="kv">
                <dt>Game time</dt><dd>{(f.game_minute ?? 0).toFixed(1)} min · {d.zone_label}</dd>
                <dt>Gold</dt><dd>Blue {signed(f.nw_diff_k ?? 0)}k</dd>
                <dt>Players near</dt><dd>{d.players.filter((p) => p.side === "blue" && p.near_at_start).length} blue vs {d.players.filter((p) => p.side === "red" && p.near_at_start).length} red</dd>
                <dt>Dragons</dt><dd>Blue {signed(f.drake_diff ?? 0, 0)}</dd>
                <dt>Ults ready (est.)</dt><dd>Blue {signed(f.ult_diff ?? 0, 0)}</dd>
              </dl>
              <div className="span-2">
                {!guess ? (
                  <div className="fan-choice">
                    <button className="blue" onClick={() => call("blue")}>Blue wins it</button>
                    <button className="red" onClick={() => call("red")}>Red wins it</button>
                  </div>
                ) : (
                  <div className="row" style={{ justifyContent: "space-between" }}>
                    <div>
                      <h2 className={d.outcome === guess ? "pos" : "neg"}>{d.outcome === guess ? "You called it!" : d.outcome === "even" ? "Even fight" : "Not this time."}</h2>
                      <div className="muted">
                        {d.blue.name} (blue) vs {d.red.name} (red), {d.split} · model gave blue {pct(d.blue.p_win)}
                      </div>
                    </div>
                    <button className="primary" onClick={next}>Next fight →</button>
                  </div>
                )}
              </div>
            </div>
          </div>
          <FightView d={d} side={guess ?? "blue"} hidden={!guess} autoplay={!!guess} />
        </>
      )}
    </>
  );
}
