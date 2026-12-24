# The Start's Page Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Pressing Start on an agent opens its session's page at once, which shows each step, takes what the person adds, and becomes the session without a reload.

**Architecture:** The server already runs a start by itself (part 2). The browser gets a client and one module of pure rules and words for a start (`terminal/starts.ts`), a card that draws its steps, and a start mode in the session page that is there (`TerminalWorkspace`, `SessionScreen`, `SessionSidebar`), so nothing around the conversation moves when the session arrives. The start form then posts one start in place of its own clone, wait and create. The server gains one kind of notification.

**Tech Stack:** Svelte 5 (runes), TypeScript, node unit tests, Playwright suites; Go for tasks 1 and 2.

**Spec:** `docs/superpowers/specs/2026-12-23-starting-a-session-design.md`, part 3 of its "Order of work". The routes are in `docs/terminal-launch.md`, "Starts the server carries"; notes for this part are in `docs/handoffs/log/START-SERVER-6.md`.

## Global Constraints

- Steps are **Machine, Code, Skills, Agent**, in that order; a step a start does not have is not shown.
- Address: `/sessions?view=terminal&agent=…&start=<request id>`, replaced by the session's own when it starts, so Back leads to where the person came from.
- No percentages and no estimates. Nothing in browser storage. No dock.
- YOLO and trust are only ever sent from this form, after the person's own yes.
- Starts made outside the browser get the row, the page and Stop; they never pause and never notify.
- Home's launch bar, the backlog, the composer, a desk's new shell in a VM, Continue in a new VM and the plain terminal keep the progress they have.
- UI: British spelling, plain words, no em dashes; tokens of `web/src/app.css` only; marks ✓ ! ✕ · …; 44 px touch targets on coarse pointers; light and dark, 390 px and desktop; with reduced motion the bars stand still.
- `web/src/lib/terminal/api.ts` imports `./inflight` and nothing else.
- Never skip, retry or lengthen a test to get green. Never name a product reet was compared with.
- Each pull request adds a handoff entry, `docs/handoffs/log/START-PAGE-<n>.md`, and, from the second on, a fragment in `changelog.d/`.

## Review Focus

1. The answer to Start is lost (a dropped connection, a timeout): the next press sends the same request id, so there is never a second agent. (Task 7)
2. reet restarts, or the start is let go, under an open page: with no session asked for, the page says so and offers the form; once a session was asked for, it links to it and never offers another start. (Task 5)
3. The agent starts while the person is typing: the words, the cursor and the scroll position are still there. (Task 6)
4. The same start is open twice, and is stopped, answered or tried again in one: the other shows what became of it, not an error. (Task 5)
5. More pictures than the server takes in a minute: the form waits, says which one it is sending, and goes on. (Task 7)

## Decisions

- **One page.** The start is drawn by `TerminalWorkspace`, which already owns the address, the sidebar and the polling, inside `SessionScreen` with a stand-in session made from the start. The header, sidebar and panel are the same elements before and after, which is what keeps the page still.
- **Who asks, how often.** The open page reads its start every second while it runs and every five seconds while it is paused, only while the page is visible, and not once it has ended. The sidebar uses the session listing it reads already. Only the page's own read counts as "read" for the notification, so a hidden tab does not hold one back.
- **Two become one.** A start and the session it names are one row. While the start is running, paused or failed, the start's row is shown; once it has started, the session's.
- **Ready line.** It is in chats only: in a terminal the steps give way to the terminal. For it to come back after a reload, the listing also names a start that worked when it is asked about that session.
- **Trying again as another agent** cannot happen by accident: a failed start that is `uncertain` offers Try again (the server finds the first one) and Sessions, not Change the setup.
- **Change the setup** brings YOLO and trust back as they were chosen, since the person said yes to them for this very start. The form's own rules still drop them when the machine, agent, project or folder is changed.
- **A start that was stopped** offers Change the setup and Dismiss. The spec leaves it open.
- **Not in this part:** starts on the sessions list page and on Home (the spec names the sidebar only), the plain terminal, the Factory.

### What the page says

`{tool}`, `{host}`, `{vm}`, `{repo}`, `{project}` are names. Where a name is not known yet, the words in brackets are used.

| Step | Waiting | Running, by stage | Done |
| --- | --- | --- | --- |
| Machine, new VM | A new reet microVM on {host} | `vm`: Starting a reet microVM on {host}… `connect`: Waiting for the microVM to connect… | {vm} [A reet microVM] is running on {host} |
| Machine | {host} | Reaching {host}… | {host} is connected |
| Code, GitHub | Clone {repo} | Cloning {repo} from GitHub… | {repo} is cloned |
| Code, a copy | Copy {project} [the folder] | Copying {project} [the folder]… | {project} [The folder] is copied |
| Code, there already | Open {project} [the folder] | `worktree`: Making a worktree… otherwise: Opening {project} [the folder]… | {project} [The folder] is ready |
| Skills | Fetch your skills | Fetching your skills… | Your skills are there; skipped: Started without your skills |
| Agent | Start {tool} and send your prompt [Start {tool}] | `confirming`: Waiting for {tool} to answer… otherwise: Starting {tool}… | {tool} is running |

A failed or paused step says the server's own `sentence`.

| State | Card heading | Pill | Sidebar |
| --- | --- | --- | --- |
| starting | Getting {tool} ready | Starting | Starting · microVM / machine / cloning / copying / code / skills / agent |
| paused | Getting {tool} ready | Needs an answer | Needs an answer |
| stopping | Stopping… | Stopping | Stopping |
| failed | {tool} did not start | Not started | Not started |
| stopped | Stopped before {tool} started | Stopped | (not listed) |
| started | Ready in {time}. microVM, code, skills and {tool}. | the session's | the session's |

Fixed sentences, verbatim: "You can leave this page. reet carries on, and tells you if it can't start." (for a start from outside the browser: "You can leave this page. reet carries on."), "Nothing was sent to it" (a failure before the agent step), "Your prompt and choices are kept for 24 hours." with "{vm} is kept too." when it has one, "The microVM from before had gone, so reet made another." (`vmRemade`), "reet restarted while this was starting.", "reet no longer holds this start. If its session began, it is under Sessions.", "reet cannot be reached. Trying again…".

## Files

| File | What it holds |
| --- | --- |
| `internal/api/start_registry.go` (new) | The registry of starts, moved out of `session_starts.go` |
| `internal/api/start_tell.go` (new) | When a start's person is told |
| `web/src/lib/terminal/api.ts` | Types and calls for a start |
| `web/src/lib/terminal/starts.ts` (new) | Pure: words, times, rows, actions, the form a start was asked with |
| `web/src/lib/terminal/watchStart.ts` (new) | Reads one start until it has ended |
| `web/src/lib/terminal/StartSteps.svelte` (new) | The steps, as a card or in a terminal's frame, with their buttons |
| `web/src/lib/terminal/StartView.svelte` (new) | The body of a start's page: prompt, steps, held messages, composer |
| `web/src/lib/terminal/StartDetails.svelte` (new) | The panel: where it is working |
| `web/src/lib/terminal/UserBubble.svelte` (new) | A person's message, moved out of `ChatPane.svelte` |
| `TerminalWorkspace`, `SessionSidebar`, `SessionScreen`, `ChatPane` | The start mode |
| `StartAgentDialog.svelte`, `Home`, `ProjectsBar`, `MachineFleet`, `desks/DeskScreen` | The form and who opens it |
| `web/tests/helpers/starts.mjs` (new), `web/tests/start-page.e2e.mjs` (new, in `ci-terminal-ui.txt`) | A server that runs a start, for suites |

Pull requests: **1** tasks 1-2 (only a new row in the notification settings shows), **2** tasks 3-6 (the page, for starts asked for by an agent or a machine), **3** tasks 7-10 (the form). Each works alone.

---

### Task 1: The registry in its own file, and the start of an open session

**Files:** Create `internal/api/start_registry.go`; modify `session_starts.go`, `start_routes.go`, `terminal.go:331`; test `start_routes_test.go`; docs `docs/terminal-launch.md`.

**Interfaces:** Produces `func (s *server) startsListed(uid int64, session string) []startView` and `func (r *sessionStarts) listed(uid int64, session string) []heldStart`: as before, and a `started` start whose session id is `session`.

- [ ] **Step 1:** Move `sessionStarts`, `heldStart`, `startRunning`, `startKey` and every method of the two from `session_starts.go` to `start_registry.go`, changing nothing. Run `go vet ./internal/api && go test ./internal/api -run Start`. Expected: PASS. Commit "Move the registry of starts to its own file".
- [ ] **Step 2:** Write the failing test `TestTheListingNamesTheStartOfTheSessionAskedAbout`: a chat started from the browser; `GET /api/v2/terminal/sessions` has no start; `?session=<its id>` has one, `state` `started`, `session.id` the same; another account asking about that id gets none; after dismissal none.
- [ ] **Step 3:** Run it. Expected: FAIL, no start listed.
- [ ] **Step 4:** Add the parameter; `terminal.go` passes the `session` it already reads. State the rule in `docs/terminal-launch.md` where the listing is described.
- [ ] **Step 5:** `go test ./internal/api -run 'Start|Listing' -race`. Expected: PASS. Commit "List the start of the session that is open".

### Task 2: Tell a person whose start needs them

**Files:** Create `internal/api/start_tell.go`, `start_tell_test.go`; modify `internal/notify/notify.go` (catalogue), `start_registry.go`, `start_routes.go` (`terminalStartRead`), `start_end.go`, `session_starts.go`; docs `docs/terminal-launch.md`.

**Interfaces:** Produces the kind `session_not_started` (Audience `User`, Group "Sessions", Label "A session could not start", Description "A session you started from the browser could not start, or needs an answer first. Shown in reet.", Tone "warning", no Template, so never an email); `heldStart.read time.Time`, set by `func (r *sessionStarts) read(key string)`; `var startUnread = 10 * time.Second`.

- [ ] **Step 1:** Write the failing tests, with `startUnread` at 20 ms:

```go
func TestAStartThatFailsUnreadTellsItsPerson(t *testing.T)     // one row: Kind session_not_started, Title “<title>” could not start, Body the start's sentence, Link /sessions?view=terminal&agent=<machine>&start=<id>
func TestAStartThatWaitsUnreadTellsItsPerson(t *testing.T)     // Title “<title>” is waiting for an answer, Body the pause's sentence; skills then yolo make two rows
func TestAStartThatWasReadSinceItFailedTellsNobody(t *testing.T) // GET {id} after the failure and before the time is up: no row; reading the listing instead: a row
func TestOtherEndsTellNobody(t *testing.T)                     // started, stopped, answered in time, dismissed in time, by mcp, by machine: no row
```

- [ ] **Step 2:** `go test ./internal/api -run Tell -race`. Expected: FAIL.
- [ ] **Step 3:** Implement `func (s *server) tellOfStart(uid int64, key string)`: called when a browser's start fails or pauses; after `startUnread` it reads the start again and emits only if it is still in that state and was not read since it came to it. The event's Key is `start:<id>:failed`, `start:<id>:skills` or `start:<id>:yolo`, so nothing is told twice. Its wait ends with the server's context: a server that closes tells nothing and is not held up.
- [ ] **Step 4:** `go test ./internal/api ./internal/notify -race -run 'Tell|Start|Notif'`. Expected: PASS. Handoff `START-PAGE-1.md`. Commit "Tell a person when their session could not start".

### Task 3: A start in the browser: calls, words and rules

**Files:** Modify `web/src/lib/terminal/api.ts`; create `web/src/lib/terminal/starts.ts`, `starts.test.mjs`, `watchStart.ts`, `watchStart.test.mjs`.

**Interfaces:** Produces, in `api.ts` (fields as `startView` in `internal/api/start_routes.go` has them):

```ts
export type SessionStart = { requestId: string; state: 'starting'|'paused'|'stopping'|'started'|'failed'|'stopped'; by: string; title: string; tool: string; where: 'vm'|'machine'; … steps: StartStep[]; now: number }
export type StartAsk = LaunchRequest & { agentId: string; requestId: string; title: string; where: 'vm'|'machine'; repo?: string; from?: 'github'|'folder'; images?: number }
export async function terminalInventory(signal?, include?): Promise<{ sessions: TerminalSession[]; starts: SessionStart[] }>   // starts [] from an older server
export async function postStart(ask: StartAsk, signal?): Promise<SessionStart>
export async function readStart(id, signal?): Promise<SessionStart>
export async function stopStart(id): Promise<SessionStart>
export async function answerStart(id, pause: 'skills'|'yolo'): Promise<SessionStart>
export async function retryStart(id, requestId, from?: 'folder'): Promise<SessionStart>
export async function dismissStart(id): Promise<void>
export async function messageStart(id, messageId, text): Promise<SessionStart>
export async function putStartImage(id, n, image: Blob, signal?): Promise<void>
export async function startImage(id, n, signal?): Promise<Blob>
export const startHref = (start: Pick<SessionStart, 'machine'|'requestId'>): string
export const newStartId = (): string                              // 32 lower-case hex
```

in `starts.ts`:

```ts
export type StartAction = 'retry'|'copy'|'change'|'answer'|'stop'|'dismiss'|'sessions'
export function stepText(start: SessionStart, step: StartStep, project?: string): string
export function startHeading(start): string
export function startWord(start): string                        // the pill
export function startLine(start): string                        // the sidebar
export function clock(ms: number): string                       // 0:27, 1:05:09
export function took(ms: number): string                        // 21 s, 1 min 12 s, 1 h 4 min
export function stepTime(step, now): string                     // '' for a step with neither time
export function readyLine(start): string
export function startActions(start): StartAction[]
export function startRows(starts, sessions): { starts: SessionStart[]; sessions: TerminalSession[] }
export function standIn(start): TerminalSession                  // id 'start:<requestId>', state 'creating'
export function startRefusal(e: unknown): string                 // the server's own sentence for a start's codes, else refusalText
```

and `watchStart(id, { onview, ongone, onlost, signal, read?, visible? })` in `watchStart.ts`.

- [ ] **Step 1:** Write the failing tests: `stepText`, `startHeading`, `startWord`, `startLine` over the two tables above, one assertion a cell; `took(72_000) === '1 min 12 s'`, `clock(27_400) === '0:27'`, a clock that ran backwards is `0:00`; and the rules:

```js
actions({state:'starting', canStop:true})                          → ['stop']
actions({state:'starting', canStop:false})                         → []
actions({state:'paused', canStop:true, pause:{kind:'skills'}})     → ['answer','stop']
actions({state:'failed', by:'browser', canRetry:true, canCopy:true}) → ['retry','copy','change','dismiss']
actions({state:'failed', by:'browser', canRetry:true, uncertain:true}) → ['retry','sessions','dismiss']
actions({state:'failed', by:'browser', canRetry:true, code})       → ['change','dismiss'] for project_exists, tool_not_installed, acp_trust_required, prompt_too_long, yolo_not_allowed, yolo_refused, tool_unavailable, no_chat_for_tool, launch_option_unsupported, launch_option_needs_update
actions({state:'failed', by:'browser', canRetry:false})            → ['change','dismiss']
actions({state:'failed', by:'mcp'})                                → ['dismiss']
actions({state:'stopped', by:'browser'})                           → ['change','dismiss']
```

  `startRows`: a running or failed start whose session is listed keeps the start and drops the session; a started one the other way round. `watchStart`: reads at once, then after 1 s while running and 5 s while paused; does not read while not visible and reads at once when it is again; stops at `failed`, `stopped`, `started`; a 404 calls `ongone(last)` once with the newest view it had; any other error calls `onlost` and it goes on.
- [ ] **Step 2:** `node --test web/src/lib/terminal/starts.test.mjs web/src/lib/terminal/watchStart.test.mjs`. Expected: FAIL, no such module.
- [ ] **Step 3:** Implement. `terminalSessions` stays, as `(await terminalInventory(…)).sessions`.
- [ ] **Step 4:** Run them, then `npm run check` in `web/`, which runs every unit test too. Expected: PASS. Commit "Add the browser's side of a start".

### Task 4: The steps, as a card and in a terminal's frame

**Files:** Create `web/src/lib/terminal/StartSteps.svelte`, `web/tests/helpers/starts.mjs`, `web/tests/start-page.e2e.mjs`; modify `web/tests/ci-terminal-ui.txt`.

**Interfaces:**
- Consumes `starts.ts`.
- Produces `<StartSteps start frame={'card'|'terminal'} project busy lost onact={(action: StartAction) => void} />`; `web/tests/helpers/starts.mjs`: `serveStarts(page, { starts, onpost, session })`, which answers every route of a start from fixtures, lets a test move a start on (`starts.step(id, change)`) and records what was sent (`seen.posts`, `seen.stops`, `seen.answers`, `seen.retries`, `seen.messages`, `seen.images`, `seen.dismissed`); `startView(over)`, a whole `startView`.

What it draws, from the approved pictures: a box at most 704 px wide; heading at the left and the whole time at the right; one row a step with a round mark (✓ done, a ring with its number running, its number waiting, ! failed or paused), its name, its sentence and its time; a moving bar without a figure under the running one; a rule; the sentence about leaving and **Stop**. A failed one has the `--bad` border, "Nothing was sent to it" for the time where that is true, and a tinted box under the failed step with the server's sentence, `detail` in `code` under it, and the buttons (Try again primary, Copy my folder instead, Change the setup and Dismiss quiet). A pause has its box in `--warn` with **Start without them** or **Start, asking me first**, and **Stop**. The terminal's frame has the same rows in its monospaced face on the terminal's own colours.

- [ ] **Step 1:** Write the failing suite over `/sessions?view=terminal&agent=…&start=…` as far as the card goes: each state at 390 and 1440, light and dark. At 390 the step names are not shown and no line runs out of the page. Assert the texts of a start at `code` (✓ 21 s, 0:27 counting on, 3, 4), the failed box, both pauses, buttons 44 px high with a coarse pointer, `animation-name: none` on the bar with reduced motion, and one `role="status"` element that changes once a step and never with the clock.
- [ ] **Step 2:** Implement the component, mounted by the smallest page that shows it (Task 5 completes it). The clock is the server's `now` plus the time since it was read.
- [ ] **Step 3:** `npm run build`, serve it and run the suite as AGENTS.md says. Expected: PASS. Look at every screenshot against the approved pictures. Commit "Show the steps of a start".

### Task 5: The start's page and its row

**Files:** Create `StartView.svelte`, `StartDetails.svelte`, `UserBubble.svelte`; modify `TerminalWorkspace.svelte`, `SessionSidebar.svelte`, `sessions/SessionScreen.svelte`, `ChatPane.svelte` (only the move of the bubble); suite `start-page`.

**Interfaces:**
- Consumes tasks 3 and 4.
- Produces `SessionScreen` prop `starting?: { word: string; tone: 'starting'|'waiting'|'failed'|'ended'; panel: Snippet }`: with it the pill says `word`; the panel stands where `ContextPanel` does; the terminal tools, the Chat and Terminal switch, Ask Gaffer and Session actions are not drawn; and the session is not marked seen, not given to Gaffer as context, and its YOLO setting is not read. `SessionSidebar` props `starts: SessionStart[]`, `selectedStart: string`, `onstart(start)`. In the workspace `selectedStart` (from and to the address), `openStart(start: SessionStart)`.

- [ ] **Step 1:** Extend the suite, failing first:
  - The address opens the page with the title, the line under it as `headerMeta` words it for a session (so that it stays when the session comes), the pill, the prompt as the first bubble with its pictures, the card, and the panel: Machine, On, Project, Branch (a grey bar until it is known) and, under Changed files, "Shown once the code is there."
  - The row: title, "Starting · cloning", an amber dot, one thin segment a step; failed: "Not started", a red dot, no segments; in its project's group and under every other grouping; in the narrow rail; the tab title says "Starting" with the title. Opening another session and coming back by the row shows the same start further on. A reload at each of the four steps shows the same step.
  - `start` in the address does not let the first running session be opened instead of it.
  - Stop: "Stopping…", then "Stopped before OpenCode started" with the server's sentence. Try again and Copy my folder instead change `start` in the address to the new id and show the new start; Dismiss leads to `/sessions?view=terminal`.
  - A start by `mcp`: Stop, no composer, "You can leave this page. reet carries on."
  - Review Focus 2: a 404 after a view that was running and named no session: "reet restarted while this was starting."; after one that named a session: "reet no longer holds this start. …" with a link to that session and no other button; with no view before it: the same sentence with a link to `/sessions`.
  - Review Focus 4: `start_ended`, `start_too_late`, `pause_over`, `retry_unavailable` and `start_not_held` as the answer to a press each make the page read the start again and show it; none leaves an error on the page.
- [ ] **Step 2:** Run it. Expected: FAIL.
- [ ] **Step 3:** Implement. The workspace reads `terminalInventory`; the rows go through `startRows` and `standIn`, so ordering and grouping are the ones there are. The start is watched while it is selected. `UserBubble` is moved markup and style, with no change to a chat.
- [ ] **Step 4:** Build and run, two at a time: `start-page`, `terminal-workspace`, `sessions-phone`, `chat`, `terminal-focus`, `navigation`, `phone-zoom`. Expected: PASS. Commit "Open a start on its session's page".

### Task 6: Write to it, and become the session

**Files:** Modify `StartView.svelte`, `TerminalWorkspace.svelte`, `ChatPane.svelte`; suite `start-page`.

**Interfaces:** Produces `ChatPane` prop `opening?: { prompt: string; line: Snippet }`: while the chat has not been read yet, the prompt's bubble and the line stand in for its loading state; then the line stands after the first message of the person, or first where there was no prompt.

- [ ] **Step 1:** Extend the suite, failing first:
  - The composer, for chats only: placeholder "Add anything you forgot. {tool} reads it after your prompt.", note "Approvals: YOLO · queued until it starts" or "Approvals: Ask me · queued until it starts". A message sent shows under the card as "Queued"; it is posted once with an id that a second press after a lost answer repeats. `messages_full` and a text over 8,000 bytes are said at the composer, and the text stays in it. When the start fails the queued messages stay in view and the composer is off, until it is tried again.
  - The start becomes `started`: the address becomes the session's with `history.length` unchanged; no document is loaded; the header's box moves 0 px, the prompt's bubble and the composer at most 1 px; the pill says the session's word; "Ready in 1 min 12 s." and **Show steps**, which opens the steps in place. After a reload the line is there again; when the listing no longer names the start it goes.
  - Review Focus 3: with "and check the li" in the composer and the cursor after "the", the session arrives: the same text and cursor, focused, in the chat's composer.
  - A start that `started` with messages its chat refused: "1 message did not reach OpenCode." with its text and **Send it again**, which sends it to the chat's queue under the same id and then dismisses the start.
  - A terminal agent: the steps in the terminal's frame, no composer, then the terminal, with no line.
  - A start page opened when the start has already worked goes straight to the session.
- [ ] **Step 2:** Run it. Expected: FAIL.
- [ ] **Step 3:** Implement. The words in the composer go over by `keepDraft(session.id, …)`; the cursor and focus are set once the chat has drawn.
- [ ] **Step 4:** `start-page`, `chat`, `chat-claude`, `chat-codex`, `chat-cline`, `chat-antigravity`, `gaffer-chat`, `terminal-workspace`. Expected: PASS. Changelog fragment `start-page.md`, handoff `START-PAGE-2.md`. Commit "Turn a start into its session without a reload".

### Task 7: The form posts one start

**Files:** Modify `StartAgentDialog.svelte`, `TerminalWorkspace.svelte`, `Home.svelte`, `ProjectsBar.svelte`, `MachineFleet.svelte`; suites `vm-start`, `start-agent`, `start-agent-source`, `launch-base`, `launch-options`, `home`, `desks`, `session-board`, `agent-accounts`, `chat*`, `vm-session`, `machines-fleet`, as far as each presses Start in this form.

**Interfaces:** `StartAgentDialog` prop `onstarted: (start: SessionStart) => void | 'leaving'`, `onleavefailed: (start: SessionStart) => void`. Its other callers go to `startHref(start)`; the workspace calls `openStart`.

What is posted: for a folder or a project on the machine, a repository that is a project there, or a VM that is there: `where: 'machine'` and the launch the form builds today. For a new VM: `where: 'vm'`, the machine's `agentId`, and `projectId` with `from`, or `repo`; no `dir`, `worktree` or `project`. For a repository to clone on the machine: `where: 'machine'` with `repo`. The checks before Start (YOLO, trust, a base behind GitHub) stay as they are, for a start on the machine. The form's own waiting for a clone, its three pauses and its call of `createTerminal` go.

- [ ] **Step 1:** Change `vm-start` first: the body posted for each of the five cases above, compared whole; the page that opens is the start's; a refusal (`machine_locked`, `clone_limit`, `yolo_not_allowed`, `project_limit`) stays in the form, in the server's words, with the field it names focused.
  - Review Focus 1: the first post is dropped, the second press sends the same `requestId` and the same body, and one start is held; `start_restarted` is said and leads to Sessions.
  - Review Focus 5: three pictures; the second is answered 429 `upload_rate_limited` twice. The form says "Sending picture 2 of 3…", waits 5 s between tries, gives up after 90 s with the server's sentence, and posts `images: 3` once, after them. `images_full` and `upload_too_large` name the picture.
  - A repository to clone on the machine: the form reads the projects again before it posts, and one that has become a project there since it opened is started in that project. A clone that still fails with `project_exists` is said on the start's page, whose Change the setup finds the project.
- [ ] **Step 2:** Run it. Expected: FAIL.
- [ ] **Step 3:** Implement, and take out what nothing uses any more. `cloneForStart.ts` stays: the launch bar, the terminal form and Continue in a new VM use it.
- [ ] **Step 4:** Move the other suites to `helpers/starts.mjs`. An assertion about what is started keeps its meaning and is read from `seen.posts`; one about waiting in the form goes to `start-page`, or away where that has it.
- [ ] **Step 5:** `npm run check` and every suite named above, two at a time. Expected: PASS. Commit "Start an agent on its session's page".

### Task 8: Change the setup

**Files:** Modify `starts.ts` (`formOf`), `starts.test.mjs`, `StartAgentDialog.svelte`, `TerminalWorkspace.svelte`; suite `start-page`.

**Interfaces:**

```ts
export type StartForm = { agentId: string; projectId: string; repo: string; dir: string; inVM: boolean; from?: 'github'|'folder'; keptVM?: { agentId: string; host: string; projectId: string }; tool: string; structured: boolean; model: string; effort: string; provider: string; base: string; pullLatest?: boolean; with: { projectId: string; label: 'change'|'reference' }[]; prompt: string; yolo: boolean; trust: boolean }
export function formOf(start: SessionStart): StartForm
```

`StartAgentDialog` prop `again?: { form: StartForm; images: File[]; lost: number; messages: { id: string; text: string }[]; old: string }`.

- [ ] **Step 1:** Unit tests of `formOf`: a saved project in a new VM, a repository in a VM, a repository on the machine, a folder, a failed one whose code reached its VM (the same choices as it was asked with, and `keptVM`), a Cline source, linked projects. Every field of `StartForm` is asserted in each.
- [ ] **Step 2:** Suite, failing first: **Change the setup** on a failed start opens the form with every choice, the prompt and both pictures; Start sends the pictures and posts under a new id, sends the held messages again under their own ids, then dismisses the old start and opens the new one. With the agent missing from its VM: "The microVM is ready, but it has no OpenCode.", and the form says "Starts in vm-42e0, which has the code." and posts that VM's `agentId` and `projectId` with `where: 'machine'`. Once the machine, project, repository or Runs is changed it makes a new one. A VM that has gone meanwhile (404, `vm_destroyed`): the form posts once more for a new one and says "The microVM from before had gone, so reet makes another." Back leaves the failed start as it was. After "reet restarted…" the form is filled from the last view, and says "2 pictures are gone. Attach them again." YOLO is still chosen, and is not once the machine is changed.
- [ ] **Step 3:** Implement. Pictures are read before the form opens; one that cannot be read counts as `lost`.
- [ ] **Step 4:** `starts.test.mjs`, `start-page`, `start-agent`, `vm-start`. Expected: PASS. Commit "Change a start's setup and start it again".

### Task 9: Desks

**Files:** Modify `desks/DeskScreen.svelte`; suite `desks`.

- [ ] **Step 1:** Suite, failing first: Start an agent on a desk shows the same card on the form's own page ("Start an agent"), then puts the agent on the desk in a new tab, as now. Back during the wait leaves the desk as it was, and says "“{title}” is still starting. It will be in Sessions." with a link to the start. A failure shows the card's own box; Change the setup opens the form as filled in. A chat ends in the notice it ends in today.
- [ ] **Step 2:** Implement with `StartSteps` in `LaunchPage` and `watchStart`; once it has started, the session is read by `terminalInventory(signal, id)` and given to `agentStarted`.
- [ ] **Step 3:** `desks`, `launch-options`. Expected: PASS. Commit "Show a desk's agent starting".

### Task 10: Notes, the whole suite, a real run

**Files:** `docs/terminal-launch.md` (the web form now uses the starts; the page), `docs/` pages that describe Start an agent, `changelog.d/start-an-agent-page.md`, `docs/handoffs/log/START-PAGE-3.md` (what parts 4 and 5 need: `StartSteps` with `frame="terminal"`, `standIn`, `openStart`).

- [ ] **Step 1:** Write them.
- [ ] **Step 2:** `npm run check`, `npm run build`, every suite in `ci-terminal-ui.txt`, `go vet ./...`, `go test ./...` in its six shards. Expected: PASS.
- [ ] **Step 3:** Against a real reet server and machine in the container: a start on the machine that works; a clone that fails, then Try again; a page closed and opened during the clone; the server restarted during it. Screenshots at 390 and 1440, light and dark, for the person to look at. Say plainly what was not real: microVMs, the agents' own programs, GitHub.
- [ ] **Step 4:** Review of the whole branch, one round of fixes, then the pull request.
