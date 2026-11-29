## GAFFER-STREAM-1: the Ask Gaffer reply stream notices a connection that died without saying so (29 November 2026)

CHAT-HEARTBEAT-1 left this open: the Gaffer reply stream wrote the same `: keep-alive` comment, which a page cannot
see, so an `EventSource` on a connection that died with no close showed the turn as running for ever and kept the
composer blocked. This is the widget's half, by the same rule.

**What changed**

- `internal/api/gaffer_chat.go` (`gafferTurnEvents`): where the stream wrote the comment it writes `event: ping` with
  `data: {}`, at the same interval (10 seconds with nothing new, checked on the 500 ms tick). The interval is the
  variable `gafferHeartbeatEvery` so a test can shorten it. Nothing else on the tick changed.
- An older page ignores the ping: `GafferChatWidget.svelte` subscribes with `addEventListener('turn', …)` and sets
  `onerror` only; there is no `onmessage` on any `EventSource` in `web/src`, and a named event nobody listens for is
  dropped.
- `web/src/lib/GafferChatWidget.svelte` (`observe`): a `ping` listener. Once this stream has heard one ping, 25
  seconds with no event (ping or turn) is treated exactly as a browser-reported error is: the stream is closed and
  `streamError` is set to the existing "The reply connection paused…" text, which shows the existing "Reconnect
  reply" button (it calls `load()`). Nothing reconnects by itself and no wording or UI is new. `paused()` is the one
  place that text lives now; `onerror` calls it too.
- A stream that has heard no ping is never judged (`pinged` is a variable of each `observe` call), so a controller
  older than this behaves as before.
- The late-check rule is the chat's: a check more than 5 seconds late (a tab that slept) does not judge, it waits 15
  seconds more (one ping and 5 seconds).
- One timer (`watch`) and one way to close: `closeStream()` stops the timer, closes the stream and forgets it. Every
  place that closed or replaced the stream calls it: `dispose` (so `load`, `close`, the scope or `open` changing),
  `observe` reopening, the turn finishing, a turn that cannot be read, the conversation removed, and `paused`. The
  one `source.close()` left is in `onerror`, which may be a stale stream's and must not stop the current one's timer.
- No shared helper with `chatStream.ts`: the two do different things when the silence ends (reopen, or stop and
  ask), so what could be shared is about six lines, and a new file for it made the total larger.

**Tests**

- `internal/api/gaffer_chat_ping_test.go`: `TestGafferReplyStreamSendsAPingThePageCanHear` (interval shortened to
  20 ms; a model that says one thing and then nothing; the stream starts with its turn and then sends two pings). Not
  parallel, because it sets a package variable. It fails with the comment put back.
- `web/tests/gaffer-chat.e2e.mjs`, on the page's clock (`page.clock`), one context:
  - no ping ever, a turn event, then ten minutes: no paused message and the answer still cancellable;
  - a ping, 20 s, a turn event, 20 s: nothing; 6 s more: the paused message and "Reconnect reply", the stream closed;
  - the answer saved meanwhile, Reconnect: the saved answer shows and the message goes;
  - a ping, then the clock jumps an hour: nothing; 16 s more with no ping: the paused message;
  - Reconnect with the turn still running opens a new stream; a ping, the turn finishes, two minutes: no message.
- Each was run against the widget with its part taken out (logs named `mut-*.log`): without the change the suite
  fails at the paused message; with a turn event starting the count, at the no-ping case; with the late check taken
  out, at the slept case; with the timer left running in `closeStream`, at the finished-turn case.

**Checked**

- `go build ./...`, `go vet ./internal/api/`, `go test ./internal/api/`, `npm run check` in `web/`, and the browser
  suites that open the widget, against a built UI.

**Not done, and why**

- Not tried on a real laptop that slept or a phone that changed network; the browser cases use a stand-in
  `EventSource` and a driven clock.
- With a controller older than this, the widget still does not notice: there are no pings to judge by.
- The reply stream is not resumed or reopened by itself. The widget's own answer to a dropped stream was already to
  stop and offer Reconnect, and this keeps it.
- A proxy that buffers the stream for longer than 25 seconds would now show the paused message on a healthy reply.
  The stream already sets `X-Accel-Buffering: no`; the chat stream has the same exposure at 35 seconds.
