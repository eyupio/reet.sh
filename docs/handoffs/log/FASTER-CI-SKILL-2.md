## FASTER-CI-SKILL-2: Correct what a push to the default branch is compared with (27 December 2026)

**Why.** `reet-faster-ci` said to compare a push to a scoped default branch with the last run that passed. A failed run may
have published a build before the job that failed it. When the bad commit is then reverted, nothing differs from the last
run that passed, so nothing is published and the bad build stays live. A review of the same fix in `eyupio/zoomies` found
this.

**What changed.** The recipe and the table of mistakes in `SKILL.md` now say: compare with the last run that was not
replaced in the queue, and run and publish everything when that run failed.

**Checked.** `TestTheFasterCIBaseIsTheLastRunUnlessItFailed` runs the command in `recipes.md` as it stands against made-up
runs. It fails with the old command. The built-in skill tests and the docs hook tests pass.

**Not checked.** The recipe has not run on GitHub itself.

**Also here.** `TestAStartedIssueThatChangedIsSaid` failed once in this pull request's `go (api-1)`. A new server reads issues
by itself as it starts. On a loaded machine that read could start after the test had made its project, and then write an
older answer over the test's own. With that read held back by up to 0.4 s, 6 of 45 runs failed, one of them just as in CI.
`issueProject` now waits for the first read to be over, and 45 of 45 pass. Only tests read issues at the same time as the worker, so reet itself was not affected.
