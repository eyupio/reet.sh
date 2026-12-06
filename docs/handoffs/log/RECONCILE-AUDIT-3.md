## RECONCILE-AUDIT-3: reet makes the skills folder of an installed Claude Code or OpenCode (5 December 2026)

Why. A machine with Claude Code or OpenCode but no `~/.claude/skills` or `~/.config/opencode/skills` folder got none of
the library's skills in that agent, and nothing said so: the connector used those folders only when they already
existed (A-2, part of A-18).

What changed.

- `managedRoots` (`internal/scan/reconcile_roots.go`) sets the new `managedRoot.agentHome` for Claude Code and OpenCode
  only, when the agent's own folder (`~/.claude`, `~/.config/opencode`) is a directory and `customConfigRoots(home)`
  has no entry for `CLAUDE_CONFIG_DIR` (Claude) or `XDG_CONFIG_HOME` (OpenCode). `customConfigRoots` is the old loop
  that found a custom configuration folder, now shared.
- `reconcileWith` works in a missing folder that is not skipped when it is `~/.agents/skills` or has `agentHome`. The
  existing guards still run first, so a folder that leads into an enrolled project, Codex's folder or a custom
  configuration folder is left alone and never made.
- The "make the folder where the pass planned it" block moved from `stage` into `(r *reconciler) makeFolder`. `stage`
  calls it, and the linked branch (OpenCode, Cursor) calls it before `writable` when the folder is missing, so
  OpenCode's folder is made only when there is a copy to link to.
- `~/.cursor/skills` is still used only when it exists.
- `docs/sync-skills-between-machines.md` says which folders reet makes.

Checked.

- `TestReconcileMakesTheFolderOfAnInstalledAgent` failed first (no `~/.claude/skills` entry) and passes: Claude gets
  its own copy, OpenCode a relative link to `~/.agents/skills`, `~/.cursor/skills` is not made, and a home without
  `~/.claude` or `~/.config` gets neither.
- `TestReconcileMakesNoFolderForACustomConfigRoot` (Review Focus 2): (a) custom `CLAUDE_CONFIG_DIR` and
  `XDG_CONFIG_HOME` with `~/.claude` and `~/.config/opencode` present, (b) `~/.claude` and `~/.config/opencode` linked
  into an enrolled project. Both passed before the change and still pass; each fails when its guard is removed
  (checked by hand: ignoring the custom setting, and ignoring the left-alone reason).
- `go build ./...`, `go vet ./internal/scan`, `gofmt -l internal/scan`, `go test ./internal/scan -count=1`: clean and
  passing. No existing test needed a new expectation.

Not checked.

- Not tried on a real machine. A `~/.claude/skills` that is a broken link is now reported as failed there on each pass
  ("mkdir ...: file exists"), where before it was skipped without a word; the link is not followed (tried by hand).
