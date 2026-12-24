## START-PAGE-0: The plan for a start's own page (24 December 2026)

[The plan](../../superpowers/plans/2026-12-24-session-start-page.md) for part 3 of
[the design for starting a session](../../superpowers/specs/2026-12-23-starting-a-session-design.md): Start opens the
session's page at once, with its steps, and the page becomes the session. Nothing is built yet, and nothing changes for
anyone running reet.

Found while planning, and settled in the plan.

- `TerminalWorkspace.svelte` already owns the address, the sidebar and the polling of a session's page, so a start is
  drawn there with a stand-in session. A page of its own would jump when the session comes.
- The session listing leaves out a start that worked, so the "Ready in…" line would be lost on a reload. It will name
  that start when it is asked about its session.
- `project_exists` is found by the clone and not by the post, so it is said on the start's page and not in the form.
