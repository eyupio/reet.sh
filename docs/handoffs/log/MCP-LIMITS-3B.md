## MCP-LIMITS-3B: MCP starts take the person's last limits, kept on the server (19 December 2026)

A route of stage 3B in [the roadmap](../../roadmap.md). It resolves where an MCP start's limits come from (finding 3 of
[start-matrix.md](../start-matrix.md)). The owner chose the rule: the person's saved limits, else 12 and 24, with no caller override.

- When New Factory outcome saves an outcome (`POST /api/v2/gaffer/outcomes`), the controller now keeps its review budget and hours on
  the account. These are two new `user_profiles` columns, `factory_max_reviews` and `factory_hours`, added the way the other profile
  columns are. They are written by `SetFactoryLimitsFor` and read by `FactoryLimitsFor`.
- `reet_start_outcome` used to save a fixed 12 reviews and 24 hours. They now take those kept limits
  (`factoryLimits`), or 12 and 24 when there are none or they are out of bounds. A client still cannot name limits.
  Pipelines added to an outcome keep that outcome's limits, as before, and leave the kept limits alone: an add chooses no limits
  (review fix).
- `reet_check_work_order` answers `limits.from`: "your last New Factory outcome" or "reet's default". `factory-contract/mcp.md` and the
  tool description say where the limits come from.

The browser dialog still remembers its own limits in browser storage, as before. Templates keep their own limits.

**Checked:** `go vet ./internal/api ./internal/store`. `go test -race` of the matrix and the MCP and Factory tests.
`TestStartMatrixMCPTakesThePersonsLastLimits` fails without the save on create. `npm test` passes in `mcp/`, and the tool export is current.

**Not done:** the dialog does not yet read the kept limits from the server; it uses its own browser copy. No microVM code was touched. No
real agent or machine was used.
