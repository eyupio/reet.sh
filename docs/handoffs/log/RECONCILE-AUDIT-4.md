## RECONCILE-AUDIT-4: the Sync page says which agents each machine's skills reach (5 December 2026)

Why. A machine could hold the library and still not give it to an agent: Claude Code with `CLAUDE_CONFIG_DIR` set
reads another folder, OpenCode with `XDG_CONFIG_HOME` set does too, and Antigravity reads `~/.agents/skills` only from
AGY 1.5.16. The Sync page said "In sync" and nothing about which agents that meant.

What changed.

- The connector reports `Notes` with its skills report: `custom-claude-config-dir` and `custom-xdg-config-home`, from
  `customConfigRoots`. The controller keeps them in a new `notes` column on `machine_skill_reports` (added by
  `migrateSkillReports`) and keeps only the codes it knows. An older connector sends none and an older controller
  ignores them.
- `skillReach` (`internal/store/store_skill_reach.go`) turns the folders a machine reported written, the notes and
  the Antigravity version (`machine_agent_models.agent_version`, compared by its first three numbers) into one
  `SkillReach` per agent, in a fixed order. `SyncMachinesFor` fills `SyncMachine.Reach` (`reach` in the JSON) for
  machines on the skills protocol that are not paused; a machine that holds no skills has an empty list.
- `store.SkillFoldersReadBy(tool)` lists the folders an agent reads, for the session picker.
- The Sync page shows "Reaches Claude Code and Codex." and one line for each agent that gets the skills in part or
  not at all, for machines that are in sync, installing, updating or failed (`reachText` in `syncPage.ts`).

Checked.

- `TestSkillReachSaysWhichAgentsGetTheLibrary`, `TestSkillFoldersReadBy`, `TestSyncMachinesCarryReachFromAReportWithoutNotes`,
  `TestSyncMachinesCarryNotesAndTheAntigravityVersion` and `TestAgentCycleReportsCustomConfigRoots`.
- `node src/lib/sync/syncPage.test.mjs`, `npm run check`, and `tests/sync-page.e2e.mjs` (a long wrapping note in the
  row, 1440, 1024 and 390 px, light and dark; looked at 390 px and desktop in both themes).

Not checked.

- Not tried against a real machine with `CLAUDE_CONFIG_DIR` set.

Second follow-up, from the automated review of the pull request. With `CLAUDE_CONFIG_DIR` set elsewhere but a
`~/.claude/skills` still on the machine, Sync said "Reaches Claude Code", because the installed entries were read before
the custom setting. The custom setting now comes first (as OpenCode's already did), so Claude Code reads "not" with the
sentence about `CLAUDE_CONFIG_DIR`. `TestSkillReachDoesNotCountClaudesDefaultFolderUnderACustomConfigDir` covers it
(seen failing first).
