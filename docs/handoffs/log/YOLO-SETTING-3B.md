## YOLO-SETTING-3B: Factory asks the Allow YOLO setting before it starts, not only at the launch (29 December 2026)

With **Allow YOLO** turned off in Settings while a run was on YOLO, Factory found out only when the launch was refused: a
microVM could be made and an open session ended first, and the page offered a **Try again** that was refused again.

- **The rule** is in `yoloRefusal` (`internal/gaffer/outcome_no_yolo.go`): the project first, then the setting, so all its
  callers follow. A setting that cannot be read is refused with "Try again", never taken for off. Turning YOLO off always
  works.
- **When it is asked** moved. `startsOnYolo` now comes after `takePlace`, and for a microVM after there is room for one
  (`prepareVM`). A waiting pipeline is read again every few seconds, so asked earlier, the setting off for a moment failed
  every pipeline in line. The project's rule moved with it.
- **The page** gets `yoloAllowed` with `GET /api/v2/gaffer/outcomes`, left out when it cannot be read. `askMeInstead` counts
  only `false`: absent is not off. Factory's YOLO switch follows it too, instead of what it read as the page opened.
- **Settings** says "on this server" and what happens to a Factory run.
- **The owner's choices** (29 December 2026): the same **Continue on Ask me** as for a project; a pipeline in line keeps
  waiting; correct the Settings panel only, not "for this account" elsewhere.
- **Left as it was:** the launch still asks as well; a launch already sent is taken up; an agent at work goes on; a send-back
  by Gaffer or the merge gate is recorded, and the stage it goes to then waits.
- `outcomeFixture` and one API test turn the setting on, because an absent one is off. No assertion changed for that.

**MicroVM code touched:** one check in `prepareVM` (`internal/gaffer/outcome_vm.go`), moved there from its caller.

**Checked:** the new Go tests fail without the change, and the ones for a pipeline in line fail with the rule alone. The runs
are listed in the pull request. All on fixtures.

**Not checked:** a real broker with Factory end to end, real agents, machines and microVMs, a physical phone, a screen reader.

**Known gaps**
- Home's stage details do not offer **Ask me** on a working stage that follows a YOLO run, as they do for a project
  (`StageGlance.svelte`). **Continue on Ask me** comes once the stage is refused.
- The stage panel, **Add pipelines** and **Approve YOLO** can still be pressed while the setting is off. The server refuses.
- **By itself when green** clears a merge stage's own **Ask me** without asking either rule. The start still refuses YOLO.
- A stage on YOLO that failed for another reason offers **Continue on Ask me** as well while the setting is off.
