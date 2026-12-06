## ACCOUNTS-ONLY-CONTROLS-1: controls that only accounts can use say so on a token or open instance (5 December 2026)

Why. Skill History, Import a machine skill and Copy to other machines call routes that answer only in accounts mode
(`/api/v2/library-history/*`, `/api/v2/skill-imports`, `/api/v2/setup/fleet/*`). On a token or open instance the
controls showed for a writer and then failed when pressed. Prompts already said "Prompts need an account." instead.

What changed.

- `App.svelte` passes `accounts={authMode === 'accounts'}` to the Setups and Skills pages. `SkillsPage`, `SkillRow` and
  `SkillDetail` pass it down; `SetupProfiles` takes it too. `EnvironmentSync` already had it (`canAdd`).
- Without accounts, a writer gets a line in place of each control: "History needs an account." (in the opened skill),
  "Importing a skill from a machine needs an account." (Machines, when a machine is listed) and "Copying a setup to other
  machines needs an account." (Setups). The history route is not read, and the active fleet batch is not asked for.
- A viewer in accounts mode sees neither the control nor the line. Create a setup and Connect a machine are unchanged.
- Not gated: `/library`, which another change retires. A machine's own skill download is open in every mode (D6) and
  is not touched here.

Checked. New sections in `web/tests/skill-open.e2e.mjs` ("history needs an account"), `web/tests/setups.e2e.mjs`
("copy needs an account") and `web/tests/machine-import.e2e.mjs` (open instance), each for accounts, open and viewer
where the suite can; seen failing before the change and passing after. The three suites pass in full; `npm run check`
and `npm test` in `web/` pass.
