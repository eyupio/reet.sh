# Factory

The **Factory** is where you track the work you hand over to [Gaffer](gaffer-ai.md). You say what you want
done, Gaffer proposes the work as pipelines, you edit and approve the plan, and the controller runs each pipeline
stage by stage. Factory is a tab beside Home on a controller with accounts sign-in, for any account that can start
sessions; a read-only account does not have it. Before the first outcome you need a connected machine, a project and a
default Gaffer provider, and the page lists whichever is missing under **Three things and you're in business**.

Every stage of a pipeline is an ordinary agent session on the project's machine. The stage in hand is listed in
[Sessions](session-board.md) marked **Factory · stage n of m**, and you can open it and type in it; the stages the
Factory has finished with are left to the pipeline on this page, so they do not clutter Home or Sessions. In a git project
each pipeline works in its own [worktree](terminal-worktrees.md). Gaffer follows each stage as it follows any session
it looks after. It reviews and hands over; it cannot merge, run commands or answer approvals. Opening the Factory page
starts nothing and makes no model request.

## Outcomes and pipelines

An **outcome** is what you asked for, in up to 4,000 bytes of plain text, in one project. A **pipeline** is one piece
of that work, with its own title, brief and stages. Pipelines of an outcome run side by side and cannot see each other.

Choose **New Factory outcome** in Factory or **Deliver a change** on Home. Both open the same full page.
To carry an opening prompt across from an agent session, choose **deliver it as a reviewed change** before starting.
Your words and project go with you. You can also start from a saved template.
You can use **Back to pipeline** from Confirm to
change the plan. If you return to the first step, **Resume pipeline edits** restores your work while the source
and project are unchanged. The draft lives in the open page. Refreshing starts a fresh review and never starts work;
the browser asks first, also when only the outcome, your task or a pasted work order is written or an image is attached.
Adding to an existing outcome keeps its own decision and approval settings.


1. Write the outcome and choose the **Project**, or **A repository from GitHub…** to have a connected machine clone
   one as a [temporary project](projects.md#temporary-projects). Choose the **Agent**, and a **Model** and **Effort**
   if you like, and how many pipelines Gaffer may propose under **Sessions** (up to five).
   Open **Advanced settings** to check where the outcome runs. Where the machine offers
   [reet microVMs](reet-microvms.md), **In a reet microVM** is selected first. You can choose **On the machine**
   if the host allows it. Each pipeline then gets a microVM of its own, made when
   its first stage starts and kept for its later stages. It clones the repository from GitHub (a saved project's own,
   or the one you named). Only the agents in the microVM's template are there, so a stage whose agent is not fails with a
   sentence naming it. Approving is refused when the machine has fewer free places than the plan has pipelines, or
   when a stage merges and the machine hands its VMs no `GH_TOKEN`. A pipeline waits, and says so, if the places are
   taken by the time it starts. YOLO keeps the same gates in a microVM, which follows its host's YOLO setting.
   An outcome started here from a work order or a template runs on the machine itself, unless the project is set to
   [Only in a microVM](projects.md#only-in-a-microvm). One started over MCP can [ask for
   microVMs](reet-microvms.md#from-claude).
2. Choose **Ask Gaffer for a plan**. Gaffer's default provider is sent what you typed and the project's name, nothing
   else, and proposes the pipelines. **Write the plan myself** skips this.
3. Review the plan. It opens on a short sheet: the pipelines, whether they can start, and what they may do. If it is
   right, go straight to **Review**. **Edit the plan** opens the full plan: edit any title or brief, add or remove a
   pipeline, and tick the stages each runs through. **Reply to Gaffer** asks for a revised proposal. A plan that
   something holds opens in full by itself.
   Under **Acceptance criteria** you can write what must be true for a pipeline to count as delivered, up to ten
   one-line criteria of up to 240 bytes each. A pipeline with criteria stops for a [delivery review](#delivery-review)
   before it merges or finishes; one without them runs as before.
   Each stage also says what it will run on, and **Launch readiness** above **Approve and start** sums that up. See
   [Before you approve](#before-you-approve).
4. Set **Approvals**, **When a stage stops**, **Merge** and the limits, described below, then choose **Review**. The first
   three are always open. On the sheet, **Change** beside the limits opens limits, reports and trust in place, and **Done**
   folds them away.
   Check the project, machine, stage assignments and permissions on Confirm. The three choices are open there as well, and
   one changed there needs no step back. **Approve and start** launches the plan.
   With several pipelines, each one's stages are folded under **Who does each stage**. They open by themselves when a
   stage will start on something other than what you chose. The buttons of every step stay at the foot of the window.

Nothing starts until you approve. After that the controller does the starting and the moving on, so you can close the
browser.

The Factory then opens on the outcome's first pipeline. If an image could not be attached, it says which. **Start
template** opens it in the same way, and so does a work order that only adds pipelines, on the first one you added. Two
kinds show a page of their own before that: an outcome that [your agent
controls](#review-before-handing-over-to-an-mcp-agent), with the prompt to copy, and a work order that tells an agent
something or sends a stage back, with what was done line by line.

### While a pipeline starts

From its turn until its first session is there, a pipeline is **Starting**, under **Working**. Its detail says **Getting
ready for Code**, or whatever its first stage is.

- In a [reet microVM](reet-microvms.md#factory-outcomes) it goes through four steps: **Machine** makes the microVM,
  **Code** clones the repository, **Skills** fetches yours and **Agent** starts the agent. Each says what it does and how
  long it took. In the list, a bar with a part for each step and the sentence of the one at work stand in place of the
  stages. The pipeline's later stages use the same microVM.
- reet makes one microVM at a time, for every outcome. A pipeline that has to wait for that says **Waiting for its turn to
  make a microVM.**
- On the machine itself a start takes a few seconds and has no steps.
- Under it is what the agent will be told first: the pipeline's brief, as you approved it. **Read the whole brief** opens
  all of a longer one.
- **Stop starting sessions** is there as well as in the outcome's menu.

A pipeline whose first stage, or any later one, could not start is **Failed**, under **Waiting for you**, and says why; one
whose microVM could not be made marks the step that failed. **Try again** is described under
[Stopping, retrying and sending back](#stopping-retrying-and-sending-back).

### Before you approve

When the plan opens, reet reads the machine again and asks it which agents are signed in and how much of each plan is
left. A machine that cannot answer is a state on the stage, not an error. **Launch readiness on** the machine, at the
head of the pipelines, counts the stages that are ready and how many have something to look at or cannot start. Under
the count each cause is said once, with who it affects: **Every stage** for a machine that is not connected, otherwise
the crews it is on and the stages they do, such as **Heavy and Standard crews, used by Code, Review and Test**. Its word
is **Cannot start**, **Look at** or **Note**. A tier whose agent is not on the machine says only that: its model, effort,
sign-in and backups do not matter until that is fixed. A cause on a tier has **Choose who does what**, which opens the
crew editor and puts you on the first affected tier's agent.

Each stage, and each part of a split stage, is one line: a mark, the agent, model and effort it will run on, and where
the choice came from. **✓** is ready, and says nothing more; **!** (**Look at**), **✕** (**Cannot start**) and **…**
(**Reading**) carry their word. The source is your **Saved crew** for that tier, **Your choice** made on this page, or
**Outcome's agent**, which is the outcome's own agent because no crew is saved for the tier or because the saved agent is
not on this machine. A model or effort you left to the agent reads as a choice: **Agent's default model and effort**. It
runs on the model you starred as that agent's default, and the effort saved beside it when the machine lists that effort
for the agent's chat; where you starred none, it is the agent's own. A Cline model belongs to a billing source, so when
you have saved a source the starred model is filled only for a stage that runs on that source.
Under the line are the backups, folded until you open them:

- **Backups: …**, in the order tried, with what each will do. It **can take over** when balancing can move a stage
  onto it. Otherwise it **takes over only after a usage limit**, or **balancing will not use it**, and the line says
  why. Balancing moves a stage to a backup only when the first choice's plan figures are less than six hours old and
  low, the backup is signed in, and, if it has figures, has more of its plan left. A backup on the same agent shares
  that agent's plan, so it is not balanced onto. A backup whose own figures are old or absent takes over without a
  comparison, and is not something to look at. A backup whose agent is not on the machine is passed
  over, both when a plan runs low and after a usage limit. After a usage limit the next backup is tried whatever its
  sign-in, so one that is not signed in is likely to be refused there. Both are something to look at, and the folded
  line counts them. Backups that fail for the same reason are said together, and a
  backup on the first choice's own agent is not said again when that agent's missing sign-in already is.

Sign-ins are read from the machine's last answer even when the latest read could not be made; only that read is then
said to be old. A machine that does not report an agent's sign-in (Cline, for one) is noted once, naming every agent it
holds for, and never counted as a problem. Things still being read, such as a model list, are shown as being read, not as a problem.

Below the pipelines, **Skills each stage will carry** lists the skills each stage would be given if you approved now:
from the plan or pathway, the crew's verify skills, pins and tags. It is read again a moment after the plan changes
(`POST /api/v2/gaffer/outcomes/check`), is read-only and saves nothing.

A model that the machine's list does not have, a list read more than a day ago, a model list or effort levels the machine
could not give, a missing sign-in and sign-ins the machine could not read are each worded differently, with when the
list was read. A saved effort that the machine does not offer is shown as the saved crew's, with the note that the stage
starts on the nearest lower level the agent offers, or on its default effort. Where the model or effort was not checked against the machine, a note says so:
an agent that does not offer the model stops the stage when it starts; otherwise the [Applied line](#the-page) on the
running stage says what it is running on.

Warnings never stop you. **Approve and start** waits only when a stage's agent is not on the machine now, or the machine
is not connected, and the reason is beside the button, with the crews to change under **Choose who does what**. When
the reason clears, the same place says **Nothing is holding the plan now.** While a stage cannot start the machine list
is read every ten seconds, so Approve clears when the machine comes back.

The server judges the same thing before it saves a start, added pipelines or a template launch, whoever asks: a stage
whose first-choice agent the project's machine says it cannot run is refused, with the stage, the pipeline, the agent and
what to change, and nothing is started or added. That covers the stages your saved crew does and the Verify stage your
criteria add, which the plan and **Add pipelines** show before you approve, on a pathway too. A missing backup holds nothing, a pipeline in a microVM is not judged on the machine's agents
(the plan and **Add pipelines** say when the machine itself lacks one, and that the microVM is not checked), and work for a
machine that is not connected waits for it. An agent the start itself names is judged on the machine's last report even
then. After installing an agent on a connected machine, run `reet agent restart`
there so that the machine reports it.

## Work orders from another agent

A **work order** is a plan written in reet's own format by an agent outside reet. Use one when you have already worked
out the plan with that agent, in your editor or another chat, and do not want to describe it again to Gaffer. The work
order names the objective, the pipelines, their stages and the acceptance criteria. reet reads it, shows it as the plan
review, and starts nothing until you approve.

### Getting an agent to write one

In **New Factory outcome**, choose **Bring a plan from your agent**. Choose a project and enter your task.
Use **Inspect full prompt** to read what will leave reet. Choose **Copy the prompt**, give it to your agent and paste
the work order it returns. After copying, you can leave the page. This browser remembers the project until a work order
is read, or you choose **Describe it to Gaffer**. A work order pasted into the outcome box on the Gaffer side is read
too. The prompt holds:

- one line that runs `npx skills use` for this controller's `factory-contract` skill, which tells the agent the format;
- one line asking the agent to write a work order for the task at the end of the prompt and give it back in one code
  block, and to ask you for the task if it is empty;
- a short **Context** block: the name of the project chosen on the page (left out when none is chosen), the names of
  your [pathways](#pathways) that are on, one to a line, and which tiers have a saved crew;
- a **Crew you can suggest** block: for the project's machine, each agent that can run a Factory chat there, with the id the work order uses, up to twelve of its listed models (your favourites
  first, then `and N more`) and the efforts it offers, and a line telling the agent to suggest only from this list.
  When no project is chosen, or the machine has not said what it can run, the block is one line telling the agent to
  leave the crew out;
- an empty **Task:** line at the end, for you to write the task after it before you send the prompt.

Nothing else about your account is in it: no pathway prompts, no keys, nothing about plans, usage or who is signed
in. Where the browser will
not copy, the prompt is shown for you to select and copy. The agent fetches the skill from your controller's address,
so an agent running somewhere else cannot reach a controller on `localhost` or a private network; the page says so
when that is the case.

### Pasting it

Paste the work order the agent gives you into the outcome box. The page says whether it is a work order for a new
outcome or one that adds to an outcome already running, and **Read the work order** replaces **Ask Gaffer for a plan**.
Reading one makes no model request.

A work order with problems is not started. The problems are listed, each as `Line n: …` with what to change, and you
can fix the text or ask the agent to. A clean one opens the plan review filled in: the pipelines, their stages, tiers
and parts, the acceptance criteria, and the project it names. If it names a project you do not have, the plan does not
open: the project is cleared for you to choose, and reading the work order again runs it in your choice. A pathway it
names must be one of yours that is switched on; if it is not, that is a problem like any other, and the problem lists
the pathways that are on.

A clean work order opens on a **pipeline review** sheet. **External contract** means an agent wrote the plan.
The decision setting says whether you or Gaffer decide when a stage stops. **MCP handoff** lets a connected agent
start and direct the work itself.

Check the objective, machine and readiness above the pipelines. Each numbered row shows the agent, model and
reasoning effort for one session. A split stage has a row for each part. Choose **Edit** to inspect backups,
change the worker or select skills. Choosing a custom worker replaces the inherited assignment and its tier backups
for that row. Choose the original assignment again to restore inheritance. **Done** closes the editor. Changes apply
to the draft as you make them. Expand the acceptance criteria to check what the pipeline must deliver.

Choose **Edit multiple stages** to change several assignments together. The first stage starts selected.
Tick individual stages or parts, or select a tier across all pipelines. Choose an agent, model and effort.
Review the selected rows and any backups they lose before choosing **Apply**. Cancel to leave the plan alone.
The machine supplies the available choices. If it reports incompatible assignments, you can select those rows
together. A suggested alternative still needs your approval.

**Undo** reverses the last assignment change while the pipelines are otherwise unchanged. **Reset pipelines**
restores the original pipelines, including briefs, criteria and split parts. It leaves the current pathway choice,
crew and launch permissions alone. Neither action updates your saved crew.

**Change** under decisions opens the review limits, reporting, merging and folder trust. You choose approvals,
including whether to confirm YOLO. A work order cannot grant these permissions. **Edit the plan** opens the full
editor with your changes. Both views lead to **Confirm**. You can go back to the same stage list before approving.

The sheet steps aside by itself, and the full review opens with one line saying why, when the plan needs something the
sheet does not offer: a stage cannot start, Google Antigravity needs folder trust, what the machine can run could not
all be read, or your saved crew could not be read. Anything else that holds Approve is said on the sheet, and **Edit
the plan** becomes its main button.

The full review opens on one line saying what was read: how many pipelines, stages and acceptance criteria, which tiers
had a crew suggested, and which of those had backups named. A plan from a work order has no reply to Gaffer and no
**Decline proposal**: no model is asked anything from it. Review and approve as for any plan.

If the work order suggests a crew, the stages show **Suggested by the work order**. It is for this outcome only.
**Use my saved crew** puts yours back. Your saved crew is never changed, and **Launch readiness** still says what the
machine cannot run.

A suggested tier keeps the backups you saved for it, except one that is the suggested first choice itself. The work
order may name its own backups instead (`crew: heavy=claude/opus/high > codex > opencode`); then they replace yours for
that tier, and the crew's **Backup** line says **Backups named by the work order, for this outcome only**. Kept ones
say **Your saved backups for this tier are kept**. Change a backup and it is yours again.

Each member is `agent`, `agent/model` or `agent/model/effort`. A model may hold slashes, as OpenCode's do:
`opencode/anthropic/claude-sonnet-4-5/high` is OpenCode on `anthropic/claude-sonnet-4-5` at high effort. With three or
more parts the last is the effort only when it is one of the efforts agents offer (`low`, `medium`, `high`, `xhigh`,
`max`, `ultra`; the crew list says which each agent has); with two, the second is always the model. `default` is never
an effort: leave the effort out, and the stage gets the effort saved beside the agent's starred default model when the
machine lists it, else the agent's own. A last part that is not an effort is read as part of the
model, so a mistyped effort such as `codex/gpt-6.1-sol/extreme` becomes the model `gpt-6.1-sol/extreme`: the check says so
in its notes, with the line, for an agent whose efforts the crew list gives, and the start still goes ahead as written.
An empty part between slashes is a problem with its line.

A work order may give a tier its reason, in brackets: `tiers: code=heavy (parses untrusted input)`. The reason shows
beside the stage as **Suggested by the work order**, and on the Factory page once the outcome runs as **The work
order's reason**, never as Gaffer's assessment.

### What stays yours

reet never takes these from a work order. You choose them during review.

- YOLO
- folder trust
- a merge that happens by itself
- Gaffer taking the decisions
- the review limits

### Giving the work back to your agent

Each outcome's detail has a **Work with your agent** row with **Copy for your agent** and **Paste a work order** side by
side; **Copy for your agent** is in the outcome's **⋯** menu too. It copies a **work report**: the outcome's state, each
pipeline stage by stage, the handover notes the stages left, and the acceptance criteria. Give it to your agent so it
knows where things stand.

For a pipeline waiting in or past its [delivery review](#delivery-review), reet asks the pipeline's machine for the
criteria as the delivery review does, and the report says `Statuses are live, read from the branch just now.` Where
the machine cannot be asked, or the pipeline is not there yet, that pipeline's criteria are as last recorded, and the
report says so. A recorded criterion reads `unverified` when work has started again since it was checked. That is not
a failure. Reading live can take a few seconds; the button says **Copying…** meanwhile, and the copy still lands on
the clipboard.

### Continuing an outcome

Your agent can answer a work report with another work order, one that names the outcome. Paste it into **Paste a work
order** on the outcome, or into **New Factory outcome**, and reet opens it as **Add to “<objective>”**. **Approve and
add** adds the pipelines to the running outcome. A work order cannot change the outcome's crew or settings. If the
outcome finishes or stops while you read, nothing is added, and the dialog says to ask your agent for a work order
without the `continues` line instead.

Pasted on the outcome, a work order without a `continues` line is taken as adding to that outcome, and the dialog says
so before you read it; its `crew` line is left out, with a note. One that continues a different outcome is refused,
naming it, and so is one whose `project` line names a project other than the outcome's: paste that one into **New
Factory outcome** instead. From the outcome, a work order only ever adds to that outcome; nothing else opens. **Paste a work order** is offered while the outcome is running, not once it has finished, stopped or been
archived.

#### Telling and sending back

A work order that continues an outcome may also correct pipelines that are running: `## Tell: <pipeline title>` with
what to tell its working agent, and `## Send back: <pipeline title> / <stage>` with why. Nothing is applied by pasting.
Each shows as a row with its own tick, beside the stage the pipeline is at as reet read it, and the text in full. A
work order with only these shows no pipelines, and its button reads **Approve 2 actions** (or however many are ticked).

**Approve** applies the ticked ones through the same calls as the Factory page's own buttons: send backs first, then
tells, then any new pipelines. Each is tied to the stage you were shown. If the pipeline has moved on since, that one
is not applied, and the others still are. A merge that has not started yet can be sent back too, until it starts. A list then says what was done (✓) and what was not (!), with the reason.
A title two pipelines share, a stage the pipeline has not reached, a pipeline waiting for its delivery review (for a
send back) and a YOLO outcome are problems, each with its line, and nothing opens. Moving on, retrying, stopping and
merging stay on the Factory page.

A connected agent can do the same over MCP; see [Read and steer the Factory](mcp.md#read-and-steer-the-factory).

### The crew over MCP

An agent connected over MCP reads the same crew list with `reet_list_crew_options`, and can page through every model of
one agent there with the efforts each takes. A work order it starts with
`reet_start_outcome` has its crew applied only when you allow that connection to: **May choose the crew for Factory
work**, under **Account → MCP access**, beside **May approve Factory merges**. It is off until you turn it on. With it
on, every agent, backup, model and effort in the crew must be one the project's machine can run, or the start is
refused and nothing starts; the crew is for that outcome only, your saved crew is never changed, and Activity records
that the connection chose the crew. With it off, the crew is not applied, the saved crew decides, and the answer says
so; a saved crew that puts a stage on an agent the machine cannot run is refused too. The same switch lets the connection change the agent, model and effort of a stage that has not started with
`reet_set_pipeline_stage`, under the same limits, and choose or remove a skill on a stage that is not done with
`reet_choose_stage_skill`; without it those tools are refused and nothing changes. A read only connection never has it.

### The format

The agent reads the full contract from the skill at `/eyupio/factory-contract` on your controller. The same skill is
also served at the fixed address `/skills/integrated-outcome`, for a tool that wants one address that does not name an
account. This is a worked example:

```markdown
---
reet: work-order/1
objective: Add CSV export to the reports page
project: reports-api
crew: heavy=claude/opus/high, standard=codex
---

## Pipeline: Export endpoint

stages: plan, code, review, test, pr
tiers: code=heavy, review=standard

Add GET /reports/{id}/export.csv … (the brief: self-contained prose, any Markdown,
up to the first ### heading)

### Part: code / Streaming writer
tier: heavy

Write rows as they are read, never the whole file in memory.

### Part: code / Endpoint and auth

Wire the handler and reuse the report's read permission.

### Criteria

- An export of 10,000 rows finishes in under 5 seconds
- A reader of another team's report is refused
```

| Header key | Meaning |
| --- | --- |
| `reet` | Required. `work-order/1`. |
| `objective` | Required, unless `continues` is given. The outcome in plain text. |
| `project` | Optional. A project's name. No match is not an error: you choose the project. |
| `crew` | Optional. A suggested agent, model and effort per tier. |
| `pathway` | Optional. The exact name of one of your pathways. |
| `continues` | Optional. The id of a running outcome, from its work report. With it, `## Tell:` and `## Send back:` sections may correct running pipelines. |

## Let your own agent run it

Instead of Gaffer, an agent outside reet can decide when each stage is done. It is the outcome's **controller**. The work
still runs on your machines with your crew; the controller does none of it. It starts the outcome, reads each stage as
it stops, then moves the pipeline on with a handover, sends it back with a reason or tells the working agent. Gaffer's
model is not called for that outcome. The agent can connect over MCP or use the
[JSON API for external harnesses](mcp.md#json-api-for-external-harnesses).

To set it up:

1. Under Account → MCP access, turn on **May control Factory outcomes** under **Factory access**. It is off until you
   turn it on, applies to every Read & manage connection of your account, and never to a read only one. Give the
   agent a connection of its own: a working agent on your machines that shares it could steer its own stage.
2. In **New Factory outcome**, choose **Let your agent run it**, choose a project and enter your task.
   Choose **Copy the prompt** and give it to the agent. The prompt runs `npx skills use` for this controller's `factory-controller` skill and carries
   the same Context and Crew blocks as the work-order prompt. If the switch is off, the page says so and
   links to Account → MCP access.
3. The agent starts the outcome with `control: true`. It is refused, and nothing starts, without the switch, and
   together with Gaffer deciding, reports by itself or YOLO.

### Review before handing over to an MCP agent

For a reviewed launch, choose **Bring a plan from your agent** and ask for a work order. Paste it, review the
assignments and choose **Review**. At **Confirm**, choose the agent under **Who controls the outcome?** This
option appears when a management connection can control Factory outcomes. The work order cannot choose its
controller. The direct **Let your agent run it** route above still allows a start without this browser review.

For the reviewed handoff, choose **Ask me** for approvals, **I decide** for when a stage stops and **Wait for me** for
the merge. Turn off automatic reports. Extra folder trust and image attachments are unavailable on this route. The
machine must be able to run the chosen crew with those settings. Wait for the contract check, then choose **Approve and hand over**.
If the plan or the connection changes, review it again. Choose **Copy controller prompt** and paste the prompt into
the selected agent. It includes the outcome ID and tells the agent to carry on with that outcome.

While it controls an outcome, the Factory list shows a pipeline waiting on it as **With your agent**, and the detail
has a **Controlled by** line with when it last acted. The **What Gaffer decided** row becomes `What <name> did`.

If a stage has waited on the agent for 30 minutes with no call from it on that outcome, the pipeline moves into
**Waiting for you** with **Take control** and **Copy controller prompt**, which wakes your agent where you paste it. The
agent keeps the seat until you take it, and its next action puts the pipeline back with it.

**Take control** (on that line and in the outcome's **⋯** menu) ends the agent's control. Nothing running stops. Choose
**I'll decide** or **Gaffer decides**, which is not offered if Gaffer's provider is off. Control also falls back to you
when the connection is revoked, paused, expired or made read-only. YOLO cannot be turned on while an agent controls an
outcome: "Take control first: your agent controls this outcome."

What stays yours: YOLO, folder trust, merges (approving one still needs **May approve Factory merges**, and the agent
is told not to unless you asked), a merge that happens by itself, and the review limits. Answering stage agents and
deciding deliveries keep their own switch; without it the controller leaves those to you.

## The page

What needs you from the Factory is also in [Home](session-board.md)'s **Waiting for you** list, mixed with your
sessions, each with the same buttons; **Details** there opens the pipeline here. The bell counts the same things.

The page is a list of pipelines from every outcome, and the detail of one pipeline. The line under the title counts
what is **waiting for you**, **working** and **finished**. The list has four sections:

- **Waiting for you**: every pipeline that needs you, one whose next stage could not start included, the longest waiting
  first.
- **Working**: pipelines that run by themselves or wait their turn.
- **Finished or stopped**: pipelines that finished or were stopped. **Archive all … finished outcomes**, there when two or
  more can go, leaves out an outcome with a pipeline that could not start: archive that one from its own page.
- **Other sessions**: sessions you started yourself, the ones Gaffer looks after and the running chats it does not
  yet. A stage session's own goal is drawn with its pipeline, never here; the goals left when an outcome is deleted or
  older than this page reads stay hidden as markers and are not listed unless they need you.

A section opens and closes, and your browser remembers which are open. The first time only **Waiting for you** is
open. **Other sessions** also opens by itself when a session in it needs you, and then stays open for the visit
until you close it, so answering the last one does not close it under you. A closed section still says what is in
it: how long the oldest has waited, or the first titles.

A pipeline's status is **Decision**, **Approval**, **Delivery review**, **Ready to merge**, **Merge waiting**, **Agent stopped** or **Failed** while it waits
for you, **Starting**, **Running**, **Waiting for checks**, **Remote sessions off** or **Waiting its turn** while it works, and **Finished** or **Stopped** once it ends. Each item in
the list shows its status, its title, the outcome it is for and its stages.

- On a wide screen, 1100 pixels and over, an item is one button with its stages as dots and a caption such as
  "Review · 4 of 8 · next Test". Choosing it shows the pipeline beside the list.
- On a tablet each stage is named. On a phone the stages are circles with a caption such as "Review in hand · Plan,
  Design, Code done · next Test".
- On a tablet or phone an item that waits for you also says why, or what Gaffer recommends and why. It has one filled
  button for what it most likely needs, such as **Have Gaffer look again**, **Approve the merge** or **Try again**, and
  an approval has **Allow once** and **Deny**. **Details** opens the pipeline with its other actions, and **Open the
  session** goes straight to the stage's session to read what its agent did; both are plain underlined links beside the
  filled button. A stage whose agent reports what it is doing says so ("Agent: working · last active 2 min ago"). When
  Gaffer's own review failed, the chip says **Review failed** and the reason sits in a red-tinted panel marked with !.

On a wide screen the first pipeline waiting for you is open beside the list when the page opens, or else the first
one working. The detail has the outcome, the pipeline's title and status, **Open session** and the outcome's menu
(**⋯**). Under them are the pipeline's stages and, when it waits for you, what is waiting. Then come closed rows, each
showing its headline: **Gaffer's report**, **Usage and budget**, **What Gaffer decided**, **History** and **Settings
for this outcome**. One bar at the foot, **What do you want to do?**, holds everything you can do to the pipeline.

Where the machine can read GitHub through its GitHub CLI sign-in, the detail also shows a **GitHub** block for the
pipeline: the pull request's number, state and link, what its CI checks are doing, how long the run has taken, and how
many of Gaffer's decisions put a stage right. **CI stages** opens the list of checks with each state and a link to it.
The figures come from the session in hand, whose folder and branch the pipeline shares, and are silent when GitHub
cannot be read. A finished pipeline links its pull request beside **Check the result**. When its machine cannot be asked,
a microVM that was destroyed say, the link is the address its handovers name. A finished outcome's bar offers **Archive outcome** and **Delete outcome…**; **Delete** still asks
first, and the outcome's menu keeps both choices. A finished pipeline whose outcome is still on the line offers
**Archive pipeline** and **Delete pipeline…** instead, so it can be put away on its own.

On a tablet or phone **Details** opens the pipeline as a screen of its own. **‹ Factory** goes back to the list, and so
does the browser's Back button. A pipeline opened from Waiting for you says where it is, such as "2 of 3 waiting for
you", with buttons for the previous and the next. The chosen pipeline is kept in the page's address, so a reload or a
shared link opens it again.

On a wide screen the **Projects** panel is down the left side, and each project says how many of its pipelines are
waiting and working. Choosing a project shows only its pipelines, and a new outcome then starts in that project;
**Show all projects** goes back. On a tablet or phone the **Projects** button opens the same choice.

The detail's rows hold the rest:

- **Gaffer's report**: **Ask Gaffer for a report** is one request to Gaffer's model for a report across the outcome's
  pipelines. A report may suggest pipelines to add; tick the ones you want and choose **Add 1 pipeline** (or **Add 2
  pipelines**, and so on). Nothing is added unless you approve it, and added pipelines never merge by themselves.
- **Usage and budget**: what this pipeline and the whole outcome have used. Reviews and time left in the stage in
  hand, Gaffer tokens, agent tokens, context left, the number of pipelines and the budget per stage. **Review goal**
  (**Goal and limits** while the pipeline waits for you) opens the stage's goal and limits.
  Once the pipeline is finished, it also says what the work took: the time from its first stage starting to its last one
  done, how much of that it waited for you, how often it was sent back and by whom, and the cost its agents reported. The
  figures come from the activity log. Where the log or an agent did not say, the page says so, and a cost names how many
  sessions it leaves out. The cost is the agents' own figure, not a bill. The same figures over every pipeline that finished
  in a period are under **Factory** on the [Usage page](usage.md#factory).
- **What Gaffer decided**: the decisions Gaffer took for this outcome, described below.
- **History**: what happened to the outcome's pipelines, newest first, including what was done over MCP. It is read
  again each time you open it.
- **Settings for this outcome**: the run's mode, this pipeline's **Merge**, its pathway and **Reports**, to read.

**How the run works** is under the stages, always in view while the outcome is unfinished: **Approvals** (**Ask me** or
**YOLO**), **When a stage stops** (**I decide** or **Gaffer decides**) and **Merge** (**Wait for me** or **By itself when
green**), the three choices you made at the launch. Turning YOLO on asks you to confirm first and sets all three, so the
run goes to merged without you; each can then be changed on its own, with one press. The first two are for every pipeline of the outcome and Merge is for this one. On a phone they follow
what waits for you.

The outcome's menu holds **Stop starting sessions** while it is starting and **Stop following** while it is
unfinished. A finished outcome has **Archive** and **Delete** there instead, and an archived one only **Restore**.

## Stages and what runs in each

A pipeline runs through the stages you ticked, in this order: **Plan**, **Design**, **Code**, **Review**, **Test**,
**PR**, **Babysit**, **Verify** and **Merge**.

- A pipeline with acceptance criteria always has a **Verify** stage, after its work and before its merge, added when
  you did not tick it. A fresh agent checks the finished work against each criterion and says, by number, whether it
  passed, needs work or cannot be checked, and what it looked at. It is told to change nothing. A delivery is never
  sent back to it. When Gaffer hands the stage over, each verdict becomes evidence in the
  [delivery review](#delivery-review), by **Gaffer verify**, at the commit the machine reports then.
- The verify agent runs with the skills chosen for it, the most specific first: the pipeline's own, then its
  pathway's verify stage's, then **Verify skills** in [your Factory crew](#your-factory-crew) (up to 2), then a
  skill you pinned or tagged for verify. With none of these it runs on its instruction alone.

- Every stage runs in an agent session of its own, in the pipeline's folder and branch. It starts from that stage's
  instruction and the handover of the stage before. The earlier stage's session is ended and its history kept.
- When the working agent's reports show the stage's deliverable is done, Gaffer hands it over with a summary and the
  controller starts the next stage you approved. Gaffer does not choose the next stage, its agent or its model.
- Every stage but merge is told not to merge.
- A stage can be **split into parts**, by Gaffer in its plan or by you with **Split into parts**. Each part has a name,
  a brief and a tier of its own, and the parts run one after another, each in its own session. **Do as one stage**
  undoes a split. The pull request, babysitting and merge are never split.
- Each stage has a budget of Gaffer's reviews and hours, set under **Change limits** when you approve: 12 reviews over
  24 hours unless you change it, from 1 to 48 reviews and 1 to 168 hours.

In the detail's stages a tick is a finished stage, a ring is the stage in hand, **!** is waiting for you, **×** has
stopped and **»** is a stage you moved on yourself. Pick a stage to see its facts. The stage in hand shows its agent,
how long it has run, what its agent is doing now, Gaffer's reviews and Gaffer's latest review. A finished stage shows
who did it, with its tier, agent, model and effort, how it ended and its handover. A stage to come says who will do it.

Once a stage's session is running, the controller asks the machine what it is on and shows it on the stage's
**Applied** line: **Confirmed**, **Not as chosen** (naming what differs) or **Not checked**. A finished stage keeps it.
Nothing is stopped by a difference.

An effort the stage's agent does not offer for its model does not stop the stage. Where the machine's report lists the
agent's levels, the stage starts on the nearest lower one (max becomes high when high is the heaviest offered) and its
facts say "high effort (max is not offered)"; with no lower level listed, or when the agent refuses the level at the
start, it starts on the agent's default effort and its facts say "agent's default effort (max is not offered)". Either
way its **Applied** line is **Confirmed** with the reason. A model the agent does not offer still stops it. **Try again** and **Send back** ask for the effort
again, except while an earlier start of that stage is still unanswered; so do Gaffer's own decision to run a stage again
and the restart of a stage on its backup.

## Your Factory crew

The crew says which agent does a stage. It has three tiers, named for how demanding a stage is:

- **Heavy**: careful judgement. By default plan, design and review.
- **Standard**: ordinary building and checking. By default code and test.
- **Light**: routine work. By default the pull request, babysitting and merge.

Under **Choose who does what** in the outcome dialog, give each tier an agent and, if you like, a model and an effort.
Stages start with the agent and model saved for their tier. An unset tier uses the outcome's agent and model. When
Gaffer plans an outcome it says how demanding each stage of this work is;
a stage it moved off its usual tier is marked **Gaffer's assessment** with its reason and a button that puts it back.
A tier you change is marked **Your choice**. Gaffer names no agent and no model: its rating picks a tier, and the
tier's agent is yours.

Each tier can have a **Backup**: a second agent, model and effort.

- A stage starts on its backup when its first choice's plan has under 20% left in its tightest window and the backup's
  has more, or the backup is signed in with no plan figures to go by (a key, or figures over six hours old). The
  figure is **Switch to a backup below**, from 5 to 90.
- A window for one model counts only for a stage on that model. A plan whose windows are all for something no model's
  name holds is judged by its tightest window.
- A tier can have up to three backups, tried in the order you give them.
- A working agent is never interrupted. If a stage's agent stops, or its session ends, with its plan below your
  figure, the stage is run again on its backup in a new session in the same folder and branch, once for a stage.
- The stage's facts in the detail say **Balanced** with the reason. A finished stage keeps it, and so does History.
- Threshold-based balancing uses the machine's [plan figures](agent-accounts.md) from the past six hours, or those of
  the pipeline's own microVM once it is made.
- When the working model reports that its usage or credits are exhausted, Factory offers the next configured backup
  and continues the same stage in its existing folder and branch. With **Gaffer decides**, Factory makes that switch
  once automatically. **Choose another model** on the card lets you select a different worker for this stage when you want to use a different model or have no backup.
  See [A worker reached its usage limit](#a-worker-reached-its-usage-limit).

**Save as my crew** keeps the tiers, their backups and the figure for your account. **Your Factory crew** in Gaffer
settings holds the same, and every later outcome starts from it, including one started over MCP. It also holds your
**Verify skills**: the skills a [verify stage](#stages-and-what-runs-in-each) runs with when neither its pipeline nor
its pathway chose any, and who accepts a delivery that passes it: **Gaffer accepts** (the default) or **I accept**.

![Your Factory crew in Gaffer settings, with a backup on OpenCode and a saved model no machine lists](images/ui/crew-choices-1440-light.png)

In Gaffer settings the choices are those of every machine on your account, since no one machine is in view:

- **Agent**: every agent; one none of your machines can run says "(not on your machines)".
- **Model**: every model your machines list for the agent, with **Agent's default model** (the one you starred for the
  agent, else the agent's own; for Cline, with a billing source saved, only on that source) and **Other…**. A saved
  model none of them lists stays, with a line saying the stage stops if the agent does not offer it.
- **Effort**: every level your machines report for the agent, and **Default effort** (the effort saved beside that
  starred model where the machine lists it, else the agent’s own). When an agent accepts effort but omits its level
  list, try low, medium or high. An agent none of your machines runs, or any agent when you have
  no machines, offers **Default effort**, low, medium and high. A saved level none of them offers stays, marked "(not
  offered by your machines)": the stage then starts on the nearest lower level the agent offers, or on its default.

Changing a row's agent clears its model and effort. If your machines cannot be read the form says so and still saves.

### Pipelines at once on a machine

**Pipelines at once on a machine**, in the same form, is how many pipelines may work on one machine at the same time. It
starts on **No limit**. Set it to 1 and the Factory works through what you approved one pipeline at a time.

- A pipeline past the limit is **Waiting its turn** under Working. It starts by itself, also after the controller restarts.
- A pipeline has its place while a stage is starting or its agent is working, and keeps it from one stage to the next. When
  it waits for you (a question, **Review delivery**, **Ready to merge**, a failure) the next one starts, and its own next
  stage waits for a place again.
- Work that has begun goes first, then the oldest outcome, then the order in the plan. **Start next** in a waiting
  pipeline's Details puts it before the others whose work has not begun. **Stop it** there takes out that one pipeline.
- A launch reet is **Not sure** started keeps its place until you choose **Check the machine**.
- Answering an agent's question lets it carry on at once, so for a while one more pipeline than your limit may work.
- Pipelines in microVMs count against the machine that hosts them. One that has its place can still wait for [its turn to
  make a microVM](#while-a-pipeline-starts).
- **Stop starting sessions** takes an outcome's waiting pipelines out of the queue, and the one whose microVM is being
  made.

### Pause the queue, and machines that are away

**Pause queue**, at the top of the Factory, has nothing new start: no pipeline and no next stage, on any machine. Agents
already at work go on, and what they finish waits for you or for its next stage. The Factory says it is paused, also after
a restart, until you choose **Resume queue**. Then what waited starts by itself. A launch reet is **Not sure** started is
still checked while the queue is paused, since its session may already be running.

A pipeline whose machine is not connected waits for it, named on its card, and starts by itself when the machine is back,
however long that takes. **Stop it** in its Details if you no longer want it. A machine that is locked, was removed or has
remote sessions off is not waited for: the pipeline fails and says why.

### When a plan is used up

A stage whose agent's plan has nothing left does not start only to stop. The pipeline is **Waiting for its plan**, says
when the plan resets if the machine reports that, and starts by itself then. It holds no place meanwhile, so work on
another agent goes on. **Start it anyway** in its Details starts that stage without waiting.

reet waits only when it is sure: figures less than six hours old show 0% left for the stage's own model, and for each
backup it has still to try that the machine can run. An agent without plan figures, such as one on an API key, starts as before, and so does an
OpenCode model that is not on the Go plan. A pipeline in a microVM goes by the sign-ins in that microVM, so it is made
first. When an agent stops at its usage limit, reet asks the machine for new figures before it starts the next stage
there; if the machine does not answer, that stage starts as before. A stage that has already stopped is
not taken up again for this: see [A worker reached its usage limit](#a-worker-reached-its-usage-limit).

### Start from a GitHub issue

A project can show the open issues of its GitHub repository that carry one label. Edit the project, open **GitHub issues**
and name the label. The issues then wait in a **GitHub issues** section on the Factory page. It is off until you name a
label, and one project can show issues at a time.

- **Start** reads the issue again and opens the outcome form filled in with its title, author and text. Nothing runs until
  you approve the plan, as with any outcome. Text too long for an outcome is shortened, and the form says so.
- **Not this one** puts an issue out of sight in reet. The section keeps it under **Show hidden**, where you can bring it back.
- An issue you started leaves the list. One issue has one outcome: delete that outcome to start the issue again. When an
  old outcome is dropped to make room (an account keeps its thirty newest), its issue goes to **Show hidden** if it is still open. If its
  label was off then, it goes there when it has the label again.
- An issue that is closed, or loses its label, leaves the list at the next read. Work already started carries on.
- The pull request names the issue. With one pipeline it says "Closes", so merging it into the default branch closes the
  issue. With several pipelines each says "For", and you close the issue when they are all in.
- When the issue is edited or closed, or loses its label, after you started it, the section and the pipeline say so. The
  work goes on as it was started: tell the agent, send the work back or stop it if the change matters. A comment on the
  issue does not count as a change.

The project's machine reads the issues every couple of minutes with its own `gh` sign-in, so reet's server holds no GitHub
credential, and reet writes nothing on an issue. When they cannot be read, for example because the machine is away or runs
an older reet, the section says why and keeps the ones it last read. It lists the 50 most recently updated. Clear the label
to stop: outcomes already started stay as they are.

An issue's text is written by whoever opened it. Read it before you start it: it becomes part of what the agents are asked
to do.

### Start a pipeline after another

Pipelines of an outcome start together. To have one wait, set **Starts** on its row of the plan to **After** a pipeline above
it, or, when you add to a running outcome, after one it already has.

- It starts by itself once that pipeline is done. Until then it is **Waiting its turn** and names what it waits for. One
  that is at **Review delivery** or **Ready to merge** is not done yet.
- If that pipeline fails, is stopped or is deleted, this one is **Blocked**, under Waiting for you. Try the other again and
  this starts once it finishes. Or choose **Start it anyway**, or **Stop it**. Nothing starts on unfinished work without you.
- It works from the project's own code, so it has the other pipeline's work only once that is merged. Start from GitHub's
  latest code to have it.
- A waiting pipeline takes no place under **Pipelines at once on a machine**. It joins the line when the other is done.
- A work order says it with `after: <pipeline title>` under the pipeline's heading, and an agent connected over MCP with
  `after` on a pipeline it starts or adds. You see it on the plan and can change it before you approve a work order. A
  template keeps it, and says so on its plan and in what changed between two versions.

## Decisions that wait for you

A pipeline that needs you is in **Waiting for you**. Its detail says why in one sentence and asks **What do you want
to do?**, with a button for each choice. The one to take unless you know better comes first, marked **Recommended**.
When Gaffer's review brought the stage back, the detail says **Gaffer recommends** with its reason, and so does the
item on a tablet or phone. Nothing happens until you choose.

- **Have Gaffer look again** has Gaffer review the work that is there now.
- **Tell the agent…** sends your own words to the working agent for its next turn.
- **Move to next stage** (or **Finish this stage**) closes the stage as it stands.
- **Open the session to answer** takes you to the agent while it waits for your answer or approval. When the session
  holds an approval, the pipeline is marked **Approval** and you can answer it on the page with **Allow once** or
  **Deny**: on the item on a tablet or phone, and in the detail at every width. A long command is shown whole, in a box
  that scrolls, and an edit with the change it makes; one the machine itself cut short can only be denied. When all of
  it is shown, **Allow this command for this session** (or **this file**) also answers later requests for the same one,
  until the session ends or the reet server restarts. A pipeline that is **Not followed** shows its agent's approval the same way. Gaffer carries on by itself once you have answered.
  A request closes after five minutes without an answer and the agent stops, so its card counts down. If it closes,
  press **Have Gaffer look again**: the agent carries on and may ask again.
- **Try the review again** appears when Gaffer's own review failed.
- **Give it a new budget** appears when the stage used its reviews or its time.
- **Run this stage again in a new session** appears when the stage's session was ended.
- **Restart stage…** is the way out when the stage's agent is stuck in a session that is still open. On the Factory
  page it is a link in the **Waiting for you** card, in the sentence that says what it does; in the session it is one
  of the decision's buttons. It asks first: the session is ended, its history kept, and the stage starts again in a
  new one, in the same folder and branch. It is offered only while the stage waits for you, so a working agent is
  never ended by it.

An instruction from you or from Gaffer reaches the agent after a turn of its that failed too: it is the next attempt,
and is not held in the session's queue for a Retry.

The same decision is shown in the session doing the stage, above the conversation. **Minimise** folds it to one line
and **Show decision** brings it back; a long instruction Gaffer would give starts at three lines with **Read all of
it**. The decision never pushes the composer off the screen: it scrolls within its own share of the height.

### A worker reached its usage limit

The pipeline is marked **Usage limit**. It says which agent and model reached its limit on which stage, and which
agent the backup is. Either button continues the same stage in a new session in the same folder and branch, and the
pipeline keeps its history. If another model had already taken over on the stage after a usage limit, it says so and
which agent the stage started on. It says whether no backup is saved for the stage or none is left. The detail adds
how much of that agent's plan is left and when it resets, when the machine reports it.

Under that sentence an **Evidence** line says where the stop was read from and how long ago: the worker's own status
report, with its time, or "not verified" when the report carries none. It also says whether the backup is known to
exist: "The backup is …" only when the stage's machine lists the backup's agent as set up there (this says nothing
about what its plan has left), "The saved backup is …" with "Backup availability not verified" when the machine could
not be asked, and, when the machine lacks the agent, that it cannot be used now. When a later backup can run there,
the card names the ones it passed over and offers that one ("… is not set up on this stage's machine, so the next backup
is …"); when none can, **Choose another model** is the only action. Your **Continue with the backup** starts the backup
the card named, never another in its place.

Where **Gaffer decides**, it carries on by itself once, with the first backup the machine can run. When it can run none,
nothing is started, the stopped session stays open and the stage waits for you. If the machine reports one of them while
the stage still waits, the stage moves to it then, without comparing plans. To stay on the same agent, open the stage and
choose **Restart this stage**: it waits for the plan when the machine's figures show nothing left, and otherwise starts
again at once. While the machine is away nothing is moved. One that never said what it can run is not judged.

Both buttons check again when you press them. If the worker has been written to since and is working again, if the
stage has moved on to another session, or if the backup cannot be started, the pipeline says so, nothing is started and
the stopped session is left as it was. A second press on the same card never starts a second session. A worker that is
waiting for an approval shows its approval first; the recovery is only suggested once it asks for nothing.

The item on Home and in the Factory list has both as buttons, **Continue with the backup** filled and **Choose another
model…** beside it, so you can act without opening the detail. With no backup left only **Choose another model**
remains, as the filled button.

The same decisions are in the pipeline's session, under its header, with Gaffer's latest review to read in place and a
line saying who decides and, when it is not Gaffer, how to hand it the decisions.

### Gaffer decides

Each outcome is set to **I decide** or **Gaffer decides**, under **When a stage stops**, when you approve the plan and
under the stages on each pipeline's page. It is yours unless you choose otherwise, and you can switch at any time.

- When a stage stops, Gaffer chooses one of that stage's own choices: review again, tell the agent, move on, a new
  budget or a new session. The controller then does it as your button would.
- Gaffer also answers an agent's multiple-choice question, choosing among the options the agent offered, or leaves it
  to you with its reason.
- It takes at most three decisions on a stage. After that the stage is yours and the detail says so.
- A stop whose answer never came back, because the controller restarted while Gaffer was deciding, is asked again
  after two minutes. That does not spend another of the stage's three.
- For two minutes after the controller starts, a pipeline that was starting or moving to its next stage waits for
  its machine to reconnect before it gives the launch up.
- Approving a plan allows the outcome's Gaffer provider session text and code. If you switch either off afterwards,
  the next stage is started but not followed, and its note says to allow both in Gaffer settings and try again.
- Where you agreed criteria, it also accepts a delivery, or sends it back, on its verify stage's evidence (see
  [Delivery review](#delivery-review)). On **You decide** it takes no delivery decision.
- It never decides a merge, never answers an approval, never answers a question that needs your own words and never
  stops an outcome.
- Each decision is one request to Gaffer's model. The detail's **What Gaffer decided** row lists each one with what it
  did and why.
- You can always choose first: the buttons stay.

## YOLO

**Approvals** is **Ask me** unless you choose **YOLO**.

- On **Ask me**, agents ask before running commands or changing files. A pipeline waits for you while one is asking,
  and carries on once you answer, on the page or in the session. Gaffer never answers an approval for you.
- On **YOLO**, every session of the outcome starts without approvals, and the agents also act on what Gaffer asks them
  without waiting for you.
- Choosing YOLO means the run goes to merged without you. The one confirmation also sets **When a stage stops** to
  **Gaffer decides** and **Merge** to **By itself when green**. Change either back if you want to be asked there.
- A run on YOLO still comes to you when Gaffer has used its three decisions on a stage, when a question needs your own
  words, and when a stage you set to **Ask me** needs you.
- YOLO is offered only when your account and the project allow it, the machine accepts it and every agent in the crew has a YOLO
  option, and only after a confirmation. It is never remembered, and no plan and no model can ask for it. The
  controller checks again at every start and records each one.
- If **Allow YOLO** is turned off in Settings, a run already on YOLO goes on as in a project with
  No YOLO, described below. If reet then restarts on the machine, the agent at work asks you where it needs
  approval, and the run waits for you there.
- A started outcome is put on YOLO under **Approvals** on a pipeline's page, or with **Switch run to YOLO…** in the
  Factory list, on the outcome's first waiting or working pipeline. Both set all three choices, and a pipeline already at
  **Ready to merge** then merges. **Ask me** under **Approvals** takes back the approvals and the merges YOLO allowed, and
  leaves who decides as it is; **Make it ask me** in the list takes back all three. The session each pipeline has in hand is switched and every later stage starts that way. Where the account
  does not allow YOLO, or one of the outcome's agents has no YOLO option, the list says why rather than hiding the
  control.
- A stage runs as the run does unless you open it and give it **YOLO** or **Ask me** of its own. It then says it is set
  for that stage only, and **Follow the run** undoes that. A **Merge** stage set to **Ask me** waits for you.
- An outcome started over MCP never runs on YOLO.

**In a project set to [No YOLO in this project](projects.md#no-yolo-in-this-project), or while Allow YOLO is off in
Settings,** no outcome starts on YOLO, and no run or stage is put on it. A run that was on YOLO already keeps the work it
has done:

- The agent at work finishes. The next stage is not started, and the pipeline is **Failed**, under **Waiting for you** here
  and on Home, with the reason. No microVM is made for it.
- A pipeline still waiting for its turn, or for a microVM place, goes on waiting, and is asked about when it would start.
- **Continue on Ask me**, on its card or in its detail, sets the stage to **Ask me** and tries it again. A **Merge**
  stage then waits for you. For a pipeline without stages the button puts the whole run on **Ask me**.
- Later stages that follow the run stop the same way. Choose **Ask me** under **Approvals** to change them all at once.
- Restarting a stage, sending it back or giving it another agent is refused while it would start again on YOLO.
- Pipelines can be added once the run is on **Ask me**.
- The stage panel, a stage's details on Home, **Add pipelines** and **Approve YOLO** say why YOLO cannot be chosen before
  you press them.
- When YOLO is allowed again, a stage that was refused waits for you to try it again. One whose agent ran out of its plan
  is switched to its backup by itself, where Gaffer decides.
- An agent in control that already asked for YOLO can only be declined.

## Delivery review

A pipeline whose criteria you agreed when you approved the plan (or in **Add pipelines**) stops in **Delivery review**
when its last stage before the merge is handed over, or when every stage is handed over and it has no merge stage.
It is in **Waiting for you**, and its button is **Review delivery**. Home's **Waiting for you** shows it as
"Delivery review · 3 criteria", read from the outcome list without asking the machine, and its button opens the Factory
page on that pipeline with the review in view.

The review is a card on the pipeline's page. Opening it asks the pipeline's machine for the folder's current Git commit,
which can take up to about 15 seconds; **Retry** tries again if the read fails. The card shows:

- the **reviewed commit**, with its state: **Verified on the machine**, **Not a Git repository** (a decision is then
  recorded with no commit) or **Could not be verified**, with the reason. Nothing can be decided while the commit
  cannot be verified. It also shows the branch, the repository and the pull request, and says so when the pull request's
  head is not the reviewed commit.
- each criterion with its status, in words and a shape: **Passed**, **Needs work** or **Unverified**, and the evidence
  for it. Evidence is a **Reviewer note** (yours, labelled as such), an **Artefact** link inside the pipeline's
  repository, or a **GitHub check** read from the machine. The [verify stage](#stages-and-what-runs-in-each) adds a
  note on every criterion, by **Gaffer verify**: **Passed**, **Needs work**, or **Could not check** (which leaves it
  **Unverified**) when its agent could not check it or did not say. Its notes are not recorded while the machine
  cannot say which commit the work is at. Evidence added for an earlier commit, or before the
  criterion's words last changed, is shown dimmed as **Earlier commit** or **Earlier criteria** and never counts.
  A criterion with no counting evidence, a check still running or missing, or a pull request on another commit is
  **Unverified**.
- **Add evidence** on each criterion, and **Edit criteria**.

**Accept delivery** and **Send back** are in the bar that stays at the foot of the page, with how many criteria passed and
the reviewed commit, so you can decide without scrolling. When every criterion is **Passed**, one press accepts.
**Accept delivery** asks first when a criterion is not **Passed** (it says how many), when you are overriding the delivery
policy, when accepting lets the pipeline merge by itself, and when you have **Send back** open.
Accepting records who accepted, when, and which commit. Accepting is refused while the project's delivery policy holds against the
merge: a check on the pull request fails, a review thread is open or a reviewer asked for changes. The refusal names each
of them, and nothing is recorded; **Send back** stays open. A check still running does not refuse it, since the merge
waits for that check. The same holds for an MCP connection allowed to decide deliveries, and for Gaffer.

Each project has its own delivery policy, under **Delivery policy** when you edit the project. By default every check on
the pull request must pass, an open review thread or a change request holds the delivery back, and Gaffer accepts only a
verify stage that ran on another agent or model than the work. **Required checks** names the checks that must pass, one
per line; the others are then not held against a delivery, and a named check that has not reported yet is waited for at
the merge. A named check is also waited for while the branch has no pull request. A machine reports at most 40 checks of a
pull request, and puts the named ones first, so a pull request with more checks never hides one. A machine on an older
reet does not, so a named check past its first 40 reads as not reported and the merge waits, with a note saying so: update
reet on that machine. A pull request GitHub gives no head commit for has no checks that can be read as the work's, so
the merge waits for one. Each of the other three can be allowed for the
project. A delivery review that is open is read again when the policy changes. Every change to the policy is recorded in Activity, and so is a project added with a policy of its own. If the
project cannot be read (it was removed, say), its deliveries are held for you: accepting is refused and nothing merges,
saying why, and you can still send the work back or stop the outcome. A project can also allow overriding the policy. The card then says what holds the delivery back, and
**Accept delivery** asks why you are overriding it; the reason is recorded with the decision and in Activity. If GitHub holds
anything more against it by the time you confirm, the override is refused and the card shows what is there now. An override
covers only what it named: a check that fails later, or a new review thread, holds the merge back again, and it stops
counting if the project stops allowing overrides. A project that cannot be read cannot be overridden either. Only you can
override: Gaffer and an MCP connection never do.

**Accepting the delivery is not approving the merge**: a pipeline that
waits for your approval then stops at **Ready to merge**, where **Approve the merge** is still its own action, and one
set to merge by itself carries on to its merge stage. **Send back** asks for the stage to do again and your notes (the
notes are required when no criterion is marked **Needs work**). That stage and the later ones are done again in a fresh
session in the same folder and branch, and the agent is told which criteria failed or were not verified, and your notes. Unless you send it back to the plan or
design stage, the agent is also told which checks fail, which review threads or change requests are open on GitHub at that commit,
and of a conflict with the base branch, with how to resolve it. It is not told of the conflict while auto-merge is on for the
pull request, or reet cannot read whether it is, because GitHub could merge the fix before you review it: turn auto-merge
off first. The plain **Send back…** tells the agent the same after your reason, except from a merge you have approved, which it
stops at once. reet asks GitHub for that when you send it back, so it can take a few seconds.

A pipeline is sent back at most 3 times without you. Every send-back counts, yours, an MCP connection's and Gaffer's
verify rounds and the merge gate's alike, and the pipeline keeps the latest of them. Past 3, Gaffer, MCP and the merge
gate no longer send it back: the
delivery waits for your review, and its note lists each send-back, by whom, to which stage and why. You can still send
it back yourself.

If something changed while you were looking (a new commit arrived, someone added evidence or edited the criteria, a
GitHub check changed state, or the delivery was already decided) the decision is refused, the card says what changed, reads the review again and keeps what you typed, so
you can decide again on what is now shown. A decision names the criteria revision, the review revision, the commit and
the statuses you were shown, and an interrupted request that you send again is recorded once. A pipeline keeps its latest 20
decisions and up to 40 pieces of evidence. An acceptance is kept past that limit, before any other decision, and the
evidence of the commit last accepted is never dropped to make room, so the record of what was accepted, and on what,
stays. When a delivery was
accepted on a commit that is no longer the current one, the card says so.

After you accept, the pipeline moves on. If, when its merge is about to start, the commit is not the one you accepted,
the criteria were reworded, or the commit cannot be read, the pipeline comes back to **Delivery review**: its note
starts "Delivery review. The work changed after you accepted it", your acceptance and any merge approval are withdrawn,
and nothing merges until you accept what is there now. If the commit is the one you accepted but the pull request has a
check failing, a review thread open or a change request that the project's delivery policy holds against it, or GitHub
says it conflicts with its base branch, the merge gate sends the pipeline back to its code stage with what it found,
withdrawing your acceptance and the merge approval, and the delivery comes back to you for review once the work is done
again. The review shows it as sent back by the **Merge gate**. It counts towards the limit of 3 send-backs: past it,
the delivery comes back to your review instead, saying what was found and what was tried.

For a conflict, the agent is told to merge the base branch into the work's branch and push, never to rebase or
force-push. No override excuses a conflict, and one does not stop you accepting: it is looked at just before the merge.
If auto-merge is on for the pull request on GitHub, or reet cannot read whether it is, a conflict
comes back to your review instead, because GitHub could merge the fix before you review it: turn auto-merge off there
first. While GitHub is still working out whether there is a
conflict, which it does for a while after the base branch moves, the merge waits and your acceptance stands.

### When a merge keeps waiting

An approved merge, or one that merges by itself, can wait for GitHub: a check that is still running or never reports, or
a conflict GitHub has not worked out. While it waits, and until its merge has started, **Send back…** on the pipeline's
page has the work done again. That withdraws your acceptance and the merge approval. A pipeline that
merges by itself merges again once those stages are done: choose **Wait for me** under **Merge** first to approve it
yourself. If auto-merge is on for the pull
request on GitHub, turn it off there first, or GitHub can still merge what is there now.

After an hour the pipeline moves to **Waiting for you** as **Merge waiting**, and says what it waits for. The merge still
goes ahead by itself if the wait ends. After the first minute reet asks GitHub about once a minute, so the merge can
start up to a minute later. A pipeline in line for its machine or its plan is not shown as **Merge waiting**:
it says so itself.

**Send back** from **Ready to merge** also clears the
acceptance. The delivery review never offers the merge itself as a stage to do again, so a pipeline with no stage before its merge has no
**Send back** in its review. The plain **Send back…** is not offered while a pipeline is in delivery review; the card's
**Send back** is the way.

A commit can also arrive after the merge stage has started. The merge agent is told the one commit you accepted and to merge
with `--match-head-commit`, so GitHub refuses any other; if it has to push a change first (the base branch moved
after the merge started and now conflicts, say), it stops without merging. When the stage is done reet reads the pull request again. If it was not
merged, or was merged at another commit, the delivery comes back to **Delivery review** and the note says which. Not merged, it
waits for you to accept what is there now and approve its merge; already merged, nothing is merged again, and running the stage again asks for no second approval. If the pull request cannot be read then, the pipeline finishes and its note says that
reet could not check which commit was merged. A pipeline with no acceptance criteria has no accepted commit, so none of this
applies to it.

Criteria can be edited while a pipeline waits, runs, is in delivery review, has stopped following, or waits at **Ready
to merge** (changing their words there withdraws your acceptance and the merge approval). They cannot be edited while
the pipeline moves between stages, or once it has finished or failed, and a pipeline in delivery review cannot have
every criterion removed.

Gaffer decides a delivery only on an outcome set to **Gaffer decides**, and only when its pipeline has come from a
[verify stage](#stages-and-what-runs-in-each), on that stage's evidence and GitHub's checks, read from the machine. On
**You decide** every delivery waits for you, and its note says the outcome is set to You decide:

- **Every criterion passed** and the pull request's checks of the reviewed commit are green, or GitHub says there is
  no pull request (or the folder has no GitHub remote): Gaffer accepts it, recorded as **Accepted by Gaffer**, and the
  pipeline carries on, unless your crew says **I accept**. The merge still waits for its own approval unless the
  pipeline merges by itself.
  A verdict counts only for the criteria as the verify stage read them: a criterion edited while it ran is left
  without one.
- **A criterion needs work**: Gaffer sends it back to the work (the code stage, or the last stage of work), saying
  which criteria and what the verify agent found, recorded as **Sent back by Gaffer**. It does this at most twice for
  a delivery.
- **Every criterion passed, but the pull request is held back** by something the merge gate would send back (a failing
  check, an open review thread or a change request that the project's delivery policy counts): Gaffer sends it back to
  the work with that, within the limit of 3 send-backs, also when your crew says **I accept**. The agent is also told to
  answer and resolve the threads and to ask the reviewer to look again, since a push does neither. A conflict with the
  base branch stays the merge gate's.
- **Every criterion passed, but a required check is still running**: Gaffer waits for it, for up to an hour after the
  verify stage, asking GitHub about once a minute, and then decides as above. Meanwhile the pipeline is under
  **Working** as **Waiting for checks**, and Home and the bell do not ask for you. You can still open it and accept it
  or send it back, and your decision stands; accepting is refused while something already holds the pull request back. Adding evidence or editing the criteria makes the decision yours. The wait
  carries on after a controller restart and holds no place on the machine. After the hour the delivery waits for you, and
  its note names the checks that did not finish. While remote sessions are disabled on the controller nobody can decide it: the pipeline then says **Remote sessions off** in place of **Waiting for checks**. Gaffer does not wait when it could neither accept nor send back
  afterwards. Where the project names no required checks, Gaffer accepts after a wait only when a second look, a minute
  later, finds no new check: name the required checks if yours start one after another.
- **Anything else**: a criterion still needing work after two rounds, one the verify agent could not check, GitHub not
  answering about the pull request (no `gh` on the machine, signed out, or offline) when the verify stage ends, a
  required check with no pull request to run on or with one that conflicts, or a commit that is not the one verified or
  cannot be read. The delivery waits for you, and its note says why.

When Gaffer accepts a delivery you are told, in the notification centre and by email unless you turned
**Gaffer accepted a delivery** off in [Notifications](notifications.md); the review shows what the verify agent found
for each criterion, and the decision **Accepted … by Gaffer** with its notes. When it leaves a delivery to you, the
review opens with **Gaffer left this decision to you** and the reason.

You can accept a delivery whose criteria have no evidence for the reviewed commit: **Accept delivery** asks first, saying
how many are not Passed, and the decision records them as Unverified. Evidence of an earlier commit does not count, so
this also comes up when the work has moved on since the verify stage. An MCP connection is refused in that case.

A decision you take first stands, and Gaffer moves nothing in a stopped outcome. You can still send back a delivery
Gaffer accepted, until it merges. A read-only account and an API token cannot change a review. An MCP
connection can read one and decide it only when you have switched on **May answer stage agents and decide deliveries**
for it; see [From an AI client](#from-an-ai-client). It cannot add evidence or edit criteria. Outcomes saved before criteria existed have no review and behave as before.

## Merging

A pipeline with a merge stage either waits for you or merges by itself. **Merge**, under the stages on the
pipeline's page, says which.

- **Waits for you** is the default. The pipeline stops at **Ready to merge**. **Approve the merge** asks you to confirm,
  and **Approve merge** then tells its agent to merge the pull request once every check passes, no review thread is open
  and there are no conflicts. If any of those is not true the agent fixes that first or brings it back to you.
  With acceptance criteria, the merge waits for a check still running, and a failing check, an open thread or a conflict
  found before it starts sends the pipeline back to its code stage or to your review (see
  [Delivery review](#delivery-review)).
  If you merge the pull request on GitHub yourself while the pipeline waits there, reet notices, usually within about a
  minute (longer with more than six pipelines at **Ready to merge** on one machine), and moves it on. If you had not accepted
  the commit that merged, because you used **Update branch** on GitHub first, say, it goes to your delivery review instead.
  A pull request merged before the pipeline's last work was done does not count.
- **By itself when green**, chosen under **Merge** when you approve the plan, lets the agent merge under the same three
  conditions without stopping. That choice starts from **Let new pipelines merge by themselves** in Gaffer settings, which is off by default.
  It takes the merge stage's own **Ask me** off. On a run on YOLO that would put the merge on YOLO, so it is refused while the project or Settings does not allow YOLO.
- Choosing the other one there changes that pipeline, until it is ready to merge.
- Choosing [YOLO](#yolo) sets **By itself when green** for every pipeline of the outcome, which removes the last human
  gate before code lands. Choose **Wait for me** to keep that gate. An outcome that was already on YOLO before YOLO
  covered merging, or was put on it because its controlling agent asked, waits until you choose **By itself when green**.
- Added pipelines and pipelines started over MCP always stop at Ready to merge.
- A pipeline in [delivery review](#delivery-review) reaches Ready to merge only after you accept its delivery, and
  accepting it does not approve the merge.
- A merge cannot be undone from reet.

!!! note "Not yet available: the account default in Factory settings"
    Today the starting choice comes from **Let new pipelines merge by themselves** in Gaffer settings. A planned change
    moves the account default to **Factory settings**, not general account preferences, with two values: **Wait for
    approval** and **Merge by itself**. Each new pipeline will record the default when it is created, so changing the
    default later will not alter pipelines already in flight. Added pipelines and pipelines started over MCP will still
    stop at Ready to merge. A per-pipeline **Merge** choice will still win, and the effective mode will be shown in the
    UI and reported by the factory read tools. An account that has not switched the setting on will stay on **Wait for
    approval**, and existing pipelines will keep their behaviour; applying the default to existing pipelines will be a
    separate, explicitly confirmed action that first says how many pipelines it would change. Changes to the account
    default, and any pipeline changed by that action, will be recorded in the audit log with who made the change and the
    value before and after. An MCP or API connection will be able to read the default but not make it more permissive:
    writing it will need a separate permission granted with your consent in the UI, in the same way approving a merge is
    gated.

## Stopping, retrying and sending back

- **Move to next stage** closes the stage in hand as it stands and starts the next, with Gaffer's last review as the
  handover. On the last stage it reads **Finish this stage**.
- **Send back…** has the stage in hand, or an earlier one, done again. You choose the stage and say why (it starts on
  the stage in hand, or on the code when that is the verify or the merge, which do no work again); that stage
  and every later one start over in a fresh agent session in the same folder and branch, and the agent is told your
  reason. Nothing already committed is undone. It is also offered while a merge waits for GitHub and has not started (see
  [When a merge keeps waiting](#when-a-merge-keeps-waiting)).
- **Try again** is offered on a pipeline that did not start or has stopped, in its detail and, for one that did not
  start, on its item on a tablet or phone. A session that did start is followed again; otherwise the stage starts in a
  new session. A pipeline whose microVM was ready when its start failed or was stopped goes on in that one; if it was not
  ready, or has been destroyed since on **Machines** or by the [scheduled clean-up](machine-maintenance.md#microvms), reet
  makes another. That holds only until an agent has worked in it: after that its folder went with the microVM, so Try again
  cannot start there, and you archive or delete the pipeline instead. A pipeline that was waiting at Ready to merge waits
  there again, and so does one whose merge you approved but which was stopped before the merge started. Nothing is retried on its own.
- **Stop starting sessions**, in the outcome's menu while it is still starting, leaves what has not started unstarted.
  That goes for a pipeline whose microVM is being made too: no agent starts in it, and once it is made it is
  [kept for Try again](reet-microvms.md#a-vm-ends-when-its-work-is-done). An agent that the machine was already asked to
  start may still start; if it is refused instead, the pipeline stays under **Finished or stopped** with the reason.
  Sessions already started keep running.
- **Stop following**, in the outcome's menu, ends every unfinished pipeline of an outcome: Gaffer and the controller
  stop looking after them and start nothing more. Sessions that still exist keep running, and nothing is merged or
  closed. A stopped pipeline can be tried again, one at a time.
- Ending a session that a pipeline is working in says so first, and offers to stop following its outcome and delete or
  archive it. If the session is ended and the outcome kept, the pipeline waits for you marked **Agent stopped**, and
  offers to run the stage again in a new session or move on. Stop following is in the outcome's menu.
- A finished outcome's menu has **Archive**, which hides it and keeps its record, report and history, and **Delete**,
  which erases the record for good. Your account's default comes first. **Show archived** at the top of the page lists
  archived outcomes under Finished or stopped, and their menu has **Restore**. Neither touches the sessions or pull
  requests the outcome started. An archived outcome has to be restored before a pipeline in it is tried again, sent back
  or added to.
- A finished pipeline may be put away on its own, leaving the rest of its outcome on the floor. Its detail offers
  **Archive pipeline** and **Delete pipeline…**, and an archived one offers **Restore pipeline**. Deleting the last
  pipeline deletes the now-empty outcome. Its session and pull request are not touched.
- The controller ends the sessions a pipeline has finished with and keeps their history. Worktrees are not touched,
  and a worktree a pipeline still works in is kept by every kind of cleaning.

## Templates

A template is a plan you saved from a finished outcome, so the next outcome that needs the same shape does not start
from nothing. Templates are private to your account. They are not shared and have no MCP tool.

**Saving.** On a finished outcome whose every pipeline is done, or had its delivery accepted and did not then fail, choose **Save as template…** in the bar at the foot of the pipeline. Give it a name
and, if you like, a description. It is kept only when every pipeline of the outcome is done or has its delivery
accepted; otherwise reet says which one is not, and nothing is saved. Where you already have templates, **Save as** also offers **A new
version of** one of them, saved on the version you were shown. An outcome started from a template that is still kept
starts on **A new version of** that template, and says which version it started from. If someone, or another tab, saved a newer version
first, reet says which version that was and which one this now saves; what you typed stays, and choosing another template to follow fills only the fields you have not typed in.

**What is kept.** The objective and review limits, and for each pipeline its title, prompt, what it starts after, merge setting, stages
(with their tiers and the reason for them) and criteria, and the skills each stage was approved with, at their
revisions. **What is not kept:** the machine, project or folder, agents, models and sign-ins, YOLO and folder trust,
images, notes, decisions, reports and usage. You choose those when you use it.

**The Templates page.** **Templates** at the top of the Factory page lists them with their description, latest
version, how many pipelines, when they last changed, and when and at which version you last used them. A template whose
latest version is newer than the one you last used says **Changed since you last used it**, with both versions. The
notice after saving one links to it. Open one to read its plan
(read only), its versions, and to compare any two versions. From there you can **Use** a version, **Rename or change
the description** (this saves a new version with the same plan, even when one of its skills is no longer approved), or
**Delete template…**. Deleting removes the template and all its versions; a single version cannot be deleted; outcomes already started from it keep their own inputs and are not touched. To change the plan
itself, start from the template, adjust it, and save the finished outcome as a new version. An account keeps twenty
templates, and twenty versions of each: saving another version drops the oldest.

**Using one.** **Use** opens New Factory outcome on its plan step. You can also reach it from the first step with
**Start from a template**; what you typed there is kept. The plan is shown read only. Everything that belongs to a
start is chosen now: the project (which decides the machine), the agent, model and effort, the crew, YOLO, decisions,
reports, trust and whether to pull the latest code. The crew starts from the one saved in Gaffer settings and **Choose
who does what** changes it for this start, as for any plan; each stage runs on its tier's agent from it. Launch
readiness is shown and holds the start as it does for any plan, and its **Choose who does what** opens the crew on the
tier to change. Starting does not ask Gaffer to plan anything.

**What a start will do.** Each pipeline shows as one line: its title, what it starts after, stages, how many criteria, and whether it merges by itself once checks pass or stops at Ready to merge (the setting it was saved with). Its full card opens from the line, and is open from the start for a pipeline that changed since the version you last used or has a skill that is no longer approved. The review limits are said once above the pipelines. One line beside the start button names the pipelines that merge by themselves; there is none when no pipeline does. On YOLO the start has a **Merge** choice of its own, for every pipeline: **By itself when green** unless you change it. A template saved from a YOLO run does not keep the merges YOLO allowed. No choice made in a start is remembered for the next one.

**Changes since you last used it.** When the version you are about to use differs from the one you last used, the
plan step shows what changed first, above the plan: pipelines added, removed or changed, a changed prompt, what it starts after, stages
before and after, a stage's tier, brief or part, criteria added, removed or reworded, skills moved to another revision,
and pipelines put in another order. A pipeline that changed in a way none of these describes says so, with a way to
compare the versions. In the plan below, the criteria added or reworded and the skills on another revision are marked
where they are. If the version you last used is no longer kept, the changes start at the oldest version kept and say that older
ones are not shown. A template you have not used yet shows nothing. The **Template version** list lets you start an older version instead.

**Skills.** A template keeps the revision of each skill it was approved with, and never swaps in another. If a skill is
no longer approved at that revision, because a newer revision is approved or because it was archived, removed or
switched off, the stage says so and the start waits until you tick **Start without these skills**, just under the plan. Only those skills
are left out. If the approved skills change while you are looking, the refusal brings the current list and reet asks
again; your other choices stay.

To keep a skill that has a newer approved revision, open the template and choose **Use the current version of these
skills** (offered on the latest version). That saves a new version with the same plan and each such skill moved to the
revision approved now; it says `Saved as version {n}. It now uses the current version of {names}.` A skill that is no
longer available is not touched: remove it by starting without it, or approve it again first. Outcomes already started
keep the skills they used.

**On the outcome.** An outcome started from a template says **From template {name}, version {n}** under its title, with the
name the template had when the outcome started, and links to the template. If the template has since been deleted, or that
version is no longer kept, it says so and keeps the name. Editing
or deleting a template never changes an outcome that has started.

## Pathways

A pathway is your own ordered line of stages, kept on your account and used instead of the standard stages. It holds up
to 12 stages: the eight built-in ones (once each) and stages of your own, each with a name and a prompt. Every stage
runs on a crew tier or a named model, and can carry up to 2 skills and a prompt of its own. A skill too large to paste
into a prompt, or with files beside its SKILL.md, is used through its installed copy on the stage's machine; a stage
whose agent cannot read that copy is not started and says why (see [Skill Buddy](skill-buddy.md#factory-stages)). A
pathway or the crew's verify skills can be saved with such a skill, since the start checks it; one that reaches a
stage by a tag or as a verify skill is attached only where the stage's agent already reads it on the outcome's machine.

![The pathway editor in dark mode, with a line of stages on the canvas](images/ui/pathways/editor-dark.png)

**Building one.** Choose **Pathways** at the top of the Factory page, then **New pathway**. Drag stages, models, skills
and prompts on to the line, and drag stages to reorder them. Dragging is never the only way: with a stage focused, press
**Alt** and an arrow key (left and right on a wide screen, up and down on a phone) to move it, or **Delete** to remove
it, and every drag has a button too. On a phone, dragging reorders
stages only; adding and applying are done by tapping.

**Rules you will meet.** A built-in stage can appear once. **Merge** must be last. **Babysit** and **Merge** need a
**PR** stage before them. **Verify** comes after every stage of work, before **Merge**; only stages of your own may
follow it. A stage of your own needs a name (up to 40 characters, not a built-in name) and a prompt.
Where a rule would be broken, the drop is not offered, and a button says why in a sentence.

![The Pathways list in light mode](images/ui/pathways/list-light.png)

**On and off.** A new pathway is on. Switch it off and it is offered nowhere, but it is kept. Editing or deleting a
pathway never changes work already running: an outcome keeps the stages it started with.

**Starting work on one.** In **New Factory outcome** and **Add pipelines**, **Pathway** lists your pathways that are on.
Pick one and every pipeline follows it, or keep **Standard stages** to choose them yourself. A pathway that cannot
start now, for example because a skill is gone from your shelf, is shown with the reason and cannot be picked.

### With Gaffer and AI clients

**Gaffer's suggestion.** When Gaffer plans an outcome, it may suggest one of your pathways that fits the objective. In
**New Factory outcome** the suggestion is already selected, with Gaffer's reason beside it, when that pathway is on and
can start now (nothing about it, such as a missing skill, would refuse a start). A choice you have made is never changed
by it, and you can pick another pathway or **Standard stages** at any time. If you ask Gaffer to revise its plan and the
revision names no pathway, the earlier suggestion and its selection stay as they were, and your own choice is never
changed.

**What planning reads.** For each pathway that is on, up to 20, Gaffer's planning is given its name, its description and
the names of its stages. It is never given a stage's prompt, model or skills. It can only suggest one of your own pathways
that is on, and a suggestion that does not match one is dropped.

**AI clients.** A connected AI client can list your pathways that are on and start work on one by its name or id; see
[MCP](mcp.md#read-and-steer-the-factory). A pathway that is off is offered to neither Gaffer nor an AI client.

## From an AI client

A connected AI client can read and steer the Factory through [MCP](mcp.md#read-and-steer-the-factory). The six
reads need a writer account; the rest also need a management connection.

- `reet_list_factory` lists the outcomes as short rows, with each pipeline's state and the stage in hand, a page at a time; it can list one outcome, or those with a pipeline in a state. Each row says where the outcome stands (`progress`) and which pipelines wait for you, and why (`needs`).
- `reet_get_factory_outcome` reads one outcome in full, or one of its pipelines; a management connection also receives handovers (clipped, or one stage's whole with `handover_stage`), Gaffer's report, the approval or question a stage agent is waiting on, and a delivery review's criteria.
- `reet_list_factory_projects` lists the projects an outcome can run in.
- `reet_list_pathways` lists your pathways that are on, by name, description and stage names, never their prompts.
- `reet_check_work_order` reads a work order and says what it would start, starting nothing; given a project and an agent it also says who would run each stage and whether a start would be refused.
- `reet_get_work_report` reads an outcome as a work report; a management connection also receives handovers.
- `reet_start_outcome` starts an outcome in a project, with ordinary approvals; it can start every pipeline on a pathway you name, or from a work order. It needs a `request_id`, so a call sent twice starts one outcome.
- `reet_add_pipelines` adds up to five pipelines to an outcome, on a pathway if you name one, or from a work order that continues the outcome.
- `reet_move_pipeline_on` closes the stage in hand, which you name as the outcome lists it (with its part, at one part of a split stage), and starts the next.
- `reet_tell_pipeline_agent` queues your instruction for the working agent of the stage in hand. A bearer-token or OAuth connection cannot tell an agent whose pipeline waits at Ready to merge or in delivery review.
- `reet_send_pipeline_back` has the stage in hand, or an earlier one, named as the outcome lists it, done again with your reason. It is of the pipeline as it was read, so a call sent twice sends it back once.
- `reet_answer_pipeline_agent` allows or denies the approval a stage agent is waiting on, or answers its question. The connection needs your permission; see below.
- `reet_decide_delivery` accepts a delivery or sends it back, on the commit, criteria and statuses that were read. The connection needs the same permission.
- `reet_retry_pipeline` tries a pipeline that did not start, or stopped, again. One that is not sure it started is checked first.
- `reet_check_pipeline_launch` is **Check the machine** for a pipeline that is not sure it started: it reads what the machine reported and changes nothing there.
- `reet_stop_pipeline_worker` is **Stop the worker** for a pipeline that is **Not followed**: it ends that session on the machine, history kept, and changes nothing else. It needs a `request_id`, `confirm` and your permission; see below.
- `reet_set_pipeline_merge` makes a pipeline wait for your approval before merging. It cannot do the opposite. It does not withdraw an approval already given or stop a merge that has started, and says so. Sending the pipeline back before the merge starts does.
- `reet_set_pipeline_stage` changes the agent, model and effort of one stage that has not started, or of the stage in hand for its next start, as the stage panel does. It needs your permission to choose the crew (see below), `seen_updated_at` from the read it is made on, and an agent, model and effort that the project's machine, or the pipeline's own microVM, can run. As on the page, a machine that is away is not judged. A stage that is done, one of a pathway, and an outcome on YOLO (unless this connection controls it) are refused. At one part of a split stage, pass `part`: only that part changes.
- `reet_choose_stage_skill` gives one stage that is not done a skill from `reet_recommend_skills`, or takes one off, as **Use for this stage** and remove do on the Factory page; the stage in hand takes it for its next start, and `part` names the part of a split stage. It needs your permission to choose the crew (see above), `seen_updated_at` from the read it is made on, at most two skills a stage, and a skill that can be loaded. A stage that is done, an archived outcome or pipeline and an outcome on YOLO (unless this connection controls it) are refused.
- `reet_approve_pipeline_merge` records your approval for a pipeline that is Ready to merge. The connection needs your permission to approve merges; see below.
- `reet_report_outcome` asks Gaffer's model for one report.
- `reet_stop_outcome` stops an outcome. Sessions already running keep running.
- `reet_archive_outcome` puts a finished outcome away, or brings it back. Stop an outcome that is still moving first.

An outcome that runs on YOLO can only be read, made to wait before merging, asked for a report, stopped and have a worker nothing follows stopped over MCP, except by the connection that controls it: that one asked for YOLO and you agreed, so it keeps steering.
No tool turns on YOLO, gives Gaffer an outcome's decisions or merges anything itself.

To watch an outcome, a client reads `reet_list_events` with `source=gaffer` and the `after` cursor, and reads the
outcome again only when an event names it.

A session reet starts for a Factory stage has exactly two reet tools, both read-only: `reet_recommend_skills` and
`reet_load_skill`, and nothing else. reet passes them only when the stage's machine runs a reet that takes them, the
stage's agent says it can use an HTTP MCP server, and MCP access is on for your account; otherwise the worker has no
reet tools. They act as your account, reach only your own skills and the built-in ones, and load a skill by the same
rules as any connection. A chat you start yourself is given no reet tools. Either way the worker gets the skills its
stage holds, in its opening prompt, and the skills installed on its machine for its agent. An agent you connect
yourself under Account → MCP access is separate and has the tools that connection allows.

Approving a merge needs one more permission. A stage's agent can use the same connection as your own client on its
machine, and reet cannot tell the two apart, so a connection that may approve merges lets an agent approve its own
work. Each management connection has a **May approve Factory merges** switch under **Account → MCP access**. It is off
until you turn it on, for existing connections too; turn it on only for a client you trust. Without it
`reet_approve_pipeline_merge` is refused and nothing is approved: approve on the Factory page instead. Making a
connection read-only turns the switch off. Gaffer's own tools and Browser WebMCP act as you in your signed-in browser,
so the switch does not apply to them.

Answering a stage agent and deciding a delivery need a permission of their own, for the same reason: **May answer stage
agents and decide deliveries**, beside the merge switch, off until you turn it on and turned off when the connection is
made read-only. With it a client can allow or deny what a stage agent asks to run, answer its questions, and accept a
delivery or send it back, so work with criteria that was started over MCP can be finished over MCP. Without it
`reet_answer_pipeline_agent` and `reet_decide_delivery` are refused and nothing changes. An approval is shown to a
client as the first 240 characters of its command; one that is longer can only be denied by a client, and is allowed in
reet, where all of it is shown. A delivery decision names the commit, the criteria revision, the review revision and
each criterion's status the client read, and is refused if any has changed, as a decision on the review card is.
Browser WebMCP acts as you and needs no switch. Gaffer is not given these two tools: it decides for an outcome only when
you gave it that outcome's decisions. Nor is it given `reet_set_pipeline_stage` or `reet_choose_stage_skill`: it has
no permission to choose the crew, so each would always be refused.

Stopping a worker over MCP needs a permission of its own too: **May stop Factory workers**, beside the merge switch,
off until you turn it on and turned off when the connection is made read-only. With it a client can end the session
of a pipeline that is **Not followed**, as **Stop the worker** does, and nothing else: a pipeline that is followed,
one not sure it started and one whose session has already ended are refused. Without it `reet_stop_pipeline_worker`
is refused and nothing is stopped. Browser WebMCP acts as you and needs no switch. Gaffer is not given the tool.

A merge approval is for one start of the merge. If the merge stage fails to start on the machine, or you stop following
the outcome, the approval is withdrawn: **Try again** brings the pipeline back to **Ready to merge**.

## Limits

- An outcome starts with up to five pipelines and holds at most ten.
- A stage has at most four parts, and a pipeline at most sixteen stages and parts in all.
- A tier has at most three backups.
- Gaffer takes at most three decisions on a stage.
- Gaffer follows at most ten sessions at once, so a plan with more pipelines than it has room for is not approved.
- At most three outcomes may be starting at once. One that only waits, for its turn, for a microVM place, for room for
  Gaffer to follow it or for GitHub before a merge, does not count, but at most thirty may be open with pipelines still to start.
- With **Have Gaffer report across this outcome by itself** ticked, Gaffer reports at most six times for an outcome
  and never within ten minutes of the last.
- An account keeps its thirty newest outcomes. An older one is dropped only when nothing in it is still moving.
- The Factory counts tokens and attaches no price to them. Only some agents report tokens in a chat; which, is in
  [usage.md](usage.md).

For how Gaffer reviews a stage, what it is sent, token counts and the activity log, see
[Gaffer](gaffer-ai.md#the-factory).
