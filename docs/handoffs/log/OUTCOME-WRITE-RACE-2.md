## OUTCOME-WRITE-RACE-2: two more tests retry their outcome write (22 December 2026)

Why. OUTCOME-WRITE-RACE-1 (#1310) left alone the tests that write an outcome straight after reading it, as none had failed with
the race forced. In longer runs two did, with the same "That outcome changed. Reload it before trying again."

What changed. `TestInspectGivesTheCurrentTextOfAChangedSkill` and `TestMCPGivesAWorkReport` use `writeOutcome` too. What they
check is the same.

Checked. With the supervisor's tick set to 1 ms (a build overlay, not committed), in about 575 runs of each test: 6 failures and 1
before, none after. The work report test's one failure is too few to prove its fix by count; the cause is the same.

Left as it was. The other tests that write an outcome right after reading or saving it: none failed in about 9 rounds at that tick,
and at the real 10 s tick the gap is far less likely to be hit. One that does fail this way should use `writeOutcome`.
