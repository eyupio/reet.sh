## FLAKY-TESTS-4: three browser tests that each failed once on main on 20 December (20 December 2026)

Why. The `terminal browser` workflow failed on three pushes to `main` in a row, each time in a different browser test and a
different shard, and none of them was on the list: `desks-phone` after #1264, `desks` after #1265 and `terminal-workspace`
after #1266. #1265 changed no web code, the same suites passed on each pull request, and the run after #1266 passed when its
failed job was run again.

What changed. Three lines in `docs/handoffs/flaky-tests.md`, with what each log shows. No test or timeout was changed.

Next steps. Each line needs an owner. Two of the three, and the restoring case already listed for `terminal-workspace`, are
a first wait after a page opens (a tab selected, a pane present) that ran out of its 5 s, which may share a cause on a busy
runner; nobody has looked yet.
