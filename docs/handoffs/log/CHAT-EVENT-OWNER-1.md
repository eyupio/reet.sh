## CHAT-EVENT-OWNER-1: A chat takes events only from the machine it runs on (5 December 2026)

Why. A session runs on one machine and never changes machine, so its chat and its usage are that machine's to report.

What changed.

- `Peer.Receive` (`internal/terminalbroker/broker.go`) publishes a chat event only when `chatOwnedBy` says the sending
  machine is the one the session runs on, and adds usage only when the session's machine is the sender. Other events
  are dropped without a reply and without a log line.
- `chatOwnedBy` (`internal/terminalbroker/chat.go`) is false when the chat's log is not in memory, as `chatExists` was.
  Otherwise it reads the session's machine once into `chatLog.agent` (under the log's lock, with no store call held
  under it) and compares.

Checked.

- `TestChatEventsAndUsageFromAnotherMachineAreDropped` failed (usage 10 instead of 3, and the other machine's event was
  published) and passes. Its first assertions show the session's own machine's event and usage still arrive.
- `go test ./internal/terminalbroker` and `go test -race ./internal/terminalbroker`.

Not checked.

- Not tried against dev.reet.sh.
