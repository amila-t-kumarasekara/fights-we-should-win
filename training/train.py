"""Fit and calibrate the pre-fight win model; export training/model.json.

Reads fight_features from the local DuckDB cache (built by cmd/ingest + cmd/fights),
trains an L2-regularized logistic regression on standardized features, compares it
with a gold-only baseline on a held-out split grouped by series, and writes:

  training/model.json            coefficients + scaler, loaded by the Go scorer
  docs/img/calibration.png       reliability plot (aggregate only, safe to commit)
  docs/model-metrics.json        held-out metrics (aggregate only)

Usage: training/.venv/bin/python training/train.py [--db .cache/fws.duckdb]
"""

from __future__ import annotations

import argparse
import datetime as dt
import json
import os
import pathlib

import duckdb
import numpy as np
import pandas as pd
from sklearn.linear_model import LogisticRegression
from sklearn.metrics import brier_score_loss, log_loss, roc_auc_score
from sklearn.model_selection import GroupKFold, GroupShuffleSplit
from sklearn.preprocessing import StandardScaler

ROOT = pathlib.Path(__file__).resolve().parent.parent

FEATURES = [
    "nw_diff_k",
    "nw_ratio",
    "level_diff",
    "alive_diff",
    "near_diff",
    "ult_diff",
    "hp_diff",
    "game_minute",
    "drake_diff",
    "soul_point_blue",
    "soul_point_red",
    "towers_diff",
    "obj_drake_up",
    "obj_baron_up",
    "zone_blue_half",
    "zone_pit",
]

LABELS = {
    "nw_diff_k": "Net-worth lead (k gold)",
    "nw_ratio": "Net-worth lead (share of total)",
    "level_diff": "Average level lead",
    "alive_diff": "Players alive (difference)",
    "near_diff": "Players at the fight (difference)",
    "ult_diff": "Ultimates ready (difference)",
    "hp_diff": "Health of arriving players (difference)",
    "game_minute": "Game minute",
    "drake_diff": "Dragons taken (difference)",
    "soul_point_blue": "Blue on soul point",
    "soul_point_red": "Red on soul point",
    "towers_diff": "Towers taken (difference)",
    "obj_drake_up": "Dragon/Elder up nearby",
    "obj_baron_up": "Baron up nearby",
    "zone_blue_half": "Fight on blue's half",
    "zone_pit": "Fight in an objective pit",
}

BASELINE = ["nw_diff_k"]


def load(db: str) -> pd.DataFrame:
    con = duckdb.connect(db, read_only=True)
    df = con.sql(
        "SELECT * FROM fight_features WHERE kind = 'teamfight' AND label_blue_win IS NOT NULL"
    ).df()
    con.close()
    return df


def fit(X: np.ndarray, y: np.ndarray, C: float):
    scaler = StandardScaler().fit(X)
    clf = LogisticRegression(C=C, max_iter=2000)  # L2 penalty by default
    clf.fit(scaler.transform(X), y)
    return scaler, clf


def predict(scaler, clf, X):
    return clf.predict_proba(scaler.transform(X))[:, 1]


def calibration(y: np.ndarray, p: np.ndarray, bins: int = 10):
    edges = np.linspace(0, 1, bins + 1)
    out = []
    for lo, hi in zip(edges[:-1], edges[1:]):
        m = (p >= lo) & (p < hi if hi < 1 else p <= hi)
        if m.sum() == 0:
            continue
        out.append(
            {
                "bin": f"{lo:.1f}-{hi:.1f}",
                "n": int(m.sum()),
                "mean_p": float(p[m].mean()),
                "win_rate": float(y[m].mean()),
                "gap": float(y[m].mean() - p[m].mean()),
            }
        )
    return out


def metrics(y, p, name):
    cal = calibration(y, p)
    big = [c for c in cal if c["n"] >= 30]
    return {
        "model": name,
        "n": int(len(y)),
        "log_loss": float(log_loss(y, p)),
        "brier": float(brier_score_loss(y, p)),
        "auc": float(roc_auc_score(y, p)),
        "max_calibration_gap": float(max(abs(c["gap"]) for c in big)) if big else None,
        "calibration": cal,
    }


def choose_C(X, y, groups) -> float:
    best, best_c = 1e9, 1.0
    for C in [0.01, 0.03, 0.1, 0.3, 1.0, 3.0]:
        losses = []
        for tr, va in GroupKFold(n_splits=5).split(X, y, groups):
            s, c = fit(X[tr], y[tr], C)
            losses.append(log_loss(y[va], predict(s, c, X[va])))
        m = float(np.mean(losses))
        if m < best:
            best, best_c = m, C
    return best_c


def plot(y, p_model, p_base, path: pathlib.Path):
    import matplotlib

    matplotlib.use("Agg")
    import matplotlib.pyplot as plt

    fig, ax = plt.subplots(figsize=(5.2, 5.2), dpi=150)
    ax.plot([0, 1], [0, 1], color="#9aa3ad", lw=1, ls="--", label="Perfect calibration")
    for p, name, color in [(p_base, "Gold only", "#c58a2b"), (p_model, "Full model", "#2a78d6")]:
        cal = calibration(y, p)
        ax.plot([c["mean_p"] for c in cal], [c["win_rate"] for c in cal], marker="o", color=color, lw=2, label=name)
    ax.set_xlabel("Predicted p(blue wins the fight)")
    ax.set_ylabel("Observed blue fight win rate")
    ax.set_title("Reliability, out-of-fold by series")
    ax.set_xlim(0, 1)
    ax.set_ylim(0, 1)
    ax.grid(alpha=0.25)
    ax.legend(frameon=False, loc="upper left")
    fig.tight_layout()
    path.parent.mkdir(parents=True, exist_ok=True)
    fig.savefig(path)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--db", default=os.environ.get("FWS_DB", str(ROOT / ".cache" / "fws.duckdb")))
    ap.add_argument("--out", default=str(ROOT / "training" / "model.json"))
    args = ap.parse_args()

    df = load(args.db)
    y = df["label_blue_win"].to_numpy().astype(int)
    groups = df["series_id"].to_numpy()
    X = df[FEATURES].to_numpy(dtype=float)
    Xb = df[BASELINE].to_numpy(dtype=float)
    print(f"{len(df)} labelled teamfights from {df['series_id'].nunique()} series; blue win rate {y.mean():.3f}")

    # Held-out split by series: no series appears in both train and test.
    tr, te = next(GroupShuffleSplit(n_splits=1, test_size=0.2, random_state=7).split(X, y, groups))
    C = choose_C(X[tr], y[tr], groups[tr])
    s, c = fit(X[tr], y[tr], C)
    sb, cb = fit(Xb[tr], y[tr], 1.0)
    p_model, p_base = predict(s, c, X[te]), predict(sb, cb, Xb[te])
    m_model, m_base = metrics(y[te], p_model, "full"), metrics(y[te], p_base, "gold_only")
    for m in (m_base, m_model):
        print(
            f"{m['model']:>10}: log loss {m['log_loss']:.4f}  Brier {m['brier']:.4f}  AUC {m['auc']:.3f}  "
            f"max calib gap {m['max_calibration_gap']:.3f}"
        )
    # Out-of-fold predictions over every series (5 folds grouped by series) give a
    # steadier calibration read than one 20% split.
    oof, oof_b = np.zeros(len(y)), np.zeros(len(y))
    for ftr, fva in GroupKFold(n_splits=5).split(X, y, groups):
        s_, c_ = fit(X[ftr], y[ftr], C)
        oof[fva] = predict(s_, c_, X[fva])
        sb_, cb_ = fit(Xb[ftr], y[ftr], 1.0)
        oof_b[fva] = predict(sb_, cb_, Xb[fva])
    o_model, o_base = metrics(y, oof, "full_oof"), metrics(y, oof_b, "gold_only_oof")
    for m in (o_base, o_model):
        print(
            f"{m['model']:>14}: log loss {m['log_loss']:.4f}  Brier {m['brier']:.4f}  AUC {m['auc']:.3f}  "
            f"max calib gap {m['max_calibration_gap']:.3f}"
        )
    beats = (
        m_model["log_loss"] < m_base["log_loss"]
        and m_model["brier"] < m_base["brier"]
        and o_model["log_loss"] < o_base["log_loss"]
    )
    calibrated = o_model["max_calibration_gap"] is not None and o_model["max_calibration_gap"] <= 0.05
    print(f"Gate 2: beats gold-only baseline: {beats}; out-of-fold calibration within ±5 points: {calibrated}")
    plot(y, oof, oof_b, ROOT / "docs" / "img" / "calibration.png")

    # Final model: refit on every fight with the chosen C.
    s, c = fit(X, y, C)
    version = "lr-" + dt.datetime.now(dt.timezone.utc).strftime("%Y%m%d%H%M")
    model = {
        "version": version,
        "features": FEATURES,
        "labels": LABELS,
        "mean": s.mean_.tolist(),
        "scale": s.scale_.tolist(),
        "coef": c.coef_[0].tolist(),
        "intercept": float(c.intercept_[0]),
        "metrics": {
            "C": C,
            "train_fights": int(len(df)),
            "heldout": m_model,
            "heldout_gold_only": m_base,
            "oof": o_model,
            "oof_gold_only": o_base,
            "gate2_beats_baseline": beats,
            "gate2_calibrated": calibrated,
        },
    }
    pathlib.Path(args.out).write_text(json.dumps(model, indent=2))
    (ROOT / "docs" / "model-metrics.json").write_text(json.dumps(model["metrics"], indent=2))
    print(f"wrote {args.out} ({version}, C={C})")
    for f, b in sorted(zip(FEATURES, c.coef_[0]), key=lambda t: -abs(t[1])):
        print(f"  {b:+.3f}  {LABELS[f]}")


if __name__ == "__main__":
    main()
