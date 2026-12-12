# Factory pipeline review

A person should be able to answer three questions before handing work over. Who decides what happens next? Which agent, model and reasoning effort will each stage use? What can I change safely?

## 1. Make the imported plan editable

Start in GafferOutcome with the existing work order read and launch payloads. Show a numbered assignment grid that folds into a vertical timeline on narrow screens. Expand a row to change its worker or skills, including individual parts and pathway overrides. Keep the brief, tier crew, backups and stage structure available in the advanced editor. Show readiness reasons close to affected stages. Keep approval, trust and merge checks intact. Verify an unedited order sends the same request as the existing editor and an edit affects only its target.

## 2. Move local review to a dedicated page

Extract the review from the dialog into a shared Factory route for Gaffer proposals, templates and imported contracts. Preserve the source draft, focus and scroll across Work order, Pipeline and Confirm. Keep add-to-outcome and steering-only orders scoped to their existing outcome. Warn before discarding edits. Preserve return links, browser Back and keyboard navigation. Never start from navigation or refresh. Keep source and decision authority separate.

| Entry | Source | Decision authority |
| --- | --- | --- |
| Describe | Gaffer | You or Gaffer, according to decisions |
| Import | External work order | You or Gaffer, according to decisions |
| Delegate | MCP connection | Named connection while authorised |

MCP can start directly today. Show a handoff with its permissions and monitoring link. For preflight review of MCP proposals, add an explicit opt-in draft and approval exchange with the controller. Bind approval to the reviewed revision, machine, connection and user. Reject stale approvals and duplicate starts. Preserve authorised direct starts and label them clearly. Never infer control from the author or claim a pending start has been approved.

## 3. Make corrections predictable

Expose tier, agent, model and effort inline. Use machine capabilities, distinguish default from unsupported, and preserve full model IDs. Show assignment source, ordered backups, skills and stage instructions on expansion. Offer fixes only for verified compatible choices. Preview the affected stages and any lost backups before applying to a selection or tier. Default to one stage. Support undo and reset to the original draft. Never mutate saved crew implicitly. Recheck readiness after edits and before confirmation. Distinguish advice from blockers.

## 4. Carry the same view into live work

Reuse the stage sequence on Confirm, running outcomes and history. Show machine, authority, approval policy, trust, limits and merge permissions before local start. Keep YOLO unavailable under MCP control. Use server state for controller name, activity, waiting and takeover. Test silence for 30 minutes, revocation, reconnect and handover to the user or Gaffer. Keep the timeline readable without motion or colour. Announce changes without stealing focus.

## Release checks for each slice

Run web checks, production build and relevant browser suites. Cover light and dark at 390, 768 and 1440 px, long model names, keyboard, touch, reduced motion, split stages, multiple pipelines, unavailable agents and missing crew. Test that no review action starts work. Run controller and API tests whenever permissions or persistence change. Update Factory help, changelog and handoff with each slice.
