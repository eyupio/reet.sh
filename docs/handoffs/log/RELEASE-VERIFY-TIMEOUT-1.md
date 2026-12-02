## RELEASE-VERIFY-TIMEOUT-1: the release workflow's verify job gives each package 120 minutes, after two packages ran out of 60 (2 December 2026)

The `binary release` workflow on main's d839e34 (1 December) failed. Its `verify` job
runs the whole Go suite under `-race` on one runner (`go test -race -timeout=60m ./...`), and `publish` waits for it. It ended with
`panic: test timed out after 1h0m0s` twice: `internal/api` (3600.8 s) and `internal/gaffer` (3600.1 s). Neither was stuck. The tests
running when the alarm went off had run 11 to 13 s (`TestFactoryMCPListFiltersByOutcomeAndState`, `TestPlanSuggestsAPathway`);
the packages ran out of time. The job took 1 h 52 min, and `publish` was skipped, so that commit has no dev binaries.

The next push to main, 08eeb30f (the merge of #1023, 2 December), failed the same way: `internal/api` 3600.5 s and
`internal/gaffer` 3600.1 s, the job ended after 1 h 17 min and `publish` was skipped again. So two main commits in a row have
no dev binaries, and the limit is not a one-off: both packages now need more than the 60 minutes. (The run of the push in
between, 70a9d05e, was cancelled by that push.)

What the logs of the earlier runs say. The limit applies to each test binary, not to the job. In the five earlier successful
`verify` runs on main (4d95beef, 0bd01ff, f0ec47b8, edff2a07, 7822cdde, oldest first):

| Package | Seconds in the five runs | Minutes |
| --- | --- | --- |
| `internal/api` | 2479, 2468, 3202, 3189, 3253 | 41 to 54 |
| `internal/gaffer` | 2396, 2153, 2418, 3137, 2613 | 36 to 52 |
| `internal/backup` | 590 to 1084 | 10 to 18 |
| `internal/store` | 606 to 941 | 10 to 16 |

So `internal/api` ran 53 or 54 minutes in three of the five, 6 to 7 minutes short of the limit, and on d839e34, with the pool
busy, it went over. The job's own comment said to keep a margin "well over the slowest observed run" and named `internal/store`
(about 20 minutes) as the slow one; it is `internal/api` now. The job as a whole took 49 to 89 minutes in those runs, and 111 in the one that failed.

What changed.

1. **`release.yml`, `verify`: `-timeout=60m` becomes `-timeout=120m`**, about twice the slowest run seen, and the comment above it
   now says which package is the slow one, what it took, and that the limit is per package.

Three ways were put to the owner: raise the limit, run `verify` in shards the way `image` does, or stop re-running the suite and
have `publish` wait for `image`'s passing result for the same commit. The first was chosen. It keeps the release gate
self-contained (the file says every release event keeps the full gate before publish can run) and adds no runners to a pool
that already queues.

What stays.

- The growth itself. The first run under the new limit took 64 minutes for `internal/api` and 62 for `internal/gaffer`, so
  120 minutes is about twice that. It is a margin, not a ceiling for ever. If `internal/api` passes about 90 minutes in
  `verify`, the other two ways are the next step.
- `verify` now takes 70 minutes or more, and `binary release` cancels the run of the previous push (`cancel-in-progress`). When
  pushes to main come closer together than that, no run finishes and nothing is published. The last run to publish was 7822cdde
  (03:45 UTC on 2 December); after it, 70a9d05e was cancelled, 08eeb30f failed on the old limit, and 7085dd37 was cancelled at
  69 minutes by the push of #1026. Sharding `verify`, or having `publish` wait for `image`'s result, would fix this too, and
  neither is done.
- `verify` still repeats the suite that `image` runs on every main push (the repeat on pull requests was removed earlier).
- `image`'s shards have room and were not changed. `scripts/ci-go-shard.sh` gives the `api` and `gaffer` halves 40 minutes and
  `rest` 30 for each package. On the main run for the merge of #1024 the package test times were `api` 1752 s and 1608 s,
  `gaffer` 1512 s and 1396 s, `store` 907 s and `backup` 1235 s: at most 73% of the limit. A job's wall time is longer, because it
  holds the race build and the setup (the `api-1` job took 45 minutes for a 29 minute test), so compare the `ok` line and not the
  job. This entry first called the shards thin, which compared job times with a per-package limit. The script's header (`api`
  about 26 minutes, `gaffer` 21, `store` 10) is out of date.

What was checked.

- The figures are read from the logs of the five successful `verify` runs named and of the two that failed, and the job times
  from the Actions API.
- The workflow file parses and has the new limit.
- The first run under the new limit, the `binary release` run on 7085dd37 (the merge of #1024): `internal/api` passed in 3818 s and
  `internal/gaffer` in 3741 s, both over the old 60 minutes, and `internal/backup` and `internal/store` in 1146 s and 1240 s. The
  run was cancelled at 11:21 UTC, 69 minutes in, by the push of #1026, before `verify` finished, so `publish` did not run for that
  commit. This is read from the log of the cancelled job.
- The shard times are read from the logs of the six `go (...)` jobs of the `image` run on 7085dd37.

What was not checked.

- Whether a whole `verify` run finishes under the new limit and publishes. The first one was cancelled by the next push, after
  `internal/api` and `internal/gaffer` had passed, so the rest of the suite and `publish` have not been seen under it.
