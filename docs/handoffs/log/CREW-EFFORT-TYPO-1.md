## CREW-EFFORT-TYPO-1: the work order check notes a mistyped effort, and never blocks it (4 December 2026)

Why. A crew line is `tier=agent[/model[/effort]]`, and a model may hold slashes, so the last part is the effort only when
it is one the agent offers. `standard=codex/gpt-6.1-sol/extreme` (a typo for an effort) is therefore the model
`gpt-6.1-sol/extreme`. Codex's models are not listed on the machine, so the check answered ok with nothing to say, and the
real start failed with "The agent did not use the chosen model". Refusing it was considered and left alone: nothing in the
code says a slash is invalid in a Claude Code, Codex or Antigravity model name (one model rule, `terminalproto.validModel`,
serves every agent), and a false refusal would block a valid start. So the check now only says what it read.

What changed.

- `gaffer.WorkOrderCrewLine(text)` is the line of the `crew:` header in the pasted text, so a note can name it. It is a
  function of the text, not a field of `WorkOrder`, because tests compare the same order read from different pastes.
- `crewNotes` (`internal/api/gaffer_crew_options.go`): for each first choice and backup whose model holds a slash, on an
  agent whose efforts are listed, where the last slash part is not one of them, it returns “Line N, <tier>: “extreme” was
  read as part of the model name ..., not as an effort. <Agent> offers these efforts: ... If you meant one, correct it; the
  start still goes ahead as written.” OpenCode and Cline are never noted (slashes are normal there), nor is a model the
  machine itself lists.
- `reet_check_work_order` with `project_id` adds those notes to its `note`; `ok`, `problems`, `crew.problems` and
  `would_start` are untouched. The paste check (`POST /api/v2/gaffer/work-orders/check`) adds them to its `notes` when the
  order's `project:` names one of the person's projects; the web panel already lists `notes`, so no web change.
- A start is unchanged: it is not refused over this, and runs on the model as written.
- Docs: `docs/mcp.md`, `docs/factory.md`, the factory-contract skill (`mcp.md`, `tiers-and-crew.md`), the tool description
  in `mcp/src/server.ts` and the regenerated `internal/api/mcp_tools.json`.

Checked.

- `gaffer_crew_options_test.go`: a mistyped effort for Codex gives the note with line 4 and leaves `ok` and `would_start`
  true and `problems` empty; a backup is named as one; a valid effort, no slash, and OpenCode's `provider/model` give no
  note; a start with the typo is not refused and runs on `gpt-6.1-sol/extreme`; `crewNotes` gives none for an agent whose
  efforts are not listed, for OpenCode or Cline with efforts listed, or for a model the machine lists; the paste check
  carries the note on line 5 when `project:` names the project. `workorder_test.go`: `WorkOrderCrewLine` with another
  header line before the crew line, blank lines or a code fence before the opening `---`, and with no crew.

Not checked / left.

- A paste with no `project:` line gets no note from the server (it does not know the machine); the web panel does not look
  at the crew options itself.
- The start's own answer does not carry the note: it is in the check.
- Whether Codex with a custom provider ever has a slash in a real model name is not known; if so, the note is a false
  alarm there, which is why it is advice and not a refusal.
