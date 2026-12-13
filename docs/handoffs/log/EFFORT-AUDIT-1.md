## EFFORT-AUDIT-1: an effort beside every place an agent's model is chosen (13 December 2026)

Why. An audit of every place a coding agent's model can be set found four with no way to set its effort.

Audit. Already carrying an effort, unchanged: Start agent, the launch bar, the session composer and backlog, saved
prompts, project and account defaults, model favourites (default effort), a running chat's live controls, the outcome
planner's crew tiers and backups, per-stage and per-part overrides, the pathway stage inspector, work orders
(`effort:` lines and `<agent>/<model>/<effort>` crew), `reet_set_pipeline_stage`, the Gaffer stage-edit endpoints and
Gaffer providers (reasoning effort). Gaffer chats now take their own effort too (below); goals and floor reviews use their
chat's. Usage and history readers only report a model. Old multi-repository Projects keep a tool and model per repository
but can no longer be created or edited (their routes answer 410), so nothing sets them. Templates and desks store no
agent or model. Factory decisions use the Gaffer provider as configured; there is no per-outcome Gaffer model.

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
- Gaffer chats: `gaffer_conversations.effort` (added by the existing column list in `store.go`), `ConversationInput.Effort`
  and `chatProvider` set the request's reasoning effort over the provider's. `normalize` checks it against the
  provider kind's levels, so Max is refused on an OpenAI-compatible provider. `GafferChatWidget.svelte` adds a Reasoning
  effort select to the Gaffer model dialog; changing provider clears it. `GafferFloorReview.svelte` offers the same
  choice for the chats it creates (a session with a chat keeps its own), and keeps it in the browser with its goal and limits (`FloorDefaults.effort`, cleared
  when the default provider's kind does not take it). The levels come from `gafferEfforts` in
  `gafferChat.ts`, which the provider settings page now uses too.

Tests. `TestGafferStartsAReviewedAgentSession`, `TestFactoryWorkerUsageLimit` (replacement carries its effort),
`TestAStageOnTheOutcomesOwnAgentTakesItsEffort`, `TestMCPStartAppliesTheFavouriteDefaultAndTheCheckSaysSo` (an effort
named wins over the favourite's). `TestGafferChatEffortOverridesTheProviders`. `svelte-check` and `npm test` pass.

Browser suites. `gaffer-floor`, `gaffer-chat`, `factory-decision` and `pathways` check each new select (its levels, what is
sent or kept, 44 px on a phone, no sideways scroll) and take light and dark screenshots at 390 px, 768 px, 1024 px and desktop.

Not checked. No live machine.
