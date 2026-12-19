## CARRY-TASK-2B: Carry the task and project between direct work, saving for later and Factory (19 December 2026)

Stage 2B of [the roadmap](../../roadmap.md). Before this, typed text never moved between ways of starting: Start an
agent had no route to the backlog or Factory and cleared its prompt on close, and a work order pasted anywhere but the
Factory outcome box started as an ordinary prompt.

- Start an agent takes an optional `onhandoff` and `delivery`. Home passes both, so under the opening prompt it offers
  Save for later and, where the account has Factory, Deliver it as a reviewed change. Each closes the dialog and hands
  the prompt and chosen project to the board's composer (`planSession(opener, carried)`, `SessionComposer`
  `initialPrompt`) or to `GafferOutcome` (`initialObjective`, `projectId`, both existing props). Other pages that use
  the dialog pass neither and are unchanged. The offer is hidden while images are attached, as they would not carry.
- A prompt that `isWorkOrder` recognises is offered as Review the work order, which opens the same Factory dialog with
  the text unchanged. Nothing is read until the person presses Read the work order there.
- A carried prompt counts as an unsaved change in the composer, so closing it asks before discarding.
- In `GafferOutcome`, switching from Describe it to Gaffer to an outside agent moves the outcome text into Your task
  (it used to stay in the box now labelled for the pasted work order, which then said it was not a work order), and
  switching back restores it when the box is empty and clears the task, so a later edit and switch carry the edit.
- The hand-off buttons are 44 px tall on a touch screen.

No launch request, permission, approval, VM or stored preference changed.

Checked: web build, Svelte checks, 156 unit test files, and the workbench (new hand-off cases at 1440 light and 390
dark, no writes), work-order (new route case), factory-controller and first-session browser suites. The work-order
suite was already failing on `main` on two lines that expected `Agent’s default model`, where the wording became
`Agent’s default model and effort` in #1181; those lines were updated. Neither the work-order nor the first-session
suite is in a CI list (`web/tests/ci-*.txt`), which is how that went unnoticed.

Not done here: the backlog item, the launch bar and the composer do not yet detect a pasted work order, and a backlog
item cannot be sent to Factory. Recorded for stage 3: the planning composer, the launch bar and Start an agent are
three prompt forms with their own defaults.
