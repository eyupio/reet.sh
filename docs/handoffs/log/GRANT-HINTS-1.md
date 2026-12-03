## GRANT-HINTS-1: the session grant tools say what is missing and where to grant it (3 December 2026)

Why. Testing the Factory over MCP, `reet_list_context_access` and `reet_list_worker_access` both answered `scopes: []` with
nothing to say what to do, and a refused read or message said "Context access is not allowed for this connection or data
policy" whichever grant was missing. A refused worker message even said "Context access". Getting from there to a working
grant took several round trips with the person, who had to guess which dialog, which connection and which session.

What changed.

- `ErrContextForbidden` (`internal/gaffer/context.go`) says access is granted per connection and per session, names the
  Session access dialog under Account → MCP access, and says to choose a running session. It is the same error for both, so the web dialogs and the MCP tools read the same.
- An empty `reet_list_context_access` or `reet_list_worker_access` result carries a `note` with the exact clicks. A list
  with a grant has no note.
- `docs/mcp.md` says so.

Checked.

- `TestContextMCPAndBrowserGrantsRemainSeparateAndRecheckAccess` and `TestWorkerMessagingHTTPAndMCPRequireSeparateGrants`
  failed before the change (no note; the refusal did not name Worker access) and pass after it.
- The Go packages `gaffer`, `api` and `store` pass.
- The MCP protocol test (`mcp/test/protocol.test.mjs`) asserted that an empty `reet_list_context_access` is exactly
  `{scopes: []}`; CI caught it, and it now asserts the scopes and that the note names Session access, over the hosted
  server and the stdio bridge alike. `npm test` in `mcp/` passes (18 of 18).

Not checked. Not tried against dev.reet.sh, which runs the controller from before this change.

Left for later. Nothing: the dialogs are one (GRANT-DIALOG-1).
