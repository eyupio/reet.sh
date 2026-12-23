## FLAKY-TESTS-6: the retry pass test measures the retry pass alone (23 December 2026)

**Why:** `TestARetryPassDoesNotInheritTheResumeWait` failed once in `go (rest)` of the image workflow on `main` after
#1331 (`4138bb8`), which does not touch `internal/projectrun`, so no image was published. The test allowed 650 ms from
the retry to the end, of which the resume pass before it takes about 400 ms by design. That left 250 ms for everything
else, and it took 667 ms.

**What changed:** only the test. The time starts when the resume pass ends, so it holds the retry pass and nothing else.
That is a few milliseconds when the retry waits as it should and a whole resume wait, now 2 seconds, when it does not.
The limit is half way between. It runs beside the package's other parallel tests.

**Checked:** with 300 ms added before each pass, as a slow machine would, the old test fails and the new one passes. With
the fault put back (the retry inherits the wait) the new test fails after 2 seconds. The package passes under `-race`.

**Not known:** what made that runner slow. The old test did not fail here in about 185 runs, under load too.
