# Unstable tests

A test that fails at random gets a line here with an owner, what is known, and a date by which it is fixed or deleted.
When it is fixed, delete the line and say how in the handoff entry. Never skip a test to hide it. The owner is the
person who answers for it, not necessarily who fixes it.

| Test | Where | Seen | What is known | Owner | Fix by |
| --- | --- | --- | --- | --- | --- |
| `terminal-phone` browser suite | `web/tests` | once, on a pull request | Failed on a resize after attach; passed 4 of 4 runs locally. With the page's JavaScript slowed 8 times (Chromium CPU throttling) the suite failed at its first wait for the pane to reach `live` (5 s) and passed at 4 times slower. The pool is about 2 times slower than a hosted runner, so that wait is not what failed there, and it was left alone. | jnnngs | 8 December 2026 |
| `navigation` browser suite | `web/tests` | once | "Browser has been closed", then passed. Cause not found. Not reproduced in 4 runs with the page slowed 4 and 8 times, nor in 6 runs at once. The message says the browser process went away; on a loaded runner a browser killed for memory would do that, which is a guess and not something a test can fix. | jnnngs | 8 December 2026 |
| `terminal-compose` browser suite | `web/tests/terminal-compose.e2e.mjs` (about line 86) | once or twice, straight after `terminal-phone` in a local sequence of runs | Passed on four straight reruns and in the final sequence; the cause was not found. With the page slowed 12 times the suite failed 3 of 3 at its first wait for the pane to reach `live` (line 46, 5 s) and passed at 8 times slower. The pool is about 2 times slower, so that wait is not what failed near line 86, and it was left alone. | jnnngs | 8 December 2026 |
| `loading-workspace` browser suite, "/sessions 390: toolbar moved horizontally" | `web/tests/loading-workspace.e2e.mjs` | on the agent compatibility branch and on `main` | Fails on `main` as well as on the branch, so it is not this branch's change. Cause not found. | unassigned (owner to decide) | 20 December 2026 |
| `TestDeskPaneRestoredAfterTmuxServerEnds` | `internal/api/terminal_launch_integration_test.go` | once, while the whole Go suite ran under load | Passed on rerun. Cause not found. | unassigned (owner to decide) | 20 December 2026 |
| `desks` browser suite, "the desk is fitted above an on-screen keyboard" | `web/tests/desks.e2e.mjs` (about line 1168) | once, on a first run | Passed on reruns. A stored last desk (`reet.desks.last.1`) is not the cause: this case opens a new browser context, so its storage starts empty, and it goes to `/desks/desk-prod` directly. Cause not found. | unassigned (owner to decide) | 20 December 2026 |
