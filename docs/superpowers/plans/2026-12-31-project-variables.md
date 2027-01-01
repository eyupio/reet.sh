# Project variables Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans
> to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A project holds named secrets on its own machine, and reet gives them to every agent and terminal it opens for
that project, on the machine or in a microVM.

**Architecture:** A new package, `internal/projectvars`, keeps one private file per project on the machine. The controller
passes a value on in one control message and stores only names and hosts. A start carries a project's id; the machine reads
the values as the session starts. A VM is handed them with its sign-ins, and a fenced VM's proxy holds the real ones.

**Tech Stack:** Go 1.27, SQLite, Svelte 5. No new dependency.

**Spec:** `docs/superpowers/specs/2026-12-31-project-variables-design.md`. Read it with this plan: it holds the refused
names, the table of what a change does, and the wording the page needs.

## Global Constraints

- No value in the controller's database, a log, an event, an error, a command line, tmux's environment, a registry, a
  receipt or the project's folder. Every task that touches a value has a marker test: it uses `reet-marker-7f3a9c21d4`
  and searches everything it wrote for that text.
- Name `^[A-Z][A-Z0-9_]{0,63}$`; value one line, 1 to 8192 bytes; 16 per project; 16 handed to a VM in all; 4 routes each.
- When reet is not certain which project a session belongs to, it gives none.
- A variable that should be given and cannot be stops the start, with the variable's name in the reason.
- British spelling, no em dashes in UI copy, colours from `web/src/app.css`, 44 px targets on coarse pointers.
- Each pull request adds `docs/handoffs/log/<ID>.md`. The changelog fragment comes with part 4.
- Tests that need a fresh store use `storetest.Open(t)` (`openTemplateStore(t)` inside `internal/store`).

## Review Focus

- **Two saves at once** for one project (two browser tabs): both variables survive. Task 1.
- **A reply lost after the machine saved:** the page says it is not known, and saving again works. Task 5.
- **A machine set up again**, so its files are gone while the controller lists names: the start is refused, not silently
  empty. Task 6.
- **A value with `=`, spaces, quotes or `$`** reaches the program byte for byte. Task 6.
- **One value contained in another**, both hidden in chat: the longer is replaced first. Task 8.

## Pull requests

| Part | Tasks | A person sees |
| --- | --- | --- |
| 1 | 1 to 5 | Nothing: storage and routes only |
| 2 | 6 to 8 | Nothing yet: sessions on the machine can use them |
| 3 | 9 to 11 | Nothing yet: microVMs can use them |
| 4 | 12 to 14 | The Variables section, the start sheet and the guides |

---

### Task 1: The machine's private store

**Files:** Create `internal/projectvars/projectvars.go`, `names.go`, `projectvars_test.go`.

**Interfaces, produces:**

```go
type Variable struct {
	Name   string   `json:"name"`
	Value  string   `json:"value"`
	Routes []string `json:"routes,omitempty"` // empty only with Real
	Real   bool     `json:"real,omitempty"`
	SetAt  int64    `json:"setAt"`
}
func (Variable) String() string                              // the name only; GoString too
type Store struct{ Dir string }                              // <config dir>/project-variables
func Beside(agentConfig string) Store                        // the folder beside agent.json
func (s Store) Put(project string, v Variable) error         // refuses with an error that holds no value
func (s Store) Remove(project, name string) error            // name "" removes all; absent is no error
func (s Store) Read(project string) ([]Variable, error)      // sorted by name; ErrNone when there is no file
func (s Store) Projects() ([]string, error)
func (s Store) Clear() error
func CheckName(name string) error
func CheckRoutes(routes []string) error
```

- [ ] Write failing tests: `TestPutThenReadGivesTheValueBack`; `TestFilesArePrivate` (0600 in 0700);
  `TestALooseOrLinkedFileIsRefused` (0644, a symlink, a symlinked folder); `TestTwoPutsAtOnceBothSurvive` (20 goroutines,
  15 names, all present); `TestTheSeventeenthIsRefused`; `TestARefusalNeverHoldsTheValue`; `TestAProjectIdIsNeverAPath`
  (`../x`, `a/b`, empty); `TestEveryRefusedName`, a table of every name and prefix in the spec's list plus each name in
  `vmhost.FenceEnv` and each OpenCode provider key; `TestRoutes`, which accepts `owton.io`, `api.example.com/v1` and
  `api.example.com?header=X-Token`, and refuses `10.0.0.1`, `[::1]`, `*.example.com`, `localhost`, `box` and a fifth route;
  `TestAValueThatCannotBeStoodInForNeedsReal`, using `vmegress.CanFake`.
- [ ] Run `go test ./internal/projectvars`. Expected: does not build.
- [ ] Implement. Reuse `vmhost.ValidSignIn`, `vmegress.ParseRoute`, `terminalproto.ValidID` and `internal/filelock` (one
  lock file in the folder). Write as `writePrivate` does in `internal/scan/agent.go`. Get the OpenCode names from the
  list the code already keeps; do not copy it.
- [ ] Run it again with `-race`. Expected: PASS. Commit.

### Task 2: The messages

**Files:** Create `internal/terminalproto/project_vars.go` and its test. Modify `protocol.go`, `vm_make.go`,
`internal/api/private_control.go`, `internal/agenthealth/agent.go` and `lock_test.go`,
`internal/api/private_link_test.go`, and the worktree test that lists the features.

**Interfaces, produces:**

```go
const ProjectVarsFeature = "project-vars-v1"
type ProjectVars struct { // kind "project_vars"
	Project string   `json:"project"`
	Name    string   `json:"name,omitempty"`   // empty only with Remove: every variable of the project
	Value   string   `json:"value,omitempty"`  // never with Remove
	Routes  []string `json:"routes,omitempty"`
	Real    bool     `json:"real,omitempty"`
	Remove  bool     `json:"remove,omitempty"`
}
type ProjectVarsResult struct { // kind "project_vars_result"
	Reason VMMakeReason `json:"reason,omitempty"`
	Detail string       `json:"detail,omitempty"`
}
// Create gains  Vars string `json:"vars,omitempty"`        a project id, sent only where the feature was agreed
// VMMake gains  Project string `json:"project,omitempty"`  the same, for a new VM and with Again
// Capabilities gains  ProjectVars bool `json:"projectVars,omitempty"`
```

- [ ] Write failing tests: a valid set, a valid remove and a remove of all pass; a set with no value, a remove with a value,
  both or neither of `Routes` and `Real`, and a bad id are invalid; `Vars` and `Project` are refused without the feature;
  `fmt.Sprintf("%v %+v %#v")` of a `ProjectVars` holds no marker.
- [ ] Run `go test ./internal/terminalproto ./internal/agenthealth ./internal/api -run 'ProjectVars|Lock|PrivateControl|Worktree'`.
  Expected: FAIL.
- [ ] Implement by following every place `VMLimits` appears (`grep -rn VMLimits internal`). Offer the capability where
  terminal access is on, whether or not VMs are. A locked machine refuses the message.
- [ ] Run it again. Expected: PASS. Commit.

### Task 3: The machine answers, and its own command

**Files:** Create `internal/scan/agent_vars.go` and its test, `internal/terminalagent/conn_project_vars.go`. Modify
`internal/terminalagent/agent.go`, `internal/terminalhost/manager.go` (option), `internal/scan/agent.go` (dispatch),
`agent_terminal_control.go`.

**Interfaces:** consumes `projectvars.Store`. Produces `ManagerOptions.SetProjectVars func(terminalproto.ProjectVars)
terminalproto.ProjectVarsResult`, `ManagerOptions.ProjectVars projectvars.Store`, and
`reet agent vars list|clear [--config FILE]`.

- [ ] Write failing tests: a set then `list` prints the project's id, the name and its hosts and no marker; `clear` leaves
  no file; a message that names a stored variable with new routes and no value is refused and changes nothing; with
  terminal access off or the machine locked the answer is `denied` and nothing is written; the agent's log holds no marker.
- [ ] Run `go test ./internal/scan ./internal/terminalagent -run 'ProjectVars|AgentVars'`. Expected: FAIL.
- [ ] Implement, as `handleVMLimits` and `vmChangeLimits` do. Run again. Expected: PASS. Commit.

### Task 4: What the controller stores, and the strict lookup

**Files:** Create `internal/store/store_project_variables.go` and its test. Modify `store.go` (migration).

**Interfaces, produces:**

```go
type ProjectVariable struct {
	ProjectID, Host, Name string
	Routes                []string
	Real                  bool
	SetAt                 int64
	Removing              bool
}
func (s *Store) ProjectVariablesFor(uid int64, projectID string) ([]ProjectVariable, error)
func (s *Store) SaveProjectVariableFor(uid int64, v ProjectVariable) error           // clears Removing
func (s *Store) RemovingProjectVariablesFor(uid int64, projectID, name string) error // name "" is all
func (s *Store) ForgetProjectVariableFor(uid int64, projectID, name string) error
func (s *Store) PendingVariableRemovalsFor(uid int64, host string) ([]ProjectVariable, error)
func (s *Store) VariablesProjectFor(uid int64, agent, projectID, dir string) (string, error) // "" for none
func (s *Store) VMVariablesProjectFor(uid int64, host, projectID, repo string) (string, error)
```

Table `project_variables`, key `(user_id, project_id, name)`, with a foreign key to `users` only, so a pending removal
outlives its project. There is no column for a value.

- [ ] Write failing tests for `VariablesProjectFor`: the project's own folder; a folder inside it; a worktree with a
  recorded source; nested projects, deepest wins; a named project with a folder elsewhere gives none; **a worktree with no
  recorded source, beside a project whose folder has the same name, gives none**; no folder, with a project at `/root`,
  gives none; a home-shaped folder saved as a project is matched only when the folder is given; another account's project
  gives none; a project with nothing but removals gives none.
- [ ] Write failing tests for `VMVariablesProjectFor`: by id; by repository with one match; by repository with two matches
  gives none; a match on another host gives none.
- [ ] Run `go test ./internal/store -run 'ProjectVariable|VariablesProject'`. Expected: FAIL.
- [ ] Implement. Use `WorktreeSourceDir` and `inFolder`. Do not call `WorkPlace.In`, and say why in a comment.
- [ ] Run again, and the migration tests. Expected: PASS. Commit.

### Task 5: The routes, removals and events

**Files:** Create `internal/terminalbroker/project_vars.go`, `internal/api/project_variables.go`, and tests for both. Modify
`folder_projects.go` (route list, delete, move), `sync.go` (`forgetMachine`), `internal/terminalbroker/broker.go`.

**Interfaces, produces:**

- `func (b *Broker) SetProjectVars(ctx, uid int64, agent string, req terminalproto.ProjectVars) (terminalproto.ProjectVarsResult, error)`
  and `ErrProjectVarsUnsupported`.
- `GET /api/v2/folder-projects/{id}/variables` answers `{variables: [{name, routes, real, setAt, removing}], state,
  reason, heldBy: [{kind, id, name}]}`, where `state` is `ready`, `offline`, `locked`, `old`, `off` or `vm`.
- `PUT` and `DELETE /api/v2/folder-projects/{id}/variables/{name}`. The body of `PUT` is `{value, routes, real}`.

- [ ] Write failing tests: each route refuses an API token, an MCP token, a session token, another account and another
  origin; `PUT` sends one message and stores the name, then the whole database file holds no marker, nor do events or the
  captured log; a refused save stores nothing; a lost reply answers 504 `variable_unknown`, stores nothing, and a second
  `PUT` works; `DELETE` while offline marks it removing, and connecting sends it and then forgets it; deleting a project,
  moving it to another machine, and removing a machine each ask for removal; removing an offline machine answers with the
  sentence that names `reet agent vars clear`; a project in a VM answers `vm`.
- [ ] Run `go test ./internal/api ./internal/terminalbroker -run 'ProjectVar'`. Expected: FAIL.
- [ ] Implement with `browserOnly("change a project's variables", …)` and the project write limit. Send pending removals
  when a machine connects, and again before any start for that project: a start whose removal fails is refused.
- [ ] Run again, then `go test ./internal/api`. Expected: PASS. Commit. **Open part 1.**

### Task 6: Agents and terminals on the machine

**Files:** Modify `internal/terminalhost/session_env.go`, `manager.go`, `desk_shell.go`, `cmd/reet/main.go`,
`internal/terminalbroker/broker.go`, `internal/api/start_resolution.go`. Tests beside each.

**Interfaces, produces:**

```go
// reet session-env [--project ID --store DIR] -- program args...
func ProjectEnv(s projectvars.Store, project string, env []string) (out []string, err error) // the project's value wins
func wrappedArgv(argv []string, project string, store projectvars.Store) ([]string, error)   // replaces handedArgv
```

The broker sets `wire.Vars` from `VariablesProjectFor`, only where the project has variables. A machine without the feature
is refused before anything is sent: `<machine>'s reet is too old to give this session <project>'s variables. Update it.`

- [ ] Write failing tests: an agent and a plain terminal each see the value (run a real `sh -c env` through the wrapper);
  a value `a=b "c" $HOME 'd'` arrives byte for byte; a desk's shell still has its history; a terminal in a project with
  none is started exactly as today; a value already in the environment is replaced; tmux's arguments, `show-environment` and
  the registry hold no marker; a missing or loose file, and a reet that cannot find its own binary, each refuse the start
  and name the variable or project; a repeated create with the same request id is still answered as the same one.
- [ ] Run `go test ./internal/terminalhost ./internal/terminalbroker ./cmd/reet -run 'ProjectEnv|Vars|SessionEnv|PlainShell'`.
  Expected: FAIL.
- [ ] Implement. `create` reads the store first, so a refusal comes before tmux is asked; the wrapper reads it again. A plain
  terminal's program is the login shell with `-l`, as tmux starts it. Run again. Expected: PASS. Commit.

### Task 7: Chats

**Files:** Modify `internal/terminalagent/chat.go`, `chat_handed.go`, `chat_registry.go`, and the code that swaps a session
between its chat and its terminal. Tests beside each.

**Interfaces:** `chatRecord` gains `Vars string json:"vars,omitempty"`; `chatSession` gains `vars` and
`hide []projectvars.Variable`.

- [ ] Write failing tests: a new chat, one restored after a restart, one reattached and one swapped from its terminal each
  start with the value as it is at that moment; the agent's own list lets those names through and no other; the registry
  file holds the id and no marker; a chat whose file has gone is not restored, and its notice names the project.
- [ ] Run `go test ./internal/terminalagent -run 'Vars|Handed|Restore|Swap'`. Expected: FAIL. Implement in both places that
  call `withHanded`. Run again. Expected: PASS. Commit.

### Task 8: Hide values in chat text

**Files:** Create `internal/terminalagent/hide.go` and `hide_test.go`. Modify `chat.go` (`publish`).

**Interfaces, produces:** `type hider struct`, `newHider([]projectvars.Variable) *hider`,
`(*hider) event(acpagent.Event) []acpagent.Event`.

Values of 8 characters or more become `[hidden: NAME]`, longest value first. Streamed text is held back, per message id, by
the longest suffix that could begin a value, and released by the next piece, any other event, or the end of the turn.

- [ ] Write failing tests: every string field of `acpagent.Event`, found by reflection so that a new field fails the test
  until it is covered, `Question` and `Preview` text included; a value split at every possible point of two pieces; one
  across the 8 KiB, 6 KiB and 9 KiB cuts in `wireEvent`; one value inside another; a 7 character value left alone; held text
  released at the end of a turn and never lost or reordered; a chat with no variables returns the same event untouched.
- [ ] Run `go test ./internal/terminalagent -run Hide`. Expected: FAIL. Implement, called at the top of `publish`. Run again,
  then the package with `-race`. Expected: PASS. Commit. **Open part 2.**

### Task 9: An unfenced microVM

**Files:** Modify `internal/scan/agent_vm.go`, `agent_vm_fence.go` (`vmStart`), `internal/vmhost/host_linux.go` (record),
`host.go`, `internal/terminalhost/handed_signins.go`, `session_env.go`. Tests beside each.

**Interfaces:** the VM's record gains `Project string` and `Reet string` (the template's reet when the disk was made).
`vmStart` takes `project string`. The hand-over gains `REET_PROJECT_VARS`, the project's names joined by commas.
Produces `HandedProjectEnv(env []string) []string`, for plain terminals.

- [ ] Write failing tests: the guest is handed both kinds and the project's value wins a shared name; an agent gets both; a
  plain terminal gets the project's and no machine sign-in, and `REET_PROJECT_VARS` reaches neither; more than 16 in all is
  refused by name; a kept VM started again gets its recorded project's values as they are now; a VM made for project B is
  handed none of A's; a VM started by hand gets none; a disk made by a reet without this is refused with
  `reet agent vm prepare` in the sentence; a chat in the VM hides them.
- [ ] Run `go test ./internal/scan ./internal/vmhost ./internal/terminalhost -run 'Vars|HandedProject'`. Expected: FAIL.
- [ ] Implement. Keep `TestAPlainShellOnAVMIsNotWrapped` true for a VM with no project variables. Run again. Expected: PASS.
  Commit.

### Task 10: A fenced microVM

**Files:** Modify `internal/scan/agent_vm_fence.go` (`egressConfig`), `agent_vm_egress.go` (`vmFreshKey`),
`internal/vmegress/rules.go` (`Key.Project string`), `live.go` (`resolve`). Tests beside each.

**Interfaces:** `Proxy.Fresh` becomes `func(k Key, refused string) (value string, gone bool)`. `gone` is only ever true
for a key with a `Project`.

- [ ] Write failing tests: the guest is handed a stand-in and the routed host receives the real value; another host is
  refused; a **Real value** is handed as it is; a value replaced while the VM runs is used by the next request; **removed, or
  its routes changed, the next request that carries it is refused and nothing reaches the host**; the settings file made
  unreadable refuses too; a machine sign-in behaves exactly as before in each case; `vm.json` and `egress.log` hold no
  marker.
- [ ] Run `go test ./internal/vmegress ./internal/scan -run 'Project|Fresh|Fence'`. Expected: FAIL.
- [ ] Implement. The refusal is `reet: NAME was removed or changed in reet, so this request was not sent.` Run again, then
  all of `./internal/vmegress`. Expected: PASS. Commit.

### Task 11: The controller names the VM's project

The VM's fields go under a feature of their own, `project-vars-vm-v1`, and not `project-vars-start-v1`, which was released
with part 2. It also has the host say whether it booted the VM (`VMMakeResult.Booted`), without which `heldBy` never ends.

**Files:** Modify `internal/api/folder_projects_vm.go`, `sync_control.go` (`startKeptVM`), the Factory path in
`internal/gaffer/outcome_vm.go` if it does not go through these. Tests beside each.

- [ ] Write failing tests: a VM made from a project, from a copied folder and from a typed repository sends the id
  `VMVariablesProjectFor` gives; two projects of one repository send none; a kept VM started again sends its own; a host
  without the feature is refused before a VM is made; `heldBy` lists a VM started before the variable last changed, and not
  one started after.
- [ ] Run `go test ./internal/api ./internal/gaffer -run 'VM.*Var|Var.*VM'`. Expected: FAIL. Implement. Run again.
  Expected: PASS. Commit. **Open part 3.**

### Task 12: The Variables section

**Files:** Create `web/src/lib/home/ProjectVariables.svelte`, `web/src/lib/projectVariables.ts` and its test,
`web/tests/project-variables.e2e.mjs`. Modify `AddProjectDialog.svelte`, and `web/tests/ci-gaffer-settings.txt` with the
seconds the suite takes.

- [x] Write failing unit tests for the wording of each `state`, for a refused name as it is typed, and for `heldBy`.
- [x] Write the browser suite: add, replace and remove; the value field is a password field with autocomplete off, is empty
  after a save and is never in the page again; **Real value** needs its own tick; changing hosts asks for the value; focus
  returns to the row after a dialog; 390 px and desktop, light and dark, by keyboard.
- [x] Implement the section as the spec draws it, shown only when editing a saved project. When the machine's VMs are not
  fenced, each row says the real value goes everywhere.
- [x] Run `npm run check`, the unit tests and the suite against a built page. Expected: 0 errors, PASS. Commit.

### Task 13: The start sheet, the session page and the guides

**Files:** Modify `StartAgentDialog.svelte`, `SessionScreen.svelte`, the start answer in `internal/api/session_starts.go`,
`docs/projects.md`, `docs/reet-microvms.md`, `docs/mcp.md`, `SECURITY.md`. Create `changelog.d/project-variables.md`.

- [x] Write failing tests: **Gets 2 variables from Example** with the names; **Gets no project variables** where the project
  has some and this start would not get them; nothing where it has none; the same on the session's page; an agent started
  by an MCP connection gets them, and the MCP access page says so.
- [x] Implement, and write the guides from the spec's "What this does not protect". Point "A variable of your own" in
  `docs/reet-microvms.md` at this first.
- [ ] Run `mkdocs build --strict`, `python3 scripts/check-docs.py`, `npm run check`, `go test ./...`. Expected: PASS. Commit.
  **Open part 4.**

See the [stage 4 check results](../../handoffs/log/PROJECT-VARS-4.md) for the outstanding Go check.

### Task 14: A run on a real host

Use the [runbook and results table](../../handoffs/real-agent-checks.md#10-project-variables-on-a-kvm-host).

It needs a machine with KVM, which the cloud container does not have.

- [ ] On a fenced host: add a variable for a test address, start an agent and a plain terminal from the project, and check
  that each reaches it, that `env` in the VM shows only a stand-in, and that another address is refused. Remove the variable
  and check that the next request is refused. Repeat on the machine itself, and in a VM with the fence off.
- [ ] Search the controller's database, its log and the machine's `~/.reet` for the value. Only the machine's own
  `project-variables` file may hold it.
- [ ] Record the result in `docs/handoffs/real-agent-checks.md`. The feature is not called done before this.
