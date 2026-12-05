## MCP-SYNC-STATUS-1: an agent can read whether a change reached each machine, and retry, keep or archive (5 December 2026)

Why. After adding, restoring or archiving a skill an agent had no way to see whether the machines caught up, which
skills failed and why, or which skills had turned up on a machine without being in the library (audit finding G-5).
The Sync page could do all of it; MCP could do none of it.

What changed.

- Two tools on both surfaces: `reet_get_sync_status` (read-only) returns `machines`, `work`, `active` and
  `new_on_machines` (the route's `activity` is left out for size). `reet_sync_action` (write, destructive) takes
  `action` retry, keep or archive, `names` (1 to 100), `agent_id` (retry) and `from` (keep). npm: `mcp/src/server.ts`
  after `list_machines`; hosted: `executeMCPSync` in `internal/api/mcp_server.go`. `mcp/README.md` and
  `internal/api/mcp_tools.json` (regenerated) list them.
- `internal/api/mcp_access.go` allows `GET /api/v2/sync/skills`, `GET /api/v2/skills/new`,
  `POST /api/v2/sync/skills/retry` and `POST /api/v2/skills/new`.
- `retrySyncSkills` now answers with codes: 404 `machine_not_found` (new `errMachineNotFound`), 400
  `invalid_argument` with field `names`, 409 `conflict`. The `error` field is unchanged, so the web reads it as before.
  Both surfaces already pass a coded response on as "HTTP n [code]: sentence", so a refused retry or keep reaches the
  agent as the route's own sentence, not "check resource IDs". Keep and archive refusals already carried codes
  (`not-new`, `choose-copy`).
- Tool counts: 59 to 61 in total, 22 to 23 for a read-only connection, 11 to 12 for a viewer (`mcp_test.go`,
  `mcp/test/*.mjs`, `docs/mcp.md`).
- Not built: pause and resume, editing a skill's text, History and Put back, Skill insights over MCP.

Checked.

- `TestMCPSyncStatusAndAction` failed first with "unknown tool", then passed; the npm protocol test covers the same
  refusals. `npm test` in `mcp/`, `go build ./... && go vet ./...` and `go test ./internal/api -run 'TestMCP|TestSyncSkills|TestRetry'` pass.
