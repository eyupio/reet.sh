## CLAUDE-IMPORT-1: Claude Code now loads the agent rules (13 December 2026)

Why. Claude Code reads `CLAUDE.md` and never `AGENTS.md`, and the repository had no `CLAUDE.md`, so a Claude Code
session started here saw none of the two-file rule, the house style or the traps.

What changed.

- `CLAUDE.md`: a three-line file that imports `AGENTS.md`, so there is one copy of the rules and it costs about 3 KB of
  context.

Checked. No test or script reads `CLAUDE.md`; `scripts/check-notes.sh` only names `AGENTS.md` in its messages.

Not checked. Nothing runs; no code changed.
