## TERMINAL-SWAP-HOLD-1: a create or end lets go of its session id before it answers, so a swap sent on the answer is not refused (5 December 2026)

Why. The `image` run for the #1066 merge (`61002e254`, run 47528791940) failed its `go (rest)` shard on `TestSwapSurvivesConnectionCleanupTerminalToChat` ("the swap never reached the chat start", 30 s). The run for the commit before it (`667a2cfa`) passed, and the two commits differ only in a workflow file and docs, so the code under test had not changed.

What was seen.

- The test could not say why. It waited 30 s for the chat start and dropped the swap's own answer. It now prints every message the connection sent when that wait runs out.
- Not reproduced alone (10 of 10 runs passed, 15 of 15 under `-race` with six busy loops). Eight `-race` test processes at once, 40 runs of each `TestSwap*` test per process, failed twice in one process. The dump showed the terminal create answered `running`, then the swap answered `conflict`, and no chat start.
- Cause. The dispatcher holds the session id for a create, end or chat reattach (`sup.hold`), and `swap` refuses with `ErrOperationConflict` while any hold is open (`claim`). The create, end and reattach goroutines sent their answer first and released the hold after, in a `defer`. A client that sends its swap on seeing the answer (the test, and the controller) can get in before the goroutine is scheduled again and is refused. The window is small, so it showed only on a loaded runner.

What changed.

- `internal/terminalagent/conn_terminal.go` (terminal create) and `conn_chat.go` (chat create, reattach and end): each goroutine releases its hold with a `sync.OnceFunc` just before it sends its answer. The `defer` stays, so every early return still releases it exactly once and `unhold`'s pairing check is kept. The answer is built before the release, so what it says does not change.
- `session_mode_followup_test.go`: the failure message above, and `TestCreateAndEndReleaseTheSessionBeforeAnswering`, which records the hold count when a chat create's and a chat end's answers are sent. It fails without the change (1 hold each) and passes with it. `chat_test.go`: `sent` gets an optional `before` hook for it.

Checked.

- The same eight-process `-race` run (320 runs of each `TestSwap*` test) passed after the change, with no failure. `go test -race ./internal/terminalagent` passes. `go vet` is clean.

Not checked / costs.

- The terminal create has no deterministic test, because it needs a real tmux manager. It is covered by the swap test above and by the stress run, which proves less than the chat test does.
- A create, end or reattach for a session can now start between the previous one's release and its answer reaching the controller, so two answers for one session id could arrive in the other order. The answers carry their own request id, but the controller was not read to confirm it never depends on their order. Not seen in a run.
- `handleACPControl` (`conn_chat.go`, the 8 s control goroutine) takes no hold, so it is unchanged.
