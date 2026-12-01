# Unstable tests

A test that fails at random gets a line here with an owner, what is known, and a date by which it is fixed or deleted.
When it is fixed, delete the line and say how in the handoff entry. Never skip a test to hide it. The owner is the
person who answers for it, not necessarily who fixes it.

| Test | Where | Seen | What is known | Owner | Fix by |
| --- | --- | --- | --- | --- | --- |
| `terminal-phone` browser suite | `web/tests` | once, on a pull request | Failed on a resize after attach; passed 4 of 4 runs locally. With the page's JavaScript slowed 8 times (Chromium CPU throttling) the suite failed at its first attach wait, which allowed 5 s; that wait now allows 20 s, as `terminal.e2e.mjs` does, and the suite passed at 8 times slower. Whether the failure seen on the pull request was that wait is not known, so the line stays until it has not come back. | jnnngs | 8 December 2026 |
| `navigation` browser suite | `web/tests` | once | "Browser has been closed", then passed. Cause not found. Not reproduced in 4 runs with the page slowed 4 and 8 times, nor in 6 runs at once. The message says the browser process went away; on a loaded runner a browser killed for memory would do that, which is a guess and not something a test can fix. | jnnngs | 8 December 2026 |
| `phone-dialogs` job setup | `terminal-browser.yml` | once, on main | `npm ci && npm run build` failed in the job's setup step before any suite ran; a network or runner fault, not a test. Not reproduced. | jnnngs | 8 December 2026 |
| `terminal-compose` browser suite | `web/tests/terminal-compose.e2e.mjs` (about line 86) | once or twice, straight after `terminal-phone` in a local sequence of runs | Passed on four straight reruns and in the final sequence; the cause was not found. With the page slowed 12 times the suite failed 3 of 3 at its first attach wait (line 46), which allowed 5 s; it now allows 20 s and passed 3 of 3 at 12 times slower. The failure near line 86 was not seen again, so the line stays until it has not come back. | jnnngs | 8 December 2026 |
