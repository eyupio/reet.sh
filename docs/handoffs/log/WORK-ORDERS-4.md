## WORK-ORDERS-4: The prompt for an outside agent has a place for the task, and says how to use pathways (2026-11-29)

First real run of the copied prompt: the agent fetched the skill, then had nothing to write a work order for, because
the prompt said "the task I describe" and gave no place to describe it. The pathway names were also joined with commas,
and names that hold commas could not be told apart.

- `outsideAgentPrompt` (`web/src/lib/gafferOutcome.ts`) now asks for "the task at the end of this message", tells the
  agent to ask once if it is empty, lists pathways one to a line with a note to name one only if the task asks, and
  ends with an empty `Task:` line. The use line (`hostedUsePrompt`, `installPrompt`) is unchanged.
- `factory-contract/SKILL.md`: a paste-route agent with reet's tools connected runs `reet_check_work_order` before it
  prints the order; an empty task is asked for once; no Project line means `project:` is left out.
- Tests: `gafferOutcome.workorder.test.mjs` (including a pathway name with commas) and `work-order.e2e.mjs`.

Not done: `SKILL.md` still sends agents to the other pages for the header keys and limits; moving the essentials into
it was left as a separate change.
