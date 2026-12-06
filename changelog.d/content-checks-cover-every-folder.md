- **Skills linked between agent folders are now checked**: when one agent's skills folder links to a skill kept in
  another, such as `~/.claude/skills` pointing into `~/.agents/skills`, reet now reads the linked skill. Links that lead
  anywhere else are still left alone, and they no longer use up the allowance that later skills are checked with.
