## VM-CLI-FOLLOWUPS-1: list and end sessions from the command, say what a template holds, quieter same-version upgrade (20 December 2026)

Why. The same live KVM check (see VM-REFUSE-NOT-FALLBACK-1) left a session it could not end from the command, could
not tell from `reet agent vm status` whether the template had its `--setup` script or could take a folder copy, and
was shown "Resume the connection wizard" after an upgrade that changed nothing.

What changed.

- `POST /api/v2/sync/sessions/list` and `/end` (`internal/api/sync_sessions.go`), opened by a machine's own id and
  secret only (`machineRoutes`; a VM's credential stays shut out, as `vmRoutes` does not list them). The list is the
  account's sessions that have not ended on the machine and in its VMs. End takes an id or the start of one and calls
  the broker's `End`, as the browser does, so a worktree with changes is kept.
- `reet agent session list` and `reet agent session end ID` (`internal/scan/agent_session.go`), in the command
  catalogue and `docs/reet-microvms.md`.
- `vmSettings.TemplateSetup`, set by `prepare`. `status` says the template's agent, whether a `--setup` script ran,
  and when a folder cannot be copied into its VMs (`TemplateCopies` false), which is why a `--from folder` start is
  refused. reet keeps no copy of the script.
- `internal/lifecycle/cli.go`: an upgrade to the binary already installed says nothing changed and gives the setup
  command only for a terminal not yet connected, instead of offering the wizard.

Tests. `TestAMachineListsAndEndsItsOwnSessions`, `TestTheCommandListsAndEndsSessions`,
`TestAgentVMStatusSaysWhenTheTemplateWasMade` (extended), the prepare test's kept fields,
`TestAnUpgradeToTheSameVersionSaysNothingNeedsSettingUp`.

Not checked. Not run on a live machine. A template made before this records no `--setup`, so status says it has none
until it is made again.
