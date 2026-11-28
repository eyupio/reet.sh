## GAFFER-FALSE-STOPS-1: a provider save that changes nothing the person allowed no longer stops every goal (28 November 2026)

**What was wrong.** On a live controller all five followed Factory goals stopped together with "Session access, provider
or sharing permission changed", then were released and stopped again about every 70 seconds, while their agents were
working. The audit log showed one `gaffer-provider-updated` just before the first stop. Every provider save moves the
provider's revision; grants and goals are pinned to it, so `goalAuthority` refused all of them. `reviewStoppedGoal`
then released each goal as soon as its session moved on, without checking access, and the next review stopped it again.
An automatic "again" decision failed on the same grants and spent one of the stage's decisions.

**What changed.**

- `SaveGafferProviderFor` (`internal/store/store_gaffer.go`): when kind, address, model, sealed key, enabled, local-only
  and the three allow flags are all unchanged, the save carries the new revision into the provider's Gaffer context
  grants, worker grants and goals in the same transaction. Any other save leaves them pinned to the old revision, as
  before.
- `ReleaseGafferGoalWatch` checks `goalAuthority` before a stopped goal becomes active, so a goal without its access
  stays stopped and is not released and stopped in turn.
- `reviewGoal` (`internal/gaffer/goals.go`): only `ErrNotFound` or no row from `CheckGafferGoal` is a change of access.
  Any other error leaves the goal due for the next look.
- `reviewStoppedGoal`: a goal stopped with `goalAccessNote` is released when access holds again, without waiting for
  the session to move. Anything the person changed moves a pinned revision, so only a passing fault can pass (a failed
  read, or a session shown as a terminal for a moment while its machine reconnects, see `adoptSessionMode`).

- A new key is not a change of what was allowed: the destination is the same, so a rotated key keeps the goals.
- `pipelineStop` leaves a stop with `goalAccessNote` to the person, so Gaffer spends no decision on a stop that "again"
  cannot clear. `SessionDecision` and `PipelineDetail` say "Only you can allow this again" for it instead of "Gaffer is
  deciding this".
- **Have Gaffer look again** on such a stop (`reviewAgain` in `web/src/lib/factory/PipelineChoices.svelte`): when the
  goal is not allowed but setup is, a confirmation names the provider and what it will read and send, then calls the
  goal's setup with `resume`, which grants and resumes in one transaction. A provider that is paused or no longer
  allowed session text and code is refused with a message that names Gaffer settings; the dialog never widens the
  provider.
- `SetupGafferGoal` takes `reviewNow`: a resume by setup on a pipeline stage, or after the working model halted,
  reviews the work already there, as a plain resume does. Without it an allowed-again stage with an idle agent waited
  for progress that was never coming.

**Checked.** `go vet ./...` and `go test ./...`. `npm run check` in `web/` (135 test files, no type errors).
`factory-decision` and `gaffer-factory-session` browser suites against a built UI. New tests in
`internal/gaffer/goal_stuck_test.go`: a rename and a rotated key keep the goal followed and allowed; narrowing the
provider stops it and progress does not release it; an access stop that holds again is released; an access stop is not
put to Gaffer and is resumed by one setup. Three of them were run against the code before this change and fail there.
`TestQueuedGafferInstructionCannotOutliveItsProviderModelOrAccountPermission` asserted that a rename cancels a queued
instruction; its revision case now changes the address instead.

**Not checked.** The new confirmation was not opened in a browser, in light or dark or at 390 px: no browser suite
has a fixture for a goal stopped for access. It is the existing `ConfirmDialog` with new words. `go test -race` and the
`mcp/` tests were not run. Nothing was run against a live controller.

**Known limits.**

- The confirmation is offered from the Factory card and the session's decision. A goal outside the Factory is allowed
  again from its own **Look after this session** dialog, as before.
- `GOAL_ACCESS_NOTE` in `web/src/lib/gafferOutcome.ts` repeats the controller's note word for word; change both
  together.
