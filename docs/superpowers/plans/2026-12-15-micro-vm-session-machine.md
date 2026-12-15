# A Session On A VM Names Its Machine Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A session that runs on a VM says its host's name and "in a VM" wherever the web lists it, and keeps what
its machine can do (reconnect, uploads, history), without any picker gaining a VM.

**Architecture:** The route the web reads its machines from answers a second list, `vms`, beside `machines`. One
web helper joins the two for the places that look up the machine of a session that exists; every place that offers
machines to choose from keeps reading `machines` alone.

**Tech Stack:** Go (`internal/api`), Svelte 5 and TypeScript (`web/src`), Playwright browser suites (`web/tests`).

**Spec:** `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`, part 2: "The session, wherever it is
listed, says its host's name and **in a VM**." This is the first half of part 2; the choice in Start an agent is the
next slice, and is of no use while a session it starts reads "Unavailable machine".

## Global Constraints

- British spelling, plain words, no em dashes in UI copy. `·` is the product's own mark.
- `web/src/lib/terminal/api.ts` may import `./inflight` only: a helper that needs more goes in `web/src/lib/vmHost.ts`.
- Colours come from the design tokens; this slice adds no colour and no CSS.
- A VM is never offered where a machine is chosen. `machines` in the route's answer stays machines only.
- Stubs in 56 browser suites answer the route with no `vms` key: a missing `vms` is an empty list.
- Every pull request adds `docs/handoffs/log/<ID>.md` and, when a person would notice, `changelog.d/<name>.md`.
- Check light and dark, 390 px and desktop.

## Review Focus

1. A page that fails to read the route keeps what it had: the joined list must not become `undefined`.
2. A destroyed VM's record (`gone`) has sessions to read: it is named, never ready, and nothing starts on it.
3. A VM whose host was renamed, or whose record gave up its name (`vm-1~a1b2c3.studio`), still names its host.
4. The workspace with a VM's session chosen: the new-terminal and start controls still act on machines only.
5. An account with no machine and a session on a gone VM still shows its first-run prompt where it did.

---

### Task 1: The route lists VMs beside machines

**Files:**
- Modify: `internal/api/terminal.go` (`terminalMachines`)
- Test: `internal/api/vm_listings_test.go`

**Interfaces:**
- Produces: `GET /api/v2/terminal/machines` answers `{"machines":[...], "vms":[...]}`. A `vms` item has what a
  machine's has (`agentId`, `host`, `ready`, `serverEnabled`, `locked`, `lockedAt?`, `capabilities?`) and
  `parentId`; a destroyed VM's kept record also has `"gone": true` and is never `ready`. `vms` is `[]`, not null.

- [ ] **Step 1: Write the failing test** `TestTheMachineListNamesVMsApart` in `vm_listings_test.go`, with
  `privateFixture(t, AuthAccounts, "")`, `terminalLogin`, `vmOf`, `asBrowser`:

```go
var got struct {
	Machines []struct{ AgentID string `json:"agentId"` } `json:"machines"`
	VMs      []struct {
		AgentID  string `json:"agentId"`
		Host     string `json:"host"`
		ParentID string `json:"parentId"`
		Ready    bool   `json:"ready"`
		Gone     bool   `json:"gone"`
	} `json:"vms"`
}
// before any VM: "vms":[] in the body (not null)
// with vm-1 enrolled: Machines is the host only; VMs is one item {vm.ID, "vm-1.laptop", host.ID, false, false}
// after a session is reserved on the VM and st.MarkVMGone(uid, vm.ID): the same item with Gone true, Ready false
```

  In `TestALookupByIdStillFindsAVM`, the check that `/api/v2/terminal/machines` does not contain `vm.ID` becomes a
  check that its `machines` list does not (the body now names the VM under `vms`); `/api/v2/machines/health` keeps
  the whole-body check.

- [ ] **Step 2: Run it.**
  `go test -count=1 -run 'TestTheMachineListNamesVMsApart|TestALookupByIdStillFindsAVM' ./internal/api/`
  Expected: FAIL (`vms` absent).
- [ ] **Step 3: Implement.** `terminalMachines` reads `SyncAgentsWithVMsFor` once and puts each record in `machines`
  or, with a `ParentID`, in `vms` with `parentId`; `GoneAt != 0` adds `gone: true` and forces `ready` false.
- [ ] **Step 4: Run it.** Same command. Expected: PASS.
- [ ] **Step 5: Commit** "List VMs beside machines for the pages that name a session's machine".

### Task 2: The web reads both lists and joins them for sessions

**Files:**
- Modify: `web/src/lib/terminal/api.ts`, `web/src/lib/vmHost.ts`
- Test: `web/src/lib/vmHost.test.mjs`

**Interfaces:**
- Produces, in `api.ts`: `TerminalMachine` gains `parentId?: string` and `gone?: boolean`;
  `terminalFleet(signal?: AbortSignal): Promise<{ machines: TerminalMachine[]; vms: TerminalMachine[] }>` (a missing
  `vms` is `[]`). `terminalMachines` is unchanged.
- Produces, in `vmHost.ts`: `sessionMachines<M extends { agentId: string; host: string; gone?: boolean }>(machines:
  readonly M[], vms: readonly M[] | undefined): M[]`: the machines, then each VM with `host` reading
  `<its host's name> · in a VM`, or `<its host's name> · in a VM, destroyed` when `gone`. The host's name is the
  record's name after its first dot (`vm-1.studio` and `vm-1~a1b2c3.studio` are both `studio`; a name with no dot
  is kept whole).

- [ ] **Step 1: Write the failing tests** in `vmHost.test.mjs`:

```js
test('a session\'s machines are the machines and the VMs, each VM named for its host', () => {
  const studio = { agentId: 'm1', host: 'studio', ready: true }
  const out = sessionMachines([studio], [
    { agentId: 'v1', host: 'vm-a41f.studio', parentId: 'm1', ready: true },
    { agentId: 'v2', host: 'vm-9c02~a1b2c3.home.lab', parentId: 'm2', ready: false, gone: true },
    { agentId: 'v3', host: 'odd', parentId: 'm1', ready: false },
  ])
  assert.deepEqual(out.map(m => m.host),
    ['studio', 'studio · in a VM', 'home.lab · in a VM, destroyed', 'odd · in a VM'])
  assert.equal(out[1].ready, true)
  assert.equal(out[1].parentId, 'm1')
})
test('no VMs, or a controller that names none, is the machines alone', () => {
  const machines = [{ agentId: 'm1', host: 'studio' }]
  assert.deepEqual(sessionMachines(machines, undefined), machines)
  assert.deepEqual(sessionMachines(machines, []), machines)
})
```

- [ ] **Step 2: Run it.** `cd web && node --test src/lib/vmHost.test.mjs`. Expected: FAIL (`sessionMachines` is not
  a function).
- [ ] **Step 3: Implement** both functions.
- [ ] **Step 4: Run it**, and `npm run check`. Expected: PASS, no type error.
- [ ] **Step 5: Commit** "Join a host's VMs to the machines a session may be on".

### Task 3: The session pages look a session's machine up in the joined list

**Files:**
- Create: `web/tests/vm-session.e2e.mjs`; add `vm-session` to `web/tests/ci-terminal-ui.txt`
- Modify: `web/src/lib/terminal/TerminalWorkspace.svelte`, `web/src/lib/terminal/SessionSidebar.svelte`,
  `web/src/lib/sessions/SessionsPage.svelte`, `web/src/lib/home/Home.svelte`, `web/src/lib/home/SessionBoard.svelte`

**Interfaces:**
- Consumes: `terminalFleet`, `sessionMachines` (Task 2).

- [ ] **Step 1: Write the failing suite** `vm-session.e2e.mjs`, after `machine-vm-host.e2e.mjs` (`openWorkspace`
  with `routes`, 390 light, 390 dark, 1440 light, 1440 dark). The stubs: one machine `studio` (ready), `vms` with
  `vm-a` (`vm-a41f.studio`, ready, the machine's capabilities) and `vm-b` (`vm-9c02.studio`, `gone: true`, not
  ready); sessions: one running terminal session on `vm-a`, one ended on `vm-b`, one running on `studio`. It checks:
  - Sessions page: the VM's session says `studio · in a VM`; the ended one `studio · in a VM, destroyed`; neither
    says `Unavailable machine` nor a raw id.
  - Workspace, the VM's session open: its location says `studio · in a VM`; the notice "Choose an enrolled
    machine." is absent; the sidebar row says `studio · in a VM`.
  - Home: the VM's session's card says `studio · in a VM`.
  - No picker gains a VM: the workspace's machine groups and Start an agent's machine choice name `studio` only.
- [ ] **Step 2: Run it** against a built UI (`cd web && npm run build`, preview on a free port, `REET_UI_URL=…
  node tests/vm-session.e2e.mjs`). Expected: FAIL at the first name.
- [ ] **Step 3: Implement.** Each page reads `terminalFleet` where it read `terminalMachines`, keeps `machines`
  (or `terminals`) as machines only, and holds the joined list beside it. Only a lookup of the machine of a session
  that exists moves to the joined list:
  - `TerminalWorkspace`: `reconnectable`, the selected session's `machine`, `continuation`, `continueSession`, the
    side pane's host; `SessionScreen` is handed the joined list (all its uses are such lookups). Start guards, the
    machine search, `canCreateFor`, `openMachineTerminal`, the create form and both dialogs keep `machines`.
  - `SessionSidebar`: a new prop for the joined list, used by `machineName`, `inspectable` and the menu's
    `serverEnabled` checks. Groups, menus and New keep `machines`.
  - `SessionsPage`: the names list gains the VMs; `SessionActions` is handed the joined list as `terminals`. The
    first-run prompt and the rail keep machines only. The Machine filter lists what the sessions name.
  - `Home` and `SessionBoard`: the board's names, its offline word and `SessionActions` use the joined list; the
    names Home takes from the health report gain the VMs' names; the start paths keep machines.
- [ ] **Step 4: Run the suite**, then the suites that pin these pages for machines: `sessions`, `sessions-phone`,
  `session-workspace`, `terminal-phone`, `home`, `session-board`, `start-agent`, and `npm run check`, `npm test`.
  Expected: all pass.
- [ ] **Step 5: Commit** "Say a session's host and that it runs in a VM".

### Task 4: Notes

- [ ] `docs/handoffs/log/MICRO-VM-14.md` (why, what changed, checked, not checked, left: Jump, desks and Activity
  still name a VM's session by the old fallback; the choice at start is next).
- [ ] `changelog.d/vm-session-machine.md`.
- [ ] `go vet ./...`, `gofmt -l internal cmd`, `go test ./internal/api/`. Commit "Note the VM session names".
