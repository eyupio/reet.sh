## CODE-REVIEW-4: A full code review in two passes, and its fixes (28 December 2026)

What changed. `docs/code-review.md` holds the review of `main` at `abe84f45`: Pass A covers correctness,
security and data integrity across the priority flows; Pass B covers maintainability, hygiene and coverage.
Each finding ends with its outcome. The contained ones are fixed here: an account made a viewer has no
background work change its machines (`terminalbroker.ErrReadOnly`, and `ErrNotSent` for a batch, whose
machine is then skipped); password, account, profile, MCP and notification saves are one transaction each;
every path that ends sessions passes their ids to `endSessions`; a restore writes no `topic_skills`;
`decode` refuses trailing JSON; `internal/quote` holds the quoting helpers; and handlers answer faults
through `writeFault`.

Not done. The big splits: `runMCPFactory` and a single table of tools (13), four long orchestration
functions (14) and `GafferOutcome.svelte` (15). `decode` still accepts unknown fields, as machines and pages
from another version send them. A clone that a machine was already sent finishes after a demotion.

Checked. `gofmt`, `go vet ./...` and `go test ./...`, with new tests for each fix.

Not checked. A live machine, a real mail server and the browser suites; no web source changed.
