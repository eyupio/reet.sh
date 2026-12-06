## RECONCILE-AUDIT-10: machines list the skills in Pi's, Antigravity's and Copilot's own folders (5 December 2026)

Why. A machine's inventory showed the skills in Codex's own folder but not those in Pi's, Antigravity's or Copilot's,
so a copy there could not be seen next to the library (H-3, the read-only scan).

What changed.

- `homeDirs` (`internal/scan/scan.go`) reads `~/.pi/agent/skills` as `pi`, `~/.gemini/config/skills` as `antigravity`
  and `~/.copilot/skills` as `copilot`. `managedFolders` is untouched, so reet writes none of them.
- `contentobs.ValidScope`, `scanHomeAgents` (`internal/api/skill_reconcile.go`), `store.AgentLabel` (Pi, Antigravity,
  Copilot) and the web labels (`machines.ts`, `MachineSkillImports.svelte`: "... (scan only)") know the three agents.
  A scan of them makes no library item, as for Codex.
- `jobBackupFolders` (`internal/scan/restore.go`) leaves the three out (`ownFolderAgents`): `homeDirs` also feeds it,
  and a backup must never be restored into a folder reet only reads.
- Task 9's link following reads a link into any `homeDirs` folder, so a link into one of the three is now read too,
  as for Codex; the content-observation tests expect nothing else.

Checked. `go test ./internal/scan ./internal/contentobs ./internal/store ./internal/api -count=1` pass;
`go build ./... && go vet ./internal/...`; `npm run check` in `web/` (0 errors). The new tests failed first
(`pi: []`, `pi is not a valid scope`, a library item `mine` made by the scan).
