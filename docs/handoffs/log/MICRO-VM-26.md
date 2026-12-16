## MICRO-VM-26: A destroyed VM's chat carries on in a new VM (16 December 2026)

Why. The design's "Carrying on after a VM is gone" says work from a destroyed VM carries on in a new one
(`docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`). Until now such a session could only be read.
No plan file: one column, one helper and one page flow that reuses the clone-into-a-new-VM start.

What changed.

- `sync_agents.origin` (`internal/store/store_sync_control.go`): `MarkVMGone` writes the repository of the VM's
  project there before it deletes the project, so a destroyed VM still names what it was made for.
- `GET /api/v2/terminal/machines` gives a destroyed VM's entry `origin`.
- `newVMContinuation` (`web/src/lib/sessions.ts`) decides when a closed session offers it: the VM is destroyed and
  names its repository, and its host can make and end VMs now. It builds the launch: same tool, model, effort and
  provider, structured for a chat, `base` the session's `worktreeBranch`, no resume.
- `TerminalWorkspace.svelte` `continueSession`: for such a session it runs `cloneForStart` with `vm: true` on the
  VM's host, adds the new project to the page, then starts the session there. The new project stays on the kept
  operation, so Continue again after an uncertain failure starts in that VM and never makes a second one.
- The button reads **Continue in a new reet microVM**, with a line that the agent starts fresh.

Rulings.

- Web-orchestrated, no new controller endpoint: every step already exists and has its own refusals.
- Fresh, not resumed: the agent's history lived on the destroyed disk. Cost if wrong: a person expects history.
- An unpushed branch is the machine's own refusal, not a precheck here.
- The new VM takes the machine's default VM settings, not the old project's.

Checked. Store test `TestADestroyedVMKeepsTheRepositoryItWasMadeFor` and API test
`TestADestroyedVMsEntryNamesItsRepository` (each seen to fail first); `web/src/lib/sessions.test.mjs` (the new case);
`npm run check`; `gofmt`, `go vet` on store and api.

Not checked. No browser suite covers the new button or the clone-then-start path; nothing ran on a real VM. The
whole Go suite is left to CI.

Left. A project run's precheck does not wake a kept VM; Factory Try again, Send back and restoring an archived
pipeline do not start a new VM; the projects bar, desks and start flows still read a VM project as not ready;
Activity has no sentence for `vm-keep` or `vm-start`.
