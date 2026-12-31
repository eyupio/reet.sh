# Start an agent session

Home, Machines and the Sessions panel share a full-page **Start an agent**
workspace. Pick a project and a machine, then an agent and, if
you like, a model and an opening prompt. Choose **A repository from GitHub…** to start in a repository
without adding a project first, or **No project: start in a folder** to pick a folder instead. Press **Start**
and the session's page opens at once. It shows each step while the agent starts, and turns into the session, a
terminal or a Gaffer chat, when the agent is there: see [After you press Start](#after-you-press-start).

The form is `web/src/lib/StartAgentDialog.svelte`. The request it sends, and what the server and the machine do
with it, are in [Launch requests](terminal-launch.md). The design spec was removed in the docs tidy-up
(see git history before bd9e56c).

The browser never sends a command line. It names a tool id (`claude`, `codex`, `opencode`,
`cline`, `antigravity` or `copilot`) and the values you chose. The machine looks the tool up in a table built into its own
connector and decides the program and its flags itself. Approval-bypass flags are sent only
when you choose YOLO and the account and machine allow it.

**Google Antigravity (AGY)** uses the official `agy` CLI on the machine's PATH; the
Antigravity desktop app alone does not count as installed. It supports an optional model,
an interactive opening prompt (including one word), and low/medium/high thinking. Update
the machine's reet connector if AGY is installed but not offered. Its model defaults and
sign-in remain AGY's own; reet does not install it or sign in for you.

**GitHub Copilot** uses the Copilot CLI's `copilot` command on the machine's PATH. It
starts in a terminal session only, so the page shows no **Session** choice for it. It
supports an optional model, an interactive opening prompt (including one word) and
low/medium/high thinking; which levels a model takes is Copilot's own rule. **YOLO**
starts it with all of its permission prompts off (`--allow-all`), behind the same account,
machine and confirmation controls as every other agent. Update the machine's reet
connector if Copilot is installed but not offered. A closed Copilot session has no
**Continue session…** yet, and the machine's model list is not read for it: type a model
name under **Other…** or leave **Agent default**. Its model defaults and sign-in remain
Copilot's own; reet does not install it or sign in for you. Sign in with `copilot login`
on that machine first. Copilot's help says it asks, in its own terminal, whether to trust
a folder it does not yet trust.

Paste an image into the **Opening prompt**, or use **Attach images**. When you press **Start** the images go to
reet's server first, one after another, and the form says which one it is sending. The machine gets them once the
code is there, and their paths join the opening prompt, so the agent starts with them in view. At most 20 images,
5 MiB each and 50 MiB together. A machine with uploads off, or an older reet, says so and Start waits.

## Reusable prompts

Open **Prompts** under **More → Skills & tools** to save instructions you use
often. Prompts are private to your account. You can search, organise by category,
duplicate, edit or delete them, and export or import JSON. Import creates new entries;
it does not overwrite existing prompts. Each account can keep up to 200 prompts, with
an 8,000-byte body per prompt.

Choose **Use a prompt** in the Start page or backlog composer, or **Prompts** in
Home's launch bar or a session. In text composers, typing a backslash at the start of
the field or after whitespace opens an inline search. A selection inserts editable
text; it does not start a session or send a message. In a raw terminal it types the
text without pressing Enter, and multiline text goes through the existing paste review.

Templates can include `{{project}}`, `{{branch}}`, `{{folder}}`, `{{sessionTitle}}`
and `{{date}}`. A skill reference such as `{{skill:review}}` or
`{{skill:owner/repository/review}}` inserts that skill's current ready-to-use prompt
from your shelf. Missing values and unknown skills remain written in the text and are
reported, so you can fill them yourself. Inserted skill text is not expanded a second
time. The resulting text still has to fit the destination message box.

When the prompt asks for a skill in the sentence a skill pick writes (`Use the pdf skill.`) and the chosen machine
does not have that skill for the chosen agent, a line under the prompt says so: "<machine> does not have these skills
for <agent> yet: pdf. The agent will not find them." It follows the machine, agent, Gaffer or terminal choice and
the folder, and it never stops **Start**. In **Use a skill**, such skills are listed last under **Not on this machine**
and cannot be picked. A skill you wrote and have not published is listed too.

A prompt can also store suggested agent, model and effort choices. Check the launch
settings before starting; saving or inserting a prompt does not install an agent,
change its sign-in, or execute anything.

## Gaffer or the agent TUI

Google Antigravity (AGY) offers **Chat** (Gaffer) on an updated machine that reports its
native ACP integration. Choose **Google Antigravity (AGY) TUI** for its terminal
instead. Gaffer uses AGY's configured permission rules, displays its approval
requests, and supports model/effort choices, images and continuing closed chats
with history. Workspace hooks and customizations may run, so start only in a
folder you trust. Sign in with `agy` on that machine first. See
[AGY in Gaffer](https://github.com/eyupio/reet.sh/blob/main/docs/structured-sessions.md#google-antigravity-agy-in-gaffer).

For OpenCode (1.19.5 or newer) or Cline (3.0.74 or newer) on a machine that advertises `acp`, the page's **Session**
choice is **Chat** by default; choose the agent's own TUI for the terminal interface instead. A chat sends
`structured: true`, and OpenCode also sends the person's trust confirmation. The **Model** control chooses the model;
**Agent default** uses the agent's configured model, and Thinking stays the agent's own. The opening prompt is the first
message. The new session opens on its Gaffer, where the agent asks before it edits a file or runs a command with
**Allow once** / **Deny**. On a machine that negotiated `session-mode-v1`, a Gaffer chat for any agent with one (OpenCode, Claude Code, Codex,
Cline, Antigravity) can be restarted in the agent's own terminal UI from Session actions, and **Chat** switches it back,
once the agent is idle; a session started in the agent's TUI cannot move to Gaffer. Terminal scrollback is not
kept across a switch, and returning to Gaffer asks you to trust a folder with OpenCode plugins. **Attach image** (or
paste/drop) sends a file through the launch-upload path and puts its path in the message. A Gaffer chat that was lost or
crashed reconnects in place (same session, same transcript) on a machine with `chat-reattach-v1`, for OpenCode and, on a
connection that negotiated `acp-agent-reattach-v1`, for Cline; a chat you
ended, or one on an older machine, offers **Continue in Gaffer with history…**, which loads the agent's stored
conversation into a new session row. The conditions, deadlines and limits are in
[structured sessions](https://github.com/eyupio/reet.sh/blob/main/docs/structured-sessions.md).

For a plain shell, press a machine in the Sessions panel or its card on the start page: it starts there at once, in
the folder last used. To choose the folder, **New session** and **In a folder…** in the machine's menu open the
terminal settings page. Choose its machine, enter an
absolute folder path (or leave it empty for that machine’s home folder), and, if you like, name the
session before pressing **New terminal**. Left empty, the name is Terminal, followed by the folder’s last
part when you chose one (Terminal · api); the field shows it as you type the folder. Changing draft settings or closing the page leaves the current session
in place. **New terminal** opens the terminal's own page, which shows each step until the shell is there: see
[A plain terminal](#a-plain-terminal). If the answer to the press is lost, the fields stay as they were sent and the
next press asks about the same request, so there is no second shell while the form is open. On Home the next press
for the same machine, project, **Runs** and **Code** does so, until Home is left or reloaded.

## Who sees it

Only an account in accounts mode with a write role sees the entry points, just as for browser
shells. Viewers, API and MCP tokens and legacy sign-in modes don't see them. The server refuses them
too. The usual terminal rules still apply: the rollout flag, the canonical origin, the machine's
local consent. The browser workspace also stops a start at 24 live sessions on a machine or 64 across the
account. A machine itself runs at most 32, terminals and chats counted together, and the controller
counts none.

## Where to start it

- **Sessions → New agent session.** It appears under **Your sessions** in the sessions sidebar,
  as **Start an agent…** in a machine's menu, on the start page beside, where the account has Gaffer,
  **New Factory outcome**, and in the [command palette](desks.md#the-command-palette). Each opens a full page with Back and Cancel.
  The machine you were on is preselected; the project is still a deliberate choice.
- **Machines → Start an agent** on every enrolled machine's card. While the machine isn't ready the
  button is disabled and the reason is written underneath; a machine the terminal list doesn't know
  yet says "This machine hasn't connected for terminals yet." If its readiness couldn't be read, it says
  "Couldn't check this machine just now. Try again in a moment."

From these, and from Home, **Start** takes you to the session's page in Sessions. If that page does not come within five
seconds, the one you are on says that the session is starting and links to it. On a desk you stay on the desk
([Start an agent from a desk](desks.md#start-an-agent-from-a-desk)).

**Cancel**, **Back** and Escape leave the form without starting anything and return focus to the button
you pressed, also while images are being sent. They wait only while the start itself is being sent (see below).

Home starts an agent from the rail card's **+** (and **New session here** in the card's menu): the
same **Start an agent** page that Machines, the Sessions panel and a project list open, with the
project, its machine, folder and defaults already chosen. Nothing starts until **Start** is pressed.

Every entry point asks for the same two required choices. A project or machine action fills in what it
already knows: a project action fills the project and its machine, and a machine action fills the
machine. Nothing else is chosen for you, so opening the page from elsewhere starts on **Choose a
project** and **Choose a machine**. The **Folder** and **Folder path** fields appear only under **No
project: start in a folder**; a project supplies its own folder.

A work order from another agent pasted as the opening prompt is offered to Factory as **Review the work order**, from every
page that opens **Start an agent**. It goes there word for word, with the project you chose, and nothing starts until you
approve. While images are attached it is not offered, as they would not go with it.

Any other prompt has two ways on besides **Start**, on the same pages: **Save for later** opens the backlog's planning
composer with your words and project, and **deliver it as a reviewed change** opens New Factory outcome with them. What you
save is on the [board on Home](session-board.md).

Back from New Factory outcome opens **Start an agent** again as you left it: the project, machine, agent, model, effort and
prompt. What you had not chosen is still a default, so another project brings its own. Approvals are on **Ask me** again. The
browser's Forward then takes the words and project the form has by that time to Factory. The form is kept in the open page
only, never in its address or in browser storage, so a reload of New Factory outcome loses it, with what you wrote there;
the browser asks first when anything is written.

## On Home: the launch bar

Home's launch bar (`web/src/lib/launch/LaunchBar.svelte`; its rules are in
`web/src/lib/launchBar.ts`) opens in a modal (`web/src/lib/home/LaunchDialog.svelte`) for a start in
several projects and for an address that hands Home projects (`#launch`, `/?project=<id>`,
`/?projects=<id>,<id>`). It is a **Describe the job** box, **Start**, and the launch sentence, whose
bold words are the choices. It no longer sits docked at the foot of the page. A work order pasted as the job is offered to
Factory as **Review the work order**; it goes there word for word and nothing starts.

For OpenCode, Cline or AGY on a machine that offers its Gaffer integration, the sentence says **in Chat** by default and Start
opens Gaffer instead of the agent terminal UI. OpenCode and AGY ask you to confirm **I trust this folder** first:
OpenCode plugins in `.opencode`, or AGY workspace hooks and customizations, may run. Cline has no folder plugin warning. The **Chat**
word switches it to **in the agent TUI**; the worktree choices come back for that terminal. AGY also offers its supported effort choices in Gaffer. The Model word
chooses the chat's model; leave it at **default** to use the agent's configured model. Gaffer runs in the chosen project
folder, or in a worktree of its own when that folder is a saved repository, and can attach images through Home's existing pasted-image path. It starts in one folder at a time. A session's actions menu has **Open a terminal here…**, which starts a plain shell in
the same folder as a separate session.

> Run **Claude Code** with **default** on **Store rewrite** at **studio** from **main** in **a fresh worktree** · thinking **high**

Each bold word is a button named for its slot and value ("Agent: Claude Code") that opens a list:
Agent, Model, Project, Branch, Worktree and, for an agent that takes it, Thinking. The machine
follows the project and is named, not chosen, except for **Home folder on** a machine. A project on a
machine that isn't ready is listed, disabled, with that machine's readiness sentence.

The Project list ends with **A repository from GitHub…** (when a ready machine can clone from GitHub)
and **Add a project…**. **A repository from GitHub…** opens a small dialog
(`web/src/lib/launch/LaunchRepoDialog.svelte`): the machine (only those that can clone) and the
repository (typed, or from the machine's list). **Use this repository** uses the project that already
is that repository on that machine, else clones it as a [temporary project](projects.md#temporary-projects),
as Start an agent does, and waits; closing the dialog stops the waiting, not the clone. The bar then
names the project and the prompt has the keyboard. Nothing starts until you press **Start**.

A project whose repository is on GitHub, on a machine that can run reet microVMs, has one more slot after the machine,
**Runs**: **a reet microVM**, which is chosen already, or **the machine itself**.

> Run **Claude Code** with **default** on **site** at **studio** in **a reet microVM** from **develop**

In a microVM there is no Worktree slot (the microVM works in its own fresh clone), the Branch slot's first choice is
**the default branch**, and a line under the sentence says "Clones owner/name from GitHub. Work on studio that isn't
on GitHub is not in it." **Start** has the machine make the microVM and clone the repository there with the project's
settings (`like`), then starts the session in that clone with the agent,
model, thinking and branch the sentence said. The bar is busy from the press until then, so a second press makes no
second microVM, and nothing is asked about the folder on the machine. A YOLO start is asked for again once the microVM
exists, naming it: a yes given for the machine is not one for its microVM. A microVM without the chosen agent ("The
microVM is ready, but it has no Codex. Choose another agent to start there."), or one whose skills had not arrived, is
named in the bar and waits for **Start**. The wait shows each step under the stepper's headline. With **the machine
itself** the sentence and the start are the ones above. Choosing another project goes back to **a reet microVM**.

A project can also go into a microVM by **Copy my folder**, a second slot **from** in the bar (the dialog's **Code**
group): the project's folder on the machine is copied in, and the work comes back as a branch or a patch, shown as
**Changes ready** under Waiting for you. A project with no GitHub remote offers that alone. See
[Sessions in reet microVMs](reet-microvms.md#a-projects-code-in-the-vm).

- **What it opens on.** The last launch, read from the sessions list (never from browser storage),
  with the prompt empty and Approvals on the project's own default: **Ask me**, or **YOLO** when the
  project was saved that way. Choosing **YOLO** in the bar opens the confirmation dialog; confirming
  turns it on for this launch and does **not** start anything, so Start stays the person's decision.
  A project default is confirmed the same way when Start is pressed. YOLO is available only when an
  owner or admin has allowed it for the account, the project does not have [No YOLO in this
  project](projects.md#no-yolo-in-this-project), the machine accepts it and the agent has a reviewed
  option. The controller refuses it with 403 `yolo_not_allowed`, 409 `project_no_yolo` or 409 `yolo_refused` otherwise.
  Claude Code takes a thinking level, a resume (Continue) and YOLO in a terminal launch, and a Claude Code
  chat takes YOLO through the same gates. Opening a stored Claude Code conversation in its terminal is not offered yet.
- **The rail.** Choosing a rail card narrows the board to that project. Its **+** and **New session
  here** open the Start an agent dialog with that project's machine, folder and defaults already
  chosen; `/?project=<id>` opens the launch modal on it once. **Select projects** in the heading's
  menu turns the cards into checkboxes; **Start in these projects** opens the launch bar's modal on
  two or more of them.
- **From the session screen.** The **+** beside the session tabs, and **New session** in that header,
  ask what to start (agent or terminal) and the agent choice opens this same dialog, so a start made
  there asks where it starts in the same way.
- **Machines on Home.** Each machine card's **+** and its menu's **New session…** ask what to start
  there: one of that machine's folder projects, which opens Start an agent with it chosen, or
  **Terminal session**, a plain shell in the machine's home folder. Its menu also offers **New
  terminal**, **Open on Machines** and **Skills & sync**. The machine's pills report what its last
  scan says is installed: agents, skills and MCP (which no agent reports yet, so it reads "MCP —").
- **Base branch.** The Branch slot is the base of the fresh worktree. `base` is sent only when it is
  chosen: by the person, by the project's base branch or by the account's default base branch.
  Otherwise nothing is sent: the controller names the project's own saved base when it has one, and
  with none the machine starts from the branch its remote calls default (an older machine from the
  checkout's current commit). The sentence names the branch the machine reported. A branch only suggested from the
  machine's list is shown, never sent unless picked. In the checkout there is no Branch slot; a line
  under the sentence says "Works in the checkout on main."
- **Where it starts.** A session in a saved repository works in a worktree of its own, cut from the
  base branch after the machine has fetched that branch from GitHub. It starts from GitHub's commit
  unless the branch on the machine has commits GitHub doesn't have, and from the last known commit
  when GitHub couldn't be reached ([Worktrees](terminal-worktrees.md#creating)). The fetch uses that
  machine's own git credential helpers and its `gh` sign-in: a private repository needs one of them
  there (`gh auth login` on that machine), and a repository whose origin is an ssh URL is fetched over
  https with `gh`, or not fetched at all when the machine has no `gh`. Before it sends
  anything, Start reads where it would start (`GET /api/v2/machines/{agentId}/base-check`); so do the
  **Start an agent** dialog and **Start** on a backlog plan, through the same step
  (`web/src/lib/baseGate.ts`). The question is about exactly the branch the start will use: the base
  the create carries (the Branch slot, the project's base, or the account's default, whichever the bar
  resolved), else the project's saved base, which the controller fills in, else no base at all — the
  machine then answers for the branch its remote calls default, which is where it will start. The
  account's default base is never put in that last place: the controller does not fill it in either,
  and a repository that calls its own branch something else would be refused.
  When the two sides differ it asks first, in one sentence naming the
  branch, the machine and the commit:

  > main on studio has commits GitHub doesn't have. This session starts from the local main (abc1234).

  **Cancel** starts nothing; **Start session** starts it from that commit. A base that matches GitHub
  is not worth a question, so nothing is shown. The check never holds a start up: a machine too old to
  answer it, a busy or rate-limited one, or no answer within ten seconds starts the session with no
  dialog and nothing said. The same sentence is kept with the session and shown on its Overview, under
  **Where it's working**, as *Started from*. A start in several projects is not checked (each member
  has its own base and the controller starts them, like a Project run), a Factory outcome's launches
  are not (nobody is choosing them in a browser), and a plain terminal, a folder that is not a
  repository and a continuation never are. Every one of those still records the notice in Activity —
  wherever a session's base is stored, the line is written — so a start nobody was asked about can
  still be read afterwards.
- **Branch listing.** The Branch list comes from the machine (`GET /api/v2/machines/{agentId}/branches`,
  see [Folder browse and branch listing](folder-browse.md)): read once per folder, at most 200 names,
  with a filter that asks the machine again. A machine that can't list branches says "Update reet on
  that machine to list its branches."
- **Starter prompt.** A project's starter prompt is offered as **Use the starter prompt** while the
  box is empty. It is never put in the box, or sent, by itself.
- **Title.** The session is titled by the work the prompt asks for, shown as Titled "…" before sending (and
  stored as the session title). That is the first line with something to say, without a greeting or
  "please" ("Hi, can you please fix the login redirect loop? It started after the deploy." becomes
  "Fix the login redirect loop"), up to the end of its first sentence and at most 60 characters, cut at a
  word with an ellipsis. The `Use the {name} skill.` line the skills picker adds, code fences and lines of
  punctuation are skipped. Without a prompt, or one with nothing to name it from, it is
  \<Agent\> · \<folder name\>. A title you type is kept as typed. [Session titles](terminal-launch.md#session-titles)
  says how the controller names a session whose request carries none.
- **Keys.** Enter sends from a hardware keyboard; Shift+Enter adds a line. Ctrl+Enter and Cmd+Enter
  also send. On touch no key sends, Enter included: only **Start** does.
- **Images.** Paste (or drop) a PNG, JPEG, GIF or WebP into the prompt to attach it. Each image is
  uploaded to the chosen machine before the session starts, and its absolute path is added to the
  opening prompt. At most 20 images and 50 MiB at once, and one project at a time. A machine with
  uploads off, or an older reet, says so and Start waits.
- **Starting, refusals and lost replies.** The bar does the waiting itself and does not open the page that
  shows the steps of a start, so stay until the session is there. It is locked while the request
  is out; a definite refusal unlocks it with its sentence; a lost reply keeps the same request (request
  id, run token and every field) for **Try the same request again**, and **Discard this request**
  drops it.
- **Phone and tablet.** A phone (and a phone held sideways) folds the sentence into one summary line
  with **Change**, which opens the **Change the launch** sheet with the slots as large rows and
  Approvals. A tablet shows the shorter sentence (no model or worktree) with its own **Change** for
  the rest. Only one Change shows at a time.

### Start in several projects

**Select projects** in the rail heading's menu, or a long press on a card on touch, turns the cards
into checkboxes (44 px targets; the 56 px strip shows how many are chosen). With 2 to 12 projects
chosen the sentence reads "on 3 projects at studio from each project's default", and Start sends one
request, never a session create:

`POST /api/v2/folder-projects/runs` with `{requestId, projectIds, tool, model, effort, prompt, worktree}`

Each project starts from its own base: its base branch, else the account's default, else the
checkout's current commit; the one-project Branch choice is never used. That base is GitHub's latest or this
machine's copy, as the project, else the account, says; a project reet knows to have no GitHub repository starts from this
machine's copy. The controller starts the
members, at most two at a time and one per machine. The **Start in several projects** sheet counts
only what the controller says started ("2 of 3 started"), opens each started session, and offers
**Retry** for a member that failed (`POST …/runs/{runId}/members/{position}/retry`). Closed with a
member waiting or failed, the bar keeps **Show run status** until every member has started or a later
start in one project is made. **Done** leaves Select.

A lost reply keeps the same run request for **Try the same request again**, and so does a refusal for
speed (429 `project_rate_limited`). Other refusals are in this start's own words, for example "One of
those projects is still starting. Wait for it to finish, then start again." (409 `run_in_progress`)
and "Choose 2 to 12 different projects." YOLO applies to every member, after the same account,
project, machine and agent gates.

## The dialog

It is one screen. The **Opening prompt** and **Approvals** are on the left; the choices are on the right in two groups,
**Where it works** and **Who does it**. The prompt and approvals can be set first; **YOLO** asks for its confirmation once
a machine and agent are named, and asks again when the machine, the agent, the kind of session or **Runs** changes. The
line beside **Approvals** says what the choice made means for that agent. **Cancel** and **Start** stay at the foot of the
window however far the page is scrolled, with the steps Start will take beside them on a wide screen.

An OpenCode or Google Antigravity chat runs what the folder brings with it, so it has a tick box, **I trust this folder**.
Start asks for it and sends nothing until it is ticked. The tick is for the machine, agent, project, folder, repository
and **Runs** choice it was given for: change one and it is asked for again. It goes with the code into the microVM or the
clone that the same press makes.

| Field | What it offers |
| --- | --- |
| **Project** (required) | The folder projects this account can start in. A project on a machine that isn't ready is listed but can't be chosen. **No project: start in a folder** is an explicit choice which reveals the folder fields. |
| **Machine** (required) | Every terminal machine. A machine that isn't ready is listed but can't be chosen. Only a machine an action named is preselected; otherwise nothing is chosen. A machine change leaves a project that belongs to another machine. **Add a machine**, beside **Where it works**, opens the Add a machine dialog. |
| **Agent** | Claude Code, Codex, OpenCode and, on a machine with `agents-v2`, Cline, Google Antigravity (AGY) and GitHub Copilot. Only an agent the machine reports as installed can be chosen. Any other is listed but disabled, with the reason "Not installed on <machine>." |
| **Model** (optional) | The shared picker: **Agent default**, the account's favourites for this agent, the machine's list by provider, reet's suggestions and **Other…** for any model name made of letters, digits and `. _ : / @ + -`, up to 100 characters. A star adds or removes a favourite. A list is only a hint; if a model name doesn't exist, the agent says so itself. Nothing is sent for Agent default. |
| **Thinking** | Only for an agent that takes an effort level (Claude Code, Codex, Cline, Google Antigravity and GitHub Copilot): **Agent default**, low, medium or high. It opens on the project's effort for the agent, or else the agent's default effort, when there is one ([Agent models](agent-models.md#favourites-and-defaults)). Nothing is sent for Agent default. |
| **Source** | Only for a Cline Gaffer chat on a machine that negotiated `acp-provider-v1`, or a Cline TUI session on one that negotiated `terminal-provider-v1`: **Cline's own choice**, **Usage-Billing** or **ClinePass**. It opens on your saved default source; a saved source reet has no label for is shown as given and sent, because the dialog cannot know what the machine's Cline offers; Cline's own refusal at launch is what says no. The star saves or clears the default. Nothing is sent for Cline's own choice. If Cline cannot use the chosen source the chat is not started and the session's page says so. A TUI session passes it to Cline as `--provider <id>`; the launch bar and the backlog composer offer a source for a chat only. The default model is offered only while the chosen source is your default source. |
| **Repository** (only under **A repository from GitHub…**) | The repositories the chosen machine's GitHub sign-in reaches, to search and choose from, or any `owner/name` or github.com link typed ([Choosing from the machine's repositories](projects.md#choosing-from-the-machines-repositories)). The machine must be able to clone: a current reet, git and the GitHub CLI signed in, and terminal access on; otherwise the Machine field says "studio can't clone from GitHub. It needs a current reet, git and the GitHub CLI." Under the field the dialog says what Start will do: "reet clones it to ~/reet/repos/owner/name on studio and starts the agent there. Once its sessions are done reet removes the clone, unless that would lose work.", or, when that repository is already a project on that machine, "Starts in your project name, folder." |
| **Folder** (only under **No project**) | **Home folder**, the project folders that machine has reported, and **Type a path…**. A machine that reports folder browsing also has **Browse…**, which lists its folders live so a folder is picked rather than typed. A typed path must be absolute. The machine decides whether it may start there: the folder must exist and be inside the home folder it was enrolled with. |
| **Opening prompt** (optional) | Up to 8,000 bytes, with a byte counter. It can't start with a dash. For Claude Code, Codex and Cline it must be at least two words, because a single word could be read as one of their subcommands. "Secrets don't belong here." |

With **A repository from GitHub…**, the repository becomes a project first. A project already cloned from that
repository on that machine is used as it is, with its own agent, model and thinking. When you press **Start** the
form looks for one again, and if that changes what you are about to start it stops and says so: "The agent is now
OpenCode: press Start again if that is right." Otherwise the machine clones the repository into
`~/reet/repos/owner/name` and the controller saves it as a temporary project, as **Add a project → From GitHub**
does ([Adding from GitHub](projects.md#adding-from-github)), which reet removes with its clone once its sessions are
done and nothing in it would be lost ([Temporary projects](projects.md#temporary-projects)); the hint under the field
says so. The clone is a step on the session's page, and you need not stay for it. The agent then starts on that
project like any other: in its own worktree from the repository's default branch when the project and the account ask
for one. If the clone fails, the page says why ("studio isn't signed in to GitHub. Run gh auth login there, then try
again.") and **Try again** clones it once that is put right.

On a machine that can run reet microVMs, a saved project (and **A repository from GitHub…**) also has **Runs**: **In
a reet microVM**, which is chosen already, or **On the machine**. In a microVM, the machine makes a fresh one, the
microVM clones the repository from GitHub, and the agent starts there on a branch from the project's base branch,
with the project's agent, model and thinking. Work in the project's folder that isn't on GitHub is not in the
microVM, unless you choose **Copy my folder** under **Code**, which is the only choice for a project with no
repository on GitHub ([A project's code in the VM](reet-microvms.md#a-projects-code-in-the-vm)). The folder's own
choices (**Code for this worktree**, **Also in this session**) are left out; **On the machine** is the start described
above. A mistake the form can see (a prompt too short, a model it cannot take) is said before a microVM is made. A
microVM that turns out not to have the chosen agent, or whose skills had not arrived, says so on the session's page,
where you choose how to go on. reet destroys the microVM once its sessions are done, with anything in it that
isn't on GitHub.

When Claude Code is chosen on a machine that has it installed but reports the adapter its Gaffer chat needs as missing, the dialog
says reet on the machine cannot find the adapter on its `PATH` and shows the install command
(`npm install --global @agentclientprotocol/claude-agent-acp@0.99.1`) under the agent list, and the
machine's Agents settings show it under Claude Code. Nothing is shown when the adapter is there, when the machine reports nothing
about it, or when your account has the Claude Code chat turned off. See [Claude Code in
Gaffer](https://github.com/eyupio/reet.sh/blob/main/docs/structured-sessions.md#claude-code-in-gaffer).

Codex gets the same hint on a machine that has Codex but reports the adapter (`codex-acp`) missing, with
`npm install --global @agentclientprotocol/codex-acp@2.13.0`. The package brings the Codex CLI it depends on, and a Gaffer chat runs that copy; the
`codex` already on the machine only shows that Codex is there and runs terminal sessions. See [Codex in
Gaffer](https://github.com/eyupio/reet.sh/blob/main/docs/structured-sessions.md#codex-in-gaffer).

When a machine reports either adapter as below the version reet needs, the same place says it needs an update,
with the version it found, the minimum and the same install command, and no chat is offered for it. The machine reads
the version from the `package.json` of the npm package that owns the adapter command, without running anything. Where it
cannot (the adapter was not installed by npm, or the file is missing or unreadable) it reports no version, the chat is
offered, and an old adapter is refused when the chat starts, with the same command.

Opening the dialog applies a model marked as the default for the chosen agent first; otherwise the
project's default model applies (when the dialog has a project), then the account's. A project also
supplies the default agent and thinking. Changing the machine or the agent resets the model and
folder to their defaults. Changing the project to one on another machine moves the machine with it;
changing the machine leaves a project that belongs to another machine unset, so it is chosen again.
The model list's status line and Refresh are honest about a cache read; a failed read never disables
Start.

At the foot of the page the steps Start will take are numbered: **Machine**, **Code**, **Skills** (only for a new
microVM, which gets its skills the way its host is set to) and **Agent**. For example: "studio", "New worktree of
/home/you/work/site, from main", "Claude Code, in a terminal". Nothing runs until you press Start. With a prompt in a
terminal session the form also says "The prompt is kept with the session record and is visible to other users of that
machine in its process list."

The new session is titled by the work its prompt asks for, in the way
[Home's launch bar](#on-home-the-launch-bar) does it. Without a prompt it is \<Agent\> · \<folder name\>, for example
"Claude Code · site", or just the agent's name in the home folder. You can rename it afterwards.

A start in a saved repository works in a worktree cut from the base branch as GitHub has it, and this
dialog asks the same question Home's launch bar asks before it sends anything: when the branch on the
machine and GitHub's differ, **Check where this starts** names the branch, the machine and the commit,
**Cancel** starts nothing and gives Start the keyboard back, and **Start session** starts it. The
project the folder belongs to is what decides, whether it was chosen in the Project list or the folder
was typed: the controller isolates any agent start whose folder is a saved repository. A machine that
cannot answer the question never holds the start up. The session also says where it started from on
its Overview, under **Where it's working**.

A repository project also offers the **Code for this worktree** choice — **GitHub's latest** or **This
machine's copy** — and the choice travels with the start. It is offered whatever the project's
**Worktree for each session** setting says, because the controller isolates the start either way; a
folder that is behind GitHub can therefore start from GitHub's latest commit.

The yes belongs to the start it was given for: the machine, folder, base and agent it named. A start
whose own are different, or one pressed after the first was refused (the machine stopped taking
sessions while the question was on screen, say), asks again. The same holds in Home's launch bar.

## After you press Start

The session's page opens in Sessions while reet's server starts the agent. You can watch it, look at something else
or close the browser: the server carries on without you. The page has its own address, so a reload brings you back to
it, and it takes the session's address once the session is there.

### The steps

Your prompt stands where the conversation will be. Under it, "Getting Claude Code ready" lists the steps, each with
how long it took. A step that a start does not need is not shown.

| Step | What happens |
| --- | --- |
| **Machine** | reet reaches the machine, or the machine starts a new reet microVM and waits for it to connect. |
| **Code** | The repository is cloned, your folder is copied, or the folder is opened and a worktree made. |
| **Skills** | A microVM fetches the skills of your library. |
| **Agent** | The agent starts, with your prompt and images. |

When the agent is there the page turns into the session without a reload. A chat then says how long it took, "Ready in
1 min 2 s. microVM, code, skills and Claude Code.", and **Show steps** brings the steps back, for up to a day. In a
terminal they stay over it until you put them away, as over [a plain terminal](#a-plain-terminal).

### While it starts

- **Leave.** The start has a row in the sessions panel and on the first page of Sessions, which says the step it is
  at. If it fails, or needs an answer, while you are away, a [notification](notifications.md) in reet opens its page,
  and it is in the bell and under **Waiting for you** on Home until you have looked at it, or answered.
- **Stop.** The button is there until the agent itself has been asked for. reet then removes the microVM it made for
  this start, unless something else uses it by now. A clone on the machine itself still finishes, and reet removes it
  once it has been unused for a while. The page says when something is left behind.
- **Write to a chat.** The message box is there already. Up to ten messages wait under **Queued**, and the agent gets
  them after your prompt, in order. One that the chat did not take is shown, with **Send it again**. What you typed
  and did not send is still in the box when the chat opens. A terminal takes no messages until it is there.
- **Answer.** An agent in a microVM may ask you something first. If your skills had not arrived, **Start without
  them** goes on without. If the microVM, its project or your account does not take YOLO, **Start, asking me first**
  goes on with approvals. After two hours without an answer nothing is started.

### If it does not start

The step that went wrong says why, with what you can do about it. Your prompt, choices and images are kept for 24
hours, or until reet's server restarts. A microVM that already has the code goes about half an hour after it was made,
or a few minutes after the start failed if that is later. While a session runs in it, it stays.

| Button | What it does |
| --- | --- |
| **Try again** | Starts it again with the same choices, in the microVM that has the code if there is one. |
| **Copy my folder instead** | Copies the project's folder from the machine into the microVM. It is there when the code could not be had from GitHub. If you allowed YOLO or trusted the folder, the form opens first and asks again, as this is other code. |
| **Change the setup** | Opens the form as you filled it in, images too: see below. |
| **Dismiss** | Removes the start with its prompt, choices and images. reet removes its microVM later, as any that nothing uses. |

**Try again** is left out where the same choices would only fail again, for example when the agent isn't installed.
A start that you stopped has **Change the setup** and **Dismiss**: its choices are kept for ten minutes, but not its
images, which **Stop** deletes.

If reet loses touch with the machine just after it asked for the session, the agent may be running, and the page says
so. **Try again** then looks for that session and never makes a second agent. If none is running it says that, and the
next press starts one.

If reet's server restarts while an agent is starting, the start is lost. A page that you are looking at says "reet
restarted while this was starting." and **Change the setup** still has your choices, but the images have to be attached
again. When you had not looked at the page for a minute or more, or reet was away that long, the page can't know whether
the session began before that. It says "reet no longer holds this start. If its session began, it is under Sessions.",
with **Sessions** and **Change the setup**. Look in Sessions first, or you may start a second agent. It opens in
another tab, as your choices are only on this page. If the machine had been asked for the session by then, the page has
**Open session** and nothing else.

A start whose page was closed is not in the sessions panel after a restart. Its prompt is gone, and so is that of a
start that had failed. A [notification](notifications.md) tells you that the start was lost, unless the server was
killed rather than stopped: then nothing does.

### Change the setup

Change what you like and press **Start**. The new start takes the place of the old one, and for a chat the messages
that waited and the text you had typed go with it. A terminal takes no queued messages, so the form lists them for you
to copy into the prompt, and the old start stays until you dismiss it.

If a microVM already has the code, the form says "Starts in vm-42e0, which has the code." and starts there. **Use a
new microVM** makes another, and so does choosing other code.

**YOLO** and **I trust this folder** stand as you gave them for the same agent, machine and code. If the project has
other code, or is on another machine by now, the form asks for them again.

### A plain terminal

**New terminal**, in Sessions and on Home, opens the same page in the terminal's own frame. Its steps are **Machine**,
**Code** and **Shell**. A terminal in the machine's home folder, or in an empty microVM, has no **Code**. Leaving,
**Stop**, the buttons of a start that failed and what a restart does are as above. **Stop** goes when the shell itself
is asked for, which on the machine itself is at once. A plain shell is not among your sessions in the panel, but one
that is starting is there until it opens, so that you can find it again; after that it is under its machine.

The shell's prompt comes on the same page, without a reload, and what you type goes to it at once:

- On the page that showed the steps they stay above the shell as it opens. **Hide steps** folds them to one line,
  "Ready in 48 s. microVM, code and the terminal.", and **Show steps** opens them again.
- After the page is reloaded, on a phone, in a window 650 px wide or less, and for a terminal that you open from under
  its machine without having seen it start, it is that one line from the start. Going to another session and back
  leaves the steps as they were.
- **✕** puts them away for good and gives the shell their room. They also go when the shell ends, when reet's server
  restarts, and after a day. Theatre view and the on-screen keyboard of a phone or tablet only hide them.
- A shell in a machine's own home folder has none, as there was nothing to wait for.

If it did not start, for example because the folder is not on that machine, **Change the setup** opens the New terminal
form with the machine, folder, name, **Runs** and **Code** as you had them. If its microVM is still there the form says
"vm-42e0 is still there from last time, so the shell opens in it.", and the next press opens the shell there unless you
change the machine, the folder, **Runs** or **Code**.

A press on a machine in Sessions, **Open terminal** on Machines, a terminal beside an agent and a desk's shells have no
such page: you wait where you are. On the machine itself that takes about a second. If the answer to a press on a
machine is lost, press the machine again: that asks about the same request, until the page is reloaded.

## What each state says

The status line at the foot of the form is a polite live region. Each message is plain text, not
only a colour.

| State | What you see |
| --- | --- |
| Starting | **Starting…** on the button, and what the form is doing: "Sending picture 2 of 3…", "Checking where this starts on studio…", "Starting Claude Code on studio…". The fields wait until it is done. The last of these gives up after 15 seconds. |
| Many images | reet takes 20 images a minute. Past that the form waits and goes on by itself. |
| An image isn't taken | "Picture 2 (login.png) was not sent." with the reason. Nothing was started. Remove it, or press **Start** again. |
| A field needs fixing | The field's own message, and the same message in the status line, with focus on that field. The status line clears as soon as you edit a field. |
| Old machine | "Update reet on this machine to start agents." Every agent is disabled and Start is off. |
| Machine not ready | The existing readiness sentence, for example "The machine is reconnecting. Existing shells will be kept." Start is off. |
| No agent installed | "None of the agents reet can start is installed on this machine." |
| Taken | The [session's page](#after-you-press-start) opens. |

When the server refuses a start for certain, the form shows its sentence, unlocks the fields and
moves focus to the field concerned. Nothing was started, and your next Start is a new request:

| Refusal | Sentence |
| --- | --- |
| The folder is no longer the project's (422 `project_folder_mismatch`) | "That isn't the project's folder. Start the session in the project's folder." |
| Agent not installed (422 `tool_not_installed`) | "That agent isn't installed on that machine." |
| One-word prompt for Claude Code or Codex (422 `prompt_unsupported`) | "Write the opening prompt as at least two words." |
| Machine too old for launch requests (409 `launch_unsupported`) | "Update reet on that machine to start agents." |
| Machine offline or reconnecting (503 `machine_unavailable`) | "That machine is reconnecting. Try again in a moment." |
| The same request again after reet let go of it (409 `start_restarted`) | "reet no longer holds this start. If its session began, it is under Sessions." with a link, **Open Sessions**. |
| YOLO or **I trust this folder** for a project that was edited moments ago, whose code or machine is no longer what the form showed (409 `other_code`) | "The code is now acme/other: press Start again if that is right.", or "The project is now on attic: …" The form shows the project as it is now, and asks for YOLO and the trust again. |
| Browser terminals switched off on the server (403) | "Browser terminals are switched off on this server." |
| Signed out (401) | "You've been signed out. Sign in again to continue." On the Machines page the sign-in card then takes over. |
| Anything else | reet's own sentence for it, or "Something changed. Check again." |

What only the machine can know comes after that, so the session's page says it, in the step that failed:

| Refusal | Sentence |
| --- | --- |
| Folder refused by the machine | "That folder isn't available on that machine." |
| Session limit | "That machine is at its limit of live terminals and chats. End one and try again." A machine runs at most 32 live sessions, terminals and chats counted together. |
| The machine answered but didn't start it, for example when terminal access was switched off there just before | "That machine didn't start the agent. Check its terminal settings on that machine and try again." |

## When the reply is lost

If no answer comes back (the network drops or the 15 seconds run out), or the server gives any
reply other than a success or a definite refusal (a 400, 401, 403, 404, 409 or 422, or a 5xx with a code),
the form can't know whether the start was taken. It says:

> We didn't hear back, so the agent may have started. Check your sessions before starting another.
> If you close this and start again, a second agent may start.

The fields stay locked and the button reads **Try the same request again**. It sends the same request id with exactly
the same details. If the start was taken the first time, its page opens and nothing is started twice. From then on
only a refusal with a code, which is reet's own, unlocks the fields: what a proxy answers while reet's server is away
says nothing of your start. If you close the form instead, the request is forgotten with it and a new form sends a new
one, so check your sessions first: a start that was taken is in the sessions list on the next refresh, with its steps
until the session is there.

## Safety and privacy

- **Command line.** The page never sends a program name or a command line. The model and the prompt
  each reach the agent as a single argument, never through a shell.
- **While the agent starts.** The server holds the prompt, your choices and the messages that wait in its memory, and
  the images in files that only the server's own user can read. Once the session is there the images are deleted, and
  the messages go to the chat. The rest, and all that a failed start has, is kept for 24 hours at most, or until you
  dismiss it. A restart of the server drops everything, also the prompt of a start whose page you had closed. A
  notification tells you that the start was lost, and never has the prompt.
- **Where the prompt is kept.** It is stored with the session and with the create request in the
  controller's database, capped at 8,000 bytes, and in the machine's private registry file, which only
  its owner can read. Only the session's owner can read it back: the sessions list carries a
  300-character excerpt and the full text comes from a request of its own. Archiving the session clears
  it, including the copy kept with the create request. It is never written to the audit trail, to logs,
  to browser storage or to the address bar.
- **Process list.** The prompt is on the agent's command line, so other users of that machine can
  see it in the process list. Secrets don't belong in a prompt.
- **Browser storage.** Nothing about the session, folder, model or prompt is written there. The
  prompt lives only in the open form and is cleared when it closes. What you type for a chat that is still starting
  is kept in that browser as every chat's draft is: until you send it, for 14 days at most, and not after you sign out.
- **Activity.** A start writes one audit event, which Activity (in your account) shows as, for example, "Started
  Claude Code with opus in /home/you/work/site on studio". It never includes the prompt.

## Limits

- Agents: `claude`, `codex`, `opencode` and, with `agents-v2`, `cline`, with `antigravity-cli-v1`
  `antigravity` and with `copilot-cli-v1` `copilot`. A machine offers only
  the ones whose program it finds on its `PATH`. `pi` and `cursor` aren't offered until their launch
  syntax is confirmed.
- Gemini CLI is retired. reet no longer starts or manages it, a request that names `gemini` is refused like any
  unknown agent, an older connector that still reports it is ignored, and a saved default that named it is cleared
  when reet upgrades. Past sessions and run records are kept and still read as "Gemini CLI".
- Folder: inside the enrolled home, symlinks followed. Wider roots would be a deliberate later
  setting.
- Source: a provider id Cline reports, from the same character set as a model name. It is sent as `provider` only for a Cline create: a structured one to a machine that negotiated `acp-provider-v1`, a terminal one to a machine that negotiated `terminal-provider-v1`. The controller keeps it on the session row so a switch to the chat comes back on the same source. Cline's `--provider` help line does not say which ids the TUI accepts, and no TUI start on a chosen source has been run, so what it does with one it does not know is Cline's own. Not yet checked against a signed-in Cline (see the Cline probe notes).
- Model: 1 to 100 characters from the set above. Prompt: 8,000 bytes. Typed folder: 4,096 bytes.
- The opening prompt can't start with `-`. For Claude Code, Codex and Cline it must be at least two words.
- No agent status (working, waiting or idle), no resuming an earlier conversation and no Windows
  machines. Several folders start together only from Home's Select (2 to 12 folder projects).
- YOLO is off unless an owner or admin allows it for the account, the project does not forbid it, the
  machine accepts it and the session is confirmed. A machine can refuse it locally with `reet terminal yolo off`.
- YOLO is recorded per launch; a structured session records each permission reet answers.

## What this does not establish

A started session means only that the machine's connector started the program in tmux in that
folder. It does not show that the agent is signed in, has network access, understands the prompt or
is making progress, and it does not show that a model name exists. "Claude Code is running" and "Ready in …" on the
session's page say no more than that. After the start, anyone in the session can type anything into it.

## Checks

`web/src/lib/agentLaunch.test.mjs` (in `npm test`) covers the rules and sentences.
`web/tests/start-agent.e2e.mjs` checks the dialog in Chromium against synthetic API responses:

- both entry points
- every disabled state and every refusal
- the lost-reply retry with the same request id and body
- that nothing is written to storage
- a layout, focus and motion matrix

`web/src/lib/terminal/starts.test.mjs` covers the words and rules of the session's page while it starts, and
`web/tests/start-page.e2e.mjs` the page itself, with `start-page-chat`, `start-page-shell` and `start-page-setup` beside it. `web/tests/vm-start.e2e.mjs` covers clones, microVMs and **Change the
setup**, and `web/tests/desks-starts.e2e.mjs` a start from a desk.

`web/src/lib/launchBar.test.mjs` covers the launch bar's rules, and `web/tests/launch.e2e.mjs` the bar
on Home: the sentence and each slot, the rail card and New session here, the base sent only when
chosen, Select and the status sheet with Retry, lost replies and refusals, the keys on touch and with
a keyboard, the phone and tablet sheets, and that nothing reaches browser storage.

The dialog's matrix results and their limits are in
[UI verification](https://github.com/eyupio/reet.sh/blob/main/docs/ui-verification.md#start-an-agent-session-layout-focus-and-motion-matrix--25-october-2026).
