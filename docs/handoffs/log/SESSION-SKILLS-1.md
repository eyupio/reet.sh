## SESSION-SKILLS-1: the session Skills picker offers a skill for insertion only when the session's agent can load it (5 December 2026)

Why. The picker called a skill insertable when it sat in the agent's own folder or the shared `~/.agents/skills`. That is
wrong for Claude Code (it reads only `~/.claude/skills`), for an OpenCode chat (own folder only) and for an old
Antigravity, and it is right for OpenCode's terminal, which also reads `~/.claude/skills`. A skill deleted from the library
was also still offered while its copy sat on a machine.

What changed.

- `sessionReads` (`internal/api/terminal_skills.go`) gives the folders each agent loads: claude own only; opencode own,
  shared and claude, but own only in a chat; antigravity own and shared from 1.5.16, own only before, and shared with a
  note when the version is unknown; every other agent own and shared. `buildSessionSkills` takes that list instead of the
  tool name, and `skillInvocation` lost its unused agent parameter.
- `SessionSkills.Note` (JSON `note`) carries the reason, and the picker shows it above the "were read" line.
- `InstalledSkillsFor` leaves out a skill whose library item is deleted.
- `withoutAnnounced` and `unknownCommand` compare a skill's name with the command name in lower case, not its invocation
  text.

Checked.

- The new tests failed to build before the change (undefined `sessionReads`) and the two edited web tests failed; all pass
  now, with the existing picker and store tests.

Not checked.

- Plan A has not landed, so the table is the whole rule: there is no per-machine reach report yet. Project-folder rows keep
  the same table, so a project `.claude/skills` skill stays "not native" for Cline and Copilot, which do read it there.
- Agent behaviour comes from the audit's agent table, not from running the agents.
