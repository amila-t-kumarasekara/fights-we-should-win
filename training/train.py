"""Train and calibrate the retrospective fight model.

Reads fights + setup features from the local DuckDB cache (built by
`cmd/ingest`), fits an L2 logistic regression on standardized features,
compares it with a gold-only baseline on a series-grouped hold-out split,
and exports `model.json` for the Go scorer.

    uv run --project training python training/train.py

Only coefficients and aggregate metrics leave this script; no data rows.
"""

from __future__ import annotations

import argparse
import datetime as dt
import json
import os
from pathlib import Path

import duckdb
import numpy as np
import pandas as pd
from sklearn.linear_model import LogisticRegression
from sklearn.metrics import brier_score_loss, log_loss, roc_auc_score
from sklearn.model_selection import GroupKFold, GroupShuffleSplit
from sklearn.preprocessing import StandardScaler

ROOT = Path(__file__).resolve().parent.parent

# Must match internal/fights.FeatureNames (the Go scorer looks features up by name).
ALL_FEATURES = [
    "nw_diff_k", "level_diff", "alive_diff", "near_diff", "ult_diff", "hp_diff",
    "minute", "depth", "zone_pit", "zone_river", "zone_jungle", "zone_base",
    "obj_near", "drake_diff", "soul_point_diff", "baron_buff_diff", "elder_buff_diff", "tower_diff",
]
# hp_diff is excluded: health only refreshes on full states and respawns, so
# it mostly measures "who just respawned" (i.e. who lost the last fight).
MODEL_FEATURES = [f for f in ALL_FEATURES if f != "hp_diff"]

# The interaction allows the weight of a gold lead to change over time.
INTERACTIONS = {"nw_x_minute": ("nw_diff_k", "minute")}

LABELS = {
    "nw_diff_k": "Gold lead",
    "level_diff": "Avg level lead",
    "alive_diff": "Players alive",
    "near_diff": "Players at the fight",
    "ult_diff": "Ultimates ready",
    "hp_diff": "Health of nearby players",
    "minute": "Game minute",
    "depth": "Fighting on enemy half",
    "zone_pit": "Objective pit",
    "zone_river": "River",
    "zone_jungle": "Jungle",
    "zone_base": "Base",
    "obj_near": "Live objective nearby",
    "drake_diff": "Dragon lead",
    "soul_point_diff": "Soul point",
    "baron_buff_diff": "Baron buff",
    "elder_buff_diff": "Elder buff",
    "tower_diff": "Tower lead",
    "nw_x_minute": "Gold lead x minute",
}


def load(db: Path) -> pd.DataFrame:
    con = duckdb.connect(str(db), read_only=True)
    df = con.sql(
        """
        SELECT f.fight_id, f.kind, f.outcome, g.series_id, s.scheduled_start, ff.*
        FROM fights f
        JOIN fight_features ff USING (fight_id)
        JOIN games g USING (game_id)
        JOIN series s ON s.series_id=g.series_id
        WHERE f.kind IN ('teamfight', 'skirmish') AND f.outcome <> 'even'
        """
    ).df()
    df["y"] = (df["outcome"] == "blue").astype(int)
    for name, (a, b) in INTERACTIONS.items():
        df[name] = df[a] * df[b]
    return df


def calibration(y: np.ndarray, p: np.ndarray, bins: int = 10) -> list[dict]:
    edges = np.linspace(0, 1, bins + 1)
    out = []
    for lo, hi in zip(edges[:-1], edges[1:]):
        m = (p >= lo) & (p < hi if hi < 1 else p <= hi)
        if m.sum() == 0:
            continue
        out.append({"lo": round(float(lo), 2), "hi": round(float(hi), 2), "n": int(m.sum()),
                    "mean_p": round(float(p[m].mean()), 4), "win_rate": round(float(y[m].mean()), 4)})
    return out


def evaluate(y, p) -> dict:
    return {"log_loss": round(float(log_loss(y, p)), 4), "brier": round(float(brier_score_loss(y, p)), 4),
            "auc": round(float(roc_auc_score(y, p)), 4), "n": int(len(y))}


def fit(X: pd.DataFrame, y: pd.Series, C: float) -> tuple[StandardScaler, LogisticRegression]:
    sc = StandardScaler().fit(X)
    lr = LogisticRegression(C=C, max_iter=2000).fit(sc.transform(X), y)
    return sc, lr


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--db", default=os.environ.get("FWS_DB", str(ROOT / ".cache" / "fws.duckdb")))
    ap.add_argument("--out", default=str(ROOT / "model" / "model.json"))
    ap.add_argument("--plot", default=str(ROOT / "docs" / "img" / "calibration.png"))
    ap.add_argument("--C", type=float, default=0.5)
    args = ap.parse_args()

    df = load(Path(args.db))
    feats = MODEL_FEATURES + list(INTERACTIONS)
    print(f"fights for training: {len(df)} ({df['series_id'].nunique()} series), blue win rate {df['y'].mean():.3f}")

    split = GroupShuffleSplit(n_splits=1, test_size=0.2, random_state=7)
    tr, te = next(split.split(df, df["y"], df["series_id"]))
    dtr, dte = df.iloc[tr], df.iloc[te]

    sc_b, lr_b = fit(dtr[["nw_diff_k"]], dtr["y"], args.C)
    p_base = lr_b.predict_proba(sc_b.transform(dte[["nw_diff_k"]]))[:, 1]
    sc_h, lr_h = fit(dtr[feats + ["hp_diff"]], dtr["y"], args.C)
    p_hp = lr_h.predict_proba(sc_h.transform(dte[feats + ["hp_diff"]]))[:, 1]
    sc_m, lr_m = fit(dtr[feats], dtr["y"], args.C)
    p_model = lr_m.predict_proba(sc_m.transform(dte[feats]))[:, 1]

    y_te = dte["y"].to_numpy()
    m_base, m_model, m_hp = evaluate(y_te, p_base), evaluate(y_te, p_model), evaluate(y_te, p_hp)

    # Calibration from 5-fold series-grouped out-of-fold predictions: every
    # fight is scored by a model that never saw its series, and bins get
    # ~5x more fights than the single hold-out split.
    oof = np.zeros(len(df))
    for ftr, fte in GroupKFold(n_splits=5).split(df, df["y"], df["series_id"]):
        s, m = fit(df.iloc[ftr][feats], df.iloc[ftr]["y"], args.C)
        oof[fte] = m.predict_proba(s.transform(df.iloc[fte][feats]))[:, 1]
    y_all = df["y"].to_numpy()
    m_oof = evaluate(y_all, oof)
    calib = calibration(y_all, oof)
    max_gap = max(abs(b["mean_p"] - b["win_rate"]) for b in calib if b["n"] >= 100)
    print(f"out-of-fold (5x)   : {m_oof}")
    print(f"gold-only baseline : {m_base}")
    print(f"full model         : {m_model}")
    print(f"full model + hp    : {m_hp}   (hp excluded, see comment)")
    print(f"max calibration gap (OOF bins n>=100): {max_gap:.3f}")
    for b in calib:
        print(f"  {b['lo']:.1f}-{b['hi']:.1f}  n={b['n']:5d}  mean_p={b['mean_p']:.3f}  win={b['win_rate']:.3f}")
    beats = m_model["log_loss"] < m_base["log_loss"] and m_model["brier"] < m_base["brier"]
    print("GATE 2:", "PASS" if beats and max_gap <= 0.05 else "CHECK", f"(beats baseline={beats}, max gap={max_gap:.3f})")

    # Train only on past series. Keep simultaneous starts on the same side.
    starts = df.groupby("series_id")["scheduled_start"].min().sort_values()
    cutoff = starts.iloc[int(.8 * len(starts))]
    past, later = df[df.scheduled_start < cutoff], df[df.scheduled_start >= cutoff]
    assert set(past.series_id).isdisjoint(later.series_id)
    temporal = {"cutoff": cutoff.isoformat(), "train_series": int(past.series_id.nunique()),
                "test_series": int(later.series_id.nunique())}
    for label, cols in [("model", feats), ("gold_only", ["nw_diff_k"])]:
        scaler, fitted = fit(past[cols], past.y, args.C)
        probs = fitted.predict_proba(scaler.transform(later[cols]))[:, 1]
        temporal[label] = evaluate(later.y, probs)
    print("Forward test", temporal)

    # Final model: refit on every fight.
    sc, lr = fit(df[feats], df["y"], args.C)
    version = "lr-" + dt.datetime.now(dt.UTC).strftime("%Y%m%d%H%M")
    model = {
        "version": version,
        "kind": "logistic_regression",
        "features": feats,
        "labels": {f: LABELS.get(f, f) for f in feats},
        "interactions": {k: list(v) for k, v in INTERACTIONS.items()},
        "mean": [round(float(v), 6) for v in sc.mean_],
        "scale": [round(float(v), 6) for v in sc.scale_],
        "coef": [round(float(v), 6) for v in lr.coef_[0]],
        "intercept": round(float(lr.intercept_[0]), 6),
        "C": args.C,
        "trained_on": {"fights": int(len(df)), "series": int(df["series_id"].nunique())},
        "holdout": {"temporal": temporal, "model": m_model, "gold_only": m_base, "with_hp": m_hp, "oof": m_oof,
                    "calibration": calib, "max_calibration_gap": round(float(max_gap), 4)},
    }
    out = Path(args.out)
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(json.dumps(model, indent=2))
    print(f"wrote {out} ({version})")
    print("standardized coefficients:")
    for f, c in sorted(zip(feats, lr.coef_[0]), key=lambda t: -abs(t[1])):
        print(f"  {f:18s} {c:+.3f}")

    try:
        import matplotlib
        matplotlib.use("Agg")
        import matplotlib.pyplot as plt

        fig, ax = plt.subplots(figsize=(5, 5), dpi=120)
        ax.plot([0, 1], [0, 1], color="#999", lw=1, ls="--", label="perfect")
        for name, p, color in (("model", p_model, "#2b6cb0"), ("gold only", p_base, "#c05621")):
            cb = calibration(y_te, p)
            ax.plot([b["mean_p"] for b in cb], [b["win_rate"] for b in cb], marker="o", color=color, label=name)
        ax.set_xlabel("predicted P(blue wins fight)")
        ax.set_ylabel("observed blue win rate")
        ax.set_title(f"Hold-out calibration ({m_model['n']} fights)")
        ax.legend()
        Path(args.plot).parent.mkdir(parents=True, exist_ok=True)
        fig.tight_layout()
        fig.savefig(args.plot)
        print(f"wrote {args.plot}")
    except Exception as e:  # plotting is optional
        print("plot skipped:", e)


if __name__ == "__main__":
    main()
