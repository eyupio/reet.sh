# Unstable tests

A test that fails at random gets a line here with an owner, what is known, and a date by which it is fixed or deleted.
When it is fixed, delete the line and say how in the handoff entry. Never skip a test to hide it. The owner is the
person who answers for it, not necessarily who fixes it.

| Test | Where | Seen | What is known | Owner | Fix by |
| --- | --- | --- | --- | --- | --- |
| `terminal-phone` browser suite | `web/tests` | once, on a pull request | Failed on a resize after attach; passed 4 of 4 runs locally. Cause not found. | jnnngs | 8 December 2026 |
| `navigation` browser suite | `web/tests` | once | "Browser has been closed", then passed. Cause not found. | jnnngs | 8 December 2026 |
| `phone-dialogs` job setup | `terminal-browser.yml` | once, on main | `npm ci && npm run build` failed in the job's setup step before any suite ran; a network or runner fault, not a test. Not reproduced. | jnnngs | 8 December 2026 |
| `terminal-compose` browser suite | `web/tests/terminal-compose.e2e.mjs` (about line 86) | once or twice, straight after `terminal-phone` in a local sequence of runs | Passed on four straight reruns and in the final sequence; the cause was not found. | jnnngs | 8 December 2026 |
