## RELEASE-VERIFY-TIMEOUT-2: the first run under the 120 minute limit, a wrong remark about the image shards corrected, and why verify rarely publishes on a busy day (2 December 2026)

This follows RELEASE-VERIFY-TIMEOUT-1 (#1024), which raised the release `verify` job's per-package limit from 60 to 120 minutes after
`internal/api` and `internal/gaffer` ran out of 60 on main's d839e34 and 08eeb30f. This change is docs only: nothing in the code or
the workflows moves.

What the first run under the new limit showed. The `binary release` run on 7085dd37 (the merge of #1024) had `internal/api` pass
in 3818 s and `internal/gaffer` in 3741 s, both over the old 60 minutes, so the old limit would have failed a third time.
`internal/backup` took 1146 s and `internal/store` 1240 s. The run was cancelled at 11:21 UTC, 69 minutes in, by the push of #1026,
before `verify` finished, so `publish` did not run for that commit. All of this is read from the log of the cancelled job.

What was wrong in RELEASE-VERIFY-TIMEOUT-1. It called the `image` workflow's shards thin, comparing the shards' job times with a
limit that applies to each package's test time. On the main run for the merge of #1024 the package test times were `api` 1752 s and
1608 s, `gaffer` 1512 s and 1396 s, `store` 907 s and `backup` 1235 s, so at most 73% of the 40 minutes that
`scripts/ci-go-shard.sh` gives the `api`, `gaffer` and `store` shards, and 69% of the 30 minutes it gives `rest`. A job's wall time is
longer because it also holds the race build and the setup (the `api-1` job took 45 minutes for a 29 minute test), so compare the
`ok` line and not the job. That entry now says so in one line and points here.

What this means, and was not written down before. `binary release` cancels the run of the previous push (`cancel-in-progress`), and
`verify` now takes 70 minutes or more. When pushes to main come closer together than that, no run finishes and nothing is
published. The last run to publish was 7822cdde (03:45 UTC on 2 December); after it, 70a9d05e was cancelled, 08eeb30f failed on the
old limit, and 7085dd37 was cancelled. Of the 14 runs on main from 30 November to 2 December (listed at 09:20 UTC), 5 finished and
published, 2 failed on the limit, and 7 were cancelled by a following push.

What stays.

- Sharding `verify` the way `image` does, or having `publish` wait for `image`'s passing result for the same commit, would fix the
  cancelled runs as well as the timeouts. Neither is done; the owner chose the smaller change in #1024.
- The header of `scripts/ci-go-shard.sh` (`api` about 26 minutes, `gaffer` 21, `store` 10) is out of date. It is a comment in a
  script, so changing it would run the whole Go suite on the pull request, and it was left alone.
- 120 minutes is about twice the slowest package that has finished (64 minutes), a margin and not a ceiling for ever.

What was checked.

- The figures are read from the logs of the cancelled `verify` job and of the six `go (...)` jobs of the `image` run on 7085dd37, and
  the run times and cancellations from the Actions API.

What was not checked.

- Whether a whole `verify` run finishes under the new limit and publishes. The first one was cancelled after `internal/api` and
  `internal/gaffer` had passed, so the rest of the suite and `publish` have not been seen under it.
