# The Factory Outcome's Start Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Pressing Start on an outcome opens the Factory on it, where each pipeline shows the step it is at while its microVM is made, and the selected one shows all of its steps with what its agent will be told first.

**Architecture:** The controller already makes a pipeline's microVM by the same clone as a session's start, and hears of each stage; it keeps only the microVM's name. It will keep the steps too, on the pipeline's VM record, made by the function that makes a session's. The browser turns that record into the start that parts 3 and 4 already draw, so the words, the clock and the phone layout are theirs. Then the last page of the New outcome form gives way to the Factory.

**Tech Stack:** Go (`internal/store`, `internal/gaffer`, `internal/api`); Svelte 5 (runes), TypeScript, node unit tests, Playwright suites.

**Spec:** `docs/superpowers/specs/2026-12-23-starting-a-session-design.md`: "A Factory outcome", "Factory" under "How it is built", "When it does not go to plan", "Phones, themes and accessibility". What part 4 left is in `docs/handoffs/log/START-TERMINAL-1.md`.

## Global Constraints

- Steps are **Machine, Code, Skills, Agent**, in that order. A step a start does not have is not shown.
- "Waiting for its turn to make a microVM." is said by every pipeline that waits for one. The page does not say whose turn is next.
- "Waiting for a microVM place: this machine holds no more. This starts when one is free." stays as it is, and so do the crew queue's sentences.
- reet makes one microVM at a time for every outcome, and works through one pipeline of an outcome at a time. Neither changes.
- No percentages and no estimates. Nothing new in browser storage.
- Each change of step is announced once to a screen reader; the clock is not.
- At 390 px the step names are dropped and sentences wrap. With reduced motion the bars stand still.
- UI: British spelling, plain words, no em dashes; tokens of `web/src/app.css` only; marks ✓ ! ✕ · …; 44 px touch targets on coarse pointers; light and dark, 390 px and desktop.
- `web/src/lib/api.ts` has no import but `./inflight`: a type from elsewhere is written `import('./terminal/api').StartStep` in place.
- In `GafferOutcome.svelte` and `PipelineDetail.svelte`, write `>` in a selector where the parent is direct.
- Never skip, retry or lengthen a test to get green. Never name a product reet was compared with.
- The pull request adds `docs/handoffs/log/FACTORY-START-1.md` and one fragment in `changelog.d/`.

## Review Focus

1. **Stop starting sessions** is pressed while a microVM is being made: no agent starts, and the press is not refused because a step was saved since the page last read. (Tasks 1 and 2)
2. reet restarts during a clone: the pipeline goes on, there is never a second microVM, and no step shows a time that nobody measured. (Task 1)
3. The clone fails, and Try again is pressed: the step that failed is marked with its reason, and the next try begins with fresh steps. (Tasks 1 and 4)
4. A pipeline has no steps to show, because it works on the machine itself or was started before this version: it shows its sentence, with no empty bar. (Tasks 3 and 4)
5. Start is pressed while the page is narrowed to another project, or after some images could not be uploaded: the outcome opens all the same, and the page says which images. (Task 5)

## Decisions

- **After Start the Factory opens on the outcome's first pipeline**, for an own plan, a template, and pipelines added to an outcome. The results page that has been there since 24 December stays where something on it is needed: the prompt to copy when an agent controls the outcome over MCP, and what a pasted work order did, line by line. (Picked by the owner, 25 December 2026.) Its list of attached images goes with it for the others; Confirm shows them before Start.
- **A pipeline whose microVM is being made is "Starting".** Its saved state is still `waiting`, so today it says "Waiting its turn", also while it clones.
- **Saving a step does not raise the outcome's revision.** The page's buttons send the revision they saw, and a step changes nothing that a person decides on. Without this, four more writes in the first minute would refuse presses that are taken today.
- **Stop starting sessions starts nothing more, also while a microVM is made.** Today its agent is started once the microVM is there (seen in a test, 25 December). What the making came to stays on the record, so Try again uses the microVM that is there, and makes another where there is none or it has gone.
- **The band is `StartSteps`, laid out in columns** where there is room for four, and in its rows where there is not. The list's bar is a small component of its own.
- **Only pipelines in microVMs have steps.** One on the machine starts in a few seconds, and nothing reports its stages. It has the band with its sentence and prompt.
- **What the agent will be told first** is the pipeline's own brief, as approved. The whole of it opens on demand, with a line that says what reet adds.
- **No clock in the chip**, which the drawing had: each step has its own beside it.
- **The page reads every two seconds while something is starting**, every five otherwise, as now.
- **A failed start keeps its band** in Waiting for you, with its step marked. Where only the agent did not start, it says that the microVM is kept, as it is until the pipeline is put away. A stopped start has no band.
- **Home** calls such a pipeline Starting, and is otherwise as it is.

### What the page says

| Where | Words |
| --- | --- |
| Chip | Starting |
| List, under the title | the step's sentence · its clock |
| Band, heading | Getting ready for {stage}. Failed: {stage} did not start |
| Band, beside it, if there are later stages | Later stages reuse this microVM |
| Under the steps | The controller carries on if you close this page. [Stop starting sessions] |
| Under failed ones, the microVM ready | {vm} is kept with its code, and Try again uses it. |
| Brief, heading | What {agent} will be told first |
| Brief, its button | Read the whole brief / Show less |
| Under the whole brief | reet adds what the {stage} stage covers and when to stop. |

The steps' own sentences are those of `stepText`: "vm-42e0 is running on workshop", "Cloning eyupio/billing from GitHub…", "Fetching your skills…", "Starting Claude Code…".

## File Structure

| File | What it is for |
| --- | --- |
| `internal/store/store_gaffer_outcomes.go` | `StartStep`; the VM record's `Repo` and `Steps`; saving steps without a new revision; ending the last step with the pipeline |
| `internal/api/start_steps.go`, `session_starts.go` | `startStep` is `store.StartStep`; the marks of a clone that is done, in one place |
| `internal/api/gaffer_pipeline_vms.go` | `Make` says how far it is |
| `internal/gaffer/outcome_vm.go` | Keeps what `Make` says; the turn's sentence; a stop |
| `web/src/lib/terminal/serverClock.svelte.ts` (new) | The server's clock, moved out of `StartSteps` |
| `web/src/lib/factory/pipelineStart.ts` (new) | A pipeline's record as the start that the step components take |
| `web/src/lib/factory/StartLine.svelte` (new) | The four-part bar and the sentence, in the list |
| `web/src/lib/factory/PipelineStart.svelte` (new) | The band and the brief |
| `web/src/lib/factory/{factoryList.ts,WaitingItem.svelte,PipelineDetail.svelte,Factory.svelte}` | The `starting` kind, where the two are shown, opening on a new outcome |
| `web/src/lib/GafferOutcome.svelte` | Hands a started outcome to the page |

---

### Task 1: The pipeline's record keeps its steps

**Files:** Modify `internal/store/store_gaffer_outcomes.go`, `internal/api/{start_steps.go,session_starts.go,gaffer_pipeline_vms.go}`, `internal/gaffer/outcome_vm.go`. Test `internal/store/store_gaffer_outcomes_test.go`, `internal/gaffer/outcome_vm_test.go`, `internal/api/vm_clone_test.go`, and the callers of `Make` in `internal/gaffer/outcome_queue_test.go` and `internal/api/vm_lifecycle_test.go`.

**Interfaces:**
- Produces in `store`:

```go
// StartStep is one step of a start, a session's or a pipeline's. (The fields and JSON of api's startStep, unchanged.)
type StartStep struct { Name, State, Stage string; Began, Ended int64 }

type GafferPipelineVM struct {
	// … as it is, and:
	Repo  string      `json:"repo,omitempty"`  // owner/name of what it clones
	Steps []StartStep `json:"steps,omitempty"` // Machine, Code, Skills, Agent
}

// SaveGafferVMStepsFor saves how far a pipeline's microVM is, only while its outcome is starting, the pipeline "waiting" or
// "starting" and the VM "waiting" or "preparing". It leaves the revision alone.
func (s *Store) SaveGafferVMStepsFor(uid int64, id, key string, vm GafferPipelineVM) error

// settleSteps ends the step a pipeline's start was at once the start is over, and begins it again on another try.
func (row *GafferOutcomeSession) settleSteps(stopped bool, at int64)
```

- Produces in `api`: `type startStep = store.StartStep`; `func (j cloneJob) doneMarks() []stageMark` ("cloned", "noskills" if it went without them, "ready", all at `j.ended`), used by `runSessionStart` too.
- Produces in `gaffer`: `Make(ctx, uid, host, projectID, resume string, progress func(store.GafferPipelineVM)) (store.GafferPipelineVM, error)`. `progress` gets Host, Name once known, Repo and Steps at every change. With an error, the VM it returns has the steps with the one that failed.

`settleSteps` acts on the first step that is not `done` or `skipped`, and is called for each pipeline in `updateGafferOutcomeFor`, where `Place` is settled:

| The pipeline | That step |
| --- | --- |
| has a session | `done`, ended `at` |
| `failed` or `unfollowed`, no session | `failed`, ended `at` if it has no end yet |
| `cancelled`, or its outcome is stopped | `stopped`, ended `at` |
| `waiting` again after `failed` or `stopped`, its VM `ready` | `waiting`, no times |
| `starting`, its VM `ready`, that step `waiting` | `running`, began `at` |
| first stage, no session, `waiting` or `starting`, its VM `ready`, every step over | Agent is `waiting` again, no times |
| put back in line (`place` is `waiting`) while a step is at work | as in the rows for `failed` or `stopped`: nothing is at work on it |
| `waiting` or `starting` again after `failed` or `stopped`, its VM not ready | all steps go; a VM that was `preparing` is `waiting`, with its name |

A step that is `running` already keeps its beginning. The VM's `State` gains `waiting`: it is to be made, or taken up by its name, and nothing is at work on it. The first `progress` comes as `Make` begins, with Machine running.

- [ ] **Step 1: Write the failing tests**

Store: one case for each row of the table; and `SaveGafferVMStepsFor` changes the steps and not `Revision`, and saves nothing for a stopped outcome or a VM that is `ready`.

`vm_clone_test.go`, `TestAPipelineVMSaysHowFarItIs`, with the file's `vmCloneFixture`:

```go
// The last progress, and the VM that came back:
want := "machine done, code done, skills done, agent running"
// Every step but the last has both of its times, and each begins when the one before it ended.
// vm.Repo == "acme/site"
```

`TestAPipelineVMThatFailsSaysWhere`: the clone refuses; the returned steps are `machine done, code failed, skills waiting, agent waiting`. `TestAPipelineVMTakenUpAgainHasNoMadeUpTimes`: resumed after its clone was done, the first three are `done` with no times, and the agent's is running from now.

`outcome_vm_test.go`: `vmsFake.Make` tells two steps. The record has them, with the VM's name, while `Make` is held; the revision is the same before and after the second; and once the session is there, every step is `done`. A failed `Make` leaves the failed step and `State: "failed"`; Try again replaces the steps. `TestARestartWhilePreparingMakesNoSecondVM` passes as it is but for the signature.

- [ ] **Step 2: Run them and see them fail**

`go test ./internal/store -run GafferVMSteps`, `go test ./internal/gaffer -run VM`, `go test ./internal/api -run PipelineVM`: they do not compile until the types are there; then they fail on the steps.

- [ ] **Step 3: Implement**

`Make` keeps the time it began and calls `startSteps(startShape{Code: true, Clone: true, Skills: true}, …)` in the callback of `awaitClone`. In `prepareVM`, a progress with a name that is not on the record yet goes through `outcomeStep` as the name does now, and any other through `SaveGafferVMStepsFor`: the name must never be lost, a step may be. A name is recorded after a stop too.

- [ ] **Step 4: Run them and see them pass**, with `-race`, and the packages' start and pipeline tests: `go test -race ./internal/gaffer -run 'VM|Pipeline|Outcome'`, `go test -race ./internal/api -run 'Start|VM|Pipeline'`
- [ ] **Step 5: Commit** "Keep the steps of a pipeline's microVM on its record"

---

### Task 2: Its turn, and a stop

**Files:** Modify `internal/gaffer/{outcome_vm.go,outcome_runs.go,outcome_after.go,outcome_queue.go,outcome_manage.go}`. Test `internal/gaffer/outcome_vm_test.go`.

**Interfaces:**
- Produces: `func turnNote(inVM bool) string`: "Waiting for its turn to make a microVM." or "Waiting its turn.". It replaces the literal in its three places. `outcomePieces` does not know yet whether a plan runs in microVMs, so the two callers that save its pieces set the note once they do: `planOutcome`, after `VMIfRoom`, and `addPipelinesOnce`.

- [ ] **Step 1: Write the failing tests**

With a fake whose `Make` waits until it is let go:

- `TestAPipelineSaysItWaitsForItsTurnToMakeAMicroVM`: while outcome one makes its first microVM, its second pipeline and the first of outcome two both have the sentence. Let go, both get a microVM. In an outcome on the machine the note is still "Waiting its turn.".
- `TestStoppingWhileAMicroVMIsMadeStartsNothing`: `StopOutcome`, then let go. `r.starter.asked()` is empty; the view says `cancelled`, "Not started: this outcome was stopped first."; the record has the microVM's name; and Try again calls `Make` with it as `resume`. In a second run Try again is pressed before `Make` is let go: `Make` is called once, and one agent starts.
- `TestAStopJustBeforeTheLaunchStartsNothing`: the outcome is stopped after its microVM is ready and before the launch is written. Nothing is asked for.
- `TestAStoppedOutcomeMakesNoMicroVMWhenItsTurnComes`: outcome two is stopped while it waits. `Make` is called once.

- [ ] **Step 2: Run them and see them fail** (`go test ./internal/gaffer -run 'Turn|Stopp'`): the first on the note, the second with one launch asked for.
- [ ] **Step 3: Implement**

In `prepareVM`, `TryLock` first, and only where that fails write the note and then `Lock`. `retryPipeline` says the sentence too, for a pipeline that needs a microVM made. That write puts a VM left `preparing` by a restart back to `waiting`, with its name and no steps. It is left out where the pipeline says it already, or says that it waits for a microVM place, which is still true. After a stop (`o.State == "stopped"`) `prepareVM` writes nothing of the pipeline; the caller then ends as it does for any stop. What `Make` came to, and its name before that, is still recorded on the VM alone, `ready` or `failed`: Try again then uses the one that is there, and waits for a place where there is none. The write before a launch is sent (`outcome_runs.go`, "Starting the session…" with the request in flight) follows the same rule, for a stop between the two, unless a launch was sent already and not answered: that one is taken up. The rule does not go into `setOutcomeSession`: there it would lose a launch that was sent and not answered.

- [ ] **Step 4: Run them and see them pass**, with `-race` and the whole package
- [ ] **Step 5: Commit** "Start nothing once an outcome is stopped while its microVM is made"

---

### Task 3: Each pipeline in the list shows its step

**Files:** Create `web/src/lib/terminal/serverClock.svelte.ts`, `web/src/lib/factory/{pipelineStart.ts,StartLine.svelte,pipelineStart.test.mjs}`. Modify `web/src/lib/api.ts`, `terminal/StartSteps.svelte`, `factory/{factoryList.ts,WaitingItem.svelte,Factory.svelte}`. Test `factoryList.test.mjs`; suites `gaffer-factory`, `factory-pieces`, `start-page`, `home-waiting`.

**Interfaces:**
- Consumes: `vm.steps`, `vm.repo` of task 1; `readAt` of `Factory.svelte`, the server's clock that comes with the goals in the same read; `stepText`, `stepTime`, `SessionStart`.
- Produces:

```ts
// serverClock.svelte.ts: `read` is the server's time in the newest answer. Never goes back, as in StartSteps now.
export function serverClock(read: () => number, over: () => boolean): { readonly now: number }

// pipelineStart.ts: undefined where there is nothing to draw.
export function pipelineStart(record: GafferOutcome, piece: GafferOutcomeSession, now: number, host?: string): SessionStart | undefined
```

- `ItemKind` gains `'starting'`: section `working`, chip "Starting".
- `WaitingItem` takes `start?: SessionStart` (`PipelineDetail` does in task 4); `Factory.svelte` makes them once, `starts: Map<string, SessionStart>` by item id.
- `StartLine` props: `start: SessionStart`.

- [ ] **Step 1: Write the failing unit tests**

`factoryList.test.mjs`: at its first stage and with no session, a pipeline is `starting` when its state is `starting`, or `waiting` with a VM that is `preparing` or has a step that is `running`. It is `queued` when it waits otherwise: with no VM, or with one that is `waiting`, `failed` or `ready` and no step at work. At a later stage, or once it has its session, it is what it is now.

`pipelineStart.test.mjs`: with steps, no session and state `waiting`, `starting` or `failed`, it gives `where: 'vm'`, `from: 'github'`, the VM's name as its host, `repo`, the first stage's agent (or the outcome's), `now`, and `state` `starting` or `failed` with the VM's note, or else the pipeline's, as its sentence. `stepText` of it gives "Cloning eyupio/billing from GitHub…". Undefined: no steps, a session, a later stage, `cancelled`, failed with an `unsureRequest`, or waiting without being `starting` by the list's rule. Without a host it says "its machine".

- [ ] **Step 2: Write the failing browser checks** in `gaffer-factory`, for an outcome of four: one working, one cloning since 27 s with its machine done in 21, one queued for its turn, one starting on the machine with no steps.

  - The second has the chip "Starting", four parts (`done`, `running`, `waiting`, `waiting`) and "Cloning eyupio/billing from GitHub… · 0:27", which counts on between reads and says the same with the computer's clock an hour wrong.
  - The third shows its sentence and no bar; the fourth its note and no bar.
  - The page counts all four as working, as it does today. The list is read again within 2.5 s while one is starting, and not sooner than 5 s once none is.
  - 390 px, light and dark: no sideways scroll, the sentence wraps. Reduced motion: no animation runs.

- [ ] **Step 3: Run them and see them fail**
- [ ] **Step 4: Implement**

In all three layouts of `WaitingItem`, `StartLine` stands in place of the stages of a `starting` item. A failed one keeps its stages: its reason is there already. Compact has it inside its opener, so that all of the card opens the detail, and the opener's name gains the sentence without its clock; a queued or starting item with no steps shows `item.why` there, unless it only repeats the chip, as "Waiting its turn." does. The bar is `aria-hidden`, and its running part moves as `StartSteps`' does. `Factory` takes its timer's guarded read into a function that a second timer of two seconds uses while an item is `starting`. Machine names come from the machines that `loadRail` reads.

- [ ] **Step 5: Run them and see them pass**, with the other suites named above
- [ ] **Step 6: Commit** "Show the step a starting pipeline is at"

---

### Task 4: The selected pipeline is getting ready

**Files:** Create `web/src/lib/factory/PipelineStart.svelte`. Modify `terminal/StartSteps.svelte`, `factory/PipelineDetail.svelte`, `factory/Factory.svelte`. Test `gaffer-factory`, `start-page`, `factory-delivery`.

**Interfaces:**
- Consumes: `start` of task 3; `DetailActions.stop(record)`.
- Produces: `StartSteps` gains `columns?: boolean`, used with `alone`. It draws no buttons without `onact`.
- `PipelineStart` props: `piece: GafferOutcomeSession`, `stage: string`, `agent: string`, `later: boolean`, `start?: SessionStart`, `note: string`, `failed: boolean`, `busy: boolean`, `onstop?: () => void`.

- [ ] **Step 1: Write the failing browser checks** in `gaffer-factory`

  - 1440 px, the cloning pipeline: a region named "Getting ready for Code" directly under the stages; four columns on one line, each with its name, bar, sentence and time ("21 s", "0:27"); "Later stages reuse this microVM", which a pipeline of one stage does not have; and the note is not said a second time.
  - "What Claude Code will be told first" has the brief in at most three lines. **Read the whole brief** shows all of it, its line breaks kept, and the line about what reet adds; a brief that fits has no button. A read of the page while it is open leaves it open.
  - **Stop starting sessions** in the band posts one stop and says what it says today. A stop that is answered 409 keeps the band, and says why.
  - The step changes from Code to Skills: `role="status"` has the new sentence once, and has not changed while the clock ran.
  - A failed clone: "Code did not start" in Waiting for you, its Code step marked ! with the reason, and Try again where it is today. Tried again, the band begins at Machine. One whose agent did not start: its Agent step is marked !, and "vm-42e0 is kept with its code, and Try again uses it." is under the steps; tried again, only the Agent step runs.
  - On the machine: the band has its sentence and the brief, and no steps.
  - Once the session is there the band is gone, and the focus, if it was in it, is on the pipeline's title.
  - 390 px: one step under the other, the names not shown but read out, targets at least 44 px, no sideways scroll. Light and dark: text at 4.5 to 1.

  In `start-page`: `StartSteps` without `columns` has the boxes it has now.

- [ ] **Step 2: Run them and see them fail**
- [ ] **Step 3: Implement**

`columns` is CSS only: a container of at least 600 px has a grid of four, with the bar under the mark and name, and the sentence under the bar. A step that is done has a full bar in `--good`, one to come an empty one. Under 600 px it is the rows that are there. `PipelineDetail` draws `PipelineStart` when the item is `starting` or has a `start`, in place of its "Nothing is needed from you." line; for a failed one it comes after what waits. The menu keeps its Stop.

- [ ] **Step 4: Run them and see them pass**, with `start-page` and `terminal-start`; look at both themes, both widths, and beside the approved drawing
- [ ] **Step 5: Commit** "Show what a pipeline needs before its first stage"

---

### Task 5: Start opens the Factory on the outcome

**Files:** Modify `web/src/lib/GafferOutcome.svelte`, `web/src/lib/factory/Factory.svelte`. Test `gaffer-outcome`, `factory-templates`, `work-order`, `pathways-choice`, `factory-delivery`, `gaffer-factory`, `factory-controller`.

**Interfaces:**
- Produces: `GafferOutcome` gains `onopen: (record: GafferOutcome, key: string, problem: string) => void`. It calls it, in place of its results step, from `approve()` without a controlling agent, from `startFromTemplate()`, and from adding pipelines with no Tell or Send back ticked. `key` is the first pipeline that the person added, found by its title. `problem` is the sentence about images that were not uploaded, or empty.
- Produces in `Factory.svelte`: `openStarted(record: Outcome, key: string, problem: string)`.

- [ ] **Step 1: Change the suites and see them fail**

  - `gaffer-outcome`: after **Approve and start** the form is gone, the address is `/factory?pipeline=<id>.a`, "Export API" is selected with the focus on its title, and its item is in the list before the next read answers. Then the first pipeline is followed, the second fails and is in Waiting for you, the third is not followed, each with the sentences that the results step has now. A reload shows the same.
  - Back goes to the page from before the form (the Factory, or Home for one that began there), and does not open the form again. A new form is empty.
  - One of eight images fails: "outcome-2.png could not be uploaded; the other 7 images were attached." is on the page as an alert.
  - The page was narrowed to another project: it is now on the outcome's, and shows it.
  - 390 px: the detail is open, and ‹ Factory goes to the list.
  - `factory-templates`: **Start template** does the same. `work-order`: adding only pipelines opens the first new one; a ticked Tell keeps the results, and its button brings the focus back to **Paste a work order**. `gaffer-outcome` or `work-order`, whichever starts one with a controlling agent: the results step is as it is, with its prompt.
  - A lost answer or a refusal keeps the form and what was written in it, as now.

- [ ] **Step 2: Implement**

`openStarted` closes the form without going back in the history, puts the outcome in `records` at once, clears a scope that would hide it or moves it to the outcome's project, replaces the address (`outcome`, `project` and `review` go, `pipeline` comes, `fromHome` and `outcomeTemplate` leave the state), selects it, says `problem` as a failed notice, and then reads the page. On a narrow screen `pushed` is true where the form had an entry of its own over the list, so that ‹ Factory goes back to it, and else as it was: false for a form that began on Home.

- [ ] **Step 3: Run the seven suites and see them pass**
- [ ] **Step 4: Commit** "Open the Factory on an outcome that was just started"

---

### Task 6: Notes, everything together, a real run

**Files:** Create `docs/handoffs/log/FACTORY-START-1.md`, `changelog.d/factory-outcome-start.md`. Modify `docs/factory.md` (after "Nothing starts until you approve", "Pipelines at once on a machine", the entries for Try again and Stop starting sessions), `docs/gaffer-ai.md` (what follows Approve and start), `docs/ui-verification.md` (the results screens), `docs/reet-microvms.md` (a pipeline's microVM).

- [ ] **Step 1: Write the pages and notes.** The handoff entry says that part 5 is the last of the design, what of the design is still open, and what was not checked.
- [ ] **Step 2: Run everything:** `npm run test`, `svelte-check`, `npm run build`; on one build the suites of tasks 3 to 5 with `home`, `home-waiting`, `gaffer-floor`, `gaffer-stops`, `factory-decision` and `terminal-start`; `gofmt`, `go vet`, and `internal/store`, `internal/gaffer` and the start tests of `internal/api` with `-race`.
- [ ] **Step 3: A real run** of the server with one enrolled machine: an outcome of two on the machine itself, a reload while it starts, and a stop. The microVM's part with the machine's answers made by the test host: two pipelines, a stop during the clone, and a restart of reet during it. Light, dark, 390 px, desktop, reduced motion.
- [ ] **Step 4: Review the whole branch, open the pull request as a draft, and drive it to green.**

Left for a person with a machine that has microVMs: one outcome of two pipelines, with the page closed during each clone.
