## RECONCILE-AUDIT-7: a second connector on one home folder leaves its skills alone (5 December 2026)

Why. Two connectors enrolled as the same user on one home folder (a second enrolment made with another settings file)
each reconciled `~/.agents/skills` and the agents' folders against its own desired set, and undid each other's work on
every pass. Closes A-7 and its part of A-18.

What changed.

- `homeOwner(home, config)` (`internal/scan/reconcile_agent.go`) reads `~/.agents/.reet-owner`, one line naming the
  settings file of the connector that keeps the home. Missing, empty, naming this config (or the same file by another
  spelling) or naming a settings file that no longer exists: this connector writes its own path (temp file, sync,
  rename, so never half written) and keeps the home. Naming another settings file that exists: not ours.
- A link or other non-plain file at that path is never followed or written through; it is an error. `~/.agents` is only
  made by a connector that may write: `homeOwner` is called only with `allow-apply` on and the machine not locked.
- `reconcileAgentSkills` sends `skillInventory`'s report with `Blocked = "other-enrolment"` when the home is not ours,
  changes nothing and prunes no backups. Entries that would say "allow-apply is off" say another connector keeps the
  folder instead.
- RULING: when `homeOwner` returns an error the pass changes no skill, sends no report and returns the error, which the
  cycle prints like its other errors; the next pass asks again. Reporting an inventory would have needed a blocked value
  that is not true.
- The owner file sits beside `skills`, not inside it, so it is never listed as a skill or an unknown entry, and neither
  the reconcile pass nor the inventory scan nor the backup clean-up reads or removes it.
- The controller accepts `other-enrolment` beside `allow-apply` and `locked` where it records a report, reads machine
  health and builds the Sync rows (`skillBlockedValue`). `SyncMachine.Blocked` (`json:"blocked"`) says why a blocked
  machine is blocked. The Sync page says, for `other-enrolment`: "Another reet connector on {host} already keeps this
  home folder's skills in step with a library, so this one leaves them alone. Stop one of the two there, then remove
  its machine here." The sentence for the other blocked states is unchanged.

Checked.

- `TestAgentCycleLeavesAHomeAnotherEnrolmentKeeps` failed (report not blocked, alpha installed) and passes; it also
  checks the owner file is not listed and survives later passes. `TestAgentCycleWithoutAllowApplyMakesNoOwnerFile` and
  `TestAgentCycleStopsWhenTheOwnerFileIsALink` cover the other two points. `TestSyncMachineBlockedByAnotherEnrolment`
  covers the store.
- `go test ./internal/scan ./internal/store ./internal/api -count=1`, `npm run check` in `web/`, and
  `web/tests/sync-page.e2e.mjs` (a machine blocked by `other-enrolment` added to the `blocked` section).

Not checked.

- Two real connectors on a real machine. The Machines page health line for such a machine still says to allow local
  writes (`machineStatus.ts`), which is not right for this case.

Follow-up in the same pull request. The skills line on a machine's card (`machineSkillStatus`,
`web/src/lib/sync/machineStatus.ts`) said "Allow local skill writes on this machine" for every blocked machine. For
`blocked === 'other-enrolment'` it now reads "Another connector keeps these skills" and sends the person to Sync, where
the full sentence is. `machineStatus.test.mjs` covers it (seen failing first).
