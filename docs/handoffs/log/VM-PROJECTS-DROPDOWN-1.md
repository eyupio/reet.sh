## VM-PROJECTS-DROPDOWN-1: microVM projects stay out of Start an agent and New Factory outcome choices (27 December 2026)

Why. The Project dropdown in **Start an agent** and **New Factory outcome** listed the temporary projects reet made on its
microVMs (the ones shown as `reet.sh · vm-399d.PROD_Snicket`), disabled as "machine not ready". They are not places to
start a new agent or outcome in.

What changed.

- `GET /api/v2/folder-projects` (and the single-project and clone answers) now mark a project on a reet microVM with
  `onVm: true`; projects on machines do not carry it. The existing list behaviour, including showing a VM's project
  under its name for the rail, is unchanged.
- `StartAgentDialog.svelte` and `GafferOutcome.svelte` filter those projects out through `withoutVMProjects` in
  `vmHost.ts`, so neither dropdown nor its auto-selection offers them.
- `docs/projects.md` documents the new field.

Tests. `internal/api/vm_projects_test.go` checks `onVm` for a VM project and its absence for a machine project.
`web/src/lib/vmHost.test.mjs` covers the filter. `npm run check` in `web/` passed: 176 test files and svelte-check with
0 errors and 0 warnings.

Not checked. Go 1.27.1 is not installed in this worktree, so the Go test was not run locally; CI runs it.
