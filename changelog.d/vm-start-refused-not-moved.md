- **A start that cannot use a microVM is refused, not moved to the machine**: a session started from Claude, Gaffer or
  `reet agent session start` without naming a place runs in a reet microVM, and when the machine cannot run one nothing
  starts: it says why, and that `--on-machine` (or `where "machine"`) starts on the machine itself. A Claude or Codex
  chat refused because the account has it off says so and where to turn it on, one refused for a missing or old
  adapter names it, and `reet agent --help` lists the commands.
