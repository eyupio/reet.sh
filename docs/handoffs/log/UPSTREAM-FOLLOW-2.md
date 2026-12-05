## UPSTREAM-FOLLOW-2: Codex, Cline, Copilot and Antigravity terminal launches can now carry the higher effort levels their CLIs take (2026-12-05)

What changed.

- Codex takes `xhigh` and `max` (`-c model_reasoning_effort=<level>`), Cline `xhigh` (`--thinking xhigh`), Copilot
  `xhigh` and `max` (`--reasoning-effort <level>`) and Antigravity `xhigh` and `max` (`--effort <level>`). The levels
  are in the three tables that must agree: `launchAgents` in `internal/terminalproto/agents.go`, `Catalogue` in
  `internal/terminalhost/catalogue.go` and `web/src/lib/catalogue.ts`.
- They are gated as Claude Code's `xhigh` and `max` are: a level beyond high is sent only to a machine that negotiated
  `effort-levels-v1`, so an older machine is never sent one it would refuse. `ultra` stays chat only. `none` and
  `minimal` are not added, because no effort chosen already means the agent's default.
- The help-text test now ignores a full stop after a value in captured help (Cline's help ends its list with
  "xhigh."). Tests that pinned Codex and Cline as refusing `xhigh` or `max` now expect them, and use Cline `max` and
  OpenCode for the agent that does not take a level.

Why. These four agents accept higher levels than reet offered. Cline, Copilot and Antigravity name them in the captured
help; Codex has no help line and its published binary's model catalogue lists them per model.

What was checked. `go test ./internal/terminalhost ./internal/terminalproto ./internal/api`, `npm run check` in `web/`
and `web/tests/launch-options.e2e.mjs`, with a launch argv test per new level.

Not checked: no real agent was run; RC-9 (each level started and confirmed in the agent's TUI) is open. A model that
lacks a level may refuse or clamp it; the Copilot help says supported levels depend on the model.
