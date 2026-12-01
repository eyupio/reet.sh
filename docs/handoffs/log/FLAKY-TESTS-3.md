## FLAKY-TESTS-3: a long quiet command could be read as a silent provider as it finished, and its test counted a slow host as one too (1 December 2026)

The push to main that merged FLAKY-TESTS-2 (#1020) failed `go (rest)` in `TestQuietCommandOutlivesTheIdleTimeout`
(`internal/acpagent`, 0.77 s): "a running command was mistaken for a silent provider", with the notice "Still working: the
provider may be retrying." The test was not on the list. It passes alone and the whole package passes under load (200 runs of
the test and 12 of the package under 8 busy loops), so it was made to fail on purpose before anything was changed. There are
two causes, one in the code and one in the test. The CI log cannot say which of them produced the failure on main: the notice
is the same for both, and the log does not say where in the stream it fell. Both are fixed.

What changed.

1. **The watchdog could see a finished command as "nothing running, silent since it began"**
   (`internal/acpagent/session.go`, the tool update in `handleUpdate`). A turn's watchdog calls the provider silent when no
   command or card is being waited on and nothing has been said for a while. When a command's last update arrived, the code
   took the command off the list of running ones, which is what makes the watchdog wait, but the event that restarts the
   silence clock was sent a moment later, after the update's content and result had been read. In between, the clock still
   read the command's last word. A quiet command makes that stretch of time long: a tick landing in the gap saw a provider
   that had been silent for as long as the command ran. With the defaults that is the "Still working" notice after 20 s and
   the turn being stopped ("The turn took too long") after 10 minutes. The gap is microseconds for a small result and as long
   as the result takes to read for a big one, so it is rare, and nothing on the screen explains it when it happens. The clock
   now restarts in the same locked step that takes the command off the list.
   - With an 8 ms pause put into the gap (less than the test's 20 ms), the unchanged test failed 10 of 30 runs with CI's
     exact message; with the change and the same pause it failed 0 of 30.
   - A new test, `TestSilenceIsCountedFromTheEndOfAQuietCommand`, gives `handleUpdate` a finished command that began an hour
     ago, with a 4 MB result, and samples what the watchdog reads while the update is taken in. It has no timing to tune. It
     failed 20 of 20 runs without the change (10 of 10 under the race detector) and passed 20 of 20 and 10 of 10 with it.
2. **`TestQuietCommandOutlivesTheIdleTimeout` counted any notice in the turn**, not only the ones sent while the command runs
   (`internal/acpagent/session_test.go`). Its claim is about the command. Before the command starts and after it ends, a
   provider that says nothing for 20 ms is quiet, and a busy host can make one so. With the fake provider paused 60 ms before
   its first update, or 60 ms between its last update and its reply, the unchanged test failed 12 of 12 runs each time with the
   same message. It now looks only at what is said between the command's start and end events: 0 of 12 for each pause, and
   0 of 12 with no pause. It still has teeth: with the watchdog changed to ignore running commands it fails 6 of 6.

What stays.

- `resolve` (the answer to a permission card) ends a wait the same way: the card is taken off the list, and the event that
  answers it is sent after. With the default 5 minute card limit against the 10 minute turn limit a card cannot make the turn
  look old enough to be stopped, so it could only produce the notice. It has not been seen and was not changed.
- Eight other places in `session_test.go` use the same 20 ms silence threshold. None has failed. A stall of 100 ms or more
  outside the command still fails this test, through the turn's own stop at 100 ms; that has not been seen either.

What was checked.

- Each fix above was seen to fail first and then pass, with the numbers given. The pauses were scratch edits and are not in
  the change.
- `go test -race -count=2 -shuffle=on ./internal/acpagent` passes (37 s), as do `go vet` and `gofmt` on the package.
- 90 runs of the four quiet and active-turn tests under 8 busy loops, 6 at once: 0 failures. That does not tell the old code
  from the new (the old code also passed 200 runs of the test under load), so the evidence is the pauses above.

What was not checked.

- Nothing here ran on the self-hosted pool, and the failure on main was not reproduced without a pause put in on purpose.
- Which of the two causes produced the failure on main.
- A real result as big as 4 MB. It is a way to make the gap wide enough to see, not a size seen in use.
