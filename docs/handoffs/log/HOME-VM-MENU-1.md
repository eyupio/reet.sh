## HOME-VM-MENU-1: reet's terminal home runs the VM commands, and a stray key no longer cancels one (28 December 2026)

Why. Home had one row for VMs, which ran `reet agent vm status`; `prepare`, `setup` and the rest were only words in its
description. Commands that ask a question failed when home ran them in its output view, which has no input. Enter or
`q` in that view cancelled a running command at once, which could throw away a template several minutes into its build.

What changed.

- `internal/cliui/commands.go`: **Virtual machines** is a menu of 16 commands. `Edit` on a command has Enter open its
  arguments first; every VM command that needs a name or changes the machine without asking has it, and none supplies
  `--confirm`. Search and `docs/cli-reference.md` now reach a menu within a menu.
- `internal/cliui/home.go`: arguments are quoted only where they need it, the editor shows the command's summary, and
  Escape from it goes back to the search it was opened from. `?` on a VM command reads `reet agent vm --help`, because
  start, stop, destroy and signin take `--help` as a missing name.
- `cmd/reet/home.go`: `ownsTerminal` also gives the terminal to `agent vm setup` and `signin`, `agent terminal setup`,
  `agent skill import --upload`, `setup backup` and `setup verify` (unless a file holds the passphrase) and
  `healthcheck`, which asks for a missing server. `--help` never takes it, so long help scrolls.
- `internal/cliui/output.go`: Enter does nothing while a command runs; Escape and `q` ask first; Ctrl+C still cancels at
  once. After `q` and `y` the view stays until the command has stopped.

Checked. `go vet ./...` and the tests of `internal/cliui`, `cmd/reet`, `internal/scan` and `internal/setup` pass. The
built binary was driven in tmux with a made-up enrolment: the menu, search, the editor at 100 and 40 columns, the
set-up, sign-in and healthcheck prompts, help at 80×24, and cancelling a foreground agent.

Not checked, and left.

- No template was built from home, and nothing was run on macOS.
- `scan` and `doctor` still run in the output view, so they say what is missing instead of asking for it.
- Home still goes back to its first row after a command, most agent commands still sit under a "Home" heading, `e` and
  `?` are typed into a search, and "Reight then · nowt to fettle" is fixed text that checks nothing.
