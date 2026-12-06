## MCP-FORGET-MACHINE-1: reet_forget_machine says what it ends, counts open sessions and finds enrolled machines (5 December 2026)

Why. `reet_forget_machine` described itself as deleting "scanned environments", but removing a machine also ends its
enrolment, and it found a machine only by its scan reports, so an enrolled machine that had never scanned could not be
removed (audit findings G-4 and F-3). It also said nothing about sessions open on the machine.

What changed.

- Hosted (`executeMCPMachines`, `internal/api/mcp_server.go`): a machine is found by its scan reports or its enrolment,
  ignoring case. The reply gains `enrolled`, `live_sessions` (sessions that still reserve quota, on its enrolments) and
  `projects` (folder projects on that host). With `confirm=true` and open sessions it refuses unless `force=true`,
  after the existing skills check. An unknown name says "No machine with that name. Use reet_list_machines or
  reet_list_environments to find its exact name."
- npm (`forget_machine`, `mcp/src/server.ts`): the same lookup, and `enrolled` from `GET /api/v2/sync`. A personal
  token cannot read sessions or projects, so this side has no open-session refusal.
- Both descriptions and `mcp/README.md` say that the reports go, the enrolment ends and the machine stops receiving
  skills until enrolled again. `internal/api/mcp_tools.json` regenerated with `npm run export-tools`.
- No connection handling here: what Remove machine does to the machine's live connection is #1073.

Checked.

- `TestMCPForgetMachineCountsWhatIsOpenAndFindsEnrolments` failed first with "No environments for that host", then
  passed; `go test ./internal/api -run TestMCP` passes. `npm test` in `mcp/` passes (the protocol test now expects
  "No machine with that name").
