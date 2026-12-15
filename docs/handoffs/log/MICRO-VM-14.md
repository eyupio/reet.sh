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
  that gave up its name both read right. It joins only the VMs that one of the page's sessions runs on, so a VM
  with no session is not one more name in a filter or a group.
- The joined list is used only where the machine of a session that exists is looked up: the workspace (the chosen
  session's machine, chat reconnect, Continue, the side pane, the session screen), the session navigation (names,
  pull request signals, the menu's rename and end), the Sessions page (names and the actions' server check) and Home
  (the board's names and offline word, Continue working's group names, what waits). Every start control, picker,
  machine group, first-run prompt and count still reads the machines alone.
- With a VM's session open, the workspace's "New session" chooser and its quick new-terminal control no longer name
  the session's machine as where a new one starts (`startMachine`): they name a machine or none.
- A destroyed VM's session shows no machine setup advice (`setup` in `TerminalWorkspace.svelte`): there is no
  machine to set up, and its name already says what became of it.
- Decided: an ended chat on a VM that still exists offers Continue, and the new session starts on that VM. A kept VM
  is destroyed only by the person, so it is the right place to carry on. No test pins it.

Checked. `TestTheMachineListNamesVMsApart` (none, one, and a destroyed one with a session) and the changed
`TestALookupByIdStillFindsAVM` in `internal/api/vm_listings_test.go`; `sessionMachines` in
`web/src/lib/vmHost.test.mjs`; and a new browser suite, `web/tests/vm-session.e2e.mjs` (in
`web/tests/ci-terminal-ui.txt`), at 390 and 1440 px, light and dark: the workspace's list of sessions to pick up,
the Sessions list (`/sessions?view=list`) and its Machine filter, which lists no VM that has no session, a VM's
session screen with a live terminal and its line in the navigation, a destroyed VM's session with its ended banner
and no setup advice, Home's board and Continue working, and Start an agent offering the machines alone. On each of
those pages the suite reads the whole page for a record name, an id or "Unavailable machine"; pages it does not open
are in Left. Each was written first and seen to fail. `npm run check` passes, and so do the suites that pin these
pages for machines: `sessions`, `sessions-phone`, `session-workspace`, `terminal-phone`, `home`, `session-board` and
`start-agent`.

Not checked. Nothing here ran against a real VM: the session in the suite is a synthetic answer.

Left.

- Jump, Desks, Activity, the Factory pages and the bell's notices still name a VM's session by their old fallback.
- The session navigation capitalises its status line, so a VM there reads "Studio · In A VM".
- Two VMs on one host that both have sessions read the same; the Sessions list's Machine filter and the
  navigation's groups then show the name twice.
- In the navigation a VM with a session is a group of its own, with a "New terminal" control that is off.
- With a VM's session open and the navigation closed, the quick new-terminal control is off. A terminal on a VM
  that exists is offered from a live session's own screen ("Terminal here" and the terminal beside it), which start
  a shell on that VM; nothing here tests it.
- The health report still leaves VMs out, so a VM's session is never called offline from it, and Home's board calls
  a destroyed VM "Offline · last known" where its name says destroyed.
- The Go test does not check a VM item's `capabilities`, or that a destroyed VM with every capability is still not
  `ready`.
- The choice at start is next: Start an agent and Home's launch bar.
