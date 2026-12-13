## MCP-MODEL-REFUSAL-ACTUAL-1: name the model the agent started on (13 December 2026)

Why. After MCP-MODEL-REFUSAL-PART-EDIT-1 deployed, `opencode/beam-free` still failed with the bare sentence: the agent
gave no error, it answered the session start with a different model, so there was no reason to carry. Dev's machine
and controller were on the same commit, so the new code did run.

What changed.

- `internal/acpagent/session.go`: `modelNotUsed` is `ErrModel` plus "it started on X instead" (or "it did not say which
  model it started on"), used where the start finds another model and where a live switch lands on one. `errors.Is`
  still sees `ErrModel`.
- `internal/terminalagent/chat.go`: the refusal shows that text in brackets after the old sentence.
- Tests: `TestAModelRefusalCarriesTheAgentsReason`, and the unknown-model start test now checks the sentence.

Tested live on dev. The split-part change from the earlier PR works: a failed part was changed alone to
`opencode/big-pickle`, the pipeline was tried again and the part ran. The `beam-free` cause is still open until this
deploys and a start shows which model OpenCode used instead.

Check. `go test ./internal/acpagent ./internal/terminalagent`.
