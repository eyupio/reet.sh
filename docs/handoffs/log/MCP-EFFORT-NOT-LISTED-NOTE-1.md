## MCP-EFFORT-NOT-LISTED-NOTE-1: say when an effort cannot be checked (14 December 2026)

Why. Testing the crew options over MCP on dev, `reet_check_work_order` accepted `opencode/opencode/big-pickle/low` and
`.../ultra` with no remark. OpenCode lists no efforts on the machine, so nothing can call a level wrong, and a level an
agent does not offer starts on the nearest lower one or the agent's own default. The person reading the check could not
tell their effort had been left unchecked.

What changed.

- `internal/api/gaffer_crew_options.go`: `crewNotes` adds an advice line, never a problem, for a first choice or backup
  that names an effort for an agent whose machine lists none. The start goes ahead as written, as it did.
- Test: `TestCrewNotesAnEffortForAnAgentThatListsNone`.

Also found while testing (nothing to change): Cline starts with no model named and picks its own; Antigravity is refused
for folder trust, which MCP cannot grant; `antigravity//low` is a syntax error because an effort needs a model before it.

Check. `go test ./internal/api -run 'Crew|WorkOrder'`.
