## QUEUE-STUCK-IDLE-1: a finished OpenCode turn no longer holds the message queue (27 December 2026)

Reported: the agent had finished and the chat said Ready, but a queued message was not sent. **Stop and send** ended the
chat, it reconnected, and the message then needed **Retry**. Often, not always.

Why. The queue waits while the machine says `working`, which is reet's own prompt or `nativeBusy`, what OpenCode's private
event stream last said. In a long chat `nativeBusy` stuck at true:

- One event over 256 KiB (an edit carries the whole file and its diff) ended the stream, so that turn's idle was missed.
- Reconnecting read the last 128 whole messages under a 2 MiB cap. A long chat is over that, so it never reconnected, and
  the status it had read was thrown away with the messages.
- The 5 second status poll, added for this same symptom, was skipped while the stream was down, which is when it is needed.
- The agent's own answer to the prompt did not clear `nativeBusy`.
- A stop never asked the agent either. It ended an idle chat after 15 seconds, and the queue then failed the message.

What changed. The connector (`internal/acpagent`): the prompt's answer ends the turn; the poll runs with or without the
stream, only ever ends a turn, and only the one it asked about; events up to 8 MiB are read; the sweep reads 32 messages
under 64 MiB, and a sweep that fails still applies the status; a busy event outside a turn is checked against the status
first; a stop of a turn only the view reports asks before it ends the process; parts of an assistant message are not read back (188 reads for one 8 second
command before); a message sent while the view reconnects is not shown twice.

The controller (`internal/terminalbroker`): a **Stop and send** message outlives a chat that exits or is lost and can be
reconnected in place. Any other waiting message still fails there, as documented. A first message typed after a failed turn
is sent. Changing a queued message acts at once, not on the next pass. Showing a delivered message never reopens its turn. A
chat without a process yet (reopening after a restart) answers busy, not closed, so its queue is kept.

The browser: the queue and controls polls give up after 15 seconds and ask again; a queue that holds only failed messages
says so; why a change was refused is not wiped by the next poll; the Overview headline uses the open chat's own state.

Tests. `native_stuck_test.go` (one per cause), three queue tests in `chat_queue_test.go`,
`TestAChatBeingRestoredIsBusyNotClosed`, and `chat-controls.e2e.mjs`.

Known. The connector half needs reet updated on the machine; the controller half works with any connector. OpenCode itself
can stay busy for well over a minute after a very large diff, with reet's view off as well: that is a turn still running.
