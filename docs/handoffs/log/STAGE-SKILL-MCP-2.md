## STAGE-SKILL-MCP-2: a repeated skill removal says nothing was changed, and `agent` says what it does (4 December 2026)

Found by retesting `reet_choose_stage_skill` and `reet_set_pipeline_stage` on dev.reet.sh after they were deployed (a read-only outcome in `factory-scratch`, made by a separate session so it had the new tool list). Both tools did what the handoffs say. Two things in what they said were not true.

What was seen.

- `reet_choose_stage_skill` with `action: remove` for a skill the stage does not hold answered `applied: true` and "The skill was taken off this stage.". Nothing had changed, and the audit event was recorded as if it had.
- The `agent` argument of `reet_start_outcome` said "The coding agent that does every stage". A stage only runs on it when the person has no saved crew for that stage's tier (`outcomePieces`: "A tier they have not set falls back to the outcome's own agent and model"). The test outcome was started with `agent: claude` and every stage ran on opencode, from the saved crew.

What changed.

- `mcpChooseStageSkill` (`internal/api/gaffer_factory_mcp.go`): a `remove` for a skill the stage's `SkillGuidance` does not hold returns before `buddyApply`, and the call site answers `applied: false` with "Nothing was changed: that skill is not on this stage." like the other repeated controls. No receipt and no audit event are written for it. A `use` of a skill already on the stage still replaces the copy, as before.
- `mcp/src/server.ts`: the `agent` description now says it is the outcome's own agent, used for a stage only when there is no saved crew for its tier; `internal/api/mcp_tools.json` regenerated with `npm run export-tools`.

Checked.

- `TestMCPChooseStageSkillUsesAndRemovesASkillOnAFutureStage` now removes the skill a second time; it failed first (`applied:true`, "taken off") and passes. The focused `internal/api` MCP tests and `cd mcp && npm test` (18) pass.

Seen, not changed.

- A skill choice does not move the pipeline's `updated_at`, so a `reet_set_pipeline_stage` read from before a skill choice is still accepted. That is the decision recorded in STAGE-SKILL-MCP-1 (the page's route does not bump it either).
- Right after a start the pipeline's `updated_at` moves several times in a few seconds, so a stage change made on a read from the start is refused as stale and must be read again.
- `library:does-not-exist` answers "That skill is no longer in your library." which is the page's sentence for a skill that was removed; for an id that never existed "not found" would be more exact.
- A stopped outcome keeps its stage in hand's session running; stopping follows no more of it.
