## SESSION-SKILLS-3: the start dialog says which skills the chosen machine and agent do not have (5 December 2026)

Why. A prompt could name a skill (`Use the pdf skill.`) for a machine or agent that cannot load it, and nothing said so
until the agent failed to find it. The Use a skill list also left out a skill that was written and never published,
because the dialogs read the shelf only.

What changed.

- `GET /api/v2/machines/{agentId}/skills?tool=<agent>&chat=1&dir=<folder>` answers `SessionSkills` for a machine before
  a session exists. `sessionSkillsFor` is now the one builder both it and the session route call, so the chat flag and
  the stored Antigravity version feed `sessionReads` and the note on both. `SessionSkills.Missing` (JSON `missing`)
  names the Active library skills with no native copy there, plus those reet holds no copy of (`HasCopy` false), sorted
  by lower-cased name. A `tool` that is not a launch agent is a 400, "Choose an agent.".
- `resolvedMachineHost` is the alias-resolving host lookup split out of `sessionMachine`. The plan called it
  `machineHost`, but that name is taken by an unresolved lookup that eight other files use.
- `missingSkills` (`web/src/lib/terminal/skills.ts`) finds the names a prompt asks for in the sentence a skill pick
  writes, case-insensitively and only whole names. `machineSkills` (`terminal/api.ts`) reads the route and takes an
  optional `dir` after the signal, so a skill that lives only in the chosen project folder is not called missing.
- The start dialog and the backlog composer read the route when machine, agent, chat or folder change, and show a
  `role="status"` line under the prompt. A failed read shows nothing and blocks nothing.
- `SkillPromptPicker` takes `missing` and `where`: such rows go to a last group, "Not on this machine", disabled with
  "Not on <host> for <agent> yet.". It and `readPromptLibrary` ask for `library=1`, so a written, never-published skill
  is listed and its `{{skill:}}` token resolves.

Checked.

- `TestMachineSkillsNamesActiveSkillsTheAgentCannotLoadThere` returned 404 before the route existed;
  `TestMachineSkillsCarriesTheNoteForTheChosenAgent` showed no note. The new `skills.test.mjs` cases failed on the missing
  functions. All pass now, with the `start-agent` browser suite, looked at at 390 px and desktop in light and dark.

Not checked.

- The prompts page has no machine, so it still offers a skill reet holds no copy of. The launch bar is unchanged.
- `{{skill:}}` tokens are not filtered: the line reads the final prompt text whatever put the sentence there.
- The picker's status line still counts the disabled rows in "ready to use".

Follow-up (same day). The `phone-zoom` browser suite fails on any API call its shared mock does not answer, and Home's
composer now reads the new route, so CI failed with "unmocked API calls: GET /api/v2/machines/.../skills". The shared
mock (`web/tests/helpers/longtext.mjs`) now answers it with nothing missing. Checked: `phone-zoom`, `phone-dialogs`,
`tablet`, `desks`, `add-machine`, `agent-accounts` and `account` against a built UI.
