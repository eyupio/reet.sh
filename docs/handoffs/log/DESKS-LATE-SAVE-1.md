## DESKS-LATE-SAVE-1: The desks suite no longer starts a part on the last part's late save (22 December 2026)

`terminal ui` failed on `main` twice (after #1265 and #1310) at the same place in `web/tests/desks.e2e.mjs`: the desk opened
for "New shell can start in a reet microVM" did not show its "deploy" tab.

**Cause.** The part before it starts a VM session in a new tab and ended without waiting for the desk to save, which happens
0.4 s after a change. The next part then puts the fixture back. When the save landed just after that, it carried version 1,
which is also the fresh desk's version, so the fixture took it: four tabs, with the new one active. A real controller never
gives a version again, so this is the test's fault and not the desk's.

**Fix.** That part waits for its save, as the part before it already does. No time limit changed.

**Checked.** The two parts alone, over and over with up to 30 ms between them: 4 wrong starts in 20 without the wait, none
in 27 with it. The whole suite passes. The row in `flaky-tests.md` is gone.
