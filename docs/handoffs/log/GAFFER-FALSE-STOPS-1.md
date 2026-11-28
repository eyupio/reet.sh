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

**Checked.** `go test ./...`. New tests in `internal/gaffer/goal_stuck_test.go`: a rename keeps the goal followed and
allowed, narrowing the provider stops it and progress does not release it, and an access stop that holds again is
released. `TestQueuedGafferInstructionCannotOutliveItsProviderModelOrAccountPermission` asserted that a rename cancels a
queued instruction; its revision case now changes the key instead.

**Not checked.** No browser suite and no run against a live controller; no UI changed.

**Known limits.**

- Goals already stopped by an earlier save are not repaired: their grants are pinned to a revision that is gone, and the
  person has to review sharing for each session once.
- A key change is treated as a change of what was allowed, so rotating a key still stops the provider's goals.
- An access stop is still put to Gaffer as a "question" when the outcome's decisions are Gaffer's, though "again" cannot
  work until the person has reviewed. `pipelineStop` could leave that stop to the person.
- The Factory card's error for this stop names Worker messages and Context sharing but does not link to where they are
  reviewed.
