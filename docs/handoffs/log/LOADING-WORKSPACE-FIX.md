## LOADING-WORKSPACE-FIX: the workspace's loading shape matches the live one again (21 December 2026)

Chosen by the person on 21 December 2026 from the unstable tests past their "fix by" date. The `loading-workspace`
browser suite was listed in [flaky-tests.md](../flaky-tests.md) ("/sessions 390: toolbar moved horizontally", no
owner, fix by 20 December). It was not unstable: it failed 3 of 3 runs on `main`, the same way each time, and it was
not in CI's list (`web/tests/ci-terminal-ui.txt`), so nothing caught it.

The live terminal workspace (`TerminalWorkspace.svelte`) has no card border and starts its docked details panel closed
(`SessionScreen.svelte`, "a docked panel starts closed until asked for"). The two shapes drawn before it had not
followed:

- `WorkspaceSkeleton.svelte` drew a 1 px bordered card on `--card`, so its toolbar, sessions panel and session area
  sat 1 px in and 2 px narrower at every width, and it docked the details panel by default, so on a wide desktop a
  session's screen lost a 370 px column when the live screen arrived. It now has no border, the `--bg` background, the
  same room (no border taken off), and keeps the details panel closed unless it was opened in this browser.
- The static boot shell (`web/index.html`) had the same border and default, and also kept 88 px clear for Gaffer's
  corner, which the live workspace no longer does (Gaffer floats over it). All three now match; with storage blocked
  the boot shell's details panel stays closed too.

Tests: `loading-workspace` now also measures the boot shell, holding the app's scripts until it has been measured,
and compares each part with the skeleton, which it already compared with the live screen. It passes, as do `loading`,
`loading-width` and `npm run check`. Without the skeleton change it fails as before ("/sessions 390: toolbar moved
horizontally"); without the boot shell change it fails on "boot shell stage moved horizontally". It is now in
`ci-terminal-ui.txt` beside `loading` and `loading-width` (about 8 s here). Its line in `flaky-tests.md` is removed.

**Not done:** No real phone or slow network: the shapes are measured in Chromium with the scripts and the data held
back. Heights are not compared (the suite never did). No microVM code changed.
