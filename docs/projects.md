# Projects

A **project** is one folder on one machine, kept in the project rail on Home. Choosing a card puts it
in Home's launch bar with its own defaults ([Start an agent session](start-agent-session.md#on-home-the-launch-bar));
a session started there is listed under the project in In flight. A project can carry an optional **starter prompt**,
a default agent, model and effort, whether its sessions open on **Ask me** or **YOLO**, a default base branch, whether each session gets its own worktree, and a
rail **colour** (blank, red, amber, green, blue or violet) that marks it in the rail and, by default,
the sessions started in it.
There is no separate Projects page: `/projects` and `/projects/<id>` go to Home.

The rail is `web/src/lib/home/ProjectRail.svelte`, the Add and Edit dialog `AddProjectDialog.svelte`
with `FolderBrowser.svelte` (how a machine lists its folders is in [Folder browse](folder-browse.md))
and `AddFromGitHub.svelte` (with `web/src/lib/githubRepo.ts`), the Worktrees list
`ProjectWorktrees.svelte`. The controller code is `internal/api/folder_projects.go`,
`internal/api/folder_projects_github.go` for a project from GitHub,
`internal/store/store_folder_projects.go` and, for the move from saved Projects,
`internal/store/store_projects_migrate.go`. The design is in
[the agents home spec](https://github.com/eyupio/reet.sh/blob/main/docs/superpowers/specs/2026-10-26-agents-home-design.md) ("Project registry",
"Migration"); the multi-repository Projects it replaces are in
the Projects spec (removed in the docs tidy-up; see git history before bd9e56c).

A started session means only that the machine started the program in tmux in that folder. It does
not show that the agent is signed in, understands the prompt or is making progress.

## Who sees it

Only an account in accounts mode with a write role sees the rail. Viewers, API and MCP tokens,
single-token and open modes get Home with the fleet strip alone, and the routes refuse them:

| Who | Status and code | Sentence |
| --- | --- | --- |
| An instance without accounts, or any request carrying a token | 403 `accounts_required` | "Using projects needs an account signed in through the browser." |
| Accounts mode, no signed-in session and no token | 401 `signed_out` | "Sign in to use projects." |
| Viewer | 403 `read_only` | "This account is read-only, so it can't use projects." |
| A change from another address | 403 `origin_refused` | "That request didn't come from this reet's own address." |

Every reply is `Cache-Control: no-store`. `projects` stays a reserved hosted username.

## Limits

| What | Limit |
| --- | --- |
| Projects per account | 100 (409 `project_limit`, "You have 100 projects, the most reet keeps. Remove one first.") |
| A machine and folder | once per account (409 `project_exists`, "studio already has a project for that folder.") |
| Name | 1 to 80 characters, plain text, unique per account ignoring case (409 `name_taken`); blank gives the folder's name, with ` (2)`, ` (3)`… on a clash |
| Folder | an absolute path of at most 4,096 bytes, saved cleaned |
| Base branch | blank or a valid git branch name of at most 255 bytes |
| Worktree for each session | `inherit` (the account default), `yes` or `no` |
| Where agents may work | blank (anywhere), `worktree` or `vm`, only on a git repository (422 `invalid_isolation`, `isolation_needs_git`), and not `vm` for a project that is itself on a microVM (422 `isolation_in_vm`): see [Keep agents out of the project's folder](#keep-agents-out-of-the-projects-folder) |
| No YOLO in this project | on or off (`noYolo`), for any project. On, the project's sessions cannot open on YOLO by default: turning it on clears that default, and a save that asks for both is 422 `yolo_conflict`. See [No YOLO in this project](#no-yolo-in-this-project) |
| Latest code from GitHub | `inherit` (the account default), `yes` or `no`; carried to the machine as GitHub's own branch, `origin/<base>`, when the base is named |
| Colour | blank, or `red`, `amber`, `green`, `blue` or `violet` (422 `invalid_colour`) |
| Starter prompt | the opening-prompt rules: at most 8,000 bytes, valid text, no control characters but line breaks, not starting with `-`; for Claude Code and Codex at least two words |
| Writes | 30 a minute per account (429 `project_rate_limited`) |
| Body | 64 KiB (413 `too_large`); exactly one JSON object with no unknown fields (400 `invalid_request`) |

A saved starter prompt that today's rules refuse (one carried over from a saved Project) does not
block other edits: its shape is checked again only when it changes. The two-words rule depends on
the agent too, so it is checked again when the prompt **or** the default agent changes ("Write the
starter prompt as at least two words.").

## Keep agents out of the project's folder

**Where agents may work**, in a saved repository's edit form, is **Anywhere, the project's folder included**, **Only in
a worktree or a microVM** (`isolation: "worktree"`) or **Only in a microVM** (`isolation: "vm"`). With the second, the
server refuses an agent that would work in the project's own folder or one inside it, on every way of starting: a session,
a queued task, Gaffer, MCP, Factory and a start in several projects. The third is [below](#only-in-a-microvm). The refusal is 409 `isolation_required`, names the project and says what to do, and nothing is
sent to the machine.

- Continuing an earlier session, or reconnecting a chat that stopped, is refused when it worked in the project's folder.
  One that worked in a worktree or a microVM continues.
- An agent already running carries on, also when you switch it between its chat and its own terminal or its machine
  restarts and brings it back. A terminal you open yourself is not an agent, and a start already made is still
  answered when its reply was lost.
- A project added to a session beside another needs a worktree there too.
- When reet cannot read the setting, it starts nothing (409 `isolation_unread`).

A worktree is a separate copy of the code, not a security boundary: the agent runs as the same user and can reach
the rest of the machine. The rule goes by the folder a start names. A link to the project's folder under another path is not
recognised, nor is the same path in other capitals on a Mac. An agent given no folder starts in the machine's home: that
is recognised for a project saved at `/home/<name>`, `/Users/<name>` or `/root`, not for a home kept elsewhere.

### Only in a microVM

With **Only in a microVM** no agent starts on the machine itself, in a worktree or not. A start that can have a
[reet microVM](reet-microvms.md) gets one, and one that cannot is refused with the reason: it never falls back to the
machine. The form says so when the machine cannot run microVMs now, and still saves.

- Every outcome in the project puts each pipeline in a microVM of its own, whoever asks and however: New Factory outcome,
  a template, a work order, a GitHub issue or MCP. That needs the project on GitHub, and room for every pipeline.
- An outcome that already works on the machine finishes the agent at work. Its next stage is refused and the worktree
  is kept. Turn the setting off to finish it there, or start a new outcome. It takes no added pipelines.
- An earlier session that worked on the machine, in a worktree or not, cannot be continued.
- A start in several projects puts each of them in a microVM of its own when one of them has this setting. If any of them
  cannot have one, nothing starts and the reason is shown.
- The setting covers the saved folder and the worktrees reet made from it. A separate copy of the same repository on the
  machine is not covered, nor is an agent someone starts by hand in a terminal. A worktree reet has no record of
  making is refused when it has the name of the project's folder.

## No YOLO in this project

Tick **No YOLO in this project** in a project's form (`noYolo: true`) and no agent starts there on reet's YOLO, is put on
it, or is started again on it. It is for any project, a git repository or not. The server refuses it on every way of
starting: a session, a queued task, Factory and a start in several projects, which is then refused as a whole. The refusal
names the project (409 `project_no_yolo` for a session), and nothing is sent to the machine. **Ask me** is always
available. The page turns the YOLO choice off with the reason where it knows the project; elsewhere the server's reason
is shown.

It covers the saved folder and those inside it, the worktrees reet made from it, and the [reet
microVMs](reet-microvms.md) made from it. It also covers a session in another project that is given this folder as well.

**Work already on YOLO** when you turn it on:

- A chat on YOLO carries on, and can take more messages, until it stops. Choose **Ask me** in the chat to change it now.
  An agent on YOLO in its own terminal carries on until it ends.
- A chat that stopped is not reconnected on YOLO. **Continue on Ask me** carries its conversation on in a new session.
- When reet restarts on the machine and brings such a chat back, the chat is put on **Ask me** before your next message
  is sent, and a notice in it says why.
- Switching such a session between its chat and the agent's own terminal is refused, because that starts the agent again.
- In Factory the agent at work finishes, and the next stage is refused: see [YOLO](factory.md#yolo).

When reet cannot read this setting, or **Allow YOLO** in Settings, it starts or changes nothing on YOLO (409
`project_no_yolo_unread`): try again.

**What it does not cover:**

- Codex's own **Let Codex decide** mode, and **Allow this command/file for this session** on an approval card.
- An agent you start by hand in a terminal, with whatever flags you type.
- A separate copy of the repository, made by hand or on another machine: save it as a project and
  turn it on there too.
- A link to the folder under another path, the same path in other capitals on a Mac, and an agent started in a folder
  above the project.
- Once you remove the project from reet, nothing holds its rule any more. A microVM made from it is not covered either,
  even if you add the folder again.
- After you move the project to another folder, an older worktree is still covered only if one of its sessions was started
  for the project.

**In a microVM** the rule is that of the project the VM was made from, not of another project of the same repository. A VM
made by typing a repository's name follows a project of that repository on the same machine, once reet knows which
repository the project is. A repository you clone later into a microVM that exists already is looked up the same way,
but only as an agent starts on YOLO, not before the clone, and only while its project in that microVM is saved in reet.

## A project's variables

Save a project's tokens and passwords once, and the agents and terminals reet opens for it find them in their environment.
The values are kept on the project's own machine. The controller passes a value on as you save it and keeps only its name,
its sites and its date, so reet can never show it again.

To add one:

1. On Home or in **Manage projects**, open the saved project's menu, choose **Edit**, then expand **Variables**.
   For a microVM, edit the original project on its host.
2. Choose **Add**. Type a name such as `API_TOKEN` and paste the value, which is one line.
3. Under **Only these sites**, give the hosts it may be sent to, one on a line, up to four. Tick **Real value** instead for
   something that is not sent to a website as a sign-in, such as a database password. A token that goes in a header other
   than `Authorization` or `X-Api-Key`, or in the address, needs `api.example.com?header=X-Token` or
   `api.example.com?query=key`.
4. Choose **Save variable**. The machine has to be connected and unlocked.

Save each variable separately. You can close the editor without pressing **Save changes**. Start a fresh session
to use the value. In Bash, pass the header through standard input to keep it out of the command's arguments.
Use your own endpoint and keep shell tracing off.

```bash
set +x
printf 'Authorization: Bearer %s\n' "$API_TOKEN" | curl -q --header @- https://api.example.com
```

Sites limit a variable **only in a [fenced microVM](reet-microvms.md#fenced-vms)**. There the agent holds a stand-in, and the
machine puts the real value in on the way to those sites. Everywhere else the session holds the real value and can send it
anywhere. With **Real value** a fenced microVM holds it too, and can send it to any site that it may reach.

`reet agent vm status`, run on the machine, says whether its microVMs start fenced. `reet agent vm fence on` turns that on
for all of them, whatever their project. Each then reaches only the [sites the machine
allows](reet-microvms.md#fenced-vms) and those of its project's variables, and holds stand-ins for its sign-ins, except any
that you hand over as they are. Those that run stay unfenced until they stop.

A project may have 16 variables. Some names are refused, such as `PATH`, and `GH_TOKEN` or `ANTHROPIC_API_KEY`, which an
agent or GitHub signs in with. Only the account that owns the project can add, replace or remove them, in a signed-in
browser.

### Which sessions get them

- **A session started for the project** in its folder, in a folder inside it, or in a worktree reet made from it.
- **A session started by folder alone** gets those of the project that folder is in, the nearest where projects are nested.
- **A session in a microVM** gets those of the project the microVM was made from:
  [which project that is](reet-microvms.md#a-projects-own-variables).
- **However it was started.** You, a queued task, Factory, Gaffer and an MCP connection that may start agents all count.
- **Extra folders** given to a session bring none of their own variables.
- **A folder reached through a link** counts as the path that was named, not as the one that the link leads to.
- **When reet is not certain** which project a session belongs to, it gives none. An agent you start yourself outside reet
  gets none either.

**Start an agent** says what reet will ask the machine to give, for example **Gets 2 variables from Example** with their
names, or **Gets no project variables**, with the reason where reet knows it. It says nothing where it finds no variables for
the start, and says so if it could not look. **New terminal** does not say.

Only a microVM knows what it was handed. So for one that runs, **Start an agent** also says which variables it may not have
yet, and for any that may hold removed or replaced ones it says that, also where there is nothing else to say.

Afterwards the session's details say what it was **Started with**, by name, also when the project has changed since. While it
runs in a microVM that may hold removed or replaced variables, they say that too. What it started with is missing where reet
has no certain record, as for a session from before this, or one whose switch between chat and terminal failed part-way.

If a variable cannot be given, the session does not start and the reason names it.

A chat that the machine brings back by itself, after reet or the machine restarts, gets the variables that it had by name.
One added since reaches it only once you choose **Reconnect**, and where one was removed the chat does not start until you do.

### Replace or remove one

**Replace** asks for the value again, also when you change only its sites. **Remove** deletes it from the machine. A machine
that is away deletes it when it connects, and until then the variable says **Being removed**.

| Where the session runs | A new value is used | A removed one is gone |
| --- | --- | --- |
| On the machine | by sessions started from then on | from sessions started from then on; one that runs keeps it until it ends |
| In a fenced microVM, limited to sites | from the next request; if you changed its sites, its requests are refused until the microVM is next started | at once: its requests are refused |
| In any other microVM, or saved as a real value | at the microVM's next start | when the microVM stops; until then new sessions in it have it too |

**Variables** lists the sessions and microVMs that reet knows may still hold an old value. End each session, and stop each
microVM. If the machine's answer to a replacement was lost, sessions that have the old value may not be listed.

**If a value has leaked, change it at its own service.** Removing it from reet does not cancel it. A cookie or token that the
site gave out in return for it goes on working too, until the site ends it.

Moving a project to another folder on the same machine keeps its variables. Moving it to another machine does not: enter
them again there. Removing the project deletes them from its machine, once reet reaches it. Sessions and microVMs that run
may keep its values. reet names them once, as you remove it, and no page lists them after that. **Start an agent** and the
session's details can still say that a microVM may hold removed or replaced variables, without naming them.

### On the machine itself

```sh
reet agent vars list
reet agent vars clear
```

Run them as the user the reet agent runs as. `list` prints each project's id with its variables' names and sites, never a
value. `clear` deletes every project's variables there, at once and without asking. reet still lists them, so a session for
such a project is refused until you save them again or remove them. Sessions that run keep what they have.

### What this does not protect

- **On the machine, projects are not kept apart.** An agent there runs as the same user as reet, so it can read other
  projects' variables too. Only microVMs keep them apart.
- **The values are not encrypted on the machine's disk.** They are in files that only that user can read. A backup of the
  disk has them too.
- **An agent can do whatever the token allows**, on the sites you gave. Give it a token that can do little.
- **A site can show the value.** If its answer has the value in its body, an agent in a fenced microVM then has it, and may
  repeat it in the chat, which the controller stores.
- **Chats hide values, as a guard against accidents only.** One under 8 characters is not hidden, nor one that is encoded,
  shortened, or typed by you into the chat. What a terminal prints is not hidden.
  [SECURITY.md](https://github.com/eyupio/reet.sh/blob/main/SECURITY.md) has the full list.
- **Names and sites are not secret.** Each change is in Activity with both, which API tokens and every MCP connection
  can read, and so can an export.
- **A controller that has been taken over** sees each value typed from then on.
    - It can start agents that use the values a machine has, and open a terminal there and read the files they are in.
    - It cannot send a value that is limited to sites to a new site from a fenced microVM. It can open a new site to one, by
      adding a variable for that site, and a **Real value** in the microVM could then be sent to it.
    - `reet agent lock`, run on the machine, stops it starting any more of that: the machine refuses new sessions, terminals,
      microVMs and changes to variables from its controller. It does not stop what the controller left running there. That
      can still read the files, and can run `reet agent unlock`. `reet agent lock --end-sessions` also ends every session
      and shuts down every microVM that reet runs there.

## The rail

On a desktop the project list is Home's own left column. The primary tabs (Home, Sessions, Factory, Desks,
Machines, Skills and More) live in the top bar on every signed-in page, as they do on the session screen; they are not
part of this panel. The rail starts at 301 px and its separator can widen it to 460 px (240 px minimum), and
that width is remembered in this browser (`reet.rail.width`). The **Projects** heading carries the fold:
folded, the rail becomes a 56 px strip with **Open the project rail** (marked with a dot, and named,
when a migration note or folders are waiting), **Add**, then one button per project in the rail's own order, with a line
between groups. A button shows two letters of the name ("reet.sh (2)" is R2), tinted with the project's colour, and a dot
while something runs in it; its spoken name and tooltip say the machine, branch, state and worktrees in full. Open the project rail shows the full rail over the page as a 301 px panel starting where the strip is
on screen, with every card menu, note and prompt and a Close button; while it is open the toggle is named
"Close the project rail", Tab stays inside the panel, and Escape, Close, the toggle or a press outside closes it
and gives focus back to the toggle. From 1100 to 1239 px the rail is always the strip. On a tablet or phone it
is on the Sessions screen, under the session groups (PR H). A card's menu (its button, or a right-click on
the card) sets the project's colour; the colour is saved on the project and follows the person to every
browser.

Each compact card starts with a repository diamond (or a folder icon for a plain folder) in the project's colour, and the
name. Under the name come its state and the worktrees in use, when there is something to say, then the machine and the base
branch (mono) when one is set. A project added From GitHub
adds one more line, where it came from (`owner/name`, "Cloned from github.com/owner/name" on hover), and its
spoken name says "from GitHub owner/name"; the Sessions screen's desktop list and Manage projects show it beside the
machine. A repository added as a folder shows the GitHub repository it pushes to the same way ("Pushes to
github.com/owner/name" on hover, "on GitHub owner/name" when read aloud): the controller asks its machine for the
folder's `origin` when it is added or moved and again once a day (only an `origin` on github.com counts; a machine
that cannot be asked is asked again later). Picking that repository with **A repository from GitHub…** then starts in
your folder rather than cloning it again. Everything is still a project: a folder on one of your machines, whether reet
cloned it or not. The state is
"N running" (its own running and starting sessions, by each session's project id), "machine offline"
when its machine is known not to be reporting, else "idle", which the card's spoken name says and the card leaves out. Worktrees in use are the distinct
worktrees its live sessions are working in; the session listing has no record of removed worktrees,
so a finished session's worktree is never counted, and nothing shows at 0. The fleet cards show the
same figure per machine ("no worktrees in use" included).

Choosing a card narrows Home's board to that project. Its **+** and **New session here** in its menu
open the Start an agent dialog with that project's machine, folder and defaults already chosen; the
start carries the project's id, so the session is listed under it. A project's YOLO default is still
confirmed before each start. Each card's menu (its button shows
on hover or keyboard focus with a mouse, always on touch; arrow keys move, Escape closes): **New
session here**, **Edit**, **Worktrees**, **Move up**, **Move down** and **Remove from reet**. A
machine's own **+** on Home asks which project on that machine to start, or offers a terminal session.

- **Add** offers two ways in, **Folder on a machine** (the default) and **From GitHub** (below). A
  folder opens the folder browser on the first machine that can browse; a machine that cannot (it is
  offline, runs an older reet, or has browsing switched off) still takes a typed path, checked again
  at launch. Success: "Sorted. reet added." in Home's status line.
- **Edit** reads the project again with its starter prompt and sends only what changed, naming the
  version it read. Success: "Sorted. reet saved." When someone else saved first, the dialog says
  "Someone changed this project. Reload it, then try again.", locks the fields and offers **Load the
  latest version**: the latest version fills the fields, the person's own changes are listed under
  *Your changes*, and **Use my changes again** puts them back on top of it. Nothing is saved until
  **Save changes**, which names the latest version. The stale version is never sent again.
- **Worktrees** lists the worktrees reet has a record of for that folder: the ones its live sessions
  are in (with **Open the session**), and the ones old Project runs made in the same folder on the
  same machine, each with **Check and remove** (below). Nothing else is listed: reet never guesses.
- **Move up** and **Move down** send the whole order with the version of each project as read; a
  stale list is 409 `project_changed`, said as sent, and the list is read again.
- **Remove from reet** asks first ("Remove reet from reet?" — "It leaves the rail. Its sessions and
  any worktrees stay on studio, and the folder isn't touched."), then answers "Project removed. Its
  sessions and any worktrees stay on studio." Only the registry entry goes. For a project reet cloned
  from GitHub the same question can also delete the clone
  ([Removing a project from GitHub](#removing-a-project-from-github)); for every other project the
  folder is never touched and its machine is asked nothing.

**Select projects** in the rail heading's menu, or a long press on a card on touch, turns the cards
into checkboxes for **Start in several projects** (2 to 12 projects; the 56 px strip shows how many
are chosen). The launch bar then starts them as one run, each project from its own base branch (else
the account's default), with a status sheet that counts what started and offers Retry per member.
How it works is in [Start an agent session](start-agent-session.md#start-in-several-projects).

`/?project=<id>` marks that project's card and puts it in the launch bar. Jump finds
projects by name and opens that address.

## Adding from GitHub

**From GitHub** in the Add dialog adds a repository that is not on any machine yet. Write it as
`owner/name` or paste its `https://github.com/owner/name` link (a `.git` ending is fine), choose the
machine, and optionally a name; once the repository reads, the dialog says where it goes ("reet will
clone it to ~/reet/repos/owner/name on studio.") and **Clone and add** is offered. Only github.com is
taken: another host, `http`, a port, a sign-in in the link or an `owner/name/` with a trailing slash is
refused with "Write the repository as owner/name, or paste its github.com link."

The machine picker lists only machines that can clone. A machine needs, in plain terms:

- a current reet (one that reports it can clone from GitHub),
- git,
- the GitHub CLI (`gh`), signed in on that machine with `gh auth login`,
- terminal access on.

A sign-in held only in a `GH_TOKEN` environment variable, or in a custom gh config folder, is not seen
by reet on that machine: reet runs gh with a clean environment, so use `gh auth login`. When no
machine can clone, the dialog says "No machine here can clone from GitHub yet. It needs a current reet,
git and the GitHub CLI." and shows no form.

The machine clones the repository with its own gh sign-in into `~/reet/repos/<owner>/<name>` in its
user's home, and the controller saves an ordinary repository project for that folder, with the
repository's default branch as its base (blank for an empty repository, which has no branch yet) and
the name defaulting to the repository's. reet records where
it came from (`origin`, `owner/name`) and that reet cloned it (`cloned`). No GitHub credential reaches
the controller. A folder already there that is a clone of the same repository is used as it is; a
folder there that is anything else is refused and left alone.

A clone that the network fails, or that GitHub drops part way, is tried twice more, after 2 and then 5 seconds. One
that still fails ends with git's own reason: "Couldn't clone owner/name on studio. Git said: …".

A clone can take minutes (10 at most). While it runs the form gives way to "Cloning owner/name on
studio… You can close this; the project appears when it's done." with **Close**; closing does not stop
the clone. The page reads the clone every two seconds while Home (or the Sessions screen or Factory,
which hold the same rail) is open, with the dialog open or not; when it is done the project is added
and chosen in the rail, with "Sorted. name added." The clone being read is kept in memory for the
page's life only; a page opened later simply finds the project in its list. A failure is the
controller's sentence ("studio isn't signed in to GitHub. Run gh auth login there, then try again.",
"GitHub has no owner/name that studio's sign-in can read.", "studio refused to clone: terminal access
is off there, or git or the GitHub CLI is missing.", the folder holding something else, ten minutes running out) in the dialog's
status line with what was typed still there, or in Home's status line when the dialog was closed. When
the controller no longer knows the clone (it restarted mid-clone, or the clone ended more than ten
minutes ago), the same place says "reet lost track of cloning owner/name. Add it again; if the clone
finished, reet picks it up." and the project list is read again. While **Clone and add** waits for its
answer the dialog can't be closed (Close, Escape and a press outside wait), as while a folder project is
saved; once it answers, the cloning line and **Close** appear. A start refused at once (the machine offline or too old for this, five
clones already running for the account, the project limit, a name already used) says so in the
dialog. Asking again for the same repository on the same machine while it is still cloning joins that
clone.

A project reet cloned is not asked **Check where this starts** (below) when a session starts; what the
session started from is recorded on the session and in Activity, as for any session. Editing the project
to another machine or folder makes it an ordinary project of that folder: where it came from and that
reet cloned it are cleared.

What the clone does, and what it leaves:

- It is a full, normal clone, with tags fetched as in any clone, and its remote is always called
  `origin`.
- Git LFS files are left as pointer files in the clone's own folder; each session's worktree is checked
  out the usual way, under that machine's own git settings. Other content filters named in the
  person's own git settings still run during the clone.
- A machine clones one repository at a time; asking while it is busy says "studio is already cloning
  a repository. Try again when it finishes."
- A dropped connection or a controller restart ends a clone in progress. Adding the repository again
  picks up whatever finished: a complete clone already in `~/reet/repos/owner/name` is used as it is.
- A git setting that sends github.com over ssh (for example `url."git@github.com:".insteadOf
  "https://github.com/"`) stops the clone, because reet doesn't clone over ssh: "studio's git settings
  send github.com over ssh, which reet doesn't use for cloning. Clone owner/name there yourself and add
  the folder as a project."
- Removing the project leaves `~/reet/repos/owner/name` on the machine unless you tick the box that
  deletes it ([Removing a project from GitHub](#removing-a-project-from-github)).
- A clone cut off part-way (the connector stopped, the machine lost power) leaves a hidden folder
  `~/reet/repos/owner/.name.cloning-…`. The next time that repository is cloned, reet removes it only
  when it can tell the folder is that repository's: it is more than 15 minutes old and either holds no
  git data yet or its own git settings name that repository. Anything else, including a folder git had
  started but not yet given an origin, is left for you to remove; nothing else there is removed.

### Choosing from the machine's repositories

Once a machine is chosen, the Repository field lists the repositories that machine's GitHub sign-in reaches:
its own, its organizations' and those shared with it, the 200 most recently pushed, newest first ("Reading
studio's repositories from GitHub…" while the machine asks). Typing filters the list; the arrow keys and Enter, a
click or a tap choose one; Escape closes the list and leaves the dialog open. Each repository shows whether it is
private and when it was last pushed to. The list is only a shortcut: anything typed as `owner/name` or a github.com
link is taken the same way, including a repository older than the 200 or a public one of someone else's.

The machine asks GitHub itself, with its own `gh` (`gh api user/repos`), so the list is exactly what that machine
could clone; only the names, the private mark and the push time reach the controller, and nothing is kept. The list is
read once each time the dialog shows a machine. When it can't be read the field says why, under it, and still takes a
typed repository: "studio isn't signed in to GitHub. Run gh auth login there, then try again.", "studio refused to list
repositories: terminal access is off there, or the GitHub CLI is missing.", "GitHub didn't answer studio in time. Try
again, or type one." A machine running an older reet keeps the plain field ("Update reet on studio to list its GitHub
repositories. You can still type one." from the API) and is never asked.

## Temporary projects

A repository picked with **A repository from GitHub…** in **Start an agent**, Home's launch bar or Factory's **New Factory outcome**
([Start an agent session](start-agent-session.md), [Gaffer](gaffer-ai.md#give-gaffer-an-outcome)) is cloned for that
start and saved as a **temporary** project: clone it, work in it, remove it. Its card says so ("acme/site · temporary")
and its spoken name ends in "temporary". A repository that is already a project on that machine is used as it is and
stays whatever it was.

The controller looks at temporary projects every five minutes and leaves one alone for its first 30 minutes, while the
start it was made for begins. After that it removes the project and deletes its clone once all of these hold:

- No session that has not stopped was started on it or runs in its folder, and no Factory outcome on it is unfinished.
  While something uses it nothing is asked and nothing is said.
- Its machine can be asked: connected, terminal access on, and a reet that can report on and delete a clone. Otherwise
  it is tried again later.
- The machine finds nothing in the clone that would be lost, the same check **Remove from reet** makes ([Removing a
  project from GitHub](#removing-a-project-from-github)): no worktree from it (remove the session that made it), no
  uncommitted or untracked files, no stash, no commit that is not on GitHub, nothing reet cannot check.

Before it looks, the clean-up asks the machine to fetch the repository's default branch from GitHub (with the machine's
`gh` sign-in, as a clone does; a machine without `gh` or on an older reet looks at the clone as it is). Only that one
branch moves, and when GitHub does not answer the look goes ahead on what the clone has, which only ever keeps it. This
is what lets a branch whose pull request was **squash-merged** go: its commits are on no branch of `origin` under their
own ids, but when every file the branch changed reads the same in the default branch, deleting the clone loses none of
its work. A file GitHub has changed again since, or a branch with anything not on GitHub, still keeps the clone. **Remove
from reet** makes the same content check on what the clone already has; it does not fetch.

When the machine says something would be lost, the project stays: its card reads "temporary, kept", and its menu says why,
in the same sentence the Remove dialog gives ("The clone on studio is kept: it holds work that isn't on GitHub."). Push the work, or
remove the session, and the next look removes it. Activity records each removal as `project-remove` with `temporary`,
`cloneDeleted` and `clonePath`, from the source `system`.

**Keep this project** in the card's menu makes a temporary project an ordinary one, which reet never removes; Activity
records `project-keep`. Moving a temporary project to another folder or machine (Edit) makes it ordinary too, as it
forgets where it came from. **Remove from reet** works on a temporary project as on any other.

## Removing a project from GitHub

**Remove from reet** on a project reet cloned asks the same question as for any project, and looks at
the clone while it asks. The dialog says "Checking the clone on studio…" until the machine answers
(15 seconds at most). **Remove from reet** works the whole time and never waits for that answer:
without the tick it removes the project from reet and leaves the folder alone.

When the machine says the clone holds nothing that would be lost, the dialog offers a tick, off every
time the dialog opens:

> Also delete ~/reet/repos/owner/name from studio
>
> Files git ignores there, such as .env or build output, are deleted too.

With the tick, the machine looks at the clone again, deletes the folder, and only then is the project
removed: "Project removed. ~/reet/repos/owner/name was deleted from studio." The dialog cannot be
closed while that is on its way (about a minute at most: the machine has 60 seconds, and the browser
waits up to 75). The owner's folder `~/reet/repos/owner` goes too
when that left it empty; `~/reet/repos` and everything above it are never touched.

What goes with the folder: everything in it. That includes files git ignores (`.env`, build output,
dependencies), files hidden by the clone's own exclude list, local tags and notes, and commits that
only the reflog still holds. None of those are looked at when reet decides whether the clone can go.

The tick is not offered, and one sentence says why, when any of these is true (first match):

| What the machine found | The dialog says |
| --- | --- |
| A session is running in the clone's own folder or below it (a plain terminal, a resumed conversation, a chat); the machine is not asked | The clone on studio is kept: 1 session is still open in it. End that session first. |
| The machine is offline, runs an older reet, is busy, or did not answer in time | The clone on studio is kept: studio can't be asked right now. |
| Terminal access is off on the machine | The clone on studio is kept: terminal access is off on studio. |
| Nothing is at `~/reet/repos/owner/name` (reet may have just deleted it), or the folders down to it are not plain folders of that user | reet finds no clone it can delete at ~/reet/repos/owner/name on studio. |
| reet can't vouch for the clone: its `origin` is another repository; pushes or fetches go somewhere other than that GitHub repository (a rewrite in the machine's git settings included); its fetch setting is not the default one, or another remote writes into origin's branches; or its `.git` is not its own | The clone on studio is kept: reet can't be sure the folder there is still a plain clone of owner/name. |
| reet's marker is not in the folder (you made the clone, or the marker was removed) | The clone on studio is kept: reet didn't make that folder. |
| A session still has a worktree from the clone, a finished one waiting for the clean-up included | The clone on studio is kept: 2 sessions still have worktrees from it. Remove those sessions first. |
| Uncommitted or untracked files, a stash, or a local branch (or a detached HEAD) with commits that are on no branch of `origin` | The clone on studio is kept: it holds work that isn't on GitHub. |
| Something reet cannot check: any submodule recorded in the repository, whether or not its folder is filled in; another repository inside the clone, in an ignored folder too; a folder inside it that holds another filesystem (a mount); files git was told not to look at; a rebase, a patch series or a merge under way; or git writing at that moment | The clone on studio is kept: it may hold work or files that aren't on GitHub. |

Open sessions are counted from reet's own record just before the machine is asked, when the dialog
opens and again at the delete. A session started in the instant between that last look and the delete
is not seen and can lose its folder.

A machine with terminal access off usually reads as "can't be asked right now", because the
controller does not ask it at all; the terminal access sentence is for a machine that answers and
refuses. Remove does not clear worktrees for you: remove their sessions (or wait for the
[scheduled clean-up](machine-maintenance.md#scheduled-clean-up)), then open the dialog again. A
`reet/...` branch that is fully pushed does not keep the clone, with or without a pull request.
What is on GitHub is read from what the clone last fetched, so a branch deleted on GitHub after a
merge can keep the clone until it is deleted locally too. A very large clone (tens of thousands of
tracked files, or one that takes more than ten seconds to walk) is kept as "can't be asked right now".

Between the dialog and the click the clone can change. The delete names exactly what the dialog was
shown, and the machine refuses when it differs: "The clone changed just now, so nothing was removed.
Check again." The project and the folder both stay, the dialog reads the clone again and the tick is
off. If the machine's answer never arrives, or something between the browser and reet answers
with an error of its own, reet does not guess: "reet couldn't confirm whether the
clone on studio was removed. Check again." The project stays and the dialog looks again. If the
folder did go, it then says reet finds no clone it can delete there, and **Remove from reet** without
the tick removes the project. Activity records the delete reet could not confirm ("Asked studio to
delete the clone at …; reet could not confirm it was deleted"), and a project reet cloned that is
removed without the tick reads "Removed project site; this removal did not delete its clone on
studio", which says nothing about whether the folder is still there.

reet never deletes a folder it did not clone. A project added by path, and a project from GitHub
whose folder was already there without reet's marker, get the ordinary confirmation: no tick, and no
request to the machine. The stored folder of a project is not trusted either: the controller asks
only about `~/reet/repos/owner/name` for the repository the project records, the machine checks that
against its own home folder, and no request from a browser can name a folder. Running git to look at
the clone runs no hook, filter or other program the clone's settings name.

If the project is removed and the clone kept, adding the same repository on the same machine uses
the folder again, and it is again a project reet cloned as long as the marker is there.

## Routes and shapes

All under `/api/v2`, with the access above; refusals are `{error, code, field?, message}` with one
plain sentence, and a field refusal names the field so the dialog can move focus there.

- `GET /folder-projects` → `{projects: [FolderProject], savedWaiting}` in rail order. No starter
  prompt, only `hasStarterPrompt`.
- `GET /folder-projects?legacy=<saved Project id>` → `{id}`, the folder project made from that saved
  Project's first folder still on the account. Unknown ids, another account's and removed ones are the
  same 404 `project_not_found`.
- `POST /folder-projects` with `{host, dir, isRepo?, name?, baseBranch?, worktreeDefault?, pullLatest?,
  defaultTool?, defaultModel?, defaultEffort?, defaultYolo?, noYolo?, starterPrompt?}` → 201 and an `ETag`. `host` is the
  machine's enrollment id. `defaultTool` accepts any agent reet can start (including Cline); a default model needs
  a default agent, and a default effort needs an agent whose preset takes one. `defaultYolo` is a boolean that
  preselects YOLO for sessions in the project; it does not bypass the account, machine, agent or confirmation
  checks. Every read returns it. `noYolo` keeps [YOLO out of the project](#no-yolo-in-this-project); a read leaves it
  out when it is off.
- `GET /folder-projects/{id}` → the project **with** `starterPrompt`, for the edit form, and its
  `ETag` (the version, quoted).
- `PATCH /folder-projects/{id}` with `If-Match` and any of the create fields: absent keeps, `""`
  clears; `{"note": ""}` clears the migration note (any other note is 422 `invalid_note`). A stale
  version is 409 `project_changed`. A change of `host` or `dir` clears `origin` and `cloned` in the
  same write.
- `DELETE /folder-projects/{id}` with `If-Match` → `{ok, message}`. With the body `{"deleteClone":
  true, "fingerprint": "…"}` (the fingerprint the clone read gave) the machine deletes the clone first and
  the answer is `{ok, cloneDeleted: true, message}`; the project stays on 422 `not_cloned` (reet did
  not clone it; nothing is sent), 422 `invalid_fingerprint`, 409 `clone_changed`, 409 `clone_kept`
  (with why) and 409 `clone_unconfirmed` (the answer was lost, or the delete may have begun). 500
  `clone_deleted_project_kept` means the clone went and the project could not be removed. No other
  field is accepted, so a request cannot name a folder.
- `GET /folder-projects/{id}/clone` → `{removable, worktrees, changed, stashes, unpushed, sentence,
  fingerprint?}` for a project reet cloned, as its machine sees the clone now: `sentence` is always
  there, `""` when `removable`; `fingerprint` is there only when `removable`. 404 `not_cloned` for any
  other project. It makes a machine run git, so it counts towards the write limit and, unlike the
  other reads, refuses a request a browser marks as coming from another site (403 `origin_refused`).
- `POST /folder-projects/reorder` with `{ids, versions}` naming every project once → the list.
- `POST /folder-projects/import-saved` with `{}` → the list plus `{created, skipped, message}`.
- `POST /folder-projects/from-github` with `{host, repo, name}` (`repo` as `owner/name` or its
  github.com link; `name` `""` for the repository's) → 202 `{cloneId, dir}`, or at once 422
  `invalid_repo`, 409 `repo_clone_unsupported`, 409 `machine_offline`, 429 `clone_limit` (five running
  per account), or the create's own refusals (`project_limit`, `name_taken`, `unknown_machine`).
- `GET /folder-projects/github-repos?host={agentId}` → `{repos: [{name, private, pushedAt}], more}`: what that
  machine's gh sign-in reaches, most recently pushed first, at most 200 (`pushedAt` in Unix seconds, 0 when GitHub
  gave none; `more` when GitHub had more). 422 `unknown_machine` for a missing, malformed or other account's machine;
  409 `repo_list_unsupported` (an older reet, gh missing or terminal access off), `not_signed_in`, `denied`, `busy` or
  `machine_offline`; 504 `timed_out` or `machine_timeout`; 502 `failed` or `machine_error`, each with a sentence. It
  makes a machine run gh, so it counts towards the write limit and refuses a request a browser marks as coming from
  another site (403 `origin_refused`).
- `POST /folder-projects/{id}/keep` with `{}` → the project, no longer temporary ([Temporary projects](#temporary-projects));
  404 `project_not_found` for none of the account's. It counts towards the write limit.
- `GET /folder-projects/clones/{id}` → `{state: "cloning"}`, `{state: "done", project}` or `{state:
  "failed", code, sentence}`; an unknown id, another account's, or one that ended more than 10 minutes
  ago is 404 `clone_not_found`.

A FolderProject is `{id, host, machine, onVm?, dir, name, isRepo, baseBranch, worktreeDefault, pullLatest, defaultTool,
defaultModel, defaultEffort, hasStarterPrompt, starterPrompt?, note, position, createdAt, updatedAt, version,
origin?, cloned?, temporary?, keptBecause?, remote?, noYolo?}`; `origin` (`owner/name`) and `cloned` are there only for a project added
from GitHub, `remote` (`owner/name`) only for a repository added by path whose machine reported an `origin` on github.com, `temporary` only for a temporary project, `onVm` only for a project on a reet microVM (Start an agent and
New Factory outcome leave it out of their project choices), and `keptBecause` only once reet has left one in place. A
`from-github` body may carry `temporary: true` (Home's launch bar and Factory send it; **Start an agent** has the server clone, by
[a start](terminal-launch.md#starts-the-server-carries)), `vm: true` (the machine makes
a reet microVM and the clone lands there; the project's `host` is then the microVM) and, with `vm`, `like` (the id of
a saved project: the machine and the repository are that project's own, and the microVM's project takes its base
branch and settings; 404 `project_not_found`, 422 `like_needs_vm`, 422 `no_github`).
`machine` is the machine's current name, `""` once it is no longer enrolled (the card says "machine
not enrolled"). A terminal create may carry `projectId`; the controller checks it belongs to the
account and to that machine (404 `project_not_found`, 422 `project_machine_mismatch`) and never
sends it to the machine.

## Where a session in a repository starts

A session started in a saved repository always works in a worktree of its own, cut from the project's
base branch. The account's default base branch applies where the browser sends it (a start that asks
for a worktree names it in the create, as it always has); the controller never fills it in, because
one branch name does not fit every repository. With no base named at all, the machine starts from the
branch the repository's remote calls its default.
A machine that is up to date fetches that branch from GitHub first and starts from **GitHub's
commit**, unless the branch on the machine has commits GitHub doesn't have, in which case it starts
from the local branch; when GitHub can't be reached it starts from the last known commit and nothing
in the checkout is changed ([Worktrees](terminal-worktrees.md#creating)). A machine running an older
reet is unchanged: it fetches nothing and starts where it always did.

The fetch uses that machine's own git credential helpers and its `gh` sign-in, for github.com only.
A private repository needs one of them to work there: a helper that already serves github.com, or
`gh auth login` done on that machine. A repository whose origin is an ssh URL is fetched over https
with `gh`, and not fetched at all when the machine has no `gh` — it then starts from its own branch,
with nothing said about GitHub. No credential ever reaches reet's controller.

When the two sides differ, every start you make in the browser — Home's launch bar, the **Start an
agent** dialog the rail's **+**, the machine cards, Machines and the Sessions screen open, and **Start**
on a backlog plan — says so and asks before it starts anything ("main on studio has commits GitHub doesn't have. This session starts
from the local main (abc1234)."), and the same sentence is kept with the session and shown on its
Overview under **Where it's working**. A check that can't be answered never holds a start up. Starts
nobody is choosing in a browser (a Factory outcome's launches) do not ask. See
[Start an agent session](start-agent-session.md#on-home-the-launch-bar).

## Session and profile fields

The session listing (`GET /api/v2/terminal/sessions`) carries, for every session, `tool`, `model`,
`effort` (the chosen thinking level, or `""`) and `projectId` (the folder project it was started in,
`null` otherwise), and never the prompt. A session that worked in a worktree also carries
`baseName`, `baseRelation` and `baseStart`: the branch it was cut from, how that branch stood against
GitHub's and the commit it started at, each left out when the machine reported none. The profile (`GET`/`PATCH /api/v2/profile`) carries
`defaultBaseBranch` (blank, the repository's own default, or a valid branch name),
`worktreesByDefault` (true unless changed): the account default a project's `inherit` means, and
`defaultTool`, `defaultModel`, `defaultEffort` for a session started outside a project. Model
favourites are per account under `/api/v2/profile/model-favourites`; see
[agent models](agent-models.md). **Add project** and **Project settings** write the project defaults
with the shared picker (agent including Cline, model and thinking) and the project's **Approvals**
choice (Ask me or YOLO), **Settings › Agents** writes each agent's default model and effort, the account defaults and the starred models, and Home's
launch bar and Start an agent read them. A project default of YOLO only preselects it; every launch is
confirmed and audited.

## Starter prompts

A starter prompt lives in the project record only: never in the audit, logs, browser storage or an
address. The list never carries it. The launch bar offers it as **Use the starter prompt** while
the prompt box is empty; reet never puts it in the box, or sends it, by itself.

## Moving saved Projects

Saved multi-repository Projects became folder projects when the controller first started with this
release, once and idempotently: one transaction per controller start, with a savepoint per account so
one account's failure is rolled back alone and tried again at the next start (the rail's import below
is its own transaction):

- Every distinct machine and cleaned folder across an account's saved Projects became one folder
  project, oldest Project first. The name is the folder's (a Project with one repository lends its own
  name when it is free); the member's own agent and model, else the Project's defaults (a member that
names its own agent but no model gets that agent's own default, an empty model, not the Project's
default model); `useWorktrees`
  became `yes` or `no`; the shared prompt became the starter prompt.
- A folder the person had already registered was left as it was. Where one folder belonged to several
  Projects with different prompts, the oldest Project's prompt was kept and the card shows a one-time
  note: "Moved from your saved Projects. The starter prompts of A, B weren't kept here; their old runs
  are in Activity." **Dismiss** clears it for good. "Shown once" means exactly this: the note stays on its card until
  the person dismisses it, and once cleared on the server it never comes back.
- Each Project wrote one `projects-migrated` event naming the folder projects made, never the prompt.
- An account with the most projects reet keeps was left with the rest waiting. The rail then says
  "N folders from your saved Projects aren't in the rail yet." with **Add the waiting folders (N)**;
  nothing comes in by itself, not even after a remove. (The wording holds whether or not there is room
  now: see the downgrade limit below.) N counts folders (machine and
  cleaned folder), not Project members: several Projects naming one folder count once, and a folder
  that is already a project, or one reet can't use, is not counted. The answer is shown as sent:
  "Added N saved repositories as projects.", "N saved repositories are waiting for room. Remove a
  project, then try again." or "Nothing is waiting to be added: every saved folder is already in reet,
  or can't be used as a project."
- The old `projects`, `project_members` and run tables are kept, unchanged, for one release. Their
  create, change and delete routes answer 410 `projects_moved`, "Projects now live in the rail on
  Home."
- `/projects` and `/projects/<id>` are client-side redirects to `/`, and `/projects/<id>` to
  `/?project=<folder project id>` when one was made from it. Home then says "Projects now live in the
  rail on Home." once, for that page load (put into the status line after the page is drawn, so it is
  announced); nothing is stored to say it again. Viewers and other sign-ins without a rail are told
  "Projects are on Home for accounts that can start sessions." instead. On a tablet or phone, where the
  rail is below In flight, the chosen card is scrolled into view and named ("Showing reet in Projects
  below.").

## Runs from Projects

The runs of saved Projects are kept to read. Activity (in your account at `/account/activity`) lists them for a writer, newest first, under
*Runs from Projects*; each opens its run (read-only: no Retry). A worktree a run recorded can still be
checked and removed, there or from the folder project's **Worktrees** menu. Viewers see no runs.

The rest of this section, and the run limits under Known limits, describe how those runs were started
and what their records mean. The confirmation sheet, Start all, Retry and Delete they mention are no
longer on any page.

### Run routes

- `GET /projects/{id}/runs` → `{runs: [Run]}`, the newest 20, newest first.
- `GET /project-runs/{runId}` → the Run. A run stays readable after its Project is deleted.
- `POST /projects/{id}/runs` with `{requestId, positions}` and `If-Match` → 201 with the new Run,
  every member `pending`. The members are started in the background; closing the page does not stop
  them.
- `POST /project-runs/{runId}/members/{position}/retry` with `{}` → 200 with the Run.

A Run is `{id, projectId, projectName, state, startedAt, useWorktrees, worktreeProject, members}` and
never has a prompt field. `state` is `running` while any member is pending, `complete` when every
member started, `failed` when none did and `partial` otherwise (a removed member counts as started).
A member is `{position, host, dir, tool, model, state, code, sentence, sessionId, worktreePath,
worktreeRepo, worktreeBranch, worktreeRun, worktreeProject, sharesCheckout, attempt}`.

Starting a run:

| Answer | When |
| --- | --- |
| 201 | a new run |
| 200 with the same run | the same `requestId` and positions again, while the Project still exists; with a stale `If-Match` too (the replay is looked up before the version is compared) |
| 400 `invalid_request` | not exactly one JSON object with only `requestId` and `positions` |
| 400 `invalid_version` | a malformed `If-Match` |
| 403 `terminals_disabled` | remote terminals are switched off on the server |
| 404 `not_found` | the Project isn't on this account, including a replay after the Project was deleted (the run still exists and goes on) |
| 409 `project_changed` | `If-Match` names a version that is no longer saved; nothing is created or sent |
| 409 `request_changed` | the same `requestId` with different positions: "That request changed. Start it again." |
| 409 `run_in_progress` | an earlier run of this Project still has pending members: "This Project is still starting. Wait for it to finish, then start again." |
| 413 `too_large` | a body over 128 KiB |
| 422 `request_id_required` | no request id, or not 16 to 128 letters, digits, hyphens or underscores |
| 422 `no_members` / `unknown_position` | no positions, or one that isn't in the Project or is named twice. Without `If-Match`, or with the current version, a replay whose positions have since been removed from the Project also gets `unknown_position` |

No page of this release sends a start or a retry. The routes stay for one release, so a browser tab
opened before the upgrade can still start and retry its saved Projects' runs; those sessions carry no
project id and are not listed under a folder project. The routes go with the old tables.

Retrying a member:

| Answer | When |
| --- | --- |
| 200 with the run | the member is pending again (same attempt while its create may have been sent, the next one otherwise) |
| 400 `invalid_request` | a body other than `{}` |
| 403 `terminals_disabled` | remote terminals are switched off on the server |
| 404 `run_not_found` | the run isn't on this account: "That run isn't on this account." |
| 409 `not_failed` | the member isn't failed: "Only a repository that failed can be tried again." |
| 413 `too_large` | a body over 128 KiB |
| 422 `unknown_position` | the position isn't a whole number in the run |

### Worktrees of a run

*Remove worktree* uses the existing routes `POST /terminal/worktrees/status` and `/remove` (see
[Worktrees](terminal-worktrees.md#the-api)) with `agentId` = the member's `host`,
`project` = `worktreeProject`, `repo` = `worktreeRepo` (the name the machine reported, never one
recomputed from the saved folder) and `run` = `worktreeRun`. A successful remove moves the member to
`removed`.

### Member states and codes

| State | Words |
| --- | --- |
| `pending` | "Waiting to start." |
| `started` | "Started." |
| `failed` | the sentence for its code, below |
| `removed` | "Started. Its worktree has been removed." |

| Code | Sentence |
| --- | --- |
| `unknown_machine` | "That machine isn't enrolled on this account." |
| `machine_unavailable` | "That machine is reconnecting. Try again in a moment." |
| `launch_unsupported` | "Update reet on that machine to start agents." |
| `worktree_unsupported` | "Update reet on that machine to start agents with worktrees." |
| `tool_not_installed` | "That agent isn't installed on that machine." |
| `folder_unavailable` | "That folder isn't available on that machine." |
| `prompt_unsupported` | "Write the opening prompt as at least two words." |
| `session_limit` | "That machine is at its limit of live terminals and chats. End one and try again." |
| `not_repo_root` | "That folder isn't the top of a git repository." |
| `repo_busy` | "That repository is in the middle of a merge, rebase or similar. Finish or abort it first." |
| `worktree_exists` | "A worktree or branch with this run's name is already on that machine, so nothing was started." |
| `outside_home` | the `~/.reet/worktrees` sentence in [Worktrees](terminal-worktrees.md#refusals-and-sentences) |
| `git_failed` | "Git couldn't make a worktree there." |
| `worktree_refused` | "That machine refused to make a worktree for this request. Start it again to see why." |
| `worktree_mismatch` | "That machine's answer did not match the request. Check again." The machine reported a worktree folder that isn't this run's. The agent **may be running** (its session is listed without a worktree folder); look at your sessions. A run member has no Check again, only **Retry**, which sends the same request id and starts nothing new while the create may have been sent. |
| `unknown_outcome` | "We didn't hear back, so the agent may have started. Check your sessions before retrying." |
| `session_lost` | "That machine lost the session before it started. Start it again." |
| `machine_refused` | "That machine refused to start the agent. Check the machine, then try again." |
| `terminals_disabled` | "Remote terminals are switched off on this server, so agents can't be started." |
| `invalid_launch` | "reet couldn't send that start request. Check the Project's settings and try again." |
| `internal_error` | "Something went wrong on our side. Check your sessions, then retry." |

Any other code reads "Something changed. Check again."

### Derivations

- **Request id** of a member's create: the first 48 hex characters of SHA-256 of
  `run|position|attempt`.
- **Worktree token** (the run token on the machine): the first 24 hex characters of SHA-256 of
  `worktree|run|position`. It is per member, never one per run, so two members on one machine never
  share a worktree; and never per attempt, so a retry adopts the worktree an earlier attempt made.
- **Project slug**: from the Project's name *when the run started* (a later rename doesn't change a
  run's worktrees): ASCII letters lower-cased, digits kept, anything else one hyphen, hyphens trimmed;
  longer than 40 bytes keeps its start plus 8 hex characters of SHA-256 of the name; a name with
  nothing usable becomes `project-` plus those 8 characters.
- **Folder and branch** on the machine: `~/.reet/worktrees/<project-slug>/<repo-slug>/<token>` on the
  new branch `reet/<project-slug>-<token>`, made at the repository's current `HEAD`. `<repo-slug>` is
  made by the machine from the resolved repository folder's name and reported back as
  `worktreeRepo`.
- **Session title**: the Project's name and the folder's last part, "Site · api", at most 80
  characters.

### The `sent` rule: one agent per repository

Just before a member's create is handed to the broker, the member is durably marked *sent* in the
database. The mark is cleared only when that request id is known to have started nothing. **Retry**
reuses the same attempt, and so the same request id, while the mark is set, whatever the last failure
said; it takes the next attempt only when the mark is clear. The store decides this in one
transaction.

This is what keeps a repository to one agent. The machine adopts an existing worktree for a run token
regardless of the request id, so a new request id with the same token would start a second agent in
the same worktree. The same request id is answered by the broker from its reservation, before it
looks at the machine's capabilities, and by the machine with the session it already made.

After a controller restart, members still pending are started again with their unchanged request ids.
A member that was in flight and never reached the machine comes back `session_lost`; one **Retry**
starts it.

### Waits and timeouts

| Where | Wait |
| --- | --- |
| Every browser request | given up after 15 seconds |
| Run view | read every 2 seconds while a member is pending and the tab is visible |
| Machines and sessions (the retired Project page) | read again every 15 seconds while the tab was visible |
| A machine that isn't ready when its member's turn comes | 30 seconds, or 2 minutes after a controller restart, without holding a slot; then `machine_unavailable` |
| A worktree create, status or remove through the controller | up to 180 seconds |
| On the machine | 60 seconds for a worktree create (plus 30 for cleanup) or a status; a remove takes at most 60 seconds in all (30 for its checks, 30 for `git worktree remove`) |

One create per machine at a time means a 12-repository run on one machine can take about 36 minutes
(12 worktree creates of up to 3 minutes each) even when nothing else is going on. That is a lower
bound of the worst case, not a ceiling: the per-machine create slot is shared with every other run on
the account, and waits for a machine that isn't ready come on top. A remove can take longer on the
machine than the browser waits: the dialog then says "We didn't hear back, so the worktree may have
been removed. Check again.", and **Check again** reports what is there.

### Where the prompt lives

The shared prompt is kept in the controller's database with the Project, copied onto each run when
it starts (so the run keeps the prompt it used after the Project changes or is deleted), and sent to
each machine as that repository's opening prompt. From there it is where a single launch's prompt
is: the controller's create-operation row, the machine's private registry, and the machine's process
list, where other users of that machine can see it.

It is **never** in the Projects list, a save reply, a run, an audit row, a log line, an error, browser
storage or an address. Only the single-Project read returns it, for its owner's edit form. An edit
sends it only when it changed; a save reply leaves it out.

### Shared checkouts

A Project with worktrees switched off starts each agent in the saved folder itself. Any other run or
session in that folder shares the same checkout and files. The run view says so for each member
(`sharesCheckout`).

### Machines that are merged or revoked

A member names its machine by enrollment id. Merging or revoking a machine rewrites no saved Project
or run. Members of the old enrollment are listed as "A machine no longer on this account", are
unticked on the sheet with **Add a machine**, and if started fail `unknown_machine` with nothing sent.
A saved Project can no longer be changed (410 `projects_moved`); its folder project is changed instead:
Edit, then choose the remaining machine (PATCH `host`). A folder project already on a revoked machine
can be kept unchanged in an edit; moving it to a new folder on that machine is refused (422
`unknown_machine`).

### Check and remove a run's worktree

reet removes a clean worktree when its session is removed from history and in the scheduled clean-up ([machine maintenance](machine-maintenance.md)). It also undoes its own failed create: when a create
fails part-way, the machine removes the worktree and deletes the branch that same call had just made,
and nothing else (see [Worktrees](terminal-worktrees.md)). *Remove worktree* is offered only for a member that started
with a worktree and whose session the page has read as ended:

- while the sessions are not read yet: "Checking whether its session has ended…";
- when they couldn't be read: "Couldn't check whether its session has ended, so its worktree can't be
  removed from here just now. Reload the page to try again.";
- while it runs: "End its session before removing its worktree."

The dialog reads the worktree's status first and shows the folder, branch, saved folder and counts.
**Remove** is offered only when nothing blocks it; otherwise only **Check again**:

| Blocks removal | Sentence |
| --- | --- |
| Uncommitted changes (up to 20 paths shown, then "and N more not listed.") | Not a block: a red warning says whether the branch has a pull request, and the person must tick that the changes will be deleted before Remove is offered. |
| Commits on no branch | "Some commits in this worktree are not on any branch. Put them on a branch first, then check again." |
| Edits git is told not to check | "Git is not tracking some edits in this worktree. Review them before removing." |
| Another repository inside | "This worktree contains another git repository. Move or remove it first." |
| The check was incomplete (large trees) | "reet couldn't check all of this worktree. Remove it yourself." |

When nothing blocks, the dialog states the counts, that unpushed commits stay on the branch, that
ignored files such as `.env` and `node_modules` are deleted with the folder, and that the branch is
kept. The button names the unpushed count ("Remove with 1 unpushed commit"). Just before removing,
the dialog reads the sessions again and refuses if the session runs again ("Its session is still
running, so nothing was removed. End its session first.") or can't be read. The remove carries the
counts that were shown; if the machine now sees different ones it refuses with "That worktree changed
since you looked. Check again." Other refusals are the worktree sentences: "Git doesn't list that
folder as this run's worktree, so reet won't touch it.", "That worktree isn't on that machine. It may
have been removed already.", "Git couldn't check that worktree." or "Git couldn't remove that
worktree." with git's first line shown as "Git said: …". A second status or remove on a machine while
one runs is 409 `worktree_busy`. Success says "Sorted. The worktree at … is removed. The branch … is
kept." *Remove worktree* never deletes the branch.

## Audit

`project-add`, `project-update` and `project-remove` record the project's id, machine (id and name),
folder and name (and, for a project added from GitHub, its `origin` and `cloned`; for a removal that also deleted the clone,
`cloneDeleted: true` and `clonePath`, the folder the machine said it deleted, written only once the machine confirmed it;
if the clone was deleted and the project then could not be removed, or another tab had already removed it, the row is
`project-clone-delete` instead; a delete the machine was asked for whose outcome reet never learned is a
`project-clone-delete` row with `unconfirmed: true` and `clonePath`; a project reet cloned that is removed without the
tick records `cloned: true`); `projects-migrated` the saved Project's name and the folder projects made from it;
`folder-browse` one row per opened browser (machine, starting folder, pages). None carries a starter
prompt. Activity reads them as, for example, "Added project reet (/home/me/reet on studio)", "Removed
project reet; its folder on studio is untouched", "Removed project site and deleted its clone,
/home/me/reet/repos/acme/site on studio", "Moved saved Project Site into the rail as 2
projects" and "Browsed folders from ~ (3 pages)". The old runs' `project-run`, `project-run-retry`,
`terminal-launch` and `worktree-remove` rows are unchanged.

`project-variable-set` and `project-variable-remove` record a variable's name, its sites or that it is a real value, and the
project and machine. Neither has a value.

## Known limits

- **Worktrees in use, not worktrees made.** No record says which worktrees reet made and has not
  removed, so the rail and fleet cards count only those live sessions are in. A worktree left by an
  ended session (outside an old run) is not listed anywhere.
- **YOLO is gated.** The account setting, [the project's](#no-yolo-in-this-project), the machine's acceptance, the agent's reviewed option and
  a per-session confirmation are all required, for one project and for several. A refusal is 403
  `yolo_not_allowed`, 409 `yolo_refused` or 409 `project_no_yolo`.
- **Old runs listed: the newest 20 per saved Project** (what the run list answers); older runs and their
  worktrees are not listed.
- **Rail menu reorder only.** Moving is one place at a time from the menu; there is no drag.
- **Waiting needs the person.** Saved folders left waiting come in only from the rail's prompt.
- **Downgrade, then upgrade again.** `reet upgrade --version` can go back to a release without folder
  projects. Saved Projects created or changed while downgraded are not migrated at the next upgrade
  (the migration has already run); their new folders show as waiting in the rail, even when there is
  room, and come in with **Add the waiting folders**. Changes to folders already moved are not carried
  over.
- **A session's project is checked for account and machine, not folder.** A start may name any of the
  account's projects on that machine, whatever folder it starts in; the rail then counts that session
  under the project. The launch bar sends a project's id only with that project's own folder.
- **No running state without sessions.** When the session list could not be read, cards say nothing
  about running, idle or worktrees in use ("machine offline" still shows from the health report).

- **One controller process.** Member claims and per-machine slots are held in memory. Two
  controllers on one database could start a member twice.
- **Branch-era databases.** The Project tables changed shape before release. A database made from
  earlier commits of the Projects branch must be recreated. A database from main before Projects
  gains the new tables when it is opened.
- **Same repository, two folders.** Two saved folders that resolve to one repository on the machine
  are not caught; they get separate worktrees and branches.
- **A lost create reply.** If a worktree create's reply never arrives, the session is found by
  reconciling, which doesn't carry the worktree's folder or repository name. The run then can't name
  that worktree, so *Remove worktree* isn't offered for it; remove it on the machine by hand. The same
  holds for one whose create was answered `worktree_mismatch`: only worktrees a run recorded are
  listed.
- **An agent still running in the worktree** is not checked by the machine; the page offers removal
  only after the session has ended, from the sessions it read.
- **A slow remove** can outlast the browser's 15 seconds; Check again reports the outcome.
- **A slow status can't finish from the page.** The dialog gives up on a status read after 15
  seconds, but the machine allows it 60 and keeps going. Until it ends, **Check again** gets "That
  machine is already working on a worktree. Try again in a minute." (409 `worktree_busy`). A worktree
  whose status always takes longer than 15 seconds (a very large tree, a slow disk) never shows its
  counts, so *Remove worktree* never offers Remove for it. This fails safe: nothing is removed.
  Remove such a worktree on the machine by hand.
- **Busy machines.** While a worktree create runs, that machine's other session operations wait, and
  open terminals on it may detach for a moment.
- **Not checked.** No physical phone or tablet, screen reader, Safari or Firefox; nothing on macOS
  outside CI; Windows isn't supported. See [UI verification](https://github.com/eyupio/reet.sh/blob/main/docs/ui-verification.md).
- **Out of scope.** A git remote as a second repository identity, one session spanning several
  repositories, agent status, resuming a conversation, merging, pushing, pull requests, deleting
  branches and MCP exposure of Projects.
