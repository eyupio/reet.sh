## TERMINAL-HOLD-BEFORE-REPLY-1: a create, reattach or end releases its hold on the session before it answers (5 December 2026)

Why. The `image` run on main for `61002e254` failed in `go (rest)` on `TestSwapSurvivesConnectionCleanupTerminalToChat`, so `test` failed and `publish` was skipped: dev got no image for that commit. The same test had passed on the identical code one run earlier and on the pull request runs.

What was seen.

- Reproduced locally about once in 30 to 60 runs with the race detector while three other real-tmux packages ran in parallel. The swap was answered `conflict` before anything moved: the terminal stayed a running terminal, the chat start was never reached, and the test waited its 30 seconds. It is not a hang and not a slow start.
- `agent.go` holds the session id for a create, a reattach or an end (`sup.hold`), and `claim` in `session_mode.go` answers a swap `conflict` while `holds[sessionID] > 0`. The goroutines that take the hold over (`handleShellCreate`, `handleChatCreate`, `handleChatReattach`, `handleChatEnd`) released it with `defer`, after `send` of their answer. A swap sent the moment the answer is seen can arrive before that `defer` runs, and the test sends it exactly then. On a loaded machine the goroutine can be descheduled between the send and the release.
- It is not only a test problem: a controller that switches a session's agent, or ends it, on seeing the create's answer can be refused busy in the same window.

What changed.

- `internal/terminalagent/conn_terminal.go`, `conn_chat.go`: each of the four goroutines releases the hold (`sync.OnceFunc`, so the `defer` stays as the release on every other return) just before it sends its answer. The work the hold protects is finished by then.
- `chat_test.go`: `sent` takes an optional `after` hook that runs on the sender's goroutine once a message is recorded.
- `TestSwapSurvivesConnectionCleanupTerminalToChat` now holds the terminal create's goroutine between its answer and its return until the swap reaches the chat start, so the window is always open. `TestSwapRightAfterChatCreateReplyIsNotRefused` does the same for a chat create without tmux.

Checked.

- Both tests failed before the change with the production signature (`conflict` answer; "the swap never reached the chat start" after 30 s) and pass after it. `go test -race ./internal/terminalagent` passes.
- The terminal create path is covered by the real-tmux test; the chat create path by the new one. The reattach and end paths got the same two lines and have no test of their own.

Not checked.

- I did not catch `claim`'s hold check firing in the original, timing-dependent failure: the instrumented binary then ran 650 times without failing. The cause rests on the answer order in the failing run (the `conflict` answer, then nothing else from the swap), on the code, and on the two tests above reproducing that signature every time before the change.
- Whether `claim`'s other conflicts (swapping, a session already in the table) can ever fire the same way was not looked for beyond reading them.
- The dev image for `61002e254` was not published. The next merge to main starts a run that should; dev still needs a redeploy once it does.
