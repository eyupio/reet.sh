## SESSION-FOLLOW-1: The session panel follows the terminal (28 December 2026)

Seen on dev.reet.sh: a two-minute-old shell in `~/reet`, with Claude Code started by hand in it, had #1271 in its panel, a
pull request merged on 20 December. The panel read the folder the session began in and showed the pull request of whatever
branch that was left on.

- **Earlier pull requests.** `Broker.InspectSession` leaves out one merged or closed before the session was created and answers
  `earlier_pull`. Shared checkouts only: a later session in a `.reet/worktrees/` folder keeps the run's pull request.
- **Following.** `inspect-follow-v1` lets the controller name the session, and `Manager.FollowDir` picks the folder when asked:
  Claude Code's, then the pane's, then where the session began. The answer names it in `InspectResult.Dir`.
- **Claude Code.** Its process does not move when the agent changes folder (checked in 2.1.358), so `pane_current_path` misses
  a worktree. `~/.claude/sessions/<pid>.json` names the conversation, and each message in its file carries `cwd`. Neither
  format is documented: if either changes, the pane's folder is used.
- **The page** lets go of a pull request, listing or preview read in the folder the session left. It used to keep a known
  pull request over any reason.

Not covered:

- Other agents' own idea of where they are, Claude Code with `CLAUDE_CONFIG_DIR` moved, and a subagent's worktree.
- Once the agent leaves or removes its worktree, the panel leaves that worktree's pull request too.
- `LiveDir`, which desks reopen a shell in, is unchanged: it stays the terminal's own folder.
