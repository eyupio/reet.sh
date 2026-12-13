## AGENT-CONTROL-BADGE-2: mark plain sessions an agent drives, and show the agent's app (13 December 2026)

Why. The first badge covered Factory pipelines and their stage sessions only. A plain session that an MCP client was
sending instructions to looked like any other, and the badge could not say which app the agent was.

What changed.

- Go, view-only fields. `GafferOutcome.ControllerClient` is the controlling connection's `last_client` (app and
  version), filled beside `ControllerName` in `Service.outcomeView`. `TerminalSession.DrivenBy` and `DrivenByClient`
  are filled only by `TerminalSessionsForListing`, from one batched query (`mcpDriversFor`) over
  `worker_message_receipts` with `kind='mcp'`, joined to the live connection and to `terminal_chat_queue`.
- "Driven" means an MCP client has queued an instruction into the session. Access alone does not count. Receipts
  that are blocked, and queue rows that were removed or failed, do not count. The newest sender wins; revoking it
  falls back to the one before. A connection with no name reads "Your agent".
- Web: `sessionAgent(member, session)` in `gafferOutcome.ts` picks the pipeline's controller first, then the session's
  `drivenBy`. Used in `InFlight`, `SessionBoard`, `SessionSidebar`, `SessionScreen` and `SessionsPage` (which draws
  its own rows, so it got its own line under the title rather than squeezing titles at 390 px).
- `AgentControl` takes `client` and puts it in the tooltip ("Run by X, an agent connected to reet over MCP as
  claude-code 2.1."). Compact badges now carry a screen-reader-only "Run by" before the name. `PipelineDetail` shows
  the app after the controller's name.

Tests. `TestTerminalSessionsForListingNamesTheAgentThatSentAnInstruction` (newest sender, access alone, revoke).
`gafferOutcome.test.mjs` and `factoryList.test.mjs` cover `sessionAgent` and `orchestratorClient`. `sessions.e2e.mjs`
checks the badge and tooltip on the list, sidebar, header and board. `go test ./internal/store ./internal/gaffer` and
the filtered `./internal/api` run pass, as does the web unit suite (153 files).

Not checked. The full `go test ./...` was not run, only those packages. `home-waiting.e2e.mjs` and
`factory-controller.e2e.mjs` pass. Home's `StageGlance` and
`PipelineDetail` client text was built and type-checked but not looked at. The listing now does one extra query per
session list request; it is indexed by session but was not timed with a large library.
