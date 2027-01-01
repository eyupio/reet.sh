# Sessions in reet microVMs

An agent session can run in a **reet microVM**: a virtual machine on one of your machines, started for that session
from the machine's template. The session's code is cloned from GitHub inside it, or copied from the project's folder
on the machine. Nothing else of the machine's own files is shared into the VM. It is for that one thing: when its
sessions are done reet [destroys it](#a-vm-ends-when-its-work-is-done), with anything in it that is not on GitHub.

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
3. **The template.** Every VM starts as a copy of it. Building it downloads a stock image, saying how
   much has arrived, and takes several minutes;
   the set-up builds it with reet, tmux, git, gh and Claude Code in it.
4. **Sign-ins handed to each VM.** An Anthropic API key, so Claude Code is signed in inside a VM, and a GitHub
   token, to clone private repositories and push. Each value is typed hidden.
5. **Fence VMs.** Yes by default, but no where a VM was made from a template from before VMs could be fenced, since
   it cannot start fenced. A sign-in with no route is asked for the hosts it may be sent to first. See
   [Fenced VMs](#fenced-vms).

A step that is done already says so and asks nothing, so the set-up is safe to run again.

A VM runs the reet that was in the template it was made from, and keeps it: updating the machine does not update its
VMs. So once a machine that is on and can host VMs has been updated, it makes its template again by itself, in the
background. That takes several minutes, and downloads its packages and agents again. A VM started before it is done is
made from the old template; end that VM and start another to have the new reet. Machines says while it is being made,
and why if it could not be, with a button to try again. A locked machine waits until it is unlocked. The same happens
when the machine has an agent the template lacks.

It leaves a template made with `--setup FILE` or `--image FILE` alone, since reet keeps no copy of yours: run
`reet agent vm prepare` with the same options after updating reet. `reet agent vm status` says which reet a template
holds. An update alone does not make a template again from before reet kept that (December 2026), though a missing agent
does. A template made with `--image` by an earlier reet is known by there being no stock image on the machine; where
both were used, reet makes it again from the stock one, so run `prepare --image FILE` again after that.

Copying a folder into a VM needs a template that can take the copy, which one prepared by an earlier reet may not be.
Until it is made again the choice **Copy my folder** says so, with
`Run reet agent vm prepare on MACHINE again to copy folders into VMs.`, and a machine running a reet from before copies
says `Update reet on MACHINE to copy folders into VMs.`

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

Each command ends with what is left to do. They are also in reet's terminal home: run `reet` and choose **Virtual
machines**.

## Sign-ins

A sign-in is a name and a value, such as `GH_TOKEN` or `ANTHROPIC_API_KEY`. The machine keeps the value in its
private enrolment file and hands it to each VM when the VM starts, over the VM's own channel. Inside the VM it is
kept in memory, with one exception: Claude Code reads its sign-in from its own files, so reet writes it there on the
VM's disk before each session. In a fenced VM that is a stand-in. Once the machine no longer hands it, reet takes it
out again before the next session. reet's pages show the names and never a value.

Each VM's git also takes the name and email this machine's git commits with (`git config --global user.name` and
`user.email`), where the VM has none of its own.

A session started with YOLO in a VM does not stop at Claude Code's own "Bypass Permissions" warning: you said yes in
reet. On the machine itself Claude Code still shows it.

A VM made from a project set to [No YOLO in this project](projects.md#no-yolo-in-this-project) follows that project: no
agent in it starts on YOLO. A YOLO start that would need a new VM is refused before the VM is made. That section says
what holds for a VM made by a repository's name, and for a repository cloned into a VM later.

OpenCode in a VM is signed in with an API key for each provider: `OLLAMA_API_KEY`, `OPENCODE_API_KEY`,
`OPENROUTER_API_KEY`, `GOOGLE_GENERATIVE_AI_API_KEY`, `GROQ_API_KEY`, `DEEPSEEK_API_KEY`, `XAI_API_KEY` or
`MISTRAL_API_KEY`. Where this machine's OpenCode is signed in to one of them with a key, `reet agent vm setup` asks
whether to hand it, `reet agent vm signin set` offers that key instead of asking for one, and `reet agent vm status`
says which are not handed. The key is copied: after changing it on the machine, set it again. With a provider's key, a
VM is also handed the models this machine's OpenCode knows for it, so one newer than the VM's OpenCode can be chosen.
An OpenCode chat on one of these providers (OpenCode's own aside) is refused in a VM that has no key for it. A VM whose
OpenCode settings hold an `apiKey`, as a `--setup` script may write, is not refused. Models a template's own
`/etc/opencode/opencode.json` names stay, and what it says of one comes before what this machine's OpenCode knows.

An agent session opened while its VM is still taking its sign-ins waits for them, for up to 30 seconds. That matters for
a VM started with `reet agent vm start`, which reet lists before they are there.

Without `GH_TOKEN` a VM can clone public repositories only and cannot push, and the GitHub panel of its sessions shows no
pull request. Without a sign-in for its agent, the agent in a VM starts signed out.

### A variable of your own

**For one project**, save it under the project's **Variables**: see [A project's variables](projects.md#a-projects-variables).
Only the microVMs made from that project get it, and what follows is not needed.

**For every VM on a machine**, whichever its project, hand it over as one of the machine's sign-ins, as below.

A microVM sees none of the machine's files or environment. A variable set in the machine's `~/.bashrc`, in Claude Code's
`settings.json` or in Codex's `config.toml` there does not reach an agent in a VM. To give agents in VMs a token for a
service of your own, hand it over as a sign-in, under the variable's name. Run this on the machine that hosts the VMs,
as the user its reet agent runs as, with your own name and host:

```sh
reet agent vm signin set MY_API_TOKEN --to api.example.com
```

It asks for the value and does not show it. `--to` names where the token may be sent. A [fenced VM](#fenced-vms) needs
it, holds only a stand-in, and may then reach that host; an unfenced VM is handed the real value.

Then start the agent in a new VM: one already running does not get a new name. `reet agent vm status` lists the names
handed over, and an agent in the new VM finds the token in `$MY_API_TOKEN`. A plain terminal in a VM is not given
sign-ins, so check from an agent session.

### Shared microVM variables

Open **Manage projects → Shared microVM variables → Add a variable**. A shared value goes to agents and terminals
in every microVM across your account, including on machines you enrol later. Only share values you trust every
project to use. A project's own value and site restrictions take precedence for the same name. The combined limit
is 16 distinct names, subject to space alongside the machine's sign-ins.

The controller keeps an encrypted copy under its instance key. Each host keeps a private local copy. Update the
host agents and use a template that supports variables. Offline hosts catch up when they reconnect. A VM you
start locally before then can still get old values. Restart running microVMs to pick up changes. On a fenced VM,
a value limited to sites uses the same proxy protections as a project's own variable. Unfenced VMs get real values.

### A project's own variables

A variable that belongs to one project reaches only the VMs made from that project. reet asks for them by name when it
makes or starts the VM, and the machine adds the values from its own files. The controller sends names only.

**This needs a template with a reet that can take them, and VMs made from it.** After you update reet on the machine:

- It makes its template again by itself, [as above](#turn-it-on), and you have nothing to run.
- A template made with `--setup FILE` or `--image FILE`, or one from before reet kept which reet it holds, is left as it is by
  an update: run `reet agent vm prepare` yourself, with the same options. Without them your additions are lost.
- `reet agent vm status` says which reet the template holds, and gives the command if it is not the machine's. If it names
  no reet, the template is from before that was kept: run `reet agent vm prepare`.
- A VM keeps the reet it was made with, so one made before that cannot be given variables. Start in a new one.

- **An unfenced VM** holds every real value. So does a fenced one started once with `--unfenced-once`.
- **A [fenced VM](#fenced-vms)** holds a stand-in for a variable that is limited to sites, and its proxy puts the real
  value in only on the way to those sites. A variable saved as a real value is handed to a fenced VM as it is. The VM may
  reach a variable's sites until it stops, also after you remove the variable.
- **Which project.** A VM made from a project, or from a copy of its folder, gets that project's variables. One made by
  a repository's name gets those of the one project of that repository on the machine, and none where there are two.
- **An old template.** Until there is a newer one, a VM for a project with variables is refused. A VM whose disk was made from
  the older template is refused also afterwards.
- **A variable added or replaced later** reaches a VM when it is next started. One that is limited to sites has its new
  value in a fenced VM from the next request. If you changed its sites too, its requests are refused until the VM is next
  started. A new session in a VM that runs without a newly added one is refused, with its name: run
  `reet agent vm stop NAME`, then choose **Start it again** on **Machines**, which shows about five minutes after the
  stop. `reet agent vm start` does not add a new name. A session is not refused for a value that was replaced or removed.
- **A removal** first deletes the value on the machine. No VM is made or started for the project until that is done. In a
  fenced VM, requests that carry a removed variable's stand-in are refused at once. A real value stays in a VM that has it
  until the VM stops, and new sessions there have it too. Work in Factory whose microVM was stopped by then, or whose
  chat reet was bringing back, may stay stopped until you open its chat and choose **Reconnect**. If a token has leaked,
  revoke it at its own service.
- **A refused request** tells the agent why: `reet: NAME was removed or changed in reet, so this request was not sent.`
  reet's own pages do not show it, but the VM's `egress.log` has it. `reet agent vm status` lists the variables that a site
  itself refused, as when a token has expired.
- **Going back to an older reet** on the machine, then saving or removing a variable there, can make a fenced VM that runs
  refuse the project's variables. Update the machine, then stop the VM and choose **Start it again**.
- **Another project.** Where a VM was made by a repository's name, and that repository has a new project on the machine
  since, the VM may still hold the old project's variables, and a session in it is refused. Start in a new VM. If the new
  project has no variables you can also stop this one and choose **Start it again** on **Machines**, about five minutes
  later.
- **Work on the disk of a VM that is refused**, because its template was old or for another project. Have the values of the
  project's variables at hand, as reet never shows them, then remove all of its variables. Stop the VM if it runs, and
  choose **Start it again** on **Machines**: with no variables to give, reet starts it and its sessions. Take the work,
  for instance by pushing it, then add the variables again. `reet agent vm start NAME` also boots a VM whose template was
  old, but while the project has variables reet starts no session in it.
- **The controller and its relays** do not work as a variable's sites in a fenced VM. Traffic to them is passed through
  unread, so a variable limited to one of them arrives there as its stand-in, and nothing says why it is not accepted.
- **`reet agent vm start NAME`** gives a VM the variables reet last asked for, with their values as they are now. A VM that
  was made while its project had none gets none that way: start it from reet once, on **Machines** or with a session.

## Where it shows in reet

- **Machines.** Each connected machine's card says **Can run VMs**, **Cannot run VMs yet** with the machine's own
  reasons, or **VMs off** with **How to turn on**. A machine that is not on Linux says **No VMs: they need Linux**.
  A machine with terminal access off, or running a reet from before VMs, says nothing. The card also lists the
  machine's VMs, each with **Destroy…**, and one that is kept or not answering with **Start it again**. It says how
  many microVMs run out of how many may, beside CPU, memory and disk on the machine's row as well, and
  **Change limits** changes [the limits](#limits).
- **Account → Maintenance** lists every VM on all your machines, with what uses it or why it is still there, and
  destroys the ones you pick ([machine maintenance](machine-maintenance.md#microvms)).
- **Start an agent**, Home's launch bar, the planning board and its composer, and the desks. On a machine that can run
  VMs, **Runs** offers **In a reet microVM** and **On the machine**, with the VM chosen first. A project with a GitHub
  remote, or a folder on the machine, can go in a VM. After **Start an agent**, the session's page shows the VM, the
  code, the skills and the agent as they come, and asks you when the skills had not arrived or the VM does not take
  YOLO. See [After you press Start](start-agent-session.md#after-you-press-start).
- **New Factory outcome** and **Add to a Factory outcome**: the choice is for each pipeline's VM, and offers
  **Latest from GitHub** only. See [Factory outcomes](#factory-outcomes).
- **Terminals.** The workspace's **New terminal**, Home's **New terminal**, a desk's **New shell** and **Split on
  another machine** offer the same choice for a shell. See [A terminal in a reet microVM](#a-terminal-in-a-reet-microvm).
- **Waiting for you.** Work that came back from a copied folder shows as **Changes ready**. See
  [Work that comes back](#work-that-comes-back).
- **Claude and the command line.** Gaffer, MCP and `reet agent session start` start agent sessions in a VM too. See
  [From Claude](#from-claude).

## A project's code in the VM

Where the VM gets a project's code is a second choice, **Code**, shown once **In a reet microVM** is chosen:

- **Latest from GitHub** clones the project's repository inside the VM, as it always has. It needs a GitHub remote.
- **Copy my folder** copies the project's folder on the machine into the VM. It is for a project with no GitHub
  remote, or work that is not pushed. It needs a project saved in reet, and a template prepared by this reet.

Both are offered when both are possible, GitHub first. A project with only a folder shows both, with GitHub off and
`PROJECT has no GitHub remote.` as the reason. A choice that cannot be offered says why, in the same words on every
page.

A copy is a plain read-only snapshot. The machine packs the folder into a tar and the VM sees it as a read-only disk;
nothing is mounted writable and nothing crosses the controller. In a folder that is a git repository the copy holds
what git lists: tracked files, and untracked files that `.gitignore` does not hide, together with the repository's
`.git`. Ignored files (`node_modules`, build output, `.env`) are left out. A plain folder is copied whole. Links are
copied as links and never followed. A folder that is a git worktree or a submodule (its `.git` is a file) is refused
with a sentence, and a repository with no commit is copied as a plain folder. Edits inside a submodule are not carried.
The repository's git settings (`.git/config`, and a submodule's under `.git/modules`) are copied in without these:
user names and tokens in URLs, `credential.*`, `http.*.extraHeader` and includes. A whole section whose name carries
a user name or token is left out too, such as `url."https://user:token@host/".insteadOf` and `pushInsteadOf`, or
`lfs."https://user:token@host/…"`. Comments are left out as well. Other keys a tool keeps in the repository's own
settings, such as `github.token`, are copied as they are. The folder's own settings are never changed.

A copy may hold **2 GB** at most, and the machine needs about 2 GB free as well, however small the folder is, for the
copy and for the VM's work coming back. Over the cap, the choice says what is large:
`FOLDER holds N GB, and a folder copied into a reet microVM may hold 2 GB at most.` with `Start from GitHub instead, or
add what makes it large to .gitignore.` when there is a remote, and `Add what makes it large to .gitignore.` when there
is not. A copy near the cap takes a while to pack and to boot; a start that takes too long says so.

## Work that comes back

When the sessions of a copied VM are done, reet brings the VM's work back to the folder before it destroys the VM.
The VM's work never goes onto your branches by itself:

- In a repository, it comes back as a branch beside your own, `reet/vm-NAME` (NAME is the VM's name). If your
  repository already has a branch called `reet`, git cannot hold `reet/vm-NAME` too, so the work lands as
  `reet-vm-NAME` instead and the item names the branch it made.
- In a folder that is not a repository, or has no commit, it comes back as a patch file beside the folder,
  `FOLDER.reet-vm-NAME.patch`.

What comes back is the branch the VM's copy of the folder has checked out, with its uncommitted changes, and the
[Git LFS](https://git-lfs.com) files it added. Work the VM has anywhere else in that repository is not in it: another
branch, another worktree, a repository inside the folder. When there is some, the bring refuses and names it, and the
VM stays: check it out or push it there, then end the session again. A folder that shares its objects with another
repository (`git clone --shared` or `--reference`) is refused before it is copied: run `git repack -ad` in it and remove
`.git/objects/info/alternates` first.

Either way a **Changes ready** item appears under **Waiting for you** on Home, in the bell, and on the project's
page, with:

- **Merge**: merges the branch into the branch the folder has checked out. It refuses, with a sentence and the folder
  exactly as it was, when you have uncommitted changes to the same files or the merge conflicts. Files from the VM
  such as `.gitattributes` never steer git while merging.
- **Keep branch** (**Keep patch** for a patch): leaves it there and clears the item.
- **Discard**: deletes the branch or the patch.

**Destroy…** on Machines and **Remove from reet** on the project do the same bring first for a copied VM, and refuse,
with the reason and what to fix, when the work cannot come back (`reet could not bring the work back to FOLDER: REASON.
Fix that, then try again.`). A VM whose work could not be read is kept; start it again on Machines to look at it. See
[a VM that is kept](#a-vm-that-is-kept).

If the work still cannot come back, for example because the VM never writes it, the refusal comes with a second
choice: **Destroy and lose its work** on Machines, or **Remove and lose its work** on the project. It asks once more,
naming the folder the work did not reach, and then destroys the VM with that work in it. reet offers it only once a
bring has been tried and failed, and never while a session runs on the VM.

While a copy is away in a VM, the project it was copied from stays where it is: **Remove from reet** and moving the
project to another machine or folder are refused (`PROJECT has a copy in a reet microVM. End its session first, so
reet brings the work back here.`) until the copy's work has come back.

A VM whose work came back and that could not be destroyed is not started again from the web: what was done there next
would have nowhere to go. Destroy it on Machines, and start another from the work that came back.

Removing the machine itself, or revoking it, takes its VMs with it. While one holds a copy's work, reet refuses and
names the VM and the folder: destroy the VM first, so its work comes back, or choose **Remove and lose its work**.

A merge is undone by git itself when git fails on its own. If reet has to stop git because it took too long, the
folder may be part-merged, and the sentence says so: look at `git status` there.

## From Claude

Claude can start an agent session in a VM the way the web does, over MCP and from a machine's command line:

- **MCP `reet_start_agent_session`** (management scope, writer account) takes the machine, the agent and a prompt, and
  optionally `project` or `folder`, `where` (`vm` or `machine`) and `from` (`github` or `folder`). With neither `where`
  nor `from` it starts in a VM, with the code from GitHub when the project has a remote, and is refused with the
  reason when the machine cannot run one; `where: "machine"` starts on the machine itself. It
  answers at once with `state: starting`; ask again with the same `request_id` to read it as `started` (with the
  session's link) or `failed`, with a sentence. The same id never makes a second VM: reet keeps it once the start is
  accepted, so if reet restarts while the start runs, asking again with it, with or without `confirm`, says so and
  starts nothing. Look for the session under Sessions, or ask again with a new `request_id`. A model or effort left out
  is the person's starred default for that agent, and the answer's `applied` says what was filled in. Gaffer's own tool
  of the same name is this one; when Gaffer sends no `request_id`, the same call again in the same turn answers the
  start it already made (`already_started`).
- **`reet_start_outcome`** takes `each_in_vm`: omitted, each pipeline gets a VM when the project has a GitHub remote,
  the machine can run VMs and there is room for all of them. `true` refuses when it cannot, and `false` is refused on a
  VM-only machine. Added pipelines follow their outcome. Factory outcomes always take the code from GitHub.
  A project set to [Only in a microVM](projects.md#only-in-a-microvm) is treated as one on a VM-only machine is, by both
  tools: `where: "machine"` and `each_in_vm: false` are refused, and so is a start that cannot have a VM.
- **`reet agent session start`**, run on a machine:

  ```sh
  reet agent session start --project NAME|--folder PATH|--repo OWNER/NAME --agent A [--prompt P] [--on-machine] [--from github|folder]
  ```

  It starts in a VM unless `--on-machine` is given. When it cannot, nothing starts: it says why and that
  `--on-machine` starts on the machine itself. A `--folder` must be a saved
  project unless `--on-machine`. The command waits for the start and repeats the same request until it has started
  or failed.

  `reet agent session list` shows the sessions running on the machine and in its VMs, and `reet agent session end ID`
  ends one, by its id or the start of it shown in the list. A worktree with changes is kept, as when a session is
  ended in the web.

Starting a terminal in a VM is for the web only, not MCP or the command.

## A terminal in a reet microVM

A shell can run in a reet microVM instead of on the machine. **New terminal** on the workspace, **New terminal** on
Home, a desk's **New shell** and **Split on another machine** all offer **In a reet microVM** and **On the machine**.

- With a project or a folder, the VM holds its code, from **Latest from GitHub** or **Copy my folder** as above, and
  the VM is chosen first.
- A shell in the machine's home folder gets an **empty** VM, with **On the machine** chosen first, since a
  home-folder shell is often for work on the machine itself, such as `reet agent vm prepare`.

**New terminal** opens the terminal's page at once, which shows the VM, the code and the shell as they come. You can
leave it or close the browser: reet's server makes the VM and opens the shell. See
[A plain terminal](start-agent-session.md#a-plain-terminal). A desk's shell has no such page, so keep the desk open
until its VM is there.

In a fenced VM the shell inherits the proxy and certificate settings. A tool you start by hand must support the
HTTP proxy. If it reports `EAI_AGAIN`, run
`test "$HTTPS_PROXY" = http://127.0.0.1:3128 && echo proxy-present` in that shell.
A fenced VM has no network device for direct DNS lookups. On the host, check `reet agent vm status` and
`reet agent vm allow list`. Open a new terminal after updating the guest. The shell receives the project's variables
but does not inherit the machine's agent sign-ins.

What ends the VM is the same as for an agent: when no session or terminal uses it, reet destroys it, or brings a
copy's work back first and keeps it if that fails. An empty VM holds nothing to bring back and is simply removed when
nothing uses it.

## A VM ends when its work is done

reet looks at its VMs every five minutes. One that nothing has used for two looks is destroyed, disk and all: no
session or terminal runs on it, no pipeline works in it and no start is on its way to it. **Commits that were not
pushed and changes that were not committed go with it**, and it cannot be undone, so push what you want to keep before
the last session ends. Ending a session on a VM says so first. A VM that reet made for a start, and one you started
again yourself, is given 30 minutes for a session to begin: one whose start failed goes soon after that, and until then
**Try again** and **Change the setup** start in it. Where the machine did not say in time what became of it, a session may have begun all
the same, and the VM then stays as long as that session does.

These are not destroyed that way:

- **A copied folder's VM.** Its work is [brought back](#work-that-comes-back) first, and the VM is kept if that fails.
- **A Factory pipeline that stopped and can still be tried again.** After 30 minutes its VM is shut down and its disk
  kept, so **Try again** finds the code as it was. That goes for one you stopped while its VM was being made as well. The
  VM goes when the outcome is put away, or when the clean-up below finds that nothing has used it for 7 days. Where no
  agent had started in it, **Try again** then makes another.
- **A project you pressed Keep on**, and a VM made by hand. Those are yours to destroy.

Under this rule is a [scheduled clean-up](machine-maintenance.md#microvms), which destroys what was left behind and has
not been used for 7 days, a stopped pipeline's VM included.

## A VM that is kept

A kept VM is shut down with its disk, so it stops using the machine's memory and one of its VM places. On **Machines**
its row says **kept**, with the disk's size and the reason, and has two buttons:

- **Start it again** boots it from its disk, with the same name and the sign-ins the machine hands every VM. Its
  project and its clone are as they were, so the work can be pushed. It counts towards the machine's limit again.
- **Destroy…** deletes the disk and the work on it.

Starting a session on a kept VM starts it again too: **Continue** on a session that ran there, a backlog item for
its project, a session Gaffer starts, or a run of projects with one in the VM. reet boots the VM, waits for it, then
starts the session; if the machine cannot start it, the page says why and nothing is started (a run's member says
the machine is unavailable, or that its project's variables are the reason).

`reet agent vm start NAME`, run on the machine, starts one again too. A machine that is locked, has VMs off or runs
a reet from before this starts none from the web, and the page says why. Nor does one whose reet is too old to give a VM
its [project's variables](#a-projects-own-variables): update it, or
[remove them for as long as you need the work in the VM](#a-projects-own-variables).

A VM you shut down yourself with `reet agent vm stop NAME`, or that stopped when its machine restarted, is not said
to be kept. Its row says **not answering** after about five minutes and offers **Start it again** all the same.

A VM that a start made and never finished with, as when reet itself was restarted in the middle of it, is destroyed
after about an hour. VMs made on the machine with `reet agent vm start` are never removed that way. **Remove from reet**
on a project that was cloned in a VM leaves the VM where it is, and says so: destroy it on Machines.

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
says it is set to VM only. Its card on **Machines** says so too. A project with no repository on GitHub can start
there by **Copy my folder**.

`reet agent vm only off` lets agents start on the machine again. Turning VMs off leaves VM only as it is, so the
machine then starts no agent until VMs are on again. `reet agent vm status` shows the setting.

VM only keeps agents contained. It is not a wall against the controller, which is trusted with the machine and can
still open a shell there; `reet agent lock` is what stops the controller.

## Factory outcomes

**New Factory outcome** offers **Runs: In a reet microVM / On the machine** under **Advanced settings** once the project
(or a repository from GitHub) is on a machine that can host VMs, and it is in a microVM unless you choose otherwise. Each
pipeline then gets a VM of its own, made when its first stage starts and kept for its later stages, so pipelines do not
share a disk or an installed tool. The Factory [shows each step](factory.md#while-a-pipeline-starts) while a VM is made.
reet makes one at a time, so other pipelines wait for their turn. A plan with more pipelines than the machine has free places is refused at approval,
and so is one with a merge stage when the machine hands its VMs no `GH_TOKEN`. A pipeline's VM is kept while the
pipeline is at work, then destroyed by [the rule above](#a-vm-ends-when-its-work-is-done), with anything in its clone that is not on GitHub.
Outcomes started from a work order or a template on the web run on the machine, unless the project is set to
[Only in a microVM](projects.md#only-in-a-microvm). Over MCP `each_in_vm` decides, as [said above](#from-claude).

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
is running, and any key a service refused the last time it was sent there.

An opened connection's refusal is JSON with the line as its `message`, so `gh` and agents show it; git gets the line as
text. The log names each host a VM connects to when the connection opens, and lists a repeated refusal once a minute.

| Step | Command |
| --- | --- |
| Fence the machine's VMs | `reet agent vm fence on` |
| Stop fencing them | `reet agent vm fence off` |
| Allow a host | `reet agent vm allow add HOST` |
| Stop allowing one | `reet agent vm allow remove HOST` |
| See the allowed hosts | `reet agent vm allow list` |
| Change how many hosts a project may add (projects cannot add any yet) | `reet agent vm allow --project-cap N` |
| Send a sign-in only to some hosts | `reet agent vm signin set NAME --to HOST` (repeat `--to`; `HOST/PATH` for one path and what is beneath it) |
| Hand a sign-in as it is, with no stand-in | `reet agent vm signin set NAME --plain` |
| Start one kept VM unfenced, once | `reet agent vm start NAME --unfenced-once` |

`ANTHROPIC_API_KEY` and `CLAUDE_CODE_OAUTH_TOKEN` go to `api.anthropic.com`, and `GH_TOKEN` to `github.com`, `api.github.com` and
`uploads.github.com`, and `OPENAI_API_KEY` to `api.openai.com`. The keys OpenCode uses (above) go to
their own provider. `ANTHROPIC_CUSTOM_HEADERS` is handed plain. Any other sign-in needs a route or `--plain` before
`fence on` will go ahead. A newly fenced machine allows the hosts Claude Code, GitHub, the usual package registries
and Ubuntu's apt archive need, GitHub's release downloads and Git LFS files among them. A machine fenced before those
two were in the list keeps the list it has: add `release-assets.githubusercontent.com`,
`github-cloud.githubusercontent.com` and `github-cloud.s3.amazonaws.com` with `allow add`. `sudo` keeps the proxy settings, and apt uses the proxy, so `sudo apt-get install`
works in a fenced VM.

A kept VM is handed the same stand-in keys each time it starts, so a login it saved (`gh auth login`, a git credential
store) still works after a restart, and after you change the real key. A fenced VM that is running takes a new value
from its next request, unless you also changed where the key goes: that takes effect at its next start. When GitHub refuses this machine's `gh` sign-in, reet asks `gh` for the one it has now. The stand-ins are kept in the VM's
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
`reet agent vm limits --vms N --cpus N --memory-mib N --disk-gib N` changes them, for VMs started from then on, up to
the CPUs and memory the machine has.

**Change limits** on the machine's card under **Machines** does the same from the browser. reet sends what you changed
to the machine, which checks it and saves it, or says why not. It needs terminal access and VMs on, and the machine
unlocked. VMs that are running keep what they have. Every start in a VM says how many run there now, and warns when
the machine has no place for another. A machine running a reet from before this shows neither.

A machine makes and ends one VM at a time, so a start that finds it busy waits up to three minutes for its turn. No VM is
started while the machine has less than about 5 % of its memory available or its programs are often held up waiting for
memory, and no new VM or template is made with less than 5 GiB, or 5 % of a small disk, free. If the disk fills up all
the same, the VMs on it are paused and `reet agent vm status` says so: free some space and stop, then start, each one.

## Turn it off

`reet agent vm off` stops new VMs. VMs that are running keep running: `reet agent vm stop NAME` shuts one down and
keeps its disk, and `reet agent vm destroy NAME --confirm` deletes it.
