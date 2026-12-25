# The Plain Terminal's Start Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Pressing New terminal opens the terminal's page at once, which shows each step in the terminal's own frame, can be left and found again, and has the shell's prompt under the steps when the shell opens.

**Architecture:** The server already carries a start with no agent (part 2), and the start's page already draws one (part 3). What is left is in the browser: the two New terminal pages post one start where they now make the microVM themselves and wait, the form can be filled in again from a start, and the steps stay over the shell once it is open. The only change to the server is one sentence.

**Tech Stack:** Svelte 5 (runes), TypeScript, node unit tests, Playwright suites; Go for one sentence in task 1.

**Spec:** `docs/superpowers/specs/2026-12-23-starting-a-session-design.md`, part 4 of its "Order of work": "A plain terminal", "When it does not go to plan" and "What is kept". The routes are in `docs/terminal-launch.md`, "Starts the server carries"; what part 3 left is in `docs/handoffs/log/START-PAGE-4.md` and `START-PAGE-5.md`.

## Global Constraints

- Steps are **Machine, Code, Shell**, in that order; a step a start does not have is not shown, so an empty microVM has no Code.
- Address: `/sessions?view=terminal&agent=…&start=<request id>`, replaced by the session's own when the shell opens.
- No percentages and no estimates. Nothing in browser storage.
- **Stop** is not offered at the Shell step.
- A plain shell is not listed in the sidebar; a starting one is, only until it opens.
- Home's launch bar, the backlog, the composer, a desk's new shell in a VM and Continue in a new VM keep the progress they have.
- UI: British spelling, plain words, no em dashes; tokens of `web/src/app.css` or the terminal's own palette only; marks ✓ ! ✕ · …; 44 px touch targets on coarse pointers; light and dark, 390 px and desktop; with reduced motion the bars stand still.
- `web/src/lib/terminal/api.ts` imports `./inflight` and nothing else.
- Never skip, retry or lengthen a test to get green. Never name a product reet was compared with.
- The pull request adds `docs/handoffs/log/START-TERMINAL-1.md` and one fragment in `changelog.d/`.

## Review Focus

1. The answer to New terminal is lost: the next press sends the same request id, so there is never a second shell, on Sessions and on Home. (Tasks 2 and 5)
2. The microVM that a failed start left has gone when the filled-in form is sent: the form says so, and the next press makes a new one. (Task 3)
3. Someone types the moment the shell opens, with the steps still over it: the keys reach the shell without a click. (Task 4)
4. The steps take rows from the shell: on a phone they are one line, ✕ takes them away, and the shell then fills the room. (Task 4)
5. The folder is not on that machine: the start fails at Shell with the machine's words, and Change the setup brings back the folder, the name and the machine. (Task 3)

## Decisions

- **The New terminal page always posts a start, on the machine itself too.** One way out of the page means one thing to learn when an answer is lost. On the machine it takes a second or two, and the page shows it.
- **Quick shells stay as they are:** a press on a machine, Open terminal, a terminal beside an agent, a desk's shell. They have no page to leave and open in about a second.
- **A quick shell whose answer was lost is asked about by the same press again**, not in the form. Today it opens the form, locked, with **Retry creation**; the form no longer makes sessions, so that button goes.
- **The form keeps a lost request while it is open, not after.** A start that was taken is in the sidebar by then.
- **Steps over the shell.** A shell's screen is redrawn whole when a browser joins it, which would wipe anything written into it, so the steps stand above the screen in the terminal's colours. When the shell opens under the eyes of whoever started it they are open; after a reload, and at 650 px wide or less, they are one line, "Ready in 48 s. microVM, code and the terminal.", that opens them. ✕ puts them away for good. While they are open, **Hide steps** and ✕ stand in a row under them, where the foot was, so nothing above moves. (Picked by the owner from three drawings, 25 December 2026.)
- **An agent that runs in a terminal gets the same**, as the design says it is drawn as the plain terminal is. In part 3 its steps just went.
- **No line where nothing was waited for:** a shell in a machine's home folder has no code and no new microVM.
- **Change the setup starts in the microVM that the failed start left**, while the machine, project, source and Runs choice are unchanged. Any of those changed makes a new one.
- **Home's page keeps its look.** Only what its button does changes.

### What the page says

| Where | Words |
| --- | --- |
| Under the steps while they run | The shell's prompt appears here. You can leave this page. reet carries on, and tells you if it can't start. |
| Under a failed one | Your choices are kept for 24 hours, or until reet restarts. [{vm} is kept too.] |
| The form, a microVM from before | {vm} is still there from last time, so the shell opens in it. |
| The form and Home, a lost answer | We didn't hear back, so the terminal may have started. Choosing New terminal again asks about the same request. |
| A quick shell, a lost answer | That shell may not have started. Press its machine again to check the same request. |
| Notification after a restart | reet restarted before it had started, so start it again. |

## File Structure

| File | What it is for |
| --- | --- |
| `web/src/lib/terminal/TerminalForm.svelte` (new) | The New terminal page of Sessions: its fields, moved out of `TerminalWorkspace`, its post and what it says when that fails |
| `web/src/lib/terminal/starts.ts` | `terminalAsk`, `definite`, `LOST_TERMINAL`, `emptyVM`, `showsSteps`; `readyLine` for a shell |
| `web/src/lib/terminal/api.ts` | `StartAsk.empty`, sent by `postStart` |
| `web/src/lib/terminal/appearance.ts` | `terminalPaint`, moved out of `StartSteps` |
| `StartSteps`, `StartDetails`, `StartReady` | A shell's words; `StartReady` in the terminal's colours, with ✕ |
| `TerminalWorkspace.svelte` | Opens the form, fills it in from a start, draws the line over a terminal, asks again about a quick shell |
| `web/src/lib/home/Home.svelte` | Posts a start in place of its own wait |
| `internal/api/start_tell.go` | One sentence |
| `web/tests/helpers/starts.mjs` | `terminalStarts`, for suites that only need the shell to be there |

---

### Task 1: What a start says of a shell

**Files:** Modify `internal/api/start_tell.go`, `web/src/lib/terminal/{api.ts,starts.ts,StartSteps.svelte,StartDetails.svelte}`. Test `internal/api/start_tell_test.go`, `web/src/lib/terminal/starts.test.mjs`, `web/tests/start-page.e2e.mjs`.

**Interfaces:**
- Produces: `StartAsk` gains `empty?: boolean`, and `postStart` sends it only when true.
- Produces in `starts.ts`: `emptyVM(start: SessionStart): boolean`, a start in a new VM with neither `repo` nor `from`.

- [ ] **Step 1: Write the failing tests**

`start_tell_test.go`, beside the test that has `const lost`: a start with no tool that a restart ended is told as `reet restarted before it had started, so start it again.`; one with an agent keeps its sentence.

`starts.test.mjs`:

```js
assert.equal(readyLine(shell({ where: 'machine', steps: ['machine', 'shell'], took: 1000 })), 'Ready in 1 s. The terminal.')
assert.equal(readyLine(shell({ where: 'vm', steps: ['machine', 'code', 'shell'], took: 48000 })), 'Ready in 48 s. microVM, code and the terminal.')
assert.equal(emptyVM(shell({ where: 'vm' })), true)
assert.equal(emptyVM(shell({ where: 'vm', repo: 'acme/site', from: 'github' })), false)
assert.equal(emptyVM(shell({ where: 'vm', from: 'folder' })), false)
assert.equal(emptyVM(shell({ where: 'machine' })), false)
```

`shell` is a small maker in the test, from the file's own start fixture with `tool: ''`.

`start-page`, in the block that has `await see('shell')`: the running foot is the one in the table; a failed shell's foot begins "Your choices are kept" and has no "prompt"; the panel beside an empty microVM has no "Changed files", and beside one with code it has.

- [ ] **Step 2: Run them and see them fail**

`go test ./internal/api -run Tell`, `node --test src/lib/terminal/starts.test.mjs`, `start-page` against a fresh build.

- [ ] **Step 3: Implement**

In `start_tell.go` the sentence depends on `h.plan.launch.Tool == ""`. In `StartSteps` the foot depends on `start.tool`. `StartDetails` leaves out its second section for `emptyVM(start)`. An agent's words do not change. `readyLine` begins with a capital where the terminal is all there is to name.

- [ ] **Step 4: Run them and see them pass**
- [ ] **Step 5: Commit** "Say what a starting terminal is doing in its own words"

---

### Task 2: The New terminal page posts one start

**Files:** Create `web/src/lib/terminal/TerminalForm.svelte`. Modify `starts.ts`, `StartAgentDialog.svelte` (its `definite` becomes the shared one), `TerminalWorkspace.svelte`, `web/tests/helpers/starts.mjs`. Test `starts.test.mjs`; suites `terminal-start`, `vm-start`, `terminal`, `terminal-lifecycle`, `terminal-organisation`, `terminal-workspace`, `workbench`, `start-agent`, `open-terminal`.

**Interfaces:**
- Consumes: `StartAsk.empty`, `newStartId()`, `postStart(ask, signal)`, `startRefusal(e)`, `agentStarted(start)` of the workspace.
- Produces in `starts.ts`:

```ts
export function terminalAsk(form: { agentId: string; title: string; dir: string; project?: FolderProject; vm: boolean; from: 'github' | 'folder' }, requestId: string): StartAsk
export const definite: (e: unknown) => e is TerminalError   // status under 500, or any with a code: the server decided
export const LOST_TERMINAL: string
```

- Produces `TerminalForm` props: `machines: TerminalMachine[]`, `projects: FolderProject[] | undefined`, `sessions: TerminalSession[]`, `agent: string`, `project?: FolderProject`, `onstarted: (start: SessionStart) => void`, `onsignedout: () => void`, `onclose: () => void`.
- Produces in the workspace: `let terminalForm = $state.raw<{ agent: string; project?: FolderProject } | null>(null)` in place of `showCreate`, and `quickShell(agent: string, shell?: Shell)` with `type Shell = { requestId: string; title: string; dir: string }`.
- Produces in the helper: `terminalStarts(page, make)`. A post answers a start that is `started`, with the session that `make(body)` returns; a read of it answers the same. It returns the bodies posted.

- [ ] **Step 1: Write the failing unit test**

`terminalAsk` with request id `R`:

| Form | Ask |
| --- | --- |
| machine, no folder | `{ agentId, requestId: R, title, where: 'machine' }` |
| machine, a typed folder | the same with `dir` |
| machine, a project, picked or by its folder | the same with `dir` and `projectId` |
| VM, a project, `from: 'folder'` | `{ agentId, requestId: R, title, where: 'vm', projectId, from: 'folder' }`, no `dir` |
| VM, no project | `{ agentId, requestId: R, title, where: 'vm', empty: true }`, no `from` |

- [ ] **Step 2: Rewrite the browser cases that wait in the form, and see them fail**

`terminal-start`, with `serveStarts`:
  - New terminal on a machine with a folder and a name: one post, the ask above for a typed folder with `cols: 100` and `rows: 30`; no post to `/terminal/sessions`; the address is the start's; the steps are Machine, Code, Shell in the terminal's frame.
  - The answer is lost (`lose('post')`): the sentence for it, and the fields locked; pressing New terminal again posts the same request id, and there is one start.
  - A refusal (`machine_offline`): the server's sentence in the form, the fields free, and the next press has a new request id.
  - Leave for another session while it runs and come back by its sidebar row; reload on its page: the same steps, no second post.
  - It opens: the row is gone from the sidebar, the tab is there, the address is the session's, the shell is live.

`vm-start`, the New terminal cases: an empty microVM posts `where: 'vm', empty: true`; a project's folder posts `projectId` and `from: 'github'`; nothing is posted to `from-github`; Stop at Code ends as Stopped, and it is not there at Shell.

`open-terminal` and `terminal-start`, quick shells: the answer is lost, the machine is pressed again: the same request id, and the form is never shown.

The other suites use `terminalStarts` where they press New terminal, and keep what they check.

- [ ] **Step 3: Implement**

`TerminalForm` takes the markup of the `createForm` snippet and its styles as they are, inside `LaunchPage title="New terminal session"`. The title sent is what was typed, or `titleFor('', dir)`, as today. The post has 15 seconds; a 401 calls `onsignedout`.

In the workspace, `create`, `Creation`, `vmLine` and every `terminal…` field go. `openTerminalFromCard` calls `quickShell` with `openTerminalRequestId(agent)`, which is cleared once the shell is there or refused. `unheard: Record<string, Shell>` holds a quick shell whose answer was lost, by machine, and its notice has a button **Check again** that calls `quickShell`. New session opens its choice whatever is unheard.

- [ ] **Step 4: Run the unit tests, `svelte-check` and the nine suites, two at a time**
- [ ] **Step 5: Commit** "Open the terminal's page as soon as a terminal is started"

---

### Task 3: Change the setup of a terminal

**Files:** Modify `TerminalForm.svelte`, `TerminalWorkspace.svelte` (`changeSetup`), `starts.ts`. Test `starts.test.mjs`, `start-page`.

**Interfaces:**
- Consumes: `setupOf(id, …)` and `machinesFor(…)` of `actOnStart.svelte.ts`, `StartAgain`, `StartForm.keptVM`, `dismissStart(id, signal)`.
- Produces: `StartForm.title: string`, from `formOf`, which is '' for a name that `titleFor('', dir)` gives by itself; `TerminalForm` prop `again?: StartAgain`, which the workspace's `terminalForm` holds too; `terminalAsk` form field `kept?: { agentId: string; project: FolderProject }`, which gives `{ agentId: kept.agentId, requestId, title, where: 'machine', projectId, dir }` from that project.

- [ ] **Step 1: Write the failing tests**

`starts.test.mjs`: the ask for `kept`, for a project's microVM and for an empty one; `formOf` with a typed name, and with "Terminal · site" for `/work/site`, which gives ''.

`start-page`, a failed shell start with `by: 'browser'`:
  - Failed at Shell because the folder is not there: Change the setup opens "New terminal session" and not "Start an agent", with the machine, the folder and the name as they were. New terminal posts a new id, the page goes to it, and the old start is dismissed.
  - Failed after its microVM was made: the form says "vm-42e0 is still there from last time, so the shell opens in it." and posts `where: 'machine'` with that microVM's id. With **Copy my folder** chosen the line goes, and it posts `where: 'vm'`.
  - That microVM has gone (`vm_destroyed`): the server's sentence, the line is gone, and the next press posts `where: 'vm'` with a new id.
  - Closing the form leaves the start as it was, with the keyboard on the button that opened it.
  - reet restarted under the page: Change the setup fills in the form from what the page last read.

- [ ] **Step 2: Run them and see them fail**
- [ ] **Step 3: Implement**

`changeSetup` opens `terminalForm` when the read start has no tool. The microVM counts as gone on `project_not_found`, `project_folder_mismatch`, `project_machine_mismatch` and `vm_destroyed`, and when its project is not in the list that was just read. The old start is dismissed once the new one is held; a failure to dismiss it is let be, as for an agent.

- [ ] **Step 4: Run them and see them pass, with `vm-start` and `start-agent`**
- [ ] **Step 5: Commit** "Fill in the terminal form again from a start that failed"

---

### Task 4: The steps over the shell's prompt

**Files:** Modify `appearance.ts`, `StartSteps.svelte`, `StartReady.svelte`, `starts.ts`, `TerminalWorkspace.svelte`. Test `starts.test.mjs`, `start-page`.

**Interfaces:**
- Produces in `appearance.ts`: `terminalPaint(look: Look, agentId: string): string`, the inline style that `StartSteps` makes now.
- Produces in `starts.ts`: `showsSteps(start: SessionStart): boolean`: not structured, and in a new VM or with a Code step.
- Produces `StartReady` props: `terminal?: boolean` (the terminal's colours), `open?: boolean` (the steps shown at first), `ondismiss?: () => void` (shows ✕, named "Put the steps away"). `onagain` becomes optional.

- [ ] **Step 1: Write the failing tests**

`starts.test.mjs`: `showsSteps` for a shell in an empty VM (true), in a folder on the machine (true), in the machine's home folder (false), an agent in a terminal (true), a chat (false).

`start-page`:
  - A shell opens while its page is looked at, at 1440 px: the three steps with their times are above the prompt, with one row under them that has only Hide steps and ✕; `document.activeElement` is in the terminal; `echo hi` typed without a click reaches the socket.
  - The header, the sidebar and the panel keep the boxes they had while it started, and the steps keep their left edge.
  - ✕: the start is dismissed, the line is gone, the shell's box grows by the height the line had, a resize with more rows reaches the socket, and the terminal has the focus.
  - A reload of the open session: one line, "Ready in 48 s. microVM, code and the terminal.", and **Show steps** opens them.
  - 390 px: one line from the start, ✕ and Show steps at least 44 px each way, no sideways scroll; hidden while the phone's keyboard is open.
  - Theatre hides it.
  - An agent in a terminal: the same line, in place of the assertion that there is none.
  - Light and dark: its background is the terminal's, and its text has a contrast of 4.5 to 1.

- [ ] **Step 2: Run them and see them fail**
- [ ] **Step 3: Implement**

With `terminal`, `StartReady` draws the steps first and its row after them: open, the row has only its buttons; folded, it is the line with Show steps and ✕. It is the same button in both, so the focus stays on it. The line is drawn over `TerminalPane` for `opened` when `showsSteps(opened)` and the session is not structured. `open` is true only when the start's page became this session in this page load, at more than 650 px. `becomeSession` moves the focus to `.start-ready button` for a chat only. ✕ calls `dismissStart` and takes the start out of the list at once; a failed dismissal other than 404 puts it back with `startRefusal`.

- [ ] **Step 4: Run them and see them pass, with `terminal`, `terminal-phone` and `terminal-tabs`**
- [ ] **Step 5: Commit** "Keep the steps of a start over the shell that it opened"

---

### Task 5: Home's New terminal

**Files:** Modify `web/src/lib/home/Home.svelte`. Test `home`, `vm-start` (its Home cases), `first-session`.

**Interfaces:**
- Consumes: `terminalAsk`, `definite`, `LOST_TERMINAL`, `postStart`, `startRefusal`, `startHref`.
- Produces: `terminalAsks: Record<string, StartAsk>` in place of `shellRequests`, under the keys it has now.

- [ ] **Step 1: Change the suites and see them fail**

`home`: the machine's menu and the New terminal page each post one start, and the page goes to `/sessions?view=terminal&agent=a1&start=…`; after a lost answer the second press has the same request id; a refusal is said on Home, and the next press has a new id. `vm-start`: an empty microVM, a project's from GitHub, and Copy my folder after a lost GitHub start, which is a start of its own. Nothing is posted to `from-github` or `/terminal/sessions`.

- [ ] **Step 2: Implement** `startTerminalOn` as: ask, post with 15 seconds, `location.assign(startHref(start))`. The wait, `made` and the import of `vmForTerminal` go; `DeskScreen` is then its only user.
- [ ] **Step 3: Run the three suites and see them pass**
- [ ] **Step 4: Commit** "Start a terminal from Home on its own page"

---

### Task 6: Notes, everything together, a real run

**Files:** Create `docs/handoffs/log/START-TERMINAL-1.md`, `changelog.d/start-a-terminal.md`. Modify `docs/start-agent-session.md` (the plain shell paragraph, and "After you press Start"), `docs/terminal-launch.md` (who posts a start), `docs/reet-microvms.md` ("A terminal in a reet microVM"), `docs/terminal-workspace.md` (New session, and unconfirmed creations).

- [ ] **Step 1: Write the pages and notes.** The handoff entry says what part 5 can use and what was not checked.
- [ ] **Step 2: Run everything:** `npm run test`, `svelte-check`, `npm run build`; the suites of tasks 1 to 5 with `desks`, `session-board` and `vm-session`, on one build; `gofmt`, `go vet` and the start tests of `internal/api` with `-race`.
- [ ] **Step 3: A real run** of the server with one enrolled machine without microVMs: a terminal in the home folder, one in a folder, one in a folder that is not there, a reload while one starts, and ✕. Look at light, dark, 390 px, desktop and reduced motion.
- [ ] **Step 4: Review the whole branch, open the pull request as a draft, and drive it to green.**

Left for a person with a machine that has microVMs: one terminal in an empty one and one with a project's code, with the page closed while they start.
