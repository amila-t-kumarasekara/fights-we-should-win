import {useEffect, useState} from "react";
import {request, pct, signed, type FightDetail} from "../api";

export function WhatIf({fight, red}: { fight: FightDetail; red: boolean }) {
  const side = red ? "red" : "blue";
  const value = (key: string) => fight.features[key + "_" + side];
  const original = {nearby: value("near"), ultimates: value("ults"), gold_delta: 0};
  const [form, set] = useState(original);
  const [result, show] = useState<{ baseline: number; adjusted: number }>();
  const [error, fail] = useState("");
  useEffect(() => {
    const controller = new AbortController();
    show(undefined);
    fail("");
    const timer = setTimeout(async () => {
      try {
        const res = await request(`/api/fights/${fight.fight_id}/scenario`, {
          method: "POST", headers: {"Content-Type": "application/json"},
          signal: controller.signal, body: JSON.stringify({...form, team: red ? fight.red_id : fight.blue_id})
        });
        if (!res.ok) {
          if (!controller.signal.aborted) fail("Unable to score this setup.");
          return;
        }
        const data = await res.json();
        if (!controller.signal.aborted) show(data);
      } catch (e) {
        if (!controller.signal.aborted) fail(String(e))
      }
    }, 120);
    return () => {
      controller.abort();
      clearTimeout(timer)
    };
  }, [form, fight, red]);
  const range = (key: keyof typeof form, label: string, max: number, min = 0, step = 1) =>
    <label className="row small">{label}<input style={{flex: 1, minWidth: 60}} type="range" min={min}
                                               max={max} step={step} value={form[key]}
                                               onChange={e => set({...form, [key]: +e.target.value})}/>
      <output className="mono">{form[key].toLocaleString()}</output>
    </label>;
  return <section className="card">
    <div className="row"><h3>What if · {red ? fight.red_name : fight.blue_name}</h3><span className="spacer"/>
      <button className="btn" onClick={() => set(original)}>Reset</button>
    </div>
    <h2 aria-live="polite"
        style={{margin: "12px 0"}}>{error || (result ? `${pct(result.baseline, 1)} → ${pct(result.adjusted, 1)} (${signed(100 * (result.adjusted - result.baseline))} pts)` : "Scoring…")}</h2>
    {range("gold_delta", "Gold change", 10000, -10000, 250)}
    {range("nearby", "Players nearby", value("alive"))}
    {range("ultimates", "Ultimates ready", Math.max(value("alive"), original.ultimates))}
    <div className="small muted">Model sensitivity only. Other inputs stay fixed, including the observed first
      death location. This cannot establish what would have happened.
    </div>
  </section>
}
