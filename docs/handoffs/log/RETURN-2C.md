## RETURN-2C: Say what a finished session means and keep the way back to it (19 December 2026)

Stage 2C of [the roadmap](../../roadmap.md). Home's Continue working already listed finished sessions for a day, with
the prompt excerpt and an Open session link in each row's details, and the Sessions page keeps the history. What was
missing was what a stopped session means for its result, a route from a Factory session to its delivery review, and
the way to older history while the list held five or fewer rows.

- `resultLine` (`sessionStatus.ts`, unit tested) gives one sentence for a finished, failed, ended or stopped-waiting
  session, and for any session in a Factory pipeline. It never calls a stopped agent a checked or verified result, and
  for Factory says acceptance comes from Factory's review and merging is a separate approval.
- `InFlight.svelte` shows it in a row's details, labels the prompt excerpt `Asked:`, links a Factory session to
  `/factory?pipeline=<outcome>.<key>` (Review it in Factory), and always shows All session history.
- New browser suite `web/tests/home-results.e2e.mjs`, added to `web/tests/ci-terminal-ui.txt` so CI runs it:
  finished, failed, ended and Factory rows before and after a reload, at 1440 light and 390 dark, with no writes.

No status word, session state, Factory rule, acceptance or merge behaviour changed.

Checked: web build, Svelte checks, 156 unit test files, the new suite, and compact-work-items, session-board and
home-waiting. Not checked with real agents or a real Factory delivery. First-time user observation remains open.

Found for later stages: a direct session's turn ending is reported with the same word, Finished, whether or not the
agent did what was asked; reet has no evidence for direct work, which stage 4 can address if direct sessions are to
carry checks.
