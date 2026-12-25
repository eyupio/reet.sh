## FACTORY-START-0: The plan for a Factory outcome's start (25 December 2026)

[The plan](../../superpowers/plans/2026-12-25-factory-outcome-start.md) for part 5, the last of
[the design for starting a session](../../superpowers/specs/2026-12-23-starting-a-session-design.md): Start opens the
Factory on the outcome, each pipeline in the list shows the step it is at, and the selected one shows all of them with
what its agent will be told first. Nothing is built yet, and nothing changes for anyone running reet.

Found while planning, and settled in the plan.

- While its microVM is made, a pipeline's saved state is still `waiting`, so the page says "Waiting its turn" of one that
  is cloning.
- **Stop starting sessions**, pressed while a microVM is made, does not stop that pipeline: its agent is asked for once the
  microVM is there. A test that was not kept showed it; the plan has one, with the fix.
- Every write to an outcome raises its revision, and the page's buttons send the one they saw. Steps are saved without
  raising it, or presses in the first minute would be refused more often than now.
- The results page after Start was given its colours on 24 December, a day after the design was approved. Its owner chose
  the Factory in its place, and it stays for an outcome that an agent controls and for a pasted work order that did more
  than add pipelines.
