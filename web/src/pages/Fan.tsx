import { useEffect, useState } from "react";
import { api, mmss, pct, type FightDetail } from "../api";
import { Replay } from "../components/Replay";

interface Score { played: number; right: number; beatModel: number }
const key = "fws.fan.score";
const load = (): Score => { try { return JSON.parse(localStorage.getItem(key) || "") as Score; } catch { return { played: 0, right: 0, beatModel: 0 }; } };

/** "Call the Fight": guess the winner from the setup, then watch the replay. */
export function Fan() {
  const [f, setF] = useState<FightDetail>();
  const [err, setErr] = useState("");
  const [guess, setGuess] = useState<"blue" | "red">();
  const [score, setScore] = useState<Score>(load);
  useEffect(() => { try { localStorage.setItem(key, JSON.stringify(score)); } catch { /* ignore */ } }, [score]);

  const next = () => { setGuess(undefined); setErr(""); api.fanFight().then(setF, (e) => setErr(String(e.message))); };
  useEffect(next, []);

  const call = (side: "blue" | "red") => {
    if (!f || guess) return;
    setGuess(side);
    const right = side === f.outcome;
    const modelPick = f.p_win_blue >= 0.5 ? "blue" : "red";
    const modelRight = modelPick === f.outcome;
    setScore((s) => ({ played: s.played + 1, right: s.right + (right ? 1 : 0), beatModel: s.beatModel + (right && !modelRight ? 1 : 0) }));
  };

  return (
    <>
      <div className="head">
        <div>
          <h1>Call the Fight</h1>
          <p>Team names are hidden. Read the setup and call the winner, then watch it play out.</p>
        </div>
        <div className="row">
          <span className="chip">Your calls: {score.right}/{score.played}</span>
          <span className="chip win">Beat the model: {score.beatModel}</span>
          <button className="btn" onClick={() => setScore({ played: 0, right: 0, beatModel: 0 })}>Reset</button>
        </div>
      </div>
      {err && <div className="err">{err}</div>}
      {f && (
        <div className="grid g-main">
          <div className="card"><Replay fight={f} anonymous freezeAtStart={!guess} autoPlay={!!guess} /></div>
          <div className="stack">
            <div className="card">
              <h3>The setup · {mmss(f.t_start)} game time</h3>
              <table>
                <thead><tr><th></th><th className="num" style={{ color: "var(--blue)" }}>Blue</th><th className="num" style={{ color: "var(--red)" }}>Red</th></tr></thead>
                <tbody>
                  <tr><td>Net worth</td><td className="num">{(f.features.nw_blue / 1000).toFixed(1)}k</td><td className="num">{(f.features.nw_red / 1000).toFixed(1)}k</td></tr>
                  <tr><td>Players alive</td><td className="num">{f.features.alive_blue}</td><td className="num">{f.features.alive_red}</td></tr>
                  <tr><td>Players at the fight</td><td className="num">{f.features.near_blue}</td><td className="num">{f.features.near_red}</td></tr>
                  <tr><td>Ultimates ready</td><td className="num">{f.features.ults_blue}</td><td className="num">{f.features.ults_red}</td></tr>
                  <tr><td>Dragon lead</td><td className="num" colSpan={2}>{f.features.drake_diff === 0 ? "even" : f.features.drake_diff > 0 ? `blue +${f.features.drake_diff}` : `red +${-f.features.drake_diff}`}</td></tr>
                </tbody>
              </table>
            </div>
            {!guess ? (
              <div className="card">
                <h3>Who wins this fight?</h3>
                <div className="fan-choices">
                  <button className="blue" style={{ color: "var(--blue)" }} onClick={() => call("blue")}>Blue</button>
                  <button className="red" style={{ color: "var(--red)" }} onClick={() => call("red")}>Red</button>
                </div>
              </div>
            ) : (
              <div className="card">
                <h3>{guess === f.outcome ? "Good call!" : "Not this time"}</h3>
                <p><b>{f.outcome === "blue" ? f.blue_name : f.red_name}</b> ({f.outcome}) won {f.kills_for}–{f.kills_against} in kills, blue–red.
                  This was {f.blue_name} vs {f.red_name}, {f.event}.</p>
                <p className="muted">The model gave blue {pct(f.p_win_blue)}.</p>
                <button className="btn primary" onClick={next}>Next fight →</button>
              </div>
            )}
          </div>
        </div>
      )}
    </>
  );
}
