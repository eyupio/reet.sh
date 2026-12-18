## FACTORY-WIZARD-UX-1: roomier Factory wizard, YOLO in microVMs, and microVM reasons before approval (18 December 2026)

Why. A person reported the New Factory outcome window as cramped, with scrolling up and down between the plan and its
approval choices, YOLO not selectable, and running in a reet microVM not working. The dialog's plan step was one long
column and its primary actions sat at the bottom; the plan review was also the only place a microVM refusal appeared,
after Approve. YOLO was turned off whenever a microVM was chosen, though the design says a microVM keeps the same
YOLO gates and follows its host's YOLO setting.

What changed.

- `web/src/lib/terminal/WorkspaceDialog.svelte`: `wide` dialogs are 1040 px at most, so the wizard has room for two
  columns. `GafferOutcome.svelte` asks for `wide` on every step, not only Plan.
- `web/src/lib/GafferOutcome.svelte`: Plan, Template and Confirm use a work grid with the plan or pipelines on the
  left and a sticky Launch choices/readiness panel on the right at 900 px and wider, and the main actions in a
  sticky footer at every width. The objective step's submit bar is sticky too. On narrow screens the panel stacks
  under the plan, and the footer keeps the main action in view.
- `GafferOutcome.svelte`: the Runs field now says why a microVM is not offered (VMs off, machine not Linux, no
  GitHub repository, or the machine's own missing reasons) instead of hiding the field. Launch readiness and Approve
  now check the host's live microVM places and whether a merge stage needs a `GH_TOKEN` the host does not hand its
  VMs, matching `vmRoom`. The fleet is polled while either kind of blocker holds the plan, so fixing it on Machines
  clears the block without reopening the wizard.
- `GafferOutcome.svelte` and `internal/gaffer/outcome_runs.go`: YOLO keeps its existing gates in a microVM; the
  extra "Runs on the machine" gate and the refusal of `yolo` with `eachInVm` are gone. The VM's agent inherits its
  host's YOLO setting, as the design says.
- `web/src/lib/api.ts`: `GafferOutcomeInput` names `eachInVm`.
- `web/tests/gaffer-outcome.e2e.mjs`: covers YOLO approved with `eachInVm`, the Runs reason when the host has no
  template, and the GH_TOKEN blocker before review. `internal/gaffer/outcome_vm_test.go` expects YOLO in a microVM to
  be accepted. `docs/factory.md` updated.

Checked. `go test ./internal/gaffer -run 'TestAPlanThatCannotRunEachPipelineInAVMIsRefused|TestAPipeline|TestAStageOfAPipelineWithAVM'`;
`npx svelte-check`; `npm test` in `web/`; the `gaffer-outcome`, `gaffer-factory`, `factory-templates` and
`factory-pieces` browser suites against a fresh build (1440/1280/390, light and dark where each suite covers them).

Not checked. No real microVM was started. The `work-order` browser suite was run and fails on an existing readiness
wording mismatch (`Agent’s default model and effort`), unrelated to this change. The microVM template's installed
agents are still not visible to the wizard, so a stage whose agent the template lacks fails when it starts rather than
in Launch readiness.
