# Starting a session: straight into it, with its steps shown

Date: 2026-12-23. Status: the direction was picked by the person from mock-ups on 23 December 2026; the design around it
is the author's and waits for their approval.

Lines marked **(decided)** are the person's choices. Lines marked **(my call)** are the author's and can change without
reopening the design.

## Intent

Starting an agent, a terminal or a Factory outcome in a new reet microVM takes a minute or more: the VM starts, the code
is cloned, skills arrive, the agent starts. Today the person watches a greyed-out form with one changing line of text in
its footer. They want this wait to look clear and professional, on all three surfaces.

**(decided)** Pressing Start takes the person straight to where the work will be: the chat, the terminal or the pipeline.
The prompt is already in place, and the steps report there until the agent takes over. They can leave the page.

## How it works today

- **The browser carries the start.** `StartAgentDialog.start()` and the workspace's `create()` ask for the clone, poll it
  and then create the session. Close the page during the clone and the clone finishes, but nothing starts.
- **The server can already run a start** (`internal/api/session_starts.go`) for MCP, Gaffer and `reet agent session
  start`. It makes chats only, with approvals always asked. It has no YOLO, terminal-style agent, worktree choice, linked
  projects, images or plain shell, so the browser cannot use it as it is.
- **The steps are known but mostly unseen.** A VM's clone reports `vm`, `connect`, `clone`, `skills`. A machine reports
  `resolving`, `worktree`, `starting`, `confirming`, which only Home's launch bar reads. No step has a percentage.
- **The Factory is run by the controller already**, but a pipeline says only "Making this pipeline's microVM…".
- **A clone cannot be stopped.**
- **The agent form implies trust.** For OpenCode and Google Antigravity it sends "trust this folder" with every chat and
  says so only in a hint. Home's launch bar and the Factory ask with a tick box.
- **The form contradicts itself**: with YOLO chosen, its footer and its chat hint still say the agent "asks before it
  edits a file or runs a command" (`launchSentence` in `web/src/lib/agentLaunch.ts`).

## Goals

1. One set of steps everywhere: **Machine, Code, Skills, Agent**; a plain terminal has **Machine, Code, Shell**. A step
   that a start does not have is not shown: there is no Skills step without a new VM, and no Code step for an empty VM.
2. Start opens the session's own page at once. The page fills in as facts arrive: machine name, branch, changed files.
3. The start runs on the server, so leaving the page, reloading or opening it on a phone changes nothing.
4. Every failure says which step failed, why, what was kept, and what to press next.
5. A tidier start form whose footer shows the same steps as a plan.

## Non-goals

- No percentages and no estimated time. A running step shows a moving bar and its elapsed time. **(my call)**
- Home's launch bar, the backlog, the composer, a desk's new shell in a VM and Continue in a new VM keep the progress they
  have. They can move to the same start later. **(my call)**
- A start does not survive a controller restart, as now. A page that is still open says so and offers the form as it was
  filled in. A page opened later cannot. Nothing is put in browser storage, as now. **(my call)**
- No dock across the app (direction C).

It has failed if a page says "You can leave" when leaving would lose the start, or if a step reports something that the
server does not know.

## Approaches considered

| | What it is | Trade-off |
|---|---|---|
| **A. Straight into the session** **(decided)** | The session's page opens at once and reports the steps in place | The start must move from the browser to the server |
| B. A launch page | A full page of large steps, then the session opens | Least work; the page must stay open for agents and terminals |
| C. A launch dock | A bar on every page tracks each start | Everything A needs, and a dock in the whole app |

For A, the start moves to the server by widening the existing server start rather than by adding a second one, so there is
one place that makes a VM, clones and starts. **(my call)**

## What the person sees

### The form (agent)

Prompt on the left, choices on the right in two groups, **Where it works** and **Who does it**, one choice to a row. The
footer shows the steps as a numbered plan ("1 Machine: New microVM on PROD_Snicket") beside Cancel and Start, in place of
the sentence it has now. Approvals says one thing, true for the choice made. Checks that need a yes stay in the form,
before Start: YOLO, and a base branch that is behind GitHub. For OpenCode and Google Antigravity chats the form gains the
launch bar's own trust tick box, with its words, in place of the trust it now implies. **(my call)**

### An agent session

The session's page, with the real header, sidebar row and details panel:

- The prompt is the first message. Under it, a card titled "Getting OpenCode ready" lists the steps: a tick and how long
  it took for a finished one; the moving bar and elapsed time for the running one; a number for the rest.
- "You can leave this page. reet carries on, and tells you if it can't start." and **Stop**.
- The composer works during the wait. A message sent there is held with the start and joins the chat's queue once the
  agent has the opening prompt. Only text, only for chats. **(my call)**
- When the agent starts, the card becomes one line, "Ready in 1 min 12 s", with **Show steps**. The page does not reload
  or jump. The line goes when the server lets go of a start that worked, after ten minutes.
- An agent that runs in a terminal gets the same steps in the terminal's frame, drawn as the plain terminal's are.

### A plain terminal

The same page with the terminal's own frame, the steps written in it as text, and the shell's prompt under them once it
is open. A plain shell is not listed in the sidebar today; a starting one is, only until it opens, so that it can be
found again. **(my call)**

### A Factory outcome

After Start the Factory opens on the outcome. Each pipeline in the list shows its step and a four-part bar. The selected
one shows a "Getting ready for Code" band under its stages, with what its agent will be told first. A pipeline that waits
says "Waiting for its turn to make a microVM." reet makes them one at a time for every outcome, and that stays, so the
page does not say whose turn is next. Waiting for a free place on the machine keeps the sentence it has.

### Phones, dark and motion

At 390 px the card's step names are dropped and its sentences wrap. Colours come from the tokens, in light and dark. With
reduced motion the bars stand still. Each change of step is announced once to a screen reader; the clock is not.

## When it does not go to plan

| What happened | What the page says and offers |
|---|---|
| A step failed | That step turns red with the server's own sentence. **Try again**, **Copy my folder instead** (only where that is possible), **Change the setup** (the form as it was filled in, images too) |
| The VM is ready without its skills | "Its skills had not arrived." **Start without them**, **Stop** |
| YOLO cannot be used in that VM | Why. **Start, asking me first**, **Stop** |
| The VM lacks the chosen agent | Which agent is missing. **Change the setup**, which keeps that VM for the next start |
| The controller restarted under an open page | "reet restarted while this was starting." **Change the setup** |
| A page is opened for a start that is no longer held | "reet no longer holds this start. If its session began, it is under Sessions." and that link |

The three pauses exist in the browser today and stay, because each one would otherwise start something the person did not
ask for.

**What is kept, and for how long. (my call)**

- A start that failed is kept for 24 hours, or until the person dismisses it, with its prompt, choices, images and held
  messages. So it can be tried again from any device.
- A pause waits two hours, and its VM is not cleaned up meanwhile. Unanswered, it becomes a failure that says so.
- Where the VM was made before the start failed, **Try again** and **Change the setup** start in that VM. If the ordinary
  clean-up has removed it by then, a new one is made and the page says so.

**Stop** by step:

- **Machine and Code, in a new VM:** the VM is removed. If the machine is still making it, it is removed once made, and
  the page says "Stopping…" until then.
- **Code, on the machine itself:** the clone finishes and no agent starts. The clone is a temporary project, as every clone
  made for a start is, so the page says that reet removes it once it has been unused for a while.
- **Skills, or a pause:** the VM is removed. It holds no work yet.
- **Agent or Shell:** Stop is not offered. It takes seconds, and the agent may already have the prompt. The session's own
  End takes over.

## How it is built

- **One server start.** `sessionStartInput` gains what the browser's create carries today: title, structured or terminal,
  YOLO, trust, resume options that a start can have, provider, worktree and base choice, linked projects, images, and "a
  plain shell". What `terminalCreate` does after decoding (resolve, linked projects, wake a kept VM, create, audit, and
  its refusals with their codes) becomes one function that both the route and the start call.
- **YOLO stays the person's.** Only the signed-in browser route may carry YOLO or trust. MCP, Gaffer and the machine
  command keep asking, whatever they send, and keep their answers as they are.
- **Starts made outside the browser** (MCP, Gaffer, the machine command) get the sidebar row, the page and Stop. They never
  pause and never notify: whoever asked is told, as now. **(my call)**
- **Steps.** The start keeps an ordered list of steps, each with a state and when it began and ended, made from the clone
  job's stages and the machine's launch stages. The server names steps; the browser words them.
- **Routes**, under the same access as terminal sessions: start one, read one, send it a message, answer a pause, stop it,
  try it again, dismiss it. Reading one gives its owner back the prompt and choices. Trying again makes a new start, with
  a new request id, from what the old one holds. The session listing also returns the account's unfinished and failed
  starts, so the sidebar needs no second poll.
- **Starting in a VM that is there.** The browser's start may name one of the person's own VMs, as the create route accepts
  today when the form tries again. The form still never lists a VM to pick, and the other callers stay refused, as now.
- **Asking twice is safe.** The browser chooses the request id. The same id always answers the same start and never makes
  a second VM, as now.
- **What is held.** A start's prompt and messages stay in the server's memory and go with it. Images wait in temporary
  files, at most the form's own 50 MB for one start and 200 MB for one account, where the oldest failed start's images go
  first. They are deleted once sent, and otherwise with their start. None of it reaches the database, the audit log or a
  backup, and files left by a restart are cleared when the server starts.
- **The address.** `/sessions?view=terminal&agent=…&start=<request id>`, replaced by the session's own address when it
  starts, so Back leads to where the person came from.
- **Notification.** One new kind, "A session could not start", in the notification centre, for a browser's start that
  fails or pauses when no page has read it for ten seconds. It opens that start's page. No email by default. A start that
  works says nothing: the agent's own signals take over. **(my call)**
- **Factory.** `PipelineVMs.Make` also reports the clone's stages, and the pipeline's VM record keeps the step and its
  times. Nothing else about how the Factory runs changes.
- **Desks.** Start an agent on a desk shows the same card in the dialog until the session exists, then puts it on the desk
  as now. Leaving early leaves the session under Sessions. **(my call)**

## Order of work

Each part stands alone, is checked in light, dark, 390 px and desktop, and can be merged by itself:

1. The form: layout, the plan in its footer, the approvals wording. Browser only.
2. The server start: the fuller input, steps, stop, pauses, messages, listing. No visible change.
3. The agent session's page and its sidebar row, and the start form using it.
4. The terminal.
5. The Factory.

## How it is checked

- Go: a start that outlives its request; the same id twice makes one VM; Stop at each step removes what it says; each
  pause; YOLO refused from every route but the browser's; a refusal from the start reads the same as from the create
  route; images deleted on success, dismissal, stop and expiry; a paused start's VM outlives the clean-up; Try again uses
  the VM that is there; a start from MCP neither pauses nor notifies.
- Browser suites, extending `start-agent`, `vm-start`, `vm-session`, `terminal-start` and `launch`: leave and come back;
  reload during each step; a failure and Try again; a held message arriving after the prompt; phone and dark.
- By hand, on a real machine with VMs: one agent, one terminal and one two-pipeline outcome, with a page closed during
  each clone.

## Left to the builder

Names of routes, types and components; how the steps are stored in memory; how often a page asks; whether the card and the
Factory's band share a component; exact wording, within the house style.
