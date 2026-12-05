## START-OUTCOME-MODEL-1: `reet_start_outcome`'s `model` no longer claims to run every stage (5 December 2026)

Found while dry-running a work order on factory-scratch for the next Factory test round. `reet_check_work_order` with `agent: claude` and with `agent: codex` gave the same plan: every stage on opencode with an ollama-cloud model, because the user has a saved crew for all three tiers. That is how the controller is meant to work (`outcomePieces` in `internal/gaffer/outcome_runs.go`: a stage that names no agent takes its tier's saved crew, and only a tier with none "falls back to the outcome's own agent and model"). #1055 corrected the `agent` description for this. The sibling `model` argument still said "The model every stage runs on".

What changed.

- `mcp/src/server.ts`: the `model` description of `start_outcome` says it is the model for the stages the outcome's own agent does (see `agent`), as that agent names it, and that a saved crew's model decides the others. The rest of the sentence (omit for the agent's default; a name the agent does not offer stops the pipeline at launch) is as it was.
- `internal/api/mcp_tools.json` regenerated with `npm run export-tools`; that is the only line it changes.

Checked.

- `npm test` in `mcp/` (18 tests) passes after `go build -o /dev/null ./mcp/test/fixture`; `go vet ./internal/api` is clean; `TestFactoryMCPToolsReadForWritersAndControlOnlyWithManagementScope` passes.
- No new test: it is a description string, and nothing in the repo asserts the text of either the `agent` or the `model` description.

Not checked.

- The tool list a client already holds is cached by the client: my own session still showed the old `agent` text until it was reloaded, so a connected agent sees the new wording only after it reconnects.
- The web Factory page was not checked for the same claim. `web/src/lib/factory/AddPipelines.svelte` summarises a pipeline that is not split as "One agent does every stage"; whether that is wrong when the user has a saved crew for the tiers was not looked at.
