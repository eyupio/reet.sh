# Guided VM set-up and "VMs off" on Machines Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A machine's owner is walked through turning VMs on (asked at install, guided by one command, never left
without a next step), and Machines says of every machine whether VMs are on, with how to turn them on.

**Architecture:** One new command, `reet agent vm setup`, runs the existing `on`, `prepare` and `signin` code in four
asked steps. The commands that exist end with what to do next. No protocol change: a machine that has the VM code
and terminal access on already says so (`vmEnd`), so one that says that and sends no VM report has VMs off; the
report now covers the seconds its first check takes, so that reading is not wrong while VMs are on.

**Tech Stack:** Go (`internal/scan`), POSIX sh (`scripts/install.sh`), Svelte 5 (`web/src/lib`).

**Spec:** `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md` ("Part 1: the machine side"), and what the
owner asked for on 15 December 2026: an interactive prompt at install, labels in the web UI, instructions, and
guided steps in place of commands that stop without saying what is next.

## Global Constraints

- VM hosting is the machine owner's local opt-in. Nothing turns it on without a typed yes; a run that is not
  interactive never turns it on and never asks.
- A sign-in's value is asked for hidden, never printed, never an argument, never in an error. Names only are shown.
- The Machines page, the command line and Go sentences say "VM"; start flows say "reet microVM".
- British spelling, plain words, no em dashes in UI copy. The product's marks only (✓ ! ✕ · …).
- No name or address of a real machine in the repository.
- UI colours come from the tokens in `web/src/app.css`; 44 px touch targets on coarse pointers.

## Review Focus

- Input ends (Ctrl-D, a closed terminal) at any question: the set-up stops, says how to resume, and has changed
  nothing beyond the steps already answered yes.
- The installer when not interactive (`curl | sh` with no terminal): one line, no question, VMs stay off.
- A machine that cannot host VMs (not Linux, no KVM): the set-up says why and stops before turning anything on.
- A template made before this change: nothing is claimed about the agents in it.
- An agent that just started with VMs on: Machines must not read "VMs off" while its first check runs.

---

### Task 1: The commands say what is next

**Files:**
- Modify: `internal/scan/agent_vm.go`
- Test: `internal/scan/agent_vm_test.go`

**Interfaces:**
- Produces: `vmSettings.TemplateAgent string` (`json:"templateAgent,omitempty"`: `"claude"`, `"none"`, or `""` for
  a template made before reet kept this); `vmNext(out io.Writer, c agentConfig, h *vmhost.Host, missing []string)`,
  which prints the next steps.

- [ ] **Step 1: Failing tests**

  - `TestAgentVMOnSaysWhatIsNext`: with a template missing, `vm on` ends with a line naming
    `reet agent vm setup`; with nothing missing and no `GH_TOKEN` it names `reet agent vm signin set GH_TOKEN` and
    ends with `Ready. In reet, choose Start an agent, then Runs: In a reet microVM.`
  - `TestAgentVMPrepareRemembersItsAgent`: `prepare` stores `"none"`, `prepare --agent claude` stores `"claude"`;
    after the first, `status` and `on` say `reet agent vm prepare --agent claude`; after the second they do not.
  - `TestAgentVMMistypedCommandIsCorrected`: `vm prep` fails with
    `reet agent vm has no "prep". Did you mean prepare? reet agent vm help lists every command.` and not the usage.

- [ ] **Step 2: Run them, see them fail.**
  `go test ./internal/scan -run 'TestAgentVM(OnSays|PrepareRemembers|Mistyped)'`
- [ ] **Step 3: Implement.** `vmNext` prints, in order and each only when true: VMs off; something missing (the set-up
  walks through it); the template has no agent reet installed; no `GH_TOKEN`; else the Ready line. `on`, `prepare`
  and `status` call it. A mistyped command is matched by prefix against the commands.
- [ ] **Step 4: Run the package's VM tests.** `go test ./internal/scan -run 'VM'` passes.
- [ ] **Step 5: Commit.**

### Task 2: `reet agent vm setup`, and the question at install

**Files:**
- Create: `internal/scan/agent_vm_setup.go`, `internal/scan/agent_vm_setup_test.go`
- Modify: `internal/scan/agent.go` (dispatch; the offer after enrolment), `internal/scan/agent_terminal.go` (the
  offer after `reet agent terminal setup`), `internal/scan/agent_vm.go` (usage and help), `scripts/install.sh`
- Test: `scripts/install_test.go`

**Interfaces:**
- Consumes: `runAgentVM`, `vmCheck`, `vmNext`, `vmSettings.TemplateAgent` from Task 1.
- Produces: `runVMSetup(args []string, in io.Reader, out io.Writer, version string) error` for
  `reet agent vm setup [--offer] [--config PATH]`; `OfferVMHostSetup(config, version string, in io.Reader, out
  io.Writer)`; `var vmInteractive = clientconfig.Interactive` and `var vmOS = runtime.GOOS`, which tests replace.

The steps, each a heading `N of 4  Title`:

1. **This machine.** `vmCheck(h, c, false)` and terminal access. Anything missing is listed with ✕ and the set-up
   stops with an error; a missing qemu or passt adds the Debian and Ubuntu install line.
2. **Turn VMs on.** Already on: ✓. Else asks (default yes); no ends the set-up with nothing changed.
3. **The template.** None: asks to build it with Claude Code (default yes). One with Claude Code: ✓ and when it was
   made. Any other: says what is known and asks to build it again with Claude Code (default no).
4. **Sign-ins handed to each VM.** `ANTHROPIC_API_KEY` then `GH_TOKEN`: ✓ when handed already, else asks (default
   yes) and runs `signin set`.

It ends with `vmNext`. Not interactive: it changes nothing and fails with a sentence that names the same steps as
commands, as `reet agent terminal setup` does.

`--offer`, and `OfferVMHostSetup`: silent unless the machine runs Linux, is enrolled, has terminal access on and has
VMs off. Not interactive: one line naming `reet agent vm setup`. Interactive: one question, default no; yes runs
the set-up with step 2 already answered. An error is reported as paused, with the command to resume, and never
fails the caller.

- [ ] **Step 1: Failing tests** in `agent_vm_setup_test.go`, driving `runVMSetup` with typed answers:
  `TestVMSetupWalksAFreshMachine` (on, template built with `--agent claude`, both sign-ins stored, ends Ready),
  `TestVMSetupStopsOnAMachineThatCannot` (nothing turned on), `TestVMSetupChangesNothingWhenDeclined`,
  `TestVMSetupSkipsWhatIsDone`, `TestVMSetupWithoutATerminalChangesNothing`,
  `TestVMSetupStopsWhenInputEnds`, `TestTheOfferAsksOnceAndDefaultsToNo`, `TestTheOfferSaysNothingWhereVMsCannotBe`.
  In `install_test.go`: the script runs `agent vm setup --offer` after sessions are turned on.
- [ ] **Step 2: Run them, see them fail.**
- [ ] **Step 3: Implement.**
- [ ] **Step 4: `go test ./internal/scan ./scripts` passes.**
- [ ] **Step 5: Commit.**

### Task 3: Machines says "VMs off", and how to turn them on

**Files:**
- Modify: `internal/scan/agent_vm.go` (`vmHostReport`), `web/src/lib/vmHost.ts`, `web/src/lib/MachineFleet.svelte`
- Test: `internal/scan/agent_vm_test.go`, `web/src/lib/vmHost.test.mjs`, `web/tests/machine-vm-host.e2e.mjs`

**Interfaces:**
- Produces: `vmHostOff(capabilities: Capabilities | undefined): 'off' | 'not-linux' | undefined` in `vmHost.ts`.

- [ ] **Step 1: Failing tests.** Go: `TestTheVMReportDoesNotWaitForItsCheck` (VMs on, check not answered: a report
  whose one reason is `It is still checking whether it can run VMs.`, not nil). Web unit: `vmHostOff` is `off` for a
  Linux machine with `vmEnd` and no report, `not-linux` for another OS, nothing with a report or without `vmEnd`.
  Browser: a machine with VMs off shows **VMs off** and, under **How to turn on**, `reet agent vm setup`; a machine
  that cannot yet names `reet agent vm setup`; 1440 px and 390 px, light and dark.
- [ ] **Step 2: Run them, see them fail.**
- [ ] **Step 3: Implement.**
- [ ] **Step 4: `go test ./internal/scan -run VM`, `node --test src/lib/vmHost.test.mjs`, `npm run check`, the
  browser suite on a built UI.**
- [ ] **Step 5: Commit.**

### Task 4: Instructions

**Files:**
- Create: `docs/reet-microvms.md`, `changelog.d/vm-guided-setup.md`, `docs/handoffs/log/MICRO-VM-21.md`
- Modify: `docs/cli-reference.md`, the docs index that lists pages

- [ ] **Step 1: Write them.** The page: what a reet microVM is, what a machine needs, the guided set-up, the same
  by hand, sign-ins, where it shows in reet, limits, turning it off.
- [ ] **Step 2: `python3 scripts/check-docs.py` says nothing new; lines are 120 characters or fewer.**
- [ ] **Step 3: Commit.**

## Closing checks

- `go vet ./internal/scan ./scripts` and `go test ./internal/scan ./scripts ./internal/agenthealth`.
- `cd web && npm run check`.
- Not possible here: a real VM (no KVM in this container). The set-up's steps run against replaced `vmPrepare`.
