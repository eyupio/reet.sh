## FLAKY-TESTS-1: the unstable tests that had a cause are fixed, and the ones that did not keep what was tried (1 December 2026)

`docs/handoffs/flaky-tests.md` listed eight tests and jobs that fail at random, and the push to main that merged the audit fixes
failed three more jobs. Each was made to fail on purpose before it was changed, and shown to hold afterwards: the Go tests under
CPU load (8 busy loops on 4 CPUs, 4 copies at once), and the browser suites with Chromium's CPU throttling, which slows the
page's JavaScript 4 to 12 times while the test driver keeps its own speed. Four lines are deleted from the list. Two more have a
failure found and fixed but stay until it has not come back, and two stay as they were with what was tried.

What changed.

1. **`add-machine`, re-enrol step** (`web/tests/add-machine.e2e.mjs`). It failed on main twice in two days (30 November in
   `terminal ui (1)`, 1 December in `terminal ui (2)`), both times at line 675 with the same log: the button "not stable", then
   "detached from the DOM", then 30 s. The test changed the machine's state and then clicked "I've run it, check again", while the
   dialog also reads on its own timer, about every 3 s. On a slow host its read can see the change first and swap the button for
   Done, so the click waits for a button that is gone. (The note on the list guessed the read re-creates the button; it replaces
   it.) The click is now made inside the page, in one step with the look for the button, and the next line checks where the
   dialog ended up, which is the same whichever read got there first. With a 4.5 s pause before the click, which makes the
   dialog's read land first every time, the old test timed out and the new one passes; as committed it passes too.
2. **`terminal.e2e.mjs`, the take-over step** (not on the list). On main the pane of a second page was still `connecting` when
   its 5 s ran out: the second page needs a few seconds to boot and ask for the shell, and the whole test takes about 135 s on the
   self-hosted pool against 65 s on hosted runners and here. The test now waits for the 409 on that page's attach and then looks
   at the pane, and the `live` check after Continue here gets the 20 s that every other attach in that file has. With the second
   page's first attach held back 6 s, the old assertions failed exactly as on main (expected `taken_over`, received
   `connecting`, 5000 ms) and the new ones pass; without the hold they pass too.
3. **The phone browser groups** (`.github/workflows/terminal-browser.yml`). On main's pool `phone-dialogs` took 19.1, 17.8, 20.3
   and 14.8 minutes of its 20 on four runs, and was cancelled at the limit once, with every script in it slower than the run
   before, the untouched ones included; `phone-sessions` took 10 to 19. `launch`, `launch-base` and `add-project-github` (about
   9 minutes together) are a new job, `phone-home`; the Sessions page script moved to `phone-chat`, and `session-end-gaffer` to
   `phone-gaffer`. From the per-script times of the slowest run the groups come to about 12, 11, 14, 5 and 10 minutes. The same 39
   scripts run, each in one group, and no limit was raised. `phone-dialogs` keeps its name.
4. **`TestFetchStopsReadingStream`** (`internal/skillfetch`). The test asked how many bytes the fake server had written when the
   client was done, and a server can be far ahead of a client that has stopped reading: 21 of 300 runs failed under load, the
   server having written 5.8 MB of 9.4 MB. It now counts the bytes the client reads off its connection. A correct client reads
   about 300 KB; a client that drains the body fails the test; under the same load it failed 0 of 300.
5. **The two `scan` tests** (`internal/scan`), and three more with them. The tests that read what a machine said to the
   controller it was leaving used a record kept by the package and keyed by address, which kept different tests apart but not two
   runs of the same one: with `-count` above 1 five tests failed, not two. Each test now installs its own record with
   `recordTold` and gets the old behaviour back when it ends. The package passes `-count=3 -shuffle=on` and `-race`.
6. **`TestExclusiveLockReleasedByProcessDeath`** (`internal/filelock`), "cause not known". The child that holds the lock blocked
   on `select {}`, which in a test binary with nothing else running is a Go runtime deadlock: it printed "locked" and then ended
   itself with `fatal error: all goroutines are asleep`, releasing the lock. The parent's second `Acquire` was refused only if it
   ran before that, so on a loaded machine it was accepted ("simultaneous owner accepted: <nil>", 6 of 300 runs). The child now
   sleeps, and the parent kills it as the test says; 0 of 300 under the same load. The lock was never wrong.
7. **The first attach wait in `terminal-phone` and `terminal-compose`** (`web/tests/helpers/workspace.mjs`, `attached()`). Both
   waited 5 s for a pane to reach `live`, which includes the page booting and drawing its first frame. With the page slowed 12
   times `terminal-compose` failed 3 of 3 at that wait and with it slowed 8 times `terminal-phone` failed (expected `live`,
   received `resynchronising`); both passed at 4 times slower. `attached()` gives the wait 20 s, as in `terminal.e2e.mjs`, and
   `terminal-compose` passed 3 of 3 at 12 times slower, `terminal-phone` at 8 times slower.

What stays on `flaky-tests.md`.

- `terminal-phone` and `terminal-compose`: a failure of the same kind was found and fixed (item 7), but it is not known that it
  is the one seen before (a resize after attach; a line near 86), so the lines stay, with what was found, until they have not come
  back.
- `navigation` ("Browser has been closed"): not reproduced in 4 runs with the page slowed 4 and 8 times or in 6 runs at once. A
  browser killed for memory on a loaded runner would give that message; that is a guess and not something a test can fix.
- `phone-dialogs` job setup: a runner or network fault in `npm ci`, not a test. The docs workflow had a one-off
  `Failed to CreateArtifact: ECONNRESET` on 30 November too, and passed on the next run.

Left alone, on purpose.

- 52 other places in 15 suites wait 5 s for a pane to reach `live` (`desks` 19, `sessions` 13, `sessions-phone` 3, and 12 more
  suites with 1 or 2 each). None of them has failed on CI. If one does, give it `attached()`.
- The `select {}` in the child of `TestManagerProcessDeathRecoversSameShell` (`internal/terminalhost`). The parent kills that
  child itself and needs only the shell it started, so it does not depend on the child staying alive. Read, not run.

What was checked.

- Every fix above was seen to fail first and then pass, as each item says; the Go tests under the load that made them fail, the
  browser ones with the throttling or a pause that makes the slow case happen every time.
- `go test` of `internal/filelock`, `skillfetch` and `scan`; `scan` with `-count=3 -shuffle=on` and under `-race`.
- `terminal.e2e.mjs` through its Go test (`TestTerminalPrivateLifecyclePreservesActualShell`, with `REET_BROWSER_TESTS=1`) passed
  in 66 s, and in 72 s with the 6 s hold; `add-machine`, `terminal-compose` and `terminal-phone` pass as committed.
- The regrouped workflow parses, and the same 39 scripts are in it, each once, each an existing file.

What was not checked.

- Nothing here ran on the self-hosted pool. The throttling slows the page and not the server, the host or the driver, so it is a
  model of a slow host. The groups' times are estimates from the per-script times of two runs there: read the real ones from the
  first runs on main and move a script if a group is near its limit, which is the thing to do, and not raising the limit.
- Items 1, 2 and 7 were run against the built UI with the page's own timers; the 4.5 s and 6 s pauses stand in for a slow host
  and are not a measurement of one.
