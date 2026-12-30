## START-AGENT-STALL-2: the browser stopped drawing in `start-agent` again (28 December 2026)

`terminal ui (5)` failed on `main` after the merge of #1413: `start-agent` was stopped at its 900 s limit, and the other ten
suites of the shard passed. It is the stall first seen on 23 December 2026, in the same sweep of sizes.

What is new: it waited for two `requestAnimationFrame` callbacks, with no Playwright check involved, while the page's timers
still ran. So the browser had stopped drawing frames. The row in [flaky-tests.md](../flaky-tests.md) has the evidence and what
was tried. The cause is not found, no test or limit was changed, and the job was not re-run.

Next, if it is seen a third time: record a browser trace of that sweep in CI, since it has not been reproduced elsewhere.
