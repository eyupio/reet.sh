## DESK-REOPEN-LEAVES-HOME-1: a reopened desk shell takes its old session with it (24 December 2026)

Why. The owner still saw desk shells on Home, as "Connection lost", after reconnecting them on the desk. On dev.reet.sh
the audit log showed Reopen all replacing five shells in seven seconds, the three on Home among them.

Cause. A reopen starts a new session and puts it in the pane. The lost session was then on no desk, so the listing's
`onDesk` mark went and Home and Sessions listed it like any other lost session, for a day on Home. A reopen that failed
did the same with the shell that never started: it is recorded as lost and taken off the pane.

What changed.

- `internal/store/store_desks.go`: `archiveDeskShellTx` removes a closed plain shell from history. `ReopenDeskPaneFor`
  calls it for the session the new shell replaces and `UnbindDeskPaneSessionFor` for the shell that never started, each in
  the same transaction as the pane's change. No web change: the pages list what the listing gives them.
- `docs/desks.md` says so under Reopen.

Left as they were.

- An agent's session replaced in its pane (Continue, or Start a shell here) stays listed. Removing it would drop what its
  agent reported using, and after Start a shell here Sessions is the only place its conversation can be continued.
- Closing a pane whose shell was already lost leaves the session in Sessions, and so on Home for a day, as `docs/desks.md`
  says.
- Old rows from reopens before this change are not cleaned up: nothing records which sessions they were.

Checked. `TestReopenLeavesNoDeskShellInTheListing` failed before the fix, naming the replaced and the never-started shells,
and passes now; `TestReopenDeskPaneArchivesOnlyTheReplacedShell` covers which sessions are kept. The whole of
`internal/store`, `internal/api`, `internal/terminalbroker` and `internal/desk` pass (without `-race`).

Not checked. The browser suites, and a real machine restarting.
