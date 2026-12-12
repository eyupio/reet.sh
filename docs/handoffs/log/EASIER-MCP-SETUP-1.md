## EASIER-MCP-SETUP-1: connect, test and identify an MCP client (12 December 2026)

Why. Account → MCP access gave one URL and a copy button, so a person had to work out each client's config from its
own documentation, could not tell whether the server answered, and could not see which client a connection was.
The page now gives copy-paste config per client, tests the connection in place and records the client's own name.

What changed.

- `web/src/lib/mcpClients.ts`: the five client configs (Claude Code, Claude Desktop, Cursor, VS Code, generic JSON),
  built from the account's endpoint. `web/src/lib/MCPAccess.svelte` adds the wrapping client selector, the config
  block and its copy button, and a **Test connection** button beside the URL. The button is idle, `Testing…`
  (disabled, `aria-busy`), passes in a `role="status"` region, or fails with a plain reason and **Retry**.
- `internal/api/mcp_access.go`: `POST /api/v2/mcp/test`, signed-in browser only. It creates no token and no row:
  it builds a synthetic read-only browser access for the person, counts the tools that access would get and makes
  one read through the same tool path. `MCPTestResult` is `{ok, message, toolCount}`.
- `internal/store/store_mcp.go`: `last_client TEXT NOT NULL DEFAULT ''` added by the existing column loop;
  `MCPConnection.LastClient`, filled by the connection reads; `SetMCPConnectionClient` writes it best effort.
- `internal/api/mcp_server.go`: the client's `clientInfo.name` and version are recorded on initialize (and on the
  newer `server/discover` request) for stored connections, clipped to 100 characters; a write failure never fails
  the connection. Added server instructions telling a client to explain a refusal and name the switch. Tool
  selection is factored into `mcpToolsFor`, shared by the server and the test.
- Factory refusals for crew, control, merges and decisions now name the switch and say
  **Account → MCP access, Factory access**.
- `docs/mcp.md`: the client config table, the test button and the last-client column.

Tests. `internal/store` migration for `last_client` and its write; `internal/api` test endpoint (pass, paused,
cross-origin) and last-client recording through a real MCP session; `web/src/lib/mcpClients.test.mjs` for the five
configs and the JSON shapes. `go build ./...` passes.

Not checked. The browser suite and light/dark screenshots at 390 px and desktop were not run in this stage; the
layout relies on the existing wrapping and coarse-pointer rules. Claude Desktop keeps using `mcp-remote` because its
local config file takes a command, not a remote URL.
