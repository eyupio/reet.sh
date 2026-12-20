# A reet microVM wherever an agent starts, Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans
> to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Every place an agent starts offers **In a reet microVM** and **On the machine**, the VM first whenever the
machine can run one, with a project's code coming from GitHub or copied from its folder, and copied work coming back
as a branch the person reviews from Waiting for you.

**Architecture:**
- The machine keeps its last VM check in `check.json`, so the choice does not vanish after a restart.
- `vmChoice` in `web/src/lib/vmHost.ts` is the one rule for the web, and `RunsChoice.svelte` the one control. A Go twin,
  `vmChoiceFor`, words the same refusals for MCP and the command, and a shared JSON fixture keeps the two equal.
- A copy never crosses the controller. The host packs the folder into a tar that the guest sees as a read-only disk
  (`reet-in`), and the guest writes its work to a second disk (`reet-out`). The host lands that work beside the folder
  when the sweep ends the VM.
- New protocol: `vm-copy-v1` (copy in, bring back, `VMHost.Copy`) and `project-work-v1` (merge or discard landed work).
- A server registry, `sessionStarts`, is the single server-side start, reached three ways: MCP
  `reet_start_agent_session`, Gaffer (the same tool), and `POST /api/v2/sync/sessions` for `reet agent session start`.

**Tech Stack:** Go 1.27.1, standard library (`archive/tar`, `os/exec` for git), QEMU, Svelte 5, TypeScript, node:test,
Playwright, the MCP zod server in `mcp/`.

**Spec:** `docs/superpowers/specs/2026-12-19-micro-vm-everywhere-design.md`. Earlier VM work:
`docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`, `docs/superpowers/plans/2026-12-18-micro-vm-fence.md`.

## Rulings against the spec

Each ruling gives what the spec said, what the code shows, and what this plan does instead.

1. **The host refuses a directory that is not one of its saved projects.**
   - The code: the machine has no list of folder projects. `agentConfig.Projects` (`internal/scan/agent.go:43`) holds
     skill-scan roots, and nothing sends folder projects to a machine.
   - The plan: the controller sends `VMCopy.Dir` only as a saved project's `Dir` (`like`). The host resolves it with
     `terminalhost.ResolveDir(home, dir)` (`internal/terminalhost/launch.go:194`: absolute, existing, a directory,
     inside home), as every launch and Inspect does, and refuses home itself.
2. **A project added by path asks the machine for its remote at once.**
   - The code: this exists already. `nudgeFolderRemotes` runs on create and on move (`internal/api/folder_projects.go:627`,
     `:682`), and a machine that was away is asked again after `folderRemoteRetry`, 10 minutes
     (`internal/api/folder_projects_remote.go:22`).
   - The plan: no new code. Cause 3 goes away because a project with no remote can copy its folder.
3. **The command "authenticates as the machine's agent".**
   - The code: what a machine's credential opens is an allowlist (`machineRoutes`, `internal/api/enrol.go:145`). A VM's
     credential opens less (`vmRoutes`, `:172`), and `authenticatedMachine(r)` names the caller (`enrol.go:75`). The
     machine's HTTP client gives up after 30 s (`internal/scan/httpclient.go:18`). A VM start can take more than 5
     minutes: `VMMakeCallTimeout` is 3m15s, and then `vmConnectWait` is 2m (`internal/api/folder_projects_vm.go:18`).
   - The plan: add a new machine route, `POST /api/v2/sync/sessions`, listed in `machineRoutes` and not in `vmRoutes`.
     It answers at once with the start's state. The command posts the same request id again until the start has
     started or failed.
4. **MCP `reet_start_agent_session` and its VM variant "start" a session.**
   - The code: the same timings as ruling 3, and MCP clients time out tool calls.
   - The plan: the tool takes a required `request_id` (32 lowercase hex, as `reet_start_outcome` does). It answers
     `state: starting|started|failed` at once. The same id asked again answers the same start, and never makes a
     second VM.
5. **A new MCP tool, `reet_start_agent_session`, plus a VM field on "Gaffer's own `reet_start_agent_session`".**
   - The code: Gaffer's own tool already has that name (`internal/api/gaffer_start_session.go:26`), and
     `gafferToolDefinitions` appends it to the MCP list (`:68`). Two tools would share one name.
   - The plan: there is one tool, defined in `mcp/src/server.ts` and exported to `internal/api/mcp_tools.json`. Gaffer's
     own copy is deleted, and Gaffer calls this tool through `executeMCP` as it does every other tool. Connections
     must pass `confirm=true`. Gaffer keeps its Ask me gate instead.
6. **A VM field on `reet_add_pipelines`.**
   - The code: an added pipeline already works in a VM when its outcome has `EachInVM`
     (`internal/gaffer/outcome_runs.go:1799`). A field on each call could contradict its outcome.
   - The plan: `each_in_vm` goes on `reet_start_outcome` only. The `reet_add_pipelines` description says added
     pipelines follow their outcome.
7. **The source choice (GitHub or folder) on every surface.**
   - The code: a Factory pipeline's VM is made by `pipelineVMs.Make`, which clones from GitHub
     (`internal/api/gaffer_pipeline_vms.go:41`). `vmRoom` refuses a project with no remote
     (`internal/gaffer/outcome_vm.go:128`), and merge stages merge on GitHub.
   - The plan: Factory surfaces (the outcome form, `reet_start_outcome`) offer Latest from GitHub only, and say why
     for a project with no GitHub remote. Copy my folder is for single-session starts.
8. **Work from the copy comes back as one branch.**
   - The code: every session in a repository project starts in a worktree of its own under `~/.reet/worktrees`
     (`internal/api/session_isolation.go:30-58`), and the dialog asks for one too (`StartAgentDialog.svelte`
     `launch.worktree`). Work would end up on worktree branches that give-work never sees.
   - The plan: a copied project's sessions start in the copy itself. `isolateWorktree` returns false for a project with
     `CopiedFrom`, and the dialog, the bar and the backlog send no worktree for one.
9. **"Continue in a new session" gets the choice.**
   - The code: Continue resumes a chat's history where it ran, and it already offers "Continue in a new reet microVM"
     when the VM has gone (`web/src/lib/terminal/TerminalWorkspace.svelte:240`). A session on the machine has its
     history only there.
   - The plan: Continue is unchanged. The chat's New chat opens Start an agent, which has the choice.
10. **Every surface renders `RunsChoice.svelte`.**
    - The code: the launch bar has no form fields. Its choices are sentence slots with pickers
      (`web/src/lib/launch/LaunchBar.svelte:594`, slot `runs`).
    - The plan: the bar keeps its slots. They are fed by the same `vmChoice`, and the bar gains a `from` slot.
11. **The desk lists VM sessions of its machines.**
    - The code: a desk does not filter sessions by machine (`DeskScreen.svelte:485` takes every session). What it
      lacks is the VMs: `DesksPage.svelte:96` reads `terminalMachines` without them, so a VM pane has no machine name.
    - The plan: `DesksPage` reads `terminalFleet` and gives `DeskScreen` the VMs, which it uses for lookups only (never
      in New tab), with `vms` on its Start an agent dialog.

## Pre-flight rulings

Settled by the person after the pre-flight scan; each is applied in the task it names.

- **P1.** T3 adds the web `from` parameter on `cloneForStart` and `copiedFrom?: string` in api.ts; T6 and T7 consume
  them. The Go `CopiedFrom` and the server's handling of `from` stay in T13.
- **P2.** The desk's dialog gets `vms={true}`; the VM array goes to `DeskScreen` only.
- **P3.** T7 compares the VM's parent machine to `d.AgentID`, in text and test.
- **P4.** With the VM chosen, the `Code` group shows whenever a source exists; a project with only its folder shows
  both, GitHub disabled with `PROJECT has no GitHub remote.`
- **P5.** `project-work-v1` and `Capabilities.ProjectWork` are advertised in T14 only.
- **P6.** `Land` truncates each name to 300 bytes (rune-safe) and caps the list at 20.
- **P7.** `MaxCopyBytes` is a `var`.
- **P8.** The over-cap sentence has a no-remote variant, kept in Global Constraints; FOLDER is the project's name.
- **P9.** The T2 fixture gains `from` and `only`, asserted in T2 and T16.
- **P10.** `sessionStart` gets JSON tags and `Href`, and one answer builder serves T17 and T19.
- **P11.** Empty `where` is the VM when the machine can, else the machine with `vm_why`; explicit `vm` that cannot is
  refused; a `--folder` that is not a saved project is refused unless `--on-machine`.
- **P12.** T18 calls `vmChoiceFor` first and refuses with its sentence; `vmRoom` only after.
- **P13.** The server makes a request id for in-app (Gaffer) callers when none is given.
- **P14.** T14 refuses merge or discard on an item with no branch or patch (409); T12's and T17's tests name their
  assertions; the store type is `WorkItem`.

## Global Constraints

- British spelling, plain words, and no em dashes in UI copy. Colours come from the tokens in `web/src/app.css`, and
  sizes are written in px. Touch targets are 44 px on coarse pointers. Check light and dark, at 390 px and on desktop.
- No new Go or npm dependency, and no new `REET_*` server setting.
- Do not name other products in code, docs or commits.
- Terminal protocol trap: add `vm-copy-v1` and `project-work-v1` to the list in `internal/api/private_control.go`, to
  the string in `internal/api/terminal_worktree_test.go:468`, to `terminalproto.Capabilities.Validate`/`ValidateFor`,
  and to `agenthealth` `terminalFeatures`/`negotiateFeatures`.
- `web/src/lib/terminal/api.ts` and `web/src/lib/api.ts` keep their one import (`./inflight`).
- Copy fixed by the spec (verbatim):
  - Radio labels: `In a reet microVM`, `On the machine`. Source labels: `Latest from GitHub`, `Copy my folder`.
  - Prepare sentence: `Run reet agent vm prepare on MACHINE again to copy folders into VMs.`
  - Item title: `Changes ready`. Its actions: `Merge`, `Keep branch` (for a patch, `Keep patch`), `Discard`.
- Copy decided here (verbatim):
  - Older reet: `Update reet on MACHINE to copy folders into VMs.`
  - Over the cap, with a GitHub remote: `FOLDER holds N GB, and a folder copied into a reet microVM may hold 2 GB at
    most. Start from GitHub instead, or add what makes it large to .gitignore.` Without one: `FOLDER holds N GB, and a
    folder copied into a reet microVM may hold 2 GB at most. Add what makes it large to .gitignore.` FOLDER is the
    project's name. N has one decimal place.
  - Not a saved project (MCP, command): `FOLDER is not a project in reet. Add it as a project first, or start on the
    machine.`
- Values:
  - Kept check: at most 24 h old.
  - Copy cap: `2 << 30` bytes, said as "2 GB". `out.raw`: a `2 << 30` byte sparse file.
  - Drive serials `reet-in` and `reet-out`. Guest folder: `/home/ubuntu/reet/repos/<name>`.
  - Branch `reet/vm-<vm name>`. Patch file `<folder>.reet-vm-<vm name>.patch`, written beside the folder.
  - Bring grace: 2 minutes (`vmBringGrace`). The machine answers a bring at 4 minutes (`vmBringAnswerAfter`). The
    controller's deadline is 4m15s (`terminalbroker.VMBringCallTimeout`).
  - Guest unit `reet-work.service`, with `TimeoutStopSec=110`. Guest commands `reet agent vm take-work` and
    `reet agent vm give-work`.
- MCP and command fields:
  - `where`: `vm` or `machine`, and `from`: `github` or `folder`. Both default to the VM, from GitHub, when the machine
    can.
  - `each_in_vm` defaults to true when the machine can and the plan fits.
  - Command:
    `reet agent session start --project NAME|--folder PATH|--repo OWNER/NAME --agent A [--prompt P] [--on-machine] [--from github|folder]`.

## Review Focus

1. **A guest killed or stuck during give-work.**
   - Condition: `out.raw` holds a truncated or empty tar.
   - Expected: nothing is written beside the folder, the VM is kept, and the item says the work could not be read and
     that the VM can be started again on Machines.
   - Test: Task 11, `TestLandRefusesWorkThatIsCutShort`.
2. **The folder moved on while the VM worked.**
   - Condition: the base commit is gone (a rebase followed by gc), or the folder is no longer a repository.
   - Expected: landing refuses with a sentence naming the folder, nothing is changed, and the VM is kept.
   - Test: Task 11, `TestLandRefusesWhenTheBaseIsGone`.
3. **A hostile guest.**
   - Condition: `work.json` names another branch, a path outside the folder, or control characters.
   - Expected: the host uses only its own branch and patch names, and file names come back cleaned and capped at 20.
   - Test: Task 11, `TestLandIgnoresWhatTheGuestNames`.
4. **A folder that is a worktree, a submodule, or a repository with no commit.**
   - Expected: a worktree or submodule (a `.git` *file*) is refused with a sentence. A repository with no commit is
     copied as a plain folder, and comes back as a patch.
   - Test: Task 9, `TestPackRefusesAWorktreeAndCopiesAnEmptyRepositoryAsAFolder`.
5. **Merge when the folder has uncommitted changes to the same files, or when the merge conflicts.**
   - Expected: refused with the machine's sentence, the folder exactly as it was, and the item still there.
   - Test: Task 14, `TestMergeRefusesOverlappingEditsAndConflicts`.

---

### Task 1: The machine keeps its last VM check

**Files:**
- Modify: `internal/scan/agent_vm.go` (`vmHostReport`, around line 135)
- Test: `internal/scan/agent_vm_test.go`

**Interfaces:**
- Produces: `vmCheckFile(h *vmhost.Host) string`, which is `filepath.Join(h.Dir, "check.json")`.
- Produces: `type vmKeptCheck struct{ Missing []string; TemplateSize, TemplateAt, CheckedAt int64 }`, the file's JSON.
  `CheckedAt` is in Unix ms, and `TemplateAt` is the template's ModTime Unix seconds.
- Produces: `var vmKeptFor = 24 * time.Hour`.

- [ ] **Step 1: Write the failing tests** in `agent_vm_test.go`, using the fixtures of `TestTheVMReportDoesNotWaitForItsCheck`:
  - `TestTheVMReportSaysTheKeptAnswerAtOnce`:
    - Set-up: write `check.json` with `Missing: ["passt is not installed."]` and the template's real size and mtime,
      checked 1 h ago. Make `vmCheck` block.
    - Assert: the first report's `Missing` is `["passt is not installed."]`, not `vmChecking`.
  - `TestTheVMReportIgnoresAKeptAnswerForAnotherTemplate`:
    - Set-up: the same file, with the template's size changed by 1.
    - Assert: the first report is `[vmChecking]`.
  - `TestTheVMReportIgnoresAKeptAnswerADayOld`: `CheckedAt` 25 h ago gives `[vmChecking]`. Garbage in `check.json`
    also gives `[vmChecking]`.
  - `TestTheVMReportKeepsEachAnswer`:
    - Set-up: let `vmCheck` answer `nil`.
    - Assert: after the background check has answered, `check.json` parses with `Missing` empty and the template's
      size and mtime.
- [ ] **Step 2: Run** `go test ./internal/scan/ -run 'TestTheVMReport' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.**
  - On the first call of the returned func, read `check.json` once. Use it when its template size and mtime match
    `os.Stat(h.Template())` and `CheckedAt` is newer than `vmKeptFor`: seed `missing`, `checked = time.UnixMilli(CheckedAt)`
    and `template`, so `known` is true at once.
  - The background check still refreshes it, since the seeded `checked` is older than `vmCheckEvery`.
  - After each check, write the file (0600, write to `check.json.new` then rename).
  - When VMs are off (`forget`), remove the file.
- [ ] **Step 4: Run the same command.** Expected: PASS. Then run `go test ./internal/scan/ -count=1`. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Keep the machine's last VM check so the choice is there after a restart"`

### Task 2: One rule for the choice, `vmChoice`, and its Go twin's fixture

**Files:**
- Modify: `web/src/lib/vmHost.ts` (`vmChoice`, around lines 70-83)
- Modify: `web/src/lib/terminal/api.ts` (add `copy?: boolean` to `VMHost` and `projectWork?: boolean` to
  `Capabilities`; no import)
- Create: `internal/api/testdata/vm_choice.json`
- Test: `web/src/lib/vmHost.test.mjs`

**Interfaces:**
- Produces, in TypeScript:
  ```ts
  export type RunsSource = 'github' | 'folder'
  export type VMChoice = { offer: boolean; only?: true; why: string; line: string; sources: { id: RunsSource; label: string; off?: string }[]; from: RunsSource }
  export function vmChoice(machine: { host: string; capabilities?: Capabilities } | undefined, what: { repo: string; folder: boolean; pipelines?: boolean; project?: string }): VMChoice | undefined
  ```
  - It returns undefined only when there is no machine.
  - `why` is '' exactly when `offer` is true.
  - `sources` puts GitHub first. GitHub is listed when `what.repo` or `what.folder` is set; with no repo it has `off`
    `PROJECT has no GitHub remote.` (PROJECT is `what.project`). Folder is listed when `what.folder` is set.
  - `from` is the first source without `off`.
- The fixture is an array of `{ "name", "host", "capabilities", "what", "offer", "only", "from", "why", "sources": [ids], "off": {id: sentence} }`.
  Task 16 reads it from Go.

- [ ] **Step 1: Write the fixture and the failing tests.**
  - Fixture cases, each with its exact `why`:
    - Report missing: `studio cannot run reet microVMs yet. passt is not installed.`
    - No report, VMs off (`vmEnd`, os linux): `VMs are off on studio. Turn them on there with reet agent vm on to
      start in a reet microVM.`
    - No report, not Linux: `studio cannot run reet microVMs because it is not a Linux machine.`
    - No report, no `vmEnd` (older reet, or terminal access off): `studio cannot run a reet microVM from here. Turn
      VMs on there with reet agent vm on, and update its reet if it is older than this one.` This is
      `sentenceNoVMs`, word for word.
    - Report, but no `vmMake`: the current `needs a newer reet` line.
    - No repo and folder not allowed: `Choose a project, or From GitHub, to start in a reet microVM.`
    - No repo with `pipelines: true`: `A pipeline's reet microVM clones its project from GitHub, and this project has
      no GitHub remote.`
    - Offered with repo and folder, `copy: true`: sources `['github','folder']`, from `github`.
    - Offered with folder only, `copy: true`: sources `['github','folder']`, GitHub off `site has no GitHub remote.`,
      from `folder`.
    - `copy` absent with `projectWork: true`: folder off `Run reet agent vm prepare on studio again to copy folders
      into VMs.`
    - `copy` and `projectWork` both absent: folder off `Update reet on studio to copy folders into VMs.`
    - Only that, with no source on: offer false, and `why` is the folder's off sentence.
    - One case with `only` true (a VM-only machine), asserting `only`.
  - `vmHost.test.mjs`, `test('vmChoice says why for every way it says no', ...)`:
    - Load the JSON with `readFileSync(new URL('../../../internal/api/testdata/vm_choice.json', import.meta.url))`.
    - For every case, assert `offer`, `only`, `from`, `why`, the source ids and the `off` sentences.
    - Assert `why !== ''` whenever `offer` is false.
  - Update the existing `vmChoice` tests to the new signature.
- [ ] **Step 2: Run** `cd web && node --test src/lib/vmHost.test.mjs`. Expected: FAIL.
- [ ] **Step 3: Implement `vmChoice`.** Use `vmHostOff` for the no-report cases. Keep `line`'s current words for an
  offered VM, GH_TOKEN note included. The other callers are fixed in Tasks 3 to 6; until then, keep them compiling by
  passing `{ repo, folder: false }`.
- [ ] **Step 4: Run the same command, then `cd web && npx svelte-check --tsconfig ./tsconfig.json`.** Expected: PASS
  and 0 errors.
- [ ] **Step 5: Commit:** `git commit -m "Make vmChoice the one rule for offering a reet microVM, and say why whenever it cannot"`

### Task 3: `RunsChoice.svelte`, used by Start an agent

**Files:**
- Create: `web/src/lib/RunsChoice.svelte`
- Modify: `web/src/lib/StartAgentDialog.svelte` (`onMachine` around 160, `runs` around 164, the hint around 949, the
  Runs radio around 953)
- Modify: `web/src/lib/cloneForStart.ts`, `web/src/lib/terminal/api.ts` (P1; no import)
- Test: `web/tests/vm-start.e2e.mjs`

**Interfaces:**
- Produces: `RunsChoice.svelte`.
  - Props: `{ id: string; choice: VMChoice | undefined; host: string; onMachine: boolean; from: RunsSource; disabled?: boolean; onchange: (next: { onMachine: boolean; from: RunsSource }) => void }`.
  - It renders the radiogroup `Runs`. With `choice.offer`, it shows both options, or only the VM when `only`. Under In
    a reet microVM it shows the sources as a second radiogroup, labelled `Code`, whenever `choice.sources` is not
    empty (P4). A source with `off` is shown disabled with its sentence. The hint is `Runs on HOST itself.` or `choice.line`. When
    `!choice.offer`, it shows only `<p class="hint">{choice.why}</p>`.
  - Styling: the dialog's current `.approvals` and `.approval-choices` CSS moves into the component, with tokens only.
- Consumes: `vmChoice` (Task 2).
- Produces (P1): `cloneForStart(..., { temporary, vm, like, from? })` posts `from` as given, and `terminal/api.ts` gains
  `from?: 'github' | 'folder'` on the `addFromGitHub` body (a literal union, since the file keeps its one import) and
  `copiedFrom?: string` on `FolderProject`. Tasks 6, 7 and 13 consume them.

- [ ] **Step 1: Write the failing browser steps** in `vm-start.e2e.mjs`:
  - `a machine with no VM report says why`: a machine with `vmEnd: true`, os linux and no `vmHost` shows `VMs are off
    on studio. Turn them on there with reet agent vm on to start in a reet microVM.`
  - `the choice goes back to the VM when the machine or project changes`:
    - Two machines can run VMs. Choose On the machine, then pick the other machine.
    - Assert `In a reet microVM` is checked. Do the same for a project change.
  - `a saved project with a remote starts in a VM from GitHub by default`: the `Code` group shows `Latest from GitHub`
    checked and `Copy my folder` disabled with its sentence (the machine reports no `copy`), and the sentence says it
    clones `acme/site`.
  - `a start passes its source on`: the from-github post carries `from: 'github'`.
  - Screenshots at 390 px and 1280 px, light and dark, under `REET_UI_SCREENSHOTS`.
- [ ] **Step 2: Run** the suite as AGENTS.md says (build, preview on a free port, then
  `REET_UI_URL=... node tests/vm-start.e2e.mjs`). Expected: FAIL.
- [ ] **Step 3: Implement.**
  - `runs = vms ? vmChoice(machine, { repo: githubVisible ? ghRepo : projectRepo, folder: !!pickedProject && !githubVisible, project: pickedProject?.name }) : undefined`.
  - Add a `from` state. Reset both on change:
    `$effect(() => { void agentId; void projectSel; untrack(() => { if (!locked) { onMachine = false; from = runs?.from ?? 'github' } }) })`.
  - Replace the Runs block and the `runs && !runs.offer` hint with `<RunsChoice>`, so `why` shows even when there is
    no report.
  - Pass `from` to `cloneForStart`. The folder source is only on when `copy` is true, so nothing starts from a folder
    until Task 13 makes the server accept it.
- [ ] **Step 4: Run the suite again, plus `start-agent.e2e.mjs`, and `cd web && npm run check`.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Show where a session runs in one control that always says why, and choose the VM again on change"`

### Task 4: Factory outcome and the repository dialog choose the VM first

**Files:**
- Modify: `web/src/lib/GafferOutcome.svelte` (`onMachine` at 269, `runs` at 271, `vmOff` at 272, the `runsChoice`
  snippet around 1880)
- Modify: `web/src/lib/launch/LaunchRepoDialog.svelte` (line 37)
- Test: `web/tests/gaffer-outcome.e2e.mjs`, `web/tests/vm-start.e2e.mjs`

**Interfaces:**
- Consumes: `RunsChoice`, `vmChoice` with `{ repo, folder: false, pipelines: true }` for Factory, and `{ repo, folder: false }` for the repository dialog.

- [ ] **Step 1: Write the failing browser steps.**
  - `gaffer-outcome.e2e.mjs`: `a project on a VM machine plans in VMs by default`. The body Gaffer is sent has
    `eachInVm: true` when the person changes nothing.
  - `gaffer-outcome.e2e.mjs`: `a pasted work order, an add-to and a template have no Runs choice`. Assert there is no
    `Runs` group on each.
  - `gaffer-outcome.e2e.mjs`: `a project with no GitHub remote says why`. It shows the `pipelines` sentence.
  - `vm-start.e2e.mjs`: `the repository dialog always says why`.
- [ ] **Step 2: Run both suites.** Expected: FAIL.
- [ ] **Step 3: Implement.**
  - `let onMachine = $state(false)`, reset on machine or project change as in Task 3.
  - Replace the snippet's radios and the `vmOff` paragraph with `<RunsChoice>`. Keep the snippet's two Factory hints
    beneath it.
  - Keep the `route === 'gaffer' && !pastedOrder && !addTo && !template` gate.
- [ ] **Step 4: Run both suites and `npm run check`.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Plan Factory pipelines in reet microVMs by default where the machine can run them"`

### Task 5: Desks offer the VM and list its sessions

**Files:**
- Modify: `web/src/lib/desks/DesksPage.svelte` (`loadLive`, around line 96)
- Modify: `web/src/lib/desks/DeskScreen.svelte` (props, `machineById` at 229, the `StartAgentDialog` at 1245)
- Test: `web/tests/desks.e2e.mjs`

**Interfaces:**
- Produces: a new `DeskScreen` prop, `vms?: TerminalMachine[]`. Lookups use
  `sessionMachines(machines, vms, [...sessionById.values()])`. New tab, splits and choose-a-machine keep `machines`.

- [ ] **Step 1: Write the failing step** `a VM session started from a desk is on the desk, named for its host`.
  - Set-up: the fleet answers one VM. The dialog's start creates a terminal session on the VM's agent.
  - Assert: the new tab's pane names `studio · reet microVM`, and New tab does not list the VM.
- [ ] **Step 2: Run** `desks.e2e.mjs`. Expected: FAIL.
- [ ] **Step 3: Implement.**
  - `loadLive` calls `terminalFleet`, setting `machines = fleet.machines` and `vms = fleet.vms`.
  - Pass the array to `DeskScreen` as `{vms}`. The dialog's own `vms` prop stays boolean: `vms={true}` replaces
    `vms={false}` (P2).
- [ ] **Step 4: Run** `desks.e2e.mjs`, `desks-phone.e2e.mjs` and `npm run check`. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Offer reet microVMs from a desk and name its VM sessions"`

### Task 6: The launch bar gives each project its own VM

**Files:**
- Modify: `web/src/lib/launchBar.ts` (`microVMRepo`, `inMicroVM`, `vmOnly` around 242-262, `sentence`)
- Modify: `web/src/lib/launch/LaunchBar.svelte` (`vm` at 507, slot options at 594, `startInVM` at 896, `start` at 800)
- Test: `web/src/lib/launchBar.test.mjs`, `web/tests/launch.e2e.mjs`

**Interfaces:**
- Produces: `microVMProjects(choice, projects, machines): LaunchProject[]`, replacing `microVMRepo`.
  - It returns the picked projects when every one is offered a VM (`vmChoice(machine, { repo: origin||remote, folder: true }).offer`),
    and `[]` otherwise.
  - `inMicroVM` returns `microVMProjects(...).length > 0 && (!choice.onMachine || vmOnly(...))`. `vmOnly` is true when
    any picked project's machine is VM only.
- Produces: `vmFrom(choice, project, machines): RunsSource`.
  - With one project, this is `choice.from` when that source is on, else `vmChoice(...).from`.
  - With several, it is each project's own `vmChoice(...).from`.
- Produces: `LaunchChoice.from?: RunsSource`, and a `from` sentence slot with options `Latest from GitHub` and
  `Copy my folder`, shown only for one project with two sources.

- [ ] **Step 1: Write the failing unit tests** in `launchBar.test.mjs`:
  - `microVMProjects offers a VM for each of several projects on VM machines`.
  - `one project without a source keeps all of them on their machines`. `microVMProjects` returns `[]`.
  - `the sentence says each project gets a reet microVM`. For two projects, the `runs` slot reads `a reet microVM
    each`.
- [ ] **Step 2: Write the failing browser step** in `launch.e2e.mjs`: `two projects start in two microVMs`.
  - Set-up: two from-github posts with `vm: true` and each project's `like`, then two terminal creates on the two VM
    agents.
  - Assert: the bar ends with `Started 2 sessions.`
- [ ] **Step 3: Run** `node --test src/lib/launchBar.test.mjs` and `launch.e2e.mjs`. Expected: FAIL.
- [ ] **Step 4: Implement.**
  - Uses `cloneForStart`'s `from` and `FolderProject.copiedFrom` from Task 3.
  - `startEachInVM(saved: FolderProject[])` handles each project in turn:
    `cloneForStart(p.host, host, p.origin||p.remote, projects, signal, { vm: true, like: p.id, from: vmFrom(...) })`,
    then `createTerminal` with `toCreate(choice, vmProject, ...)`. Send no worktree when `vmProject.copiedFrom`.
  - The message shows `Starting a reet microVM for NAME (i of n)…`. Each failure is listed by project, and the bar's
    choice is left as it was.
  - Images with more than one project are refused with the existing multi-project images reason.
  - One project keeps `startInVM`.
- [ ] **Step 5: Run both again, then `npm run check`.** Expected: PASS.
- [ ] **Step 6: Commit:** `git commit -m "Start each chosen project in a reet microVM of its own from the launch bar"`

### Task 7: The backlog and the composer carry the choice

**Files:**
- Modify: `internal/store/store_session_backlog.go` (`SessionDraft`, plus columns `vm INTEGER NOT NULL DEFAULT 0` and
  `vm_from TEXT NOT NULL DEFAULT ''`, added the way the file adds later columns)
- Modify: `internal/api/session_backlog.go` (the input, and `sessionBacklogStart` at 240)
- Modify: `web/src/lib/sessionBacklog.ts`, `web/src/lib/sessionBoard.ts` (`SessionDraft`),
  `web/src/lib/home/SessionComposer.svelte`, `web/src/lib/home/SessionBoard.svelte` (start at 270-305)
- Test: `internal/api/session_backlog_test.go`, `web/tests/session-board.e2e.mjs` (or the board's existing suite)

**Interfaces:**
- Produces: `SessionDraft.VM bool` (`json:"vm,omitempty"`) and `VMFrom string` (`json:"vmFrom,omitempty"`, `github`
  or `folder`). `DraftInput` gains `vm` and `vmFrom`.
- Produces: `POST /api/v2/session-backlog/{id}/start` accepts `vmProjectId`.
  - When it is set, the project must be a temporary project on a live VM (`vmHostOf`) whose parent machine is
    `d.AgentID`; otherwise the answer is 422 `vm_project_mismatch` (P3).
  - The launch then uses that project's `Host`, `Dir` and `ID`.
  - The worktree slug comes from that project, and there is none when it has `CopiedFrom` (ruling 8). That Go field
    arrives in Task 13, so this test stops at the slug until then: add `TestABacklogStartInACopiedVMHasNoWorktree` in
    Task 13.
- Produces: `startDraft(draft, prompt, signal, vmProjectId?)`.

- [ ] **Step 1: Write the failing Go tests:**
  - `TestABacklogItemKeepsWhereItRuns`: a draft saved with `vm: true, vmFrom: "folder"` reads back the same.
  - `TestABacklogStartInAVMUsesTheVMProject`: the create reaches the VM agent with the VM project's dir and id.
  - `TestABacklogStartRefusesAnotherMachinesVM`: a VM project whose parent machine is not `d.AgentID` (its own Host is
    the VM's agent) gets 422 `vm_project_mismatch`.
- [ ] **Step 2: Run** `go test ./internal/api/ -run 'TestABacklog' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement the store and handler.**
- [ ] **Step 4: Write the failing browser step** `a backlog item for a VM starts in a new microVM`.
  - Set-up: the composer shows `<RunsChoice>` (`vmChoice(machine, { repo, folder: !!projectId })`) and saves
    `vm: true`. Start then posts from-github with `vm: true, like`.
  - Assert: the images are uploaded to the VM agent, and the start posts `vmProjectId`.
- [ ] **Step 5: Implement the board.**
  - For `draft.vm`, call `cloneForStart` first and keep the VM project in a `Map<draftId, FolderProject>` for the
    page's life, so a retry makes no second VM.
  - Upload images to the VM agent, then call `startDraft(..., vmProject.id)`.
- [ ] **Step 6: Run the Go tests, the browser step and `npm run check`.** Expected: PASS.
- [ ] **Step 7: Commit:** `git commit -m "Let a backlog item start in a reet microVM"`

### Task 8: Protocol for copying in and bringing back

**Files:**
- Modify: `internal/terminalproto/vm_make.go`, `vm_end.go`, `vm_host.go`, `protocol.go` (kinds at 1229, Capabilities at
  306, Validate at 420 and 580)
- Create: `internal/terminalproto/project_work.go`
- Modify: `internal/api/private_control.go`, `internal/api/terminal_worktree_test.go:468`
- Modify: `internal/agenthealth/agent.go` (cfg fields at 151, features at 1550, negotiate at 1309, capabilities at 1858,
  and strip `Copy` like `Only` at 749)
- Modify: `internal/terminalagent/agent.go` (validation at 539)
- Modify: `internal/terminalhost/manager.go:64-67`, plus the 16 test call sites of `MakeVM` and `EndVM` (a mechanical
  change)
- Test: `internal/terminalproto/vm_copy_test.go`, `internal/agenthealth/vm_copy_test.go`

**Interfaces:**
- Produces, in package `terminalproto`:
  ```go
  const VMCopyFeature = "vm-copy-v1"; func SupportsVMCopy(features string) bool
  const ProjectWorkFeature = "project-work-v1"; func SupportsProjectWork(features string) bool
  type VMCopy struct{ Dir, Name string; NoRemote bool }     // VMMake.Copy *VMCopy `json:"copy,omitempty"`; Name is the project's name (plainText ≤ 100), NoRemote words the over-cap sentence
  type VMBring struct{ Dir string `json:"dir"` }            // VMEnd.Bring *VMBring `json:"bring,omitempty"`
  type VMWork struct {                                      // VMEndResult.Work *VMWork `json:"work,omitempty"`
      Branch string   `json:"branch,omitempty"` // reet/vm-<name>, or ""
      Patch  string   `json:"patch,omitempty"`  // absolute path of the patch file, or ""
      Files  int      `json:"files"`
      Names  []string `json:"names,omitempty"`  // at most MaxVMWorkNames, each plainText ≤ 300
  }
  const MaxVMWorkNames = 20
  const VMGuestRepos = "/home/ubuntu/reet/repos"
  func VMWorkName(dir string) string // path.Base of a clean absolute dir when it is a plain name (no leading dot, ≤ 100 bytes, no control), else "work"
  // VMHost.Copy bool `json:"copy,omitempty"`: the template has reet-work.service. Sent only where vm-copy-v1 was agreed.
  type ProjectWork struct{ Action, Dir, Branch, Patch string } // Action "merge" or "discard"
  type ProjectWorkResult struct{ Reason VMMakeReason; Detail string } // the same answer rules as validVMAnswer
  // Capabilities.ProjectWork bool `json:"projectWork,omitempty"`
  ```
  - `MakeVM` becomes `func(ctx, terminalproto.VMMake) terminalproto.VMMakeResult`.
  - `EndVM` becomes `func(ctx, terminalproto.VMEnd) terminalproto.VMEndResult`.
  - New `ProjectWork func(ctx, terminalproto.ProjectWork) terminalproto.ProjectWorkResult` in the
    `terminalhost.Options` struct.
  - `VMMake.Copy` requires `!Again` and a `validDir` Dir. `VMEnd.Bring` requires `!Keep`. `Work` only comes with no
    Reason. `ProjectWork` requires Action in {merge, discard}, `Branch` matching `^reet/vm-[a-z0-9][a-z0-9-]{0,30}$`
    xor `Patch` absolute and ending `.patch`, and a `validDir` Dir.

- [ ] **Step 1: Write the failing tests:**
  - `TestACopyAndABringAreSentOnlyWhereVMCopyWasAgreed`: the dispatcher refuses `VMMake{Copy}`, `VMEnd{Bring}` and
    `ProjectWork` without their feature (`ErrInvalid`), and takes them with it.
  - `TestVMMessagesRefuseWhatTheyCannotMean`: `Copy` with `Again`, `Bring` with `Keep`, a relative dir, `Work`
    together with a Reason, 21 names, and a branch `main` are each invalid.
  - `TestVMWorkNameIsAPlainFolderName`: `/home/a/site` gives `site`. `/home/a/.hidden`, `/`, and a name with a
    newline give `work`.
  - `TestCopyIsReportedWhereItWasAgreed`, modelled on `TestVMOnlyIsReportedWhereItWasAgreed`.
  - Extend the worktree test's feature string.
- [ ] **Step 2: Run** `go test ./internal/terminalproto/ ./internal/agenthealth/ ./internal/terminalagent/ ./internal/api/ -run 'Copy|VMMessages|VMWorkName|Worktree' -count=1`.
  Expected: FAIL.
- [ ] **Step 3: Implement.** Register kinds `project_work` and `project_work_result`.
  - The agent advertises `vm-copy-v1` whenever it has `vm-make-v1`.
  - `project-work-v1` and `Capabilities.ProjectWork` exist here as names and validation only. Nothing advertises them
    until Task 14 (P5).
- [ ] **Step 4: Run** `go vet ./... && go test ./internal/terminalproto/ ./internal/agenthealth/ ./internal/terminalagent/ ./internal/terminalhost/ ./internal/scan/ ./internal/api/ -count=1`.
  Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Add the protocol for copying a folder into a reet microVM and bringing its work back"`

### Task 9: Pack a folder on the host, unpack it in the guest

**Files:**
- Create: `internal/vmhost/work.go` (no build tag), `internal/vmhost/work_test.go`

**Interfaces:**
- Produces, in package `vmhost`:
  ```go
  var MaxCopyBytes int64 = 2 << 30 // a var so a test can lower it
  type WorkManifest struct{ Name, VM string; Repo bool } // tar entry "reet-work.json", first
  // PackFolder writes dir into tarPath: the manifest, then the files under "work/". A repository gives what
  // `git ls-files -z --cached --others --exclude-standard` lists that still exists, plus .git whole. A plain folder
  // gives everything. Links are stored as links (Lstat, never followed). It refuses a .git that is a file,
  // and anything over MaxCopyBytes, before writing (ErrTooLarge carries the size).
  func PackFolder(ctx context.Context, dir, name, vm, tarPath string) error
  type ErrTooLarge struct{ Bytes int64 }
  // TakeWork unpacks tarPath (or the device) into root/<manifest.Name>, owned by uid and gid, once: a marker
  // /var/lib/reet/work.json {Dir, Base, Plain, VM} says it was done. A plain folder, or a repository with no
  // commit, becomes a repository with one commit "What arrived from NAME", and Plain is true.
  func TakeWork(src, root, state string, uid, gid int) error
  ```
  - git runs with `-c core.hooksPath=/dev/null` and the environment of `terminalhost.gitEnvironment`; copy it, since
    vmhost does not import terminalhost.

- [ ] **Step 1: Write the failing tests** in `work_test.go` (skip when `git` is missing):
  - `TestPackHonoursGitignoreAndKeepsGit`:
    - Set-up: a repository with `.gitignore: node_modules/`, an ignored `node_modules/x`, an untracked `new.txt`, a
      tracked `a.txt` and a deleted tracked `gone.txt`.
    - Assert: the tar has `work/a.txt`, `work/new.txt` and `work/.git/HEAD`, and has no `work/node_modules/x` and no
      `work/gone.txt`.
  - `TestPackStoresLinksAsLinks`: a symlink `l -> /etc/passwd` is stored as a symlink with that linkname, and nothing
    from `/etc` is in the tar.
  - `TestPackRefusesOver2GB`: with `MaxCopyBytes` set to 10 (restored by `t.Cleanup`), a 20-byte file gives
    `ErrTooLarge{Bytes: 20…}` and no tar file.
  - `TestPackRefusesAWorktreeAndCopiesAnEmptyRepositoryAsAFolder` (Review Focus 4): a `.git` file is refused, and
    `git init` with no commit packs with `Repo: false`.
  - `TestTakeWorkUnpacksOnceAndRecordsTheBase`:
    - Set-up: pack, then `TakeWork` into a temp root.
    - Assert: the folder has the files and its git HEAD equals the source's, and `state` holds `Base` = that HEAD.
      A second call changes nothing.
  - `TestTakeWorkMakesAPlainFolderARepository`: `Plain` is true and there is one commit.
- [ ] **Step 2: Run** `go test ./internal/vmhost/ -run 'Pack|TakeWork' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.** Unpacking refuses any entry whose clean path leaves `work/`.
- [ ] **Step 4: Run the same command.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Pack a folder for a reet microVM as git sees it, and unpack it in the guest"`

### Task 10: The host copies a folder in, and the guest takes it

**Files:**
- Modify: `internal/vmhost/host.go` (`StartOptions` at 76), `internal/vmhost/host_linux.go` (`StartWith` at 243,
  `boot` at 372)
- Modify: `internal/vmhost/prepare.go` (a `reet-work.service` step after `reet-bridge`)
- Modify: `internal/scan/agent_vm.go` (`vmMake` at 395, `vmSettings.TemplateCopies`, prepare's config edit at 1393,
  `vmHostReport` sets `Copy`, `agentVM` adds `take-work`)
- Test: `internal/vmhost/host_linux_test.go`, `internal/vmhost/prepare_linux_test.go`, `internal/scan/agent_vm_test.go`

**Interfaces:**
- Produces: `StartOptions.CopyFrom, CopyName string`.
  - On a new VM, `StartWith` calls `PackFolder` into `<dir>/in.tar` and makes `<dir>/out.raw` (`os.Truncate` to
    `MaxCopyBytes`).
  - `boot` attaches whichever of the two exist:
    - `-drive file=in.tar,if=none,id=din,format=raw,readonly=on -device virtio-blk-pci,drive=din,serial=reet-in`
    - `-drive file=out.raw,if=none,id=dout,format=raw -device virtio-blk-pci,drive=dout,serial=reet-out`
  - So a kept copied VM keeps both disks when it is started again.
- Produces: `vmSettings.TemplateCopies bool` (`json:"templateCopies,omitempty"`), set true by prepare.
- Produces: the unit:
  ```
  [Unit]
  Description=Take the folder this VM was given, and give back its work
  ConditionPathExists=/dev/disk/by-id/virtio-reet-in
  Before=user@1000.service
  [Service]
  Type=oneshot
  RemainAfterExit=yes
  ExecStart=/usr/local/bin/reet agent vm take-work
  ExecStop=/usr/local/bin/reet agent vm give-work
  TimeoutStopSec=110
  [Install]
  WantedBy=multi-user.target
  ```

- [ ] **Step 1: Write the failing tests:**
  - `TestACopiedVMBootsWithBothDrives` (`host_linux_test.go`, with the fake QEMU already used there): the QEMU args
    contain both `-drive` and `-device` pairs with `serial=reet-in` and `serial=reet-out`, and `in.tar` exists.
  - `TestTheTemplateInstallsReetWork` (`prepare_linux_test.go`): `prepareUserData` contains `reet-work.service`,
    `ExecStop=/usr/local/bin/reet agent vm give-work` and `TimeoutStopSec=110`.
  - `TestAVMMadeWithACopyRefusesHomeAndFoldersOutsideIt` (`agent_vm_test.go`): `vmMake(...)(ctx, VMMake{Name, Copy:{Dir: home}})`
    and a dir outside home each fail with no VM directory made.
  - `TestAVMMadeWithACopyOver2GBSaysSo`: `Detail` matches the Global Constraints sentence, with one decimal place, for
    `VMCopy{Name: "site"}` (with the GitHub clause) and `VMCopy{Name: "site", NoRemote: true}` (without it).
  - `TestTheReportSaysCopyOnlyForATemplateThatCan`: `TemplateCopies` false gives `Copy` false.
- [ ] **Step 2: Run** `go test ./internal/vmhost/ ./internal/scan/ -run 'Copied|ReetWork|Copy' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.**
  - `vmMake`: with `m.Copy`, call `terminalhost.ResolveDir(c.Home, m.Copy.Dir)`, refuse when it equals the resolved
    home, and pass `CopyFrom: resolved, CopyName: terminalproto.VMWorkName(m.Copy.Dir)`.
  - A `vmhost.ErrTooLarge` becomes the over-cap sentence, worded from `m.Copy.Name` and `m.Copy.NoRemote`.
  - `take-work` is `vmhost.TakeWork("/dev/disk/by-id/virtio-reet-in", "/home/ubuntu/reet/repos", "/var/lib/reet/work.json", ubuntu's uid, ubuntu's gid)`,
    with `--for USER` as in `take-signins`.
- [ ] **Step 4: Run** `go test ./internal/vmhost/ ./internal/scan/ -count=1`. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Copy a project's folder into a new reet microVM on its host"`

### Task 11: Give the work back in the guest, and land it on the host

**Files:**
- Modify: `internal/vmhost/work.go`, `internal/vmhost/work_test.go`
- Modify: `internal/scan/agent_vm.go` (`agentVM` adds `give-work`)

**Interfaces:**
- Produces:
  ```go
  // GiveWork reads the state file, and in the work's folder, as uid and gid: makes branch reet/vm-<VM> at HEAD, switches to it,
  // adds and commits everything ("Work left uncommitted in reet microVM <VM>"), and writes to dst a tar of
  // work.json {Files, Names} then work.bundle (git bundle create <Base>..reet/vm-<VM>), or for Plain, work.patch
  // (git diff --cached --binary <Base>). No changes: work.json with Files 0 and nothing else. No state file: nothing.
  func GiveWork(state, dst string, uid, gid int) error
  type Landed struct{ Branch, Patch string; Files int; Names []string }
  // Land reads out (the VM's out.raw) and lands it beside dir: git fetch of the bundle into refs/heads/reet/vm-<vm>
  // after git bundle verify, refusing an existing branch; or <dir>.reet-vm-<vm>.patch opened O_EXCL. It never
  // touches the checked-out branch or the working tree. Names from the guest are cleaned, cut to 300 bytes on a rune
  // boundary, and capped at 20 (P6). Errors are sentences for the person.
  func Land(ctx context.Context, out, dir, vm string) (Landed, error)
  ```

- [ ] **Step 1: Write the failing tests:**
  - `TestGiveAndLandRoundTripsWork`:
    - Set-up: pack, take, then in the copy make a commit, edit an untracked file, delete a tracked file and leave an
      edit uncommitted. `GiveWork` writes to a temp `out.raw`, then `Land` runs against the source.
    - Assert: the source has a branch `reet/vm-vm-ab12` holding all four changes, its checked-out branch and working
      tree are byte for byte unchanged, and `Landed.Files == 4`.
  - `TestGiveAndLandBringsAPlainFolderAsAPatch`: `<dir>.reet-vm-vm-ab12.patch` exists and `git apply --check`
    succeeds in the folder.
  - `TestLandRefusesAnExistingBranchOrPatch`: the source already has `reet/vm-vm-ab12`. Assert: an error, and the
    branch is at its old commit. The same holds for an existing patch file.
  - `TestLandRefusesWorkThatIsCutShort` (Review Focus 1): an `out.raw` of zeros, and a tar cut in half, each give
    `the work could not be read`, and nothing changes in the source.
  - `TestLandRefusesWhenTheBaseIsGone` (Review Focus 2): the source is re-initialised. Assert: an error naming the
    folder.
  - `TestLandIgnoresWhatTheGuestNames` (Review Focus 3): a `work.json` with `Branch: "main"` and names holding `\n`
    and `../x` gives only `reet/vm-<vm>`, cleaned names, at most 20, and a 400-byte name of 3-byte runes cut to at most 300
    bytes with valid UTF-8.
  - `TestGiveWorkWithNoChangesSaysNone`: Assert: `Landed.Files == 0`, and no branch is made.
- [ ] **Step 2: Run** `go test ./internal/vmhost/ -run 'GiveAndLand|Land|GiveWork' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.** Read `work.json` with a 64 KiB limit. Copy the bundle to a temp file in the VM directory
  before verifying it.
- [ ] **Step 4: Run** `go test ./internal/vmhost/ -count=1`. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Bring a reet microVM's work back beside its folder as a branch or a patch"`

### Task 12: The host ends a copied VM by bringing its work back

**Files:**
- Modify: `internal/scan/agent_vm.go` (`vmEnd` at 286)
- Modify: `internal/terminalagent/conn_vm.go` (`handleVMEnd`)
- Modify: `internal/terminalbroker/vm_end.go`
- Test: `internal/scan/agent_vm_test.go`, `internal/terminalagent/vm_end_test.go`, `internal/terminalbroker/vm_end_test.go`

**Interfaces:**
- Produces: `vmBringGrace = 2 * time.Minute` (scan), `vmBringAnswerAfter = 4 * time.Minute` (terminalagent) and
  `VMBringCallTimeout = 4*time.Minute + 15*time.Second` (terminalbroker). `EndVM` uses the bring deadline when
  `req.Bring != nil`.
- `vmEnd` with `Bring`:
  - `h.Stop(name, vmBringGrace)`, then `vmhost.Land(ctx, <vm dir>/out.raw, ResolveDir(c.Home, Bring.Dir), name)`.
  - On success, call `h.DestroyUnless(...)` and answer `Work`.
  - On failure, keep the VM stopped with its disk, and answer `Reason: failed` with `Detail` = the landing sentence
    followed by ` The VM is kept: start it again on Machines.`
  - A lock refuses it, as a destroy is refused.

- [ ] **Step 1: Write the failing tests:**
  - `TestABringLandsTheWorkThenDestroysTheVM`: with a fake `Land` (make it a package var, as `vmServe` is), the answer
    carries `Work`, and the VM directory is gone.
  - `TestABringThatCannotLandKeepsTheVM`: Assert: the VM directory remains, and `Detail` ends with the kept sentence.
  - `TestABringIsAnsweredWithinItsOwnDeadline` (terminalagent): the reply comes by `vmBringAnswerAfter`, not
    `vmEndAnswerAfter`.
  - `TestAnEndWithABringWaitsForTheBringDeadline` (broker): with a fake agent that answers after the plain end's
    deadline but before `VMBringCallTimeout`, `EndVM` with `Bring` returns the answer, and the same delay without
    `Bring` returns the timeout error.
- [ ] **Step 2: Run** `go test ./internal/scan/ ./internal/terminalagent/ ./internal/terminalbroker/ -run 'Bring' -count=1`.
  Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run the same packages without `-run`.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "End a copied reet microVM by landing its work, and keep it when that fails"`

### Task 13: The controller starts a copied VM, and the sweep brings its work back

**Files:**
- Modify: `internal/store/store_folder_projects.go` (`FolderProject.CopiedFrom`, column `copied_from TEXT NOT NULL DEFAULT ''`
  in the column list at 225)
- Create: `internal/store/store_project_work.go`, `internal/store/store_project_work_test.go`
- Modify: `internal/api/folder_projects_github.go` (input, the `like` checks at 240-256, `cloneJob`, `runClone`,
  `saveCloned`)
- Modify: `internal/api/folder_projects_vm.go` (`vmForClone`), `internal/api/session_isolation.go:49`,
  `internal/api/folder_projects.go` (view), `internal/api/folder_projects_temporary.go` (`sweepTemporaryProject`)
- Modify: `internal/api/sync_control.go` (factor `vmGone` out of `removeVM` lines 263-271)
- Modify: `web/src/lib/cloneForStart.ts` (skip the repository parse for `folder`), `web/src/lib/StartAgentDialog.svelte`
- Test: `internal/api/vm_copy_test.go`, `web/tests/vm-start.e2e.mjs`

**Interfaces:**
- Produces: `POST /api/v2/folder-projects/from-github` accepts `from: "github"|"folder"`.
  - `folder` needs `vm` and `like`, and skips the repository parse.
  - It is refused with 409 `vm_copy_unsupported`, using the prepare or update sentence (by `ProjectWork`), when the
    host's `VMHost.Copy` is false.
  - `cloneJob` gains `copy bool`.
- `vmForClone`:
  - Sends `VMMake{Name, Copy: &VMCopy{Dir: like.Dir, Name: like.Name, NoRemote: like.Origin == "" && like.Remote == ""}}`
    when `job.copy`.
  - Skips the `RepoClone` check after the VM connects.
  - `runClone` skips `CloneRepo` and saves with
    `RepoCloneResult{Dir: VMGuestRepos + "/" + VMWorkName(like.Dir), DefaultBranch: like.BaseBranch}`.
- `saveCloned` with `job.copy` sets `Origin = ""`, `CopiedFrom = job.like.ID` and `IsRepo = true`.
- Produces, in `store`:
  ```go
  type WorkItem struct{ ID, ProjectID, Host, Dir, VM, Branch, Patch, Failure string; Files int; Names []string; CreatedAt int64 }
  func (s *Store) PutProjectWorkFor(uid int64, w WorkItem) error     // id = Host + "/" + VM; replaces
  func (s *Store) ProjectWorkFor(uid int64) ([]WorkItem, error)
  func (s *Store) ProjectWorkItemFor(uid int64, id string) (WorkItem, error)
  func (s *Store) DeleteProjectWorkFor(uid int64, id string) error
  ```
  - Table `project_work(user_id REFERENCES users ON DELETE CASCADE, id, project_id, host, dir, vm, branch, patch,
    failure, files, names_json, created_at, PRIMARY KEY(user_id,id))`.
- Produces: `func (s *server) bringWork(uid int64, p store.FolderProject, vm, host store.SyncAgent) (done bool)`, called
  by the sweep for a project with `CopiedFrom`. It runs after the in-use, grace and reachable checks and before
  `cloneFolder`, once `vmIdleFor(...) >= temporaryCheckEvery`, under `claimTemporary`.
  - With `Work.Files > 0`: put an item, `vmGone`, and audit `vm-bring`.
  - With `Files == 0`: `vmGone`, and no item.
  - A failure: `MarkVMKept(because = Detail)`, then put an item with `Failure = Detail`.
  - Unheard: `MarkVMKept` with `reet could not hear whether NAME's work came back. Start it again on Machines.`
  - The source project gone: `keepVM` with `The project NAME was copied from is gone.`, plus an item with that failure.

- [ ] **Step 1: Write the failing Go tests** in `vm_copy_test.go`, using `vmCloneFixture`:
  - `TestAProjectFolderIsCopiedIntoANewVM`:
    - Assert: the host gets `VMMake.Copy.Dir == like.Dir`, `Copy.Name == like.Name`, and no `RepoClone` is sent.
    - Assert: the saved project has `Dir == "/home/ubuntu/reet/repos/site"`, `CopiedFrom == like.ID` and
      `Temporary`.
  - `TestACopyIsRefusedForATemplateThatCannot`: Assert: 409, with the prepare sentence.
  - `TestACopiedProjectStartsWithoutAWorktree`: `isolateWorktree` returns false.
  - `TestABacklogStartInACopiedVMHasNoWorktree` (`session_backlog_test.go`): the create has no worktree (Task 7's
    text, which needs `CopiedFrom`).
  - `TestTheSweepBringsACopiedVMsWorkBack`: idle across two looks. Assert: `VMEnd.Bring.Dir == like.Dir`, one item
    stored with the branch and files, and the VM is marked gone.
  - `TestTheSweepDestroysACopiedVMWithNoChangesAndAddsNothing`.
  - `TestABringThatFailsKeepsTheVMAndSaysWhy`: Assert: the VM is kept, and the item's failure is the host's sentence.
  - `store_project_work_test.go`: put, list, replace by the same id, delete, and a cascade on user delete.
- [ ] **Step 2: Run** `go test ./internal/store/ ./internal/api/ -run 'Copied|Copy|Bring|ProjectWork' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Write the failing browser step** `a project with no remote starts in a VM from its folder`.
  - Set-up: the machine has `vmHost.copy: true`.
  - Assert: the `Code` group shows `Latest from GitHub` disabled with `site has no GitHub remote.` and `Copy my
    folder` checked, the post has `from: 'folder'`, and the create sends no `worktree`.
- [ ] **Step 5: Implement the web side.**
  - `cloneForStart` (which already takes and posts `from`, Task 3): a `folder` start needs no typed repository, so skip
    the parse when `from === 'folder'`.
  - The dialog, for `copiedFrom`, does not set `launch.worktree`.
- [ ] **Step 6: Run the Go tests, `vm-start.e2e.mjs` and `npm run check`.** Expected: PASS.
- [ ] **Step 7: Commit:** `git commit -m "Start a reet microVM from a project's folder and bring its work back when it is done"`

### Task 14: Merge or discard landed work on the machine

**Files:**
- Create: `internal/terminalhost/project_work.go`, `internal/terminalhost/project_work_test.go`
- Modify: `internal/terminalagent/` (a handler beside `conn_vm.go`), `internal/scan/agent_terminal_control.go:41`
  (wire `ProjectWork`)
- Create: `internal/terminalbroker/project_work.go`
- Create: `internal/api/project_work.go`, `internal/api/project_work_test.go`

**Interfaces:**
- Produces: `terminalhost.LandedWork(ctx, home string, w terminalproto.ProjectWork) terminalproto.ProjectWorkResult`.
  - It resolves `Dir` with `ResolveDir`.
  - Merge of a branch:
    - It is refused when `git diff --name-only HEAD` and `git diff --name-only HEAD...<branch>` share a path:
      `Your folder has changes to FILE that are not committed. Commit or put them aside, then merge.`
    - Otherwise it runs `git merge --no-edit <branch>` (a fast-forward when it can be).
    - On a conflict it runs `git merge --abort` and refuses: `The work does not merge cleanly into BRANCH. Merge
      reet/vm-NAME yourself.`
  - Merge of a patch: `git apply --check`, then `git apply`, with the same refusal on failure.
  - Discard: `git branch -D <branch>` (refused when it is checked out), or removing the patch file.
  - git runs with the hooks path set to `/dev/null`.
- Produces (P5): the agent advertises `project-work-v1` whenever it has terminal control, and
  `Capabilities.ProjectWork = cfg.projectWork && control && enabled`, with `cfg.projectWork` set where
  `agent_terminal_control.go` wires `ProjectWork`. Files: `internal/agenthealth/agent.go` (cfg field, features,
  `negotiateFeatures`, capabilities).
- Produces: `Broker.ProjectWork(ctx, uid, agent, req) (ProjectWorkResult, error)` (feature `project-work-v1`, a 30 s
  deadline, and a slot of its own).
- Produces routes:
  - `GET /api/v2/project-work` returns `{items: [{id, projectId, projectName, host, machine, dir, vm, branch, patch,
    files, names, failure, createdAt}]}`.
  - `POST /api/v2/project-work/{id}/merge`, `/keep` and `/discard` (writer accounts). `keep` only deletes the item.
    `merge` and `discard` ask the machine and delete the item on success. A refusal is 409 with the machine's
    sentence, and the item stays. An item with no branch and no patch (a failure) gets 409 `nothing_to_merge` from
    `merge` and `discard` without asking the machine. Each is audited as `project-work-merge|keep|discard`.

- [ ] **Step 1: Write the failing tests:**
  - `TestMergeFastForwardsAndKeepsOtherBranches`.
  - `TestMergeRefusesOverlappingEditsAndConflicts` (Review Focus 5): Assert: the folder's `git status --porcelain`
    and HEAD are unchanged after each refusal.
  - `TestDiscardDeletesTheBranchOrThePatchOnly`.
  - `TestAPatchMergesIntoAPlainFolder`.
  - `TestProjectWorkIsReportedWhereItWasAgreed` (agenthealth): `Capabilities.ProjectWork` is true only with
    `project-work-v1` agreed and the wiring set.
  - `TestMergeAndDiscardRefuseAnItemWithNoBranchOrPatch` (api): both answer 409 and the fake machine is not called.
  - In `project_work_test.go` (api): merge with a fake machine answer deletes the item, a refusal keeps it with 409,
    and `keep` needs no machine.
- [ ] **Step 2: Run** `go test ./internal/terminalhost/ ./internal/api/ -run 'Merge|Discard|Patch|ProjectWork' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run the same packages without `-run`.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Merge or discard a reet microVM's work in its folder from reet"`

### Task 15: Changes ready in Waiting for you

**Files:**
- Modify: `web/src/lib/terminal/api.ts` (`ProjectWork` type, `listProjectWork`, `actOnProjectWork(id, action)`; no
  import)
- Modify: `web/src/lib/home/homeWaiting.ts` (`WaitingEntry` gains `{ source: 'work'; id; since; work: ProjectWork }`),
  `web/src/lib/home/whatWaits.ts` (a new param, `work: readonly ProjectWork[] = []`)
- Modify: `web/src/lib/home/Home.svelte` (`projectOf`, the render at 677), `web/src/lib/shell/Bell.svelte` (98),
  `web/src/App.svelte` (421, read beside new skills)
- Create: `web/src/lib/home/WorkWaitingItem.svelte`
- Test: `web/src/lib/home/whatWaits.test.mjs`, `web/tests/home.e2e.mjs` (or the Waiting suite)

**Interfaces:**
- `WorkWaitingItem`:
  - The title is `Changes ready`. The line is `FOLDER on MACHINE · reet/vm-NAME · N files changed`, followed by up to
    20 names.
  - Buttons: `Merge`, `Keep branch`/`Keep patch`, `Discard`. Discard asks for confirmation first.
  - With `failure`, it shows the sentence and one button, `Dismiss`.
  - The machine's refusal shows in place.

- [ ] **Step 1: Write the failing unit test** `a project's work waits for the person, oldest first, under its project`:
  `whatWaits(..., work)` returns a `work` entry with `since = createdAt`, sorted among the others.
- [ ] **Step 2: Write the failing browser step**:
  - Assert: Home shows `Changes ready` with three buttons. Merge posts to `/merge`, and the entry leaves.
  - Assert: a failure item shows its sentence and Dismiss.
  - Screenshots in light and dark, at 390 px and 1280 px.
- [ ] **Step 3: Run both.** Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run both, then `npm run check`.** Expected: PASS.
- [ ] **Step 6: Commit:** `git commit -m "Show a reet microVM's returned work in Waiting for you"`

### Task 16: `vmChoiceFor` in Go, and the server's own start

**Files:**
- Create: `internal/api/vm_choice.go`, `internal/api/vm_choice_test.go`
- Create: `internal/api/session_starts.go`, `internal/api/session_starts_test.go`
- Modify: `internal/api/gaffer_start_session.go` (move the create into `createReviewedChat`)
- Modify: `internal/api/gaffer_pipeline_vms.go` (use `awaitClone`)

**Interfaces:**
- Produces:
  ```go
  type vmChoiceAnswer struct{ Offer, Only bool; Why string; Sources []string; From string; Off map[string]string }
  func vmChoiceFor(host string, caps *terminalproto.Capabilities, repo string, folder, pipelines bool) vmChoiceAnswer
  func (s *server) awaitClone(ctx context.Context, uid int64, id string, stage func(string)) (cloneJob, error)
  func (s *server) createReviewedChat(ctx context.Context, uid int64, agentID, host string, c terminalproto.Create) (map[string]any, error)
  type sessionStartInput struct {
      RequestID, Machine, ProjectID, Folder, Repo, Tool, Model, Effort, Prompt string
      Where string // "vm", "machine", "" (the VM when vmChoiceFor offers it)
      From  string // "github", "folder", "" (vmChoiceFor's From)
      By    string // "mcp", "gaffer", "machine"
  }
  type sessionStart struct {
      State    string         `json:"state"`              // starting|started|failed
      Stage    string         `json:"stage,omitempty"`
      Where    string         `json:"where"`              // vm|machine
      Sentence string         `json:"sentence,omitempty"` // why it failed
      VMWhy    string         `json:"vm_why,omitempty"`   // vmChoiceFor's sentence, when an empty Where ran on the machine
      Session  map[string]any `json:"session,omitempty"`  // {id, agent_id, title, machine, agent}
      Href     string         `json:"href,omitempty"`
  }
  func (s *server) sessionStartAnswer(st sessionStart) sessionStart // the one builder: sets Href absolute from publicOrigin()
  func (s *server) startAgentSession(uid int64, in sessionStartInput) (sessionStart, error)
  ```
- `startAgentSession` registers by `uid/RequestID`. The same id answers the same start, kept as clone jobs are
  (`cloneKept`).
  - Checks that refuse synchronously, as an error ending ` Nothing was started.`:
    - an unknown machine;
    - a VM credential's machine (`ParentID != ""`);
    - more than one of project, folder and repo;
    - a project on another machine;
    - `Where: "vm"` when `!Offer`, with `Why`;
    - `From: "folder"` without a saved project (the not-a-project sentence);
    - a `Folder` that is not a saved project's dir, unless `Where` is `machine` (then it starts on the machine in that
      folder);
    - a prompt over `MaxPromptBytes`.
  - A VM start runs `clones.start(cloneJob{vm, copy, like…})` and then `runClone` in a goroutine under
    `baseContext()`. `awaitClone` follows it, recording `Stage`. The chat is then created on the VM project's host
    and dir, with no worktree for `CopiedFrom`.
  - An empty `Where` is the VM when `vmChoiceFor` offers it, else the machine with `VMWhy` set to its `Why` (P11).
  - On the machine with a repo, it uses the clone job without `vm`.
  - With a folder that is a saved project's dir, it passes that `ProjectID`.

- [ ] **Step 1: Write the failing tests:**
  - `TestVMChoiceForMatchesTheWeb`: read `testdata/vm_choice.json`. For every case, assert `Offer`, `Only`, `From`,
    `Why`, `Sources` and `Off` equal the fixture (Task 2). The two must stay word for word the same.
  - `TestAServerStartDefaultsToTheVM`: Assert: `Where == "vm"`, with `VMMake` sent.
  - `TestAServerStartAskedForAVMOnAMachineThatCannotSaysTheWebsSentence`.
  - `TestTheSameRequestIDAnswersTheSameStart`: asked twice, it gives one `VMMake`, and the second answer is
    `starting`, then `started` with the session.
  - `TestAFolderThatIsNotAProjectCannotBeCopied`.
  - `TestAnEmptyWhereFallsBackToTheMachineAndSaysWhy`: on a machine that cannot run a VM, `Where == "machine"` and
    `VMWhy` is `vmChoiceFor`'s sentence.
  - `TestAFolderThatIsNotAProjectIsRefusedUnlessOnTheMachine`: refused with the not-a-project sentence for `""` and
    `vm`, and started on the machine in that folder for `machine`.
  - The existing `gaffer_start_session_test.go` still passes through `createReviewedChat`.
- [ ] **Step 2: Run** `go test ./internal/api/ -run 'VMChoiceFor|ServerStart|SameRequestID|NotAProject|GafferStart|Pipeline' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run the same command.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Give the controller one start for a session on a machine or in a reet microVM"`

### Task 17: MCP and Gaffer `reet_start_agent_session`

**Files:**
- Modify: `mcp/src/server.ts` (add `tool('start_agent_session', ...)`, with a handler that requires the hosted server,
  like `factoryConnectionRequired`), then `cd mcp && npm run export-tools` (writes `internal/api/mcp_tools.json`)
- Modify: `mcp/test/protocol.test.mjs` (65 becomes 66 at lines 12 and 249)
- Modify: `internal/api/mcp_server.go` (`executeMCP` dispatch), `internal/api/gaffer_start_session.go` (delete
  `gafferOwnTools`, `gafferOwnSchemas` and `gafferStartAgentSession`, so `gafferToolDefinitions` returns
  `mcpToolDefinitions`), `internal/api/gaffer_tools.go:172` (no special case)
- Test: `internal/api/mcp_start_session_test.go`, `internal/api/gaffer_start_session_test.go`, `web/src/lib/gafferChat.test.mjs`
  (`gafferStartedSession` returns the session for `state: 'started'` and null for `state: 'starting'`)

**Interfaces:**
- Schema (`additionalProperties: false`):
  - Required: `machine` (1–200), `agent` (1–40), `request_id` (`^[a-f0-9]{32}$`).
  - Optional: `project_id` (≤128), `folder` (≤4096), `repo` (≤200), `prompt` (≤8000), `model` (≤200), `effort` (≤40),
    `where` (enum `vm`, `machine`), `from` (enum `github`, `folder`), `confirm` (boolean).
- The description says:
  - it defaults to a fresh reet microVM when the machine can run one, from GitHub when the project has a remote, else
    from its folder;
  - the answer is `starting` at once, and asking again with the same `request_id` reads it;
  - it never starts in YOLO.
- Answer: `sessionStartAnswer(sessionStart)` from Task 16, i.e.
  `{state, where, stage?, sentence?, vm_why?, session?: {id, agent_id, title, machine, agent}, href?}`.
- `request_id` (P13): `executeMCP` makes 32 random hex for an `inApp` caller (Gaffer, the browser) that sent none,
  before validating, and `gafferToolDefinitions` lists `request_id` as optional.
- Access:
  - writer and management scope for a connection, with `confirm=true` required;
  - Gaffer and the browser are `inApp`: no confirm, and Gaffer's Ask me gate applies;
  - `gafferToolGroup` keeps `Sessions: start agents`.

- [ ] **Step 1: Write the failing tests:**
  - `TestTheMCPStartDefaultsToTheVMAndNeedsConfirm`: Assert: without `confirm`, the call is refused and nothing
    starts. With it, the answer is `state: starting, where: vm`.
  - `TestTheMCPStartRefusesAReadOnlyConnection`.
  - `TestGafferStartWithoutARequestIDGetsOne`: an `inApp` call with no `request_id` starts, and asking again makes a
    second start (a different id).
  - `TestGafferHasOneStartSessionTool`: `gafferToolDefinitions()` has exactly one `reet_start_agent_session`, and its
    schema has `where` and `from`.
  - Update `gaffer_start_session_test.go` calls to the new arguments, including `request_id`.
- [ ] **Step 2: Run** `go test ./internal/api/ -run 'MCPStart|GafferHasOne|GafferStart' -count=1` and `cd mcp && npm test`. Expected: FAIL.
- [ ] **Step 3: Implement**, then run `npm run export-tools` and commit the regenerated `mcp_tools.json`.
- [ ] **Step 4: Run** both commands, plus `cd web && node --test src/lib/gafferChat.test.mjs`. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Let Claude start a session in a reet microVM through reet's MCP tools and Gaffer"`

### Task 18: `reet_start_outcome` takes `each_in_vm`

**Files:**
- Modify: `mcp/src/server.ts` (the `start_outcome` schema gains `each_in_vm: z.boolean().optional()`; the
  `add_pipelines` description says added pipelines work where their outcome's do), then export the tools
- Modify: `internal/api/gaffer_factory_mcp.go` (`mcpStartInput` around 1417, the answer), `internal/gaffer/outcome_runs.go`
  (`OutcomeInput.VMIfRoom`, and at 706 `else if in.VMIfRoom && s.vmRoom(...) == nil { in.EachInVM = true }`)
- Test: `internal/api/gaffer_factory_mcp_test.go`, `internal/gaffer/outcome_vm_test.go` (or the outcome runs test that
  covers `vmRoom`)

**Interfaces:**
- Whenever `each_in_vm` is true or absent, call `vmChoiceFor(host, caps, repo, false, true)` first (P12). Present and
  true with `!Offer`: refuse with its `Why`, and only then let `vmRoom` refuse for room as today.
- When `each_in_vm` is absent, set
  `VMIfRoom = vmChoiceFor(host, caps, project.Origin||project.Remote, false, true).Offer`. When present, set
  `EachInVM` to its value. The answer gains `each_in_vm: bool`.

- [ ] **Step 1: Write the failing tests:**
  - `TestAnMCPOutcomeRunsInVMsByDefaultWhereTheyFit`: Assert: the stored outcome has `EachInVM`.
  - `TestAnMCPOutcomeStaysOnTheMachineWhenTheVMsDoNotFit`: free places are below the pipeline count. Assert:
    `EachInVM` is false, and the start is not refused.
  - `TestAnMCPOutcomeAskedForVMsOnAMachineThatCannotIsRefused`: the refusal is `vmChoiceFor`'s `Why`, word for word.
- [ ] **Step 2: Run** `go test ./internal/api/ ./internal/gaffer/ -run 'MCPOutcome' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement**, then export the tools.
- [ ] **Step 4: Run both packages and `cd mcp && npm test`.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Run an MCP-started outcome's pipelines in reet microVMs by default where they fit"`

### Task 19: `reet agent session start` on the machine

**Files:**
- Modify: `internal/api/enrol.go` (`machineRoutes` gains `"POST /api/v2/sync/sessions"`; `vmRoutes` does not)
- Create: `internal/api/sync_sessions.go`, `internal/api/sync_sessions_test.go`
- Create: `internal/scan/agent_session.go`, `internal/scan/agent_session_test.go`
- Modify: `internal/scan/agent.go` (`runAgentInput`: `if action == "session"`, plus the usage string)

**Interfaces:**
- Route body: `{requestId, project, folder, repo, agent, prompt, onMachine, from}`.
  - `project` is a name, matched case-insensitively among the projects on this machine.
  - `Machine` is `authenticatedMachine(r).ID`. `Where` is `machine` with `onMachine`, else "".
  - The answer is `sessionStartAnswer(sessionStart)` as JSON (Task 16's builder, which sets `href`), with `vm_why`
    when an empty `where` ran on the machine. The command prints `vm_why` before its final line.
  - `--on-machine` sends `onMachine`, which is the only way a `--folder` that is not a saved project starts (on the
    machine, in that folder); otherwise it is refused with the not-a-project sentence.
- Command:
  - Flags as in the Global Constraints. Exactly one of `--project`, `--folder` and `--repo`.
  - `--folder` is made absolute.
  - It makes a request id with `crypto/rand`, then posts every 2 s for up to 10 minutes. It prints each new stage
    (`Starting a reet microVM on HOST…`, `Copying…`, `Cloning…`, `Fetching skills…`).
  - It ends with `Started TITLE in a reet microVM on HOST: URL`, or `… on HOST: URL`, or returns the sentence as an
    error.

- [ ] **Step 1: Write the failing tests:**
  - `TestAMachineStartsASessionInItsOwnVM`: Assert: the route with a machine credential starts `where: vm` on that
    machine.
  - `TestAMachineCannotStartOnAnotherMachinesProject`: Assert: a sentence, and nothing starts.
  - `TestAVMCredentialCannotStartSessions`: Assert: 403 from the route allowlist.
  - `TestTheCommandPollsUntilTheSessionHasStarted` (scan, against an `httptest` server answering `starting` twice and
    then `started`): Assert: the output has the stage lines and the final line, and the same `requestId` on every
    post.
  - `TestTheCommandRefusesTwoOfProjectFolderAndRepo`.
  - `TestAFolderThatIsNotAProjectNeedsOnMachine` (route): refused without `onMachine`, started on the machine with it.
  - `TestACommandOnAMachineThatCannotRunVMsStartsOnTheMachineAndSaysWhy`: the answer has `where: machine` and `vm_why`,
    and the command prints it.
- [ ] **Step 2: Run** `go test ./internal/api/ ./internal/scan/ -run 'MachineStarts|AnotherMachines|VMCredentialCannot|TheCommand' -count=1`.
  Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/api/ ./internal/scan/ -count=1`. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Add reet agent session start, which starts a session in a reet microVM from the machine"`

### Task 21: A terminal in a reet microVM (runs before Task 20)

Spec: the addendum "A terminal in a reet microVM". Read it first; it holds the person's decisions.

**Files (find the rest by searching; every place below must be reached):**
- Web: `web/src/lib/terminal/TerminalWorkspace.svelte` (the New terminal form and every other plain `createTerminal`
  there), `web/src/lib/home/Home.svelte` (New terminal), `web/src/lib/desks/DeskScreen.svelte` (desk pane shells),
  `web/src/lib/launch/LaunchBar.svelte` if it opens a plain shell, `web/src/lib/vmHost.ts` (`vmChoice`),
  `web/src/lib/RunsChoice.svelte`, `web/src/lib/cloneForStart.ts`.
- Go: `internal/api/vm_choice.go` (`vmChoiceFor`), `internal/api/testdata/vm_choice.json`, the clone or VM route that
  `cloneForStart` calls, and the machine side only if an empty VM needs it.

**Interfaces:**
- Consumes: `vmChoice` / `vmChoiceFor` and their shared fixture; `RunsChoice`; `cloneForStart(host, machine, typed,
  projects, signal, {vm, like, from, onwaiting})`, which makes the VM and returns the VM project whose host is the VM's
  machine; `createTerminal(agentId, requestId, title, cols, rows, signal, launch)`, where a launch with no tool is a
  shell; the bring-back and Changes ready path from Tasks 12 to 15, which must apply unchanged to a VM terminal.
- Produces: a terminal choice for an empty VM. Add it to `vmChoice` and `vmChoiceFor` together as a new input (for
  example `shell: true`), so the existing agent rule is unchanged ("Choose a project, or From GitHub, to start in a
  reet microVM." still holds for agents), with new fixture cases for: shell with no project (offered, nothing to
  bring back), shell with a project (as for agents), and shell on a machine that cannot run VMs (the same why).

- [ ] **Step 1: Find out how an empty VM can be made.** Check whether the VM route and the machine accept a VM with no
  repository and no copy. If they do not, add the smallest change that makes one (no code, shell in the VM's home
  folder), with a test, keeping the hostile-guest rules. An empty VM must be removed when its terminal ends, by the
  same end path that removes a project VM, and must never produce a Changes ready item.
- [ ] **Step 2: Add the shell case to `vmChoice` and `vmChoiceFor` and the fixture first (RED, then GREEN).**
- [ ] **Step 3: Every plain-terminal entry point shows `RunsChoice`** (and the source choice when a project or folder
  is picked), with the default from the addendum, and starts in the VM through `cloneForStart` then `createTerminal`
  on the VM's machine in the VM project's folder. Reuse the agent dialogs' code paths; do not write a second VM start.
  A browser test (extend `web/tests/vm-start.e2e.mjs` or the terminal-start suite) proves: the New terminal dialog
  offers the VM, preselects it for a project and not for a home-folder shell, and a VM start creates the terminal on
  the VM's machine; a desk pane does the same.
- [ ] **Step 4: Run** `cd web && npm test && npm run check`, the touched browser suites, and
  `go test ./internal/api/ -run 'VMChoice|Clone|VM' -count=1` plus any touched package, and `go vet ./...`.
- [ ] **Step 5: Commit:** `git commit -m "Start a terminal in a reet microVM from every New terminal"`

### Task 20: Docs, handoff entry, changelog fragment, and the whole check

**Files:**
- Modify: `docs/reet-microvms.md`:
  - "Where it shows in reet": every surface, with the VM first.
  - A new section, "A project's code in the VM": Latest from GitHub, Copy my folder, what is left out, and the 2 GB cap.
  - A new section, "Work that comes back": the branch or patch, and Changes ready with Merge, Keep branch and Discard.
  - "Turn it on": run prepare again to copy folders.
  - A new section, "From Claude": the MCP tool, `each_in_vm`, and `reet agent session start`.
  - A new section, "A terminal in a reet microVM": an empty VM or a project's code, the default, and what ends it.
- Modify: `README.md`, where it lists `reet agent` commands, to add `reet agent session start`.
- Create: `docs/handoffs/log/MICROVM-EVERYWHERE-1.md`, starting
  `## MICROVM-EVERYWHERE-1: A reet microVM wherever an agent starts (2026-12-19)`. It covers what was built, the
  rulings above, what was checked, and what was not (the real QEMU round trip, if not run).
- Create: `changelog.d/micro-vm-everywhere.md`: one bullet, starting
  `- **A reet microVM wherever an agent starts**:`, wrapped at 120 columns with a two-space indent.

- [ ] **Step 1: Write the docs, the entry and the fragment.**
- [ ] **Step 2: Run what CI runs**:
  - `cd web && npm ci && npm run check && npm run build`;
  - `cd mcp && npm ci && npm test`;
  - `go build -o /dev/null ./mcp/test/fixture`;
  - `go vet ./...`;
  - `go test -race ./...`.
  - Then run the browser suites touched (`vm-start`, `start-agent`, `gaffer-outcome`, `desks`, `desks-phone`,
    `launch`, the board and Home suites), each against `vite preview` on its own port, stopping each preview by its
    PID.

  Expected: all PASS. Find the cause of any failure; do not retry or skip.
- [ ] **Step 3: Check the mkdocs build**:
  `.venv-docs/bin/mkdocs build --strict && .venv-docs/bin/python scripts/check-docs.py`. Expected: PASS.
- [ ] **Step 4: Commit:** `git commit -m "Document reet microVMs on every start, and leave the handoff entry and changelog fragment"`
