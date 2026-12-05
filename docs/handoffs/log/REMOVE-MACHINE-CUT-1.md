## REMOVE-MACHINE-CUT-1: Remove machine now ends a machine exactly as Revoke does (5 December 2026)

Why. Remove machine and Revoke should end a machine the same way. Revoke closed the machine's live connection straight
away; Remove machine deleted the machine and its enrolment but left the connection open until the machine next
reconnected.

What changed.

- `Store.MachineAgentIDsFor` (`internal/store/store_machines.go`) returns the enrolment ids `ForgetMachineFor` would end,
  with aliases resolved. The query moved out of `ForgetMachineFor` into `machineAgentIDs`, which both use.
- `forgetMachine` (`internal/api/sync.go`) reads those ids first, removes the machine, then calls the terminal broker's
  `Revoke` for each, as `controlSyncAgent` does. A machine that is not connected is unaffected and the request still
  answers 200.

Checked.

- `TestRemovingAMachineClosesItsLiveConnection` failed ("the removed machine's control connection is still open") and now
  passes. The `internal/api` machine tests and the `internal/store` machine and forget tests pass.

Not checked.

- Not tried against a real machine connection.
- Transcripts and sessions of the removed machine are not touched by this change.
