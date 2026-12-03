## SUITE-HANG-1: The browser suites no longer hang on the pool, and the browser jobs have more room (2026-12-03)

Follows SUITE-LIMIT-1. The browser suites that hang (`launch`, `add-project-github`) hang only on the self-hosted pool,
which runs CI for `main`; pull requests run on GitHub's runners, where `phone-home` passed in all of the last 50 runs.
On the pool `phone-home` hung in 3 of its 5 completed runs since it became its own job (1 December).

**What the pool's controller shows.** Every hung job ran in a runner given 1.57 CPUs, throttled for 23 to 38% of the
job. Passing jobs on the pool were given the same and throttled as much, the host was not busy (about 40% CPU, 50 GB
of memory free) and no job came near its memory limit, so load alone does not explain it. On the pool `launch` takes
about 2.5 minutes and `add-project-github` about 5 when they pass; the hung ones ran 9 to 16 minutes and were still
going.

**Not every cancelled job was a hang.** `terminal-upload`, named in SUITE-LIMIT-1, was only the suite running when a slow
job reached 20 minutes; one job printed "All 8 suites passed" as it was cancelled. Passing jobs on the pool took up to
19.7 of the phone jobs' 20 minutes.

**The cause.** With the new record of browser calls, a `phone-home` run on the pool from the pull request hung and
showed where: `browserContext.close()` in `add-project-github`'s "a cloned project starts without the base question"
began while the page was still navigating to `/sessions` (Start opens the new session there, and the suites answer that
address with a stub page through `page.route`), and it never returned. The navigation finished half a second later;
the close waited 13 minutes until the suite was killed. `launch` starts sessions the same way.

It is the browser. The pool's runners have no Chrome of their own, so Prepare Chromium installs Playwright's Chrome for
Testing 156.0.8078.4 (build 1248); GitHub's runners have Google Chrome 158 installed, which the job uses, and pull
requests run there, which is why they never hung. In a cloud container with build 1248 and one CPU shared with a busy
loop, that one section hung in `browserContext.close()` 10 times in 68 runs; with build 1243 (the container's own) a
stripped-down probe (a page navigating to a route-answered document while its context closes) never hung in 240 runs,
and with 1248 it did. Earlier local runs had used 1243, which is why 23 of them passed.

**The fix.** `openWorkspace` (`web/tests/helpers/workspace.mjs`), which every suite that stubs a page goes through,
removes the page's routes (`page.unrouteAll`) before it closes the context. With that, the same section passed 50 of 50
runs under the same load, and 60 of 60 with the final helper; navigating to `about:blank` first also worked (50 of 50),
closing the page first did not (1 hang in 20). `launch`, `launch-base`, `add-project-github`, `home` and `workbench`
pass whole on build 1248.

**Changes**

- `scripts/run-browser-suites.sh` runs each suite with `DEBUG=pw:api` and `DEBUG_FILE` set, so Playwright writes each
  browser call to a file and not to the output. When a suite fails, times out or is cancelled, the last 25 calls are
  printed: the call that started and never ended is where it waited. Suites print little until they end, so before
  this a hang showed nothing at all. The per-suite limit is 900 s (was 600).
- Job limits, set to about one and a half times the slowest passing run on the pool: the phone jobs 30 minutes (was
  20; slowest 19.7), the terminal UI script shards 40 (was 30; slowest 25.2), the Gaffer settings shards 35 (was 30;
  slowest 20.6). The real-binary shard keeps 45 (slowest 25).

**Checked**

- `phone-home` ran four times on the pool from the pull request with the fix (the temporary change that put it there
  was reverted before merging).
- `TestAHungBrowserSuiteIsStoppedByNameAndTheRestStillRun` now also checks that a hung suite's last browser calls are
  printed; it fails against the previous script.
- With Playwright 1.64.1, `DEBUG=pw:api DEBUG_FILE=<file>` writes the calls to the file and nothing to the suite's
  output. Both workflows parse as YAML.

**Not done**

- The pool still uses Chrome for Testing 156 where GitHub's runners use Chrome 158; whether 158 has the same fault was
  not tried (downloading it was not possible from the cloud session). Moving the pool to the same Chrome would make the
  two kinds of runner alike.
- The entry for these hangs in `flaky-tests.md` is removed. The other entries were left as they are.
