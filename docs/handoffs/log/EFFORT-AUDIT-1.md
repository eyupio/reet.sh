## EFFORT-AUDIT-1: an effort beside every place an agent's model is chosen (13 December 2026)

Why. An audit of every place a coding agent's model can be set found four with no way to set its effort.

Audit. Already carrying an effort, unchanged: Start agent, the launch bar, the session composer and backlog, saved
prompts, project and account defaults, model favourites (default effort), a running chat's live controls, the outcome
planner's crew tiers and backups, per-stage and per-part overrides, the pathway stage inspector, work orders
(`effort:` lines and `<agent>/<model>/<effort>` crew), `reet_set_pipeline_stage`, the Gaffer stage-edit endpoints and
Gaffer providers (reasoning effort). Gaffer's own chats, goals and floor reviews pin a provider model; their effort is
the provider's setting, not per chat, and was left so. Usage and history readers only report a model.

What changed.

- `internal/api/gaffer_start_session.go`: `reet_start_agent_session` takes `effort`; the broker's existing checks apply.
- `internal/gaffer/outcome_balance.go`, `factory/RecoverWorker.svelte`: **Continue with another model** has an Effort
  select of the levels the machine reports for the chosen agent (`reportedEfforts`), sent as `worker.effort`.
- `factory/pathways/PathwayPalette.svelte`: a favourite applied or dragged on to a stage keeps its saved effort and
  shows it under the agent.
- `OutcomeInput.Effort`, `TemplateLaunchInput.Effort`, `store.GafferOutcome.Effort`: the outcome's own agent's effort.
  `outcomePieces` gives it to a stage that falls back to that agent and names no effort of its own, and
  `AddPipelines` reuses the stored one. `reet_start_outcome` and `reet_check_work_order` take `effort`; the browser
  sends the planner's effort on both start paths.

Tests. `TestGafferStartsAReviewedAgentSession`, `TestFactoryWorkerUsageLimit` (replacement carries its effort),
`TestAStageOnTheOutcomesOwnAgentTakesItsEffort`, `TestMCPStartAppliesTheFavouriteDefaultAndTheCheckSaysSo` (an effort
named wins over the favourite's). `svelte-check` and `npm test` pass.

Not checked. No browser suite run for the recover dialog or palette; no live machine.
