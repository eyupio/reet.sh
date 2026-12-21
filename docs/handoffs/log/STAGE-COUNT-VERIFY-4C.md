## STAGE-COUNT-VERIFY-4C: the stage count counts the verify stage criteria add (21 December 2026)

Follow-up to VERIFY-CREW-4C (#1283), the "Not done" it recorded. The person chose it while the checkpoint C trial waits.

The line under a pipeline's stage chips in New Factory outcome ("5 stages, each in an agent session of its own.")
counted only the stages ticked. Since VERIFY-CREW-4C the dialog sends, shows and counts in its readiness line the verify
stage that acceptance criteria add, so this line was the one place that left it out. It now counts the stages from
`withVerify`, as the plan and the request do, and when the criteria added the verify stage it says so: "Your criteria
add the Verify stage." A pathway's pipelines do not show this line and are unchanged.

Tests: `web/tests/work-order.e2e.mjs` checks the line for a work order's pipeline with two criteria and a split code
stage ("6 stages, 1 split into parts: 7 agent sessions in all, one after another. Your criteria add the Verify stage.");
it failed before the change (the line read 5 stages and 6 sessions). Browser suites against the built UI with the
change: work-order (35 of 35), gaffer-outcome, gaffer-factory, factory-templates, factory-delivery, factory-controller
and workbench pass. `npm run check` passes.

**Not done:** nothing further on this line. No microVM code changed.

Also brings `docs/roadmap.md` (stage 4 status) and the continuation note in `docs/handoffs/stage-4.md` up to date for the
next session: the trial is on hold at the person's word, and the follow-ups that wait on their choice are listed there.
