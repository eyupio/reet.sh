## FLAKY-TESTS-7: the `start-agent` suite hung once on `main` (23 December 2026)

**Why:** `terminal ui (3)` failed on `main` after #1345 (`e4c9b7f`). `start-agent` was stopped at its 900 second limit;
it usually takes about 85.

**What changed:** a row in [flaky-tests.md](../flaky-tests.md). No code and no test.

**What is known:** the call that never came back was `toBeInViewport`. It waits for the browser to report an
intersection, which needs a drawn frame. Playwright's first look at a locator has no time limit of its own (`expect` in
`playwright-core` passes `noAbort`), so a browser that stops answering there holds the suite until the suite's limit and
not for 5 seconds. The page itself was alive: it went on asking for its machines every 5 seconds.

**Checked:** the same code passed on the pull request (83 seconds) and on the next `main` run (`09917b5`). Here, on the
merged code, the suite passed 4 times with all four at once, and the step that hung passed 800 times.

**Seen elsewhere:** `compact-work-items` hung in a whole-page screenshot the same day, on the pull request for #1343. That
also needs a drawn frame, the page was also still running, and that code did not have #1345 in it.

**Not known:** why the browser did not answer. It is not the hang of SUITE-HANG-1, which was in closing a page's context
and on another version of Chrome.

**Next time:** if it comes back in `toBeInViewport`, measure the button's box with `getBoundingClientRect` in that sweep,
as its other checks do. That needs no frame.
