"""Run the browser's actual ranker against chronological, hidden series.

Only aggregate metrics leave the subprocess. Keep the input stream local.
"""
from argparse import ArgumentParser
import json
from pathlib import Path
import subprocess

import duckdb
import numpy as np


def games(db):
    with duckdb.connect(str(db), read_only=True) as conn:
        rows = conn.sql("""
        SELECT g.game_id, g.series_id, g.game_no, s.scheduled_start,
               g.blue_team_id, g.red_team_id, g.winner_team_id,
               (SELECT list([team_id,action,champion] ORDER BY seq)
                FROM draft d WHERE d.game_id=g.game_id),
               (SELECT list([team_id,champion,CAST(inferred_role AS VARCHAR)])
                FROM roster r WHERE r.game_id=g.game_id)
        FROM games g JOIN series s USING(series_id)
        ORDER BY s.scheduled_start, g.series_id, g.game_no, g.game_id
        """).fetchall()
    return [dict(id=id, series=series, number=n, start=stamp.isoformat(),
                 blue=blue, red=red, winner=winner, actions=actions or [],
                 roster=roster or [])
            for id, series, n, stamp, blue, red, winner, actions, roster in rows]


def interval(by_series, keys):
    # Paired cluster bootstrap. Games and turns in a series are dependent.
    x = np.array([[s[k] for k in keys] for s in by_series], dtype=float)
    draws = np.random.default_rng(2026).integers(len(x), size=(2000, len(x)))
    a, b, n = x[draws].sum(axis=1).T
    return np.quantile((a-b)/n, [.025, .975]).round(5).tolist()


def summarize(clusters):
    results = {}
    for group in sorted({k for s in clusters for k in s}):
        rows = [s[group] for s in clusters if group in s]
        counts = {k: sum(s[k] for s in rows) for k in rows[0]}
        n = counts.pop("n")
        result = dict(series=len(rows), n=n)
        if group == "openers":
            results[group] = dict(result, **counts)
            continue
        for k, value in counts.items():
            result[k] = round(value/n, 5)
        for ref in (["side"] if group == "outcome" else ["popular", "recent", "original"]):
            result[ref+"Delta95"] = interval(rows, ["score", ref, "n"])
        results[group] = result
    return results


def main():
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--db", type=Path, default=Path(".cache/fws.duckdb"))
    parser.add_argument("--split", choices=["development", "test"], default="development")
    args = parser.parse_args()
    data = games(args.db)
    starts = list({g["series"]: g["start"] for g in data}.values())
    lower, upper = [starts[int(len(starts)*q)][:10] for q in (.6, .8)]
    if args.split == "development":
        data = [g for g in data if g["start"][:10] < upper]
        begin = lower
    else:
        begin = upper
    run = subprocess.run(["node", "--experimental-strip-types", str(Path(__file__).with_name("replay.mjs"))],
                         check=True, stdout=subprocess.PIPE, text=True,
                         input=json.dumps(dict(data=data, begin=begin)))
    result = json.loads(run.stdout)
    report = dict(split=args.split, since=begin, through=data[-1]["start"][:10],
                  eligibleSeries=result["eligible"], excludedGames=result["excluded"],
                  groups=summarize(result["clusters"]))
    print(json.dumps(report, indent=2, allow_nan=False))


if __name__ == "__main__":
    main()
