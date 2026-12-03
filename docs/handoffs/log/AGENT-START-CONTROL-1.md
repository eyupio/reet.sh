## AGENT-START-CONTROL-1: a starting agent is not taken for an older one (2026-12-03)

Why. `native service (macos-latest)` failed once on pull request 1036 (root run of
`TestNativeAgentKillKeepsTmuxSession`): `reet agent stop` said "agent is running without local control; stop the
older foreground process". The agent locks its enrollment (`agent.go`) before it opens local control, so in between
`agentRunning` is true and `/status` does not answer. `reet agent status` prints "Agent: running (local control
unavailable; older process)" in that gap, and the test's readiness wait matched any "Agent: running", so it could go
on while the agent was still starting.

What changed.

- `startedAgentStatus` (`internal/scan/agent_daemon.go`) reads `/status`, giving a running agent up to 5 seconds for
  its control to answer. `stopLocalAgent`, `localTerminalAgentNative` and `reet agent status` (via
  `agentControlStarted`, stubbed in `agent_daemon_other.go`) use it. `ReadAgentStatus`, which pages poll, does not
  wait.
- The native test waits for "Agent: running (PID", which status prints only once control answers.

Tests. `TestAStartingAgentIsNotTakenForAnOlderProcess`. The native service tests run only in CI (macOS and Linux
service managers).

Cost. A real older foreground process is now reported after 5 seconds rather than at once.
