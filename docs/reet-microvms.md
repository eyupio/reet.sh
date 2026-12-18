# Sessions in reet microVMs

An agent session can run in a **reet microVM**: a virtual machine on one of your machines, started for that session
from the machine's template. The session clones its repository from GitHub inside it. Nothing of the machine's own
files is shared into the VM. When its sessions are done reet destroys it, unless its clone holds work that is not on
GitHub yet: [that VM is kept](#a-vm-that-holds-work-is-kept).

Running VMs is off on every machine until its owner turns it on, on the machine. Nothing in reet's web pages can
turn it on.

## What a machine needs

- Linux on x86-64, with KVM that the user reet runs as can open (`/dev/kvm`).
- `qemu-system-x86_64`, `qemu-img` and `passt` installed. On Debian or Ubuntu:
  `sudo apt-get install qemu-system-x86 qemu-utils passt`.
- An enrolment with terminal access on. A VM is for a session.
- A controller that is not on the same machine, and a name server that is not on the machine's own loopback.

`reet agent vm status` lists whatever is missing, in sentences.

## Turn it on

On the machine, in a terminal:

```sh
reet agent vm setup
```

It asks about each step in turn and does nothing you did not say yes to:

1. **This machine.** It checks the list above and stops there, saying what to fix, if something is missing.
2. **Turn VMs on.** The opt-in itself.
3. **The template.** Every VM starts as a copy of it. Building it downloads a stock image and takes several minutes;
   the set-up builds it with reet, tmux, git, gh and Claude Code in it.
4. **Sign-ins handed to each VM.** An Anthropic API key, so Claude Code is signed in inside a VM, and a GitHub
   token, to clone private repositories and push. Each value is typed hidden.
5. **Fence VMs.** Yes by default on a machine with no VMs yet, no on one that has VMs, since those were made
   unfenced and cannot start fenced. A sign-in with no route is asked for the hosts it may be sent to first. See
   [Fenced VMs](#fenced-vms).

A step that is done already says so and asks nothing, so the set-up is safe to run again.

A machine enrolled with a personal API token cannot enrol a VM, since a VM needs the machine's own credential. The
set-up notices that first, says so, and offers to enrol the machine again there and then: you copy a code from
**Machines**, **Add a machine** and type it at the hidden prompt. Everything else about the machine is kept, and the
agent is restarted. Until then the machine's card on **Machines** and `reet agent vm status` say it cannot run VMs, and
why, instead of a VM failing to start.

Installing reet on a machine with `--terminal`, `reet agent enroll` and `reet agent terminal setup` each ask once,
in a terminal, whether to run the set-up, with no as the answer if you press Enter. Without a terminal they ask
nothing and VMs stay off. An install that is handed its enrolment code in `REET_ENROL_CODE` is not asked either,
and neither is any command run with `REET_NON_INTERACTIVE=1`: each says in one line how to turn VMs on later.

### The same by hand

| Step | Command |
| --- | --- |
| Turn VMs on | `reet agent vm on` |
| Make the template with Claude Code | `reet agent vm prepare --agent claude` |
| Install anything else in the template | `reet agent vm prepare --agent claude --setup FILE` |
| Hand each VM a sign-in | `reet agent vm signin set GH_TOKEN` |
| Stop handing one | `reet agent vm signin remove GH_TOKEN` |
| See what is missing, the limits and the VMs | `reet agent vm status` |

Each command ends with what is left to do.

## Sign-ins

A sign-in is a name and a value, such as `GH_TOKEN` or `ANTHROPIC_API_KEY`. The machine keeps the value in its
private enrolment file and hands it to each VM when the VM starts, over the VM's own channel. Inside the VM it is
kept in memory only, never on the VM's disk. reet's pages show the names and never a value.

Without `GH_TOKEN` a VM can clone public repositories only and cannot push. Without a sign-in for its agent, the
agent in a VM starts signed out.

## Where it shows in reet

- **Machines.** Each connected machine's card says **Can run VMs**, **Cannot run VMs yet** with the machine's own
  reasons, or **VMs off** with **How to turn on**. A machine that is not on Linux says **No VMs: they need Linux**.
  A machine with terminal access off, or running a reet from before VMs, says nothing. The card also lists the
  machine's VMs, each with **Destroy…**, and a kept one with **Start it again**.
- **Start an agent** and Home's launch bar. For a repository on GitHub, on a machine that can run VMs, **Runs**
  offers **In a reet microVM** and **On the machine**. See [Start an agent session](start-agent-session.md).

## A VM that holds work is kept

reet never destroys a VM whose clone has work that is not on GitHub: commits that were not pushed, or changes that
were not committed. The project says why it stayed.

Once such a VM has had no session and no terminal for about 30 minutes, reet shuts it down and keeps its disk, so it
stops using the machine's memory and one of its VM places. On **Machines** its row says **kept**, with the disk's
size and the reason, and has two buttons:

- **Start it again** boots it from its disk, with the same name and the sign-ins the machine hands every VM. Its
  project and its clone are as they were, so the work can be pushed. It counts towards the machine's limit again.
- **Destroy…** deletes the disk and the work on it. Only you do that: reet never destroys a kept VM.

Starting a session on a kept VM starts it again too: **Continue** on a session that ran there, a backlog item for
its project, a session Gaffer starts, or a run of projects with one in the VM. reet boots the VM, waits for it, then
starts the session; if the machine cannot start it, the page says why and nothing is started (a run's member says
the machine is unavailable).

`reet agent vm start NAME`, run on the machine, starts one again too. A machine that is locked, has VMs off or runs
a reet from before this starts none from the web, and the page says why.

A VM you shut down yourself with `reet agent vm stop NAME`, or that stopped when its machine restarted, is not said
to be kept and has no **Start it again**: start it on the machine.

A restart of the reet agent, as an update does, leaves its VMs running where systemd can give each VM's programs a
scope of their own: an agent run as root, or as a user with their own service manager. Elsewhere, as for an agent
started by hand with no service manager, a VM stops with the agent's service. A VM started by a reet from before this
stops at the restart that updates it, once.

## A destroyed VM's chat carries on in a new one

When a VM is destroyed, its sessions stay readable but their disk is gone: the agent's own history, the clone and
any unpushed work went with it. For a closed session whose VM was destroyed, the session page offers **Continue in
a new reet microVM**, if its machine can make VMs now.
reet makes a new VM on that machine, clones the repository the old one was made for, and starts a new session of
the same agent, model and thinking there, on a worktree from the branch the old session pushed (none: the
repository's default branch). The agent starts fresh and the old transcript stays where it is. If that branch was
never pushed, or has been deleted on GitHub, the machine says so after the new VM is made; the VM is kept for the
next **Continue**, and reet removes it if unused. VMs destroyed before this release name no repository and offer
nothing.

## VM only

`reet agent vm only on`, run on a machine with VMs on, makes it start agents in its VMs and nowhere else. The
machine itself refuses any new agent session or chat on it, whatever asks. Plain shells and desks still open
there, and agents already running on it keep running. A chat that was open on the machine is also picked up there
again after reet or the machine restarts.

Where a session is started, **On the machine** is then not a choice for that machine, and the line under **Runs**
says it is set to VM only. Its card on **Machines** says so too. A project with no repository on GitHub cannot start
there at all, since a reet microVM clones from GitHub.

`reet agent vm only off` lets agents start on the machine again. Turning VMs off leaves VM only as it is, so the
machine then starts no agent until VMs are on again. `reet agent vm status` shows the setting.

VM only keeps agents contained. It is not a wall against the controller, which is trusted with the machine and can
still open a shell there; `reet agent lock` is what stops the controller.

## Factory outcomes

**New Factory outcome** offers **Runs: On the machine / In a reet microVM** once the project (or a repository from
GitHub) is on a machine that can host VMs, and it is on the machine unless you choose otherwise. Choosing a microVM
gives each pipeline a VM of its own, made when its first stage starts and kept for its later stages, so pipelines do not
share a disk or an installed tool. A plan with more pipelines than the machine has free places is refused at approval,
and so is one with a merge stage when the machine hands its VMs no `GH_TOKEN`. A pipeline's VM is kept while the
pipeline is at work, then destroyed by the rule above, and kept if its clone holds work that is not on GitHub.
Outcomes started from a work order or over MCP run on the machine.

## Fenced VMs

A fenced VM has no network device. It holds only stand-in keys, and reaches only the hosts the machine allows,
through a proxy on the machine. The real keys stay on the machine. A request to a host that has a key routed to it is
opened on the machine, the stand-in is swapped for the real value where a sign-in goes (the `Authorization` and
`X-Api-Key` headers), and the request goes on. A stand-in anywhere else in the request is refused. A key that a service
takes in another header or a query parameter names it in its route: `--to 'api.example.com?header=X-Token'` or
`--to 'api.example.com?query=key'`. Traffic to any other
allowed host is passed through unread. Anything else is refused with `reet: <host> is not allowed for this VM. It is
waiting for you in reet.` Until the controller side lands, a refused host is only in the VM's `egress.log`:
`~/.reet/vms/NAME/egress.log` in the home of the user the agent runs as. `reet agent vm status` shows whether each VM
is running.

| Step | Command |
| --- | --- |
| Fence the machine's VMs | `reet agent vm fence on` |
| Stop fencing them | `reet agent vm fence off` |
| Allow a host | `reet agent vm allow add HOST` |
| Stop allowing one | `reet agent vm allow remove HOST` |
| See the allowed hosts | `reet agent vm allow list` |
| Change how many hosts a project may add | `reet agent vm allow --project-cap N` |
| Send a sign-in only to some hosts | `reet agent vm signin set NAME --to HOST` (repeat `--to`) |
| Hand a sign-in as it is, with no stand-in | `reet agent vm signin set NAME --plain` |
| Start one kept VM unfenced, once | `reet agent vm start NAME --unfenced-once` |

`ANTHROPIC_API_KEY` and `CLAUDE_CODE_OAUTH_TOKEN` go to `api.anthropic.com`, and `GH_TOKEN` to `github.com`, `api.github.com` and
`uploads.github.com`. `ANTHROPIC_CUSTOM_HEADERS` is handed plain. Any other sign-in needs a route or `--plain` before
`fence on` will go ahead. A newly fenced machine allows the hosts Claude Code, GitHub, the usual package registries
and Ubuntu's apt archive need. `sudo` keeps the proxy settings, and apt uses the proxy, so `sudo apt-get install`
works in a fenced VM.

A kept VM is handed the same stand-in keys each time it starts, so a login it saved (`gh auth login`, a git credential
store) still works after a restart, and after you change the real key. The stand-ins are kept in the VM's
`~/.reet/vms/NAME/vm.json`; the real keys never are.

A fenced VM reaches its controller unread, at the host and port the machine was enrolled with, even on your LAN, a
tailnet or this machine; it needs the controller on `https`. Its private connection's relays are passed through the
same way: at most 8, and one on your network only on the controller's own host. `reet agent vm status` lists the
relays of the last fenced start, and a VM's `egress.log` names any it left out.

A template made before VMs could be fenced cannot make a fenced VM, so `fence on` makes a new one first, with the same
agent (run `reet agent vm prepare --setup FILE` afterwards if the old one had a script of yours). A kept VM made from
such a template cannot start fenced. Its work can still be pushed by starting it once with `--unfenced-once`, which
has the open network and real keys it had before.

### What this does not defend against

- **Use of a key where it is routed.** An agent with a fake `GH_TOKEN` routed to GitHub can still do anything that
  token can do on GitHub. Keep the token's own scopes small.
- **Data carried out through an allowed host.** A gist, an issue, a package publish. The allow-list limits where, not
  what.
- **A real value echoed in a response body** by an upstream service, from a sign-in header it was sent in.
- **A compromised host or machine agent.** It holds the real keys.
- **Spliced hosts.** Traffic to hosts with no key is not read.

## Limits

A machine runs 2 VMs at once by default, each with 2 CPUs, 4 GiB of memory and a disk that can grow to 20 GiB.
`reet agent vm limits --vms N --cpus N --memory-mib N --disk-gib N` changes them.

## Turn it off

`reet agent vm off` stops new VMs. VMs that are running keep running: `reet agent vm stop NAME` shuts one down and
keeps its disk, and `reet agent vm destroy NAME --confirm` deletes it.
