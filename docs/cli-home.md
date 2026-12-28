# Interactive CLI home

Run `reet` without arguments in an interactive terminal. The grouped command
list uses the same catalog as `reet help` and the [command reference](cli-reference.md).
It is a launcher for the existing CLI, with Reet's static wordmark, established
tagline and burnt-orange selection. There is no separate dashboard.

![The built CLI home](images/cli-home-dark.png)

## Navigation

- Up/Down or `j`/`k` move; Enter opens the selected task.
- `/` searches command names, descriptions and subcommands. Type normally,
  including `j`, `k` and `q`; use arrows to select a result. Enter opens it, Tab
  edits its arguments, `?` reads its help and Escape clears the search. An empty search cannot run a command.
- `e` edits the selected command's arguments. Quoted words and escaped spaces
  are supported. There is no shell expansion, command substitution or shell execution.
  Prefer environment variables or the existing hidden prompts for tokens.
  Home remembers what you last ran from the editor until you quit, unless it held
  `--yes`, `--apply` or `--confirm`: those are typed each time.
- `?` reads the selected command's help.
- Escape returns from a submenu, then exits home; `q` or Ctrl+C quits.

Backups, Setups, Virtual machines, Sessions, Machine lock and others open menus of
their existing CLI tasks; between them they hold every public command. Enter on a
command that needs a name, or that changes the machine without asking, opens its
arguments first; Enter again runs it. After a command, home is where you left it.
Other selections invoke the command directly. Home never adds `--yes`, `--apply` or
authentication flags. Upgrade and installation retain their plans and exact
`yes` confirmation; empty input does not approve a deployment change.

Commands that only report run under an output view: their stdout and stderr are
streamed inside the interface, and the view stays open with the exit status.
Up/Down, `j`/`k`, Page Up/Page Down, Home and End scroll the captured output.
Enter or Escape returns home; `q` exits with that command's status. Returning
home does not rerun a failed operation. At narrow widths, descriptions move below
the list and navigation scrolls to keep the selected command visible.

Commands that may prompt, start a server or replace the running binary keep the
real terminal instead: `configure`, `install`, `upgrade`, `serve`, `healthcheck`, and the
interactive Terminal, Setups, Backups, Branches and Agent tasks. They run on
reet's own full screen under a `reet.sh  reet COMMAND` heading, with the result
and **Enter / Esc home** beneath, so choosing one does not drop you into the
shell's scrollback. Passwords, confirmations and child processes work as before.
That screen has no scrollback of its own: run the command directly when you need
to keep long output. Help always opens in the output view, where it scrolls.

**Scan** and **Doctor** run in the output view, unless this machine has no server or
token to use and is not enrolled: then they open on that screen and ask. What they
need is sometimes only known once the controller has answered, such as when it
rejects a token, so their output offers `t`, which runs the command again where it
can ask.

While a command runs in the output view, Escape asks whether to cancel it, and `q`
whether to cancel it and quit: `y` does, any other key keeps it running. Enter
does nothing, and Ctrl+C cancels straight away.

On a terminal at least 72 columns wide and 16 rows tall, home becomes two panes:
the grouped list on the left with the selected row as a solid block, and on the
right what that command does, the exact `reet …` it runs and how many actions
it opens. Search, argument editing and help work the same in both layouts.

The line above the keys says how this machine stands: whether it is connected, whether its
agent is running, and whether VMs are on with a template to make them from. When
something is missing it names the menu entry that comes next. It reads local state
only; `reet agent status` and `reet agent vm status` say more.

![A narrow, light terminal](images/cli-home-light.png)

## Progress and terminal ownership

Doctor, healthcheck and upgrade report the current task, elapsed time and a
useful observation while network requests or SQLite checks run. The one-cell
braille spinner comes from Reet's existing presentation. It appears only while
work runs, with no splash delay or estimated percentages. Explicit text reports
finished, failed or cancelled work; the command's full diagnostics remain intact.

![Doctor inspecting a local test controller](images/cli-doctor-progress.png)

The captures use a throwaway local controller and a made-up machine; its answer to
doctor is slowed down so that the progress shows.
Also see the [completed report, opened from home](images/cli-doctor-result.png),
[static monochrome progress](images/cli-doctor-static.png) and
[short terminal recording](images/cli-session.cast) (asciicast v2).

Bubble Tea work runs asynchronously and sends results back to the model. A
renderer failure cancels and joins the same operation; it never retries a
download, backup or replacement. Ctrl+C or Escape during rendered work waits
for that operation's cleanup. The launcher also waits for its child rather than
killing it during recovery.

The home renderer stops before starting a command. Reporting commands restart
the interface around captured output. Progress renderers stop before approval
prompts, password input, child processes and binary replacement.
Those stages use static feedback without taking ownership of terminal input.
Managed upgrades preserve their verified SQLite copy, previous binary and
rollback paths. Recovery uses a separate bounded context so cancellation cannot
prevent it from restoring the previous deployment.

When an upgrade replaces the running launcher's binary, the launcher re-execs
the installed file with the selected command and its flags. `REET_RETURN_HOME`
and `REET_UPGRADE_CONTINUATION` carry the completed command result; the new
process resumes that result without repeating the upgrade. Both markers are
cleared before the result prompt or another menu task. Failed re-exec reports
the failure and never repeats installation work.

## Plain output and preferences

`serve`, agent daemons, containers and redirected bare invocations keep their
existing entry points. Bare `reet` still runs `serve` without an interactive
terminal, with `TERM=dumb`, in CI, or with `REET_NO_TUI=1`.

JSON and piped commands do not receive branding, animation or menu prompts.
Progress goes to stderr only when both the input and command output are terminals.
Existing stdout/stderr streams, parser errors and exit statuses remain in the
command handlers.

| Preference | Behaviour |
| --- | --- |
| `NO_COLOR` (including an empty value) | Remove colours without changing navigation |
| `REET_NO_ANIMATION=1` or leading `--no-animation` | Static progress, no animation |
| `REET_REDUCED_MOTION=1`, `REDUCE_MOTION=1`, `PREFERS_REDUCED_MOTION=reduce` | Static progress |
| `CI` set or `TERM=dumb` | Plain command behaviour; no home or progress renderer |
| Leading `--non-interactive` | Keep the no-command server entry point and suppress prompts |
| `--non-interactive` on doctor/install/upgrade/healthcheck | Suppress prompts and presentation; deployment changes still require `--yes` |
| `REET_TUI_BACKGROUND=light\|dark`, then `COLORFGBG` | Select Reet's existing palette without querying the terminal |

The old `--tui` flag is a compatibility alias: it runs the selected CLI command
and offers a return home. It requires a terminal unless the command requests
structured/non-interactive output. `reet tui` is not a command.

## Development

`internal/cliui` contains the catalog, navigation model and progress presentation.
`cmd/reet/home.go` owns command handoff and upgrade continuation. Business logic
stays in the command packages. Bubble Tea v2, Bubbles v2 and Lip Gloss v2 reuse
the established project versions. The old dashboard and its exclusive Huh
dependency are removed.

Regenerate the command reference after changing the catalog:

```sh
go run ./cmd/command-reference > docs/cli-reference.md
```

Model tests cover navigation, search, editing and sizing. Injected operations
cover renderer failure, cancellation, confirmation defaults and recovery without
installing a real service. PTY checks exercise the built CLI and terminal handoff.
