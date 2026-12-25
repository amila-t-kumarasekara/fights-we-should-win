"""Verify the fictional practice build in an isolated Chromium context.

Install Playwright and Chromium first. Set CHROMIUM_PATH for a custom binary.
Run with the local port of the static site or native practice app.
"""
import os
from pathlib import Path
import sys
from tempfile import TemporaryDirectory

from playwright.sync_api import expect, sync_playwright


def check(page, folder, port):
    errors = []
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.on("response", lambda r: errors.append(r.url) if r.status >= 400 else None)
    page.set_default_timeout(10000)
    find = page.locator
    label = page.get_by_label

    def button(name):
        return page.get_by_role("button", name=name, exact=True)

    def navigate(name):
        find("nav").get_by_text(name, exact=True).click()

    base = os.getenv("PRACTICE_URL", f"http://127.0.0.1:{port}/").rstrip("/") + "/"
    page.goto(base + "#/challenge/Boreal")
    page.get_by_text("Practice league", exact=True).wait_for()
    label("Your call for").select_option(index=1)
    button("Save advice to playbook").click()
    button("Reveal actual draft").click()
    button("Hide result").wait_for()
    find(".films a").first.click()
    button("Play").click()
    button("Pause").click()
    label("Players nearby").press("End")
    expect(find("h2[aria-live]")).to_contain_text("pts")
    label("Replay note").fill("Check river vision")
    find(".annotation button").click()
    find(".annotation a").click()
    page.get_by_text("Check river vision").wait_for()
    navigate("Draft intelligence")
    for name, value in [("Series", "4"), ("Matchup", "yes"), ("Game", "1"),
                        ("Champion", "Wolf Ashen")]:
        page.get_by_role("combobox", name=name, exact=True).select_option(value)
    expect(find(".decision").first).to_contain_text("3 of 3")
    expect(find(".decision").last).to_contain_text("1 of 1")
    expect(find(".suggestion").first).to_contain_text("Fox Ashen")
    button("Clear filters").click()
    label("Route example").select_option(index=1)
    navigate("Ask the coach")
    find(".suggest button").first.click()
    find(".cite").first.click()
    label("Replay note").wait_for()
    navigate("Fearless draft")
    label("Blue side").select_option("false")
    for i in range(5):
        button("Fill remaining turns").click()
        expect(find(".coverage .assigned")).to_have_count(10)
        if i == 4:
            page.reload()
            expect(find(".coverage .assigned")).to_have_count(10)
            page.get_by_text("40 Fearless locks", exact=False).wait_for()
        button("Boreal wins" if i % 2 else "Atlas wins").click()
    page.get_by_text("Atlas win the series").wait_for()
    navigate("Playbook")
    find("summary").click()
    label("Reviewer").fill("Test analyst")
    label("Playbook note").fill("Run two practice drafts")
    button("Add feedback").click()
    with page.expect_download() as export:
        button("Export review").click()
    packet = folder / "review.json"
    export.value.save_as(packet)
    upload = label("Import teammate review")
    upload.set_input_files(dict(name="large.json", mimeType="application/json",
                                buffer=b" " * 1000001))
    page.get_by_text("Review must be under 1 MB.").wait_for()
    upload.set_input_files(packet)
    button("Accept review").click()
    expect(page.get_by_text("Run two practice drafts", exact=True)).to_have_count(1)
    with page.expect_download() as pdf:
        button("Download PDF").click()
    pdf.value.save_as(folder / "plan.pdf")
    assert (folder / "plan.pdf").read_bytes().startswith(b"%PDF-")
    navigate("Opponent report")
    expect(find(".gold-states > div")).to_have_count(5)
    page.set_viewport_size(dict(width=390, height=844))
    for route in ["playbook", "challenge", "draft", "scout", "coach", "report",
                  "trial", "model", "fan", "should-win", ""]:
        page.goto(f"{base}#/{route}")
        page.wait_for_function("document.querySelector('main h1') && !document.querySelector('.loading')")
        expect(find(".err")).to_have_count(0)
        assert page.evaluate("document.documentElement.scrollWidth") <= 390, route
    assert not errors, errors


if __name__ == "__main__":
    with sync_playwright() as driver, TemporaryDirectory() as temp:
        browser = driver.chromium.launch(executable_path=os.getenv("CHROMIUM_PATH"))
        try:
            check(browser.new_page(), Path(temp), int(sys.argv[1]) if len(sys.argv) > 1 else 8081)
            print("Practice workflow passed")
        finally:
            browser.close()
