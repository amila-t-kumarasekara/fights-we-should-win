# Submission checklist

[Category 2 requirements](https://cloud9.devpost.com/details/submission-specifics) · [Official rules](https://cloud9.devpost.com/rules) · Deadline **12 January 2027, 19:00 UTC**

## Ready locally

- [x] Source code and MIT license. Data guard in the local hook and CI.
- [x] IntelliJ IDEA formatting and inspection, shared profile in `.idea/inspectionProfiles`, working conventions in `.junie` and [workflow evidence](ai-workflow.md).
- [x] [Description and tooling](submission.md), [methodology](methodology.md) and [video walkthrough](demo-script.md).
- [x] Practice build with fictional teams, an illustrative model and no external agent. Local GRID build with read-only input mount.
- [x] Data ingestion across 745 series and 1,697 games, no game winner mismatches.
- [x] Series-grouped model evaluation. Log loss 0.5179 versus 0.5444 for gold only. Maximum out-of-fold calibration gap 2.85 points.
- [x] Local Go and web checks, native and Docker startup, browser walkthrough of the main flow, narrow-screen checks and multi-page PDF rendering.

- [x] Forward evaluation against a gold baseline, five-game role coverage checks and a 30-fight internal timeline review. [Validation and independent review protocol](validation.md).
- [x] Record a captioned, sub-three-minute walkthrough in Chromium using the licensed local build.

## Before publication

- [ ] Complete the internal manual review of 30 fights using `make gate1` and the ignored checklist. Target at least 27 accepted fight boundaries.
- [ ] If demonstrating the external agent, verify organization training and retention settings, then run a live question with an authorized key. Core draft preparation runs without it.
- [ ] Review `git ls-files`, run `make check-data` and inspect the full public history and every screenshot. Keep feeds, extracts, caches, local notes, credentials and personal IDE files private.
- [ ] Publish the repository and verify its URL and CI from a signed-out session.
- [ ] Provide a working project URL. Share only the fictional static site or Docker `demo` target. Verify the judge URL signed out. Keep the licensed service private. Include [local reproduction instructions](../README.md) for authorized judges.
- [ ] After verifying visual permissions, upload a public YouTube video under three minutes. Show the draft tools in use, including a late Fearless game. Check audio, visibility and links.
- [ ] Complete the Devpost entry with Category 2, repository and project links, video, description, methods and JetBrains usage. Add a direct link to the workflow story if entering the optional bonus.
- [ ] Review the entry and submit before the deadline. Retire the licensed inputs and fitted model when the hackathon license expires.
