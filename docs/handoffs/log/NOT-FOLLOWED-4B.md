## NOT-FOLLOWED-4B: Supervision stopped, worker still running (20 December 2026)

Stage 4B, second slice, in [the roadmap](../../roadmap.md) and [stage-4.md](../stage-4.md). A pipeline the controller no
longer follows (`unfollowed`: the person stopped following the outcome, the outcome was stopped while a stage was starting or
advancing, or Gaffer could not follow a session that started) keeps its worker's session running. Home and the Factory filed it
under finished as "Stopped", with Try again in the detail only, and nothing said the worker was still running.

Such a pipeline whose session still runs (`sessionState` running, no uncertain launch) is now its own kind of item,
`unwatched` (`factoryList.ts`): "Not followed", waiting for the person, its stage marked as waiting, counted in Home's summary as
"not followed". It says the worker is still running and offers two separate actions:

- **Follow again**: the existing retry, which keeps a session that still runs and follows it again;
- **Stop the worker…**: asks first, then ends that session on the machine as the sessions list does (`endTerminal`, history
  kept, the same request ID if the answer was lost). Nothing was following it, so the outcome is not touched.

Once the session has ended or gone, the pipeline is "Stopped" under finished, as before. Factory's list of running chats not
followed no longer offers that session a second time, since its pipeline offers Follow again. No server change.

Tests: the `unwatched` kind, its choices and stage node in `factoryList.test.mjs` (an ended or gone session, or none, stays
`halted`); the summary in `homeWaiting.test.mjs`; a `home-waiting` browser case at 1440 light (Follow again posts one retry) and
390 dark (Stop the worker asks first, Cancel sends nothing, confirming ends that session once), with both buttons at 44 px on
the phone and no sideways scroll. Each fails without the change.

**Not done:** MCP has no stop-the-worker tool. No real machine. No microVM code changed.
