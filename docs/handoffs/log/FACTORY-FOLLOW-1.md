## FACTORY-FOLLOW-1: offer the next Factory session when the open one ends (6 December 2026)

Why. With a Factory stage open in Sessions, the stage finishes and the screen stays on the ended session ("This session has
ended") while the next stage starts elsewhere. The person had to find it in the list.

What changed.

- `web/src/lib/factory/follow.ts`: `followTarget` picks where to offer: the same pipeline's next stage if its session is
  running, else a working Factory session (this outcome's first). `readFollow` reads the saved auto-follow choice.
- `TerminalWorkspace.svelte`: a bar above the session screen, shown while the open Factory session is closed and a target
  exists. **Switch to it**, a **Follow the Factory automatically** checkbox (saved as `reet.factory.follow`, off by default)
  and a dismiss. Auto-follow switches only from a session that was live while open here, so opening an old ended session
  from history never bounces you away.

Checked. `follow.test.mjs` (4 cases), `theme.test.mjs`, `svelte-check` (0 errors).

Not checked. Not looked at in a browser at 390 px or in light and dark, and not tried against a live pipeline.
Auto-follow is per browser, not per account.
