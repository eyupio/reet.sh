## RECONCILE-AUDIT-1: an enrolled machine installs its account's skills in every sign-in mode (5 December 2026)

Why. The machine routes that hand a machine its skill files (the revision download and the skill-import routes) sit
behind `privateSkillAccess`, which required `REET_AUTH=accounts`. With no sign-in or one shared token the machine got a
403, so a skill was never installed, Keep and Use this version could not fetch their files, and the Skills page showed
the skill as waiting for ever (audit finding A-1).

What changed.

- `machineSkillRequest` (`internal/api/private_skills.go`): true for a machine route that carries the id and secret of
  a machine of the account the request is made as. In accounts mode only the sign-in layer's own proof counts (a request
  with a session or token is never turned into the machine by its headers); in `none` and `token` modes it is checked
  with `AuthenticateSyncAgentBuild`.
- `privateSkillAccess` accepts such a request in any sign-in mode and no longer asks it for a same-origin header or a
  personal token on writes. In token mode the machine sends the shared `REET_TOKEN`, which the sign-in layer checks as
  before.
- The browser routes (`/api/v2/skill-bundles*` outside the machine revision GET, `/api/v2/skill-imports*`) are
  unchanged: accounts only.

Checked.

- `TestMachineSkillImportRequiresAccountsMode` asserted the old 403 in `none` and `token`; it is now
  `TestMachineSkillImportWorksInEverySignInMode` (200 with the machine's secret, 403 with a wrong one).

- `TestMachinesInstallSkillsWithoutAccounts` (modes `none` and `token`) failed with "not installed", and passes: the
  skill is installed, its health is `ok`, and `GET /api/v2/skill-bundles` still answers 403.
- `TestSkillsEndToEnd` and `go test ./internal/api -run 'PrivateSkill|RemoteImport'` pass; `private_skills_test.go` is
  unchanged.
