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

Left.

- Home's launch bar still offers a microVM only through **A repository from GitHub…**. Next.
- Other projects in the session ("Also in this session") cannot come into a microVM: they are on the machine.
- The other pages still read a project on a VM as "machine not ready".
- The user docs (`docs/start-agent-session.md`, `docs/projects.md`) do not describe the microVM choice or `vm` and
  `like` yet; none of the microVM slices has added it.
- Not run against a real VM.
