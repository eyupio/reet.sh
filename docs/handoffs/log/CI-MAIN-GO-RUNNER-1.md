## CI-MAIN-GO-RUNNER-1: the Go shards of `image` run on GitHub's runners for pushes to main too (5 December 2026)

Why. After #1055, #1056 and #1057 were merged, dev.reet.sh was still on `65efcf6c0` (the #1054 merge): the `image` run for each of those pushes failed, so `publish` (the dev image) was skipped. Every pull request check had been green. The cause was the runner, not the code.

What was seen.

- `.github/workflows/image.yml` ran the `go` shards on `ubuntu-latest` for pull requests and on the self-hosted `zoomies-linux-x64` fleet for pushes. `go (api-1)` took 12 to 19 minutes on the last seven pull request runs and 29 to 50 minutes on the last pushes to main (leaving out one run that a newer push cancelled at 28 minutes), against the job's 50 minute limit. The api shards were cancelled at that limit on the merge commits of #1055 and #1057 (and one api shard on #1056's, where `go (gaffer-1)` also failed).
- Re-running the one failed job on #1057's push (run 47426797734, attempt 2) did not help: `go (api-1)` failed in 38 minutes, not at the limit, with five tests failing on `context deadline exceeded` or a missed wait after 52 to 254 seconds each for tests that take seconds (`TestGafferOfflinePrivateIntegration`, `TestMCPWorkerMessageToAnEndedSessionSaysSo`, `TestMCPWriteResponseLimits`, `TestMCPCompactSkillsFitsOnePage`, `TestMCPMergeApprovalIsAllowedOnlyFromASignedInBrowser`). That reads as a starved runner under `-race`. The same code had passed the shard in 12 minutes on a pull request.
- Host load on the fleet was not looked at, so "starved" is inferred from those durations and errors.

What changed.

- `image.yml`: `go (...)` now has `runs-on: ubuntu-latest` for every event, with a comment that says why. Nothing else moved: `checks` and `publish` still use the fleet on pushes (`checks` passed there in 13 to 15 minutes), and the `-timeout` values and the 50 minute limit are as they were. This is not a longer timeout or a skipped test.
- Cost: pushes to main now use GitHub-hosted minutes for the six Go shards instead of the fleet's time.

Checked.

- The workflow parses (`yaml.safe_load`): `go` is `ubuntu-latest`, `checks` and `publish` unchanged.
- This pull request's own run is on `ubuntu-latest` for every job already (pull requests always were), so it shows the shards pass there but not the new push behaviour. The first run on main after it merges is the real check: all six shards, then `test`, then `publish`.

Not checked / left for later.

- `binary release` (`release.yml`) is separate and still runs its `verify` job (`go test -race ./...` on one fleet runner) for pushes. It failed on the #1057 merge after 114 minutes on `TestGafferAcceptsADeliveryEveryCriterionOfWhichPassed` and `TestAStageRefusedAgainWithoutItsEffortStops`; it was not changed here, so dev binaries may still be missing for those commits.
- Those two tests also failed in the `image` run for #1056's merge (the first) and are not in `docs/handoffs/flaky-tests.md`. Each looks timing dependent under load (a delivery not accepted within the test's wait; an outcome revision that moved between a read and a write). They were not investigated.
- Whether the fleet itself needs more capacity, or why only the Go shards were hit, was not looked at.
