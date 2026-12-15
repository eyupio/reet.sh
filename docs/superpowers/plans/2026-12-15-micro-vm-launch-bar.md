# The VM choice on Home's launch bar Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Home's launch bar offers "Runs: In a VM / On the machine" for a repository from GitHub, and can start on a
project whose machine is a VM.

**Architecture:** The web client only. The launch bar's small dialog (`LaunchRepoDialog`) gains the same choice Start an
agent has, from the same `vmChoice`, and clones with `cloneForStart({ vm })`. Home hands the launch bar the machines
plus every VM a project is on (`sessionMachines`), and reads the fleet again when a project arrives on a machine it
does not know. The bar's own pickers still offer no VM.

**Tech Stack:** Svelte 5, TypeScript, node:test, Playwright browser suites against a built UI.

**Spec:** `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md` (part 2: "Start an agent and Home's launch
bar gain one choice when the chosen machine can host VMs").

## Global Constraints

- British spelling, plain words, no em dashes in UI copy. Commit subjects are an imperative sentence with no prefix.
- Colours come from the design tokens; sizes in px as the surrounding CSS does; 44 px touch targets on coarse
  pointers. Check light and dark, 390 px and desktop.
- `web/src/lib/terminal/api.ts` may import `./inflight` only.
- A new browser suite is registered by bare name in `web/tests/ci-terminal-ui.txt`.
- Nothing falls back to the host: a failed start in a VM says the controller's sentence and starts nothing.
- A VM is never offered as a machine to choose: it appears only as the machine of a project that is on it.
- Docs lines are at most 120 characters.

## Review Focus

- A machine that says nothing about VMs: the dialog shows nothing about them and sends no `vm`.
- A project on a VM that was destroyed: the bar says why it cannot start there and does not offer it as ready.
- The fleet read after a VM clone fails: the bar names the project and says its machine cannot be read yet; pressing
  Start sends nothing; nothing clones again.
- A VM whose skills had not arrived: the bar names the project and says so; Start still starts.
- The bar's machine slot, its Home folder options and the dialog's Machine picker never list a VM.

---

### Task 1: The choice in the launch bar's repository dialog

**Files:**
- Modify: `web/src/lib/launch/LaunchRepoDialog.svelte`
- Modify: `web/src/lib/launch/LaunchBar.svelte` (`repoChosen`, `cloners`)
- Test: `web/tests/vm-launch.e2e.mjs` (new), `web/tests/ci-terminal-ui.txt`

**Interfaces:**
- Consumes: `vmChoice(machine, github): { offer: boolean; line: string } | undefined` (`web/src/lib/vmHost.ts`);
  `cloneForStart(host, machine, typed, projects, signal, { onwaiting, vm }): Promise<CloneForStart>`.
- Produces: `LaunchRepoDialog`'s `onchosen: (project: FolderProject, note?: string) => void`; `note` is a sentence
  for the bar's status line (a VM without its skills).

- [ ] **Step 1: Write the failing suite** `web/tests/vm-launch.e2e.mjs`, modelled on the launch bar section of
  `web/tests/add-project-github.e2e.mjs` and the fixtures of `web/tests/vm-start.e2e.mjs`. At 390 px dark (touch)
  and 1440 px light:
  - the dialog shows `radiogroup` "Runs" with "In a VM" checked and the line
    `A fresh VM from this machine's template. Nothing else on studio is visible to it.`;
  - with a repository typed, the where line reads
    `reet starts a fresh VM on studio and clones acme/site in it. The bar names it when it's done.`;
  - Use this repository shows `Starting a VM on studio…`, then `Cloning acme/site in the VM…`;
  - the clone request is exactly `{host, repo:'acme/site', name:'', temporary:true, vm:true}`;
  - the dialog closes, the bar's sentence names `site` and `studio · in a VM`;
  - Start the session posts a create with `agentId` the VM's id and `projectId` the cloned project's.
  Once each at 1440 px: On the machine sends no `vm`; a machine that cannot run VMs yet shows
  `studio cannot run VMs yet. There is no template yet.` and no radios; a machine that says nothing about VMs shows
  no text matching `/\bVMs?\b/`; a VM without its skills leaves the bar's status line reading
  `The VM is ready, but its skills had not arrived. Start to carry on without them.`

- [ ] **Step 2: Run it and see it fail**

Run: `cd web && npm run build`, then with a preview on port N:
`REET_UI_URL=http://127.0.0.1:N node tests/vm-launch.e2e.mjs`
Expected: FAIL, no `radiogroup` named Runs.

- [ ] **Step 3: Add the choice to `LaunchRepoDialog.svelte`**

`const runs = $derived(vmChoice(machine, true))`, `let onMachine = $state(false)`,
`const inVM = $derived(!!runs?.offer && !onMachine)`. The radio group is Start an agent's Runs markup (a `fieldset`
with `role="radiogroup"` and `aria-label="Runs"`, the two radios, the hint line); a non-offer `runs.line` shows as a
hint under the Machine picker. Submit passes `{ vm: inVM, onwaiting }`; with `vm` the waiting line is the one
`cloneForStart` gives. `known` is not used when `inVM`. On done: `onchosen(answer.project, answer.withoutSkills ?
'The VM is ready, but its skills had not arrived. Start to carry on without them.' : undefined)`.

- [ ] **Step 4: `LaunchBar.svelte`**: `repoChosen(project, note)` sets `hint = note ?? ''` after `choose(project)`;
  `cloners` leaves out machines with a `parentId`.

- [ ] **Step 5: Register `vm-launch` in `web/tests/ci-terminal-ui.txt`.** Do not commit yet: the suite still fails
  at the bar's sentence until Task 2.

### Task 2: The launch bar knows the VMs projects are on

**Files:**
- Modify: `web/src/lib/home/Home.svelte` (the machines handed to `LaunchDialog`; `onprojectadded`)
- Modify: `web/src/lib/launch/LaunchBar.svelte` (the machine slot and Home folder options)
- Test: `web/tests/vm-launch.e2e.mjs`

**Interfaces:**
- Consumes: `sessionMachines(machines, vms, sessions)`; `terminalFleet(signal): Promise<{ machines, vms }>`.
- Produces: nothing new.

- [ ] **Step 1: Extend the suite**: after a reload of Home with the VM's project saved, the bar's Project picker
  offers `site` as startable; the bar's Machine slot options and the Home folder options name `studio` only; a
  destroyed VM's project (`gone: true` on the VM) is listed disabled with a reason; when the fleet read after the
  clone fails, Start is disabled with a reason and one clone request was made.

- [ ] **Step 2: Run it and see it fail** (the bar says the project's machine is not ready).

- [ ] **Step 3: `Home.svelte`**: `const launchMachines = $derived(terminals && sessionMachines(terminals, vmList,
  (projects ?? []).map(p => ({ agentId: p.host }))))`, handed to `LaunchDialog` as `machines`. `onprojectadded`
  also reads the fleet again (`terminalFleet(bounded())`, setting `terminals` and `vmList`; a failure changes
  nothing) when the project's host is in neither list.

- [ ] **Step 4: `LaunchBar.svelte`**: the `machine` slot and the Home folder options skip machines with a
  `parentId`.

- [ ] **Step 5: Run the suite and its neighbours and see them pass**

Run: `npm run check`; `vm-launch`, `vm-start`, `add-project-github`, `launch`, `launch-options`, `home`.
Expected: each exits 0.

- [ ] **Step 6: Commit**

```bash
git add web/src/lib/launch web/src/lib/home/Home.svelte web/tests/vm-launch.e2e.mjs web/tests/ci-terminal-ui.txt
git commit -m "Offer a VM for a repository on the launch bar"
```

### Task 3: Notes

**Files:**
- Create: `docs/handoffs/log/MICRO-VM-16.md`, `changelog.d/vm-launch-bar.md`

- [ ] **Step 1: Write the handoff entry** (why, what changed, checked, not checked, left) and the changelog
  fragment, each line at most 120 characters.
- [ ] **Step 2: Commit** with the subject `Note the VM choice on the launch bar`.
