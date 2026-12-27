## CHAT-HISTORY-FOLD-1: one chatty command no longer pushes the conversation out of a chat (27 December 2026)

Why. The controller keeps 1,000 events / 256 KiB of a chat, and it kept every streamed event. OpenCode reports a running
command's whole output again with each line: one 8 second command that printed 300 lines sent 179 reports of up to 8 KiB.
Twenty questions and answers followed by 180 of those left no question and no answer in the ring. The page looked right
until it reloaded or reconnected.

What changed. `foldLocked` (`internal/terminalbroker/chat.go`) merges an event into the one it carries on, by the rules of
the browser's reducer (`web/src/lib/chat.ts`; the two change together). Agent text and thinking join the last event, up to
8 KiB. A tool call's report updates that call's event wherever it is.

- A folded event keeps its own seq. The browser drops a seq that is not above the last one, so a new number in an old place
  would hide everything after it. Open pages still get each event as it came, under a new seq.
- The stored row is rewritten under that seq. The store does so only for the same tool call or message id, so nothing else
  can be overwritten.
- Rewriting makes the order of batches matter, so `writeMu` is held from taking a batch to committing it. That replaces the
  count of batches in flight that `close` and `unload` waited for.
- Nothing is folded across the end of a turn. A report that comes after it is a new event: before the idle status it would
  read as stopped after a reload. A tool that ends outside a turn is a new event too: Gaffer's goals read the highest stored
  seq as progress, and no status may follow such an end. Inside a turn the status that ends it raises the seq.

The browser: `chat` and `insightChat` are `$state.raw`, since the reducer replaces them and never changes them. The line
about earlier messages is a plain first row in the log, not a red notice above it, and an idle chat whose prompt is no
longer kept says "Turn finished", not "Ready for a job".

Tests. `chat_fold_test.go`, `TestAppendTerminalChatEventsRewritesOnlyTheSameMessageOrToolCall`, `gafferProgress.test.mjs`
and `chat.e2e.mjs`.

The transcript insert is prepared once, not parsed for every row, so a batch is faster than before although the statement is
longer. A folded token costs the controller about 14 microseconds, 4 before.

Known. After a reload in the middle of a reply, a finished thought can read as running until the next tool or the end of the
turn, if a command that started before it finished after it. A transcript stored before this keeps its separate rows until they age out. The limits themselves are unchanged.
