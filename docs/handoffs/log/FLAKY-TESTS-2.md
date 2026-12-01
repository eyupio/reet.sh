## FLAKY-TESTS-2: the two browser failures on main's first run after the regrouping are fixed, and the stall in a third leaves a trace next time (1 December 2026)

The first push to main after FLAKY-TESTS-1 (#1018) failed three jobs: `phone-gaffer`, `terminal ui (3)` and the new
`phone-home`. None of the suites in them had been changed by that pull request (`session-end-gaffer` only moved from
`phone-sessions` to `phone-gaffer`). Two reproduced here and are fixed; the third did not, and is on the list with what is known.

What changed.

1. **`session-end-gaffer`** (`web/tests/session-end-gaffer.e2e.mjs`, line 99; not on the list). The suite asserts that arriving
   at the review and looking at it share and start nothing, by counting every request that is not a GET (bar the end and seen
   calls). The chat composer asks for suggested skills 650 ms after it opens (`SkillBuddy.svelte`), a read sent as a POST, and
   when it lands depends on how long the page took to reach the assertion. On the pool, where the page is slower, it landed
   first and the suite saw one write, `/api/v2/skill-buddy/recommendations`. The request is now left out of the count, as
   `factory-delivery`, `gaffer-factory`, `gaffer-outcome` and `session-workspace` already do. With a 1.5 s pause before the
   assertion, which makes it land every time, the old suite failed with that one write and the new one passes.
2. **`terminal-question`** (`web/src/lib/terminal/TerminalQuestionCard.svelte`, `web/tests/terminal-question.e2e.mjs`, line 204;
   not on the list). This one was a fault in the page, not only in the test. The test taps an option that asks for a second tap and
   presses Escape to cancel it. When the terminal connects, `TerminalPane` focuses it, unless focus is inside an element marked
   `data-keeps-focus`; the question card was not marked. On a slow page the terminal connected after the tap and took the focus
   from the option, so Escape went to xterm's hidden input, which swallows it, and the card never saw it (a probe on `window`
   saw the key in the capture phase, aimed at `TEXTAREA.xterm-helper-textarea`, and not in the bubble phase). The card now carries
   `data-keeps-focus`, the mechanism the pane's own comment describes for a panel above it that holds the person's focus, and
   the marker has no other reader. A new check holds the terminal's ready back until after the tap and then asks where the focus
   is: with the old card it was gone, with the new one it stays, and Escape cancels. With the page slowed 8 times the old suite
   failed every time (3 of 3) and the new one passed 2 of 2; at normal speed it passes.
3. **`run-browser-suites.sh` leaves a trace when a job is cancelled** (`scripts/run-browser-suites.sh`). The runner printed a
   script's output only when the script ended, so the stalled `phone-home` run (below) left a group header and nothing in it. A
   run that is cancelled while a script is going (the job's time limit, or a person) now says which script it was and prints the
   last 60 lines of what it had written. A script that hangs, with the job cancelled after 3 s, printed only the group header
   before and prints the script's name and its output now; a passing and a failing script print exactly what they did.

What stays on `flaky-tests.md`, added.

- **`launch`, in the new `phone-home` job.** On its first run on main it was still going 16 minutes after it started, and the job
  was cancelled at its 20 minute limit with no output. It takes 1 to 3 minutes on the pool otherwise (48 to 165 s), and the jobs
  that ran beside it were not slowed that much, so it looks like a hang. Not reproduced: 6 runs at once with the page slowed 4
  times all passed (about 6.6 minutes each under that load). The new trace in item 3 is what the next one will leave.

The first real times of the regrouped phone jobs, on main's pool: `phone-chat` 15 minutes (estimated 14), `phone-dialogs` 11 (12),
`phone-sessions` 9 (10), `phone-zoom` 10, and `terminal ui` 17, 21 and 17 (shards 1, 2 and real). `phone-gaffer` took 9 and failed in
`session-end-gaffer`; `phone-home` stalled in `launch`. The `add-machine` re-enrol step and the take-over step of `terminal.e2e.mjs`,
fixed in FLAKY-TESTS-1, passed in this run.

What was checked.

- Items 1 and 2 were seen to fail first and then pass, as each says. `npm run check` (142 test files, `svelte-check` with no errors
  or warnings) passes with the card change, as do the browser suites `session-end-gaffer`, `terminal-question`, `home`,
  `attention-contract` and `sessions-phone` against a build of it.
- The runner was tested with a script that passes, one that fails and one that hangs, and with two real suites.

What was not checked.

- Nothing here ran on the self-hosted pool. The 8 times slowdown is Chromium's CPU throttling on the page only; it models a slow
  host and is not one.
- The focus fix keeps the terminal from taking focus from the card only; whether another element above the pane should carry the
  marker too was not looked for.
- The runner change was run under `sh` (dash) here; CI runs it under the runner's `sh`, which is expected to be the same.
