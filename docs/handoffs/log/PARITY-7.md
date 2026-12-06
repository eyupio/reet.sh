## PARITY-7: an old Claude Code adapter is refused with its install command (6 December 2026)

Finding PAR-7 of the agent-compatibility audit, the part that could be built without new machine evidence.

- `ClaudeCandidate` gains the `UpdateHint` Codex already had, so a start refused below 0.99.1 names
  `claude-agent-acp`, the minimum and `npm install --global @agentclientprotocol/claude-agent-acp@0.99.1`.
- `chatAdapterHint` (web/src/lib/chatAdapter.ts) also speaks for an `incompatible` Claude or Codex descriptor:
  the version found, the minimum and the install command. No chat is offered for it, as before.
- `agentsoftware` names the managed binary after its tool (`Current`, `InstallStaged`, rollback, recovery),
  not `opencode`. Nothing changes for OpenCode, the only tool reet installs.

Not built: before a start a machine reports a version for OpenCode only (`structuredAgents` in
internal/scan/agent_terminal_control.go). Claude Code's and Codex's `MinVersion` is the adapter's, and nothing
reads the adapters' package.json today; Cline and Antigravity have no package evidence either. The `version`
field already exists, but reading those versions is new machine evidence, so the web's `incompatible` hint
stays dormant for Claude and Codex until it is added; until then they meet their floor when the start is refused.
Managed installs stay OpenCode on Linux amd64: every other agent needs a pinned, hashed artifact set that only
a real install can establish.
