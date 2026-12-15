# A saved project in a reet microVM from the launch bar Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Home's launch bar starts a saved project whose repository is on GitHub in a reet microVM, by a slot of its
own in the sentence, with the microVM chosen already.

**Architecture:** The bar's pure logic (`web/src/lib/launchBar.ts`) learns when a microVM is offered for a choice
(`microVMRepo`, `inMicroVM`) and says so in the sentence with a `runs` slot: "at studio in [a reet microVM]" or "on
[the machine itself]". In a microVM the worktree slot goes, the branch stays, and a note says what is cloned. Start
(`LaunchBar.svelte`) then does what Start an agent does: `cloneForStart` with `vm` and `like`, the page learns the new
project and its VM, the bar chooses that project and starts on it. Nothing new is asked of the controller.

**Tech Stack:** Svelte 5, `web/src/lib/launchBar.test.mjs`, Playwright suite `web/tests/add-project-github.e2e.mjs`.

**Spec:** `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md` (Part 2: the choice at start). The owner
chose "Own slot" for how it reads in the bar.

## Global Constraints

- British spelling, plain words, no em dashes in UI copy. The start flow says **reet microVM**.
- A VM is never offered as a machine to choose. A start in a VM never falls back to the machine.
- Nothing about a VM turns YOLO on: a YOLO confirmed for the machine is not carried to its microVM.
- Doc lines are at most 120 characters.

## Review Focus

- Start pressed twice, or the rail's + pressed, while a microVM is being made: one VM, never two.
- A microVM whose details the page cannot read yet, or that lacks the chosen agent: the bar says so and starts nothing.
- A branch picked by hand in the bar is the base the session in the microVM starts from.
- Several projects, the home folder, a project with no repository, a machine that cannot run VMs: no `runs` slot.
- **the machine itself**: the start is the one it has always been, and nothing is cloned.

---

### Task 1: The sentence says where it runs

**Files:** Modify `web/src/lib/launchBar.ts`; test `web/src/lib/launchBar.test.mjs`.

**Interfaces (produces):**
- `LaunchChoice.onMachine?: boolean`; `LaunchProject` also picks `origin` and `remote`; `SentencePart.slot` gains
  `'runs'`.
- `microVMRepo(choice, projects, machines): string` (`owner/name`, or `''` when no microVM is offered).
- `inMicroVM(choice, projects, machines): boolean`.

- [ ] Write the failing test "a project on GitHub at a machine that runs reet microVMs starts in one": the offers and
  refusals above; the sentence "Run Claude Code with sonnet on reet at studio in a reet microVM from main Clones
  acme/reet from GitHub. Work on studio that isn't there is not in it. · thinking default" with slots agent, model,
  project, machine, runs, branch, checkout, effort; no branch chosen reads "from the default branch"; `onMachine`
  reads "on the machine itself from main in a fresh worktree"; the phone summary "Claude Code on reet at studio · main
  · reet microVM · thinking default".
- [ ] Run `node --test src/lib/launchBar.test.mjs`. Expected: FAIL (`microVMRepo` is not exported).
- [ ] Implement, with `vmChoice` from `./vmHost`. Run again. Expected: pass.
- [ ] Commit "Say in the launch bar's sentence that a start runs in a reet microVM".

### Task 2: Start makes the microVM

**Files:** Modify `web/src/lib/launch/LaunchBar.svelte`; test `web/tests/add-project-github.e2e.mjs`.

- [ ] Write the failing sections "launch bar saved project in a VM (1440 px / 390 px)" and "launch bar saved project
  on the machine": a saved project `site` (`remote` `acme/site`, base `develop`) on studio. The sentence has "in a
  reet microVM" and "from develop"; Start sends from-github `{host, repo: 'acme/site', name: '', temporary, vm, like}`
  once and creates the session on the VM with the VM's project and `base: 'develop'`; pressing Start again while the
  VM is made sends nothing more. On the machine itself: no from-github request, the session is created on studio.
- [ ] Build, run the sections. Expected: FAIL (no Runs slot).
- [ ] Implement: the `runs` slot's label, options and setter; `startInVM` called from `start()` before the base
  question; a YOLO confirmed for the machine stops with the sentence Start an agent uses.
- [ ] Run `npm run check` and the suites `add-project-github`, `launch`, `launch-options`, `home`. Expected: exit 0.
- [ ] Commit "Start a saved project in a reet microVM from the launch bar".

### Task 3: Notes

- [ ] `docs/handoffs/log/MICRO-VM-20.md`, `changelog.d/vm-launch-bar-saved.md`, a paragraph in
  `docs/start-agent-session.md` ("On Home: the launch bar"). Commit "Note the launch bar slice".
