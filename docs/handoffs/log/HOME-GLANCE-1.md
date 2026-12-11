## HOME-GLANCE-1: Home shows running stages and sessions as a working glance (11 December 2026)

Why. A working pipeline and a running session showed only a row. The person had to open the Factory or the session to
see what stage was in hand, what it ran on, how long it had been there, or how much it had used, and then go back to
change a mode or effort.

What changed.

- `web/src/lib/home/Glance.svelte`: one floating pane for both lists. It sits beside the row, flips left when there is no
  room, drops below a row that spans the width, stays inside the viewport, follows resize and scroll, closes on Escape,
  and bridges the pointer gap with a short delay. The pane is a child of the row's item, so Tab reaches its controls.
- `web/src/lib/home/glance.ts` and `glance.test.mjs`: the placement rule, tested for the right, the flip, a narrow
  window, a full-width row and both viewport edges.
- `web/src/lib/factory/StageGlance.svelte`: a working pipeline's glance shows the chip, stage in hand, done count,
  objective, project and pipeline position, the stage circles with the stage in hand marked, agent and model, effort
  select, time in the stage, reported tokens, agent activity, a mismatched apply, and
  quick links to the session and the Factory. YOLO is confirmed inline; Ask me and Run mode return the stage. A change
  says when it applies: effort and mode on a running stage take effect when it next starts, as the stage panel does.
- `web/src/lib/terminal/SessionHoverCard.svelte`: the existing card is now interactive. It keeps the state, project,
  host, branch, run time, agent, model, effort, usage and CPU/memory/disk readings, and adds Open session, Theatre,
  Actions (the existing menu) and, for a live structured chat whose machine offers live controls or YOLO, an effort
  select and a YOLO/Ask me switch. The control stays in place through the change so the card keeps focus and shows the
  result.
- `web/src/lib/home/Home.svelte` and `InFlight.svelte`: the Factory working rows and the Continue working rows open the
  pane on hover or focus. The pane replaces the old pointer-events-none card and its `.session-card-pop` wrapper.
- Tests: `web/tests/helpers/workspace.mjs` answers a chat's live controls with none by default, as it does usage;
  `home-waiting.e2e.mjs` and `sessions.e2e.mjs` look for the card in its new `.glance` wrapper.

Tests. `npx svelte-check --tsconfig ./tsconfig.json` (0 errors, 0 warnings), `npm test` (148 files),
`node src/lib/home/glance.test.mjs`, the `home-waiting` and `sessions` browser suites against a built preview, and the
Impeccable detector over the changed files (clean). Checked in light and dark at 1280 px.

Not built. The Planning board's session cards keep their own design and get no glance. A stage's YOLO or effort change
on a session already running waits for that session to start again, as the stage panel says. Live YOLO is still refused
by the server when the account or machine does not allow it, and the card shows that refusal.
