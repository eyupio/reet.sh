## MERGE-WAIT-4D: a merge GitHub keeps waiting can be sent back (29 December 2026)

An approved merge waits at the merge gate for a check that runs or never reports, with no time limit. It was listed as
running, and Send back was refused.

- **Held** is `HeldAtMerge` (`internal/gaffer/outcome_manage.go`): the merge stage in hand, no session, no unanswered
  launch, and the outcome not stopped. Anyone who may send a pipeline back may do so then, within the same limits. It is
  judged again inside the write. `mergeHeld` in `gafferOutcome.ts` is the same rule on the page.
- **The gate's reading loses to the person.** It reads GitHub for seconds with nothing locked. What it then writes is
  dropped when the pipeline was sent back meanwhile (`setOutcomeSession` compares `SendBacks`), and the launch is written
  only if the record still asks for that very launch and a merge is still wanted (`mergeWanted`).
- **Found on the way:** on main a merge still started after Wait for me, or after Stop and Try again, pressed during that
  read. The same check covers both.
- **The owner's choice** (29 December 2026): after one hour it is under Waiting for you, as **Merge waiting**.
  `mergeHeldSince` (new JSON field, no migration) is set when the gate first waits. A read gives it only once the hour has
  passed, so no write or event marks the hour. The merge still goes ahead by itself.
- The page sends `heldMerge` with a send-back made on a held merge, so one confirmed after the merge started is refused and
  the running merge is not ended.
- The hour restarts once the merge has waited in line for its machine, its plan or room, or is approved again. No event marks
  it, so the controller skill says to read the outcome once after about an hour.
- **Test fixed on the way:** `TestGafferAcceptsADeliveryEveryCriterionOfWhichPassed` stopped waiting at Gaffer's first note,
  which also says GitHub (since DELIVERY-CHECKS-4), and failed on a slow runner. It waits for the decision now.
  The race detector then caught `outcomeFixture` writing `checksEvery` while an earlier rig's service read it. The three test
  timings are set once, in an `init`.
- No **Withdraw approval** button: sending back to an earlier stage does it, though a pipeline that
  merges by itself merges again after its stages, and the dialog says so. It also says to turn GitHub's auto-merge off
  first. reet does not refuse when it is on: the owner chose no exception for it.

**MicroVM code touched:** `outcome_vm.go`, only the argument of `setOutcomeSession`. Its writes gain the send-back check. No
machine update.

**Checked:** each new guard and reset was taken out in turn (`go test -overlay`) and a new test failed. `factory-pieces` covers the
page at 1280 px and 390 px, light and dark. The runs are listed in the pull request. All on fixtures.

**Not checked:** a real GitHub check, real agents and machines, a physical phone, a screen reader.

**Known gaps**
- A pasted work order cannot send a held merge back. It says to use the Factory page.
- A required check named wrongly in the project's settings is not cured by sending back. The note names the check.
- Follow-ups are in [next-slice.md](../next-slice.md): held merges count towards the three outcomes that may be starting, and
  a held merge asks GitHub every 2 seconds.
