## FLAKY-ACP-CANCEL-1: The ignored-cancel test stops the turn only once the agent has the prompt (6 December 2026)

Why. `TestCancelIgnoredByTheAgentEndsTheChatAfterTheGracePeriod` (`internal/acpagent`) failed once in CI's Go "rest"
shard on a pull request that did not touch the package (`session_test.go:1816: an ignored cancel left the chat running`,
after 30 s), then passed on a re-run.

Cause. The test pressed Stop as soon as `Working()` was true. `Prompt` makes the turn visible as working before it
writes `session/prompt`, and `writeRequest` deliberately never sends a prompt that Stop has already cancelled: the turn
ends cleanly as cancelled without the agent ever seeing it. When the test's `Cancel` landed in that gap, the turn was
over before the 300 ms force-stop fired, `commitForceStop` rightly found no running turn, and the chat was never ended,
which is what the test waits for. The code is right; the test raced it.

Reproduced. Neither `go test -race -count=100` nor `-cpu 1,2 -count=150` under six busy-loop processes on four CPUs
failed. A temporary 100 ms sleep at the top of the `session/prompt` branch of `writeRequest` (not committed) fails the
test every time with the CI message.

What changed. Test only. The `ignore-cancel` fake agent writes a `prompt-received` marker in its working directory
when the prompt arrives, and the test presses Stop only once that file exists, so the agent really holds the prompt it
ignores.

Checked. With the temporary sleep still in place, this test and `TestRecoveredProviderErrorRetiresUnresponsiveAgent`
(the other user of the scenario) pass `-count=3`; without it, `go test -race ./internal/acpagent/` passes.

Not checked. Nothing further.
