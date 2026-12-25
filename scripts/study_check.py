"""Run the standalone study in offline Chromium with temporary software fixtures."""
import json
import os
from pathlib import Path
import subprocess
from tempfile import TemporaryDirectory

from playwright.sync_api import expect, sync_playwright

ROOT = Path(__file__).resolve().parents[1]
CASES = {
    "Ember": [("Finch → Pike", 5, 7), ("Elm → Ash", 3, 5)],
    "Tide": [("Moth → Bay", 3, 5), ("Bay → Wren", 5, 7)],
}


def complete(page, preview):
    def click(name):
        page.get_by_role("button", name=name, exact=True).click()

    if preview:
        click("Preview both tasks")
    else:
        page.get_by_label("Session code").fill("C999")
        expect(page.get_by_role("button", name="Start first task")).to_be_disabled()
        page.get_by_role("checkbox").check()
        click("Start first task")
    for i, club in enumerate(CASES):
        if i:
            click("Start second task")
        expect(page.locator("section.card h2").first).to_contain_text(club)
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
        if (i == 0) == preview:
            page.get_by_label("Filter by").select_option("Banned")
            expect(page.locator("tbody tr")).to_have_count(CASES[club][1][-1])
        for status, (name, hits, total) in zip(["Available", "Banned"], CASES[club]):
            page.locator(f'select[name={status}]').select_option(label=name)
            page.locator(f'input[name={status}Hits]').fill(str(hits))
            page.locator(f'input[name={status}Total]').fill(str(total))
        click("Lock answers")
    if preview:
        expect(page.get_by_text("Preview complete")).to_be_visible()
        expect(page.get_by_text("Download coded results")).to_have_count(0)
    else:
        page.get_by_label("How useful").select_option("3")
    expect(page.get_by_text("4/4 correct", exact=False)).to_have_count(2)


def check(browser, temp):
    page = browser.new_page()
    page.set_default_timeout(5000)
    errors = []
    page.on("pageerror", lambda error: errors.append(str(error)))
    page.on("request", lambda req: errors.append(req.url) if req.url.startswith("http") else None)
    page.context.set_offline(True)
    page.goto((ROOT / ".cache/demo/Coach-study.html").as_uri())
    page.set_viewport_size({"width": 390, "height": 844})
    complete(page, True)
    page.get_by_text("Discard session").click()
    page.set_viewport_size({"width": 1280, "height": 800})
    complete(page, False)
    with page.expect_download() as download:
        page.get_by_text("Download coded results").click()
    packet = temp / "test.json"
    download.value.save_as(packet)
    codes = temp / "codes.txt"
    codes.write_text("")
    cmd = ["node", str(ROOT / "scripts/study-results.mjs"), "--verified", str(codes), str(packet)]
    assert json.loads(subprocess.check_output(cmd))["includedCoaches"] == 0
    codes.write_text("C999")
    stats = json.loads(subprocess.check_output(cmd))
    assert stats["table"]["correct"] == stats["scouting"]["correct"] == 4
    assert not errors, errors


if __name__ == "__main__":
    with sync_playwright() as driver, TemporaryDirectory() as folder:
        chromium = driver.chromium.launch(executable_path=os.getenv("CHROMIUM_PATH"))
        try:
            check(chromium, Path(folder))
            print("Offline study checks passed. All responses were synthetic and temporary.")
        finally:
            chromium.close()
