## DESKS-STALE-REOPEN-1: The stale reopen test no longer counts on when a save lands (22 December 2026)

"a stale reopen re-reads the desk and retries once" in `web/tests/desks.e2e.mjs` failed on `main` after #1250 and again after
#1311 ("Expected: 2, Received: 1"), both times on changes to other code.

**Cause.** Pressing a card's button reopens the shell first and focuses the pane after (`DeskPane.svelte` does this on
purpose, so nothing moves under the press). The focus is saved about 0.4 seconds later. The test worked out the version it
expected from the desk's version at the end, so it failed whenever that save had already landed. Its comment said the focus is
saved first, which is not so. The row in `flaky-tests.md` blamed the second reopen; it was the check on the first.

**Fix.** The test reads the version before the press and expects the two reopens to carry it and the next one. No time limit
changed. With the check held back 0.6 seconds the old test failed 13 times in 13 and the new one passed 13 in 13; under load
the old one failed 7 in 152 and the new one 0 in 53.

**Not a fault in reet.** The controller binds the pane when it reserves the session, before the machine starts a shell, so a
focus saved late cannot start a second one.
