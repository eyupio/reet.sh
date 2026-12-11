## MULTI-REPO-3: the Start an agent screen can add other projects (11 December 2026)

Why. Slices 1 and 2 made the machine and API side of a multi-project session. This one lets a person pick the projects.

What changed.

- `StartAgentDialog.svelte`: once a saved project is picked, a group "Also in this session (optional)" lists the
  account's other projects on the same machine, each with a tick and, when ticked, Change or Reference. Up to 4. Shown
  only for terminal agent starts on a machine that advertises `with`; the picks go out as `with: [{projectId, label}]`.
- `terminal/api.ts`: `LaunchRequest.with`, `Capabilities.with`; `with` is sent only when non-empty, so every other body is
  unchanged.

Tests. `terminal.test.mjs` (body with and without `with`), `start-agent.e2e.mjs` (a project on another machine is not
offered; Docs as Reference is sent).

Not done. The Home sentence launch bar (`LaunchBar.svelte`) and saved drafts do not carry extra projects. Light, dark and
390px screenshots were not taken; the CSS uses tokens only and 44px targets on coarse pointers.
