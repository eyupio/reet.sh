## SESSION-SKILLS-11: the docs describe the Skills picker and session skills as they now work (5 December 2026)

Why. `docs/terminal-workspace.md` still described an Install button and an Approve and install step in the picker, a rule
that the shared folder counts for every agent, and nothing of the pending and changed lines, the per-agent notes or the
start dialog's warning.

What changed.

- `docs/terminal-workspace.md`: "Skills in a session" now lists the groups (for this agent, for other agents, New on this
  machine with Keep), a table of the folders each agent reads, the note, pending and changed lines, a table of what a
  running agent needs after a change (nothing, a restart, `/skills reload`, `/reload`), Insert its name for a long skill and
  the recorded use. The install section is deleted; nothing linked to its anchor.
- `docs/structured-sessions.md`: in a chat OpenCode loads only its own skills folder, so the picker marks only those.
- `docs/skill-buddy.md`: reet does not connect the sessions it starts to its MCP server (owner's decision D5); a chat starts
  with no MCP servers and a terminal session uses the agent's own configuration. No per-session skill tools are promised.
- `docs/start-agent-session.md`: the start dialog's warning line, the Not on this machine group and the unpublished skill.

Checked. The grep for "Approve and install" matched before and gives no output now. `mkdocs build --strict` and
`scripts/check-docs.py` pass (80 pages).

Not documented. Re-adding changed guidance and removing a draft (Task 2) is not built yet.
