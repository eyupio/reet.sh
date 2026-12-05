## MCP-LIST-SHAPES-1: hosted list changes answer with the short reply the npm package gives (5 December 2026)

Why. Over the hosted MCP server, `reet_update_list` and `reet_remove_list_skill` passed the list route's whole reply
back, skills included. On a list of about 200 skills that is over the 25,000-character cap, so the agent was told "the
change succeeded, but its response exceeds 25,000 characters" for a change that had applied. The npm package already
answers both tools with a short reply (audit finding G-6).

What changed.

- `executeMCP` (`internal/api/mcp_server.go`) trims the reply beside the existing `reet_add_list_skill` case:
  `reet_update_list` returns `{id, name, description, skillCount}` and `reet_remove_list_skill` returns
  `{id, name, skillCount}`, the shapes in `mcp/src/server.ts`.

Checked.

- `TestMCPHostedListWritesAnswerShort` builds a list of 200 skills and failed with the cap error before the change;
  `go test ./internal/api -run TestMCP` passes.
