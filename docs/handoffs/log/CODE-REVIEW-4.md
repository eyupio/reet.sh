## CODE-REVIEW-4: A full read-only code review in two passes (26 December 2026)

What changed. `docs/code-review.md` holds the review of `main` at `abe84f45`: Pass A covers correctness,
security and data integrity across the priority flows; Pass B covers maintainability, hygiene and coverage.
Findings are ordered by severity and each names where it is and what would fix it. No application source,
tests, configuration or dependencies were changed.

Checked. Read the listed packages and call paths end to end and cross-checked them against each other, the
tests and the CI workflows. The Go toolchain and `web/node_modules` are absent in this worktree, so `go vet`,
`go test`, `npm run check` and the MCP/browser suites were not run; nothing in the change can break them.
`scripts/check-notes.sh` finds this handoff entry.

Not checked. Live machines, browser flows and any build or test command that needs a toolkit this
environment does not have.
