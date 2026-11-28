- **Work orders suggest a crew the machine can run, and keep your backups**: **Copy prompt for an outside agent** now
  lists the agents, models and efforts the project's machine can run, so the agent suggests only those (MCP clients
  read the same list with `reet_list_crew_options`). A work order may name backups (`heavy=claude/opus/high > codex`)
  and give a tier its reason (`code=heavy (parses untrusted input)`); a suggested tier keeps your saved backups unless
  it names its own, and the reason is shown as the work order's, in the plan review and on the Factory page. The work
  report says what each stage ran on and whether it was applied. A new switch under Account → MCP access, **May choose
  the crew for Factory work**, off by default, lets one connection's work order choose the crew when it starts an
  outcome, only with what the machine can run; your saved crew is never changed.
