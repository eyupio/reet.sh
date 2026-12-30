## CODE-REVIEW-5: Fix every open finding from the code reviews (30 December 2026)

What changed. The review's open finding F1 is fixed: switching a session between Gaffer and the TUI now asks
the project isolation gate, and the session-mode route answers its refusal as `isolation_required`. The
outstanding items from `docs/code-review.md` are also done: the permissive JSON decoder is explicitly
`decodeLenientJSON`; Factory MCP tools are described once in `mcpFactorySpecs` and `runMCPFactory` is split
into per-tool handlers; the four long orchestration functions are split into phases; and `GafferOutcome.svelte`
has its results, plan progress and steering rows as child components, with phase helpers in
`factory/outcomeProgress.ts` covered by a node test.

Checked. `gofmt`, `go vet ./internal/terminalbroker ./internal/api`, `go test ./internal/terminalbroker
./internal/api ./internal/gaffer ./internal/scan ./internal/acpagent`, `npm run test`, `npx svelte-check` and
`npm run build`. A new API test covers the session-mode isolation refusal. Rebased onto `daa9ec92` and merged as PR #1474 (squash commit
`252b3574`). All required checks passed; the review bot hit its usage limit and left no actionable comments.

Not checked. Browser end-to-end suites; a live machine; the review report's findings beyond F1 were not in
the handover.
