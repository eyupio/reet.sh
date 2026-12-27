## QUEUE-WAKE-VM-LABEL-1: the end of a turn sends the queue, and a microVM session knows its machine is there (27 December 2026)

Two follow-ups to QUEUE-STUCK-IDLE-1.

**The queue.** Its worker only looked once a second, so a waiting message sat for up to a second after the turn ended, and
the panel could show it as queued for another 1.5 seconds after it had gone. `publishChat` now wakes the worker when a
status says `idle` or `cancelled`. The machine says so just before it stops counting as working, so the worker waits 100 ms
first; if that was too soon, the one-second pass has it. An `error` does not wake it: that pauses the queue, and more of the
turn can still follow. The browser reads the queue again when a turn starts or ends.
A **Send now** message is no longer put into a turn that is being stopped, where the agent refused it: it goes as the next turn.

**The label.** `GET /api/v2/machines/health` lists machines and never their VMs, so a session in a reet microVM had no
status and its panel said "Checking connection" for good. With no health record the panel now goes by the machine list
(`unreportedStatus` in `home.ts`): ready is online, not ready is offline, and not ready because it is locked, its
terminals are off or its terminal service is not answering stays unsaid. The same covers an ordinary machine while the health read fails. A machine between
connection attempts reads "Machine reconnecting". A destroyed VM's session is not marked "last known": it is over.

Tests. `TestTheEndOfATurnSendsTheNextQueuedMessage`, `TestSendNowWaitsOutATurnBeingStopped`, `home.test.mjs`, `vm-session.e2e.mjs`, `chat-controls.e2e.mjs`. Each
fails without its fix.

Known. The worker still reads the store once a second for every running chat, queue or not. Stopping it when nothing waits
risks losing a wake-up for a small saving, so it was left.
