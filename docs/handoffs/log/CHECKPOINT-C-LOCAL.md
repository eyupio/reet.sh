## CHECKPOINT-C-LOCAL: Running checkpoint C with a local Claude Code session (21 December 2026)

Follows CHECKPOINT-C-PLAN. The person asked whether a Claude Code session on the trial machine could run the trial, and chose
that they make every decision in reet themselves while the local session does the rest.

- [checkpoint-c.md](../checkpoint-c.md) gains "Running it with a local Claude Code session": what the session does (the
  repository, variables and re-runs, the stray commit, review threads, the agent service, the part 4 MCP send-back, the tables)
  and the instructions to give it. It never clicks in reet, drives a browser, sends an agent a prompt or calls a reet MCP tool
  that decides, except the one send-back part 4 needs when the person says so.
- Part 2's change request needs a second GitHub account: GitHub does not let a pull request's author request changes on it,
  and the pull request is opened with the machine's `gh` account. The plan says so, and the row is "Not run" without one.

Tests: none; documentation only.

**Not done:** the trial itself. No microVM code changed.
