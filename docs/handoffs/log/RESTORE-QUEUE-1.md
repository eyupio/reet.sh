## RESTORE-QUEUE-1: a chat waiting to be reopened is not lost (27 December 2026)

Finding 8 of checkpoint C's trial. In Trial 2 the machine updated itself at 12:41:54. Twelve seconds later Gaffer decided
the working session had ended and started the stage again in a new one, and six seconds after that the old session was
running again, so reet ended it as left behind. The person chose to fix this before GitHub intake.

Cause. A restarted machine reopens its chats one after another, and each may take up to a minute. Only the one being
opened was in the machine's list of sessions. The controller records a session the list leaves out as lost, and Gaffer
acts on a lost session at once. The trial's own logs were not kept, so that this is what happened there is read from the
code and the times above, not from the machine.

What changed, on the machine only (`internal/terminalagent`).

- `queueChats` puts every recorded chat in the machine's sessions before any connection can ask for them, as the running
  chat with no process yet that a chat being opened already was. They still start one after another.
- What a chat needs (consent, YOLO, its folder, its agent, the lock) is still checked when its turn comes. One that is
  then not reopened is reported exited, where before it was never reported.
- **End** on a chat that is still waiting ends it, and it is not started. One that is being opened refuses, as before.

Tests. `TestAChatWaitingToBeReopenedIsReportedRunning`, `TestAChatEndedWhileWaitingToBeReopenedIsNotStarted` and
`TestAQueuedChatIsHeldToALockTakenWhileItWaits` all fail with the chats queued one at a time as before.

Also here, a test only: `chat-claude.e2e.mjs` failed on main at c1feb26. Its check that the approval says when it closes
(#1387) looked for `.approval`, and the closed bell holds a hidden card for the same request, read on a poll of its own.
With the bell's read first there were two. It now names the session's card by its role; made to wait for the bell's card
first, the old check fails and the new one passes.

Known. A machine has the fix from the update that installs it: the new process does the reopening. A reply that was
running at the restart is still stopped, and Gaffer's review picks the stage up from there. Agents inside a microVM run
the same code; no VM code is touched.

Not checked. A real update on a machine with several chats open.
