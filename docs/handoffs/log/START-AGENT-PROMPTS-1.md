## START-AGENT-PROMPTS-1: Use a prompt and Use a skill work before a project or machine is chosen (27 December 2026)

Why. On Start an agent, the two links beside Opening prompt were disabled while no agent was resolved, which is until a
project or machine is chosen. Clicking them did nothing, though neither picker needs a project, machine or agent: they
only put editable text into the prompt field.

What changed.

- `StartAgentDialog.svelte`: both links are disabled only while the form is locked (`busy`, sending, checking or a held
  request), not for a missing `chosenTool`. The inline backslash prompt menu uses the same rule, so it opens before an
  agent is chosen too.
- `start-agent.e2e.mjs`: opens the dialog with no project, machine or agent chosen, inserts a saved prompt and opens the
  skill picker. The check fails without the change because both buttons are disabled.

Checked. `cd web && npm ci && npm run check` passed (176 test files, svelte-check with no diagnostics) and
`npm run build` succeeded.

Not checked. The browser suites were not run here: no Chromium is installed on this machine and Playwright's browser
download is blocked.

Review fix (scope the skill assertion to its listbox). The new check now looks for the `Skill` listbox and its options,
then that the listbox is gone after Escape, rather than counting every `option` on the page: the form's own select
options would otherwise keep the count above zero.
