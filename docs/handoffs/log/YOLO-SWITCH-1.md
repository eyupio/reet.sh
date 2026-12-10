## YOLO-SWITCH-1: a YOLO switch on the Factory list and in the short confirm sheet (10 December 2026)

Why. A started outcome could only be put on YOLO by opening a pipeline and folding **Settings for this outcome**, so
it was effectively hidden. The Factory list had no outcome-level control, and the account and agent refusals were only
found after the click. The work-order short confirm sheet also kept the approvals choice folded, so YOLO was not
offered in the open when the person confirmed the plan.

What changed.

- `factory/factoryList.ts`: `yoloOwners(items)` names the one item per outcome that carries the switch: its first
  waiting item, else its first working one. Finished, stopped and archived items never carry it.
- `factory/Factory.svelte`: reads the account's Allow YOLO setting once and preflights the outcome's agents against
  the catalogue. A control that cannot turn on says why (account not allowed, or an agent with no YOLO option) instead
  of disappearing. Turning on still goes through the existing confirmation; turning off does not. The server remains
  the authority, so its refusals are still shown.
- `factory/WaitingItem.svelte`: an optional `yolo` prop (`on`, `canTurnOn`, `why`, `run`) draws
  **Approvals for this outcome: Ask me/YOLO** with **Switch to YOLO…** or **Make them ask me**. Home passes nothing.
- `GafferOutcome.svelte`: the short confirm sheet shows the Approvals choice (YOLO off by default, same confirmation
  and wording) in the open; the folded row keeps decisions, limits and trust. The sheet scrolls to its start when it
  replaces the form, so the added choice does not leave it opening part-way down on a phone.

No Go or API change. Work orders still carry no YOLO field; the choice is the interface's own.

Tests. `factoryList.test.mjs` covers the single owner per outcome, the working fallback, and finished and archived
items. `factory-decision.e2e.mjs` drives the list's own switch on and off through its confirmation on desktop and a dark
phone, and checks the account refusal is explained rather than hidden. `factory-decision.e2e.mjs` and `factory-pieces.e2e.mjs` scope the
Settings-row buttons and the recommendation to the detail, since the list now carries the same labels and its own
`.why` line.

Not checked. No live machines or physical phone; the later verify stage checks light and dark at 390 px and desktop.
The list preflight cannot know a live session that refuses the switch (it is still reported after the click); it only
covers the account and agent refusals.
