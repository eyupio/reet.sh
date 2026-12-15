# The choice at start, in Start an agent: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Start an agent, From GitHub, on a machine that can run VMs, offers "Runs: In a VM / On the machine" and
starts the session in a fresh VM.

**Architecture:** The controller already makes the VM and clones into it when `POST
/api/v2/folder-projects/from-github` is sent `vm: true`, and says the step while it runs (MICRO-VM-10). This slice is
the web client only: one pure function says what to offer for a machine, `cloneForStart` sends `vm` and words the
steps, and the dialog resolves the new VM as the session's machine from `terminalFleet` (MICRO-VM-14) and starts on
it by the path it uses for any machine.

**Tech Stack:** Svelte 5, TypeScript, node:test, Playwright browser suites against a built UI.

**Spec:** `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`, "Part 2: the choice at start".

## Global Constraints

- British spelling, plain words, no em dashes in UI copy; colours from the design tokens only; sizes in px; 44 px
  touch targets on coarse pointers; checked light and dark, 390 px and desktop.
- `web/src/lib/terminal/api.ts` may import `./inflight` only.
- A VM is never offered as a machine to choose: every picker still reads the machines alone.
- A failure names its step (the controller's sentence is shown as it is) and never falls back to the host.
- YOLO keeps every gate it has: nothing here touches it.
- A new browser suite is registered in `web/tests/ci-terminal-ui.txt`.

## Review Focus

- A machine with `vmHost.missing`: the line says what is missing and no choice is shown; the start runs on the machine.
- A machine that reports nothing about VMs (an older reet): no line at all, and nothing is sent that it did not get
  before.
- "On the machine" chosen: the request has no `vm`, and a project already cloned there is reused as before.
- "In a VM" with the repository already a project on the machine: a new VM is still made (no reuse).
- The VM's host hands no `GH_TOKEN`: the line says only a public repository can be cloned and nothing pushed.

---

### Task 1: say what to offer (`vmChoice`)

**Files:** Modify `web/src/lib/vmHost.ts`, `web/src/lib/terminal/api.ts` (type only); Test
`web/src/lib/vmHost.test.mjs`.

**Interfaces:**
- Produces: `Capabilities` gains `vmMake?: boolean; vmEnd?: boolean`.
- Produces: `vmChoice(machine: { host: string; capabilities?: Capabilities } | undefined, github: boolean):
  { offer: boolean; line: string } | undefined`.

- [ ] Step 1: failing tests in `vmHost.test.mjs`, one per row, with `host: 'studio'`:
  - no machine, or no `capabilities.vmHost` → `undefined`.
  - `vmHost.missing: ['no template']` → `{ offer: false, line: 'studio cannot run VMs yet: no template.' }` (only
    the first reason; a reason's own final full stop is not doubled).
  - `vmHost` with no `missing` but `vmMake` or `vmEnd` not true → `{ offer: false, line: 'studio needs a newer reet
    to start a session in a VM.' }`.
  - able, `github` false → `{ offer: false, line: 'A VM needs a repository on GitHub. Choose From GitHub to start in
    one.' }`.
  - able, `github` true, `signIns: ['GH_TOKEN']` → `{ offer: true, line: 'A fresh VM from this machine\'s template.
    Nothing else on studio is visible to it.' }`.
  - able, `github` true, no `GH_TOKEN` among `signIns` → the same line followed by ` Its VMs are handed no GitHub
    sign-in, so only a public repository can be cloned and nothing can be pushed.`
- [ ] Step 2: run `node --test src/lib/vmHost.test.mjs`. Expected: FAIL, `vmChoice` is not exported.
- [ ] Step 3: implement `vmChoice` and add the two capability fields.
- [ ] Step 4: run it again. Expected: PASS.
- [ ] Step 5: commit "Say when a session can start in a VM".

### Task 2: clone into a VM for a start (`cloneForStart`)

**Files:** Modify `web/src/lib/terminal/api.ts`, `web/src/lib/cloneForStart.ts`, `web/src/lib/githubRepo.ts` (type
only, if `CloneStatus`/`CloneEnd` live there); Test `web/src/lib/cloneForStart.test.mjs` (new; transpile as
`githubRepo.test.mjs` does, with `addFromGitHub` and `cloneStatus` passed in).

**Interfaces:**
- Produces: `addFromGitHub(host, repo, name, signal?, { temporary?, vm? })` sends `vm: true` only when asked.
- Produces: `CloneStatus` gains `stage?: 'vm' | 'connect' | 'clone' | 'skills'` and `withoutSkills?: boolean`.
- Produces: `cloneForStart(host, machine, typed, projects, signal, { onwaiting?, vm?, api? })` answers
  `{ project, withoutSkills?: boolean }` on success. `api` is `{ addFromGitHub, cloneStatus }`, the real ones by
  default, so the test needs no module mocking.
- Produces: `vmStageLine(stage: string | undefined, repo: string, machine: string): string`: `vm` and `connect` →
  `Starting a VM on studio…`; `clone` → `Cloning owner/name in the VM…`; `skills` → `Fetching skills…`; anything else
  → `Starting a VM on studio…`.

- [ ] Step 1: failing tests: with `vm`, a project already cloned on the machine is not reused and the request
  carries `{ temporary: true, vm: true }`; each status answer's stage reaches `onwaiting` in the words above; a done
  answer with `withoutSkills` is passed on; without `vm` the known project is still reused and no `vm` is sent; a
  failed answer's sentence is returned as it is.
- [ ] Step 2: run `node --test src/lib/cloneForStart.test.mjs`. Expected: FAIL.
- [ ] Step 3: implement.
- [ ] Step 4: run it and `npm run check`. Expected: PASS, 0 errors.
- [ ] Step 5: commit "Clone into a new VM for a start".

### Task 3: the choice in Start an agent

**Files:** Modify `web/src/lib/StartAgentDialog.svelte`; Create `web/tests/vm-start.e2e.mjs`; Modify
`web/tests/ci-terminal-ui.txt`.

**Interfaces:**
- Consumes: `vmChoice`, `cloneForStart(..., { vm })`, `terminalFleet`, `sessionMachines`.

Behaviour:
- A "Runs" radio group (the Approvals group's markup and classes), under the machine picker, shown when
  `vmChoice(machine, githubVisible)` is defined and `offer` is true: "In a VM" (the default) and "On the machine",
  with the line under it; "On the machine" chosen reads `Runs on studio itself.` When `offer` is false only the line
  is shown, as a hint under the machine picker.
- With "In a VM": the repository hint reads `reet starts a fresh VM on studio, clones owner/name in it and starts
  the agent there.` and never "Starts in your project…".
- On Start: `cloneForStart(..., { vm: true })`; the waiting line shows each step. When done, read `terminalFleet()`,
  take the VM whose `agentId` is the project's `host`, named by `sessionMachines`, and use it as the dialog's machine
  for this start only: the machine picker shows it as its one extra, chosen option; no other picker changes.
- When the done answer has `withoutSkills`, stop before starting and say `The VM is ready, but its skills had not
  arrived. Start again to carry on without them.`; the next Start starts on the VM without cloning again.
- When the VM cannot be read from the fleet: `The VM is ready, but its details could not be read. It is under studio
  on Machines.` and nothing starts.

- [ ] Step 1: failing browser suite `vm-start.e2e.mjs` at 390 and 1440 px, light and dark, with synthetic answers:
  a machine able to run VMs shows the group with "In a VM" checked and the line; Start posts `vm: true`, shows
  "Starting a VM on studio…" then "Cloning … in the VM…", then creates the terminal on the VM's id; "On the machine"
  posts no `vm`; a machine with `missing` shows the line and no radios; a machine with no `vmHost` shows neither; a
  done answer with `withoutSkills` stops with the sentence and the second Start creates the terminal with one clone
  request in all; no horizontal overflow at 390 px.
- [ ] Step 2: build, preview, run it. Expected: FAIL at the first "Runs" assertion.
- [ ] Step 3: implement in the dialog.
- [ ] Step 4: run `vm-start`, `start-agent`, `start-agent-source`, `vm-session` and `npm run check`. Expected: PASS.
- [ ] Step 5: commit "Offer to start an agent in a VM".

### Task 4: notes

- [ ] `docs/handoffs/log/MICRO-VM-15.md` and `changelog.d/vm-start-choice.md`; commit "Note the choice at start".

## Closing checks

- `cd web && npm run check` → 0 errors.
- `vm-start`, `vm-session`, `start-agent`, `start-agent-source`, `add-project-github`, `home` browser suites → ok.
- `go test ./internal/api/ -run 'VM|Clone'` → ok (nothing in Go changes; the route's contract is read, not changed).

Left for later slices: Home's launch bar; a project that already has a GitHub remote (clone at its base branch);
"VM only" machines; ending a VM with its session.
