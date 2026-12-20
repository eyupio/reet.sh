# A reet microVM wherever an agent starts

Date: 2026-12-19. Status: decisions made by the person on 19 December 2026; the design around them is the author's.

Lines marked **(decided)** are the person's choices. Lines marked **(my call)** are the author's and can change
without reopening the design.

## Intent

The person sees **Run in a microVM** on some starts and not others, and on the same start some minutes and not others.
They want every place an agent starts, in the web, in Factory, from Claude through reet's MCP and from Claude on the
machine itself, to offer the VM, and to choose it first whenever the machine can run one. Projects included, even ones
whose code is only on the machine.

## Why it is hit and miss today

1. After every agent restart the machine reports "It is still checking whether it can run VMs" for about 25 seconds
   (`internal/scan/agent_vm.go` `vmHostReport`: the check runs in the background and its answer is not kept). An
   upgrade restarts the agent, so the person sees the choice vanish just after upgrading.
2. When the machine sends no VM report at all, `StartAgentDialog` shows nothing: the hint under the Runs choice is
   shown only when a report exists (`web/src/lib/StartAgentDialog.svelte` around `runs && !runs.offer`).
3. A project needs a GitHub remote the controller knows (`origin` or `remote`). A project added by path has none until
   the daily remote look runs (`internal/api/folder_projects_remote.go`), so the choice is missing for it.
4. `onMachine` in `StartAgentDialog` is kept when the machine or project changes, so a person who once chose the
   machine keeps that choice for every later pick until the dialog closes.
5. Surfaces that never offer it: Factory defaults to the machine (`GafferOutcome.svelte` `onMachine = $state(true)`);
   the launch bar offers it only for exactly one project; desks pass `vms={false}`; the backlog and composer have no
   choice; Gaffer's `reet_start_agent_session`, MCP `reet_start_outcome` and `reet_add_pipelines` have no VM field;
   there is no MCP tool to start one session and no command on the machine to start a session at all.

## Goals

- Every start surface offers **In a microVM** and **On the machine**, with the VM chosen first when the machine can run
  one. Where it cannot, the surface says why in one line and how to fix it, never nothing. **(decided)**
- A project's code reaches the VM one of two ways, chosen at start: **Latest from GitHub** (first, when the project has
  a GitHub remote) or **Copy my folder** (includes uncommitted work; the only way when there is no GitHub remote).
  **(decided)**
- Work from a copied folder comes back to the folder on the machine as a new branch, never onto the checked-out branch,
  and the person reviews it from **Waiting for you**: merge, keep the branch, or discard. A folder that is not a git
  repository gets a patch file beside it instead. Then the VM is destroyed. **(decided)**
- Copy takes what git tracks, untracked files git does not ignore, and `.git` itself; anything `.gitignore` names stays
  out. A folder that is not a repository is copied whole. Over 2 GB is refused with a clear sentence. **(decided)**
- Desks offer the VM like everywhere else, and a VM session started from a desk is listed on that desk, because it
  belongs to the desk's machine. **(decided)**
- Claude can start a session in a VM three ways: a new MCP tool `reet_start_agent_session`, a VM field on
  `reet_start_outcome` and `reet_add_pipelines` and on Gaffer's own `reet_start_agent_session`, and a new command on
  the machine, `reet agent session start`. All default to the VM when the machine can run one. **(decided)**
- All of this in one pull request. **(decided)**

## Non-goals

- No change to the fence, sign-ins or how a VM's network works.
- No VM for a pasted Factory order, an add-to or a template run (they have no single repository); they keep today's
  choice. **(my call)**
- No sync of changes back while the session runs: only at its end.
- No copy from a machine other than the VM's host.

## The design

### 1. The machine keeps its last answer (fixes cause 1) **(my call)**

`vmHostReport` writes its last check answer to `<vm dir>/check.json` with the template's size and modification time
and the time of the check. On start the agent reads it back; if the template still matches and the answer is less than
a day old, it is reported at once and the background check refreshes it. A template that changed, VMs turned off, or a
file that does not parse are treated as no answer, as today.

### 2. The choice is always explained (fixes causes 2 to 4) **(my call)**

`vmChoice` (`web/src/lib/vmHost.ts`) becomes the one source of truth. It returns `offer`, `only`, `why` (one sentence,
always set when `offer` is false, using `vmHostOff` for a machine with no report) and the code sources it can offer
(`github`, `folder`). Every surface renders the same small `RunsChoice.svelte` component: the two radio options, the
source choice under **In a microVM**, and `why` when the VM cannot be offered. The machine-or-VM choice resets to the
VM whenever the machine or project changes. A project with no remote can still run in a VM, from its folder, so cause
3 is gone, and a project added by path asks the machine for its remote at once (the existing nudge in
`folder_projects_remote.go`) so **Latest from GitHub** appears within seconds.

### 3. Copying a folder into a VM **(my call)**

Messages between controller and machine are capped at 64 KB (`terminalproto.MaxControlBytes`), so the folder never
crosses the controller. The machine does the copy itself:

- `terminalproto.VMMake` gains `Copy *VMCopy {Dir string}`, sent only where the new feature `vm-copy-v1` was agreed
  (added to the feature lists in `internal/api/private_control.go` and its worktree test). The host refuses a
  directory that is not one of its saved projects' directories, its home, or larger than 2 GB, with a reason the
  controller words.
- The host packs the folder into `<vm dir>/in.tar`: `git ls-files -z --cached --others --exclude-standard` plus
  `.git` for a repository, everything for a plain folder. Symbolic links are stored as links, never followed. It
  attaches the tar as a read-only virtio drive with serial `reet-in`, and an empty 2 GB sparse raw file `out.raw` as a
  writable drive with serial `reet-out`.
- The guest template gains a unit, `reet-work.service`, ordered before the guest's reet agent: on start
  `reet agent vm take-work` unpacks `/dev/disk/by-id/virtio-reet-in` into `~/reet/repos/<folder name>` once; on stop
  `reet agent vm give-work` packs the work onto `virtio-reet-out` (below). A template prepared before this has no such
  unit; the host reports capability `VMCopy` only when its template was prepared by a reet that installs it, and the
  start surfaces then say "Run reet agent vm prepare on MACHINE again to copy folders into VMs."
- The controller then saves the VM's project as it saves a clone today (`saveCloned`), with `Dir` the unpacked folder,
  the source project's settings (`like`) and a new stored field, `CopiedFrom`, the source project's id.

### 4. Bringing the work back **(my call)**

- On stop, `give-work` commits everything in the copy onto a branch (`reet/vm-<vm name>`) and writes a tar to
  `virtio-reet-out` holding `work.bundle` (`git bundle create` of that branch, with the source's HEAD as prerequisite)
  and `work.json` (branch, base commit, files changed). A plain folder was made a repository by `take-work` with one
  commit of what arrived, so its work is `work.patch` (`git diff` from that commit) instead of a bundle.
- When the sweep (`sweepTemporaryProject`) would destroy a VM project with `CopiedFrom`, it sends `VMEnd` with
  `Bring *VMBring {Dir}` instead. The host powers the VM down with a grace long enough for `give-work` (two minutes),
  reads `out.raw`, and lands it: `git fetch` of the bundle into the folder as `reet/vm-<vm name>`, refusing to touch any
  branch that exists, or for a plain folder `<folder>.reet-vm-<vm name>.patch` beside it, refusing to overwrite. Only
  then is the VM destroyed. If landing fails the VM is kept, not destroyed, and the failure is the item's sentence.
- The controller then adds a **Changes ready** item to **Waiting for you**: the folder, the branch or patch, the files
  changed, and three actions: **Merge** (a fast-forward or a merge commit into the folder's checked-out branch, refused
  with a sentence if the folder has uncommitted changes to the same files or a conflict), **Keep branch** (dismiss), and
  **Discard** (delete the branch or patch). Merge and Discard are new machine requests (`project_work`, feature
  `project-work-v1`).
- Nothing in the folder is overwritten without the person pressing **Merge**.

### 5. Every start surface **(decided where to offer; my call on how)**

| Surface | Today | After |
| --- | --- | --- |
| Start an agent dialog | VM offered when known, sticky machine choice | `RunsChoice`, VM first, resets on change |
| Factory outcome | Machine first | VM first; still hidden for pasted order, add-to, template |
| Launch bar | VM only for one project | Each project its own VM (one per project) |
| Launch repo dialog | VM first | `RunsChoice` |
| Desk | No VM | `RunsChoice`; desk lists VM sessions of its machines |
| Backlog, composer, continue in a new session | No choice | `RunsChoice` |
| Gaffer `reet_start_agent_session` | No VM | `where: vm|machine`, `from: github|folder` |
| MCP `reet_start_outcome`, `reet_add_pipelines` | No VM | `each_in_vm` (default true when the machine can) |
| MCP `reet_start_agent_session` (new) | None | machine, project or repository, agent, prompt, `where`, `from` |
| `reet agent session start` (new) | None | `--project NAME|--folder PATH|--repo OWNER/NAME --agent A [--prompt P] [--on-machine] [--from github|folder]` |

The MCP tool and the command both call the controller's existing start path (the dialog's), so there is one way a
session in a VM starts. The command authenticates as the machine's agent and may start sessions only on that machine
or its VMs.

## Addendum: a terminal in a reet microVM (added 2026-12-19)

The person asked that a plain terminal (a shell, no agent) can start in a reet microVM too, on every New terminal
entry point in the web. Their decisions:

- **What goes in.** With a project or folder picked, the same sources as an agent start: Latest from GitHub or Copy my
  folder, GitHub first, with the same off sentences. With neither (a home-folder shell), an empty VM with a shell in
  the VM's home folder.
- **Default.** With a project or folder picked, In a reet microVM is preselected whenever `vmChoice` offers it. With
  neither, On the machine is preselected and the VM is one click away. On a VM-only machine the VM is the only choice
  for a project shell, as for agents.
- **When it ends.** As for agents: work from a project or folder comes back as `reet/vm-<vm name>` (or the patch)
  under Changes ready, then the VM is removed. An empty VM is simply removed; nothing comes back.
- **Where.** The web only: every place that opens a plain terminal (the New terminal dialog, Home's New terminal, the
  machine + menu, a project's start, desk panes). MCP and `reet agent session start` keep starting agents only.
- **Labels.** The same `In a reet microVM` / `On the machine` choice (`RunsChoice`), and the same source choice.

## What could go wrong, and what the person sees

- A machine whose template predates `reet-work.service`: **Copy my folder** is shown disabled with the prepare
  sentence; **Latest from GitHub** works.
- A copy over 2 GB: refused at start, naming the size and the 2 GB limit.
- The guest is killed before `give-work` finishes: `out.raw` holds nothing valid; the VM is kept and the item says the
  work could not be read, and that the VM can be started again on Machines.
- The folder moved or was deleted before the end: landing fails, the VM is kept, the item says where it looked.
- A branch `reet/vm-<name>` already exists: refused, VM kept; names are random per VM so this is a clash only by hand.

## Tests that must exist

- The kept check answer is reported at once after a restart and ignored after the template changes.
- `vmChoice` gives a `why` for every way it can say no, including no report.
- Each start surface's default is the VM when the machine can, and the choice resets on machine or project change.
- The copy honours `.gitignore`, keeps `.git`, stores links as links and refuses over 2 GB and a directory that is not a
  saved project.
- `give-work` and landing round-trip a commit, uncommitted edits, a deleted file and a plain folder's patch, and never
  touch the checked-out branch or an existing branch or file.
- MCP tools and the command default to the VM and refuse a machine that cannot run one with the same sentence as the web.
