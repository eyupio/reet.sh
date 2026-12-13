## FACTORY-ARCHIVE-TEST-RACE-1: the still-moving archive test no longer loses to the outcome supervisor (13 December 2026)

Why. `TestFactoryMCPAnOutcomeStillMovingIsPutAwayOnlyOnceItIsStopped` failed once in `go (api-2)` on a pull request
that changed no Go, with `archiving an outcome that is still moving: <nil>`: the archive it expects to be refused went
through.

Cause. The test recorded a following pipeline with an invented session id. The outcome supervisor runs every ten
seconds (`startOutcomeSupervisor`, `internal/gaffer/outcome_runs.go`), and its first step, `releaseGoneSessions`
(`internal/gaffer/outcome_orphans.go`), stops following any pipeline whose session row does not exist. On a loaded
runner the test took 11.6 s, so a tick fell between recording the outcome and the first archive, the pipeline became
`unfollowed`, the outcome counted as finished and the archive was allowed. The server is right; the fixture was not a
state the server keeps.

What changed. `internal/api/gaffer_factory_mcp_archive_test.go` takes its session and conversation from
`operatorGoal`, as the neighbouring tests that need a followed session do. No server code changed. The other Factory
MCP tests that record a following pipeline leave the session id empty, which the sweep skips, so they are not exposed.

Checked. With an 11 second wait put before the first archive, the test failed with the message CI gave before the
change and passed after it; the wait was then removed. `go vet ./internal/api` and the archive tests three times with
`-race` pass.

Not checked. The whole Go suite was not run locally; CI runs it. Nothing else guards against a new test inventing a
session id for a following pipeline.
