## TERMINAL-TIME-GUARD-1: the real terminal test no longer times how long continuing a session takes (28 December 2026)

Why. `web/tests/terminal.e2e.mjs` allowed 6 s to continue a session from the Sessions list, as a guard against a hang. A slow
runner took 8.3 s and failed a pull request that had nothing to do with it (PRUNE-MERGED-1).

What changed. The limit is gone, and so is its row in `docs/handoffs/flaky-tests.md`. The count of one socket stays: it is
what shows that the first attach worked and was not retried.

Checked. `TestTerminalPrivateLifecyclePreservesActualShell` was run with the browser: it passes. With the attach held for ever
on purpose, `live()` on the line before fails it after 20 s, saying the pane was still "connecting", so a hang is still caught.

What is given up: continuing that takes between 6 and 20 s with one socket now passes.
