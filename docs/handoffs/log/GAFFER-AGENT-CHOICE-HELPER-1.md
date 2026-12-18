## GAFFER-AGENT-CHOICE-HELPER-1: one helper for "is this agent, model and effort one reet can run" (18 December 2026)

Why. Six places in `internal/gaffer` (crew tiers, backups, stage workers, pathway stages and the crew text parser) each
spelled out the same three-part test, a long `||` chain mixing `!` and `&&` that was hard to read and easy to change in
one place and not the others.

What changed. `validAgentChoice(tool, model, effort)` in `settings.go` holds the test once; the six call sites use it.
No behaviour change: the condition is the same by De Morgan, and the callers that allow an empty tool still test for it
first.

Checked. `go vet ./internal/gaffer/` and `go test ./internal/gaffer/`. No changelog fragment: nothing a person running
reet would notice.
