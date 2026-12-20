## CHECKPOINT-B-3: Run the start matrix with the failures a start meets (19 December 2026)

Foundation checkpoint B of stage 3 in [the roadmap](../../roadmap.md). The report, with each failure on each route and the test that
proves it, is [checkpoint-b.md](../checkpoint-b.md).

New tests in `internal/api/start_checkpoint_test.go` run an unavailable worker, a denied crew choice, an untrusted folder, a removed
project, an expired permission and a lost response through Start an agent, Gaffer's tool, New Factory outcome and MCP. Each checks that
the route refuses with its reason or does what it says, that a retry launches once, and that no create is sent with approvals off or
folder trust given. The missing-VM cases are proved by the tests the 3B slices added, which the report names.

Finding 11 of [start-matrix.md](../start-matrix.md) is recorded as defined behaviour, as `sessionMCPFor` documents it. No code changed.

**Checked:** `go vet ./internal/api`; `go test -race -run TestCheckpoint ./internal/api`; the stage 2 browser suites against a fresh
build, listed in the report.

**Not done:** no real agent, machine, VM or person. Unattended execution was not expanded.
