## UNCERTAIN-LAUNCH-4B: A launch reet cannot confirm is checked, not tried again (20 December 2026)

Stage 4B, first slice, in [the roadmap](../../roadmap.md) and [stage-4.md](../stage-4.md). A pipeline whose launch was sent and
not answered (the machine went offline or did not reply in time) may have started its session. The controller already kept that
request (`UnsureRequest`) and took the session up on Try again, but Home and the Factory showed the pipeline as plain "Failed"
with "Try again", and a later stage's uncertain launch as "Stopped" under finished.

Such a pipeline is now its own kind of item, `uncertain` (`factoryList.ts`): "Not sure it started", waiting for the person, its
stage marked as waiting rather than failed, counted in Home's summary as "not sure it started". Its one action is "Check the
machine" (card, detail and Home); Try again is not offered. The check (`CheckPipelineLaunch` in
`internal/gaffer/outcome_manage.go`, `POST …/sessions/{key}/check`) reads the controller's record of that launch, which the
machine updates when it reconnects:

- never received, or refused: the request is cleared and the pipeline is an ordinary failure, with Try again;
- started and still running: the pipeline is tried again with the request still held, so the controller asks that request first
  and takes the session up, never starting a second;
- started and ended since: the request is cleared, the note says so, and Try again starts it afresh;
- not answered yet: nothing changes, and the person is told the machine has not answered.

The notes an uncertain launch leaves now say "Check the machine once it can be reached" instead of "Try again". Nothing retries
an uncertain pipeline by itself: the controller already did not, and Gaffer's own "restart" decision is for stopped sessions,
not failed launches.

Tests: `TestAnUncertainLaunchIsCheckedAndTakenUpOnceTheMachineAnswers` and `TestAnUncertainLaunchWhoseSessionEndedIsLeftToTryAgain`
in `internal/gaffer/outcome_disconnect_test.go` (both fail when the check is a plain retry: the first retries before the machine
answered, the second starts a new session at once); the `uncertain` kind and stage node in `factoryList.test.mjs`; the summary in
`homeWaiting.test.mjs`; a `home-waiting` browser case at 1440 light and 390 dark (chip, no Try again, 44 px button, no sideways
scroll, the check posted once and the pipeline leaving the list).

**Not done:** MCP's `reet_retry_pipeline` still retries an uncertain pipeline as before (the retry asks the old request first, so
it cannot start a second session); there is no MCP check. No real machine. No microVM code changed.
