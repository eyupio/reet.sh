## ORDER-ANYWHERE-2B: a pasted work order is recognised in the launch bar and the backlog (28 December 2026)

What [CARRY-TASK-2B](CARRY-TASK-2B.md) left out. Start an agent already offered **Review the work order**; Home's launch bar
and the backlog's composer refused the same text as "Start the prompt with a word, not a dash."

- `WorkOrderOffer.svelte` is the one line all three show. It opens New Factory outcome with the text unchanged and the one
  project chosen, as Start an agent does (`onstartoutcome`). Nothing is read until the person asks there.
- As there, it is offered only where the account has Factory and while no image is attached, as images would not go with it.
- A saved backlog item is not changed or deleted, and edits made to it before handing over are not kept: the offer says the
  saved item stays as it was. A new item whose first character is the order's dash is still refused, and now says what to do.

**Not done:** a work order in a code fence, or after a blank line or other words, is offered too but can still be saved or
started as a prompt, as in Start an agent. Starting a saved item from its card does not look for one. Start an agent opened
from Sessions, Machines or a desk has no way to Factory, so it offers nothing. Any other backlog item cannot be sent to
Factory. No launch request, permission, approval or microVM code changed.
