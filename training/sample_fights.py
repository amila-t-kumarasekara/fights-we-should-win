"""Gate 1 helper: draw 30 random teamfights for a hand check.

Writes a checklist to .cache/gate1_checklist.md (ignored by git, since it
names real games) with a replay link per fight. Mark each fight's boundary
and winner as right or wrong; the gate passes at 27/30.

    uv run --project training python training/sample_fights.py [--n 30] [--seed 1]
"""

import argparse
import os
from pathlib import Path

import duckdb

ROOT = Path(__file__).resolve().parent.parent


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--db", default=os.environ.get("FWS_DB", str(ROOT / ".cache" / "fws.duckdb")))
    ap.add_argument("--n", type=int, default=30)
    ap.add_argument("--seed", type=float, default=0.42)
    ap.add_argument("--base", default="http://localhost:8080")
    args = ap.parse_args()

    con = duckdb.connect(args.db, read_only=True)
    con.execute(f"SELECT setseed({args.seed})").fetchall()
    rows = con.sql(
        f"""
        SELECT f.fight_id, s.event, g.game_no, f.t_start, f.t_end, f.zone, f.kills_blue, f.kills_red,
               f.obj_blue, f.obj_red, f.outcome, tb.name AS blue, tr.name AS red, sc.p_win_blue
        FROM fights f JOIN games g USING (game_id) JOIN series s USING (series_id)
        JOIN teams tb ON tb.team_id = g.blue_team_id JOIN teams tr ON tr.team_id = g.red_team_id
        LEFT JOIN latest_scores sc USING (fight_id)
        WHERE f.kind = 'teamfight'
        ORDER BY random() LIMIT {args.n}
        """
    ).fetchall()
    out = ROOT / ".cache" / "gate1_checklist.md"
    lines = ["# Gate 1: fight detector hand check", "",
             "For each fight, open the replay (and the VOD if available) and tick both boxes when right.", ""]
    for r in rows:
        fid, event, gno, t0, t1, zone, kb, kr, ob, orr, outcome, blue, red, p = r
        mm = lambda t: f"{int(t)//60}:{int(t)%60:02d}"
        winner = {"blue": blue, "red": red}.get(outcome, "even")
        lines.append(f"- [ ] boundaries  - [ ] winner — **{fid}** {blue} vs {red}, {event} G{gno}, "
                     f"{mm(t0)}–{mm(t1)} {zone}, kills {kb}-{kr}"
                     f"{' obj ' + ob if ob else ''}{' / ' + orr if orr else ''} → {winner}"
                     f" (p_blue {p:.2f}) [replay]({args.base}/#/fight/{fid})")
    out.write_text("\n".join(lines) + "\n")
    print(f"wrote {out} ({len(rows)} fights)")


if __name__ == "__main__":
    main()
