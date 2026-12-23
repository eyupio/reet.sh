# Server Start (Part 2) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The server can carry everything the browser's Start an agent and Start a terminal carry today, say which step it
is at, and be stopped, answered, tried again and dismissed. No page uses it yet: that is part 3.

**Architecture:** The start in `session_starts.go` is widened, not joined by a second one. What the create route does
after decoding becomes one function that the route and the start both call. A held start keeps an append-only list of
stages with times, and a pure function turns them into steps when somebody asks. Pages read it; nothing is pushed.

**Tech Stack:** Go standard library, the existing broker, clone jobs and store. No migration, no `REET_*` setting, no
terminal protocol change, no new dependency.

**Spec:** `docs/superpowers/specs/2026-12-23-starting-a-session-design.md`, part 2 of its "Order of work".

## Global Constraints

- No visible change: nothing in `web/src` changes, and the answers of `POST /terminal/sessions`, the clone route, MCP's
  `reet_start_agent_session`, Gaffer's tool and `reet agent session start` stay as they are, byte for byte.
- "Only the signed-in browser route may carry YOLO or trust. MCP, Gaffer and the machine command keep asking, whatever
  they send." Their starts can be read and stopped; they never pause.
- The same request id always answers the same start and never makes a second VM.
- Prompts, messages and images reach no database row, audit event or backup before the session itself is created.
- "It has failed if … a step reports something that the server does not know": a time that is not known is left out.
- British spelling, plain words, no em dashes in sentences a person reads. The server names steps; the browser words them.
- A test that needs a store uses the existing fixtures. No test is skipped, retried or given a longer timeout.

## Review Focus

1. The machine starts the agent and its reply is lost, then the person presses Try again: there is still one agent (Task 6).
2. An answer to a pause is sent twice, or from two tabs: the second never answers the next question (Task 5).
3. Stop during Skills when a session was opened in that VM meanwhile: the VM and that session stay (Task 4).
4. The same start is posted twice at the same moment: one VM, one start, both told the same (Task 3).
5. A message is sent in the instant the agent starts: it is delivered once, or refused with the session's address (Task 8).

## Decisions

- **The notification moves to part 3.** It links to the page part 3 builds, and its row in the settings would be a visible
  change. The spec's own list for part 2 does not name it.
- **Refused at the press, or failed later.** What can be known without asking a machine is refused by the POST, with the
  words and code the create and clone routes use, and nothing is held. What a machine says later is a failed start with
  those same words and codes.
- **A failed VM start keeps its VM** once the code is in it, for Try again; the ordinary clean-up removes it as now.
- **The Machine step of a machine that is there** is done at once and carries no time. A VM shut down with its disk kept is
  not there yet: it runs until the machine's first stage.
- Routes are under `/api/v2/terminal/starts`, behind `s.terminal`; reading, reading an image and dismissing use
  `terminalAccess(…, true)`, as archiving does.

| Route | Answers |
|---|---|
| `POST …/starts` | 202 with the view; 200 when that id is already held |
| `GET …/starts/{id}` | 200 with the view, prompt and choices included; 404 `start_not_held` |
| `POST …/{id}/stop` | 200 view; 409 `start_too_late`, `start_ended` |
| `POST …/{id}/answer` `{"pause":"skills"\|"yolo"}` | 200 view; 409 `pause_over` |
| `POST …/{id}/retry` `{"requestId", "from"?}` | 202 view of the new start; 409 `retry_unavailable`, `images_gone` |
| `POST …/{id}/dismiss` | 204, also when it is not held; 409 `start_running` |
| `POST …/{id}/messages` `{"id", "text"}` | 200 view; 409 `chat_only`, `start_ended`, `messages_full` |
| `PUT`, `GET …/{id}/images/{n}` | 204; the image |

## Files

| File in `internal/api` | Holds |
|---|---|
| `terminal_create.go` (new) | the create body, resolving it, creating from it, reading a refusal back as data |
| `start_steps.go` (new) | stages to steps, pure |
| `session_starts.go` | the registry, planning and running a start |
| `start_routes.go` (new) | routes and the view |
| `start_end.go` (new) | stop, pauses, answers, try again, dismiss |
| `start_images.go` (new) | the images' files and limits |

---

### Task 1: One function creates a session

**Files:**
- Create: `internal/api/terminal_create.go`; Test: `internal/api/terminal_create_test.go`
- Modify: `internal/api/terminal.go` (`terminalCreate`, `terminalCreateWith`), `internal/api/gaffer_outcomes.go` (its `refusal` closure), `internal/terminalbroker/broker.go`; Test: `internal/terminalbroker/create_check_test.go`

**Interfaces, produces:**

```go
// The create route's body, moved as it is, with its json tags. images joins the prompt after the title is settled.
type terminalLaunch struct { /* agentId … with */ ; images []string }

func (s *server) resolveLaunch(uid int64, in terminalLaunch) (terminalproto.Create, error)          // asks no machine
func (s *server) createFromLaunch(ctx context.Context, uid int64, in terminalLaunch) (store.TerminalSession, error)

type createFailure struct{ Code, Field, Sentence, Detail string }
func (s *server) createFailureOf(err error, uid int64, agent, tool string) createFailure

// terminalbroker
func (b *Broker) CheckLaunch(in terminalproto.Create) error                                          // needs no machine
func (b *Broker) CheckCreate(uid int64, agent, request string, in terminalproto.Create) error        // reserves nothing
```

- `*projectRefusal` gains `Error()`, and `terminalCreateError` writes one it is given. That is how the handler's own
  refusals (desk pane, linked projects, `vm_not_started`, a `startBlock`) become errors without a second mapping.
- `createFailureOf` runs `terminalCreateError` on the existing `replyCapture` and reads the body back, so its words cannot
  drift from the route's. Gaffer's closure uses it.
- `CheckLaunch` is the four checks at the top of `CreateSessionReserved`, then the account's YOLO setting and
  `ToolTakesYolo`. `CheckCreate` is every check there before the reservation. `CreateSessionReserved` calls the same code
  and still answers a recorded request from its reservation first. Images use `gaffer.OutcomePromptImages`; over
  `MaxPromptBytes` with them is `prompt_too_long`, field `prompt`, with the form's sentence.

- [ ] **Step 1: Pin today's answers first.** `TestTheCreateRouteKeepsItsRefusals`: status and whole body, as literals, for an invalid desk pane, an unknown project, a linked project on another machine, five linked projects, a destroyed VM, YOLO switched off, an agent not installed, an offline machine. Run it on the unchanged code: PASS. Commit it alone.
- [ ] **Step 2: Failing tests.** `TestAFailureReadsAsTheCreateRouteSaysIt`: for each error in `terminalCreateError`, the trust and chat-unavailable ones included, code, field, sentence and detail equal the route's body. `TestCheckCreateRefusesWhatCreateRefuses`: the same error as `CreateSession` for YOLO refused, agent missing, worktree unsupported and offline, and `TerminalOperationFor` finds nothing.
- [ ] **Step 3:** `go test ./internal/api ./internal/terminalbroker -run 'CreateRoute|AFailureReads|CheckCreate' -count=1`: the new ones FAIL to build.
- [ ] **Step 4: Implement.** `terminalCreate` keeps decoding, calling and `writeJSON`.
- [ ] **Step 5:** `go test ./internal/api ./internal/terminalbroker -race -count=1`: PASS, Step 1's test unchanged.
- [ ] **Step 6: Commit** "Give the create route and the server's start one way to create a session".

### Task 2: Steps

**Files:**
- Create: `internal/api/start_steps.go`; Test: `internal/api/start_steps_test.go`
- Modify: `internal/api/folder_projects_github.go` (`repoClones.stage` also appends to `cloneJob.marks`, by the jobs' clock)

**Interfaces, produces:**

```go
type stageMark struct { Stage string; At time.Time }
type startShape struct { VM, Code, Clone, Skills, Shell bool } // makes a VM; has a Code step; a clone or copy fills it; …
type startStep struct {
	Name  string `json:"name"`            // machine, code, skills, agent, shell
	State string `json:"state"`           // waiting, running, paused, done, skipped, failed, stopped
	Stage string `json:"stage,omitempty"` // the newest stage of a step that is not done
	Began int64  `json:"began,omitempty"` // Unix ms
	Ended int64  `json:"ended,omitempty"`
}
func startSteps(shape startShape, began time.Time, marks []stageMark, state string, ended time.Time) []startStep
```

Stages are the clone's (`vm`, `connect`, `clone`, `skills`), the machine's (`resolving`, `worktree`, `starting`,
`confirming`) and three of the server's own: `there` (the machine is ready), `cloned` (the code is in place) and `noskills`
(carried on without them). Rules:

- `vm`, `connect` are Machine; `clone` is Code; `resolving`, `worktree` are Code unless a clone filled it, then the last
  step's; `starting`, `confirming` are the last step's. `there`, `cloned` and `noskills` begin the step after theirs.
- Steps only go forward: a mark for an earlier step changes nothing. A step begins at its first mark and ends at the first
  mark of a later one. The first begins at `began`; the one it is at takes `state`.
- When the start is `started` before a mark reached the last step, the step it was at and those after it are done, with no
  times. A step that began and ended at the same instant carries none.

- [ ] **Step 1: Failing test** `TestStartSteps`, a table in seconds, printed as below:

| Shape, marks, end | Steps |
|---|---|
| VM agent with skills: vm 0, connect 9, clone 14, cloned 41, skills 41, resolving 45, starting 46, started 52 | machine done 0-14, code done 14-41, skills done 41-45, agent done 45-52 |
| the same, still at clone | machine done 0-14, code running 14- (clone), skills waiting, agent waiting |
| the same, failed 30 | code failed 14-30 (clone), the rest waiting |
| paused at skills | skills paused 41-, agent waiting |
| skills 41, noskills 95, starting 96 | skills skipped 41-95, agent running 95- (starting) |
| on the machine: there 0, worktree 1, starting 3, started 5 | machine done, code done 0-3, agent done 3-5 |
| on the machine, no stages: there 0, started 5 | machine done, code done, agent done |
| starting 3 then worktree 4 | agent running 3- (starting) |
| empty VM, shell: vm 0, cloned 14, starting 14, started 16 | machine done 0-14, shell done 14-16 |
| stopped 20 while making the VM | machine stopped 0-20 (vm), the rest waiting |

- [ ] **Step 2:** `go test ./internal/api -run TestStartSteps -count=1`: FAIL.
- [ ] **Step 3: Implement both.**
- [ ] **Step 4:** the same, and `-run 'Clone|PipelineVM'`: PASS.
- [ ] **Step 5: Commit** "Turn a start's stages into steps with times".

### Task 3: Start, read, list

**Files:**
- Modify: `internal/api/session_starts.go`, `internal/api/folder_projects_github.go`, `internal/api/terminal.go` (routes; `terminalSessions`)
- Create: `internal/api/start_routes.go`; Test: `internal/api/start_routes_test.go`

**Interfaces:**
- Consumes: Tasks 1 and 2, `Broker.LaunchProgress`, `ReserveSessionStartFor`.
- Produces:

```go
type cloneAsk struct { Host, Repo, Name, Like, From string; Temporary, VM, Empty bool } // the clone route's body
func (s *server) checkClone(uid int64, in cloneAsk) (cloneJob, *projectRefusal)          // every check it makes today

// sessionStartInput gains, read only when By is "browser":
Launch terminalLaunch; Empty bool; Images int

func (s *server) startFromBrowser(uid int64, in sessionStartInput) (view startView, fresh bool, err error)
func (s *server) startViewOf(h *heldStart, whole bool) startView // whole adds launch, images, messages

type startView struct { // json in camelCase
	RequestID, State, By, Title, Tool, Where, From, Repo string; Structured bool
	Machine startMachine; VM *startMachine; ProjectID string // {agentId, host}; the VM and the project once there
	Steps []startStep; Pause *startPause                      // {kind, sentence, until}
	Code, Field, Sentence, Detail string
	CanStop, CanRetry, CanCopy, Uncertain, VMRemade bool
	Session *startSession                                     // {id, agentId, title}
	CreatedAt, Now int64
	Launch *terminalLaunch; Images []startImage; Messages []startMessage
}
```

`Pause`, `CanRetry`, `CanCopy`, `Uncertain`, `VMRemade`, `Images` and `Messages` are filled by Tasks 5 to 8.

Decisions:
- The body is `terminalLaunch`'s fields plus `where` (`vm` or `machine`, required), `from`, `repo`, `empty`, `images`. With
  a clone or a VM, folder, project and worktree come from what the clone made; `resume`, `resumeAcp` and `with` are refused
  (422 `not_in_a_new_place`). `where: "machine"` may name one of the person's own VMs, as the create route takes.
- The POST runs `checkClone` for a VM or a repository, then `CheckLaunch`; for a machine that is there, `resolveLaunch` and
  `CheckCreate`, the latter not for a VM shut down with its disk kept, which the run wakes.
- `startAgentSession` and `startFromBrowser` share what follows planning: hold, reserve, start the clone, run. A browser
  start goes `createFromLaunch`; the others keep `createReviewedChat`, given no part of `Launch`.
- `heldStart` keeps the input, shape, marks, `phase` (`starting`, `paused`, `stopping`, `started`, `failed`, `stopped`), VM
  and project; `sessionStart` for the other callers is derived from it, `stopped` as `failed` with "This start was
  stopped.". The clone's and the machine's marks are copied in as they come, since both are forgotten sooner than a start.
- A session answered as lost or never started fails with the browser's sentence, "That machine didn't start the agent.
  Check its terminal settings on that machine and try again.".
- An ended start is held 24 hours when it failed, ten minutes otherwise, and at most 50 to an account, oldest dropped
  first. The five-minute worker sweeps too. Running, paused and stopping starts count towards the limit of 32.
- The listing answers `{sessions, starts}`: starts in `starting`, `paused`, `stopping` or `failed`, never `whole`.
- An id that was reserved and is no longer held: 409 `start_restarted`, "reet no longer holds this start. If its session
  began, it is under Sessions.".

- [ ] **Step 1: Failing tests.**
  - `TestABrowserStartOutlivesItsRequest`: the request's context is cancelled once it is answered; the start ends `started`, four steps done, one `Create` sent.
  - `TestTheSameStartTwiceAtOnceMakesOneVM`: two goroutines, one id: one `VMMake`, the same `requestId` and `createdAt`.
  - `TestABrowserStartCarriesWhatItsFormSent`: the `Create` sent for a TUI agent with YOLO in a VM, a chat with trust, provider and effort on the machine, one with linked projects, a plain shell in an empty VM (`Tool ""`, `Dir` `VMGuestHome`), and one in the person's own VM.
  - `TestABrowserStartIsRefusedAsTheRoutesRefuse`: status and body equal those of the create or clone route for the same ask (Task 1's cases, a locked host, a machine with VMs off, an unknown repository form); nothing held, no `VMMake`.
  - `TestOnlyTheBrowserCarriesYOLOOrTrust`: for `mcp`, `gaffer` and `machine` with both set in `Launch`, the `Create` has neither; a VM named by them is still refused.
  - `TestTheSessionListingCarriesStartsWithoutTheirPrompts`: raw JSON without the prompt; another account sees none and reads 404; a started one is not listed.
  - `TestAStartThatIsNotHeldSaysSo`: 404; after `forgetStarts`, the same POST is 409 `start_restarted` and nothing is sent.
  - `TestAFailedStartIsHeldForADay`: read at 23 h, gone at 25 h; a stopped one gone at 11 min; the 51st drops the oldest.
- [ ] **Step 2:** `go test ./internal/api -run 'BrowserStart|SameStart|OnlyTheBrowser|SessionListing|NotHeld|FailedStart' -count=1`: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4:** those, then `-run 'ServerStart|MCPStart|Gaffer|MachineStart|FromGitHub|VMClone' -race`: PASS. No existing test's expectation is edited; only `TestAnAccountHasAtMost32StartsStarting` may need `add`'s new argument.
- [ ] **Step 5: Commit** "Let the browser hand a whole start to the server and read its steps".

### Task 4: Stop

**Files:**
- Create: `internal/api/start_end.go`; Test: `internal/api/start_end_test.go`
- Modify: `folder_projects_github.go`, `folder_projects_vm.go`, `session_starts.go`

**Interfaces, produces:**

```go
func (c *repoClones) stop(id string)                      // ends a VM clone's waits and its clone call; never MakeVM, never a clone on the machine
func (r *sessionStarts) beginLaunch(key string) bool      // false when stopped; from true on, Stop is too late
func (s *server) stopStart(uid int64, id string) (startView, error)
func (s *server) endStartVM(uid int64, h *heldStart) string // the sentence when the VM stays, else ""
```

- Whether Stop is in time is decided under the registry's lock, with `beginLaunch` called just before either create.
- In a new VM up to Code the clone job removes it, by `vmLeft` as a failure does. From Skills on, `endStartVM` does: it
  holds `endingVM`, leaves the VM when any session was ever started on it or another start holds it, else `removeVM` and a
  `vm-destroy` event, `because` "its start was stopped".
- A clone on the machine: `stopped` at once, sentence "The clone of acme/site finishes on studio. reet removes it once it
  has been unused for a while.". A VM that could not be removed: `stopped`, with `vmLeft`'s sentence.

- [ ] **Step 1: Failing test** `TestStopAtEachStep`, with what the machine is asked after Stop: making the VM (held: `stopping`, then one `VMEnd`, no clone, no project), connecting (one `VMEnd`, no two-minute wait), cloning in the VM (the same), cloning on the machine (`stopped` at once; released, the project is saved as temporary; no `Create`), Skills (one `VMEnd`, project gone, no `Create`), Agent (409 `start_too_late`, the session starts). Also `TestStopTwiceIsOneStop`, `TestStopLeavesAVMSomebodyUses` (a session opened there during Skills: no `VMEnd`, session untouched, the sentence names the VM), `TestAStoppedMCPStartSaysSo`.
- [ ] **Step 2:** `go test ./internal/api -run 'Stop' -count=1`: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4:** the same with `-race -count=5`: PASS.
- [ ] **Step 5: Commit** "Stop a start, and remove the microVM it made".

### Task 5: Pauses

**Files:**
- Modify: `start_end.go`, `session_starts.go`, `folder_projects_temporary.go`; Test: `internal/api/start_pause_test.go`

**Interfaces, produces:**

```go
var startPauseWait = 2 * time.Hour
type startPause struct { Kind string; Sentence string; Until int64 } // skills, yolo
func (s *server) answerStart(uid int64, id, pause string) (startView, error)
func (r *sessionStarts) holdsVM(uid int64, agent string) bool // starting, paused or stopping on it
```

- Browser starts of an agent in a VM only, a VM the start names included. Skills first, when the VM follows the library and
  has reported none: "Its skills had not arrived.". Only a VM the start made is waited for before asking. Then YOLO, when `CheckCreate` says
  `ErrYoloNotAllowed` or `ErrYoloRefused`, with that refusal's sentence; the answer clears YOLO and creates under the start's
  id plus `-asking`, as `-no-effort` does for the other callers, so it can never meet the first create's record.
- `temporaryInUse` and `vmInUse` count `holdsVM`.
- Unanswered: failed, code `pause_expired`, "Nobody answered within two hours, so nothing was started.".
- An agent the VM lacks is `tool_not_installed`, "The microVM is ready, but it has no Codex.", and the VM stays.

- [ ] **Step 1: Failing tests.** `TestAVMWithoutItsSkillsWaitsForAnAnswer` (no `Create` until answered, Skills `skipped`); `TestYOLOAVMWillNotTakeWaitsForAnAnswer` (the `Create` has no YOLO); `TestAnAnswerAnswersOnlyItsOwnPause` (`skills` twice: the second is 409 `pause_over`, still paused on `yolo`, no `Create`); `TestAPausedStartsVMOutlivesTheCleanUp` (`sweepTemporaryProjects` an hour on: no `VMEnd`; after the pause expires the sweep removes it); `TestAPauseNobodyAnswersBecomesAFailure`; `TestStopDuringAPauseRemovesTheVM`; `TestAStartFromMCPNeverPauses`; `TestAVMWithoutTheAgentIsKept`.
- [ ] **Step 2:** `go test ./internal/api -run 'Pause|Answer|WaitsFor|IsKept' -count=1`: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4:** the same: PASS with `-race`, and `-run Temporary` unchanged.
- [ ] **Step 5: Commit** "Wait for an answer before starting without skills or without YOLO".

### Task 6: Try again and dismiss

**Files:**
- Modify: `start_end.go`, `session_starts.go`; Test: `internal/api/start_again_test.go`

**Interfaces, produces:**

```go
func (s *server) retryStart(uid int64, id, requestID, from string) (startView, bool, error)
func (s *server) dismissStart(uid int64, id string) error
```

- Only a browser's failed start: `canRetry`. The new start takes the input and an answer already given, and the old one goes. The new id already held answers that start, so a repeated press is safe.
- Where the code is already in a VM that is still there, it starts in that VM. A VM that has gone means a new one and `vmRemade`.
- `terminalbroker.Unheard(err)` marks a failure `uncertain`. Its retry sends the very create that was sent, under the same
  create id, to the same machine, so the broker answers from its record.
- `canCopy`: it failed at Code, from GitHub, with a saved project, and `vmChoiceFor` offers that folder. `from: "folder"`
  takes it.
- Dismissing one that MCP, Gaffer or the command asked for only hides it; they can read it until its ten minutes are up.

- [ ] **Step 1: Failing tests.** `TestTryAgainUsesTheVMThatIsThere` (one `VMMake` in all, Code done without a time); `TestTryAgainAfterTheVMWentMakesANewOne`; `TestTryAgainAfterALostReplyKeepsOneAgent` (the reply to `Create` is dropped; one session in the store, the start ends `started` with it); `TestTryAgainAsksAboutSkillsAgain`; `TestTryAgainWithTheFolderCopied`; `TestTryAgainTwiceIsOneStart`; `TestOnlyABrowsersStartIsTriedAgain`; `TestDismissForgetsAStart` (listing and read; twice is 204; a running one is 409).
- [ ] **Step 2:** `go test ./internal/api -run 'TryAgain|TriedAgain|Dismiss' -count=1`: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4:** the same: PASS with `-race`.
- [ ] **Step 5: Commit** "Try a failed start again where it got to".

### Task 7: Images

**Files:**
- Create: `internal/api/start_images.go`; Test: `internal/api/start_images_test.go`
- Modify: `start_routes.go`, `session_starts.go`, `start_end.go`, `api.go` (made in `New`)

**Interfaces, produces:** `type startImages`, with `put(key string, n int, mime string, data []byte) error`, `list(key string) []startImage`, `read(key string, n int) ([]byte, string, error)`, `move(from, to string)`, `drop(key string)`, `sweep(now time.Time)`; `type startImage struct { Mime string; Size int }`.

- Sent before the start is posted, `n` from 0 to 19, through `readUploadImage` and `uploadLimits`. A set no start took is
  dropped after an hour. A start naming more than arrived: 409 `images_missing`.
- Files in `start-images` beside the database, folder 0700, files 0600, named from the account, the id and `n` only; the
  folder is emptied when the server starts. Over 50 MB for one start: 413 `images_too_large`. Over 200 MB for an account,
  the oldest failed start's go first, then 413 `images_full`. A start whose images went that way has `canRetry` false and
  answers a retry with 409 `images_gone`.
- Just before the create they go to the machine by `UploadLaunch`, with its audit event and references. They are deleted
  once the session has started, move to the new start on a retry, and otherwise go with their start. Reading one back copies `terminalChatPreview`'s headers.

- [ ] **Step 1: Failing tests.** `TestAStartsImagesReachItsPromptAndAreDeleted` (two uploads to the VM, the prompt ends `\n\nImages: <a> <b>`, the title is the typed prompt's, the folder is empty); `TestImagesGoWithTheirStart` (stop, dismiss, expiry); `TestImagesSurviveAFailureForTheRetry`; `TestAStartNamingAMissingImageIsRefused`; `TestImagesKeepToTheirLimits` (limits lowered in the test); `TestAnImageIsReadBackOnlyByItsOwner`; `TestLeftoverImagesAreClearedAtStart`; `TestAHeldStartIsNowhereOnDisk` (the prompt of a start that failed before its create is in no byte of the database, its write-ahead file or a backup, and its image not in the backup).
- [ ] **Step 2:** `go test ./internal/api -run 'Image|NowhereOnDisk' -count=1`: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4:** the same: PASS with `-race`.
- [ ] **Step 5: Commit** "Hold a start's images until its agent has them".

### Task 8: Messages

**Files:**
- Modify: `start_routes.go`, `session_starts.go`; Test: `internal/api/start_messages_test.go`

**Interfaces, produces:** `type startMessage struct { ID, Text string; Failed bool }`; `func (s *server) messageStart(uid int64, id string, m startMessage) (startView, error)`.

- Chats only, text only, while starting or paused, at most ten (the queue's own limit), checked by `ValidID` and
  `ValidACPPrompt`. The same id twice is one message.
- After the create, the runner enqueues them in order through `EnqueueChat`, outside the lock, and becomes `started` under
  the lock only when none is left. So a message is either held before that and sent, or answered 409 `start_ended` with the
  view, whose session says where to send it. One the queue refuses is `failed` and stays in the view.
- A retry carries the held messages over.

- [ ] **Step 1: Failing tests.** `TestHeldMessagesFollowTheOpeningPrompt` (queue order; the `Create` has the opening prompt); `TestAMessageAtTheMomentItStartsIsNeverLost` (100 posts while the create is answered: each is in the queue once or was refused); `TestAStartTakesNoMessageForATerminal`; `TestTheEleventhMessageIsRefused`; `TestAMessageTheQueueRefusesStays`; `TestMessagesGoWithARetry`; and a message is added to `TestAHeldStartIsNowhereOnDisk`.
- [ ] **Step 2:** `go test ./internal/api -run Message -count=1`: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4:** the same: PASS with `-race -count=5`.
- [ ] **Step 5: Commit** "Hold messages for a chat that is still starting".

### Task 9: Notes and review

- [ ] `docs/handoffs/log/START-SERVER-1.md`; a section "Starts the server carries" in `docs/terminal-launch.md` with the routes, limits and what is kept; one line in `docs/handoffs/start-matrix.md`. No changelog fragment: nobody running reet would notice.
- [ ] `go vet ./... && go test ./... -race`, and the `notes` check: PASS.
- [ ] A fresh reviewer reads the branch's diff against the spec and this plan. Real findings are fixed.
- [ ] By hand against a server with a fake machine: start, close the connection, read it, stop one, let one fail and try it again. Real microVMs are part 3's check, when there is a page.
- [ ] Commit, push, update the pull request.
