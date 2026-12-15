## AGENT-DEFAULTS-PAGE-1: one default model and effort an agent, and a page that says so (15 December 2026)

Why. Account, Agents held two overlapping defaults: an account model and effort that only reached sessions without a
project, and a per-agent default hidden in the favourites list (a favourite marked as the default, with an effort that
needed a default model first), which outranked a project's own default. The owner asked for the page to be redesigned
around one global model and effort for each agent, used by sessions and the Factory, that a session can override, and
chose three things: remove the older account model and effort and offer to move a saved one; let a project's default
beat the agent's; let an agent keep an effort with no model.

What changed.

- `internal/store/store_models_favourites.go`: the effort is the agent's own, in a new `agent_default_efforts` table.
  A level kept on a default model moves across once at start-up and the old column is emptied.
  `SetModelFavouriteDefaultEffortFor` no longer needs a default model, and changing or clearing the default model
  leaves the effort. `ModelFavourites` gains `Efforts` (`efforts` in the answer); the default favourite still repeats
  it as `effort` for readers that look there. A binary from before this change would read no saved efforts.
- `internal/gaffer/outcome_defaults.go`: a Factory stage with no effort takes the agent's effort whether or not the
  agent has a default model.
- `web/src/lib/models.ts`: `resolveLaunchDefaults` now reads project, then the agent's default, then the older account
  default, with the model and effort resolved apart. `agentDefaults` joins the default models and the efforts for the
  launch surfaces (Start an agent, the launch bar, the composer), which now keep the `efforts` map. The launch bar's
  late favourites read no longer overrides a model or effort the project names for that agent.
- `StartAgentDialog.svelte` and `home/SessionComposer.svelte`: an agent whose chat alone takes an effort (OpenCode) has
  none in the resolved defaults, which follow the terminal, so both dropped its default effort (found in review). Each
  now fills it when the start is a chat that offers the level and clears it when it is not.
- `web/src/lib/terminal/ChatPane.svelte`: clearing the chat's default star clears the agent's effort too, since the
  server no longer does.
- `web/src/lib/AgentsSettings.svelte`: rewritten. A row an agent (model picker, effort, Cline's billing source), the
  order of precedence in one line, how new sessions open, starred models (order and removal only; the default is the
  row's), then the Gaffer chat switches and Usage as before. Every control saves as it changes; a refused save says why
  and shows the control as the server has it. The older account model and effort appear only as a notice with
  *Make it the agent's default* and *Discard*; choosing another agent to open on clears them too.
- `web/src/lib/ClineSourceSelect.svelte`: 44 px on a coarse pointer, now that it shows on the page for everyone.
- Docs (`agent-models.md`, `start-agent-session.md`, `projects.md`) and a changelog fragment.

Tests. Store and API tests for an effort with no model, the effort outliving a model change, and the move from the old
column. Web unit tests for the new order and `agentDefaults`. Browser: `account.e2e.mjs` and `account-profile.e2e.mjs`
rewritten for the page, `chat-default-effort.e2e.mjs` for the star clearing both.

Left out. Cline's default model still belongs to its saved billing source. Project settings, the Factory's crew and
stage overrides and Gaffer's own providers are unchanged: they are the overrides this page sits under.
