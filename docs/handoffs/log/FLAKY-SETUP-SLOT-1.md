## FLAKY-SETUP-SLOT-1: The setup slot test holds only the blocked operation to 50 ms (6 December 2026)

Why. `TestSetupFleetApplyAndUndoKeepTheSlotUntilTheyEnd` (`internal/terminalagent`) failed once in CI
(`setup_test.go:191: the slot was never freed after rollback: {Op:read State:failed Reason:timed_out ...}`), then
passed.

Cause. To make the blocked apply or undo answer quickly as timed out, the test lowered `setupAnswerAfter` to 50 ms for
the whole test. The reads it then sends to see the slot freed were held to the same 50 ms, so on a loaded runner a
read of the fleet's files that took longer answered `timed_out` itself. The loop accepted only `busy` or `ok`, so it
failed. The slot was in fact free.

Reproduced. `go test -race -cpu 1,4 -count=300` did not fail locally. A temporary 80 ms sleep before the read in
`setupFleet` (not committed) fails the test every time with the CI message.

What changed. Test only. The bound is lowered just for the blocked operation's request and put back as soon as that
request is answered. The connector reads it when a request arrives, on the caller's goroutine, so the reads that follow
get the real 50 s bound and there is no data race.

Checked. With the temporary sleep still in place the test passes `-race -count=3`; without it,
`go test -race ./internal/terminalagent/` passes. `TestRepoCloneRemoveKeepsTheSlotUntilTheDeleteEnds` lowers its own
bound the same way, but its later requests are clones, which that bound does not govern, so it is left as it is.

Not checked. Nothing further.
