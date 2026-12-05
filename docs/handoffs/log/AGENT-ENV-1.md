## AGENT-ENV-1: reet keeps the Claude Code environment it used to strip (5 December 2026)

Why. A Claude Code API key scoped to an organisation rather than a workspace must send an
`anthropic-workspace-id` header on every request, and Claude Code only sends it through
`ANTHROPIC_CUSTOM_HEADERS` (its `ANTHROPIC_WORKSPACE_ID` is for workload identity federation and does not add the
header). reet builds the tmux and agent services from a small environment allowlist, so an agent start launched
directly by tmux, and Gaffer's Claude adapter, both dropped the variable and Claude Code answered `400 This API key
is not scoped to a workspace`. The interactive client also needs `CLAUDE_CODE_ENTRYPOINT`, which sets how Claude Code
classifies the session, or it is billed as interactive Claude Code and the plan's monthly API credit does not cover it.

What changed.

- `safeEnvironment` and `validateEnvironment` (`internal/terminalhost/service.go`) now keep `ANTHROPIC_CUSTOM_HEADERS`
  and `CLAUDE_CODE_ENTRYPOINT` from the shell that installs or refreshes the services, so the tmux server an agent
  start inherits from carries them. The existing refusals stay: `ANTHROPIC_BASE_URL`, `ANTHROPIC_AUTH_TOKEN`,
  `CLAUDE_CODE_USE_*`, `CLAUDE_CONFIG_DIR`, `ANTHROPIC_MODEL`, SSH agents and cloud tokens are still dropped by the
  Claude adapter, and `REET_TOKEN` and `SSH_AUTH_SOCK` are still dropped from the service units.
- `ClaudeCandidate.EnvAllowlist` (`internal/acpagent/claude.go`) forwards the same two variables on top of
  `ANTHROPIC_API_KEY` and `CLAUDE_CODE_OAUTH_TOKEN`, so a Gaffer Claude chat gets them when the agent service already
  has them.
- `docs/structured-sessions.md` records the two extra variables the Claude adapter forwards.

Checked.

- `TestValidateEnvironmentAllowsOnlySafeKeys` now proves both variables survive validation while `REET_TOKEN`,
  `SSH_AUTH_SOCK`, newline values and no-equals entries are still refused.
- `TestSafeEnvironmentForwardsClaudeVariables` proves `safeEnvironment` picks both up from the process environment.
- `TestClaudeCandidateEnvironment` now proves both are kept by the Claude adapter while the provider redirects,
  `OPENAI_API_KEY`, `SSH_AUTH_SOCK` and `GH_TOKEN` are still dropped.
- `go build`, `go vet` and the two focused test files pass locally.

Not checked.

- Not tried against a running reet agent after `reet agent service install`; the machine must set the two variables
  in the shell that installs or refreshes the services for them to reach the generated units.
- The interactive billing classification behind `CLAUDE_CODE_ENTRYPOINT=sdk-cli` is an Anthropic-side behaviour and
  could change; the variable is forwarded, not interpreted by reet.
