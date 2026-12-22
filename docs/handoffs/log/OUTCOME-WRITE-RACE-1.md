## OUTCOME-WRITE-RACE-1: tests that write an outcome no longer lose to its supervisor (22 December 2026)

Why. `TestInspectOfAHeldSkillWithNoReceiptSaysWhenItChanged` failed once with "That outcome changed. Reload it before trying
again." The API tests run Gaffer's real outcome supervisor, which writes an outcome that waits to start: at start, on its 10 s
tick, and when a request wakes it. A test that saved an outcome and later wrote it on the revision from then lost when the
supervisor had written in between. Nothing is wrong in the product: the message is what a caller should get.

What changed. `writeOutcome` (`internal/api/skill_buddy_stage_test.go`) reads the outcome, makes the write, and does both again
if it lost. It is the loop `TestAWorktreeAFactoryPipelineWorksInIsNotRemoved` already had, now shared. Four more tests use it:

- `TestInspectOfAHeldSkillWithNoReceiptSaysWhenItChanged`
- `TestAHeldSkillThatIsSwitchedOffIsMarked`
- `TestTerminalSessionsHidesArchivedAndDeletedFactorySessions`
- `TestControllerMoveOnLeavesAStoppedOutcomeStopped`

What each test checks is the same. The inspect test's line is gone from `docs/handoffs/flaky-tests.md`.

Checked. With the supervisor's tick set to 1 ms (a build overlay, not committed), 80 runs of each test: the first three failed 61,
80 and 21 times before and none after. The fourth failed once in about 12 before, and none in 80 after.

Left as it was. Other API tests write an outcome straight after saving it, where the gap is much smaller. None of them failed in
about 12 rounds at the 1 ms tick. One that does should use `writeOutcome`.
