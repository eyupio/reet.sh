- **A mistyped effort in a work order's crew is pointed out**: a crew model such as `codex/gpt-6.1-sol/extreme`, where the
  last part is not an effort the agent offers, is read as part of the model name. The work order check now says so, with
  the line, for Claude Code, Codex and Antigravity, so a typo is not left to fail when the stage starts. It is advice
  only: the check still answers ok and a start goes ahead as written.
