## START-TERMINAL-0: The plan for a plain terminal's start (25 December 2026)

[The plan](../../superpowers/plans/2026-12-25-plain-terminal-start.md) for part 4 of
[the design for starting a session](../../superpowers/specs/2026-12-23-starting-a-session-design.md): New terminal opens
the terminal's page at once, with its steps, and the shell's prompt comes under them. Nothing is built yet, and nothing
changes for anyone running reet.

Found while planning, and settled in the plan.

- The server carries a start with no agent already, an empty microVM included, and the start's page and its sidebar row
  draw one. The browser's two New terminal pages do not use it: they make the microVM themselves, so closing the page
  loses the wait.
- A shell's screen is redrawn whole when a browser joins it, so the steps cannot be written into it. They stand above it.
- A quick shell whose answer is lost borrows the form's retry today. The form will post a start, so the quick shell asks
  again by itself.
- After a restart, whoever started a plain terminal is told that its prompt was not kept. It has none.
