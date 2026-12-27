## FACTORY-RUN-SETTINGS-1: the launch's three choices stay in view on a started run (27 December 2026)

Why. Checkpoint C, trial 6: a run on YOLO with the person deciding is "Partly YOLO", and the page offered it only
**Switch run to YOLO…**. The way back to Ask me was to hand Gaffer the decisions first, then press **Make it ask me**. The
person asked for that to be fixed and for these settings to be much easier to change, and chose (askme) the three
choices of the launch, always in view, each changed on its own.

What changed (web only).

- `PipelineDetail.svelte` draws **Approvals**, **When a stage stops** and **Merge** under the stages of an unfinished
  outcome, in place of the run mode line and of the controls folded into **Settings for this outcome**, which is now only
  read. When the page is narrow and something waits for the person, they follow what waits.
- `setApprovals` in `Factory.svelte` sends only the YOLO request, with a confirmation of its own; who decides is left alone.
  The list's switch and the approval card's still change both together (`setYolo`).
- The Factory list offers **Make it ask me** as well as **Switch run to YOLO…** on a run that is Partly YOLO.
- A choice is ticked once it is saved: cancelling a confirmation or a refused change leaves the old one ticked.
- YOLO cannot be picked where the account or an agent does not allow it, or while an agent outside reet decides, and the
  reason is there. The server's rules are unchanged and still the ones that count.
- `stageOnYolo` follows the run's approvals alone, as the controller's `stageYolo` does. Before, a Partly YOLO run marked
  no stage although its agents acted without asking.

Tests. `factory-decision.e2e.mjs`: each choice on its own, a cancelled confirmation, the way back from Partly YOLO on the
page and in the list, YOLO refused with its reason, a dark phone, and that no width from 320 to 1024 px pushes a choice off the page. The list step fails without its fix.
`factory-pieces`, `gaffer-factory` and `gaffer-factory-session` follow the controls to their new place.

Not checked. A real run on a machine: checkpoint C carries on with this once it is deployed.
