"""Gate 1 helper: print 30 random teamfights to hand-check boundaries and winners.

Open each fight in the app (http://localhost:8080/fights/<id>) and compare it with
the VOD or the kill feed. The output contains raw fight details, so keep it local
(it is printed to the terminal, never written into the repo).

Usage: training/.venv/bin/python scripts/gate1_sample.py [--n 30] [--seed 1]
"""

import argparse
import os

import duckdb

ap = argparse.ArgumentParser()
ap.add_argument("--db", default=os.environ.get("FWS_DB", ".cache/fws.duckdb"))
ap.add_argument("--n", type=int, default=30)
ap.add_argument("--seed", type=float, default=0.42)
a = ap.parse_args()

con = duckdb.connect(a.db, read_only=True)
con.execute(f"SELECT setseed({a.seed})").fetchall()
rows = con.sql(f"""
  SELECT f.fight_id, bt.name AS blue, rt.name AS red,
         printf('%02d:%02d', (f.t_start // 60)::INT, (f.t_start % 60)::INT) AS start,
         round(f.t_end - f.t_start, 1) AS dur_s, f.zone, f.blue_kills || '-' || f.red_kills AS kills,
         f.blue_objectives AS blue_obj, f.red_objectives AS red_obj, f.outcome,
         round(sc.p_win_blue, 2) AS p_blue
  FROM fights f JOIN fight_scores sc USING (fight_id)
  JOIN teams bt ON bt.team_id = f.blue_team_id JOIN teams rt ON rt.team_id = f.red_team_id
  WHERE f.kind = 'teamfight' ORDER BY random() LIMIT {a.n}
""").fetchall()
print(f"{'fight':<16} {'blue':<24} {'red':<24} start  dur  zone              kills obj(b/r)        outcome p_blue  ok?")
for r in rows:
    fid, blue, red, start, dur, zone, kills, bo, ro, outcome, p = r
    print(f"{fid:<16} {blue[:23]:<24} {red[:23]:<24} {start} {dur:>5} {zone:<17} {kills:<5} {(bo or '-') + '/' + (ro or '-'):<15} {outcome:<7} {p:<6}  [ ]")
print("\nGate 1 passes when at least 27 of 30 have sensible boundaries and the right winner.")
