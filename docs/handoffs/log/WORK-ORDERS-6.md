## WORK-ORDERS-6: Bringing a work order is a way to start of its own, in three steps (2026-11-29)

A design critique of Copy prompt for an outside agent scored it 20 out of 40: the prompt was never shown, the project
that changes it sat below the link, nothing held the person's place while they were away with their agent, and the
whole round trip was one grey hint and a text link. The owner chose two equal ways to start and all five fixes.

**What changed (`web/src/lib/GafferOutcome.svelte`)**

- Step 1 opens on a radio group, **Describe it to Gaffer** / **Bring a plan from your agent** (`route`). The Gaffer
  side is as before, less the hint and link. A work order pasted into its box is still read from there (`bring` is
  `route === 'agent' || pastedOrder`), so nothing in the box is re-made mid-paste and the old suites hold.
- The agent side is an ordered list: the project (`where('project')`, with the GitHub repository field), the prompt in
  a read-only box with **Copy the prompt** / **Copy again**, and the work order box. Agent, model, effort and sessions
  follow the list (`where('rest')`).
- The prompt is made by an effect whenever the project, pathways or saved crew change. `promptMade` is kept as a
  promise so the copy still starts inside the click (Safari); the crew list is asked once per project. A failed copy
  selects the prompt in place; the second dialog is no longer used here.
- The private-address line shows before copying. The status line says copied, changed since copied, copied earlier, or
  not copied.
- `localStorage['reet.factory.bring']` holds the project id of a copied prompt. With it set the dialog opens on the
  agent side with that project. It is cleared when a work order is read or the person chooses the Gaffer side. It is
  not used when the dialog opens with an objective or a template.
- On the agent side, text that is not a work order shows what one starts with and **Describe it to Gaffer instead**;
  the only button is **Read the work order**, off until the text is one.

**Left as it was**

- Reading a work order still needs a default Gaffer provider (`orderBlocker`), as Approve does further on. Whether the
  server could read without one was not looked at.
- Attach an image still shows by the work order box.
- No item on Home for a work order that is waited for; the memory is per browser.

**Checked**

- Merged with the add-to-an-outcome paste mode (`addTo`) from WORK-ORDERS-5: that mode shows no choice of way and is
  never opened from the remembered copy.
- `web/tests/work-order.e2e.mjs` covers the two ways, the prompt before and after a project, the stale and failed
  copy lines, text that is not a work order, and closing and reopening.
