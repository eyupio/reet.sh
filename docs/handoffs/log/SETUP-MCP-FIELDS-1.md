## SETUP-MCP-FIELDS-1: a setup snapshot keeps an MCP server's switches and leaves out a server with no address (5 December 2026)

Why. A snapshot kept only an MCP server's type, command and arguments. A server a person had switched off came back
switched on, and one with a timeout lost it. A remote server whose address was not selected (addresses need the
credentials choice) was kept as a bare entry with nothing to start it.

What changed.

- `mcpExportPolicy` (`internal/setup/policy.go`) also includes `enabled`, `disabled`, `enabled_tools`,
  `disabled_tools`, `startup_timeout_sec`, `tool_timeout_sec` and `timeout`.
- `selectMCPContent` (`internal/setup/snapshot.go`) keeps a declaration only when `command`, `url` or `httpUrl` is among
  its selected fields. Others are counted in `snapshotMCPSelection.incomplete`, and the preview lists them under the
  omission reason `mcp_server_incomplete`.
- `TestSnapshotSelectionAppliesPolicyWithoutLeakingValues` now expects the address-less remote server to be left out
  when credentials are not selected.

Checked.

- `TestMCPSelectionKeepsSwitchesAndDropsServersWithoutAnAddress` failed to build before the change (no `incomplete`
  field) and passes now.
- `go test ./internal/setup`, `go build ./...`, `go vet ./internal/setup`.

Not checked.

- The field names come from the agents' documentation. `enabled` was not confirmed on an installed OpenCode or Codex.
- Not tried on a restore between two real machines.
