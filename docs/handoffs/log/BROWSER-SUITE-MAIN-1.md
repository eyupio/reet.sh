## BROWSER-SUITE-MAIN-1: The terminal browser run finishes on `main`, and two unstable suites are settled (22 December 2026)

On 22 December no "terminal browser" run on `main` finished between 07:11 UTC and mid-morning: each was cancelled by the
next merge or by a re-run of an older commit, and three different tests failed on the way.

- **Cancelling.** `.github/workflows/terminal-browser.yml` now cancels only a pull request's older run. On `main` one run
  waits behind the one running and a newer one replaces it, as the binary release and image workflows already do. The other
  workflows that cancel on `main` are unchanged.
- **`desks`, "a stale reopen re-reads the desk"** (after #1250 and on `69dde61`, the same assertion both times). Pressing a
  pane's card started the reopen before the press was recorded as focus, so the desk's focus save went out 0.4 s later,
  beside the reopen, and the version the test read depended on which came first. This was the page's fault too: a reopen
  still on its way at that moment was made stale by the desk's own save, and had to be sent again. `paneAct` in
  `DeskScreen.svelte` now records the focus first, so `reopen` saves it before it sends the version. The controller binds
  the pane before the machine starts anything, so no second shell was started.
  DESKS-STALE-REOPEN-1 (#1315) had settled the test alone, by expecting the old order; the test now expects the new one.
- **`phone-zoom`, waiting for the machine's name on Home** (on `1930985`). The suite opened four phone pages at once, which
  starve each other on the pool's one and a half CPUs. It now runs two widths at a time.
- **`desks`, the "deploy" tab** (after #1265 and #1310) was fixed by DESKS-LATE-SAVE-1; nothing more was needed.

No time limit was lengthened and nothing is retried.

**Checked.** With a reopen that takes 0.6 s, the old page sent it twice and the new one sends it once; the suite now has that
case. `phone-zoom` on one core shared with three busy processes: four pages at once failed with the same message as CI
(waits up to 5 s), two at once passed with none over 1.5 s. The whole suite takes the same time either way on two cores (93 s
and 95 s). `desks`, `desks-phone`, `phone-zoom` at all four widths, the web unit tests and svelte-check pass. The `desks` row
in `flaky-tests.md` is gone. The new cancelling rule can only be seen working on `main`.
