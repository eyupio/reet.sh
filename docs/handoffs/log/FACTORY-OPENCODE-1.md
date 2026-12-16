## FACTORY-OPENCODE-1: OpenCode sign-in warning follows the model's provider; saved effort reaches OpenCode stages (2026-12-16)

Seen on dev.reet.sh: a Factory outcome review listed "No OpenCode sign-in was found" on every stage and "Default" effort
for every stage, with the models `ollama-cloud/deepseek-v4.1-flash:1214`.

- Sign-in: the machine's read of OpenCode covers the Zen and Go keys only (`internal/agentaccounts/opencode.go`). A model
  named `provider/model` with any other provider, such as `ollama-cloud`, signs in with that provider's own key, which that
  read does not cover. `startHint` (and so Start agent and Factory launch readiness) now says nothing for it, and launch
  readiness says "Sign-in not checked" (quiet) instead of "No sign-in found". The same warning in `reet_list_crew_options`
  (`sign_in_not_found`) is per agent, not per model, and is unchanged.
- Effort: a favourite or per-agent default effort was filled into a stage only where the machine listed the level, and
  OpenCode lists its levels only after a model is chosen, so it never was. `launchDefaults.offersEffort` now also fills low,
  medium or high for OpenCode when the machine takes start options but lists no level. A refusal at start is already
  retried once on the agent's default (`outcome_effort.go`), so the cost of a wrong guess is one refused start.
  The review table shows an unset effort as the person's default for the agent where they have one.

The Factory review's summary list gains a "Runs on" row: the project's machine, and, where that machine can host microVMs,
"Factory stages do not run in a microVM yet." (`vmChoice` in `vmHost.ts`). It says nothing about VMs on a machine that
cannot host them. Seen passing in `gaffer-outcome.e2e.mjs`; not looked at on screen in light, dark or at 390 px.

Not done: the microVM choice for Factory outcomes (part 3 of `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`).
Nothing in `internal/gaffer` knows about VMs yet, so Factory stages always run on the machine itself.

Checked `go test ./internal/gaffer`, web unit tests and `svelte-check`. Not checked: a browser run, or a live OpenCode with
an effort; the review-table label was not looked at on screen.
