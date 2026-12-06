## MACHINE-CONTROL-ACTIVITY-1: pausing, resuming and revoking a machine leave an Activity record (5 December 2026)

Why. Pausing sync on a machine, resuming it, revoking its enrolment and turning its automatic updates on or off changed
what the machine does (a revoke ends it for good) but left nothing in Activity, while enrolling a machine did (finding
G-13).

What changed.

- `controlSyncAgent` (`internal/api/sync_control.go`) records `sync-agent-control` with `{agent, host, action}` for
  `pause`, `resume`, `revoke`, `auto-update-on` and `auto-update-off`. The host is read from `SyncAgentsFor` before the
  change, since a revoke deletes the row. Nothing is recorded when the id is not one of the account's machines (the store
  call changes no row and returns no error for it) or when the change fails.
- `keep-sync-on` and `keep-sync-off` are accepted by the same route but are not recorded or labelled, as a later change
  removes them.
- `eventLabel` (`web/src/lib/events.ts`) reads them as "Paused sync on laptop", "Resumed sync on", "Revoked the enrolment
  of", "Turned automatic updates on for" and "... off for", with "a machine" when no host was recorded. The action is listed
  in the `agents` group.

Checked.

- `TestMachineControlLeavesAnActivityRecord` (an unknown id adds nothing, a pause adds one record naming the host, a
  revoke still names the host) and the new case in `web/src/lib/events.test.mjs` failed before the change and pass.
