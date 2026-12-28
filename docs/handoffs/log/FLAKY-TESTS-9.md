## FLAKY-TESTS-9: a stalled Chrome fails the `start-agent` suite in seconds and says what it was doing (28 December 2026)

**Why:** `terminal ui (5)` failed on `main` after #1413 (`7c24689`): `start-agent` hung to its 900 second limit, as it had
on 23 December (FLAKY-TESTS-7). Chrome stopped drawing frames while the page went on running. A wait for a frame then
never ends, nor does a resize, and neither has a limit of its own.

**What changed**, in `web/tests/start-agent.e2e.mjs`:

- Every wait for a frame goes through `frames()`, and every resize in `setCombo` through `resized()`. After 10 seconds
  they fail with Chrome's version, the window's size, colour scheme, scroll and path, whether the page was visible and
  focused, and whether Chrome drew again by itself, after a resize, or not at all.
- The check that Start is in view measures the button instead of using `toBeInViewport`, whose first look waits for a
  frame with no limit. That was the hang of 23 December.
- The row in [flaky-tests.md](../flaky-tests.md) covers both hangs.

It does not stop the stall and does not try again: the suite still fails.

**Reproduced:** repeat the "closed, machine card entries" sweep in six browsers at once on 4 processors, with Google Chrome
159.0.8154.58 (the build on GitHub's runners; the `.deb` is still on dl.google.com). It stalled twice in about 36,000
resizes. Chrome for Testing 159.0.8154.112 did not in 12,900, too few to say that it is fixed there.

**Checked:** a real stall failed with the new message and the suite exited at once: "drew no frame for 10 s while the page
still ran (768x900, visible, focused, dark, scrolled 420, at /machines). Drawing again: no, and a resize did not return."
The other two endings were seen with frames held by hand. A Start button moved off the screen still failed the measured
check. The suite passes on both builds.

**Not done:** the other suites that wait for a frame or use `toBeInViewport` are as they were.
