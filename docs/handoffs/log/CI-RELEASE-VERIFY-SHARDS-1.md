## CI-RELEASE-VERIFY-SHARDS-1: the binary release tests in six shards on GitHub's runners (13 December 2026)

Why. After CI-RELEASE-NO-CANCEL-1 a `binary release` run on main was at last left to finish, and it did not publish.
Run 49127258625 (commit `7d73735c5`) built all four platforms in 20 minutes; its `verify` job, the whole Go suite
under `-race` as one job on one self-hosted runner, was still going 160 minutes later. The dev binaries stayed at the
build of 12 December, so a guest installing `dev` in the micro VM spike never got the fix in #1158.

What was wrong. In that job's log `internal/api` ended at 17:47 UTC with `panic: test timed out after 2h0m0s`. Before
that, tests that take seconds failed on their own deadlines after 103 to 116 seconds
(`TestMCPWorkerMessageToAnEndedSessionSaysSo`, `TestWorkerMessagingHTTPAndMCPRequireSeparateGrants`,
`TestGafferOfflinePrivateIntegration`), and requests in the log took 2 to 3 seconds. The same code had passed
`go (api-1)` and `go (api-2)` on the pull requests. That is a runner without enough CPU for the job, the cause
CI-MAIN-GO-RUNNER-1 found for `image.yml` on 5 December; `verify` was left on the fleet then. When it passed it took 83,
122 and 113 minutes (10 to 12 December).

What changed. `verify` in `release.yml` is the matrix `go` in `image.yml` already is: the six shards of
`scripts/ci-go-shard.sh` on `ubuntu-latest`, 50 minutes each at most, with the MCP fixture built first. It still
checks out the commit `source` chose and still downloads the built web UI; `go vet` runs once, in the `rest` shard.
`publish` needs every shard, as before it needed the one job. Unlike `image.yml` it does not install the web and MCP
packages, and never did: code scanning flagged `npm ci` on a checked-out ref in this job as cache poisoning (two high
alerts on the first push), and the one test that needs them (`internal/terminalhost/catalogue_web_test.go`) skips
without them and runs in `image.yml` on the same commit.

Checked. The file parses and `actionlint` reports nothing new (only the fleet's own runner label, as before). The
steps are those of `image.yml`'s `go` job, which passes on every pull request, less the package installs, plus the
web download and `go vet`.

Not checked. The job itself: it does not run on pull requests, so the first run is the merge of this change. A tag
from before the shard script (`v1.0.0`) can no longer be built again by dispatch; the workflow says so in a comment.

Next. Watch the first `binary release` on main after the merge: six `verify` shards, then `publish`, and
`releases/download/dev/dev-build.txt` naming that commit. If a shard fails there, read its log before anything else.
