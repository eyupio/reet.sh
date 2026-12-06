## MACHINE-OFFLINE-REMOVED-1: A test holds that a removed machine is never reported offline (6 December 2026)

Why. The audit follow-up asked whether removing a machine (`forgetMachine`, `internal/api/sync.go`) could still let the
"machine offline" notice fire about ten minutes after the removed machine disconnected, since removal does not touch
`s.healthHub`, and to stop it in the shared code if so.

Finding. It cannot fire, so no code changed. The notice is sent only by `machineStillOffline`
(`internal/api/machine_offline.go`), which looks the machine up again when the ten minutes are up and stays quiet when
its enrolment is gone (`host == ""`) or its stored capabilities cannot be read. `ForgetMachineFor` deletes every
enrolment of the machine (`revokeSyncAgentTx` deletes the `sync_agents` row), so both checks refuse independently. A
machine enrolled again gets a new random id (`EnrollSyncAgentVia`), so a timer left for the old id never matches it.
The health hub only says whether a machine is connected, and a connected machine is never reported, so a stale entry
there can only keep the notice quiet.

What changed. `TestARemovedMachineIsNotReportedOffline` (`internal/api/machines_test.go`) goes through the real
`DELETE /api/v2/machines` route: a machine with terminal access drops, is removed, and drops again (as removal makes
it); neither disconnection is reported. The existing `TestAMachineLeftOfflineIsReportedToItsOwnerOnce` covered only
the store's revoke, not the route.

Checked. The test passes on `main`. With the removal request skipped it fails ("a removed machine was reported
offline"), so it does test the removal. With the `host == ""` check alone taken out it still passes, because the
capabilities check also refuses. `go test -race ./internal/api/`.

Not checked. Nothing further. No changelog fragment: nothing changes for a person running reet.
