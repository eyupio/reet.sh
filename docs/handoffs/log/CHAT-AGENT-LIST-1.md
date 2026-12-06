## CHAT-AGENT-LIST-1: Antigravity can be chosen for Factory work over MCP, and the chat agents have one list per language (5 December 2026)

Why. The web already offered Antigravity as a Factory agent, but the `agent` choice of `reet_start_outcome`,
`reet_set_pipeline_stage` and `reet_check_work_order` listed only claude, codex, opencode and cline, so an outside agent
could not pick it. The list of chat agents was also written out six more times (one `switch` in Go, one `case` list in
the Gaffer context and five arrays in Svelte files), each free to drift from the others.

What changed.

- `internal/terminalproto/acp_agents.go`: `chatAdapter` now reads an ordered table (`chatAdapters`), and the new
  `ReviewedChatTools()` returns its tools: claude, codex, opencode, cline, antigravity.
- `internal/gaffer/context.go`: the worker named in a context's session status is `unknown` unless
  `terminalproto.ReviewedChatTool` accepts it, instead of its own `case` list.
- `mcp/src/server.ts`: the three `agent` enums gain `antigravity`; `internal/api/mcp_tools.json` was regenerated. The
  embedded server reads that file, and nothing else in Go validated the agent by name, so there is nothing more to change
  there. The tool count is unchanged.
- `web/src/lib/catalogue.ts`: new `CHAT_AGENTS`. `GafferOutcome`, `GafferCrewSettings`, `AddPipelines`, `StagePanel` and
  `StageInspector` import it instead of keeping an array (all five held the same five ids in the same order, so what a
  person sees is unchanged). `draftOptions.ts` keeps its own copy because its test loads it without imports.
- Tests: `TestReviewedChatToolsIsTheOneList` holds Go, `catalogue.ts` and `draftOptions.ts` to the same five;
  `TestMCPAgentChoicesAreTheChatAgents` holds the three MCP schemas to the Go list.

Checked. The two new tests fail first (undefined function; enums of four) and pass after. `npm test` in `mcp/`, the
terminalproto, gaffer and MCP tests in `internal/api`, `catalogue.test.mjs`, `draftOptions.test.mjs` and `npm run check`
in `web/`.

Not checked. Starting an outcome on Antigravity through a real MCP client on a machine that has `agy`; the start path
itself was already open to it from the web.
