# Session board

![Home: what is waiting for you in one list, your work on a board of Backlog, Active and Finished columns, and your machines in a panel beside them](images/workspace/home-desktop-light-303d0831900f.png){ .screen-light width="1100" }

![Home in the dark theme: what is waiting for you, then the session board](images/workspace/home-desktop-dark-0e43f467f52c.png){ .screen-dark width="1100" }

<details markdown="1">
<summary>Phone view</summary>

![Home on a phone: what is waiting for you, each as a card with its buttons](images/workspace/home-phone-light-99c15db056ff.png){ .screen-light width="390" height="844" }

![Home on a phone in the dark theme](images/workspace/home-phone-dark-55ee9b8c00e5.png){ .screen-dark width="390" height="844" }

</details>

If you are setting up an empty workspace, choose **Add a machine** to connect your first
machine. **Show full workspace** opens the rest of Home.

**Waiting for you** brings [Factory](factory.md) pipelines and sessions together.
Approvals and questions with ten minutes or less to answer come first, in deadline
order. The heading shows the next deadline even when the list is closed. Next come decisions blocking work, then failures, reviews and notices, oldest first
within each group. For more than three items Home previews one on a phone or two on
larger screens, making room for up to ten imminent deadlines. **View all** opens the
full queue and **Show fewer** brings back the preview. Each entry says what it needs (a decision, an approval, a merge, a
question, a failure or work to review) and carries the button that deals with it, so
most things can be answered without opening anything. On a wide screen an entry is a
row; on a tablet or phone it is a card. A pipeline shows its stages and, when Gaffer
advised, what it recommends. **Details** opens the pipeline on the Factory page. A
session that has simply finished is not in this list; it is marked **not seen yet** in
the list and on the board until you have looked. A Gaffer goal that needs
your review on a session with no pipeline is an entry too, and so is a session that
[could not start](start-agent-session.md#if-it-does-not-start), until you have looked at it, or whose start asks you
something. The bell, the number in
the page title and this list count by the same rule on every page; with a project
chosen, this list shows that project's entries while the bell and the title still
count everything. A question the agent of a pipeline asks stays in the list beside
the pipeline's merge or decision unless that decision is the one that answers it. If
the Factory or Gaffer's goals cannot be read, Home says so and keeps what it last
read. When an entry leaves after you answer it or mark it seen, the focus moves to
the next entry (or the one before it). Only the entry at the top has a filled button;
the rest are outlined, so the one to deal with first stands out.

Sessions on a [desk](desks.md) are not on Home, whatever state they are in: the list
and the board under **Your work**, the count of open sessions, **Waiting for you** and the
bell leave them out, and the desk is where you see them. The Sessions page and its
session panel leave them out too, whatever state they are in. A Factory
pipeline's stage in hand is listed, marked with
its stage; the stages the Factory has finished with are left out, because the
pipeline on the Factory page is the item that says what became of them. If the
desks or the Factory cannot be read, Home and Sessions show the sessions they
could not rule out; a session the listing marks as on a desk stays out anyway.

Choose the open session count under the greeting to jump straight to **Your work**.
Home remembers whether you chose **List** or **Board**. The shortcut takes you to
active work in the current project selection. On the board it clears filters if
they hide every session in the target stage. Your saved stage stays the same.

Beside them, on a wide screen, side panels keep the rest in view: **Your machines**,
**Factory, working without you** (the pipelines that are running by themselves, each a
link to its place on the Factory page), **Plans** (what is left of the plans your agents
report) and **On your Desks**. A panel with nothing to show is not there. On a smaller
screen the panels follow your work. Sections start open, say what is inside when you
close them, and your browser remembers which are open. **Projects** narrows the list:
the rail on a wide screen, a **Projects** button on a tablet or phone.

**Customise**, at the top of Home, changes the page as you choose: show or hide each side
panel, move it up or down, and pick **Comfortable** or **Compact** rows. **Reset to
standard** puts it back. The choices are kept in this browser for each account.
**Waiting for you** always comes first and cannot be hidden.

In the **List**, a session's details (the arrow beside it) say what was asked
and what the session's state means for its result. A finished agent says it has finished;
reet has not checked the result, so read the reply and review any changes before you rely
on them. A failed or ended session is said plainly, and a session that is part of a Factory
delivery says that Factory reviews the result before it is accepted, that merging is a
separate approval, and links to **Review it in Factory**. Finished sessions leave this list
after a day; **All session history** is always at its foot.
The **Board** organises session work into **Backlog**, **Active**, and **Finished**. Use
**All** to see all three columns, or choose a stage to focus on that stage alone.
View, sort order, and compact cards are remembered in this browser per account.
On narrow screens with active sessions, **Active** comes before **Backlog**.
On phones, **Filters & sort** includes the sort order and compact card control.
Compact cards show the machine alongside the project. If the machine is offline,
the status is the last one reet received. On a narrow screen an empty backlog
shrinks to one row while there are active sessions.
**New session** starts now and opens the standard **Start an agent** dialog, the
same one the project rail, the machine cards, Machines and Sessions use; a
session to plan instead is added from the Backlog column's **+** or
**Plan a session**.

When the **List** has no sessions to show, **Start work** offers
**Work with an agent** for a direct session and, where available, **Deliver a change**
to review a Factory plan. **Open terminal** opens the terminal dialog.
Opening a dialog starts no work and makes no model request.
**Save for later** opens the planning composer on the board, and closing
it returns keyboard focus to **Board**.

**Start an agent** also offers **Save for later** and
**deliver it as a reviewed change** under the opening prompt, on Home and on
[every other page that opens it](start-agent-session.md#where-to-start-it). Each takes what
you typed and the project you chose to the planning composer or to a new
Factory outcome, so nothing is typed twice and nothing starts. A work order
another agent wrote, pasted there, in Home's launch bar or as a backlog item's
prompt, is offered to Factory as **Review the work order** instead (a saved item
stays in the backlog, and its card offers the same): Factory reads it exactly as pasted and opens
its plan for review. In a new Factory outcome, text described for Gaffer becomes
**Your task** when you switch to bringing a plan from your agent or letting it
run the outcome, and comes back if you switch again.

An account with nothing in flight or saved in the backlog opens this starting view unless you
have already chosen a Home view in this browser. Existing backlog work, chosen
projects and explicit view preferences keep their place. Read failures remain
errors; they are not shown as an empty workspace. Viewers keep the read-only Home.

- **Backlog** contains account-saved prompts that have not reserved a terminal
  session. Create, edit, or delete an item without connecting to its machine.
  Choose a folder project, or a machine and an absolute folder path (empty means
  its home folder), plus an agent, model, and supported effort setting.
- **Active** contains creating, running, and ending sessions. A quiet terminal
  or a completed chat turn remains Active while its session is running.
- **Finished** contains ended, exited, and lost sessions. Their original status
  remains visible: Finished does not imply success. Review opens the existing
  session screen and history. Session actions retain the existing stop, rename,
  and archive behavior.

Search matches title, saved prompt, folder, machine, project, agent, model, and
effort. Filters accept several machines, projects, agents, or models: choices
within a group combine with OR; groups combine with AND. Additional filters show
sessions needing attention and backlog items with reference images. Filter chips
remove individual choices, and Clear all resets the search and filters. Counts
reflect the filtered set in every stage.

Backlog items accept up to four PNG, JPEG, GIF, or WebP images, at most 5 MB each
and 10 MB together. Images are saved privately in SQLite; list responses omit
their bodies. An account can hold 100 unlaunched items and 32 MB of saved JSON
content, including base64 image encoding. Saved images are sent through the
existing machine upload route when Start is pressed, and their machine paths
are appended to the prompt. The complete launch prompt must fit the existing
8,000-byte limit. Model and effort use the same shared picker as the launch bar:
the machine's list, favourites, suggestions, `Other…`, and an honest status line,
with effort offered only for an agent whose catalogue row takes it. The prompt
also has **Use a skill**, which searches the account's shelf and inserts that
skill's ready-to-run prompt at the caret. A skill with an install source gets the
fetch-and-run command; a local skill with no source is used by name (`Use the
<name> skill.`) and shows reet as its source, because its files are already on
the machine. The inserted text is ordinary prompt text, so the person can edit
it, add around it, or delete it.

An item can be saved as an **idea**: a title or a note, with no prompt yet, kept
so it isn't forgotten. Start on an idea opens a dialog to turn it into a session.
Add the prompt, change the agent, model, project, or options if needed, then
choose Start session. The item is saved as a normal backlog item first and then
started like any other. If it could not start, for example because its machine is
offline, the dialog says why and nothing is saved. Cancel leaves the idea as it
was. The server still refuses to start an item that is marked as an idea.

Drag a backlog card onto **Active** to start it without opening the card. A
ready item starts at once, exactly as its Start button would; an idea opens the
same refine-and-start dialog; and an item that cannot start says why instead of
moving. The Start button remains the keyboard route.

Start checks machine readiness, installed agents, image-upload capability, and
project identity. For a plan in a saved repository it also reads where the
session would start (`GET /api/v2/machines/{agentId}/base-check`) before the
images are sent and before the controller is asked to start anything, and asks
first when the branch on the machine and GitHub's differ — the same question and
the same words as the two start dialogs
([Start an agent session](start-agent-session.md#on-home-the-launch-bar)).
**Cancel** leaves the item in the backlog and gives the card's Start the keyboard
back; a check that can't be answered never holds the start up. A frozen retry
carries the request already made, so it is not asked again. The server freezes the launch parameters before dispatch and
uses the backlog item's stable ID as the terminal create request ID. Concurrent
starts and retries reuse that frozen request, including its uploaded image
paths. A definitive refusal before any broker operation is recorded makes the
item editable again. A recorded request is represented by its actual terminal
session, without a duplicate backlog card. After successful dispatch, saved
image bodies are removed; the small launch record remains for retries and is
pruned after 30 days during a subsequent backlog save.

All `/api/v2/session-backlog` routes require a writer's browser account. Writes
require the canonical origin and share the existing folder-project write rate
limit. Updates and deletes require the version that was read; concurrent edits
are refused instead of overwritten. Starting additionally uses the existing
terminal feature, authorization, capability, and audit gates. No prompt or image
body is added to Activity or browser storage. Ordinary agent approvals apply.

Quick launch remains available in an expandable section. New session links from
Sessions and project handoffs open it automatically, and while open it docks to the foot of the
viewport so its prompt and Start stay visible however long the board above it is. Launch links focus
the prompt.
Machine health is in **Your machines**, and what needs you is in **Waiting for you**
and through the bell.
Home refreshes visible data every 15 seconds and keeps the last successful read
when a refresh fails. If sessions fail to load on the first visit but machine data
is available, Home marks the waiting count as incomplete. Choose **Retry Home**
to read the data again.

Verification:

```sh
cd web
REET_THEME_BASE=HEAD npm run check
npm run build
node tests/session-board.e2e.mjs # local Vite on :5173, Chromium installed
```

Backend tests are `TestSessionBacklog*` in `internal/store` and `internal/api`.
The browser checks use synthetic machines and sessions, and never launch a real
agent. They cover stage views, remembered view, combined filters, image capture,
offline planning, edit/delete/start, light/dark themes, and responsive layouts.
