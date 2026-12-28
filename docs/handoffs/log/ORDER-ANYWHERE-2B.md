## ORDER-ANYWHERE-2B: a pasted work order is recognised in the launch bar and the backlog (28 December 2026)

What [CARRY-TASK-2B](CARRY-TASK-2B.md) left out. Start an agent already offered **Review the work order**; Home's launch bar
and the backlog's composer refused the same text as "Start the prompt with a word, not a dash."

- `WorkOrderOffer.svelte` is the one line all three show. It opens New Factory outcome with the text unchanged and the one
  project chosen, as Start an agent does (`onstartoutcome`). Nothing is read until the person asks there.
- As there, it is offered only where the account has Factory and while no image is attached, as images would not go with it.
- A saved backlog item is not changed or deleted: the offer says it stays. Saving a new item that is a work order is still
  refused, as a prompt that starts with a dash is, but now says what to do.

**Not done:** starting a saved item from its card does not look for a work order. Only one with words before its first line
can be saved, and it starts as the prompt it was saved as. Any other backlog item cannot be sent to Factory. No launch
request, permission, approval or microVM code changed.
