## MCP-MACHINE-FACTS-1: an agent using MCP can read a machine's aliases, sync state and agents, and can rename a machine (5 December 2026)

Why. `reet_list_machines` gave an agent less than the Machines page: no other names, no way it was enrolled, no sync state
and no list of agents. `reet_merge_machines` asked for two known names, so a machine could not be renamed over MCP
although the web can. With `MergeRefused` in place, a rename cannot take another machine's name, so it is safe to offer.

What changed.

- `mcpListMachines` (`internal/api/mcp_machines.go`) adds to each row `aliases`, `enrolled_via`, `sync` (`online` by the
  Sync page's five-minute rule, `state`, `failed`), `tools` and `chat_tools` (agents whose chat adapter is `available`).
  All are arrays or objects, never null. `online` keeps its meaning, a control connection now.
- `reet_merge_machines` (`executeMCPMachines` and the package copy in `mcp/src/server.ts`): only `from` must exist.
  A `to` no report has is a rename and the answer says `rename: true`. An unknown `from` says "No machine or report is
  called <from>. Use reet_list_machines or reet_list_environments to find exact names."
- `mergeMachines` (`internal/api/sync.go`): the two-installed-agents 409 now carries the code `merge_two_agents`, so an
  MCP caller sees its sentence. The `error` text is unchanged for the web and the scanner.
- `docs/mcp.md` and the generated `internal/api/mcp_tools.json` follow. No tool was added.

Not built: one confirm style for the four destructive machine and environment tools. It would break callers, and
`reet_forget_machine` is being rewritten elsewhere.

Checked.

- `TestMCPListMachinesSaysWhatAMachineIsAndCanRun` failed for lack of the five fields and passes. The rename and unknown
  `from` cases are in `TestMCPLocalSkillsAndMachineCleanup`; `TestMergingTwoEnrolledMachinesAnswers409` checks the code.
- `go test ./internal/api -run 'MCP|Merg|Machine'`, and `npm test` in `mcp/`, whose protocol test runs the package's
  merge tool against the Go fixture server (unknown `from`, rename dry run).

Not checked.

- The package copy has no `list_machines` of its own (it throws without a scoped connection), so the new fields were
  checked only through the embedded server.
