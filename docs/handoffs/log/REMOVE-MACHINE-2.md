## REMOVE-MACHINE-2: removing a machine ends the sessions on it, clears their transcripts and says what stays (5 December 2026)

Why. Remove machine deleted the enrolment and dropped the machine's control connection, but the sessions running on it
were left running there with nothing here to stop them, and their chat transcripts stayed in the database with no
machine to belong to. The confirm dialogs also said different things in different places, and "Enrol it again to bring
it back" promised more than happens: an enrolment under the same name is a new machine.

What changed.

- `forgetMachine` (`internal/api/sync.go`) reads the machine's enrolment ids, then `endMachineSessions` asks the machine to
  end each session of those enrolments that still reserves quota, then the removal runs and the connection is revoked as
  before. The ending happens before `importMu` is taken, so an import in progress does not hold it up.
- The sessions to end come from `LiveTerminalSessionIDsOn` (`internal/store/store_terminal.go`), which reads every live
  session on the machine's enrolments with no cap, so a machine with many sessions has all of them ended.
- `endMachineSessions` returns at once with no broker or no ids. Otherwise it works under one 15 second timeout and
  ignores errors: a machine that is offline has no peer and is not waited for, and one that does not answer in time is
  removed anyway.
- `revokeSyncAgentTx` (`internal/store/store_sync_control.go`) deletes the `terminal_chat_events` of the enrolment's
  sessions before the enrolment, so Remove machine and Revoke both clear transcripts. Usage rows are left as they are.
- `REMOVE_MACHINE_BODY` (`web/src/lib/machines.ts`) is the one confirm text, used on Machines, Sync and the forget branch
  of `EnvironmentSync.svelte`, which now says Remove (title, button and notice). The personal token note on Machines is
  kept. The machine's Settings row and `docs/environment-sync.md` say the same facts.

Checked.

- `TestRemovingAMachineRemovesItsTranscripts` failed with one transcript row left, `TestRemovingAMachineEndsItsLiveSessionsFirst`
  with no session ended; both pass, as does `TestRemovingAnOfflineMachineStillRemovesIt` (200, no enrolment left, under 2
  seconds with a live session and no connected machine).
- `machines.test.mjs` checks the text and that the three components use it. `npm run check` is clean.
- `tests/phone-dialogs.e2e.mjs` (confirmation) passes at 320x568, 360x640, 390x844, 412x915, 844x390 and 915x412; the
  390 px screenshot on Machines, light, shows the longer text and both buttons in view.

Not checked.

- Dark theme, and the same dialog on Sync, were not looked at by eye (Sync shares the ConfirmDialog component).
- Not tried against a real machine running a session.
- Worktrees of sessions ended this way are not cleaned up, and a removed machine's projects are not pointed at its new
  enrolment by themselves.
