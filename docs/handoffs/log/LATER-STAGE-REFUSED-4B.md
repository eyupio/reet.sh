## LATER-STAGE-REFUSED-4B: a later stage that could not start waits for the person (29 December 2026)

Closes the known gap in [NO-YOLO-2](NO-YOLO-2.md): a pipeline refused at its second or a later stage was filed under
"Finished or stopped". It now waits in Factory and on Home, in the bell and for an MCP client, as a refused first stage did.

- **The rule** is `CouldNotStart` (`internal/gaffer/outcome_manage.go`) and `couldNotStart` (`factoryList.ts`): not an
  uncertain launch, and `failed`, or `unfollowed` with no session. The session id is cleared just before a later stage
  launches, so a refused one has none. No note text or stage number is read.
- **What the person stopped is saved as `cancelled`**, so it does not look like a refusal: a pipeline stopped before its
  next stage with no session (`settleStoppedOutcome`), a launch refused after the stop (`setOutcomeSession`), and an
  unanswered one that Check the machine finds started nothing, or has ended (`CheckPipelineLaunch`). A launch refused after
  the stop keeps its reason, and its row in the outcome's history.
- Rows of the first kind saved before this change are recognised by their exact note. There is no migration, and nothing
  starts by itself.
- A later refusal is still saved as `unfollowed`, not `failed`: Send back and editing the criteria depend on it.
- **Archive all finished outcomes** leaves out an outcome with a pipeline that could not start, a failed first stage
  included (the owner's choice). A pipeline already archived on its own does not hold its outcome back.
- A stage refused before the person stopped its outcome keeps waiting (the default, as a failed first stage did).
- In the detail, Archive is not filled beside a filled Try again, for a failed first stage too.
- The project counts leave out archived pipelines. "What is waiting" links the pull request, so a refused merge stage keeps
  its link. Over MCP, an archived failed pipeline no longer has `needs`.

**MicroVM code touched:** none that makes, wakes, keeps or removes one.

**Checked:** Go tests for each stop and each MCP answer, and page cases at 1440 px light and 390 px dark on Home and in
Factory; each fails with its part of the change taken out. The whole of `internal/gaffer` with the race detector, the page's
checks and the eleven browser suites that touch Factory, Home or pipelines pass. All on fixtures.

**Not checked:** real agents, machines and microVMs, a physical phone, a screen reader.

**Known gaps**
- Try again cannot work once a microVM an agent worked in was destroyed: a new one is made only while the pipeline has no
  folder yet. `docs/factory.md` now says so.
- When another project, the one that holds the folder or the microVM, forbids YOLO, the card shows Try again, which is
  refused again. Its reason names the way out.
- A pipeline in a microVM whose host is away shows "Failed", not "Waiting for" the machine.
- The bell does not know which machines are away, so it can say "Failed" where Home says "Waiting for" the machine. The
  count is the same.
- An account that lost access before the next stage was asked for keeps the earlier session, so it still looks like a stop.
- A launch refused just after a stop, before this change, cannot be told from a refusal and shows as "Failed".
- A launch already unsure before a stop becomes `cancelled` once checked, or "Failed" if another pipeline was tried again
  in between.
- After a backup restore, which marks starting outcomes stopped, a launch that was unsure and is then checked is filed as
  stopped, with a note that says Try again.
- `gafferOutcome.ts` still sums a refused later stage up as "started but not followed yet" and "not followed".
- A pipeline stopped between stages with no session can be tried again but not sent back, as after Stop following.
