## AGENT-MODELS-ALL-1: real models and efforts wherever an agent is chosen (30 December 2026)

Why. Account > Agents said "The saved lists have no models for this agent", and offered efforts that the model did not
take. Only OpenCode could list its models. The other five answered `unsupported`, and that answer was kept for ever.
Efforts came from one fixed list per agent. The picker opened upwards, squeezed into the room above its button.

What changed.

- `terminalhost/catalogue.go`, `models_parse.go`: Claude Code, Codex, Cline, Antigravity and Copilot list their models
  too, each through its own command, with the name, efforts and billing sources it gives. `docs/agent-models.md` has the
  table.
- `terminalproto/models.go`: `models-detail-v1` carries the detail, `signed_out` and replies up to 48 KiB. An older
  peer gets what it got before.
- `api/models.go`: a list is fresh for 24 hours and a failure for 5 minutes. "Unsupported" and "switched off" are asked
  again, and so are "signed out" and "not installed".
- `web/src/lib/launch/SlotPicker.svelte`: opens where there is room, keeps its filter still, matches words in any order,
  marks the current choice, and takes an exact name on Enter. `combobox.ts` (Factory, crew, Prompts) matches the same
  way.
- `modelEfforts` in `models.ts` is the one place efforts are narrowed to the model. In a chat the model's own list wins
  over the agent's description, as it does in `gaffer/outcome_effort.go`.
- `reet_list_crew_options` gives a model's own efforts and pages through every model of one agent.

Not done.

- Gaffer's own provider, chat and floor review keep a fixed effort list for each kind of provider. Two providers report
  levels per model; carrying them changes the provider interface and three pickers.
- `ultra` can be chosen for a start or a stage, but not saved as a default: terminals share the default and cannot take it.
- `stageChoice` in `gafferOutcome.ts` still writes "xhigh" in its sentences about what a session reported.

Not checked. A real signed-in account for any agent, macOS, and whether a live Antigravity chat accepts `xhigh` or
`max`: its model list gives them, its chat was last probed at low to high. A Factory stage steps down if it is refused; a
chat started by hand says so and does not start.
