## PRESET-PARITY-1: the model, effort and source a person presets are the ones an agent starts with, and a refusal says its real fix (5 December 2026)

The commits after `58eddab` on this branch make what a person sets before a start (in the launch bar, Home, the backlog,
saved prompts, a default, a Factory stage) reach the agent, or say plainly why it did not.

What changed.

- Continue keeps the session's effort, including a level above high where the agent offers it. A continued chat keeps
  its effort too.
- A refused launch option now says its real fix, in one of three sentences: "Update reet on that machine to use that
  option.", "Update {Agent} on that machine to use that option.", "That agent doesn't take that option." A project
  run's refusal names the agent.
- The backlog composer starts from the agent's favourite default model and effort, and follows a change of agent.
- Cline's default source goes with every Gaffer start (launch bar, Home, backlog), and a backlog item stores it.
- A chat effort is offered only where the agent's chat has one (`terminalproto.ChatTakesEffort`, mirrored as
  `chatEffort` in `web/src/lib/catalogue.ts`). Cline's chat offers none. A Factory stage or a stored backlog item on
  Cline with an effort starts without it instead of failing.
- A default can keep a level only the chat offers (for example Codex on xhigh). "Make default" in a chat sends it, and
  says "Saved the model as the default. reet could not keep {effort} as a default for {Agent}." when less was kept.
- The backlog API refuses a terminal effort the agent has no mapping for (422, field `effort`). Saved prompts refuse an
  unknown agent or an invalid effort (422). A retired agent is cleared from saved prompts with its model and effort.
- This task: `TestWebCatalogueMatchesTheLaunchTable` checks the web agent table against the launch table (same enabled
  agents in the same order, the same terminal effort levels, and `chatEffort` against `ChatTakesEffort` for agents that
  have a chat; Copilot has none and is not compared on that column). `TestEveryLaunchEffortHasArguments` checks that
  every level a launch table accepts has arguments in `terminalhost.Catalogue`, and that Claude Code's `xhigh` and `max`
  are `--effort xhigh` and `--effort max`. The MCP `agent` enums of `reet_start_outcome` and `reet_check_work_order`
  now include Antigravity (Copilot stays out: it has no chat), and `mcp_tools.json` is regenerated. The Factory's
  effort ladder orders `ultra` above `max`, so a stage asked for `ultra` is stepped down, not unknown.

Why. The audit (AGENT-COMPAT-AUDIT-1) found presets that were dropped, shown where the agent had no such setting, or
refused with a sentence that named the wrong fix. The backlog API now answers 422 for a terminal effort the launch
table has no mapping for, so the web must never offer one; the table test keeps the two from drifting. The two tables
agreed when the test was first run, so no web entry changed.

What was checked. Go tests of `internal/terminalhost`, `internal/terminalproto`, `internal/gaffer` and `internal/api`,
`go build` and `go vet`, `npm test` in `mcp/` (which includes the tool contract check), and the web unit and browser
checks of the earlier tasks.

Not checked.

- No real agent was run for any of this. The audit's real-agent checks stay with the owner
  (`docs/handoffs/real-agent-checks.md`).
- The `agent` enum of `reet_set_pipeline_stage` still lists four agents, as it did; only the start and check tools
  were changed.
