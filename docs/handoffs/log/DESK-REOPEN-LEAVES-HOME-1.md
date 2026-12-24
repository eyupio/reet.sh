## DESK-REOPEN-LEAVES-HOME-1: a stopped desk shell leaves Home with its pane (24 December 2026)

Why. The owner still saw desk shells on Home, as "Connection lost", after reconnecting them on the desk. On dev.reet.sh
the audit log showed Reopen all replacing five shells in seven seconds, the three on Home among them.

Cause. A reopen starts a new session and puts it in the pane. The lost session was then on no desk, so the listing's
`onDesk` mark went and Home and Sessions listed it like any other lost session, for a day on Home. A reopen that failed
did the same with the shell that never started: it is recorded as lost and taken off the pane.

Closing a pane whose shell was already lost did it as well, by design until now. The owner chose to have those removed too.

What changed.

- `internal/store/store_desks.go`: `archiveDeskShellTx` removes from history a plain shell that exited or was lost. It is
  called, in the same transaction as the desk's change, by `ReopenDeskPaneFor` for the session the new shell replaces, by
  `UnbindDeskPaneSessionFor` for the shell that never started, by `UpdateDeskFor` for a session the saved desk no longer
  has (a pane or tab closed), and by `DeleteDeskFor`.
- The browser changes nothing: it still sends the end that asks the machine to forget the pane's command history, and that
  works on a session already out of history. Only comments moved in `DeskScreen.svelte` and `DesksPage.svelte`.
- `docs/desks.md` says so under deleting, closing and Reopen.

It is not in `writeDeskSessions`, which every desk save goes through, on purpose: removing a machine and destroying a microVM
save desks too, and archiving there can revoke the microVM (`dropGoneVMTx`) inside its own removal.

Left as they were.

- A shell the person ended (state `ended`) follows their Terminal history default, as the End dialog promises.
- An agent's session that leaves its pane (Continue, Start a shell here, Close) stays listed. Removing it would drop some of
  its usage, and Sessions can be the only place its conversation can be continued.
- Old rows from before this change are not cleaned up: nothing records which sessions they were.

Checked. `TestReopenLeavesNoDeskShellInTheListing` and `TestAStoppedShellLeavesHistoryWithItsPane` failed before their fixes
and pass now. `TestReopenDeskPaneArchivesOnlyTheReplacedShell` covers which sessions are kept, and
`TestALostShellLeavesSessionsAndItsPaneHistoryGoes` that the machine is still asked to remove the pane's history. The whole of
`internal/store` and `internal/api` pass (without `-race`).

Not checked. The browser suites locally, and a real machine restarting.
