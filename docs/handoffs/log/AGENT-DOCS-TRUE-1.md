## AGENT-DOCS-TRUE-1: the agent docs, comments and the trust refusals say what the code does now (2026-12-05)

Audit section 7 of `docs/research/agent-compatibility-audit.md`, checked bullet by bullet against the code.

Changed.

- `docs/structured-sessions.md`: a Gaffer session is reopened from the restart record when reet restarts; switching is
  for every agent with a chat; the nonexistent **Restart in another interface** control is now the header's Terminal and
  Chat buttons; AGY can be switched but has no in-place reconnect.
- Trust refusals: the reconnect refusal says "agent plugins"; a create refusal names the session's agent
  (`terminalproto.ToolName`); the web fallback says "agent plugins". Tests, the e2e sentence and the doc row follow.
- `docs/agent-models.md`: OpenCode listing may call out, because reet does not set `OPENCODE_DISABLE_MODELS_FETCH`.
- `docs/factory.md` no longer uses Copilot as the example of a plan judged by its tightest window, as the comment in
  `internal/gaffer/outcome_balance.go` no longer does.
- `docs/terminal-workspace.md`: the per-agent skill install is replaced by what the picker does (**Keep**).
- Agent lists: `README.md`, `docs/quick-start.md`, `docs/index.md`, `docs/start-agent-session.md`, `docs/cloud.md`,
  `docs/roadmap.md`, the Continue session line in `README.md`, `docs/run-claude-code-on-a-vps.md` (resume), `docs/gaffer-ai.md` (plan allowance).
- Comments: `session_mode.go`, `chat_registry.go`, `chat.go`, `claude.go`, `spec.go`, `codex.go`, `accounts.go`,
  `catalogue.go` (three-tool contract), `outcome_balance.go`.
- `docs/research/structured-adapters/probe-report.md`: the Codex resume line says what is and is not measured.

Already true. `docs/usage.md`, `SwitchModeDialog.svelte`, the shared terminal view's version, `docs/agent-accounts.md`
lists, and the Cline effort comments in `launchBar.ts` and `StartAgentDialog.svelte` (Cline's chat does drop effort:
`ChatTakesEffort` is false for it).

Waits. `docs/research/cline-acp-probe.md` waits for RC-2, a check against a real agent.

Not checked. No real agent was run; `mkdocs build --strict` passed.
