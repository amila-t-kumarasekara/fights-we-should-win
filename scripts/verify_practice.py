"""Verify the exact release directory before deploying the public practice site."""
import json
from pathlib import Path
import re

root = Path(__file__).resolve().parents[1] / ".cache/judge-site/dist"
allowed = re.compile(r"(?:\.nojekyll|index\.html|favicon\.svg|(?:GO-)?LICENSE\.txt|(?:wasm_exec|practice)\.js|assets/(?:brief|index)-[\w-]+\.(?:js|css)|league/(?:league\.json|engine\.wasm|demo\d{4}-\d{2}\.json))")
files = set()
for path in root.rglob("*"):
    name = path.relative_to(root).as_posix()
    if path.is_symlink():
        raise SystemExit(f"Symlink in build: {name}")
    if path.is_dir():
        continue
    if not allowed.fullmatch(name):
        raise SystemExit(f"Unexpected public file: {name}")
    blob = path.read_bytes()
    for marker in (b"Cloud9 Kia", b"LYON", b"/Users/", b"fws.duckdb", b"ANTHROPIC_API_KEY"):
        if marker in blob:
            raise SystemExit(f"Private build marker in {name}")
    files.add(name)
expected = {".nojekyll", "index.html", "league/league.json", "league/engine.wasm",
            "practice.js", "wasm_exec.js", "GO-LICENSE.txt", "LICENSE.txt"}
if expected - files:
    raise SystemExit(f"Missing release files: {expected - files}")
data = json.loads((root / "league/league.json").read_bytes())
meta = data["meta"]["meta"]
if (data["meta"]["agent"] or meta["model_version"] != "demo-v1"
        or meta["counts"]["games"] != 40
        or {team["team_id"] for team in data["teams"]} != {"Atlas", "Boreal"}):
    raise SystemExit("Unexpected league or agent configuration")
replays = {name for name in files if name.startswith("league/demo")}
if len(replays) != meta["counts"]["fights"]:
    raise SystemExit("Missing practice replays")
for ref in re.findall(r'(?:href|src)="([^"]+)"', (root / "index.html").read_text()):
    if not ref.startswith("./") or ref[2:] not in files:
        raise SystemExit(f"Invalid relative asset URL: {ref}")
print(f"Verified {len(files)} files, 40 fictional games and {len(replays)} replays.")
