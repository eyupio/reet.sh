## CHAT-HEARTBEAT-1: a chat stream that died without saying so is noticed and replaced (29 November 2026)

TERMINAL-HEARTBEAT-1 gave terminal sockets a heartbeat and left the chat stream with the same fault: an `EventSource`
on a connection that died with no close (a laptop that slept, a phone that changed network or was put away) reports
no error, so the chat read "open" and its log stood still. This is the chat's half.

**What changed**

- `internal/api/terminal_chat.go`: the 15 second tick writes `event: ping` with `data: {}` where it wrote the
  `: keep-alive` comment. A page cannot see a comment; it can listen for a named event. The interval is the variable
  `chatHeartbeatEvery` so a test can shorten it. The session check on the same tick is as it was.
- No query parameter, unlike the terminal attach. `chatStream.ts` has always subscribed with
  `addEventListener('reset')` and `addEventListener('chat')` and has no `onmessage`, and an `EventSource` drops a named
  event nobody listens for, so a tab loaded before this takes the ping as it took the comment. A ping carries no `id`,
  so it does not move the browser's last event id either.
- `web/src/lib/terminal/chatStream.ts`: a `ping` listener. Once one ping has been heard on a stream, 35 seconds with
  no event at all (ping, chat or reset) closes the `EventSource`, marks the chat as `onerror` does (`dropped`:
  `reconnecting`, not replayed) and opens a new one. A stream that has heard no ping is never judged, so an older
  controller behaves as before.
- One timer (`heard`), started again by each event. It stops in `closeStream` (so in `stop`) and in `dropped` (so on
  a reported error, where the browser reconnects by itself and the new connection is judged after its first ping).
- The late-check rule is the terminal's: a check more than 5 seconds late does not judge, it waits 20 seconds more
  (one ping and 5 seconds). The time is `Date.now()`.

**Nothing is resumed by id, and nothing needs to be**

The controller reads no `Last-Event-ID`: every stream, the browser's own reconnect included, starts with `reset` and
the whole chat, and the page starts the chat over on `reset`. So the replaced stream loses nothing and shows nothing
twice, by the path a reported error already takes. What was on screen stays until the new stream's reset. The cost is
the same too: a long chat is sent again whole.

**Tests**

- `internal/api/terminal_chat_test.go`: `TestChatStreamSendsAPingThePageCanHear` (interval shortened to 20 ms; the
  stream starts with its reset and then sends two pings). It is not parallel, because it sets a package variable.
- `web/src/lib/terminal/chatStream.test.mjs`, on node's fake clock: no ping and ten minutes of silence, a second at a
  time, leaves one stream; a ping, then pings and a chat event each start the count again, then 35 s of silence closes
  the stream and opens one more at the same address, the replay leaves each message once, and the new stream is not
  judged; a clock that jumps an hour waits for the next ping, and reconnects when none comes; a reported error stops
  the count until the next ping; `stop` stops the count.
- Each was run against the code with its part of the change taken out. The Go test fails with the comment put
  back; the silence, slept and reported-error cases fail with the `ping` listener taken out; the slept case fails
  with the late check taken out; the `stop` case fails with the timer left running in `closeStream`; the no-ping
  case fails if a chat event alone starts the count; the reported-error case fails if `dropped` leaves the timer running.

**Checked**

- `go build ./...`, `go vet ./internal/api/`, `go test ./internal/api/`, `npm run check` and `npm test` in `web/`.

**Not done, and why**

- Not tried in a browser, on a laptop that slept or on a phone. No browser suite has a ping-then-silence case, for
  the reason TERMINAL-HEARTBEAT-1 gives.
- The replacement opens at once, with no backoff. It cannot loop: the new stream is not judged until it has heard a
  ping, and a stream that fails to open is the browser's to retry.
- A stream the browser gave up on (an error with the `EventSource` closed, as after a response that is not a stream)
  still stays at reconnecting, as before.
- The Gaffer chat stream (`internal/api/gaffer_chat.go`) writes the same comment and was not looked at.
- With a controller older than this, a new tab still does not notice: there are no pings to judge by.
