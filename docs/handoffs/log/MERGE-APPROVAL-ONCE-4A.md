## MERGE-APPROVAL-ONCE-4A: A merge approval whose answer was lost is recorded once (20 December 2026)

Stage 4A, third slice, in [the roadmap](../../roadmap.md). Approving a merge in the browser carried only the outcome's revision.
When the approval was recorded and its answer lost, sending it again was refused as stale ("That outcome changed"), and the page
said the merge was not approved although it was.

The browser now sends a request ID with each approval (`approveGafferMerge` in `web/src/lib/api.ts`). After an answer that may
not have arrived (a network failure or a server error), Factory says so and that approving again is safe, and keeps the ID for that
pipeline, so the next approval carries it. The controller records the ID with the approval (`MergeApprovalID`) and answers the
same ID again with the approval it already has, at whatever revision the record is now, starting nothing more. Another request at
a stale revision is still refused. The MCP approval keeps its own "already approved" answer. The field is optional, so older
pages still approve as before.

Tests: `TestAMergeApprovalAskedAgainIsRecordedOnce` in `internal/gaffer/outcome_gate_test.go` (fails without the replay: the same
approval again is refused as stale); the `gaffer-factory` browser suite loses the first approval's answer and checks the second
carries the same request ID.

**Checked:** `go vet ./internal/gaffer ./internal/api`; `go test -race` on the gaffer merge tests; `npm run check`, `npm test`;
the `gaffer-factory`, `attention-contract` and `factory-delivery` browser suites (desktop, phone and dark) against a fresh build.

**Not done:** no real machine. No microVM code changed.
