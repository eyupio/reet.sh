## HELD-MERGES-4D: merges that wait do not hold up other work, and one made by hand is noticed (29 December 2026)

Four small faults around a merge that waits, each reproduced before it was changed.

- **Three held merges stopped every new outcome.** `CreateGafferOutcomeFor` counts at most three starting outcomes. A
  pipeline that is `starting` or `waiting` with `mergeHeldSince` set now only waits, as one in line does. `advancing` still
  counts: a send-back leaves the old `mergeHeldSince` until `advancePipeline` clears it. The thirty open are counted as before.
- **A held merge asked GitHub every 2 seconds.** After its first `checksEvery` (a minute) `mergeAsked` lets it ask once every
  `checksEvery`. The pipeline is still looked at every 2 seconds. Do not simplify this to a longer `passOver`: a send-back,
  Wait for me, a pause and the outcome's other pipelines would then wait a minute too. The whole gate still runs before a launch.
- **`reet_set_pipeline_merge` claimed to hold an approved merge.** It now answers `applied: false` with why, or, where it did
  switch off merging by itself, `applied: true` with the same warning. The approval is never touched. A merge launch that was not
  answered keeps its approval, so it is told the same.
- **A merge made by hand at Ready to merge was not noticed.** `reconcileReady` reads one such pipeline a pass (every 10
  seconds), the one read longest ago, and each at most once a minute. Do not read them all in one pass: a machine reads one
  GitHub view at a time, and in a trial with 24 waiting the gate of a merge just approved could not read, which withdrew its
  acceptance. What merged at a commit that was not accepted goes to delivery review, as it did for a followed pipeline.
- The delivery review's sentence for that was untrue when the criteria were reworded after the acceptance, so it is reworded.

**A check that failed at random, fixed at its cause.** `TestBrowseOfflineMachineAnswersAtOnce` ran its requests on Go's fake
clock beside a controller started on the real one. When background work handed the store's connection to such a request, Go
ended the whole process (`send on synctest channel from outside bubble`), whichever test was running. The controller now runs on
the fake clock too. For that, `deadFetcher` has no listener, and the channel that wakes the folder worker belongs to its server
and not to the process: either one outside the clock holds it still, and a request that waits would hang and not fail.

**Decided by the owner** (29 December 2026): build all four. Told first that a held merge can start up to a minute later, and
that a merge made by hand starts the pipelines that wait for that one with no other click.

**MicroVM code touched:** none.

**Checked:** each part of the change has a test that fails with it taken out, and each of the two shortcuts above fails one.
`TestAMergeHeldForLongStillStartsWhenItsCheckPasses` passes without the change: it guards against a limit that never asks again.
The runs are listed in the pull request. All on fixtures.

**Not checked:** a real machine or GitHub, and several accounts with pipelines at Ready to merge at once.

**Known gaps**
- With more than six pipelines at Ready to merge, each further one adds about 10 seconds before a merge made by hand is noticed.
- A merge at a commit the folder does not have (**Update branch** on GitHub, then merge) is still not noticed.
- An approval given before reet knows the pull request's number can still start one merge session, which finds it merged.
- `reet_set_pipeline_merge` still says it worked while a merge session that started by itself is running.
- A pipeline waiting for a microVM place, or for room to be followed, still counts towards the three.
