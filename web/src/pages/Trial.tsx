import {useEffect, useRef, useState} from "react";
import {PairEvidence} from "../components/PairEvidence";
import {assign, cases, conditions, counts, grade, validate, version} from "../study.ts";
import type {Attempt, Condition, RecordFile, TrialTask} from "../study.ts";

function Task({task, finish}: { task: TrialTask; finish: (a: Attempt) => void }) {
  const [filter, setFilter] = useState<Condition | "All">("All");
  const interrupted = useRef(false);
  const start = useRef(performance.now());
  useEffect(() => {
    const check = () => {
      if (document.hidden) interrupted.current = true
    };
    document.addEventListener("visibilitychange", check);
    return () => document.removeEventListener("visibilitychange", check);
  }, []);
  const {target, rows} = cases[task.club];
  const pairs = [...new Set(rows.map(r => r.name))].sort();
  return <div className="grid g2">
    <section className="card stack">
      <h2>{task.club} · {task.mode === "Table" ? "Game log" : "Draft intelligence"}</h2>
      {task.mode === "Table" ? <>
        <label>Filter by {target} status <select value={filter}
                                                 onChange={e => setFilter(e.target.value as typeof filter)}>
          {["All", ...conditions].map(c => <option key={c}>{c}</option>)}
        </select></label>
        <table>
          <thead>
          <tr>
            <th>Game</th>
            <th>{target}</th>
            <th>Opening picks</th>
          </tr>
          </thead>
          <tbody>{rows.map((r, i) => filter === "All" || filter === r.status ?
            <tr key={i}>
              <td>{i + 1}</td>
              <td>{r.status}</td>
              <td>{r.name}</td>
            </tr> : null)}</tbody>
        </table>
      </> : conditions.map(c => <PairEvidence key={c} {...counts(task.club, c)}
                                              label={target + " " + c.toLowerCase()}/>)}
    </section>
    <form className="card stack review" onSubmit={e => {
      e.preventDefault();
      const ms = Math.max(1, Math.round(performance.now() - start.current));
      const data = new FormData(e.currentTarget);
      const answers = conditions.map(c => ({
        pair: String(data.get(c)),
        hits: Number(data.get(c + "Hits")),
        total: Number(data.get(c + "Total"))
      }));
      finish({...task, ms, interrupted: interrupted.current, answers});
    }}>
      <h2>Which pair led each group?</h2>
      <span>Choose the most frequent first two picks in order. Count how often that pair opened and how many games were in that group.</span>
      {conditions.map(c => <div key={c} className="decision stack">
        <label className="field">{target} {c.toLowerCase()}
          <select required name={c} defaultValue="">
            <option value="" disabled>Choose pair</option>
            {pairs.map(pair => <option key={pair}>{pair}</option>)}
          </select>
        </label>
        <div className="row">
          <label>Pair count <input type="number" min={1} max={12} required name={c + "Hits"}
                                   onChange={e => {
                                     const field = e.currentTarget.form?.elements.namedItem(c + "Total") as HTMLInputElement;
                                     field.min = e.target.value || "1"
                                   }}/></label>
          <label>Group size <input type="number" min={1} max={12} required name={c + "Total"}/></label>
        </div>
      </div>)}
      <button className="btn primary">Lock answers</button>
    </form>
  </div>;
}

function save(record: RecordFile) {
  validate(record);
  const url = URL.createObjectURL(new Blob([JSON.stringify(record)], {type: "application/json"}));
  const link = document.createElement("a");
  link.href = url;
  link.download = "study-" + record.code + ".json";
  link.click();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export function Trial() {
  const [code, setCode] = useState("");
  const [role, setRole] = useState<RecordFile["role"]>("Coach");
  const [consent, agree] = useState(false);
  const [preview, demo] = useState(false);
  const [active, run] = useState(false);
  const [results, record] = useState<Attempt[]>([]);
  const [rating, rate] = useState(0);
  const n = results.length;

  function reset() {
    record([]);
    run(false);
    rate(0);
    agree(false);
    demo(false);
    setCode("");
    setRole("Coach");
  }

  return <section className="stack trial">
    <div className="row">
      <h1>Coach study</h1>
      <span
        className="muted">Fictional league · {preview ? "Preview only" : active ? "Timing task " + (n + 1) + " of 2" : "Draft preparation"}</span>
      {(active || n > 0) && <button className="btn" onClick={reset}>Discard session</button>}
    </div>
    {!active && !n && <section className="card stack">
      <h2>How do you read a rival’s opening draft?</h2>
      <p>Compare two fictional opponents using a game log and the app’s scouting cards. For each opponent,
        report the leading pair and its frequency with a specific champion available or banned. Both tasks are
        timed. Stay in this tab while answering.</p>
      <div className="decision">No participant results are shown here. Preview is for reviewers and software
        checks. Preview sessions cannot be exported.
      </div>
      <div>
        <button className="btn" onClick={() => {
          demo(true);
          run(true)
        }}>Preview both tasks
        </button>
      </div>
      <h3>Facilitated session</h3>
      <p>Use only the code assigned by your facilitator. The file contains your code, role, task order,
        answers, times, tab interruptions and usefulness rating. Nothing is sent automatically. You can
        discard it at any time.</p>
      <div className="row">
        <label>Session code <input type="text" maxLength={4} value={code} placeholder="C001"
                                   onChange={e => setCode(e.target.value.toUpperCase())}/></label>
        <label>Role <select value={role} onChange={e => setRole(e.target.value as typeof role)}>
          <option>Coach</option>
          <option>Analyst</option>
        </select></label>
      </div>
      <label><input type="checkbox" checked={consent} onChange={e => agree(e.target.checked)}/> I agree to
        share my coded results with the facilitator for aggregate reporting.</label>
      <div>
        <button className="btn primary" disabled={!consent || !/^C[0-9]{3}$/.test(code) || code === "C000"}
                onClick={() => run(true)}>Start first task
        </button>
      </div>
    </section>}
    {active && <Task task={assign(preview ? "C001" : code)[n]} finish={a => {
      record([...results, a]);
      run(false);
      window.scrollTo(0, 0);
    }}/>}
    {!active && n === 1 && <div className="card stack">
      <h2>First answers saved in this tab</h2>
      <div>Take a break if needed. Timing resumes when you start the second task.</div>
      <div>
        <button className="btn primary" onClick={() => run(true)}>Start second task</button>
      </div>
    </div>}
    {n === 2 && <div className="card stack">
      <h2>{preview ? "Preview complete" : "Session complete"}</h2>
      {results.some(a => a.interrupted) &&
        <b className="warn">The tab was hidden during a task. This session will be excluded.</b>}
      {!preview && <label>How useful would the scouting view be in your prep?{" "}
        <select value={rating} onChange={e => rate(Number(e.target.value))}>
          <option value={0} disabled>Choose a rating</option>
          {["1 · Not useful", "2", "3", "4", "5 · Very useful"].map((v, i) => <option key={v}
                                                                                      value={i + 1}>{v}</option>)}
        </select>
      </label>}
      {(preview || rating > 0) && <>
        <div className="grid g2">{results.map(a => <div className="decision" key={a.mode}>
          <h3>{a.club} · {a.mode}</h3>
          <h2>{grade(a)}/4 correct · {(a.ms / 1000).toFixed(1)} s</h2>
          {conditions.map(c => {
            const {pairs, total} = counts(a.club, c);
            return <div key={c}>{c} · {pairs[0].name} ({pairs[0].games}/{total})</div>
          })}
        </div>)}</div>
        <span>Each correct pair and each correct frequency earns one point. One session cannot establish a coaching benefit.</span>
        {!preview && <div>
          <button className="btn primary" onClick={() => save({
            version,
            role,
            code,
            consent,
            attempts: results,
            usefulness: rating
          })}>Download coded results
          </button>
        </div>}
      </>}
    </div>}
  </section>;
}
