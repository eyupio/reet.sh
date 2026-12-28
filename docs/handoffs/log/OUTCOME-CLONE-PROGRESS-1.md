## OUTCOME-CLONE-PROGRESS-1: a clone before a plan is a step of the plan's progress (28 December 2026)

The owner started an outcome from a GitHub repository and saw no progress, only a line of text that had to be scrolled
to. The clone's line sat at the end of the Configuration column, while the plan's steps (PLAN-PROGRESS-1) sit in the
bar pinned to the foot of the page and appeared only once the clone was over.

What changed, all in `web/src/lib/GafferOutcome.svelte`.

- `planProgress` draws `planSteps` rather than a fixed three. `ensureProject` puts a `cloning` step in front of the
  plan's when it really clones; a repository that is already a project shows none. "Write the plan myself" and a work
  order show the clone's step alone, because no plan is asked for.
- The clock runs during the clone and starts again for the plan. There is no Stop: aborting only stops the waiting, not
  the clone on the machine. Cancel still leaves the page.
- A failed clone keeps its step with ✕, and the reason is beside the button as before.
- The way to start cannot be changed while a repository is cloned, as it already could not while Gaffer plans.
- The bars above the steps take their state from classes, so any number of steps works.

Tests. The From GitHub case in `web/tests/gaffer-outcome.e2e.mjs` (1440 px light, 390 px dark): cloning in view at both
ends of the page, failed, then done and planning.

Known limits.

- No percentage. The machine answers a clone only when it ends; `git clone --progress` would need a new negotiated
  feature from the agent through the controller.
