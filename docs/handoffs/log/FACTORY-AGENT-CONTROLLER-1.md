## FACTORY-AGENT-CONTROLLER-1: your own agent can run a Factory outcome in Gaffer's place (11 December 2026)

Why. An outside agent could already hand reet a plan and steer it over MCP, but Gaffer's model still reviewed every
stage. The person wants their own agent to take Gaffer's seat for an outcome while all the work still runs on their
machines with their crew. Design: `docs/superpowers/specs/2026-12-11-factory-agent-controller-design.md`; plan:
`docs/superpowers/plans/2026-12-11-factory-agent-controller.md`.

What changed (in progress, completed task by task).

- A per-connection switch, **May control Factory outcomes** (`control_factory` on `mcp_connections`), beside the other
  three Factory switches under Account → MCP access. Making a connection read-only turns it off.

Tests. `internal/store/store_mcp_session_test.go` and the MCP access API tests cover the switch's round trip, the
read-only reset and the session-kind refusal.

Not checked. Updated as each task lands.
