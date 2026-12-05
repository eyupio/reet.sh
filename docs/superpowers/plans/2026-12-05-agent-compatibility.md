# Agent Compatibility Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Close the gaps the agent compatibility audit found, so that switching interface, presetting and changing a
model or effort, and usage figures behave the same and tell the truth for every agent reet starts.

**Architecture:** No new subsystem. Each fix lands in the layer that owns the fact: the controller's broker
(`internal/terminalbroker`) for what a row records and what a refusal says, the wire protocol (`internal/terminalproto`)
for any value a machine must be sent, the connector (`internal/terminalagent`, `internal/acpagent`,
`internal/terminalhost`) for what an agent is started with, and the web client for what is offered. A value a machine
must newly be sent rides a new negotiated feature name, so an older machine is never sent it.

**Tech Stack:** Go (controller and connector), SQLite through `internal/store`, Svelte 5 and TypeScript (`web/src`),
`node:test` for web unit tests, the browser suites in `web/tests`.

**Spec:** [docs/research/agent-compatibility-audit.md](../../research/agent-compatibility-audit.md). Finding ids
(SW-1, PRE-2, ...) are that document's.

## Scope

The audit covers seven independent areas. Each **workstream** below is its own pull request, stands alone, and can be
done in any order, except where a task names a real-agent check or a decision as its gate. Workstreams A to D and G are
fixes. E follows upstream. F and the tasks marked **Decision** add capability and wait for the owner's answer.

## Global Constraints

- Every pull request adds a handoff entry `docs/handoffs/log/<ID>.md` whose first line is
  `## <ID>: sentence that says what changed (date)`, and a changelog fragment `changelog.d/<name>.md` for anything a
  person running reet would notice. Never edit `CHANGELOG.md` or `handoff.md`.
- British spelling, plain words, no em dashes in UI copy. Commit subjects are an imperative sentence with no prefix.
- UI colours come from the tokens in `web/src/app.css`; sizes are px; 44 px touch targets on coarse pointers; check
  light and dark at 390 px and desktop.
- A field added to a terminal protocol message is sent only to a peer that negotiated its feature name. Add the name
  to `internal/terminalproto/features.go`, the list in `internal/api/private_control.go`, the capability in
  `internal/agenthealth/agent.go`, and the tests that list features (`internal/api/terminal_worktree_test.go`,
  `internal/terminalproto/acp_test.go`, `internal/agenthealth/acp_agents_test.go`).
- `web/src/lib/api.ts` and `web/src/lib/terminal/api.ts` may import only `./inflight`. Put a helper in the file.
- `npm ci` in `web/` before any Go test that transpiles the web client, and before any web test.
- Do not skip, retry or lengthen a timeout to get green. Do not run a downloaded agent binary in CI or in a task; a
  real-agent check is run by a person on a signed-in machine and recorded in `docs/handoffs/real-agent-checks.md`.
- No approval contract is weakened: a chat never starts in a mode that asks less than the mode it starts in today
  unless the owner's decision says so.
- Before a pull request: `go vet ./... && go test ./...`, and `cd web && npm run check`.

## Review Focus

Inputs the audit implies and that are most likely to bite. Each has its test in the task named.

1. A row written before these changes (no source, an effort from an older launch, an empty agent mode) is switched:
   it switches, and nothing is sent for a value the row does not hold. Task A5.
2. A machine on an older reet that negotiated neither new feature is sent neither new field and still switches,
   reconnects and continues. Tasks A5 and C1.
3. The row holds an effort the target interface does not take (a Codex chat on `xhigh` going to the TUI): the effort
   is left out and the switch succeeds. Task A5.
4. A chat whose first turn failed, so no turn ever finished, is asked to move to the TUI: refused with the "no saved
   conversation" sentence and nothing is stopped. Task A6.
5. A switch that fails three times in a row: the transcript is the same length after each try. Task A2.

## Real-agent checks

Run by a person on a signed-in machine, recorded in `docs/handoffs/real-agent-checks.md` with the versions used. A
task that names one does not merge before it is recorded.

| Id | Check | Gates |
| --- | --- | --- |
| RC-1 | Claude Code: start a chat, run one turn, switch to the TUI. Does `claude --resume <adapter session id>` show the turn? Add a TUI turn, switch back: is it in Gaffer? | SW-9 |
| RC-2 | Cline: the same round trip with `cline --id`. Does the TUI keep the `_cli` id or fork a new one? | SW-9 |
| RC-3 | Antigravity: the same round trip with `agy --conversation`. | SW-9 |
| RC-4 | `claude --model default` on a fresh terminal: accepted, refused or ignored? | A6 |
| RC-5 | `claude-agent-acp` 0.115.0 with no `permissions.defaultMode`: which mode does `session/new` report, and does a switch to `default` read back? | E1 |
| RC-6 | `codex-acp` 2.13.0: modes reported; what `read-only` and `workspace-write` ask for; the `session/load` error for an unknown id; usage on a turn with two tool calls against the Codex rollout's own total | E2 |
| RC-7 | OpenCode: usage on a turn with two tool calls against `opencode stats` | USE-2 |
| RC-8 | Cline and Antigravity chats: is any usage or context report received? | D6 |
| RC-9 | Terminal effort: Codex `xhigh` and `max`, Cline `xhigh`, Copilot `xhigh` and `max`, Antigravity `xhigh` and `max`, each started and the level confirmed in the TUI | E3 |
| RC-10 | OpenCode 1.19.6: the `shared-native-view` workflow's `^TestNative` suite | E4 |
| RC-11 | Claude Code terminal without YOLO: which permission mode a fresh launch is in, with and without `--permission-mode default` | E5 |
| RC-12 | Antigravity: `session/load` of a stored chat after the connector restarts | C4 |

## File Structure

No file is created except tests, notes and (Task C1) one store file. What each touched file is responsible for:

| File | Responsibility | Tasks |
| --- | --- | --- |
| `internal/terminalbroker/session_mode.go` | deciding and recording an interface switch | A1, A3, A4, A5, A6, A7 |
| `internal/terminalagent/session_mode.go` | stopping one side and starting the other on the machine | A2, A3, A5 |
| `internal/terminalproto/acp.go`, `features.go` | the switch and reconnect messages and their feature names | A5, C1 |
| `internal/terminalbroker/broker.go` | create-time refusals; accepting usage | B2, B5, C4, D1 |
| `internal/api/terminal.go`, `terminal_chat.go` | the sentence for each refusal | A3, A4, B2 |
| `internal/terminalproto/agents.go` | the one table of agents, their effort levels and what each takes | B5, B8, E3, F1 |
| `web/src/lib/catalogue.ts` | the web mirror of that table | B5, B8, E3 |
| `web/src/lib/sessions.ts` | continue and switch decisions in the browser | A4, A7, B1 |
| `web/src/lib/terminal/launchOptions.ts` | which efforts and source a start offers | B4, B5 |
| `internal/terminalbroker/chat_controls.go` | recording a chat's confirmed model, effort and source | C1, C2, D5 |
| `internal/store/store_terminal_provider.go` (new) | the `provider` column and its recorder | C1 |
| `internal/gaffer/outcome_manage.go`, `outcome_balance.go` | Factory stage totals and plan balancing | D2, D3, D4 |
| `internal/acpagent/claude.go`, `codex.go` | the Claude and Codex chat profiles | E1, E2 |
| `internal/terminalhost/catalogue.go` | each agent's terminal arguments | E3, E5 |

---

# Workstream A: switching between Gaffer and the TUI

One pull request. Handoff id `SWITCH-TRUTH-1`. Fragment `changelog.d/switch-keeps-settings.md`.

### Task A1: Reset the agent mode when a switch opens a chat (SW-1)

**Files:**
- Modify: `internal/terminalbroker/session_mode.go` (success path after `SetTerminalStructuredFor`), and each other
  caller of `SetTerminalStructuredFor` that passes `true` (the late-reply and reconcile adoptions)
- Test: `internal/terminalbroker/session_mode_followup_test.go`

**Interfaces:**
- Consumes: `(*Broker).startAgentMode(uid int64, agent, tool string) string`,
  `(*store.Store).RecordTerminalAgentModeFor(uid int64, session, mode string) error`
- Produces: `func (b *Broker) resetSwitchedAgentMode(uid int64, s store.TerminalSession)`

- [ ] **Step 1: Write the failing test**

```go
func TestSwitchToChatResetsTheAgentModeToTheStartMode(t *testing.T) {
	b, _, uid, agent, _ := switchFixtureCaps(t, func(c *terminalproto.Capabilities) {
		c.ACPAgentMode = true
		for i := range *c.ACPAgents {
			(*c.ACPAgents)[i].Modes = []string{"act", "plan"}
		}
	})
	s := switchChat(t, b, uid, agent)
	if err := b.st.RecordTerminalAgentModeFor(uid, s.ID, "plan"); err != nil {
		t.Fatal(err)
	}
	for _, to := range []string{terminalproto.SessionModeTerminal, terminalproto.SessionModeChat} {
		if err := b.SwitchSessionMode(t.Context(), uid, s.ID, to, true); err != nil {
			t.Fatal(err)
		}
	}
	if got := row(t, b, uid, s.ID).AgentMode; got != "act" {
		t.Fatalf("agent mode after the round trip = %q, want the start mode act", got)
	}
}
```

- [ ] **Step 2: Run it:** `go test ./internal/terminalbroker -run TestSwitchToChatResetsTheAgentModeToTheStartMode -count=1`. Expected: FAIL, `= "plan"`.
- [ ] **Step 3: Implement `resetSwitchedAgentMode`** as the one line the reconnect path has at
  `chat_reattach.go:205`, and call it wherever a row becomes a chat.
- [ ] **Step 4: Run the package:** `go test ./internal/terminalbroker -count=1`. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Reset a chat's agent mode when a switch opens it"`

### Task A2: Roll back a failed switch without replaying the conversation (SW-2)

**Files:**
- Modify: `internal/terminalagent/session_mode.go:131,287-291`
- Test: `internal/terminalagent/session_mode_test.go`

**Interfaces:**
- Produces: `func (a *agentSwitch) startChat(requestID, sessionID, title string, in terminalproto.SessionMode, trust, dropReplay bool) (terminalproto.SessionChanged, error)`.
  It calls `a.chats.openChat(requestID, sessionID, create, dropReplay, false)`. The forward switch to chat passes
  `false`; the rollback after a failed switch to the terminal passes `true`.

- [ ] **Step 1: Write the failing test.** Copy the fixture of `TestSwapRestoresPreviousModeWhenNewStartFails`
  (`session_mode_test.go:333`). Make the fake's `start` emit one replayed user event through `opts.OnEvent` whenever
  `opts.Resume != ""`, as a real `session/load` does.

```go
func TestSwapRollbackDoesNotReplayTheConversation(t *testing.T) {
	h, _, out := testChatHost(t)
	h.sup.start = replayingStart(t) // emits one "user" event when opts.Resume is set
	sw, shells := openSwapChat(t, h)
	shells.createErr = terminalhost.ErrNotRunning
	before := len(out.chatEvents(swapSession))
	for i := 0; i < 3; i++ {
		id := fmt.Sprintf("request-swap-%06d", i+1)
		if _, err := sw.swap(t.Context(), id, swapSession, toTerminal(h.sup.opts.Home)); !errors.Is(err, terminalhost.ErrNotRunning) {
			t.Fatalf("try %d: err = %v", i, err)
		}
		if got := len(out.chatEvents(swapSession)); got != before {
			t.Fatalf("try %d forwarded %d replayed events to the controller", i, got-before)
		}
	}
}
```

  `replayingStart` and `out.chatEvents` are new test helpers beside `fakeChat` and `out.sessionStates`.
- [ ] **Step 2: Run it:** `go test ./internal/terminalagent -run TestSwapRollbackDoesNotReplayTheConversation -count=1`. Expected: FAIL on try 0.
- [ ] **Step 3: Add the `dropReplay` parameter** and pass `true` at the rollback only.
- [ ] **Step 4: Run the package.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Restore a chat after a failed switch without replaying it"`

### Task A3: Check the machine's YOLO switch before anything stops (SW-3)

**Files:**
- Modify: `internal/terminalbroker/session_mode.go` (`switchReady`), `internal/terminalagent/session_mode.go` (`claim`),
  `internal/api/terminal_chat.go` (the mode endpoint's error switch near `:351`)
- Test: `internal/terminalbroker/session_mode_followup_test.go`, `internal/terminalagent/session_mode_test.go`

**Interfaces:**
- Produces: `func (b *Broker) switchReady(s store.TerminalSession, to string, caps terminalproto.Capabilities) error`.
  New rule, either direction: `s.Yolo && !caps.Yolo` returns `ErrYoloRefused`.
- Connector: `claim` returns `terminalhost.ErrYoloRefused` for `in.Yolo` when the machine's consent is off, before
  either side is stopped. The mode endpoint maps `ErrYoloRefused` to the sentence the create uses (`terminal_chat.go:251`).

- [ ] **Step 1: Write the failing tests**

```go
func TestSwitchYoloRefusedWhenTheMachineSwitchIsOff(t *testing.T) {
	b, _, uid, agent, machine := switchFixtureCaps(t, func(c *terminalproto.Capabilities) { c.Yolo = false })
	s := switchChat(t, b, uid, agent)
	if err := b.st.SetSetting("terminal_allow_yolo", "1"); err != nil {
		t.Fatal(err)
	}
	if err := b.st.SetTerminalYoloFor(uid, s.ID, true); err != nil {
		t.Fatal(err)
	}
	before := len(machine.sent())
	if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false); !errors.Is(err, ErrYoloRefused) {
		t.Fatalf("err = %v, want ErrYoloRefused", err)
	}
	if len(machine.sent()) != before || !row(t, b, uid, s.ID).Structured || !b.chatExists(uid, s.ID) {
		t.Fatal("a refused YOLO switch reached the machine or changed the session")
	}
}
```

  Connector: `TestSwapYoloRefusedBeforeEitherSideStops`, from the fixture of `TestSwapRefusedWhileTurnRunning`
  (`:234`), with `h.sup.opts.YoloConsent` returning an error and `toTerminal(...)` carrying `Yolo: true`. Assert
  `errors.Is(err, terminalhost.ErrYoloRefused)`, the chat's snapshot is still `Running`, and `start` was called once.
- [ ] **Step 2: Run both.** Expected: FAIL (the broker test gets `nil`; the connector test finds the chat ended).
- [ ] **Step 3: Implement the two checks and the API case.**
- [ ] **Step 4: Run both packages and `go test ./internal/api -run Mode -count=1`.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Refuse a YOLO switch the machine would refuse before stopping the session"`

### Task A4: Name the real cause when the account's chat is off (SW-4)

**Files:**
- Modify: `internal/terminalbroker/session_mode.go:124-136`, `internal/api/terminal_chat.go` (mode endpoint),
  `web/src/lib/sessions.ts:232`
- Test: `internal/terminalbroker/session_mode_followup_test.go`, `web/src/lib/sessions.test.mjs`

**Interfaces:**
- Broker: a switch **to chat** of a tool whose chat is off returns `ErrChatOff` before capabilities are read. A switch
  **to the terminal** reads `RemoteCapabilitiesRawFor`, so a chat that is running can always leave for its TUI.
- API: the mode endpoint maps `ErrChatOff` exactly as `terminal_chat.go:225` does.
- Web: `switchModeState` drops the `history !== true` clause when `to === 'terminal'` (a running chat proves the
  machine has it; the controller decides). For `to === 'chat'` the browser keeps its rule and the controller's
  sentence is shown when the click is refused.

- [ ] **Step 1: Write the failing tests**

```go
func TestSwitchWithTheChatOffNamesTheSetting(t *testing.T) {
	b, _, uid, agent, _ := switchFixture(t, true)
	s := switchChat(t, b, uid, agent)           // set s.Tool to "claude" through the fixture's row helper
	turnChatOff(t, b, uid, "claude")            // the store call Settings > Agents makes
	if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false); err != nil {
		t.Fatalf("a running chat could not leave for its TUI: %v", err)
	}
	if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeChat, true); !errors.Is(err, ErrChatOff) {
		t.Fatalf("err = %v, want ErrChatOff", err)
	}
}
```

```js
test('a running chat can leave for its TUI though its descriptor is masked', () => {
  const chat = session('s8', 'm-studio', 'Gated', { tool: 'claude', structured: true, state: 'running', acpSessionId: 'c0ffee00-0000-4000-8000-000000000001' })
  const caps = { sessionMode: true, sessionModeAgents: true, tools: ['claude'], acpAgents: [{ tool: 'claude', state: 'unverified' }] }
  assert.equal(switchModeState(chat, caps, false).enabled, true)
})
```

- [ ] **Step 2: Run both.** Expected: FAIL (`ErrSessionModeUnsupported`; `enabled` false).
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/terminalbroker ./internal/api -count=1` and
  `cd web && node --test src/lib/sessions.test.mjs`. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Say a chat is turned off when that is why a switch is refused"`

### Task A5: Carry the effort across a switch (SW-5, effort)

**Files:**
- Modify: `internal/terminalproto/acp.go:450-461`, `internal/terminalproto/features.go`,
  `internal/api/private_control.go`, `internal/agenthealth/agent.go`, `internal/terminalbroker/session_mode.go:159-169`,
  `internal/terminalagent/session_mode.go:287-304`
- Test: the three feature-list tests, `internal/terminalbroker/session_mode_followup_test.go`,
  `internal/terminalagent/session_mode_test.go`

**Interfaces:**
- Produces: `terminalproto.SessionModeEffortFeature = "session-mode-effort-v1"`,
  `Capabilities.SessionModeEffort bool`, `SessionMode.Effort string` (`json:"effort,omitempty"`), valid only when it
  passes `ValidEffort`.
- Broker rule: `in.Effort` is set only when the machine has `SessionModeEffort`, the row has an effort, and the target
  takes it: to the terminal, `terminalproto.ToolTakesEffortLevel(s.Tool, s.Effort)`; to the chat, the machine has
  `ACPLiveControls` (the rule `chat_reattach.go:159-161` uses).
- Connector: `startTerminal` and `startChat` pass `Effort: in.Effort` in their `terminalproto.Create`.

- [ ] **Step 1: Write the failing tests**

```go
func TestSwitchCarriesTheEffortTheTargetTakes(t *testing.T) {
	for _, tc := range []struct {
		name, effort string
		feature      bool
		want         string
	}{
		{"carried", "high", true, "high"},
		{"older machine", "high", false, ""},
		{"no effort on the row", "", true, ""},
		{"a level the TUI has no mapping for", "ultra", true, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, _, uid, agent, machine := switchFixtureCaps(t, func(c *terminalproto.Capabilities) { c.SessionModeEffort = tc.feature })
			s := switchChat(t, b, uid, agent) // the fixture's tool must be one with terminal efforts: use "claude"
			if err := b.st.RecordTerminalControlsFor(uid, s.ID, "", tc.effort); err != nil {
				t.Fatal(err)
			}
			if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false); err != nil {
				t.Fatal(err)
			}
			sent := machine.sent()
			if got := sent[len(sent)-1].Body.(*terminalproto.SessionMode).Effort; got != tc.want {
				t.Fatalf("effort sent = %q, want %q", got, tc.want)
			}
		})
	}
}
```

  Connector: `TestSwapPassesTheEffortToTheSideItStarts`, from `TestSwapChatToTerminalKeepsIDAndReleasesChat` (`:160`):
  with `Effort: "high"` in the switch, the fake shells' recorded `Create.Effort` is `"high"`; and in the other
  direction the fake chat's `acpagent.Options.Effort` is `"high"`.
- [ ] **Step 2: Run them.** Expected: FAIL to compile (`SessionModeEffort` undefined).
- [ ] **Step 3: Add the feature, the field, the broker rule and the two connector lines.** Add the feature name to the
  three feature-list tests.
- [ ] **Step 4: Run** `go test ./internal/terminalproto ./internal/agenthealth ./internal/api ./internal/terminalbroker ./internal/terminalagent -count=1`. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Carry a session's effort across an interface switch"`

### Task A6: Do not hand the TUI what it cannot open (SW-7, SW-8)

**Files:**
- Modify: `internal/terminalbroker/session_mode.go:164-166` and `switchReady`, `internal/terminalproto/agents.go`
- Test: `internal/terminalbroker/session_mode_followup_test.go`

**Interfaces:**
- Produces: `terminalproto.AdapterDefaultModel = "default"`. A switch to the terminal leaves `in.Model` empty when the
  row's model is that token.
- `switchReady`, to the terminal, for every tool but `opencode`: a row whose `CompletedAt` is zero returns
  `ErrSessionModeNoConversation` (the sentence the browser already has for it). OpenCode stores a session at
  `session/new`, so it is exempt.

- [ ] **Step 1: Write the failing tests:** `TestSwitchToTerminalLeavesOutTheAdapterDefaultModel` (row model `default`,
  assert the sent `SessionMode.Model == ""`; row model `sonnet`, assert `"sonnet"`) and
  `TestSwitchToTerminalRefusedBeforeTheFirstFinishedTurn` (a `claude` chat row with `CompletedAt == 0`: assert
  `errors.Is(err, ErrSessionModeNoConversation)`, nothing sent, row still structured; the same row after
  `CompletedAt` is set switches; an `opencode` row with `CompletedAt == 0` switches).
- [ ] **Step 2: Run them.** Expected: FAIL.
- [ ] **Step 3: Implement both rules.**
- [ ] **Step 4: Run the package.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Refuse a switch to the TUI before a chat has a stored turn"`

Record RC-4 before this merges. If the CLI accepts `default`, keep the rule anyway: it is never worse.

### Task A7: Continue with history after an end in the TUI, and restart the queue (SW-10, SW-11)

**Files:**
- Modify: `web/src/lib/sessions.ts:144`, `internal/store/store_terminal.go:1163`,
  `internal/terminalbroker/session_mode.go` (success path to chat)
- Test: `web/src/lib/sessions.test.mjs`, `internal/store/store_terminal_test.go`,
  `internal/terminalbroker/session_mode_followup_test.go`

**Interfaces:**
- `continueChatLaunch` no longer requires `s.structured`; it still requires a closed state, a chat tool and an
  `acpSessionId` (which only a session that began as a chat ever has).
- The store's continue query drops `structured=1` and keeps every other condition.
- A successful switch to chat calls `b.startChatQueue(uid, s.ID)`, as `chat_reattach.go:207` does.

- [ ] **Step 1: Write the failing tests**

```js
test('a chat that ended in its TUI still continues with history', () => {
  const ended = session('s9', 'm-studio', 'Ended in TUI', { tool: 'cline', structured: false, state: 'exited', acpSessionId: '1764950000000_abcde_cli', dir: '/home/u/reet' })
  assert.deepEqual(continueChatLaunch(ended), { tool: 'cline', structured: true, resumeAcp: '1764950000000_abcde_cli', dir: '/home/u/reet' })
})
```

  Store: `TestContinueFindsAChatThatEndedAsATerminal` beside the existing test of that query. Broker:
  `TestSwitchToChatStartsTheQueueWorker`, from the reconnect test that asserts the same after `ReattachChat`.
- [ ] **Step 2: Run them.** Expected: FAIL (`null`; no row; no worker).
- [ ] **Step 3: Implement the three changes.**
- [ ] **Step 4: Run** the three test files. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Offer continue with history to a chat that ended in its TUI"`

### Task A8: Say what a switch does (SW-6, SW-13, SW-15, SW-16)

**Files:**
- Modify: `web/src/lib/sessions/SwitchModeDialog.svelte:53-64`, `web/src/lib/sessions/SessionScreen.svelte:231,440,477,565`,
  `web/src/lib/terminal/TerminalWorkspace.svelte:229`, `internal/terminalbroker/native_view.go:31-33`,
  `internal/api/terminal_chat.go:351`, `internal/terminalbroker/session_mode.go:25`
- Test: `web/tests/sessions.e2e.mjs` (the dialog cases near `:1265`), `internal/terminalbroker/native_view_test.go`

**Copy, exact:**
- Dialog, to Gaffer, delete: "A Gaffer session ends if reet on the machine restarts; the {agentTui} keeps running
  through that."
- Dialog, to Gaffer, add when the row has a model: "Gaffer opens on {model}, the model this chat last used in Gaffer.
  A model chosen in the {agentTui} is not kept."
- Dialog, either way, add when the session is a Factory worker (the same test `SessionActions.svelte:101` uses): "The
  Factory is following this session. Switching stops that until you resume the pipeline."
- Header reason, any agent but OpenCode: "{Agent} has no shared terminal view. Click to restart it in the {agentTui}."
- Header reason, OpenCode without the view: "The shared terminal view needs OpenCode 1.19.5 on the machine. Click to
  restart it in the OpenCode TUI."
- Trust refusal, both files: "This folder has agent plugins. Start only in a folder you trust."
- `native_view.go`: when the machine answers `Available: false` with no reason, the controller sets `Reason` to the
  OpenCode sentence above without its last sentence.

- [ ] **Step 1: Write the failing tests:** in `native_view_test.go`,
  `TestNativeViewUnavailableOnTheMachineCarriesAReason` (the fake machine answers `NativeViewResult{}`; assert the
  result's `Reason` starts "The shared terminal view needs OpenCode"). In `sessions.e2e.mjs`, extend the Codex dialog
  case: the dialog does not contain "ends if reet", and for a row with model `gpt-5.5` it contains "Gaffer opens on
  gpt-5.5".
- [ ] **Step 2: Run them.** Go: FAIL. Browser suite: build, preview and run as AGENTS.md describes; FAIL.
- [ ] **Step 3: Change the copy and the controller's reason.**
- [ ] **Step 4: Run both; check the dialog in light and dark at 390 px and desktop.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Say what an interface switch keeps and what it stops"`, then add the
  workstream's handoff entry and fragment and commit `Add the notes for the switch fixes`.

---

# Workstream B: presetting model and effort

One pull request. Handoff id `PRESET-PARITY-1`. Fragment `changelog.d/presets-honoured.md`.

### Task B1: Continue keeps the session's effort (PRE-1, RUN-1)

**Files:**
- Modify: `web/src/lib/sessions.ts:136,143-151`
- Test: `web/src/lib/sessions.test.mjs`

**Interfaces:**
- `continueLaunch` keeps `s.effort` when the agent's terminal table has it: the catalogue entry's `effort` and
  `moreEfforts`, the test `effortChoices(tool, true)` makes. Read `CATALOGUE` through an import `sessions.ts` already
  has; if a new import is needed, extend the test file's import rewrite the way it rewrites `./catalogue`.
- `continueChatLaunch` gains `'effort'` in its `Pick` and sets `launch.effort = s.effort` when it is not empty.

- [ ] **Step 1: Write the failing tests**

```js
test('continue keeps an effort beyond high for an agent that takes it', () => {
  const exited = session('s7', 'm-studio', 'Deep', { tool: 'claude', dir: '/home/u/reet', state: 'exited', exitCode: 0, effort: 'xhigh' })
  assert.equal(continueLaunch(exited, projects).effort, 'xhigh')
  assert.equal(continueLaunch({ ...exited, tool: 'codex' }, projects).effort, undefined)
})

test('continue with history keeps the chat effort', () => {
  const closed = session('s10', 'm-studio', 'Chat', { tool: 'codex', structured: true, state: 'ended', acpSessionId: '0190a5c8-0000-7000-8000-000000000001', effort: 'high' })
  assert.equal(continueChatLaunch(closed).effort, 'high')
})
```

- [ ] **Step 2: Run:** `cd web && node --test src/lib/sessions.test.mjs`. Expected: FAIL (`undefined`).
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run again.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Keep a session's effort when it is continued"`

### Task B2: Three refusals, three sentences (PRE-2)

**Files:**
- Modify: `internal/terminalbroker/broker.go:1142-1160` and the file that declares `ErrLaunchOptionUnsupported`,
  `internal/api/terminal.go:445-449`, `internal/projectrun/run.go:665-671`, `internal/api/gaffer_outcomes.go:815-841`
- Test: `internal/terminalbroker/broker_test.go`, `internal/api/terminal_test.go`

**Interfaces:**
- Produces: `terminalbroker.ErrLaunchOptionNeedsReet` (the machine's reet has not negotiated the feature the option
  needs: `ACPStartOptions`, `ACPProvider` for a Cline chat, `EffortLevels`) and `terminalbroker.ErrLaunchToolTooOld`
  (the controller's own checks passed and the machine still answered "launch option unsupported", which only the
  agent's version floor produces). `ErrLaunchOptionUnsupported` is left for an option the agent has no mapping for.
- Sentences: needs reet, "Update reet on that machine to use that option." (code `launch_option_needs_update`); tool
  too old, "Update {Agent} on that machine to use that option." (code `launch_tool_too_old`); unsupported, "That agent
  doesn't take that option." (code unchanged). All three are 409. A machine without `agents-v2` keeps today's answer.
- No wire change: the mapping from the machine's answer to `ErrLaunchToolTooOld` is made where the broker's create
  receives it.

- [ ] **Step 1: Write the failing test**

```go
func TestCreateRefusalsNameTheRealFix(t *testing.T) {
	for _, tc := range []struct {
		name string
		caps func(*terminalproto.Capabilities)
		in   terminalproto.Create
		want error
	}{
		{"effort beyond high on an older machine", func(c *terminalproto.Capabilities) { c.EffortLevels = false },
			terminalproto.Create{Tool: "claude", Effort: "max"}, ErrLaunchOptionNeedsReet},
		{"chat effort on an older machine", func(c *terminalproto.Capabilities) { c.ACPStartOptions = false },
			terminalproto.Create{Tool: "codex", Structured: true, Effort: "high"}, ErrLaunchOptionNeedsReet},
		{"an effort the agent has no mapping for", nil,
			terminalproto.Create{Tool: "opencode", Effort: "high"}, ErrLaunchOptionUnsupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, uid, agent := createFixture(t, tc.caps) // the fixture the existing create refusal tests use
			if _, _, err := b.CreateSession(t.Context(), uid, agent, ID(), tc.in); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}
```

  And `TestCreateRefusedByTheMachineForItsVersionSaysUpdateTheAgent`: the fake machine answers the create with the
  wire error `ErrLaunchOptionUnsupported` maps from; assert `errors.Is(err, ErrLaunchToolTooOld)`. In
  `internal/api/terminal_test.go`, `TestLaunchRefusalSentences` asserts the three codes and sentences, with
  "Update Codex on that machine to use that option." for a Codex launch.
- [ ] **Step 2: Run them.** Expected: FAIL to compile.
- [ ] **Step 3: Add the two errors, return them, and map all three in the API, project runs and Factory stages.**
- [ ] **Step 4: Run** `go test ./internal/terminalbroker ./internal/api ./internal/projectrun -count=1`. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Tell a refused launch option's real fix"`

### Task B3: The backlog composer honours the favourite default (PRE-3)

**Files:**
- Modify: `web/src/lib/home/SessionComposer.svelte:86-89,306`
- Test: the browser suite that drives the Home composer (find it with `grep -l SessionComposer web/tests`)

**Interfaces:**
- The composer passes `favouriteDefault` to `resolveLaunchDefaults` exactly as `web/src/lib/launchBar.ts:121-126`
  does, and on an agent change re-resolves for the new agent instead of blanking model and effort.

- [ ] **Step 1: Write the failing browser case:** with a favourite marked default for Codex (model `gpt-5.5`, effort
  `high`) and a project default of another model, choosing Codex in the backlog composer shows `gpt-5.5` and `high`;
  changing the agent to Claude Code and back shows them again.
- [ ] **Step 2: Build, preview, run the suite.** Expected: FAIL (the project's model is shown; fields blank after the change).
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run the suite and `npm run check`.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Use the favourite default in the backlog composer"`

### Task B4: Cline's default source goes with every Gaffer start (PRE-4)

**Files:**
- Modify: `web/src/lib/terminal/launchOptions.ts`, `web/src/lib/StartAgentDialog.svelte:163-180,634`,
  `web/src/lib/launchBar.ts`, `web/src/lib/home/SessionComposer.svelte`, `internal/api/session_backlog.go:116-124`
- Test: `web/src/lib/launchBar.test.mjs`, `internal/api/session_backlog_test.go`

**Interfaces:**
- Produces: `export function launchSource(tool: string, structured: boolean, caps: Capabilities | undefined, source: string): string`
  in `launchOptions.ts`. It returns `source` only when `tool === 'cline'`, `structured` is true and
  `caps?.acpProvider === true`; otherwise `''`. The dialog's `sourceShown && chosenSource` becomes a call to it, and
  the launch bar and backlog composer call it with the source their resolved defaults hold.
- Backlog API: an item may carry `provider`; it is accepted only for a structured item whose tool passes
  `terminalproto.ToolTakesProvider`, else 422 with field `provider`.

- [ ] **Step 1: Write the failing tests**

```js
test('a Cline Gaffer start from the launch bar carries the default source', () => {
  const caps = { acpProvider: true, acpStartOptions: true }
  assert.equal(launchSource('cline', true, caps, 'openrouter'), 'openrouter')
  assert.equal(launchSource('cline', false, caps, 'openrouter'), '')
  assert.equal(launchSource('codex', true, caps, 'openrouter'), '')
  assert.equal(launchSource('cline', true, {}, 'openrouter'), '')
})
```

  Extend the launch bar's request test (`launchBar.test.mjs:91-98`) to assert `provider: 'openrouter'` on a Cline
  Gaffer request. Go: `TestBacklogItemTakesAProviderOnlyForAClineChat`.
- [ ] **Step 2: Run them.** Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the two files and `go test ./internal/api -run Backlog -count=1`. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Send Cline's default source with every Gaffer start"`

### Task B5: Offer a chat effort only where the chat has one (PRE-5)

**Files:**
- Modify: `internal/terminalproto/agents.go`, `web/src/lib/catalogue.ts`, `web/src/lib/terminal/launchOptions.ts:17-23`,
  `internal/terminalbroker/broker.go:1142`, `web/src/lib/launchBar.ts:64-68`,
  `web/src/lib/StartAgentDialog.svelte:219-220` (the two stale comments)
- Test: `internal/terminalproto/agents_test.go`, `web/src/lib/launchBar.test.mjs`, `internal/terminalbroker/broker_test.go`

**Interfaces:**
- Produces: `func terminalproto.ChatTakesEffort(tool string) bool`, false for `cline` and for a tool with no chat,
  true for the others. Mirrored in `CATALOGUE` as `chatEffort: false` on the Cline entry.
- `launchEfforts(tool, caps, true)` returns `['']` when the catalogue entry has `chatEffort === false`. The fallback
  list stays for an agent whose session may report levels its descriptor does not list (OpenCode).
- Broker create: `in.Structured && in.Effort != "" && !terminalproto.ChatTakesEffort(in.Tool)` returns
  `ErrLaunchOptionUnsupported` before a session is reserved.

- [ ] **Step 1: Write the failing tests**

```go
func TestChatTakesEffort(t *testing.T) {
	for tool, want := range map[string]bool{"claude": true, "codex": true, "opencode": true, "antigravity": true, "cline": false, "copilot": false} {
		if got := ChatTakesEffort(tool); got != want {
			t.Errorf("ChatTakesEffort(%q) = %v, want %v", tool, got, want)
		}
	}
}
```

```js
test('a Cline Gaffer start offers no effort and drops a default one', () => {
  const caps = { acpStartOptions: true, acpAgents: [{ tool: 'cline', state: 'available' }] }
  assert.deepEqual(launchEfforts('cline', caps, true), [''])
})
```

  Broker: add the case `{"a chat effort for an agent whose chat has none", nil, Create{Tool: "cline", Structured: true, Effort: "high"}, ErrLaunchOptionUnsupported}`
  to Task B2's table.
- [ ] **Step 2: Run them.** Expected: FAIL.
- [ ] **Step 3: Implement, and correct the two comments that say Cline's effort is dropped.**
- [ ] **Step 4: Run** the three files. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Stop offering an effort to a chat that has none"`

### Task B6: A default keeps a chat level, and Make default says when it kept nothing (PRE-6, RUN-5)

**Files:**
- Modify: `internal/api/model_favourites.go:143`, `web/src/lib/terminal/ChatPane.svelte:169`
- Test: `internal/api/model_favourites_test.go`, the chat browser suite for the agent (`web/tests/chat-claude.e2e.mjs`)

**Interfaces:**
- A default effort is accepted when `terminalproto.ValidEffort(effort)` and either
  `terminalproto.ToolTakesEffortLevel(tool, effort)` or `terminalproto.ChatTakesEffort(tool)`. Each start already
  drops a default its interface does not offer (`launchEfforts`, `effortChoices`).
- Make default compares the saved favourite's effort with the one it sent; when they differ it shows the notice
  "Saved the model as the default. reet could not keep {effort} as a default for {Agent}."

- [ ] **Step 1: Write the failing test:** `TestFavouriteDefaultKeepsAChatOnlyEffort`: saving `{tool: "codex", model: "gpt-5.5", effort: "xhigh", default: true}`
  returns 200 and the stored favourite's effort is `xhigh`; `{tool: "copilot", effort: "xhigh"}` is still refused.
- [ ] **Step 2: Run:** `go test ./internal/api -run TestFavouriteDefaultKeepsAChatOnlyEffort -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement both.**
- [ ] **Step 4: Run** `go test ./internal/api -run Favourite -count=1` and the chat suite. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Let a default keep an effort only a chat offers"`

### Task B7: The backlog API and saved prompts refuse what an agent cannot take (PRE-9, PRE-10)

**Files:**
- Modify: `internal/api/session_backlog.go:116-124`, the saved-prompts handler and its store file (find with
  `grep -rn terminal_prompts internal/store internal/api`)
- Test: `internal/api/session_backlog_test.go`, the saved-prompts test file

**Interfaces:**
- Backlog: a terminal item's effort must pass `terminalproto.ToolTakesEffortLevel(tool, effort)`; else 422, field
  `effort`, "That agent doesn't take that effort."
- Saved prompts: `agent` must be empty or pass `terminalproto.ValidToolV2`; `effort` must be empty or pass
  `ValidEffort`. A one-time store step sets `agent=''` where it names a retired tool (`retiredTools`), as the other
  tables already do.

- [ ] **Step 1: Write the failing tests:** `TestBacklogRefusesAnEffortTheAgentHasNoMappingFor` (`opencode` with
  `high`: 422) and `TestSavedPromptRefusesAnUnknownAgent` (`agent: "gemini"`: 422), and
  `TestRetiredAgentIsClearedFromSavedPrompts` (a row inserted with `gemini` reads back with an empty agent after open).
- [ ] **Step 2: Run them.** Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/api ./internal/store -count=1`. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Refuse a backlog effort or saved-prompt agent that cannot run"`

### Task B8: One agent table, checked (PRE-14, PRE-15)

**Files:**
- Modify: `mcp/src/server.ts:146,153`, `internal/api/mcp_tools.json` (regenerated), `internal/gaffer/outcome_effort.go:24`
- Test: `internal/terminalhost/catalogue_test.go`, a new Go test that transpiles `web/src/lib/catalogue.ts` (copy the
  transpile helper from an existing test that reads `web/src/lib/api.ts`; find one with
  `grep -rln "web/src/lib/api.ts" internal`), `mcp/test`, `internal/gaffer/outcome_effort_test.go`

**Interfaces:**
- `TestWebCatalogueMatchesTheLaunchTable`: for every enabled entry of `launchAgents`, the web `CATALOGUE` has the same
  id, the same terminal effort levels (basic plus `moreEfforts`), and `chatEffort` equal to `ChatTakesEffort`.
- `TestEveryLaunchEffortHasArguments`: for every tool and level `ToolTakesEffortLevel` accepts,
  `terminalhost.Catalogue`'s `EffortArgs` has that key, and the argv for Claude Code's `xhigh` and `max` is
  `--effort xhigh` and `--effort max`.
- MCP: the two `agent` enums become `['claude','codex','opencode','cline','antigravity']`. Copilot stays out: it has
  no chat.
- Factory: `effortLadder` gains `ultra` above `max`, so a stage asked for `ultra` is ordered, not unknown.

- [ ] **Step 1: Write the four tests.** `TestEffortLadderOrdersUltraAboveMax` asserts the ladder's index of `ultra`
  is one more than `max`'s.
- [ ] **Step 2: Run them.** Expected: the two table tests PASS or FAIL on real mismatches (fix the table, not the
  test); the MCP and ladder tests FAIL.
- [ ] **Step 3: Implement; regenerate `mcp_tools.json` with the command its header names.**
- [ ] **Step 4: Run** `go test ./internal/terminalhost ./internal/terminalproto ./internal/gaffer ./internal/api -count=1`
  and `cd mcp && npm test`. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Check the web agent table against the launch table"`, then the workstream's
  notes.

---

# Workstream C: changing model, effort and source while a session runs

One pull request. Handoff id `LIVE-CONTROLS-KEPT-1`. Fragment `changelog.d/cline-source-kept.md`.

### Task C1: Keep Cline's source with the session (RUN-2, SW-5 source)

**Files:**
- Create: `internal/store/store_terminal_provider.go` (column and recorder, in the shape of
  `internal/store/store_title_origin.go`)
- Modify: `internal/store/store_terminal.go` (`TerminalSession`, its select), `internal/terminalbroker/broker.go:1322-1329`
  (create), `internal/terminalbroker/chat_controls.go:59-67`, `internal/terminalbroker/chat_reattach.go:159-161`,
  `internal/terminalbroker/session_mode.go`, `internal/terminalproto/acp.go` (`ChatReattach`, `SessionMode`),
  `internal/terminalproto/features.go` and the feature lists, `internal/terminalagent/chat_registry.go`,
  `internal/terminalagent/chat_reattach.go:75`, `internal/terminalagent/session_mode.go`,
  `internal/acpagent/session.go:441`, `web/src/lib/sessions.ts:143-151`, `web/src/lib/terminal/api.ts` (the session type)
- Test: `internal/store/store_terminal_provider_test.go`, `internal/terminalbroker/chat_controls_test.go`,
  `internal/terminalbroker/chat_reattach_test.go`, `internal/acpagent/cline_test.go`, `web/src/lib/sessions.test.mjs`

**Interfaces:**
- Produces: column `provider TEXT NOT NULL DEFAULT ''` on `terminal_sessions`; `TerminalSession.Provider string`
  (`json:"provider"`); `func (s *Store) RecordTerminalProviderFor(uid int64, session, provider string) error`, limited
  to a chat row like the other recorders.
- Produces: `terminalproto.ACPProviderKeepFeature = "acp-provider-keep-v1"`, `Capabilities.ACPProviderKeep bool`,
  `ChatReattach.Provider string` and `SessionMode.Provider string` (both `omitempty`, valid only for a tool that
  passes `ToolTakesProvider`). The broker sets them only for a machine with `ACPProviderKeep`.
- The create records `in.Provider`. A read or set whose answer carries an option of category `provider` records its
  current value.
- Connector: the restart record gains `Provider`; a load with a provider applies it before the model (the order
  `TestClineAppliesAChosenProviderBeforeTheModel` pins for a new session) instead of skipping it at `session.go:441`.
- Web: `continueChatLaunch` adds `provider` when the row has one.

- [ ] **Step 1: Write the failing tests**

```go
func TestRecordTerminalProviderIsKeptOnAChatRowOnly(t *testing.T) {
	st, uid, chat, shell := chatAndShellRows(t) // one structured row, one terminal row
	if err := st.RecordTerminalProviderFor(uid, chat, "openrouter"); err != nil {
		t.Fatal(err)
	}
	_ = st.RecordTerminalProviderFor(uid, shell, "openrouter")
	if s, _ := st.TerminalSessionFor(uid, chat); s.Provider != "openrouter" {
		t.Fatalf("chat provider = %q", s.Provider)
	}
	if s, _ := st.TerminalSessionFor(uid, shell); s.Provider != "" {
		t.Fatalf("terminal provider = %q, want none", s.Provider)
	}
}
```

  `TestReattachSendsTheSourceOnlyToAMachineThatKeepsIt` (with and without `ACPProviderKeep`: the sent
  `ChatReattach.Provider` is `"openrouter"` and `""`); `TestControlsReadBackRecordsTheSource`;
  `TestClineLoadAppliesTheKeptProviderBeforeTheModel` (from `TestClineAppliesAChosenProviderBeforeTheModel`, with
  `opts.Resume` set); and in `sessions.test.mjs` a `continueChatLaunch` case asserting `provider: 'openrouter'`.
- [ ] **Step 2: Run them.** Expected: FAIL to compile.
- [ ] **Step 3: Implement store, wire, controller, connector and web in that order,** one commit each is fine.
- [ ] **Step 4: Run** `go test ./internal/store ./internal/terminalproto ./internal/agenthealth ./internal/api ./internal/terminalbroker ./internal/terminalagent ./internal/acpagent -count=1`
  and the web test. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Keep a Cline chat's source through reconnect, restart, continue and switch"`

### Task C2: A failed set clears only what was sent, and only after sending (RUN-3)

**Files:**
- Modify: `internal/terminalbroker/chat_controls.go:45-49`
- Test: `internal/terminalbroker/chat_controls_test.go`

**Interfaces:**
- On a call error for a `set`: when the request was never written to the machine (the error `callWithin` returns
  before the write, `ErrOffline`), the row is left alone. Otherwise only the field the set named is cleared: a model
  set keeps the stored effort, an effort set keeps the stored model.

- [ ] **Step 1: Write the failing tests:** `TestFailedSetBeforeSendingKeepsTheStoredControls` (the peer is gone
  before the call: the row's model and effort are unchanged) and `TestLostAckClearsOnlyTheFieldThatWasSet` (the fake
  machine never answers a model set: the row's model is empty, its effort is still `high`).
- [ ] **Step 2: Run them.** Expected: FAIL (both fields empty in both).
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run the package.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Clear only the control whose change was lost"`

### Task C3: The restart record follows what the agent reports (RUN-4)

**Files:**
- Modify: `internal/terminalagent/chat_registry.go`, `internal/terminalagent/chat.go` (where a `config_option_update`
  event is forwarded)
- Test: `internal/terminalagent/chat_registry_test.go`

**Interfaces:**
- When the agent reports a new current value for its model or thought-level option outside a set reet made, the
  chat's restart record is rewritten with it, through the same function a confirmed set uses.

- [ ] **Step 1: Write the failing test:** `TestRegistryFollowsAModelTheAgentChangedItself`: the fake chat emits a
  model option update to `opus`; the record read back from disk has `Model == "opus"`.
- [ ] **Step 2: Run it.** Expected: FAIL (the record keeps the start model).
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run the package.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Record a model the agent changed itself for the next restart"`

### Task C4: Small truths (RUN-6, RUN-8, RUN-9)

**Files:**
- Modify: `internal/terminalbroker/broker.go` (structured create), `internal/api/terminal.go`,
  the web helper that renders a session's model (find with `grep -rn "session.model" web/src/lib/sessions`),
  `internal/acpagent/antigravity.go`
- Test: `internal/terminalbroker/broker_test.go`, `internal/api/terminal_test.go`, `web/src/lib/sessions.test.mjs`,
  `internal/acpagent/antigravity_test.go`

**Interfaces:**
- A structured create for a tool that fails `terminalproto.ReviewedChatTool` returns a new
  `terminalbroker.ErrNoChatForTool`; the API answers 422, code `no_chat_for_tool`, "{Agent} has no Gaffer chat. Start
  it in its TUI."
- The model label shown for `terminalproto.AdapterDefaultModel` is "Agent default".
- Antigravity gains `Reattach: true` once RC-12 is recorded; its test loads a stored id on the fake adapter.

- [ ] **Step 1: Write the failing tests:** `TestStructuredCreateForAnAgentWithNoChatSaysSo` (Copilot),
  `TestLaunchRefusalSentences` gains the Copilot case, a web test that the label of `default` is "Agent default", and
  `TestAntigravityReattachesAStoredChat`.
- [ ] **Step 2: Run them.** Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the four packages. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Say an agent has no Gaffer chat instead of asking for an update"`, then the
  workstream's notes.

RUN-7 (options declared and never controllable) is left: changing a descriptor's category would make an older
controller reject the descriptor. Workstream G corrects the comments.

---

# Workstream D: usage

One pull request for D1 to D6. Handoff id `USAGE-TRUTH-1`. Fragment `changelog.d/usage-totals.md`. D7 to D9 are
separate and wait for decisions.

### Task D1: Accept usage only from the machine that runs the session (USE-9)

**Files:**
- Modify: `internal/terminalbroker/broker.go:695-702`
- Test: `internal/terminalbroker/broker_test.go`

**Interfaces:**
- A usage event is stored only when `TerminalSessionFor(uid, m.SessionID)` succeeds and that row's `AgentID` is the
  reporting peer's machine id.

- [ ] **Step 1: Write the failing test:** `TestUsageFromAnotherMachineOfTheAccountIsDropped`: two connected machines
  of one account; machine B reports usage for machine A's session; the session's stored totals stay zero. The same
  report from machine A is stored.
- [ ] **Step 2: Run it.** Expected: FAIL (B's report is stored).
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run the package.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Take a session's usage only from the machine that runs it"`

### Task D2: Factory totals survive send-back, backup retry and failover (USE-20)

**Files:**
- Modify: `internal/store/store_gaffer_outcomes.go:89-92` (`GafferOutcomeStage`), `internal/gaffer/outcome_manage.go:876-886`
  and the two other places a stage is rebuilt for a new attempt (backup retry, usage-limit failover; find with
  `grep -n "State: \"pending\", RequestID" internal/gaffer`), `internal/gaffer/outcome_usage.go` (the pipeline total)
- Test: `internal/gaffer/outcome_usage_test.go` (new)

**Interfaces:**
- Produces on `GafferOutcomeStage`: `EarlierInputTokens`, `EarlierOutputTokens`, `EarlierCachedTokens int64` (JSON
  `earlierInputTokens` and so on, `omitempty`): what earlier attempts of this stage used.
- Produces: `func carriedUsage(prev store.GafferOutcomeStage) (in, out, cached int64)`, returning
  `prev.Earlier* + prev.Agent*`. Each rebuild sets the new stage's `Earlier*` from it.
- The pipeline total and the MCP stage view add `Earlier*` to `Agent*`.

- [ ] **Step 1: Write the failing test**

```go
func TestSendingAStageBackKeepsWhatItAlreadyUsed(t *testing.T) {
	o := outcomeWithOneDoneStage(t) // the fixture the send-back tests use
	stage := &o.Sessions[0].Stages[0]
	stage.AgentInputTokens, stage.AgentOutputTokens, stage.AgentCachedTokens, stage.AgentUsageReported = 1000, 200, 300, true
	sendBack(t, o, 0)
	got := o.Sessions[0].Stages[0]
	if got.EarlierInputTokens != 1000 || got.EarlierOutputTokens != 200 || got.EarlierCachedTokens != 300 {
		t.Fatalf("earlier usage after send-back = %+v", got)
	}
	// The pipeline total outcome_usage.go computes still holds the first attempt.
	if in, out, cached := pipelineTokens(o); in != 1000 || out != 200 || cached != 300 {
		t.Fatalf("pipeline total = %d/%d/%d, want the first attempt's", in, out, cached)
	}
}
```

  `pipelineTokens` is a test helper that calls the function in `outcome_usage.go` that sums a pipeline's stages.
  Add `TestBackupRetryKeepsWhatTheFirstTryUsed` and `TestFailoverKeepsWhatTheFirstTryUsed` on the same shape.
- [ ] **Step 2: Run them.** Expected: FAIL to compile.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/gaffer ./internal/store -count=1`. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Keep a stage's earlier tokens when it is done again"`

### Task D3: Antigravity's "Other models" windows count (USE-16)

**Files:**
- Modify: `internal/terminalproto/accounts.go`, `internal/agentaccounts/antigravity.go:183-192`,
  `internal/gaffer/outcome_balance.go:62-78`
- Test: `internal/gaffer/outcome_balance_test.go`, `internal/agentaccounts/antigravity_test.go`

**Interfaces:**
- Produces: `terminalproto.AccountLimitOtherModels = "Other models"` (the reader's constant moves here), and the
  reader labels its two Gemini windows `"Gemini"`.
- Balance rule: a window labelled `AccountLimitOtherModels` applies to a model that no other labelled window of the
  same account matches. Unlabelled windows apply to every model, as now.

- [ ] **Step 1: Write the failing test:** `TestOtherModelsWindowAppliesToAModelNoWindowNames`: an Antigravity account
  with a `Gemini` window at 10% used and an `Other models` window at 95% used; a stage on `claude-sonnet-5` reads 5%
  left, a stage on `gemini-3-pro` reads 90% left.
- [ ] **Step 2: Run it.** Expected: FAIL (the non-Gemini stage reads unknown or 90).
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** both packages. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Count Antigravity's other-model limits when balancing"`

### Task D4: Plan balancing refreshes its own readings (USE-17)

**Files:**
- Modify: `internal/gaffer/outcome_balance.go` (where a reading older than `balanceFreshFor` is skipped),
  `internal/api/accounts.go:181,224` (`readMachineAccounts`), the place `internal/api` hands the Factory its
  dependencies
- Test: `internal/gaffer/outcome_balance_test.go`

**Interfaces:**
- Produces in `internal/gaffer`: `type AccountRefresher func(ctx context.Context, uid int64, machine string) error`,
  set by `internal/api` to a function that calls `readMachineAccounts`. Before judging a stage, the balancer calls it
  once for each connected machine whose newest reading is older than 30 minutes, at most once per machine per 10
  minutes, and ignores its error (an old reading is then used as now).

- [ ] **Step 1: Write the failing test:** `TestBalancingRefreshesAStaleReadingOnce`: a reading two hours old; the
  balancer is asked twice within a minute; the refresher was called exactly once with that machine.
- [ ] **Step 2: Run it.** Expected: FAIL to compile.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/gaffer ./internal/api -count=1`. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Refresh plan readings before the Factory balances on them"`

### Task D5: Forget the context size when the model changes (USE-10)

**Files:**
- Modify: `internal/store/store_terminal_usage.go`, `internal/terminalbroker/chat_controls.go:59-67`
- Test: `internal/store/store_terminal_usage_test.go`, `internal/terminalbroker/chat_controls_test.go`

**Interfaces:**
- Produces: `func (s *Store) ClearTerminalSessionContext(uid int64, session string) error`, setting context used and
  size to zero and leaving the token totals.
- A confirmed set whose read-back model differs from the stored one calls it.

- [ ] **Step 1: Write the failing tests:** `TestClearingContextKeepsTheTokenTotals` and
  `TestAConfirmedModelChangeForgetsTheContextSize`.
- [ ] **Step 2: Run them.** Expected: FAIL to compile.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** both packages. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Forget a chat's context size when its model changes"`

### Task D6: Say what each figure is (USE-3, USE-4, USE-5, USE-11)

**Files:**
- Modify: `docs/usage.md:48-56`, the Usage page's column header for cached tokens (`web/src/lib/UsagePage.svelte`,
  `web/src/lib/usage.ts`), `docs/factory.md:419-420`
- Test: the Usage browser suite (`grep -l "/usage" web/tests`)

**Copy, exact:**
- Column header: "Cached (read and written)".
- `docs/usage.md`: replace the "Only chats report" line with: "Only chats report. Claude Code, Codex and OpenCode
  report tokens in a chat. A Cline chat reports none; Cline's figures here come from Cline's own history on the
  controller's host. Whether a Google Antigravity chat reports is not measured. Plain terminals, GitHub Copilot and
  machines whose reet does not report usage count nothing."
- Add: "A chat's input does not include cached tokens. Cline's and Ollama's history figures do." and "A turn that
  ends in an error or a timeout reports no tokens."

Record RC-8 first and word the Antigravity sentence from its result.

- [ ] **Step 1: Change the browser suite's expected header.** Run it. Expected: FAIL.
- [ ] **Step 2: Change the header and the docs.**
- [ ] **Step 3: Run the suite; check 390 px and desktop, light and dark.** Expected: PASS.
- [ ] **Step 4: Commit:** `git commit -m "Say what the usage figures include"`, then the workstream's notes.

### Task D7 (Decision 5): Keep the cost and reasoning tokens an agent reports (USE-6)

Only if the owner wants a price shown. Outline, to be planned in full then: feature `acp-usage-v2` carrying
`ThoughtTokens int64`, `CostMicros int64` and `CostCurrency string` on `terminalproto.ACPUsage`; the connector reads
`thoughtTokens` from the prompt result and `cost` from `usage_update`; the store **replaces** a session's cost (it is
a running total) and **adds** reasoning tokens; the Usage page shows cost only for agents that report one, labelled
"as reported by the agent".

### Task D8 (Decision 2): Usage for terminal sessions (USE-8)

Only if wanted. Each agent leaves a record on the machine: Claude Code `stats-cache.json` and its status-line input,
Codex rollout files' `TokenCountEvent`, OpenCode `opencode.db`, Cline `sessions.db`, Copilot `--usage-output-file`.
The readers must run on the machine (today's history readers read the controller's host only, USE-19). Needs its own
plan and a probe per agent.

### Task D9: Usage by model, machine and project (USE-14)

**Files:**
- Modify: `internal/store/store_usage.go`, `internal/api/usage.go`, `web/src/lib/UsagePage.svelte`, `web/src/lib/usage.ts`
- Test: `internal/store/store_usage_test.go`, `internal/api/usage_test.go`

**Interfaces:**
- Produces: `type UsageGroup struct { Key, Name string; Input, Output, Cached, Turns int64 }` and
  `func (s *Store) UsageGroupsFor(uid int64, from, to time.Time, by string) ([]UsageGroup, error)` with `by` one of
  `agent`, `model`, `machine`, `project`; any other value is `ErrInvalid`. Ranges are half-open, as
  `TestUsageRangesAreHalfOpenAndOldEventsArePruned` pins.
- `GET /api/v2/usage` takes `by` (default `agent`) and returns `groups`.

- [ ] **Step 1: Write the failing test:** `TestUsageGroupsByModelMachineAndProject`, from the fixture of
  `TestUsageAggregatesPerAgentAndSessionWithGafferAndFactory` (`store_usage_test.go:166`): the same events grouped
  four ways; each grouping's sums equal the ungrouped total.
- [ ] **Step 2: Run it.** Expected: FAIL to compile.
- [ ] **Step 3: Implement the store function, the parameter, and a "Group by" control on the page.**
- [ ] **Step 4: Run** both packages and the Usage suite. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Group usage by model, machine or project"`

---

# Workstream E: following upstream

One pull request per task; each waits for its real-agent check.

### Task E1: A Claude chat starts in `default` whatever the adapter prefers (UP-1)

**Files:**
- Modify: `internal/acpagent/claude.go:20-23`, the fake adapter the Claude tests run (`claudeOptions`'s scenarios)
- Test: `internal/acpagent/claude_test.go`

**Interfaces:**
- `ClaudeCandidate` gains `StartMode: "default"` and keeps `RequireMode: "default"`: a session reported in another
  mode is switched to `default` and refused unless the switch reads back (`session.go:410-423`). This asks at least as
  much as today.
- The comment becomes: "default is the adapter's Manual mode, which asks before changes. From 0.101.0 the adapter can
  start in auto; reet switches to default and refuses the chat unless the adapter confirms it."

- [ ] **Step 1: Write the failing tests**

```go
func TestClaudeSwitchesToDefaultWhenTheAdapterStartsInAuto(t *testing.T) {
	opts, _ := claudeOptions(t, "claudecode-auto") // new scenario: session/new reports mode auto, accepts a switch to default
	session, err := Start(context.Background(), opts)
	if err != nil {
		t.Fatalf("a chat on an adapter that starts in auto: %v", err)
	}
	defer session.Close()
	if session.Mode() != "default" {
		t.Fatalf("mode %q, want default", session.Mode())
	}
}

func TestClaudeRefusedWhenTheSwitchToDefaultIsNotConfirmed(t *testing.T) {
	opts, _ := claudeOptions(t, "claudecode-auto-stuck") // new scenario: the switch reads back auto
	if _, err := Start(context.Background(), opts); err == nil || !strings.Contains(err.Error(), "did not start in default mode") {
		t.Fatalf("err = %v, want the start-mode refusal", err)
	}
}
```

- [ ] **Step 2: Run them.** Expected: FAIL ("is not in default mode").
- [ ] **Step 3: Add `StartMode` and the two fake scenarios.**
- [ ] **Step 4: Run** `go test ./internal/acpagent -count=1`. Expected: PASS.
- [ ] **Step 5: Record RC-5, then commit:** `git commit -m "Start a Claude chat in default mode on an adapter that prefers auto"`

### Task E2 (Decision 1): Move the Codex chat to the 2.x adapter (UP-2, UP-3, UP-4, USE-1)

**Files:**
- Modify: `internal/acpagent/codex.go:14-52`, `internal/acpagent/session.go:113-125`,
  `internal/terminalagent/chat.go:640-646`, `web/src/lib/terminal/AgentModeControl.svelte`,
  `web/src/lib/launch/yoloWording.ts`, `web/src/lib/chatAdapter.ts:10`, `docs/structured-sessions.md`
- Test: `internal/acpagent/codex_test.go`, `internal/terminalagent/chat_test.go`, the Codex chat browser suite

**Interfaces (recommended answer to Decision 1: keep starting in `read-only`):**
- `MinVersion: "2.6.0"` (the first 2.x the repository probed; whole-prompt usage and `promptRequired` steering are
  both present there). The install hint becomes `@agentclientprotocol/codex-acp@2.13.0`.
- `StartMode` and `RequireMode` stay `"read-only"`. `ChoosableModes` becomes
  `[]string{"read-only", "workspace-write", "agent"}`. Never `agent-full-access`.
- Labels: `read-only` "Read only: asks before every change"; `workspace-write` "Ask before leaving the folder";
  `agent` "Let Codex decide".
- YOLO answers for the person in `read-only` and `workspace-write` (both ask the person), never in `agent`.
- An unstored conversation is recognised as `-32002` with a message that starts "Resource not found" **or** "Session
  not found", and as today's `-32603` form.
- If the owner chooses the other answer, only `StartMode` and `RequireMode` change, to `"workspace-write"`.

- [ ] **Step 1: Write the failing tests:** `TestCodexOffersWorkspaceWriteAsAChoice`,
  `TestCodexRefusesAnAdapterBelowTwoSix`, `TestCodexStartsAfreshOnSessionNotFound` (the fake answers
  `-32002 "Session not found: <id>"`), and `TestYoloAnswersInWorkspaceWrite`.
- [ ] **Step 2: Run them.** Expected: FAIL.
- [ ] **Step 3: Implement; rewrite the profile's comment from RC-6's record.**
- [ ] **Step 4: Run** `go test ./internal/acpagent ./internal/terminalagent -count=1` and the Codex chat suite. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Move the Codex chat to the adapter's current major"`

### Task E3: Terminal effort levels catch up (PRE-17)

**Files:**
- Modify: `internal/terminalproto/agents.go:66-72`, `internal/terminalhost/catalogue.go:63-70`,
  `web/src/lib/catalogue.ts`, `internal/terminalhost/testdata/help/README.md`
- Test: `internal/terminalhost/launch_test.go`, Task B8's two table tests

**Interfaces:**
- Only levels RC-9 confirms are added, each behind `effort-levels-v1` as Claude Code's are: Codex `xhigh`, `max`
  (`-c model_reasoning_effort=<level>`); Cline `xhigh` (`--thinking xhigh`); Copilot `xhigh`, `max`
  (`--reasoning-effort <level>`); Antigravity `xhigh`, `max` (`--effort <level>`). `ultra` stays chat only. `none`
  and `minimal` are not added: reet's "no effort chosen" already means the agent's default.

- [ ] **Step 1: Add a launch test row per new level** asserting the argv. Run. Expected: FAIL.
- [ ] **Step 2: Add the levels to the three tables.**
- [ ] **Step 3: Run** `go test ./internal/terminalhost ./internal/terminalproto -count=1` and `cd web && npm run check`. Expected: PASS.
- [ ] **Step 4: Commit:** `git commit -m "Offer the higher effort levels each agent's TUI takes"`

### Task E4: The shared terminal view on each reviewed OpenCode version (SW-16)

**Files:**
- Modify: `internal/acpagent/native_view.go:52-59`, `.github/workflows/shared-native-view.yml`
- Test: `internal/acpagent/native_view_test.go`

**Interfaces:**
- `nativeOpenCodeVersion` becomes `var nativeOpenCodeVersions = []string{"1.19.5", "1.19.6"}`; the workflow runs
  `^TestNative` once per listed version. A version is added only after RC-10 passes for it.

- [ ] **Step 1: Write the failing test:** `TestNativeViewIsOfferedForEachReviewedVersion` (1.19.5 and 1.19.6 offered;
  1.19.4 and 1.20.0 not).
- [ ] **Step 2: Run it.** Expected: FAIL for 1.19.6.
- [ ] **Step 3: Implement and add the workflow matrix.**
- [ ] **Step 4: Run the package.** Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Offer the shared terminal view on OpenCode 1.19.6"`

### Task E5: Safe arguments and opt-outs (UP-5, PAR-10, PAR-11)

**Files:**
- Modify: `internal/terminalhost/catalogue.go:63,68,70`, `internal/acpagent/cline.go`,
  `internal/terminalhost/testdata/help/*.txt` and its `README.md`
- Test: `internal/terminalhost/launch_test.go`, `internal/acpagent/cline_test.go`

**Interfaces:**
- Claude Code gains `SafeArgs: []string{"--permission-mode", "default"}` only if RC-11 shows a fresh launch is not
  already in the asking mode.
- Cline's chat gains a `ConfigEnv` of `CLINE_TELEMETRY_DISABLED=1` and `CLINE_NO_AUTO_UPDATE=1`; Copilot's preset
  gains `--no-auto-update` in every launch.
- The captured help files are refreshed from the current versions by a person, and Pi's from its successor package.

- [ ] **Step 1: Write the failing tests:** launch argv rows for Copilot (`--no-auto-update` present) and, if RC-11
  says so, Claude Code without YOLO; `TestClineChatSetsItsOptOuts`.
- [ ] **Step 2: Run them.** Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** both packages. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Set each agent's update and telemetry opt-outs"`

---

# Workstream F: the same support for every agent

### Task F1: Ask for a model list only from an agent that has one (PAR-3)

**Files:**
- Modify: `internal/terminalproto/agents.go`, `internal/terminalbroker/models.go:61-67`
- Test: `internal/terminalbroker/models_test.go`, `internal/terminalhost/catalogue_test.go`

**Interfaces:**
- Produces: `func terminalproto.ToolListsModels(tool string) bool`, true for exactly the tools whose
  `terminalhost.Catalogue` preset has a `ModelList`. `TestToolListsModelsMatchesTheCatalogue` pins that.
- `models.go` asks the machine only when it is true, replacing the Copilot literal.

- [ ] **Step 1: Write the failing tests:** the pin above and `TestModelsRequestIsNotSentForAnAgentWithNoListCommand`
  (Antigravity and Copilot: nothing sent, the answer is the empty list with its "suggestions" state).
- [ ] **Step 2: Run them.** Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** both packages. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Ask a machine for models only where the agent can list them"`

### Task F2: Copilot is known wherever an agent is looked up (PAR-4, PAR-5, PAR-6)

**Files:**
- Modify: `internal/gaffer/context.go:339-345`, `web/src/lib/desks/paneState.ts:97`, `web/src/lib/terminal/api.ts:697`,
  `web/src/lib/MachineSettings.svelte:100-104`, `web/src/lib/agentLaunch.ts:11-15`
- Test: `internal/gaffer/context_test.go`, `web/src/lib/desks/paneState.test.mjs`, the test file beside
  `web/src/lib/terminal/api.ts`, the Machine settings browser suite

**Interfaces:**
- Gaffer's context names a Copilot worker "copilot". The desk pane's table gains Copilot. `chatToolName` falls back
  to the tool's catalogue name, then its id, never "OpenCode". "Installed agents" lists the machine's reported launch
  tools only, with no skills-folder fallback. The dead `TOOLS` table is deleted.

- [ ] **Step 1: Write the failing tests:** `TestContextNamesACopilotWorker`; a pane-state case for a Copilot session;
  `chatToolName('copilot')` is "GitHub Copilot" and `chatToolName('unknown-tool')` is "unknown-tool"; the Machine
  settings case shows Cline for a machine whose tools include it and no agent for a machine with only a skills folder.
- [ ] **Step 2: Run them.** Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the Go package, `cd web && npm run check`, and the suite. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Name Copilot wherever an agent is looked up"`

### Task F3 (Decision 4): Setup, skills and fleet copy for Cline, Antigravity and Copilot (PAR-1)

Needs its own plan. First step is a research note per agent recording its instruction file, its skills folder and its
settings file, read from the agent's own documentation and a real install. Then one adapter per agent in
`internal/setup/adapters.go`, the name in `terminalproto.ValidSetupAgent` (`internal/terminalproto/setup.go:109-115`),
and the support matrix test.

### Task F4: Waiting detection and the question card for the newer agents (PAR-2)

On the roadmap already. Needs a captured screen of each agent's permission prompt and question prompt (Cline,
Antigravity, Copilot; the question prompt for OpenCode) under `internal/terminalhost/testdata`, then one rule each in
`agent_prompt.go:63-83` and `agent_question.go:30`. Own plan.

### Task F5 (Decision 3): A Gaffer chat for Copilot (PAR-9)

Needs its own plan, starting with a probe note in the shape of `docs/research/cline-acp-probe.md`. What the vendor's
help says, to be measured: protocol 1; three modes; an approval option a client can require (the pattern
`RequireOptions` already serves for Cline); model and thought-level selectors; usage on the prompt result; a prompt
result that waits for attached background work; a client must state it is person-driven. `--session-id` would also
give Copilot the id that continue and switch need.

---

# Workstream G: docs, copy and comments

One docs-only pull request (no fragment). Handoff id `AGENT-DOCS-TRUE-1`. Each line of the audit's section 7 is one
edit; the facts to write are in the audit beside each path. No test; `mkdocs build --strict` must pass, and the
comments changed must still be true after workstreams A to E, so do this last or re-check it then.

- [ ] `docs/structured-sessions.md:83-84,133-135,172,598,630-631,697-698,703,705`
- [ ] `docs/agent-models.md:16,42`
- [ ] `docs/usage.md` (if Task D6 has not landed), `docs/factory.md:419-420`, `docs/terminal-workspace.md:391-405`
- [ ] `README.md:60,283`, `docs/quick-start.md:59`, `docs/index.md`, `docs/start-agent-session.md:13-14,418`,
  `docs/cloud.md:104`, `docs/roadmap.md:9`, `docs/gaffer-ai.md:364-366`, `docs/agent-accounts.md:143-145`
- [ ] `docs/research/structured-adapters/probe-report.md:569`, `docs/research/cline-acp-probe.md:117-133` (after RC-2)
- [ ] Comments: `internal/terminalbroker/session_mode.go:108-112,248-250`, `internal/terminalagent/chat_registry.go:303`,
  `internal/terminalagent/chat.go:648-651`, `internal/acpagent/claude.go:7-10,24-25`, `internal/acpagent/spec.go:189`,
  `internal/acpagent/codex.go:44-45`, `internal/terminalproto/accounts.go:116-118`,
  `internal/terminalhost/catalogue.go:108-109`
- [ ] Commit: `git commit -m "Bring the agent docs and comments back in line with the code"`

---

## Self-review

- **Coverage.** Every S1 and S2 finding has a task or a named gate: SW-1 A1, SW-2 A2, SW-3 A3, SW-4 A4, SW-5 A5 and
  C1, SW-6 A8 (stated, not fixed: reet cannot see the TUI's model), SW-7 and SW-8 A6, SW-9 RC-1 to RC-3, PRE-1 B1,
  PRE-2 B2, PRE-3 B3, PRE-4 B4, PRE-5 B5, PRE-6 B6, PRE-17 E3, RUN-1 B1, RUN-2 C1, USE-1 E2, USE-2 RC-7, USE-3 D6,
  USE-5 D6, USE-6 D7, USE-8 D8, USE-14 D9, USE-16 D3, USE-17 D4, USE-20 D2, PAR-1 F3, PAR-2 F4, PAR-3 F1, PAR-4 F2,
  PAR-9 F5, UP-1 E1, UP-2 to UP-4 E2, UP-5 E5.
- **Left as they are, on purpose.** USE-7 (reports are not queued; documented), USE-12, USE-13, USE-15 (the plan chip's
  window), USE-18, USE-19, USE-21, USE-22, SW-12, SW-14, SW-17, SW-18, PRE-7, PRE-8, PRE-11 to PRE-13, PRE-16, RUN-7, PAR-7,
  PAR-8, UP-6, UP-7. Each is S3 or a documented limit; none blocks a task above.
- **Names.** `ChatTakesEffort` (B5) is used by B6 and B8; `AdapterDefaultModel` (A6) by C4; `switchReady`'s new
  parameter (A3) by A6; `SessionMode.Effort` (A5) and `SessionMode.Provider` (C1) ride different features and do not
  depend on each other.
- **Unknowns stated where they are.** Tasks that say "find with grep" name a file this plan's author did not open;
  the rule to implement is still exact.
