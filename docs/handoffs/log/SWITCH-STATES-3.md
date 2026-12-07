## SWITCH-STATES-3: a reconcile no longer leaves an empty chat ring beside a terminal (2026-12-07)

Follow-up to SWITCH-STATES-2 (task H11 of `docs/superpowers/plans/2026-12-05-agent-compatibility.md`), from the review
of PR #1090; it was reasoned from the code, then reproduced by a test.

What changed.

- `Peer.Synchronize` reads the rows, then acts on each. A switch from the chat to the TUI answered in between made the
  row a terminal and closed its ring; `adoptSessionMode` was already fenced, but the stale row still said chat, so
  `restoreChat` made a new, empty ring for the terminal. It stayed in memory, `chatExists` reported it, and a
  background hold could publish to it. `Synchronize` now restores a chat only when no switch of the session is in
  flight and none was answered after the reconcile answer was read (`switchInFlight` and `fenced`, as
  `adoptSessionMode` does). The switch keeps or closes the ring itself. Nothing is added to the wire or the database.
- `afterSynchronizeRead`, a package hook like `afterSessionModeRead`, runs once the rows are read; tests use it.

Checked. `TestARowReadBeforeASwitchAnsweredLeavesNoRingBesideTheTerminal` (the switch is answered after the rows are
read) failed without the change (`structured=false ring=true`) and passed 300 times with `-race`.
`TestAReconcileWhileASwitchIsHeldChangesNothing` covers the `switchInFlight` half of `adoptSessionMode` (it failed with
that check removed). The tests of `internal/terminalbroker` and `internal/terminalagent` passed; the switch, reconcile,
settle and restore tests passed 20 times with `-race`.

Not checked. No real machine or agent.

Limits. A ring skipped this way for a session that stays a chat is made the next time the session is read with its chat
attention (`ApplyChatAttention`), as after a restart. No changelog fragment: nothing a person sees changes.
