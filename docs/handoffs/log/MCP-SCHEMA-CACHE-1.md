## MCP-SCHEMA-CACHE-1: an MCP request no longer resolves every tool's schema again (22 December 2026)

Why. Found while profiling the Go shards (CI-FASTER-1). `hostedMCP` builds an `mcp.Server` for each request and hands the
SDK a `SchemaCache`, but that cache is keyed by `*jsonschema.Schema`, and the 68 tools' schemas were the maps
`mcp_tools.json` was read into. It never held one, so each request parsed and resolved both schemas of every tool offered.

What changed.

- `mcpToolDefinitions` parses each schema once as it loads (`mcpSchema` in `internal/api/mcp_server.go`), so the cache holds
  them after the first request.
- `mcpInputSchemas` and Gaffer's own version of `reet_start_agent_session` use the parsed schema, and no longer turn it to
  JSON and back.

What clients see. `tools/list` says the same with its keys in another order. Input schemas are otherwise equal to the file's.
In output schemas an empty subschema, `{}`, is now written `true`, which means the same in JSON Schema (anything is allowed):
`additionalProperties` in 38 tools, and two nested fields of one. No tool's top-level property is written that way, which a
strict client could refuse.

Checked.

- A small read (`reet_list_tags`) over HTTP, 100 calls in a row without the race detector: 66 ms a call before, 8 to 9 ms
  after.
- `TestMCPToolSchemasAreTheKindTheSDKCachesAndSayWhatTheFileSays` fails on the old code, and holds every tool's input and
  output schema to the file's, allowing only `{}` as `true`.
- `internal/api` under the race detector: 1,423 of 1,424 tests pass, and no race is reported. The other,
  `TestInspectOfAHeldSkillWithNoReceiptSaysWhenItChanged`, uses no MCP and fails the same way on `main` when Gaffer's
  outcome supervisor looks at the wrong moment; it is now in `docs/handoffs/flaky-tests.md`. It passed 160 of 160 reruns.
- `cmd/reet` tests, `npm test` in `mcp/` (20 pass) and `go vet` for `internal` and `cmd`.

Not checked: a real agent client against the new `tools/list`.
