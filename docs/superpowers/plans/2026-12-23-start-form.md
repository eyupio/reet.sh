# The start form Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A tidier Start an agent form whose footer shows what Start will do as numbered steps, and whose approvals wording is always true.

**Architecture:** Two pure wording functions replace `launchSentence` and the per-agent chat hints. A small `StartPlan.svelte` draws the steps in the page's existing pinned footer. `StartAgentDialog.svelte` is laid out again around them; what it sends does not change, except that trust is now ticked, not implied.

**Tech Stack:** Svelte 5, TypeScript, node test files (`npm test`), Playwright suites in `web/tests`.

**Spec:** `docs/superpowers/specs/2026-12-23-starting-a-session-design.md`, part 1 of its order of work ("The form"). Approved on 23 December 2026.

## Global Constraints

- Browser only: no change to Go, routes or request bodies.
- British spelling, plain words, no em dashes in UI copy. Colours from the tokens in `web/src/app.css` only.
- 44 px touch targets on coarse pointers. Light and dark, 390 px and desktop.
- Nothing is put in browser storage or the URL by this form.
- Steps are named Machine, Code, Skills, Agent. Skills is shown only with a new VM.
- The radio group stays named "Runs", with "In a reet microVM" and "On the machine": five screens and their tests share it.
- No test is skipped or given a longer timeout.

## Review Focus

- A request held after a lost reply: the plan says what was asked for, not what the form or machine list says now. (Task 3)
- Trust ticked for one folder, then the project or agent changes: the tick goes. (Task 3)
- Trust ticked, then the start makes a VM or a clone and moves to its project: the start goes on, without a second ask. (Task 3)
- YOLO picked before an agent is named, so not yet confirmed: the line does not say the agent will not ask. (Task 3)
- A 200 character folder or host: the pinned footer stays short and nothing overflows at 390 px. (Task 2)

---

### Task 1: The words

**Files:**
- Modify: `web/src/lib/agentLaunch.ts` (remove `launchSentence`, add `startPlan`, `keptLine`)
- Modify: `web/src/lib/launch/yoloWording.ts` (add `approvalsLine`)
- Test: `web/src/lib/agentLaunch.test.mjs`, `web/src/lib/launch/yoloWording.test.mjs`

**Interfaces:**
- Produces:
  - `type PlanStep = { name: 'Machine' | 'Code' | 'Skills' | 'Agent'; text: string }`
  - `startPlan(p: { host: string; newVM: boolean; code: string; tool: string; chat: boolean; source?: string }): PlanStep[]`
  - `keptLine(tool: string, chat: boolean, hasPrompt: boolean): string`
  - `approvalsLine(tool: string, name: string, chat: boolean, yolo: boolean, modes?: readonly string[]): string`

- [ ] **Step 1: Failing tests.** `startPlan`:
  - new VM: `[Machine "New reet microVM on studio", Code "Clone acme/site", Skills "As set for studio", Agent "OpenCode, in a chat"]`
  - on the machine: no Skills; Machine is `studio`; Agent `Codex, in a terminal`; with a source `Cline using ClinePass, in a chat`
  - an empty host, code or tool reads `Not chosen yet`

  `keptLine`: a terminal start with a prompt still says `visible to other users of that machine in its process list`, without one says nothing; Claude's chat says its repository settings and hooks are ignored; every chat says its transcript is kept with the session.

  `approvalsLine`: with `yolo` true no answer for any tool, chat or terminal, matches `/asks before/`; OpenCode on YOLO is `OpenCode edits files and runs commands without asking you.`; Codex's chat on YOLO says a request in “Let Codex decide” is left to you; Codex's terminal on YOLO says its sandbox is off; Codex's three Ask me variants keep the sentences they have, chosen by `modes`; a terminal on Ask me is `<name>'s own prompts apply.`; no tool gives `''`.
- [ ] **Step 2:** `cd web && node --test src/lib/agentLaunch.test.mjs src/lib/launch/yoloWording.test.mjs` fails on the missing names.
- [ ] **Step 3: Implement.** `yoloWording.ts` keeps having no imports.
- [ ] **Step 4:** the same command passes.

### Task 2: The plan in the footer

**Files:**
- Create: `web/src/lib/StartPlan.svelte`, props `{ steps: PlanStep[] }`
- Modify: `web/src/app.css` (one shared `.segmented` radio track), `web/src/lib/RunsChoice.svelte` (uses it; legend width from `--legend`)

An `<ol aria-label="What happens when you press Start">`: a numbered ring, the name, the text under it, a line to the next. Text is held to three lines, with the whole of it in `title`. Under 768 px it is a plain list, one step to a row, because the footer is not pinned there.

- [ ] **Step 1: Implement both.** Drawn and checked with Task 3.

### Task 3: The form

**Files:**
- Modify: `web/src/lib/StartAgentDialog.svelte`
- Test: `web/tests/start-agent.e2e.mjs`, `chat.e2e.mjs`, `chat-antigravity.e2e.mjs`, `vm-start.e2e.mjs`

**Interfaces:**
- Consumes: Tasks 1 and 2; `chatNeedsTrust`, `chatTrustText` from `terminal/api.ts`.

Decisions:
- Prompt, approvals and trust on the left. On the right one card with two headed groups. **Where it works:** Project, Machine, Repository or Folder, Runs, Code, worktree code, linked projects. **Who does it:** Agent, Session, Source, Model, Effort. One choice to a row, label beside its control, at every width.
- "Add a machine" sits beside the first heading.
- "Starts in <folder>." goes: the Code step says it. The Code step is `Clone <repo>`, `Copy <dir>`, `New worktree of <folder>, from <base>`, the folder, or `Home folder`. A held request keeps its own steps. While a start runs, the Agent step is read again, since a project or a VM may bring another agent or a chat.
- One approvals line, from `approvalsLine`, in the warning colour when YOLO is confirmed. The reason YOLO is off follows it. A YOLO that waits for its confirmation says `Starts only after a confirmation.`
- The trust box carries the launch bar's sentence. Start stays enabled: pressing it unticked says `Tick “I trust this folder” to start the chat.` beside the buttons and focuses the box, as the form's other mistakes do. The tick is held for the machine, agent, project, folder, repository, Runs and Code it was given for.
- When the chosen machine is the VM this start made, the Runs choice is not drawn, so it cannot say "VMs are off" there.

- [ ] **Step 1: Failing browser checks.** In `start-agent.e2e.mjs` the `.sentence` checks become checks of the plan's text, the held request included; the long folder and host keep the footer under 220 px at 1280 px and the page unscrolled sideways at 390 px. OpenCode's chat: Start unticked posts nothing, says the sentence and focuses the box; ticked, then another folder chosen, is unticked; ticked, the body has `trust:true`. With YOLO confirmed nothing in the form matches `/asks before/`, and a YOLO still waiting for its confirmation says so. In `vm-start.e2e.mjs`: the four steps for a VM, three on the machine; an OpenCode chat ticked once starts in the VM it made.
- [ ] **Step 2:** build, preview, run the four suites: the new checks fail.
- [ ] **Step 3: Implement.**
- [ ] **Step 4:** the four suites pass, then every other suite that opens the form or draws `RunsChoice`: `chat-claude chat-cline chat-codex chat-default-effort start-agent-source launch-base launch-options launch home machines-fleet phone-dialogs phone-zoom sessions-phone session-board desks agent-accounts terminal-start open-terminal gaffer-outcome add-project-github first-session work-order`. `npm run check` passes.
- [ ] **Step 5: Look at it** in light and dark at 1440, 900 and 390 px, against the mock-up: a VM start, an ordinary start, a long name, YOLO on, the terminal and Factory forms that share the Runs choice.

### Task 4: Notes and review

- [ ] `docs/handoffs/log/START-FORM-1.md` and `changelog.d/start-form.md`.
- [ ] A fresh reviewer reads the branch's diff against the spec and this plan. Real findings are fixed.
- [ ] Commit, push, update the pull request.
