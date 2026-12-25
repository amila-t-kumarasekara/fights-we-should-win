"""Reproduce the MatchPrep inspection and check its suggested change in disposable copies.

Run from the repository root with Python 3.10+, Node 24 and IntelliJ IDEA.
Set IDEA_INSPECT to the path of your IDE's inspect.sh launcher if needed.
"""
from pathlib import Path
import os
import shutil
import subprocess
import tempfile
from xml.etree import ElementTree

ROOT = Path(__file__).resolve().parents[1]
PROFILE = ROOT / ".idea/inspectionProfiles/MatchPrep.xml"
INSPECT = os.environ.get("IDEA_INSPECT", "/Applications/IntelliJ IDEA.app/Contents/bin/inspect.sh")
FINDING = "PointlessBooleanExpressionJS"
GUARD = "!hasConsent(record.consent)"


def inspect(folder, old=False):
    project = folder / "project"
    report = folder / "reports"
    report.mkdir(parents=True)
    shutil.copytree(ROOT / "web/src", project / "src")
    for file in ["package.json", "tsconfig.json"]:
        shutil.copy(ROOT / "web" / file, project / file)
    if old:
        source = project / "src/study.ts"
        current = source.read_text()
        if current.count(GUARD) != 1:
            raise RuntimeError("Study guard changed. Review the reproduction script.")
        source.write_text(current.replace(GUARD, "record.consent !== true"))
    print(f"inspect.sh {folder.name}/project MatchPrep.xml {folder.name}/reports -v2")
    log = folder / "inspect.log"
    with log.open("w") as output:
        subprocess.run([INSPECT, project, PROFILE, report, "-v2"], check=True,
                       stdout=output, stderr=subprocess.STDOUT)
    lines = log.read_text().splitlines()
    for line in lines:
        if line.startswith(("Starting up", "Inspecting with")) or "Analyzing code in" in line and "/study.ts" in line:
            print(line)
    if not any("/study.ts" in s and "Analyzing code" in s for s in lines) or "Done." not in lines:
        raise RuntimeError(f"Inspection incomplete. Review {log}")
    xml = report / (FINDING + ".xml")
    issues = ElementTree.parse(xml).findall("problem") if xml.exists() else []
    hits = [i for i in issues if i.findtext("file", "").endswith("/src/study.ts")]
    print(f"{FINDING} in study.ts   {len(hits)}")
    print(f"Other inspection categories   {sum(1 for f in report.glob('*.xml') if not f.name.startswith('.') and f != xml)}")
    if old:
        if not any("!record.consent" in h.findtext("description", "") for h in hits):
            raise RuntimeError("The installed IDE did not suggest the recorded change. Check version and profile.")
    elif hits:
        raise RuntimeError("Recheck the consent guard in the current report.")


def test(folder, suggestion=False):
    (folder / "src").mkdir(parents=True)
    source = (ROOT / "web/src/study.ts").read_text()
    if suggestion:
        source = source.replace(GUARD, "!record.consent")
    (folder / "src/study.ts").write_text(source)
    shutil.copy(ROOT / "web/study.test.mjs", folder)
    cmd = ["node", "--test", "--test-reporter=spec", "study.test.mjs"]
    print(" ".join(cmd))
    result = subprocess.run(cmd, text=True, cwd=folder, capture_output=True)
    (folder / "test.log").write_text(result.stdout + result.stderr)
    print(result.stdout.split("ℹ tests")[0].strip())
    if suggestion:
        if result.returncode != 1 or "Missing expected exception" not in result.stdout or "ℹ fail 1" not in result.stdout:
            raise RuntimeError("Expected the consent regression in the disposable copy.")
        print("Rejected change   Missing expected exception")
    else:
        result.check_returncode()


def main():
    cache = ROOT / ".cache"
    cache.mkdir(exist_ok=True)
    run = Path(tempfile.mkdtemp(prefix="idea-review-", dir=cache))
    print("01   Reproduce the original inspection on a source copy")
    inspect(run / "before", old=True)
    print("02   Test the suggested simplification in isolation")
    print("record.consent !== true   ->   !record.consent")
    test(run / "suggestion", True)
    print("03   Verify the shipped guard for untrusted JSON")
    code = (ROOT / "web/src/study.ts").read_text().splitlines()
    start = next(i for i, line in enumerate(code) if line.startswith("function hasConsent("))
    print("\n".join(code[start:start + 3]))
    test(run / "current")
    print("04   Inspect the current source")
    inspect(run / "after")
    print("Reports saved in", run.relative_to(ROOT))


if __name__ == "__main__":
    main()
