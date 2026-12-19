## START-WORK-1B: Put decisions first and explain the two ways to start work (19 December 2026)

Stage 1B of #1232. Home puts Waiting for you above the optional guide. Start work keeps the existing callbacks, gives direct sessions and Factory plans separate explanations, and keeps terminal and planning actions together. Updated the guide, documentation and browser expectations. This changes no launch request, permission, VM control or saved preference.

Strict docs build, rendered docs checks, web build, 156 unit test files, Svelte checks, first-session, workbench and simulated VM launch suites passed. Checked a writer without a project or provider, inspected desktop and phone captures and exercised the existing dialogs using fixtures. See the PR for final suite results. No real providers or VMs used. First-time user observation remains open.

The Home waiting suite passed with its fixture clock fixed. CI also exposed a race in the saved-template test. Creating the source through the launch API woke the controller before the test could settle that revision. Reuse the template tests' stored source with empty review skills, exercise the real save and launch routes and require the review stage to survive. Only the fixture and assertions changed.
