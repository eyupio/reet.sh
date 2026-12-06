- **Claude Code and OpenCode get their skills without a folder made by hand**: when `~/.claude` or
  `~/.config/opencode` is on a machine, reet now makes its `skills` folder and installs the library's skills there. A
  custom `CLAUDE_CONFIG_DIR` or `XDG_CONFIG_HOME`, or an agent folder that leads into an enrolled project, still gets
  nothing, and `~/.cursor/skills` is still used only when it is already there.
