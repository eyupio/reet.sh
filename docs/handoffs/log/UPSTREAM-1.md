## UPSTREAM-1: descriptors list only options reet sets; upstream offers and COPILOT_ALLOW_ALL decided (6 December 2026)

Why. The agent-compatibility audit (`docs/research/agent-compatibility-audit.md`) found options declared and never
controllable (RUN-7), upstream offers reet does not use (UP-6), and an unchecked Copilot variable (UP-7).

RUN-7, decided: stop declaring.

- Claude's `fast` and `ultracode` and Codex's `fast-mode` and `collaboration_mode` are gone from the `Options` of
  `internal/acpagent/claude.go` and `codex.go`. Nothing read them: the controller and the web client use only the
  `thought_level` row, and `readSettings` (`internal/acpagent/controls.go`) drops every other category. Making one
  controllable is not a one-row addition: the live controls carry `model`, `thought_level` and `provider` only, and a
  new control needs UI and a measured read-back.
- So no stale row is left to move to `speed` (the category both `fast` options moved to upstream). Moving it would also
  have broken older controllers, whose `validAgentOptionCategory` refuses an unknown category and with it the whole
  descriptor. The `model_config` and `collaboration_mode` categories stay valid on the wire for older connectors.
- Typed questions stay as they are: no descriptor claims `Questions`, so nothing promises them, and turning them on is
  questions as forms (UP-6, needs a real run).
- Test: `TestDescribeAgentOptionValues` (acpagent) now wants only the effort rows. Docs: `docs/structured-sessions.md`,
  `docs/roadmap.md`.

UP-6, decided: each is an offer, not a defect. Nothing built, as each changes what an agent does and needs a real run.

- Options at `session/new` (Claude adapter `configOptions`): reet sets the model and effort after open and reads each
  back, refusing the chat if not confirmed, so today's path is correct.
- `INITIAL_AGENT_MODE` (Codex adapter): reet switches to `read-only` and refuses a chat the adapter does not confirm in
  it, including one that starts in a permission profile's mode.
- Questions as forms (Codex adapter, Copilot): reet does not advertise forms, and a question that arrives anyway is
  cancelled. Copilot has no Gaffer chat.
- `cline --acp --thinking <level>`: would set one effort for the whole process; behaviour not measured.

UP-7, finding: a connector's `COPILOT_ALLOW_ALL` cannot reach a Copilot terminal. The tmux server starts with
`safeEnvironment()` (an allowlist), `update-environment` is empty, the service unit's environment goes through
`validateEnvironment` (the same allowlist), and the agent's argv is run by tmux directly, not through a login shell. No
launch variable was added. Test: `TestCopilotAllowAllNeverReachesALaunch` (terminalhost) pins it; it fails if the
variable is added to the allowlist.

No changelog fragment: nobody running reet sees the removed rows.
