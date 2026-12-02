## REMOVE-MACHINE-1: removing a machine ends its enrolment too (2 December 2026)

Forget deleted a machine's inventory reports and kept its enrolment. The machine then had no card on Machines, so
nothing could revoke it, yet Sync, Usage and the Sync headline still listed it, because they list enrolments.

What changed.

- `internal/store/store_machines.go`: `ForgetMachineFor` also ends every enrolment for the host (and for a name
  since merged into it), in the same transaction. The work is `revokeSyncAgentTx`, taken out of `ControlSyncAgent`'s
  `revoke` case unchanged: waiting jobs cancelled, desk panes cleared, the `sync_agents` row deleted.
- `SyncMachine.listed` (`internal/store/store_sync_machines.go`) is false for an enrolled machine with no inventory.
  `web/src/lib/sync/SyncPage.svelte` shows **Remove machine…** on such a row, with the same confirmation. This is
  how machines forgotten before this change are cleared. There is no automatic sweep: a machine that enrolled and
  has not scanned yet looks the same in the database.
- The action is **Remove machine** in Machine settings, its confirmation, the activity line and
  `docs/environment-sync.md`. **Revoke live access** is unchanged.

What was checked. `go test ./internal/store ./internal/api -run 'Forget|Revoke|Machine|Sync'`, `npm test`,
`npx svelte-check`. `TestForgetMachineKeepsDeskPanes` became `TestForgetMachineEndsItsEnrolment`.

`control.e2e.mjs` and `phone-dialogs.e2e.mjs` pass against a built UI with the new button names.

What was not checked. No browser test presses the new button on a Sync row. The route and the audit action keep their old names (`DELETE /api/v2/machines`, `forget-machine`).
