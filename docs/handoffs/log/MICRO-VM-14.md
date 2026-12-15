## MICRO-VM-14: a session on a VM names its machine (15 December 2026)

Why. The first half of part 2 of `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`: "The session,
wherever it is listed, says its host's name and **in a VM**." The web looks a session's machine up in the list it
reads from `GET /api/v2/terminal/machines`, and that list leaves VMs out on purpose, so a session on a VM read
"Unavailable machine" (or its machine's id), could not reconnect a chat, and had uploads, command history and
Continue off. The choice at start (the next slice) is of no use while the session it starts reads like that. The plan
is `docs/superpowers/plans/2026-12-15-micro-vm-session-machine.md`.

What changed.

- The route answers a second list, `vms`, beside `machines` (`terminalMachines` in `internal/api/terminal.go`). A
  VM's item is a machine's with `parentId`; a destroyed VM's kept record (MICRO-VM-13) also has `gone: true` and is
  never `ready`. `machines` is unchanged, so nothing that offers machines offers a VM.
- `terminalFleet` (`web/src/lib/terminal/api.ts`) reads both lists; a controller that names no VMs is an empty
  list. `sessionMachines` (`web/src/lib/vmHost.ts`) joins them, naming each VM `<its host's name> · in a VM`, or
  `… · in a VM, destroyed`. The host's name is the record's name after its first dot, so a renamed host and a record
  that gave up its name both read right.
- The joined list is used only where the machine of a session that exists is looked up: the workspace (the chosen
  session's machine, chat reconnect, Continue, the side pane, the session screen), the session navigation (names,
  pull request signals, the menu's rename and end), the Sessions page (names and the actions' server check) and Home
  (the board's names and offline word, Continue working's group names, what waits). Every start control, picker,
  machine group, first-run prompt and count still reads the machines alone.
- With a VM's session open, the workspace's "New session" chooser and its quick new-terminal control no longer name
  the session's machine as where a new one starts (`startMachine`): they name a machine or none.

Checked. `TestTheMachineListNamesVMsApart` (none, one, and a destroyed one with a session) and the changed
`TestALookupByIdStillFindsAVM` in `internal/api/vm_listings_test.go`; `sessionMachines` in
`web/src/lib/vmHost.test.mjs`; and a new browser suite, `web/tests/vm-session.e2e.mjs` (in
`web/tests/ci-terminal-ui.txt`), at 390 and 1440 px, light and dark: the Sessions page, a VM's session screen with a
live terminal, a destroyed VM's session, Home's board and Continue working, no record name, id or "Unavailable
machine" anywhere a person reads, and Start an agent offering the machines alone. Each was written first and seen to
fail. `npm run check` passes, and so do the suites that pin these pages for machines: `sessions`, `sessions-phone`,
`session-workspace`, `terminal-phone`, `home`, `session-board` and `start-agent`.

Not checked. Nothing here ran against a real VM: the session in the suite is a synthetic answer.

Left.

- Jump, Desks and Activity still name a VM's session by their old fallback.
- The session navigation capitalises its status line, so a VM there reads "Studio · In A VM".
- Two VMs on one host read the same; the Sessions page's Machine filter then lists the name twice.
- With a VM's session open and the navigation closed, the quick new-terminal control is off. A terminal on a VM
  that exists is not offered anywhere yet.
- The health report still leaves VMs out, so a VM's session is never called offline from it.
- The choice at start is next: Start an agent and Home's launch bar.
