## SUITE-HANG-1: Where the browser suites hang on the pool, and more room in the browser jobs' limits (2026-12-03)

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

**Not reproduced locally.** 14 runs of the two suites in a cloud container, six at once and then each pinned to one
CPU (two sharing it with a busy loop), all passed.

**Changes**

- `scripts/run-browser-suites.sh` runs each suite with `DEBUG=pw:api` and `DEBUG_FILE` set, so Playwright writes each
  browser call to a file and not to the output. When a suite fails, times out or is cancelled, the last 25 calls are
  printed: the call that started and never ended is where it waited. Suites print little until they end, so before
  this a hang showed nothing at all. The per-suite limit is 900 s (was 600).
- Job limits, set to about one and a half times the slowest passing run on the pool: the phone jobs 30 minutes (was
  20; slowest 19.7), the terminal UI script shards 40 (was 30; slowest 25.2), the Gaffer settings shards 35 (was 30;
  slowest 20.6). The real-binary shard keeps 45 (slowest 25).

**Checked**

- `TestAHungBrowserSuiteIsStoppedByNameAndTheRestStillRun` now also checks that a hung suite's last browser calls are
  printed; it fails against the previous script.
- With Playwright 1.64.1, `DEBUG=pw:api DEBUG_FILE=<file>` writes the calls to the file and nothing to the suite's
  output. Both workflows parse as YAML.

**Not done**

- The cause of the hangs is not yet known. The pull request ran `phone-home` on the pool four times to catch one with
  the new record; what that found is in the pull request.
