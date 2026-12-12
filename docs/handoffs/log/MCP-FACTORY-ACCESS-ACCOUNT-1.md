## MCP-FACTORY-ACCESS-ACCOUNT-1: Factory access is the account's, not each connection's (12 December 2026)

Why. Four switches (control outcomes, choose the crew, answer agents and decide deliveries, approve merges) were set
connection by connection. A new OAuth client, such as a web client, started with all of them off, and the person had to
find it on the page and tick each box before it could do anything in the Factory. The first real controller run was
refused for exactly that.

What changed.

- `internal/store/store_mcp.go`: the four switches are columns of `mcp_access` (one row per account), read as
  `FactoryAccess` with `MCPFactoryAccess` and `SetMCPFactoryAccess`. Every read of a connection (list, one, credential
  check) takes them from the account and clears them on a read only connection or reet's own session connection, so the
  enforcement in `gaffer_factory_mcp.go` is unchanged. The per-connection setters are gone; the old `mcp_connections`
  columns stay, unused.
- Migration, fail closed: an account keeps a switch only when every live management connection had it. Nothing gains
  power; an account whose connections disagreed has to turn it on once.
- `internal/api/mcp_access.go`: `GET /api/v2/mcp` returns `factory`; `PATCH /api/v2/mcp` takes `factory` (browser
  only, refused for viewers). `PATCH /api/v2/mcp/connections/{id}` no longer takes the four fields.
- `web/src/lib/MCPAccess.svelte`: a **Factory access** panel replaces the checkboxes on each connection.
  `GafferOutcome.svelte` reads `access.factory.controlFactory`.
- Refusal messages, `docs/mcp.md`, `docs/factory.md` and the controller skill say the switches are the account's.

Not changed. Roles by person (an admin granting Factory roles to others) and a consent line on the OAuth approval
screen: the account's own switches cover a person using their own connections.

Check. `go test ./internal/store ./internal/gaffer ./internal/api`; `web/tests/account-mcp.e2e.mjs` and
`factory-controller.e2e.mjs` against a built preview.
