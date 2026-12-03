## ID: Review entry, Home, Sessions and Desks in the staged UX review (3 Dec 2026)

Docs only. No product code, test or changelog fragment changes.

**What was reviewed.** The signed-out entry pages (sign in, request invite, create account, owner setup, join, reset,
welcome and token sign-in), Home, the Sessions list, chat, terminal, focus and context, Desks list and open desk, plus
the account menu, top and bottom navigation, More sheet and load-error frame as met on those pages. Use cases 1, 2 and
3 were walked. The nine use cases are shared across the staged review; the later parts walk 4-9.

**Files.** `docs/design/ux-review/entry-home-sessions.md`, `docs/design/ux-review/patterns.md` and the cited screenshots
under `docs/design/ux-review/shots/`. This handoff entry is the only change outside that folder.

**Method.** Read `PRODUCT.md`, `AGENTS.md` and `docs/ui-verification.md`; loaded the `impeccable` skill in critique and
audit modes. Built the client at `31141380` with `npm ci && npm run build` in `web/`, served it with
`vite preview --host 127.0.0.1 --port 4791 --strictPort`, and drove it with Playwright 1.64.1 using the existing
`web/tests/helpers/workspace.mjs` fixtures. Stopped the preview by its own PID. Screenshots were taken at
`deviceScaleFactor` 1.

**Coverage.** Every page in this part appears in the coverage register as a finding or as reviewed with no findings.
Each page was seen at 1440 px and 390 px, in light and dark, with realistic data, first-run or empty data where it
exists, and an error state where it exists. No horizontal overflow and no uncaught page errors were seen in the runs.

**Findings.** 11 findings: 8 minor, 3 polish; no critical or major. The most useful are: the load-error frame escapes
the page padding (SHELL-01); the Gaffer launcher overlaps content and controls (SHELL-02); one attention concept is
named "Waiting for you", "Needs you" and "needs you" (SHELL-03); Home shows two stacked view controls (HOME-02); a
phone desk hides its save state (DESK-01) and its way back to the desk list (DESK-02).

**Prior audits.** Rechecked the Home fidelity audit (`X4`, `F2`, `F3`, `F6`, `R1` fixed; `F1` and `F4` still open;
Home-specific In-flight, Needs-you and launcher rows superseded by the session board). The desk terminal audit's
`Q-1` to `Q-6` remain open, as do `W-001` to `W-004` and `W-006` to `W-010`; `W-005` is partly implemented (live
match counting is present, regex is not). They are referenced, not restated. `UI_AUDIT.md` is Machines and is
left to the Machines part; `docs/ux-review.md` findings 1-5 are present, 6 remains a product question, 7 and 8 remain
deliberate.

**Not checked.** The other eight areas. Real machine, terminal and chat traffic was not generated: the API, terminal
socket and chat stream were stubbed, so live reconnect timing and real agent output were not exercised again here.
Screen-reader output was not tested with a screen reader; accessible names were read from the DOM. Motion and reduced
motion were not reviewed beyond the static layouts.
