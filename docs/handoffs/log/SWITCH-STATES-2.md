## SWITCH-STATES-2: a reconcile read before a switch was answered no longer undoes the switch (2026-12-06)

Follow-up to SWITCH-STATES-1 (task H9 of `docs/superpowers/plans/2026-12-05-agent-compatibility.md`), from a review
of the code; it was then reproduced by a test.

What changed.

- `Peer.Synchronize` reads the machine's session list, then the rows. A switch answered in between changed the row,
  and the reconcile's mode adoption (`adoptSessionMode`) turned it back: a new chat became a terminal again and its
  ring, approvals and stored chat events were deleted, or a new terminal became a chat again. `Receive` now notes the
  arrival count of the reconcile answer (`reconciledAt`, in memory, one reconcile at a time under `syncMu`), and
  `adoptSessionMode` changes nothing for a session whose switch is in flight (`switchInFlight`) or was answered after
  that count (`fenced`), the rule `adoptLateChatAt` and `adoptLateTerminalAt` already follow. Nothing is added to the
  wire or the database.

Checked. `TestAReconcileReadBeforeASwitchAnsweredDoesNotUndoIt` (both directions, deterministic: the test machine
answers the switch after the reconcile's answer was read and before `Synchronize` reads the rows) failed without the
change and passed 300 times with `-race`; the tests of `internal/terminalbroker` and `internal/terminalagent` passed.

Not checked. No real machine or agent.

Limits. A reconcile skipped this way leaves the row as the switch set it; the next reconcile or report follows the
machine as before.
