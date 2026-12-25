import {useState} from "react";

// Published holdout results, not a live statistic for the selected teams.
// Reproduce with training/validate_draft.py --split test on the official pack.
const rows = {
  "All teams": {
    n: 3770,
    picks: [32.4, 22.9],
    bans: [38.6, 35.8],
    note: "Across all teams, both shortlists beat recent popularity. The first suggestion alone matched 11% of picks and 14% of bans."
  },
  "Cloud9": {
    n: 370,
    picks: [31.1, 22.2],
    bans: [27.8, 28.6],
    note: "Cloud9 made these choices in 25 series. The ban shortlist did slightly worse than recent popularity. The difference is inconclusive."
  },
  "Games 3 to 5": {
    n: 1020,
    picks: [34.5, 25.5],
    bans: [36.2, 33.6],
    note: "102 later games. Game 5 makes up a small part of this group."
  },
  "Game 5": {
    n: 70,
    picks: [35.7, 31.4],
    bans: [21.4, 28.6],
    note: "Only seven deciding games. Recent popularity matched more bans. Confirm player comfort and keep a backup."
  }
};
type Scope = keyof typeof rows;

export function DraftAudit({late = false}: { late?: boolean }) {
  const [scope, change] = useState<Scope>(late ? "Game 5" : "All teams");
  const r = rows[scope];
  return <details className="card audit">
    <summary><b>How often did the shortlist match?</b> · Historical test on 377 games</summary>
    <div className="stack">
      <div className="row">
        {(Object.keys(rows) as Scope[]).map(k => <button className="btn" key={k}
                                                         aria-pressed={scope === k}
                                                         onClick={() => change(k)}>{k}</button>)}
      </div>
      <div className="muted">February–October 2026 · {r.n.toLocaleString()} pick turns
        and {r.n.toLocaleString()} ban turns. Did the next choice appear among four suggestions?
      </div>
      <div className="grid g2">{(["picks", "bans"] as const).map(k =>
        <div className="decision" key={k}>
          <h3>{k}</h3>
          {r[k].map((rate, i) => <div className="audit-bar" key={i}>
            <span>{i ? "Recent popularity" : "Planner"}</span>
            <div className="pbar"><i
              style={{width: rate + "%", background: i ? "var(--ink-3)" : "var(--accent)"}}/></div>
            <b>{rate.toFixed(1)}%</b></div>)}
        </div>)}</div>
      <b>{r.note}</b>
      <div className="muted small">Before each turn we used earlier days and the visible draft, including
        Fearless locks. The comparison uses the four most popular available choices for that action in the
        previous 100 games. Matching a choice does not prove it improves the result.
      </div>
      <div className="small">We removed the win forecast. Full-draft log loss was 0.6880 against 0.6893 for
        map side alone. The 95% interval for the difference includes zero.
      </div>
    </div>
  </details>;
}
