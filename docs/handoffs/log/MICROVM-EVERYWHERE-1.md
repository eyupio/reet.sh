## MICROVM-EVERYWHERE-1: A reet microVM wherever an agent starts (2026-12-19)

Why. A reet microVM was offered by Start an agent for a project with a GitHub remote, and nowhere else. A project with
no remote, or work not yet pushed, could not use one, and the machine's last VM check was lost at a restart.

What was built.

- **The choice.** `vmChoice` (`web/src/lib/vmHost.ts`) is the one rule for the web and `RunsChoice.svelte` the one
  control; the Go twin `vmChoiceFor` words the same refusals for MCP and the command, and a shared JSON fixture keeps
  them equal. The machine keeps its last check in `check.json` (at most 24 h old). **In a reet microVM** is first
  everywhere an agent starts: Start an agent, the launch bar (with a new `from` slot), the board and its composer, desks,
  Factory (GitHub only) and Gaffer.
- **Copy my folder.** The host packs the folder into a tar that the guest sees as the read-only disk `reet-in`; the
  guest writes its work to `reet-out`; the host lands it beside the folder when the sweep ends the VM. Nothing crosses
  the controller. A repository gives what `git ls-files` lists plus `.git`; a plain folder is copied whole; a worktree
  or submodule is refused; a repository with no commit is a plain folder. Cap 2 GB, and about 2 GB free is needed.
  Protocol `vm-copy-v1` (`VMHost.Copy`) and `project-work-v1`.
- **Work coming back.** A branch `reet/vm-NAME`, or `reet-vm-NAME` when the person's repo has a branch called `reet`;
  a patch `FOLDER.reet-vm-NAME.patch` for a folder that is not a repository. **Changes ready** has Merge, Keep branch
  (Keep patch), Discard. Merge ignores the VM's `.gitattributes` and similar, refuses overlapping edits and conflicts,
  and leaves the folder as it was. Destroy and Remove from reet first bring a copied VM's work back and refuse, with
  the reason, if they cannot. A VM kept after a failed bring is retried by the sweep, never plain-destroyed.
- **From Claude.** MCP `reet_start_agent_session` (one tool; Gaffer's own copy is deleted) answers `starting`, then
  `started` or `failed` for the same `request_id`, and never makes a second VM. `reet_start_outcome` takes
  `each_in_vm`. `reet agent session start` posts to the new machine route `POST /api/v2/sync/sessions`.
- **A terminal in a microVM.** Workspace New terminal, Home's New terminal, a desk's New shell and Split on another
  machine. With a project or folder: GitHub first or Copy my folder, VM preselected. A home-folder shell gets an empty
  VM, On the machine preselected. An empty VM is removed when nothing uses it. Web only: MCP and the command do not.

Rulings against the spec (the plan lists 11, P1 to P14 after the pre-flight). The ones to know:

- The host refuses a directory that is not a saved project, resolving it as every launch does.
- Copied projects' sessions start in the copy itself, with no worktree, so the work lands on one branch.
- Factory surfaces offer GitHub only; Copy my folder is for single sessions.
- Gaffer's tool is MCP's tool, behind Gaffer's Ask me gate. A repeat ask naming a known request id is a read.
- The guest hands work over by a ref outside `refs/heads`, and does not switch its own branch.
- `vmGone` drops 403 entirely, so a live VM is never forgotten on a codeless refusal.

What was checked. Unit and node tests for each task, browser suites for the web pieces, reviews after each task and
three fix waves. The whole check ran at the end: `npm run check` and build, `mcp` tests, `go vet ./...`, `go test ./...`
(without `-race` here: the race build of `internal/api` alone runs past 60 minutes on a 4-CPU container, and CI's race
shards run it), the browser suites, and the docs build.

What was not checked.

- **Real QEMU/KVM was never run in this work.** Everything the guest does is checked by unit tests only. The KVM
  checks to run: `reet agent vm prepare` again (the hand-over ref changed, so templates prepared with earlier builds
  must be prepared again); a timed copy near 2 GB (the 2m45s make window must hold pack, boot, unpack and enrol); a
  copy-and-bring round trip; an empty VM booting and being destroyed by the sweep; `claude -p` in a fenced VM; a guest
  give past a stale index lock; Stop racing a local start; `scripts/vm-fence-checks.sh`.
- The one-off failure of `TestAHeldSkillThatIsSwitchedOffIsMarked` in a full `internal/api` run was not reproduced.
- A merge restores the folder only when git fails on its own; a time-limit kill only says the folder may be part-merged.
- A copy needs about 2 GB free even for a small folder; the room check is at make time only.
- The VM freeze that stops a retry making a second VM (A7) lives only in the browser's storage.

Follow-up (deferred minors, one line each).

- Machine state: `forget` on a config-load error deletes `check.json`; a late background check after "off" can rewrite it.
- Web choice: `aria-describedby` for the Code group and clone hint; the Code group shows a lone GitHub radio in Factory;
  the bar's `from` slot shows a one-option picker for a folder-only project; `vmFor` is duplicated in `LaunchBar` and
  `launchBar.ts`.
- Board: a VM item moved to another machine with no VM keeps its old `from`; a composer item moved to an offline machine
  is saved as On the machine without saying so; the composer offers "or choose Latest from GitHub" when the Code group
  is not drawn.
- Terminals: a shell with pipelines true is offered a VM that Go refuses (no caller passes both); the empty VM and its
  desk tab are named `ubuntu`; the fallback sentence is written three times; no test for an empty VM inside its
  30-minute wait.
- Waiting for you: "1 changes ready" wording; a 404 on act that still holds the item says nothing; the bell's Open does
  not open a collapsed list.
- Copy: a nested untracked clone is copied whole; a nested repo's listing error is dropped and the whole folder copied;
  edits inside a submodule are not carried; `.take-*` temporary folders are left after a kill.
- Landing: `update-ref` failure always says "already has a branch"; any transient failure making `reet/vm-NAME` lands as
  `reet-vm-NAME`; the API stores `Branch` from a clean bring without checking its name; work items are keyed by VM name,
  which can be reused.
- Sweep: one bring holds the temporary-project lock up to 4m15s; `bringByHand` checks use before its claim; a stale
  comment at `folder_projects_temporary.go:440`; a timeout says "took too long" when the controller cancelled for
  another reason.
- Sessions API: the registry has no count cap; the Gaffer widget count and error paths lack tests.
- Tests: the sparse-entry test relies on a 20 s deadline; the B23 test stacks git wrappers on `PATH`; the B3 test spins
  until the package timeout if broken; `work-order.e2e.mjs` had a stale ready-line (pre-existing on main).
