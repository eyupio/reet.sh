## MCP-MODEL-REFUSAL-PART-EDIT-1: say why a model was refused, and let a controller change one part (12 December 2026)

Why. In the crew-options test `opencode/beam-free` was listed as usable but its pipeline failed with "The agent did
not use the chosen model", and a controller could not recover: a split stage's part could not be changed at all.

What changed.

- `internal/acpagent/session.go`: a model switch refused at start keeps the adapter's reason (still `ErrModel` to
  `errors.Is`). `internal/terminalagent/chat.go` adds "The agent said: ..." (200 characters at most) to the refusal
  when the agent gave one; the base sentence is unchanged, so code that matches it still does.
- `internal/gaffer/outcome_stage_edit.go`: a part of a split stage can be changed on its own (the refusal went).
  `reet_set_pipeline_stage` takes `part`, found by the helper `mcpStageAt` it now shares with `reet_choose_stage_skill`.
  The Factory page still offers no per-part edit (`stageEdit.ts`).
- `mcp/src/server.ts`, `mcp_tools.json`, `docs/mcp.md`, `docs/factory.md`.

Not changed. Whether `beam-free` itself works: the cause is the adapter's, and unknown until a refusal carries its
reason. Retest on dev after this deploys, and read the reason. The model list is still not checked against what the
adapter will accept.

Check. `go test ./internal/api ./internal/gaffer ./internal/terminalagent ./internal/acpagent`; `cd mcp && npm test`.
