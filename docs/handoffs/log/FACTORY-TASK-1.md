## FACTORY-TASK-1: the Factory prompt takes the person's task as they type (29 November 2026)

**Bring a plan from your agent** in **New Factory outcome** builds a prompt for an outside agent, then asks the person
to copy it and write the task on its last line. This change puts the task in the dialog: the copy-prompt step has a
**Your task** field, and what is typed is appended after the prompt's final `Task:` line as the person types and when
it is copied. That follows the prompt's existing convention: `outsideAgentPrompt` already ends with a bare `Task:`
heading and tells the agent to work on the task at the end of the message, so the task needs no new section.

What changed.

- `gafferOutcome.ts`: `withTask(basePrompt, task)` trims the task, appends it once after the base prompt, and returns
  the base untouched for an empty or whitespace-only task, so clearing the field restores the prompt exactly.
- `GafferOutcome.svelte`: the copy-prompt step shows a labelled, three-row task textarea with a linked hint and a
  65,536-character cap. The readonly prompt box renders the base with the task, and the copy action reads the task at
  click time through the existing `copyLater` promise, so clipboard text matches what is on screen. With no task the
  copied line reads "Copied." rather than claiming a task was added.
- Tests: `gafferOutcome.workorder.test.mjs` covers append-once, trimming, internal newlines kept, empty and
  whitespace-only tasks leaving the base untouched, and a task that repeats earlier prompt text still appended once.
  `work-order.e2e.mjs` types a task, sees the prompt update live, copies it and reads the task back from the clipboard,
  then clears the field and sees the prompt as it was.

Checked: the work order browser suite (Chromium, 1440 light and 390 dark), `svelte-check` (0 errors, 0 warnings), the
production build, and `node src/lib/gafferOutcome.workorder.test.mjs` (16 pass). The task field was seen rendered at
390 px dark and desktop light; spacing and the empty state looked like the modal's other fields.

Not checked: the focus ring was not seen, and no real phone, Safari or Firefox was used.
