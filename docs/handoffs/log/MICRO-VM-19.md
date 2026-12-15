## MICRO-VM-19: a saved project in a reet microVM (15 December 2026)

Why. A microVM was offered only under **A repository from GitHub…**. The design
(`docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`, "Part 2: the choice at start") offers it for any
project with a GitHub remote, as the default, cloned at the project's base branch. The plan is
`docs/superpowers/plans/2026-12-15-micro-vm-saved-project.md`.

What changed.

- `POST /api/v2/folder-projects/from-github` takes `like`, the id of one of the account's saved projects, with
  `vm: true`. The machine and the repository are then that project's own (`origin`, else the `remote` its machine
  reported), whatever `host` and `repo` say. The temporary project saved for the VM's clone copies the saved
  project's base branch, worktree and latest-code settings, agent, model, thinking and starter prompt
  (`saveCloned` in `internal/api/folder_projects_github.go`). It never copies "open with YOLO selected".
  Refusals: 404 `project_not_found`, 422 `like_needs_vm`, 422 `no_github`; none makes a VM.
- Nothing new is asked of a machine. The controller already puts every agent start in a saved repository in its
  own worktree cut from the project's base branch (`isolateWorktree`), and the VM's clone has every branch GitHub
  has, so the copied base branch is where the agent starts.
- Start an agent (`web/src/lib/StartAgentDialog.svelte`) asks `vmChoice` with the picked project's repository, so
  **Runs** appears for a saved project with one, with **In a reet microVM** chosen. Start then takes the path a
  repository From GitHub takes, sending `like`. A second line under **Runs** says what is cloned, from which
  branch, and that work in the folder that isn't on GitHub is not in the microVM.
- While a saved project is to start in a microVM the dialog leaves out what belongs to its folder on the machine:
  "Starts in …", the latest-code choice and "Also in this session". They are back with **On the machine**.

Checked. `internal/api/vm_clone_test.go`: a clone like a saved project carries its settings and not YOLO; the
three refusals ask no machine for anything. `web/src/lib/cloneForStart.test.mjs`: `like` is passed on.
`web/tests/vm-start.e2e.mjs`: a saved project with a repository starts in a microVM by default (390 dark, 1440
light), **On the machine** starts in its folder and clones nothing, a project with no repository is offered none.
Each new case was seen to fail first. `npm run check`, `go vet ./internal/api`.

After review (one reviewer; fixed with tests seen to fail first).

- A microVM that did not have the chosen agent started the first agent it had, silently (the template installs
  Claude Code only). The start now stops: "The microVM is ready, but it has no Codex. Start again to start Claude
  Code there, or choose another agent." This covers a repository From GitHub in a microVM too.
- A mistake the dialog already shows (prompt, model, thinking, images) was acted on only after the VM was made. It is
  now said first, for a saved project and for a repository From GitHub (`mistaken()` in `StartAgentDialog.svelte`).
- The line above **Start** still said the agent starts in the folder on the machine. It says "in a clone of
  owner/name on HOST, in a new reet microVM", and the Project field no longer points at a paragraph that is gone.
- A saved project with settings from before today's rules made a VM, cloned and destroyed it, every time. The copied
  settings are now checked as an edit of that project is, and a model saved with no agent is left behind, which the
  store takes on no new project.
- Tests added for what the first set did not pin: `host` and `repo` sent with `like` are ignored, a project with no
  saved base keeps the repository's own, a project added From GitHub (`origin`), the hidden controls coming back.
  The first two were seen to fail under the change they guard against, in a scratch copy.
- `docs/start-agent-session.md` and `docs/projects.md` now describe **Runs**, `vm` and `like`.

Rulings.

- A base branch that is not on GitHub is found out only when the session is created in the VM ("That branch isn't in
  the repository on NAME.HOST."). The VM then waits out the clean-up's half hour. The controller cannot know GitHub's
  branches without asking a machine, and the machine's own copy may be stale; not checked beforehand.
- "Open with YOLO selected" is not copied. Start an agent does not read it; the launch bar slice decides it there.

Left.

- Choices made under **On the machine** ("Also in this session", the code choice) are dropped without a word when
  the start is switched to a microVM.
- Closing the dialog while a microVM is made leaves the microVM for the clean-up, half an hour later.
- The VM's project is named "site (2)" beside the saved one, and reads "machine not ready" in the Project list when
  a start stops part-way.
- A repository From GitHub started in a microVM still has the line above **Start** say "in the home folder".
- Whether a microVM should be the choice already made on a host that hands its VMs no GitHub sign-in (nothing can be
  pushed, so those VMs are kept).
- The latest-code setting is not applied to a start that names its own worktree, which every terminal start from this
  dialog does (`isolateWorktree` returns early). Older than this slice, and harmless in a fresh clone.

- Home's launch bar still offers a microVM only through **A repository from GitHub…**. Next.
- Other projects in the session ("Also in this session") cannot come into a microVM: they are on the machine.
- The other pages still read a project on a VM as "machine not ready".
- Not run against a real VM.
