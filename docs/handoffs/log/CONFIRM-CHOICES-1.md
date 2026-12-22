## CONFIRM-CHOICES-1: The run's choices, open on Confirm launch too (22 December 2026)

A follow-up to RUN-CHOICES-IN-VIEW-1, from checkpoint C's trial (Trial 4). The three choices were open on the pipeline page, but
the person went past it to **Confirm launch**, saw "Gaffer decides" and "Automatic when green" there and found no way to change
them.

`runChoices` is now drawn on Confirm launch as well, in place of its **Approvals** and **Merging** lines, for a new outcome and a
template (which keeps its own merge line). Pipelines added to a running outcome keep that outcome's settings and the lines. The
page before stays mounted while Confirm is open, so the radios there have names of their own: two groups under one name would
clear each other. A handover to an MCP controller now says to make the choices on the same page.

Tests: `work-order.e2e.mjs`.
