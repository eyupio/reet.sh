## YOLO-TO-MERGED-1: one YOLO confirmation takes a Factory run to merged (28 December 2026)

Why. A run on YOLO still stopped at Ready to merge, even one approved with **By itself when green**, until a second
confirmation. A stage's page offered **Follow the run (YOLO)** beside **YOLO**, two names for the same thing on such a
run, and the owner read the first as a weaker YOLO. Asked (askme) what YOLO should do at the merge, they chose: run to merged.

What changed.

- Choosing YOLO sets all three choices: approvals, **Gaffer decides** and **By itself when green**. In the launch form
  (`chooseYolo` in `GafferOutcome.svelte`) Ask me puts back what was chosen before. On a started run, **Approvals: YOLO**
  now does what the list's switch does (`setYolo`); each choice can still be changed after.
- `POST .../yolo` takes `merge`, which says the confirmation covered merging. `SetOutcomeYolo` then sets `AutoMerge` and
  `YoloMergeOK` on every pipeline with a merge stage and starts the merge of one at Ready to merge. Without `merge` it
  does as before, so a page loaded before this change, or a yes to a controlling agent's request, allows no merge.
- Taking YOLO off clears both on pipelines it covered, so they wait again.
- An approval or template start is the yes to both only when it also sends `yoloMerge` (`CreateOutcome`). A page loaded
  before this change sends YOLO and `autoMerge` alone, having said the merge would wait, so it does.
- `MergesByItself` is also false when the merge stage is set to **Ask me**; choosing By itself when green clears that.
  The stage panel keeps Ask me on a merge stage as its own setting even on an Ask me run, because following the run does
  not hold an automatic merge.
- A template's start takes `autoMerge` for all its pipelines; the form sends it only on YOLO. A template saved from a
  YOLO run does not keep the merges YOLO allowed, or a later start on Ask me would merge by itself.
- The stage panel shows **YOLO** and **Ask me** only, pressed for what the stage runs on, and says whether that is the
  run's mode or the stage's own.

Left as they were. A run already on YOLO keeps waiting until **By itself when green** is chosen. Pipelines added to a
YOLO run still stop at Ready to merge, as the add dialog says. Gaffer still hands back a stage after three decisions, and
questions that need the person's words.

Tests. `TestYoloWithMergeRunsToMerged`, `TestMergingByItselfClearsTheMergeStagesAsk`, and the changed
`TestAYoloPipelineStopsAtTheMergeUnlessThePersonConfirmedIt` and template launch test (gaffer). `factory-decision`,
`factory-pieces`, `factory-templates`, `gaffer-outcome` and `work-order` e2e follow the new flow.

Not checked. No live run was taken to a merge on this build.
