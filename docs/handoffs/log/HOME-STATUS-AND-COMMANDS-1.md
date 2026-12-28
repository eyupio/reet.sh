## HOME-STATUS-AND-COMMANDS-1: reet's terminal home lists every command, keeps its place and says how the machine stands (28 December 2026)

Why. The review behind HOME-VM-MENU-1 also found that home forgot its place after each command, said "nowt to fettle"
without checking anything, scrolled badly, and left out most commands that change something.

What changed.

- `internal/cliui/commands.go`: allow-apply, restore, lock, disk housekeeping, sessions, follow-moves, terminal access,
  service, setup profiles and remote snapshots are menus; backup keygen, escrow, unescrow and fence, and recover-skill, are
  new. A command that changes something without asking has `Edit`, so Enter shows it before it runs.
  `TestNewCatalogueEntriesOnlyRead` now checks that, in place of banning such commands.
- `cmd/reet/home_catalogue_test.go` reads the public commands out of the CLI's own usage and fails when home lacks one.
  `leftOut` there holds the exceptions, each with its reason.
- `internal/cliui/home.go`: `Home` lasts as long as the launcher, so the menu, search and typed arguments survive a
  command. Arguments holding `--yes`, `--apply` or `--confirm` are not kept. Tab and `?` work on search results. Each
  group has one heading.
- `internal/scan/home_status.go`: `HomeStatus` reads the enrolment, the agent's local socket and whether a template exists,
  never the network. It runs beside the menu, again after each command.
- `internal/cliui/output.go`: scrolling stops at the ends, new output does not move what is being read, and the wrapped
  lines are kept between frames.
- A missing enrolment says how to connect; `agent` (except `run`) and `scan` errors no longer start with a date. `agent
  session`, `terminal` and `service` answer `--help`.

Checked.

- `go vet` of the changed packages, and the tests of `internal/cliui`, `cmd/reet`, `internal/scan` and `internal/setup`.
  `cmd/reet` builds for macOS.
- `--help` was run for all 123 entries of the command reference. 13 exit 1 after printing usage: seven `backup` commands
  and six `agent vm` ones. Home opens `reet backup --help` and `reet agent vm --help` for those, so it is not affected.
- The built binary was driven in tmux: with no enrolment at 100 columns, and with a made-up, stopped or locked one from 40
  to 100 columns.

Not checked, and left.

- A running agent and VMs are covered by a test that holds the agent's lock, not by a real agent.
- The status does not say whether a machine can host VMs: that check can take 20 seconds.
- `cmd/reet` does not build for Windows, because of `internal/vmhost`, which this does not touch.
- `TestDoctorIsReadOnlyAndRedactsCredentials` fails on a machine with a saved reet token, on main too: it reads the real
  home folder. The package passes with an empty one.
- Fetching the template's image still shows no progress, and the pictures in `docs/cli-home.md` are of the older home.
