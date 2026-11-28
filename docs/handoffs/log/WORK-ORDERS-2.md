## WORK-ORDERS-2: The work order flow says what it read, keeps the focus, and no longer borrows Gaffer's controls (2026-11-28)

A design critique and a measured audit of the work order flow (WORK-ORDERS-1) scored it 22 of 40 on the usual ten
heuristics and 18 of 20 on the technical audit. Nothing was broken; it read as Gaffer's review with a work order poured
into it. This fixes what they found, inside the dialog's existing look.

**Work orders (`web/src/lib/GafferOutcome.svelte`, `gafferOutcome.ts`)**

- A work order naming a project the person does not have no longer opens the plan on whatever project was selected. The
  first step stays, Project is cleared with the reason under it, and the plan opens only on a project they chose.
- A plan read from a work order has no **Reply to Gaffer**, **Send reply** or **Decline proposal**. It opens on one
  line that takes focus: what was read (pipelines, stages, criteria, any crew suggestion), that nothing starts until
  approval, and that a work order cannot switch on YOLO, folder trust or a merge by itself.
- **Copy prompt for an outside agent** has a sentence explaining the round trip, a line in the prompt telling the agent
  what to write and to hand it back, lasting ✓ feedback, the copy-by-hand screen when the browser refuses the
  clipboard, and a note when the controller's address works only on the person's network.
- Focus goes somewhere useful after Read, Back, **Use my saved crew**, a failed add and closing a copy-by-hand screen.
- Pasting a work order no longer moves the primary button: the Sessions field stays, disabled, reading
  **Set by the work order**.
- The pasted line says which kind it is (a new outcome, or adding to one that is running) and the first step is named
  **Work order**. An outcome that finished meanwhile disables **Approve and add** and says what to do next.
- **Suggested by the work order** no longer looks like a link. The copy-by-hand screen has **Select all**.

**The older plan review, at the owner's request**

- Launch readiness says each identical note once, with who it affects (`factory/launchReadiness.ts`).
- The folder-trust line names the agents that will run the stages, not always the outcome's own agent.
- A long acceptance criterion is shown in full at phone width (`factory/CriteriaEditor.svelte`); what is saved is
  unchanged.

**Checked.** `npm run check` (135 test files, svelte-check 0 errors). `web/tests/work-order.e2e.mjs`, 16 cases at
390 px and desktop, light and dark, asserting each focus move, the button staying within 8 px, and no blank block
opening. The other Factory suites (`factory-pieces`, `factory-delivery`, `factory-templates`, `factory-decision`,
`gaffer-factory`, `gaffer-outcome`, `pathways-choice`) pass. The design detector found nothing in the changed files.
Screenshots of each state were looked at; two layout defects found that way (a blank gap, the Agent field out of line)
were fixed before this entry.

**Not checked.** A live run on a controller with accounts, a machine and a Gaffer provider. A screen reader. The Go
suite was not re-run: no Go file changed.

**Left alone, on purpose.** Whether a work order should open a shorter sheet of its own instead of the plan review,
and whether the round trip should live on the outcome with copy and paste side by side. Both are redesigns and were
raised with the owner as questions, not built.
