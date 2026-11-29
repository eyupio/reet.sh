## TERMINAL-HEARTBEAT-1: a terminal socket that died without a close frame is noticed and replaced (29 November 2026)

A terminal socket whose connection died with no close frame (a laptop that slept, a changed network) still read as
open in the browser. The pane said live, what was typed went into the dead socket and was lost, and nothing reconnected
for minutes. UI-AUDIT-FIXES-1 caught only the drop the browser reports (`offline` then `online`) and left a `shortcut:`
note asking for a heartbeat. This is it.

**What changed**

- `web/src/lib/terminal/connection.ts`: the attach message is `{"ticket":…,"heartbeat":true}`. A text frame
  `{"type":"ping"}` after `ready` is taken, not treated as "Invalid stream response". Once one ping has been heard on
  a socket, 25 seconds with no frame at all (ping or output) closes it and reconnects through `interrupt`/`schedule`,
  with the wording `onclose` already used: "Connection interrupted. Your shell keeps running; input is paused."
  A socket that has heard no ping is never judged by its silence, so an older controller behaves as before.
- The count is one timer, started again by each frame (`heard`). It stops in `clear` (a new connect, `detach`,
  `dispose`) and in `schedule` (any reconnect), so a pane that is gone, detached or already reconnecting holds none.
- A page that slept or whose timers were throttled runs the check late. A check more than 5 seconds late does not
  judge: it waits 15 seconds more (one ping and 5 seconds), so a tab that comes back hears the next ping first and
  does not reconnect in a loop. The time is `Date.now()`, which moves on while a laptop sleeps.
- `internal/api/terminal.go`: the attach message's `heartbeat` is read and passed to `Broker.Serve`. An older
  controller ignores the unknown field.
- `internal/terminalbroker/bridge.go`: `Serve` takes `heartbeat`. When it is set, the goroutine that already writes
  the browser's output also writes `{"type":"ping"}` every 10 seconds (`heartbeatEvery`), with the same 5 second
  write limit. A browser that did not ask is sent none: a tab loaded before this takes any text frame but `ready` as
  a fault.
- Also in `bridge.go`, for every browser: a WebSocket protocol ping every 10 seconds with 10 seconds for the pong
  (`Conn.Ping` of the library already in use). The page never sees it; the browser answers it itself. A browser that
  is gone answers none, so its bridge ends and the attachment is freed within about 20 seconds; before, a quiet
  terminal's dead browser held it until something was written and failed. The existing reader of the browser's
  frames takes the pong, and the library serialises the ping with the output writer.
- The `shortcut:` comment on `reconnect()` now says what is true: it is the quick path for a reported drop, and the
  pings catch the rest.

Desk panes and the Session screen both use `TerminalPane` and `TerminalConnection`, so both have it; nothing in
`TerminalPane.svelte` changed.

**The chat stream has the same blindness and was left**

`web/src/lib/terminal/chatStream.ts` reads an `EventSource`. The controller writes a `: keep-alive` comment every 15
seconds (`internal/api/terminal_chat.go`), but a page cannot see a comment, and an `EventSource` on a dead connection
fires no `error` until the browser notices. So a chat can show "open" over a dead stream. It is not the same few
lines: it needs a named event the page can hear, a timer in `chatStream.ts`, and closing and opening the stream by
hand. It also loses less: a chat message is sent by its own request and fails where it can be seen, it is the live
log that goes stale.

**Tests**

- `internal/terminalbroker/bridge_test.go`: `TestOnlyABrowserThatAskedHearsPings` (asked: `ready` then a ping, and the
  bridge stays up; not asked: `ready` and then nothing), `TestABrowserThatAnswersNoPongLosesItsAttachment`. Both
  shorten `heartbeatEvery`, as `callTimeout` is shortened elsewhere in the package.
- `web/tests/terminal.test.mjs`, on node's fake clock: the attach message asks; no ping, an hour of silence, still
  live and one socket; a ping, then pings and output each start the count again, then 25 s of silence gives one
  reconnect and no more; a clock that jumps an hour waits for the next ping, and reconnects when none comes; `detach`
  and `dispose` stop the count. The slept case fails with the late check taken out.

**Checked**

- `REET_BROWSER_TESTS=1 go test -race ./internal/api -run '^TestTerminalPrivateLifecyclePreservesActualShell$'`:
  `web/tests/terminal.e2e.mjs` against a real controller, broker and tmux shell for 78 seconds, so real pings and
  real pongs passed through a real browser. In this container it needs `LANG=C.utf8`: with no UTF-8 locale tmux
  prints `__` for the emoji the suite checks, with or without this change.
- Browser suites against a build, all passing: `terminal-lifecycle`, `terminal-focus`, `terminal-organisation`,
  `terminal-compose`, `terminal-question`, `terminal-upload`, `terminal-phone`, `terminal-clipboard`,
  `terminal-start`, `terminal-workspace`, `open-terminal`, `desks`, `desks-phone`, `sessions`.
- `go build ./...`, `go vet ./...`, `go test -race ./internal/terminalbroker/...`,
  `go test ./internal/api/... -run Terminal`, `npm run check`.

**Not done, and why**

- No browser suite has a ping-then-silence case. Each suite fakes the socket in its own file, and the case needs
  25 real seconds or a fake clock under the whole app. The unit tests cover the logic; the fakes read only `ticket`
  from the attach message, so the new field does not disturb them.
- Not tried on a real laptop that slept or a phone that changed network.
- A phone that puts the browser to sleep for more than about 20 seconds now loses its attachment on the controller,
  and reconnects when it comes back. Before, a quiet terminal's socket could survive that. The reconnect repaints the
  same shell.
- With a controller older than this, a new tab still does not notice a sleep: there are no pings to judge by.
- The chat stream, above.
