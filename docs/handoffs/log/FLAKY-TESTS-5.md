## FLAKY-TESTS-5: terminal-organisation failed once on main after #1271 (20 December 2026)

Why. The `terminal browser` workflow failed on the push to `main` for #1271 (`b121a82`) in `terminal ui (1)`:
`terminal-organisation` waited 5 s at line 267 for the pane to go `live` after a reload, and it stayed `connecting`. #1271
changed no web code and the same job passed on its pull request. The suite was not on the list.

What changed. One line in `docs/handoffs/flaky-tests.md`, with what the log shows. No test or timeout was changed, and the
job was not run again.

Next steps. The line needs an owner. It is another first wait for a pane after a page opens, like the `terminal-workspace`
cases and those in FLAKY-TESTS-4, which may share a cause on a busy runner; nobody has looked yet.
