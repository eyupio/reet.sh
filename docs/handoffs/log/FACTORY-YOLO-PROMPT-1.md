## FACTORY-YOLO-PROMPT-1: Switch to YOLO on the approval prompt, and an effort for a stage still to come (10 December 2026)

Why. A pipeline started without YOLO could only be moved to YOLO from the Approvals row in the collapsed facts, so the
person kept pressing Allow once. A stage still to start also showed "No effort setting" for OpenCode, which lists
efforts per model only from a running session.

What changed.

- `shell/Approval.svelte` takes an optional `onyolo` and then shows Switch to YOLO beside Deny; its buttons wrap.
- `factory/PipelineDetail.svelte` passes it for an unfinished outcome not already on YOLO. `Factory.svelte`'s `setYolo`
  keeps the usual confirmation, then switches the outcome (`setGafferOutcomeYolo`, unchanged) and allows the waiting
  command with `chatAnswer`; a refusal of that answer is ignored, as the switch may already have let it through.
- `factory/StagePanel.svelte`: for a stage that is not running, an empty effort list from the machines is read as
  unknown, so the start levels and their hint are offered. The crew settings still say "No effort setting".
- `AgentsSettings.svelte`: the default favourite model of each chat agent but Cline gets an Effort select, saved with
  `setModelFavouriteDefaultEffort` (the route already accepted it; the page offered no control, and the catalogue says
  OpenCode takes no effort).

Not done. The browser launch paths (`resolveLaunchDefaults` in `models.ts`, so the Start dialog and the Home composer)
still clear an effort for OpenCode, because the catalogue says it takes none, so the saved OpenCode effort is not yet
applied there; a chat and a terminal need telling apart first. The Home and bell cards and `WaitingItem.svelte` do not offer the switch. No server change: the outcome
YOLO route and the New Factory outcome Approvals choice already existed.

Checked. `svelte-check` clean. No test covers the two component changes.
