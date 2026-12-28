## FLAKY-TESTS-9: a stalled Chrome fails the `start-agent` suite in seconds and says what it was doing (28 December 2026)

**Why:** `terminal ui (5)` failed on `main` after #1413 (`7c24689`): `start-agent` hung to its 900 second limit, as it had
on 23 December (FLAKY-TESTS-7). Chrome stopped drawing frames while the page went on running, and a wait for a frame has
no limit of its own.

**What changed**, in `web/tests/start-agent.e2e.mjs`:

- Every wait for a frame goes through `frames()`. After 10 seconds without one it fails with Chrome's version, the
  window's size, colour scheme, scroll and path, whether the page was visible and focused, and whether Chrome drew again by
  itself, after a resize, or not at all.
- The check that Start is in view measures the button instead of using `toBeInViewport`, whose first look waits for a
  frame with no limit. That was the hang of 23 December.
- The row in [flaky-tests.md](../flaky-tests.md) covers both hangs.

It does not stop the stall and does not try again: the suite still fails.

**Checked:** the suite passes. In throwaway copies, frames stopped for good, held until a resize, and held for 12 seconds
each failed with the right words, and a Start button moved off the screen still failed the measured check.

**Not done:** the other suites that wait for a frame or use `toBeInViewport` are as they were. No stall was reproduced, so
the message has only been seen with frames stopped by hand.
