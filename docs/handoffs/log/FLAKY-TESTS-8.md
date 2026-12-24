## FLAKY-TESTS-8: The real agent no longer competes with the compiler in CI (24 December 2026)

**Why:** `real-agent (1.19.6)` failed on `main` after #1359 (`f7c2907c`), in `TestNativeRealBidirectionalTurns`:
"refused question turn idle". It passed when run again. That is the third way this test has failed; the other two were in
[flaky-tests.md](../flaky-tests.md), and its row is now gone.

**Cause:** the agent was short of processor time. `go test` compiles the packages still to come while it tests the first
one, and the first one here drives the real agent. The test gives each step 20 seconds and all of them 60.

**What changed:** `shared-native-view.yml` compiles every package first, then links and tests one at a time (`-p 1`). No
time limit and no test changed, and no product code.

**How it was found.**

- The failure comes back when 12 or 16 copies run at once on 4 processors, in all three ways it has been seen. It never
  came in 40 runs at eight at once.
- In every one of the "turn idle" failures that was traced, `/session/status` still said busy or did not answer at all.
  So the chat was right to say that it was working. No idle was lost.
- Alone the test takes about 10 seconds. In 25 jobs on 24 December it took 9 to 19 where the agent's package was
  built and tested within 112 seconds, and 25 to 41 where that took 165 or more.

**Next time:** if it fails again, look first at how long the test took. Near 10 seconds means a real fault. Much longer
means that something else on the runner's host is taking its processor time, which this change cannot stop.
