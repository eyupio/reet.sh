## INSTALL-TERMINAL-1: the one install command can also allow sessions, and Add a machine says what is left to do (5 December 2026)

Why. The command Add a machine gives installs reet and connects the machine for skill sync only, with `--skip-terminal-setup`.
A person who wanted to start sessions there had to find `reet agent terminal setup` on their own, and the dialog said
nothing once the machine was ready.

What changed.

- `scripts/install.sh` takes `--terminal` (refused without `--server`). After the enrolment it runs
  `reet agent terminal enable` and, when that succeeds, `reet agent service install` without `--sync-only`. When it fails
  it says "Sessions were not turned on: reet needs tmux 3.2 or newer. Install it, then run reet agent terminal setup." and
  carries on with `--sync-only`, so the machine is still connected. The fallback for a failed service install is as before.
- `joinCommands` takes a fourth argument, `terminal`, and appends ` --terminal`. `nextSteps(terminal)` in `machineJoin.ts`
  holds the two sentences shown once the machine is ready.
- Add a machine has a tick box (off by default) under the command, with a hint saying what it allows, that it needs tmux 3.2
  or newer and how to turn it off. It is a 44 px target on a coarse pointer. A ready machine shows `nextSteps` under the
  status detail (not in the enrol-again flow).

Checked.

- `TestInstallRelease` rows "connect with sessions" and "connect with sessions but no tmux" failed with "unknown option:
  --terminal" and pass; the whole `./scripts` package passes, and `sh -n scripts/install.sh` is clean.
- `machineJoin.test.mjs` and `npm run check` pass. `add-machine.e2e.mjs` passes against a built preview with the box off, on
  and ready with each sentence. The tick box and label measured 44 px high at 390 px with a touch pointer.
- Looked at the dialog with the box on at 390 px (light and dark) and at 1360 px (light and dark).

Not checked.

- Not run on a real machine, so `reet agent terminal enable` and the service install were not seen working together.
- `shellcheck` is not installed here, so the script was not run through it.
