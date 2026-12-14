# Agent sessions and Factory pipelines in a micro VM

Date: 2026-12-13. Status: approved by the person on 13 December 2026; the sign-in section was corrected after that
and is theirs to confirm. Corrected again the same day from the spike's run with KVM
(`docs/research/micro-vm-spike.md`): the machine type, how QEMU and passt are joined, and a machine agent that runs
as root. Corrected a third time from the spike's run of reet in a guest: which controller addresses a VM can reach,
and what a template's first boot must set up. Corrected a fourth time on 14 December from the spike's run with real
sign-ins: what a sign-in is made of and where the template's agents are installed. Those corrections are the
author's and are marked **(my call)**.

Lines marked **(decided)** are the person's choices. Lines marked **(my call)** are the author's proposals and can be
changed without reopening the design.

## Intent

Today nothing contains an agent session. Every session, chat and Factory stage runs as the user the machine agent runs
as, with that user's files, sign-ins and `sudo` (SECURITY.md, trust model). A worktree gives each pipeline its own
checkout, but the agent can walk out of it. That matters most on YOLO, where a Factory outcome runs every stage with
approvals off and nobody watching, and where the machine lock does not contain a session already running.

The person wants agent sessions, and the Factory stages built on them, to run inside a small throwaway virtual machine
so that an agent cannot read or damage what it was never given. The aim is that unattended YOLO work is safe to leave
running on a machine the person also uses for other things.

## Goals

- A session or a Factory pipeline can run in a VM on a machine that can host one. The agent in it sees its own checkout
  and its own sign-in and nothing else of the host. **(decided)**
- It is chosen at each start, on by default where the machine can do it, and shown on the session the way YOLO is. The
  machine's owner can insist on it locally. **(decided)**
- Everything the person already does with a session works for one in a VM: the terminal, chat, approvals, the Changes,
  Files and GitHub views, Gaffer's reviews, Factory stages, skills.
- A machine that cannot host a VM keeps working as today and says why it cannot.

## Non-goals

- Limiting the VM's outbound network, or keeping credentials out of the VM. The person chose the boundary "the
  machine"; the network stays open and the agent holds the sign-ins its VM was given. Both are possible later levels.
- macOS and Windows hosts. Linux with KVM only.
- Repositories with no GitHub remote, and starting from the host's unpushed local state.
- Desks and plain shells. They stay on the machine.
- A project naming its own image, or sharing the host's tools into the VM.
- Automatic expiry of kept VMs.
- Starting VMs again by themselves after a host restart. No boot-time supervisor.
- A VM host whose controller is reachable only on the host's own loopback address.

## Anti-goals (a failure even if it works)

- A session marked as in a VM that can reach the host: its files, its loopback services, its `reet` agent or its lock.
- A VM that can change what other machines receive: importing a skill into the library, serving as the source of a
  setup copy, or anything else the controller would pass on to another machine.
- reet gaining a root-owned component on the machine. The machine agent is an ordinary user's process and stays one.
  Where the owner enrolled the agent as root, a guest must still never run under a root-owned QEMU.
- Destroying a VM that holds work which exists nowhere else, without the person saying so.
- A start that silently falls back to the host when a VM was asked for.

## Constraints

- The machine agent runs as an ordinary user, one process per enrolled user. Whatever runs the VM must need no more
  than access to `/dev/kvm`. An agent enrolled as root is root (SECURITY.md); the only machine the spike ran on has
  one.
- No credential reaches the controller (agent-accounts.md). A sign-in goes from the host straight into its VM.
- The controller never connects in to a machine. A VM, like any machine, connects out.
- A feature added to the terminal protocol is stripped for older peers by its negotiated name (AGENTS.md).
- Aim for no new `REET_*` setting on the controller. If one is needed it must reach the backup checklist, `serverEnv`
  and `docker-compose.yml` (AGENTS.md).
- House style: British spelling, plain words, design tokens, 44 px touch targets, light and dark, 390 px and desktop.

## Approaches

**How a VM fits into reet**

1. **A throwaway machine (chosen).** Each VM runs reet's own machine agent and enrols as a short-lived machine that
   belongs to its host. The controller already runs sessions, chats, worktrees, the workspace views and Factory stages
   on a machine, and already clones a GitHub repository onto one as a temporary project, so all of that works in a VM
   unchanged, and skills sync into it. New work is on the edges: making and destroying VMs, enrolling them, and
   everything in the controller that assumes a machine is long-lived.
2. **The host stays in front.** Only the host is a machine and it forwards each session into the VM. The controller
   barely changes, but every machine-side handler that reads the session's folder (fourteen `conn_*.go` files today)
   has to learn to reach into a VM, and so does every one added later.
3. **Share the checkout into the VM.** Dropped. A worktree shares its repository's `.git`, so an agent could plant a
   hook or a configured program that later runs on the host.

**What a VM starts from**

1. **A template prepared once on the machine (chosen).** A stock Linux image plus reet, brought up once with the agents
   installed. Every VM is a fresh copy. Nothing of the host is visible. It goes stale
   and needs refreshing, and project toolchains are installed inside the VM.
2. **The machine's own tools, read-only.** Same versions, nothing to prepare, but the agent can read host files outside
   the home folder, which is weaker than the chosen boundary, and it is the least proven.
3. **An image the project names.** Reproducible, but every project must define one first.

**Which hypervisor**

1. **QEMU with KVM, networking through passt (chosen).** passt needs no privileges, a qcow2 overlay on a read-only
   base copies the template cheaply, and both are packaged in every distribution. It has the largest codebase of the
   candidates and the slowest start. It was chosen with the `microvm` machine type; the spike could not boot the stock
   image on that with KVM, and QEMU's ordinary machine type (`q35`) started in under 9 seconds, so part 1 uses the
   ordinary one and `microvm` is left for later, if the start ever needs to be faster. **(my call)**
2. **Firecracker.** The smallest attack surface and the fastest start. Its network devices are host TAP devices, which
   need root to make at every boot, so reet would need a root-owned service. Raw disk images only. Its stronger
   isolation matters most when strangers share a host; here every VM on a machine has one owner.
3. **Cloud Hypervisor.** In between. Whether it can network without root was not confirmed.

This was written with nothing run on KVM. Part 0 has since run its first three points on a real machine and QEMU
passed them, so the choice stands; what it found is under part 0.

## The design

### Part 0: a spike on a real machine

Throwaway, no tests, before anything else is planned in detail. On a Linux machine with KVM, as an ordinary user with
no `sudo`, show that:

- a stock distribution image boots under QEMU with KVM and passt, using the `microvm` machine type on x86-64. If the
  stock kernel will not boot on `microvm`, QEMU's ordinary machine type with KVM is an acceptable fallback, as it is on
  arm64, where `microvm` does not exist;
- a qcow2 overlay on a read-only base gives each VM its own disk, and two VMs run from one base at once;
- the guest reaches the internet and cannot reach the host's loopback services (passt's mapping of the gateway address
  to the host must be off);
- reet's machine agent runs in the guest, enrols with a controller, and a session with tmux and an agent CLI works;
- how an agent's sign-in reaches a VM, for each agent reet launches and for GitHub. A plain copy is already ruled out
  where the sign-in is renewed: a renewal token is spent once and the provider's answer replaces it
  (`internal/agentaccounts/renew.go`), so whichever of the host, the template and its VMs renews second is signed out.
  The spike tries the two ways left, described under "Sign-ins" in part 1, and says which works for which agent;
- how long it takes from "start" to "the VM's agent is connected". Record it. Under 15 seconds is acceptable.

Seen already on 13 December 2026, without KVM (software emulation in a container, QEMU 8.2.2, as an ordinary user):
a stock Ubuntu image boots with passt and a qcow2 overlay; with passt's gateway mapping off the guest cannot reach the
host's loopback, and with it on it can; a line written on the host arrives in the guest over a virtio-serial port,
which needs no root and shares no folder; and `microvm` boots the image only when its kernel and initrd are loaded
directly, so a template for `microvm` keeps those two files beside its disk. The plan and its script are in
`docs/superpowers/plans/2026-12-13-micro-vm-spike.md`.

Seen on 13 December 2026 with KVM (Ubuntu 24.04, QEMU 8.2.2, the distribution's passt, as an ordinary user in the
`kvm` group; `docs/research/micro-vm-spike.md`):

- The stock image boots on `q35` with passt. With the gateway mapping off the guest reaches the internet and neither
  the host's loopback nor a service on all the host's addresses; with it on it reaches both. No IPv6 route to the host
  was found. The virtio-serial line arrived.
- Two VMs ran at once from one base, and the base was unchanged.
- A kept disk reached its login prompt in 8.3 to 8.7 seconds, three times; a first boot took 11 to 12 seconds.
- `microvm` did not boot: with its kernel and initrd loaded directly, as worked without KVM, the guest hung on disk
  I/O. The cause was not found.
- passt would not accept QEMU's connection on a socket it listened on, with Ubuntu's confinement of passt loaded; the
  cause was not pinned down. Handing passt and QEMU the two ends of an already connected socket worked.
- The ordinary user could not open `/dev/kvm` until root added it to the `kvm` group.

- Started by root with QEMU told to change user, QEMU ran as `nobody` with no capabilities before the guest ran, and
  so did passt, by itself. The guest booted with KVM, reached the internet and wrote to its disk.

Seen on 13 December 2026 with reet in the guest (the same machine, a root agent's QEMU as `nobody`;
`docs/research/micro-vm-spike.md`, question 4):

- A guest installed reet at its first boot, enrolled with a single-use code handed over in its seed, ran both of
  reet's user services, came online with terminal access on, and gave a shell from Sessions (`ubuntu`, `kvm`).
- It needed a service manager for its user first: without lingering enabled the installer fell back to an agent that
  only syncs.
- It needed a fix to reet: a machine enrolled by code never opened its private connection (#1158). A VM is enrolled
  that way, so part 1 depends on a build with that fix.
- The installer's default, the latest release, could not install at all; the guest needs the host's own build, as
  "The template" already says.
- The guest updated itself when a newer build was published. New enrolments have automatic updates on.
- It reached the controller at a public address. A guest has its host's own address under passt and reaches no
  service on it, so a controller served from the VM's own host is out of reach.
- First boot to reet installed and verified took 32 to 33 seconds, about 6 of them the install.

Seen on 14 December 2026 with the owner's sign-ins in a guest (`docs/research/micro-vm-spike.md`, question 5):

- A file went from the host into a running guest over a virtio-serial port, with QEMU as `nobody` and no folder
  shared. That is the way in that the first sign-in way below needs.
- The host's Claude Code was signed in with an API key, not a subscription login. Such a sign-in has no access token
  and no renewal token, so the first way has nothing to hand out for it.
- The key was not the whole sign-in: the service refused it without a header kept beside it in the agent's settings.
  With both in the guest the agent answered.
- The file the plan took for the agent's sign-in held other sign-ins instead (the agent's saved connectors), and went
  into the guest by mistake.
- The host's GitHub CLI token, handed over the same way, cloned a private repository and pushed to it.
- reet did not list an agent installed in the guest after reet had started, so no session was started with one.
- A guest that installs reet at first boot had its agent connected about 34 seconds after start.

Not yet shown: a session that reet starts with an agent in the guest, the access token alone for a subscription
login, a credential made for VMs, any agent but Claude Code, the time until a VM's agent is connected from a disk
that already holds reet, a kept disk with reet started again, and an arm64 host.

The spike's findings come back to the person before part 1 is planned. QEMU passed the first two points, so the
hypervisor choice was not reopened.

### Part 1: VMs on a machine

**What a machine can do.** A machine reports that it can host VMs when it runs Linux, its agent's user can open
`/dev/kvm`, QEMU and passt are installed, it has a template, and its controller's address is one a VM can reach. A
guest must not reach the host's loopback, so a machine whose controller is at `localhost` cannot host VMs and says so;
no hole is made for it. **(my call)** The same holds for a controller at any of the host's own addresses: under passt
the guest has those addresses itself, and the spike's guest reached no service on them. A machine that runs its own
controller can host VMs only when that controller also has an address that is not the machine's, such as a public
name in front of it. This rules out the simplest self-hosted install, one machine with the controller and the agent,
and is the person's to weigh before part 1. **(my call)**

A user who cannot open `/dev/kvm` is told the one thing root must do once
(add the user to the group that owns it); reet does not do it. The report says which of those is missing, the
template's age, which agents the template holds and which sign-ins its VMs may have (states only, never a
credential, as sign-ins are reported today). It is a negotiated capability, so an older controller or agent ignores it.

**The template.** Preparing it is a command the owner runs on the machine, because letting a sign-in into a VM is the
owner's act and the controller must not be able to cause it. **(my call)**

- `reet agent vm prepare` downloads a pinned stock image (checked against a SHA-256 built into reet, as the OpenCode
  artifact is), boots it once, and installs reet's own binary at the host's version, tmux, git, the GitHub CLI and the
  agent CLIs the owner names. It then shuts the VM down and keeps the disk as the machine's template, read-only.
- Running it again replaces the template. VMs already running keep the base they started from; a base is removed when
  no VM uses it.
- **Sign-ins.** The owner names which agents' sign-ins, and whether GitHub's, a VM may have; none by default. Without
  an agent's sign-in the start dialog gives its existing "no sign-in found" advice for the VM. A sign-in that is
  renewed cannot simply be copied (see part 0), so there are two ways, and the spike says which each agent takes:
  1. **The host hands out the access token only.** The host stays the one place a sign-in is renewed, as reet already
     renews it there, and gives each running VM the current access token without the renewal token, again before it
     runs out. A VM then holds a secret good for hours, not for good. It needs a way from the host into a running VM
     that needs no root and shares no folder. **(my call, if the agents accept a sign-in with no renewal token)**
  2. **A credential made for VMs.** The owner makes a long-lived token or an API key for the agent and names it at
     preparation; it lives in the template. Simple, and it is a lasting secret in every VM.
  A sign-in that is not renewed, such as the GitHub CLI's token or an agent's API key, takes the second way as it
  stands: the spike found the first way has nothing to hand out for an API key. What goes into a VM is the named
  values that make up a sign-in, never a whole file of the agent's: a sign-in can be more than one value (a key and
  the header it needs), and the file that holds it can hold other sign-ins too. **(my call, from the spike)**
- The agent CLIs are installed where reet finds them before reet first starts in the template: the spike's guest did
  not list an agent installed afterwards in the user's own folder.
- Machines shows the template's age and **Refresh template** explains the command to run; it does not run it.
- Local settings, read fresh each time like the others in the agent's config: VMs off or on, VM only, and limits: how
  many VMs run at once, and CPUs, memory and disk for each. Defaults: 2 VMs, 2 CPUs, 4 GiB, 20 GiB (thin).
  **(my call)**
- **VM only** makes the machine refuse to start an agent on the host. Plain shells and desks still work there. It keeps
  agents contained; it is not a wall against the controller, which is trusted with the machine and is stopped by the
  lock. **(decided)**

**Making one.** The controller asks the host for a VM over a new operation with its own feature name. The host checks
its lock and its limits, makes an overlay on the template, and starts QEMU detached, so a restart of the machine agent
does not end it. Nothing of the host's filesystem is shared into a running VM.

The host joins QEMU and passt itself, with a connected socket pair it gives one end of to each, and passt's mapping of
the gateway to the host off. There is then no socket file for another user of the host to connect to, and it is the
form that worked under Ubuntu's confinement of passt. **(my call)**

**A machine agent that is root.** Neither QEMU nor passt may be root once the guest runs: a flaw in the hypervisor
would otherwise be root on the host, which is worse than the session on the host it replaces. passt gives up root by
itself; QEMU can change user after it has opened what it needs. The spike showed both on a root agent with KVM, so a
root agent may host VMs, and always starts QEMU that way. **(my call)**

**Enrolling it.** The host asks the controller, with its own machine credential, for a single-use enrolment for a child
of itself, and hands it to the VM at boot by a means other users of the host cannot read (not a process argument). The
VM's agent enrols and keeps its own id and secret on its own disk. The controller records the VM's host on its machine
record.

A VM's credential is narrower than a machine's. It opens only what a session needs. It cannot import skills into the
library, be the source of a setup copy, or change anything another machine receives. The builder lists every route a
machine credential opens and marks each allowed or refused for a VM; a route not listed is refused. **(my call)**

The VM's agent starts with terminal access on and follows its host's YOLO setting. It also takes its host's skill mode
and its host's local consent to file changes, where a new enrolment would start in Scan only, so a VM gets the skills
its host gets and a host on Scan only gives its VMs none. **(my call)** It is not offered `reet` updates or
agent software changes: a VM is renewed by refreshing the template.

**Ending one.** The controller asks the host to destroy a VM when its session or pipeline is finished and its clone
holds nothing that is not on GitHub, using the report a machine already gives for a clone reet made. Otherwise the VM
is shut down and its disk kept, shown under its host as kept with the reason and its size, with **Start it again** and
**Destroy…** (a confirmation that says what will be lost). A kept VM is destroyed only by the person. **(my call)**

Destroying a VM deletes its disk and its secret and keeps its record, marked as gone, so its sessions' history and chat
transcripts stay readable. Removing a machine today deletes its sessions and their transcripts (`revokeSyncAgentTx` in
`internal/store/store_sync_control.go`); a destroyed VM must not go that way, because a finished pipeline keeps its
stages' history. A gone VM's record is removed once nothing the person can still open refers to it. Removing a host
removes its VMs' records, as removing any machine does. **(my call)**

**Carrying on after a VM is gone.** **Try again**, **Send back**, restoring an archived pipeline and **Continue** on an
ended chat start a new VM and clone the branch the work was pushed to, not the base branch. A kept VM is started again
instead. The agent's own stored history was on the destroyed disk, so the agent starts fresh on that branch with the
handover it would be given anyway, and the session says so; the controller's transcript is still there to read.
**(my call)**

**The host's lock.** A locked host refuses to make or start a VM. `reet agent lock --end-sessions` shuts its VMs down
and keeps their disks. A VM's own agent has its own lock, which affects only that VM.

**A host restart** stops its VMs and keeps their disks. Nothing starts them again by itself: each is listed under its
host as stopped with **Start it again**, and its session reads as any session lost to a restart does. **(my call)**

**Where VMs appear.** VMs are not machines the person manages. Machines folds them under their host:

```
homelab-1    connected · can run VMs · template 3 days old
  └ 2 VMs    vm-a41f · Factory · Export endpoint · stage 3 of 6
             vm-9c02 · session · acme/site
             vm-77d0 · kept · unpushed work · 1.2 GB
```

Everywhere else that lists or counts machines leaves VMs out unless it is about one session: health and offline
notices, disk pressure, inventory scans, software batches, setup copies, skill policy (a VM takes its host's), the MCP
machine list, and plan meters (already one chip per account). The builder audits each place a machine is listed and
decides; the default is to leave VMs out.

### Part 2: the choice at start

**Start an agent** and Home's launch bar gain one choice when the chosen machine can host VMs:

```
Runs      (•) In a VM    ( ) On the machine
          A fresh VM from this machine's template.
          Nowt else on homelab-1 is visible to it.
```

- **In a VM** is the default where it is offered. Where the machine cannot, the line says what is missing instead of
  the choice. Where the machine is set to VM only, **On the machine** is not offered and the line says the machine
  insists. VM only is enforced on the machine: it refuses a session on the host whatever the controller asks.
- It is offered only for a project with a GitHub remote. Otherwise the line says a VM needs a repository on GitHub.
  With no GitHub sign-in in the template it says only a public repository can be cloned and nothing can be pushed.
- On start the controller makes the VM, waits for it to enrol, has it clone the repository as a temporary project at
  the project's base branch from GitHub, waits a bounded time for the VM's first skill pass where its host gets
  skills, and starts the session there by the path it uses for any machine. The session shows each step ("Starting a
  VM…", "Cloning…", "Fetching skills…") and says so if it started without its skills. A failure names the step and
  never falls back to the host.
- The session, wherever it is listed, says its host's name and **in a VM**.
- YOLO keeps every gate it has. Nothing about a VM turns YOLO on or relaxes a confirmation.

### Part 3: the Factory

- **New Factory outcome** gains the same choice for the whole outcome, with the same default and refusals. An outcome
  started over MCP follows the default. **(my call)**
- Each pipeline gets its own VM, made when its first stage starts and kept across its stages, so what one stage
  installs the next still has. The outcome still belongs to the person's project on the host; each pipeline records
  the VM and the temporary project it runs in.
- **Launch readiness** counts VMs: a plan with more pipelines than the host has free VM places is not approved, and says
  how many it has. **(my call)**
- A pipeline's VM ends by the rule in part 1 when the pipeline is finished, stopped for good or archived.
- The pipeline's facts say **in a VM** beside its machine.

## What this does not protect

To be written into SECURITY.md's trust model with the feature:

- The agent holds the sign-ins its VM was given and has an open network, so it can misuse or leak them, and it can push
  to anything that GitHub sign-in reaches.
- An open network includes the owner's local network.
- A VM can read its account's private skills, as any machine can, and holds the controller's private address, as any
  machine does.
- Whatever is in the template is in every VM.
- A flaw in the hypervisor or the host's kernel is outside what reet can promise.

## Left to the builder

- How the template's user gets a service manager that outlasts a login before reet is installed. The spike enabled
  lingering at first boot and set `XDG_RUNTIME_DIR` for the install.
- Turning automatic updates off for a VM's enrolment, which a new enrolment has on; the design renews a VM by
  refreshing the template.
- The stock image and how the first boot is driven (a seed disk, or a login over a forwarded port). The spike's run
  with KVM reported that the seed had to carry a network config before the guest asked for an address; the same image
  got one without it in the run without KVM, so which is true is to find out.
- Which user QEMU becomes on a root agent. The spike used `nobody`, which every VM's QEMU would then share with each
  other and with anything else on the host that runs as `nobody`; a user of its own for each VM is better. Starting a
  kept disk again that way was not tried.
- Why passt refused a listening socket under Ubuntu's confinement. Not needed if the socket pair is used.
- Which values make up each agent's sign-in, for each kind of sign-in it has; `internal/agentaccounts` already knows
  where a renewed one is read and renewed. An API key in an agent's settings is not read there today.
- The way from the host into a running VM for a renewed access token. A virtio-serial port worked without KVM.
- Command names, file locations under `~/.reet`, wire field names and the feature name.
- How a VM's clone avoids a linked worktree, or removes it before the clone is checked. The clone report treats a clone
  with a linked worktree as never removable (`RepoCloneState.Removable` in `internal/terminalproto/repo_clone.go`),
  which would keep every VM.
- How the controller stores a VM's host and the states of a start.
- Tests. Machine-side tests cannot assume KVM in CI; the VM runner needs a seam so the rest is tested without one, and
  the real thing is recorded under device checks as not run in CI.

## Order

Part 0, then part 1, then part 2, then part 3, each its own plan and pull request. Parts 2 and 3 are small once part 1
exists.
