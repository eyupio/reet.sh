# VM-TEMPLATE-AGENTS-1: every agent the machine has goes in its microVM template

## What changed

`reet agent vm prepare` with no `--agent` installs each agent this machine has that reet can install, and keeps every
agent the template had, so a rebuild never takes one away. `--agent NAME` (repeatable) names them instead: claude,
codex, opencode, cline, copilot. Node.js 22 is installed once, first, from nodejs.org against its sums; each agent
script then installs with npm (Claude Code with its own installer) and ends with `command -v` of what reet starts,
so a failed install fails the build and the old template stays. Versions: claude-agent-acp at
`acpagent.ClaudeCandidate.MinVersion`, codex-acp at the new `acpagent.CodexAdapterVersion`, OpenCode at
`agentsoftware.OpenCodeReviewedVersion`; Codex, Cline and Copilot at their latest.

The agents are kept as `vmSettings.TemplateAgents`; `TemplateAgent` stays ("claude" or "none") for what reads it.
Status names them, and the next steps say which of the machine's agents the template lacks, with the command.
`reet agent vm setup` builds with Claude Code and the machine's agents, and offers a rebuild when one is missing.
`fence on` rebuilding the template now runs a plain prepare, so it keeps the agents.

Code: `internal/scan/agent_vm_agents.go`. Tests: `agent_vm_agents_test.go`, and the prepare and setup tests.

## Open

- Antigravity is not installable in a VM yet (no package reet has checked), so it is never missing.
- A fenced VM reaches only its allowed hosts: an agent other than Claude Code needs its own host allowed and its
  sign-in handed (`reet agent vm signin set OPENAI_API_KEY`, for one).
