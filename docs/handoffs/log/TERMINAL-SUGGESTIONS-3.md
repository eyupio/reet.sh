## TERMINAL-SUGGESTIONS-3: Suggestions with no history (13 December 2026)

Why. A long-open Desk pane on a phone showed no suggestions for `docker `. The list drew correctly; it had nothing to
offer. Sources were this pane's Entered commands since load, saved commands, and the shell history file (bash writes
it only when a shell exits) plus four `reet terminal` lines.

What changed. `terminal/suggest.ts`: `REFERENCE_COMMANDS` is now a built-in list of everyday git, docker, systemctl,
journalctl, apt, npm, go, python, file, process, network, ssh and tmux commands. Reference stays last in source order.
Whole lines starting with the typed text only.

Tests. `suggest.test.mjs` covers `docker `, `git sta` and `systemctl res` with no other source.

Not checked. Not in a browser on a phone. Not done: options and paths (`cd d` offers nothing), reading the live bash
history, and remembering a pane's commands across reloads.
