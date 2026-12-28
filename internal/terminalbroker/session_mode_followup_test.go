package terminalbroker

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// eventsNamed returns the details of the audit events with that action.
func eventsNamed(t *testing.T, b *Broker, uid int64, action string) []map[string]string {
	t.Helper()
	events, err := b.st.ListEventsFor(uid, 100, "")
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]string
	for _, e := range events {
		if e.Action != action {
			continue
		}
		meta := map[string]string{}
		if err := json.Unmarshal([]byte(e.Detail), &meta); err != nil {
			t.Fatal(err)
		}
		out = append(out, meta)
	}
	return out
}

func setMode(machine *switchMachine, reply func(*Peer, terminalproto.Message, *terminalproto.SessionMode) terminalproto.Body) {
	machine.mu.Lock()
	machine.reply = reply
	machine.mu.Unlock()
}

// C1: a second tab that read the row before the first tab's switch finished
// decides from the row it finds once it holds the switch slot: the session is
// already there, so nothing is sent and nothing is audited twice.
func TestSwitchDecidesFromTheRowAfterClaiming(t *testing.T) {
	b, _, uid, agent, machine := switchFixture(t, true)
	s := switchChat(t, b, uid, agent)
	first := true
	old := afterSessionModeRead
	t.Cleanup(func() { afterSessionModeRead = old })
	afterSessionModeRead = func() {
		if !first {
			return
		}
		first = false
		// The other tab's switch runs and finishes in between.
		if err := b.SwitchSessionMode(context.Background(), uid, s.ID, terminalproto.SessionModeTerminal, false); err != nil {
			t.Errorf("other tab: %v", err)
		}
	}
	if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false); err != nil {
		t.Fatalf("stale switch: %v", err)
	}
	if n := len(machine.sent()); n != 1 {
		t.Fatalf("machine was asked %d times, want once", n)
	}
	if got := row(t, b, uid, s.ID); got.Structured || got.State != terminalproto.Running {
		t.Fatalf("row %+v", got)
	}
	if events := modeEvents(t, b, uid); len(events) != 1 {
		t.Fatalf("audit events %+v", events)
	}
}

// C2: a switch the machine could neither finish nor roll back ends the row;
// the person is told it ended rather than to try again.
func TestSwitchThatEndedTheSessionSaysSo(t *testing.T) {
	const sentence = "The session could not be switched and has ended. Start a new session or continue it with history."
	t.Run("ended notice before the failure", func(t *testing.T) {
		b, _, uid, agent, machine := switchFixture(t, true)
		s := switchChat(t, b, uid, agent)
		setMode(machine, func(p *Peer, m terminalproto.Message, _ *terminalproto.SessionMode) terminalproto.Body {
			// The connector retires the row (its ended notice), then answers
			// the swap with the start's failure.
			body := terminalproto.SessionChanged{State: terminalproto.Exited}
			if err := p.Receive(terminalproto.Message{Version: 1, RequestID: ID(), SessionID: m.SessionID, Generation: p.Generation, Body: &body}); err != nil {
				t.Error(err)
			}
			return terminalproto.Result{Code: terminalproto.LaunchFailed}
		})
		err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false)
		if !errors.Is(err, ErrSessionModeEnded) || err.Error() != sentence {
			t.Fatalf("err %v", err)
		}
		if got := row(t, b, uid, s.ID); got.State == terminalproto.Running {
			t.Fatalf("row %+v", got)
		}
		if len(modeEvents(t, b, uid)) != 0 {
			t.Fatal("a failed switch was audited")
		}
	})
	t.Run("answer says the session exited", func(t *testing.T) {
		b, _, uid, agent, machine := switchFixture(t, true)
		s := switchChat(t, b, uid, agent)
		if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false); err != nil {
			t.Fatal(err)
		}
		setMode(machine, func(*Peer, terminalproto.Message, *terminalproto.SessionMode) terminalproto.Body {
			return terminalproto.SessionChanged{State: terminalproto.Exited}
		})
		err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeChat, true)
		if !errors.Is(err, ErrSessionModeEnded) {
			t.Fatalf("err %v", err)
		}
		if got := row(t, b, uid, s.ID); got.State == terminalproto.Running || got.Structured {
			t.Fatalf("row %+v", got)
		}
		if b.chatExists(uid, s.ID) {
			t.Fatal("ring left behind")
		}
	})
	t.Run("failure with the row still running stays retryable", func(t *testing.T) {
		b, _, uid, agent, machine := switchFixture(t, true)
		s := switchChat(t, b, uid, agent)
		setMode(machine, func(*Peer, terminalproto.Message, *terminalproto.SessionMode) terminalproto.Body {
			return terminalproto.Result{Code: terminalproto.LaunchFailed}
		})
		if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false); !errors.Is(err, ErrSessionModeFailed) {
			t.Fatalf("err %v", err)
		}
		if got := row(t, b, uid, s.ID); got.State != terminalproto.Running || !got.Structured {
			t.Fatalf("row %+v", got)
		}
	})
}

// C3: a chat restored by a switch with an empty replay is not made busy by
// stale row fields from before the switch.
func TestSwitchBackToChatIsNotSeededBusy(t *testing.T) {
	for _, tc := range []struct {
		name  string
		stale func(t *testing.T, b *Broker, p *Peer, uid int64, agent, session string)
	}{
		{"working status", func(t *testing.T, b *Broker, _ *Peer, uid int64, _, session string) {
			if err := b.st.SetTerminalChatAttentionFor(uid, session, time.Now().UnixMilli(), 0, "working", 0); err != nil {
				t.Fatal(err)
			}
		}},
		{"recent activity", func(t *testing.T, b *Broker, _ *Peer, uid int64, _, session string) {
			if err := b.st.SetTerminalChatAttentionFor(uid, session, time.Now().UnixMilli(), 0, "", 0); err != nil {
				t.Fatal(err)
			}
		}},
		{"terminal bell", func(t *testing.T, b *Broker, p *Peer, uid int64, agent, session string) {
			if err := b.SwitchSessionMode(t.Context(), uid, session, terminalproto.SessionModeTerminal, false); err != nil {
				t.Fatal(err)
			}
			now := time.Now().UnixMilli()
			if err := b.st.ObserveTerminalAttentionFor(uid, agent, session, p.Generation, now, now); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, p, uid, agent, _ := switchFixture(t, true)
			s := switchChat(t, b, uid, agent)
			tc.stale(t, b, p, uid, agent, s.ID)
			if row(t, b, uid, s.ID).Structured {
				if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false); err != nil {
					t.Fatal(err)
				}
			}
			if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeChat, true); err != nil {
				t.Fatal(err)
			}
			if b.chatBusy(uid, s.ID) {
				t.Fatal("an empty replay left the chat busy from stale row fields")
			}
			if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false); err != nil {
				t.Fatalf("switch after an empty replay: %v", err)
			}
		})
	}
}

// C4: YOLO is audited on a switch, a switch to the OpenCode TUI is a YOLO
// launch, and it needs the account to still allow YOLO.
func TestSwitchYoloIsAuditedAndRechecked(t *testing.T) {
	b, _, uid, agent, machine := switchFixtureCaps(t, func(c *terminalproto.Capabilities) { c.SessionMode = true; c.AgentsV2 = true; c.Yolo = true })
	plain := switchChat(t, b, uid, agent)
	if err := b.SwitchSessionMode(t.Context(), uid, plain.ID, terminalproto.SessionModeTerminal, false); err != nil {
		t.Fatal(err)
	}
	if events := modeEvents(t, b, uid); len(events) != 1 || events[0]["yolo"] != "false" {
		t.Fatalf("plain audit %+v", events)
	}
	if launches := eventsNamed(t, b, uid, "yolo-launch"); len(launches) != 0 {
		t.Fatalf("plain switch recorded a YOLO launch %+v", launches)
	}

	yolo := switchChat(t, b, uid, agent)
	if err := b.st.SetSetting("terminal_allow_yolo", "1"); err != nil {
		t.Fatal(err)
	}
	if err := b.st.SetTerminalYoloFor(uid, yolo.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := b.SwitchSessionMode(t.Context(), uid, yolo.ID, terminalproto.SessionModeTerminal, false); err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, e := range modeEvents(t, b, uid) {
		if e["session"] == yolo.ID && e["yolo"] == "true" {
			found = true
		}
	}
	if !found {
		t.Fatalf("YOLO switch audit %+v", modeEvents(t, b, uid))
	}
	launches := eventsNamed(t, b, uid, "yolo-launch")
	if len(launches) != 1 || launches[0]["machine"] != agent || launches[0]["tool"] != "opencode" || launches[0]["session"] != yolo.ID {
		t.Fatalf("yolo-launch events %+v", launches)
	}
	if err := b.SwitchSessionMode(t.Context(), uid, yolo.ID, terminalproto.SessionModeChat, true); err != nil {
		t.Fatal(err)
	}
	// The account no longer allows YOLO: refused before the machine is asked.
	if err := b.st.SetSetting("terminal_allow_yolo", "0"); err != nil {
		t.Fatal(err)
	}
	before := len(machine.sent())
	if err := b.SwitchSessionMode(t.Context(), uid, yolo.ID, terminalproto.SessionModeTerminal, false); !errors.Is(err, ErrYoloNotAllowed) {
		t.Fatalf("err %v", err)
	}
	if len(machine.sent()) != before || !row(t, b, uid, yolo.ID).Structured || !b.chatExists(uid, yolo.ID) {
		t.Fatal("a refused YOLO switch reached the machine or changed the row")
	}
	if launches := eventsNamed(t, b, uid, "yolo-launch"); len(launches) != 1 {
		t.Fatalf("yolo-launch events after refusal %+v", launches)
	}
}

// C5: a machine that cannot launch the row's tool in a terminal is not asked.
func TestSwitchNeedsTheToolAmongLaunchTools(t *testing.T) {
	b, _, uid, agent, machine := switchFixtureCaps(t, func(c *terminalproto.Capabilities) {
		c.SessionMode = true
		c.Tools = []string{"claude", "opencode"}
	})
	s := switchChat(t, b, uid, agent)
	// The machine reports again, now without OpenCode among its launch tools
	// (an older connector still claims session-mode-v1 then).
	caps, err := b.st.RemoteCapabilitiesFor(uid, agent)
	if err != nil {
		t.Fatal(err)
	}
	next := caps.Capabilities
	next.Tools = []string{"claude"}
	if err := b.st.UpdateRemoteCapabilitiesFor(uid, agent, caps.InstanceID, caps.Generation, next); err != nil {
		t.Fatal(err)
	}
	if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false); !errors.Is(err, ErrSessionModeUnsupported) {
		t.Fatalf("err %v", err)
	}
	if len(machine.sent()) != 0 || !row(t, b, uid, s.ID).Structured {
		t.Fatal("the machine was asked or the row changed")
	}
}

// C6: a late running-with-id answer is not adopted while a switch of that
// session is in flight; the switch itself settles the row.
func TestLateChatReplyWaitsForAnInFlightSwitch(t *testing.T) {
	b, p, uid, agent, machine := switchFixture(t, true)
	s := switchChat(t, b, uid, agent)
	other := switchChat(t, b, uid, agent)
	for _, id := range []string{s.ID, other.ID} {
		if err := b.SwitchSessionMode(t.Context(), uid, id, terminalproto.SessionModeTerminal, false); err != nil {
			t.Fatal(err)
		}
	}
	entered := make(chan struct{})
	release := make(chan struct{})
	setMode(machine, func(p *Peer, m terminalproto.Message, in *terminalproto.SessionMode) terminalproto.Body {
		go func() {
			close(entered)
			<-release
			body := terminalproto.SessionChanged{State: terminalproto.Running, ACPSessionID: in.ACPSessionID}
			if err := p.Receive(terminalproto.Message{Version: 1, RequestID: m.RequestID, SessionID: m.SessionID, Generation: p.Generation, Body: &body}); err != nil {
				t.Error(err)
			}
		}()
		return nil
	})
	done := make(chan error, 1)
	go func() {
		done <- b.SwitchSessionMode(context.Background(), uid, s.ID, terminalproto.SessionModeChat, true)
	}()
	<-entered
	late := func(session string) {
		body := terminalproto.SessionChanged{State: terminalproto.Running, ACPSessionID: switchACPID}
		if err := p.Receive(terminalproto.Message{Version: 1, RequestID: ID(), SessionID: session, Generation: p.Generation, Body: &body}); err != nil {
			t.Fatal(err)
		}
	}
	late(s.ID)
	// The observation loop is FIFO: once the other row settles, the first
	// answer has been read.
	late(other.ID)
	if !eventually(t, func() bool { return row(t, b, uid, other.ID).Structured }) {
		close(release)
		t.Fatal("the other row was not adopted")
	}
	adopted := row(t, b, uid, s.ID).Structured
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if adopted {
		t.Fatal("a late answer was adopted while the switch was in flight")
	}
	if got := row(t, b, uid, s.ID); !got.Structured || !b.chatExists(uid, s.ID) {
		t.Fatalf("switch did not settle the row %+v", got)
	}
}

// C7b: a chat without a recorded OpenCode session id cannot open in the
// OpenCode TUI, and that is not an outdated machine.
func TestSwitchToTerminalWithoutConversation(t *testing.T) {
	b, _, uid, agent, machine := switchFixture(t, true)
	machine.mu.Lock()
	machine.noChatID = true
	machine.mu.Unlock()
	s, err := b.Create(t.Context(), uid, agent, ID(), terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Structured: true, Trust: true, Dir: "/tmp"})
	if err != nil {
		t.Fatal(err)
	}
	if !s.Structured || s.ACPSessionID != "" {
		t.Fatalf("session %+v", s)
	}
	err = b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false)
	if !errors.Is(err, ErrSessionModeNoConversation) || err.Error() != "This session has no saved conversation yet, so it cannot move to the agent’s TUI." {
		t.Fatalf("err %v", err)
	}
	if len(machine.sent()) != 0 || !row(t, b, uid, s.ID).Structured {
		t.Fatal("refused switch reached the machine or changed the row")
	}
}

// C7a: a switch to the mode the row is already in changes and records nothing.
func TestSwitchToCurrentModeIsANoOp(t *testing.T) {
	b, _, uid, agent, machine := switchFixture(t, true)
	s := switchChat(t, b, uid, agent)
	if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeChat, false); err != nil {
		t.Fatal(err)
	}
	if len(machine.sent()) != 0 || len(modeEvents(t, b, uid)) != 0 || !row(t, b, uid, s.ID).Structured {
		t.Fatal("a no-op switch reached the machine, was audited or changed the row")
	}
}

// C8: a reply that never comes (timed out, or the connection went) leaves the
// row as it was and drops the ring made for the replay.
func TestSwitchLostReplyLeavesRowAndRing(t *testing.T) {
	old := sessionModeCallTimeout
	sessionModeCallTimeout = 50 * time.Millisecond
	t.Cleanup(func() { sessionModeCallTimeout = old })
	for _, tc := range []struct {
		name  string
		close bool
	}{{"timed out", false}, {"connection lost", true}} {
		t.Run(tc.name, func(t *testing.T) {
			b, _, uid, agent, machine := switchFixture(t, true)
			s := switchChat(t, b, uid, agent)
			// To the terminal: the chat and its ring stay.
			setMode(machine, func(p *Peer, _ terminalproto.Message, _ *terminalproto.SessionMode) terminalproto.Body {
				if tc.close {
					go p.Close()
				}
				return nil
			})
			if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false); !errors.Is(err, ErrOffline) {
				t.Fatalf("to terminal: %v", err)
			}
			if got := row(t, b, uid, s.ID); !got.Structured || got.State != terminalproto.Running || !b.chatExists(uid, s.ID) {
				t.Fatalf("to terminal changed the row or dropped the ring %+v", got)
			}
			if len(modeEvents(t, b, uid)) != 0 {
				t.Fatal("an unanswered switch was audited")
			}
		})
	}
	// To chat: the row stays a terminal and the replay ring is removed.
	for _, tc := range []struct {
		name  string
		close bool
	}{{"timed out", false}, {"connection lost", true}} {
		t.Run("to chat "+tc.name, func(t *testing.T) {
			b, _, uid, agent, machine := switchFixture(t, true)
			s := switchChat(t, b, uid, agent)
			sessionModeCallTimeout = old
			if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false); err != nil {
				t.Fatal(err)
			}
			sessionModeCallTimeout = 50 * time.Millisecond
			setMode(machine, func(p *Peer, m terminalproto.Message, _ *terminalproto.SessionMode) terminalproto.Body {
				receive(t, p, m.SessionID, terminalproto.ACPEvent{Kind: "agent", MessageID: "msg_1", Text: "replayed"})
				if tc.close {
					go p.Close()
				}
				return nil
			})
			if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeChat, true); !errors.Is(err, ErrOffline) {
				t.Fatalf("to chat: %v", err)
			}
			if got := row(t, b, uid, s.ID); got.Structured || got.State != terminalproto.Running {
				t.Fatalf("to chat changed the row %+v", got)
			}
			if b.chatExists(uid, s.ID) {
				t.Fatal("ring made for the replay left behind")
			}
		})
	}
}

func TestSwitchToChatResetsTheAgentModeToTheStartMode(t *testing.T) {
	b, _, uid, agent, _ := switchFixtureCaps(t, func(c *terminalproto.Capabilities) {
		c.SessionMode = true
		c.ACPAgentMode = true
		c.ACPAgents = &[]terminalproto.ACPAgent{{Tool: "opencode", Adapter: "opencode", State: "available", MinimumVersion: "1.19.5", History: true, Modes: []string{"act", "plan"}}}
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

func TestSwitchYoloRefusedWhenTheMachineSwitchIsOff(t *testing.T) {
	b, _, uid, agent, machine := switchFixtureCaps(t, func(c *terminalproto.Capabilities) { c.SessionMode = true; c.Yolo = false })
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

func TestSwitchWithTheChatOffNamesTheSetting(t *testing.T) {
	b, _, uid, agent, machine := switchFixtureCaps(t, func(c *terminalproto.Capabilities) {
		c.SessionMode, c.SessionModeAgents, c.AgentsV2, c.Launch = true, true, true, true
		c.Tools = []string{"claude", "opencode"}
		c.ACPAgents = &[]terminalproto.ACPAgent{{Tool: "claude", Adapter: "claude-agent-acp", State: "available", MinimumVersion: "0.99.1", Model: true, Approval: true, History: true}}
	})
	machine.createID = "5d0a3b57-7c2e-4f58-9d1b-3b8a2c1e9f40"
	setChats := func(on bool) {
		t.Helper()
		profile, err := b.st.ProfileFor(uid)
		if err != nil {
			t.Fatal(err)
		}
		profile.ChatAgents = map[string]bool{"claude": on}
		if err := b.st.SaveProfileFor(uid, profile); err != nil {
			t.Fatal(err)
		}
	}
	setChats(true)
	s, err := b.Create(t.Context(), uid, agent, ID(), terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "claude", Structured: true, Trust: true, Dir: "/tmp"})
	if err != nil {
		t.Fatal(err)
	}
	if err := b.st.SetTerminalChatStateFor(uid, s.ID, 1, 0, "finished", 1, 0); err != nil {
		t.Fatal(err)
	}
	setChats(false)
	if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false); err != nil {
		t.Fatalf("a running chat could not leave for its TUI: %v", err)
	}
	if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeChat, true); !errors.Is(err, ErrChatOff) {
		t.Fatalf("err = %v, want ErrChatOff", err)
	}
}

func TestSwitchCarriesTheEffortTheTargetTakes(t *testing.T) {
	for _, tc := range []struct {
		name, tool, effort string
		feature, live      bool
		to                 string
		want               string
	}{
		{"carried", "claude", "high", true, false, terminalproto.SessionModeTerminal, "high"},
		{"older machine", "claude", "high", false, false, terminalproto.SessionModeTerminal, ""},
		{"no effort on the row", "claude", "", true, false, terminalproto.SessionModeTerminal, ""},
		{"a level the TUI has no mapping for", "claude", "ultra", true, false, terminalproto.SessionModeTerminal, ""},
		{"a higher level the tool maps", "codex", "xhigh", true, false, terminalproto.SessionModeTerminal, "xhigh"},
		{"valid but not mapped for the tool", "opencode", "high", true, false, terminalproto.SessionModeTerminal, ""},
		{"to chat with live controls", "claude", "high", true, true, terminalproto.SessionModeChat, "high"},
		{"to chat without live controls", "claude", "high", true, false, terminalproto.SessionModeChat, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, _, uid, agent, machine := switchFixtureCaps(t, func(c *terminalproto.Capabilities) {
				c.SessionMode, c.SessionModeAgents, c.SessionModeEffort, c.AgentsV2, c.Launch = true, true, tc.feature, true, true
				c.ACPLiveControls = tc.live
				c.Tools = []string{tc.tool, "opencode"}
				if tc.tool == "opencode" { // a duplicate entry fails Validate
					c.Tools = []string{"opencode"}
				}
				c.ACPAgents = &[]terminalproto.ACPAgent{{Tool: tc.tool, Adapter: map[string]string{"claude": "claude-agent-acp", "codex": "codex-acp", "opencode": "opencode"}[tc.tool], State: "available", MinimumVersion: map[string]string{"claude": "0.99.1", "codex": "2.6.0", "opencode": "1.19.5"}[tc.tool], Model: true, Approval: true, History: true}}
			})
			if tc.tool != "opencode" { // opencode's session id has its own shape
				machine.createID = "5d0a3b57-7c2e-4f58-9d1b-3b8a2c1e9f40"
			}
			profile, err := b.st.ProfileFor(uid)
			if err != nil {
				t.Fatal(err)
			}
			profile.ChatAgents = map[string]bool{tc.tool: true}
			if err := b.st.SaveProfileFor(uid, profile); err != nil {
				t.Fatal(err)
			}
			s, err := b.Create(t.Context(), uid, agent, ID(), terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: tc.tool, Structured: true, Trust: true, Dir: "/tmp"})
			if err != nil {
				t.Fatal(err)
			}
			if err := b.st.RecordTerminalControlsFor(uid, s.ID, "", tc.effort); err != nil {
				t.Fatal(err)
			}
			if err := b.st.SetTerminalChatStateFor(uid, s.ID, 1, 0, "finished", 1, 0); err != nil {
				t.Fatal(err)
			}
			if tc.to == terminalproto.SessionModeChat {
				// Put the session in its TUI first; the row keeps its effort.
				if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false); err != nil {
					t.Fatal(err)
				}
			}
			if err := b.SwitchSessionMode(t.Context(), uid, s.ID, tc.to, true); err != nil {
				t.Fatal(err)
			}
			sent := machine.sent()
			if got := sent[len(sent)-1].Body.(*terminalproto.SessionMode).Effort; got != tc.want {
				t.Fatalf("effort sent = %q, want %q", got, tc.want)
			}
		})
	}
}

// switchClaudeFixture is a claude chat row on a machine that can switch it.
func TestSwitchToChatStartsTheQueueWorker(t *testing.T) {
	b, _, uid, _, _, s := switchClaudeFixture(t)
	if err := b.st.SetTerminalChatStateFor(uid, s.ID, 1, 0, "finished", 1, 0); err != nil {
		t.Fatal(err)
	}
	for _, to := range []string{terminalproto.SessionModeTerminal, terminalproto.SessionModeChat} {
		if err := b.SwitchSessionMode(t.Context(), uid, s.ID, to, false); err != nil {
			t.Fatal(err)
		}
	}
	b.mu.Lock()
	running := b.queueWorkers[chatKey{uid, s.ID}] != nil
	b.mu.Unlock()
	if !running {
		t.Fatal("no queue worker after the switch back to chat")
	}
}

func switchClaudeFixture(t *testing.T) (*Broker, *Peer, int64, string, *switchMachine, store.TerminalSession) {
	t.Helper()
	b, p, uid, agent, machine := switchFixtureCaps(t, func(c *terminalproto.Capabilities) {
		c.SessionMode, c.SessionModeAgents, c.AgentsV2, c.Launch = true, true, true, true
		c.Tools = []string{"claude", "opencode"}
		c.ACPAgents = &[]terminalproto.ACPAgent{{Tool: "claude", Adapter: "claude-agent-acp", State: "available", MinimumVersion: "0.99.1", Model: true, Approval: true, History: true}}
	})
	machine.createID = "5d0a3b57-7c2e-4f58-9d1b-3b8a2c1e9f40"
	profile, err := b.st.ProfileFor(uid)
	if err != nil {
		t.Fatal(err)
	}
	profile.ChatAgents = map[string]bool{"claude": true}
	if err := b.st.SaveProfileFor(uid, profile); err != nil {
		t.Fatal(err)
	}
	s, err := b.Create(t.Context(), uid, agent, ID(), terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "claude", Structured: true, Trust: true, Dir: "/tmp"})
	if err != nil {
		t.Fatal(err)
	}
	return b, p, uid, agent, machine, s
}

func TestSwitchToTerminalLeavesOutTheAdapterDefaultModel(t *testing.T) {
	for _, tc := range []struct{ model, want string }{{"default", ""}, {"sonnet", "sonnet"}} {
		t.Run(tc.model, func(t *testing.T) {
			b, _, uid, _, machine, s := switchClaudeFixture(t)
			if err := b.st.RecordTerminalControlsFor(uid, s.ID, tc.model, ""); err != nil {
				t.Fatal(err)
			}
			if err := b.st.SetTerminalChatStateFor(uid, s.ID, 1, 0, "finished", 1, 0); err != nil {
				t.Fatal(err)
			}
			if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false); err != nil {
				t.Fatal(err)
			}
			sent := machine.sent()
			if got := sent[len(sent)-1].Body.(*terminalproto.SessionMode).Model; got != tc.want {
				t.Fatalf("model sent = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSwitchToTerminalRefusedBeforeTheFirstFinishedTurn(t *testing.T) {
	b, _, uid, _, machine, s := switchClaudeFixture(t)
	err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false)
	if !errors.Is(err, ErrSessionModeNoConversation) {
		t.Fatalf("err = %v, want ErrSessionModeNoConversation", err)
	}
	if len(machine.sent()) != 0 || !row(t, b, uid, s.ID).Structured {
		t.Fatal("refused switch reached the machine or changed the row")
	}
	if err := b.st.SetTerminalChatStateFor(uid, s.ID, 1, 0, "finished", 1, 0); err != nil {
		t.Fatal(err)
	}
	if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false); err != nil {
		t.Fatalf("a chat with a finished turn: %v", err)
	}
	// OpenCode stores its session at session/new, so it needs no finished turn.
	b, _, uid, agent, _ := switchFixture(t, true)
	oc := switchChat(t, b, uid, agent)
	if got := row(t, b, uid, oc.ID); got.CompletedAt != 0 {
		t.Fatalf("fixture has a finished turn: %+v", got)
	}
	if err := b.SwitchSessionMode(t.Context(), uid, oc.ID, terminalproto.SessionModeTerminal, false); err != nil {
		t.Fatalf("an opencode chat: %v", err)
	}
}

func TestSwitchToTerminalAfterAFailedTurn(t *testing.T) {
	for _, tc := range []struct {
		name     string
		finished bool
	}{{"first turn failed", false}, {"an earlier turn finished", true}} {
		t.Run(tc.name, func(t *testing.T) {
			b, p, uid, _, machine, s := switchClaudeFixture(t)
			if tc.finished {
				receive(t, p, s.ID, terminalproto.ACPEvent{Kind: "status", State: "working"})
				receive(t, p, s.ID, terminalproto.ACPEvent{Kind: "status", State: "idle"})
			}
			receive(t, p, s.ID, terminalproto.ACPEvent{Kind: "status", State: "working"})
			receive(t, p, s.ID, terminalproto.ACPEvent{Kind: "status", State: "error", Detail: "boom"})
			if !eventually(t, func() bool { r := row(t, b, uid, s.ID); return r.ChatStatus == "failed" && r.CompletedAt != 0 }) {
				t.Fatalf("the failed turn did not stamp the row: %+v", row(t, b, uid, s.ID))
			}
			err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false)
			if tc.finished {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if !errors.Is(err, ErrSessionModeNoConversation) {
				t.Fatalf("err = %v, want ErrSessionModeNoConversation", err)
			}
			if len(machine.sent()) != 0 || !row(t, b, uid, s.ID).Structured {
				t.Fatal("refused switch reached the machine or changed the row")
			}
		})
	}
}

// A restart rebuilds the chat log from the row, which cannot say whether the failed turn was the first.
func TestSwitchToTerminalOfAFailedChatAfterARestart(t *testing.T) {
	b, _, uid, _, machine, s := switchClaudeFixture(t)
	if err := b.st.SetTerminalChatStateFor(uid, s.ID, 1, 0, "failed", 1, 0); err != nil {
		t.Fatal(err)
	}
	b.mu.Lock()
	delete(b.chats, chatKey{uid, s.ID})
	b.mu.Unlock()
	b.restoreChat(uid, row(t, b, uid, s.ID))
	if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false); err != nil {
		t.Fatalf("a restored failed chat with a completed time: %v", err)
	}
	if len(machine.sent()) == 0 {
		t.Fatal("nothing was sent")
	}
}

func TestSwitchCarriesTheSourceOnlyToTheChatOnAMachineThatKeepsIt(t *testing.T) {
	for _, tc := range []struct {
		to, want string
		keep     bool
	}{
		{terminalproto.SessionModeTerminal, "", true},
		{terminalproto.SessionModeChat, "", false},
		{terminalproto.SessionModeChat, "openrouter", true},
	} {
		t.Run(tc.to+map[bool]string{false: "/without", true: "/with"}[tc.keep], func(t *testing.T) {
			b, _, uid, agent, machine := switchFixtureCaps(t, func(c *terminalproto.Capabilities) {
				c.SessionMode, c.SessionModeAgents, c.AgentsV2, c.Launch = true, true, true, true
				c.ACPLiveControls, c.ACPProvider, c.ACPProviderKeep = true, true, tc.keep
				c.Tools = []string{"cline"}
				c.ACPAgents = &[]terminalproto.ACPAgent{{Tool: "cline", Adapter: "cline", State: "available", MinimumVersion: "3.0.74", Model: true, Approval: true, History: true}}
			})
			machine.createID = "1793848855723_8zvJS_cli"
			s, err := b.Create(t.Context(), uid, agent, ID(), terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "cline", Structured: true, Dir: "/tmp"})
			if err != nil {
				t.Fatal(err)
			}
			if err := b.st.RecordTerminalProviderFor(uid, s.ID, "openrouter"); err != nil {
				t.Fatal(err)
			}
			if err := b.st.SetTerminalChatStateFor(uid, s.ID, 1, 0, "finished", 1, 0); err != nil {
				t.Fatal(err)
			}
			if tc.to == terminalproto.SessionModeChat {
				if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false); err != nil {
					t.Fatal(err)
				}
			}
			if err := b.SwitchSessionMode(t.Context(), uid, s.ID, tc.to, true); err != nil {
				t.Fatal(err)
			}
			var last *terminalproto.SessionMode
			for _, m := range machine.sent() {
				if in, ok := m.Body.(*terminalproto.SessionMode); ok {
					last = in
				}
			}
			if last == nil || last.To != tc.to || last.Provider != tc.want {
				t.Fatalf("sent %+v, want provider %q", last, tc.want)
			}
		})
	}
}

// A machine that reopens a chat from the agent's TUI after a restart announces
// it and replays its conversation straight away, on a link that may have just
// attached. The announcement adopts the row before the next message is read,
// so the replay lands in the chat; a chat event for a TUI it does not announce
// is still dropped and makes no ring.
func TestAnnouncedChatIsAdoptedBeforeItsReplay(t *testing.T) {
	b, p, uid, agent, _ := switchFixture(t, true)
	s := switchChat(t, b, uid, agent)
	stray := switchChat(t, b, uid, agent)
	for _, id := range []string{s.ID, stray.ID} {
		if err := b.SwitchSessionMode(t.Context(), uid, id, terminalproto.SessionModeTerminal, false); err != nil {
			t.Fatal(err)
		}
	}
	receive(t, p, stray.ID, terminalproto.ACPEvent{Kind: "agent", MessageID: "msg_0", Text: "stray"})
	if err := p.Receive(terminalproto.Message{Version: 1, RequestID: ID(), SessionID: s.ID, Generation: p.Generation,
		Body: &terminalproto.SessionChanged{State: terminalproto.Running, ACPSessionID: switchACPID}}); err != nil {
		t.Fatal(err)
	}
	receive(t, p, s.ID, terminalproto.ACPEvent{Kind: "agent", MessageID: "msg_1", Text: "earlier answer"})
	snapshot, _, _, cancel := b.SubscribeChat(uid, s.ID)
	cancel()
	if len(snapshot) != 1 || snapshot[0].Text != "earlier answer" {
		t.Fatalf("replay after the announcement: %+v", snapshot)
	}
	if !row(t, b, uid, s.ID).Structured {
		t.Fatal("the announced chat's row is still a terminal")
	}
	if b.chatExists(uid, stray.ID) || row(t, b, uid, stray.ID).Structured {
		t.Fatal("a chat event for a TUI made it a chat")
	}
}

// The same on a connection that has just attached: the announcement and the
// replay arrive before the controller has reconciled, and the reconcile that
// follows keeps the replay.
func TestAnnouncedChatOnANewConnectionKeepsItsReplay(t *testing.T) {
	b, _, uid, agent, _ := switchFixture(t, true)
	s := switchChat(t, b, uid, agent)
	if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false); err != nil {
		t.Fatal(err)
	}
	caps, err := b.st.RemoteCapabilitiesFor(uid, agent)
	if err != nil {
		t.Fatal(err)
	}
	record, err := b.st.BeginRemoteConnectionFor(uid, agent, ID(), caps.Capabilities)
	if err != nil {
		t.Fatal(err)
	}
	var p *Peer
	p, err = b.Connect(uid, agent, record.Generation, true, func(_ context.Context, m terminalproto.Message) error {
		reply := m
		switch m.Body.(type) {
		case terminalproto.Reconcile, *terminalproto.Reconcile:
			reply.Body = terminalproto.Reconcile{Complete: true, Sessions: []terminalproto.SessionSnapshot{
				{ID: s.ID, Title: "Chat", State: terminalproto.Running, ACPSessionID: switchACPID}}}
		default:
			reply.Body = terminalproto.Result{Code: terminalproto.OK}
		}
		data, err := terminalproto.Encode(reply)
		if err != nil {
			return err
		}
		decoded, err := terminalproto.Decode(data)
		if err != nil {
			return err
		}
		return p.Receive(decoded)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Receive(terminalproto.Message{Version: 1, RequestID: ID(), SessionID: s.ID, Generation: p.Generation,
		Body: &terminalproto.SessionChanged{State: terminalproto.Running, ACPSessionID: switchACPID}}); err != nil {
		t.Fatal(err)
	}
	receive(t, p, s.ID, terminalproto.ACPEvent{Kind: "agent", MessageID: "msg_1", Text: "earlier answer"})
	if err := p.Synchronize(t.Context()); err != nil {
		t.Fatal(err)
	}
	snapshot, _, _, cancel := b.SubscribeChat(uid, s.ID)
	cancel()
	if len(snapshot) != 1 || snapshot[0].Text != "earlier answer" {
		t.Fatalf("replay on a new connection: %+v", snapshot)
	}
}

// A machine restarted mid switch from a chat to its TUI reports the session as
// the chat while it checks tmux. When it finds the TUI running it says so with
// a running report that carries no agent session id: the row follows, as a
// reconcile would make it, so it never shows a chat the machine does not run.
func TestASettledSwitchThatKeepsTheTUIMakesTheRowATerminal(t *testing.T) {
	b, p, uid, agent, machine := switchFixture(t, true)
	s := switchChat(t, b, uid, agent)
	machine.mu.Lock()
	machine.sessions = []terminalproto.SessionSnapshot{{ID: s.ID, Title: "Chat", State: terminalproto.Running, ACPSessionID: switchACPID}}
	machine.mu.Unlock()
	if err := p.Synchronize(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !row(t, b, uid, s.ID).Structured {
		t.Fatal("the hidden switch was not reported as the chat")
	}
	if err := p.Receive(terminalproto.Message{Version: 1, RequestID: ID(), SessionID: s.ID, Generation: p.Generation,
		Body: &terminalproto.SessionChanged{State: terminalproto.Running}}); err != nil {
		t.Fatal(err)
	}
	if !eventually(t, func() bool { return !row(t, b, uid, s.ID).Structured }) {
		t.Fatal("the row still shows a chat beside the TUI the machine kept")
	}
	if b.chatExists(uid, s.ID) {
		t.Fatal("the chat's ring was left beside the TUI")
	}
	if got := row(t, b, uid, s.ID); got.ACPSessionID != switchACPID || got.State != terminalproto.Running {
		t.Fatalf("row %+v", got)
	}
	// A later settle that finds the TUI gone reopens the chat and announces
	// it: the row reported as a terminal becomes the chat again.
	if err := p.Receive(terminalproto.Message{Version: 1, RequestID: ID(), SessionID: s.ID, Generation: p.Generation,
		Body: &terminalproto.SessionChanged{State: terminalproto.Running, ACPSessionID: switchACPID}}); err != nil {
		t.Fatal(err)
	}
	if !row(t, b, uid, s.ID).Structured || !b.chatExists(uid, s.ID) {
		t.Fatal("the reopened chat was not adopted")
	}
}

// A report the machine sent before it answered a switch, and handled after the
// switch changed the row, says what the session was, not what it is: it does
// not undo the switch, in either direction.
func TestAReportReceivedBeforeASwitchAnsweredDoesNotUndoIt(t *testing.T) {
	t.Run("a TUI report after a switch to the chat", func(t *testing.T) {
		b, p, uid, agent, _ := switchFixture(t, true)
		s := switchChat(t, b, uid, agent)
		if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false); err != nil {
			t.Fatal(err)
		}
		before := p.arrived.Load()
		if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeChat, true); err != nil {
			t.Fatal(err)
		}
		receive(t, p, s.ID, terminalproto.ACPEvent{Kind: "agent", MessageID: "msg_1", Text: "replayed answer"})
		p.adoptLateTerminalAt(s.ID, &terminalproto.SessionChanged{State: terminalproto.Running, ActivityAt: time.Now().UnixMilli()}, before)
		if !row(t, b, uid, s.ID).Structured || !b.chatExists(uid, s.ID) {
			t.Fatal("a TUI report older than the switch turned the chat into a terminal")
		}
		snapshot, _, _, cancel := b.SubscribeChat(uid, s.ID)
		cancel()
		if len(snapshot) != 1 || snapshot[0].Text != "replayed answer" {
			t.Fatalf("the chat's events: %+v", snapshot)
		}
	})
	t.Run("a chat announcement after a switch to the TUI", func(t *testing.T) {
		b, p, uid, agent, _ := switchFixture(t, true)
		s := switchChat(t, b, uid, agent)
		before := p.arrived.Load()
		if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false); err != nil {
			t.Fatal(err)
		}
		p.adoptLateChatAt(s.ID, &terminalproto.SessionChanged{State: terminalproto.Running, ACPSessionID: switchACPID}, before)
		if row(t, b, uid, s.ID).Structured || b.chatExists(uid, s.ID) {
			t.Fatal("a chat report older than the switch turned the terminal back into a chat")
		}
	})
}

// The same through the observation loop: the machine sends the TUI's last
// activity report just before its answer to a switch to the chat. The loop may
// handle it before or after the switch changes the row; either way the chat
// stays. Several attempts, as the order is the scheduler's.
func TestAStaleTUIReportThroughTheLoopLeavesTheChat(t *testing.T) {
	for attempt := 0; attempt < 20; attempt++ {
		b, p, uid, agent, machine := switchFixture(t, true)
		s := switchChat(t, b, uid, agent)
		if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false); err != nil {
			t.Fatal(err)
		}
		setMode(machine, func(p *Peer, m terminalproto.Message, in *terminalproto.SessionMode) terminalproto.Body {
			_ = p.Receive(terminalproto.Message{Version: 1, RequestID: ID(), SessionID: s.ID, Generation: p.Generation,
				Body: &terminalproto.SessionChanged{State: terminalproto.Running, ActivityAt: time.Now().UnixMilli()}})
			return terminalproto.SessionChanged{State: terminalproto.Running, ACPSessionID: in.ACPSessionID}
		})
		if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeChat, true); err != nil {
			t.Fatal(err)
		}
		p.settleObservations(5 * time.Second)
		if got := row(t, b, uid, s.ID); !got.Structured || !b.chatExists(uid, s.ID) {
			t.Fatalf("attempt %d: the chat flipped: structured=%v ring=%v", attempt, got.Structured, b.chatExists(uid, s.ID))
		}
	}
}

// A reconcile answer read before a switch's answer says what the session was:
// the reconcile handled after the switch changed the row does not undo it, in
// either direction, and a chat switched to keeps its events.
func TestAReconcileReadBeforeASwitchAnsweredDoesNotUndoIt(t *testing.T) {
	// reconcileAcrossSwitch starts a switch whose answer is held, then
	// reconciles with the machine reporting the session as it was before the
	// switch; the switch is answered after the reconcile's answer was read.
	reconcileAcrossSwitch := func(t *testing.T, b *Broker, p *Peer, uid int64, machine *switchMachine, s store.TerminalSession, to string, before terminalproto.SessionSnapshot) {
		t.Helper()
		held := make(chan terminalproto.Message, 1)
		setMode(machine, func(p *Peer, m terminalproto.Message, in *terminalproto.SessionMode) terminalproto.Body {
			held <- m
			return nil
		})
		done := make(chan error, 1)
		go func() { done <- b.SwitchSessionMode(context.Background(), uid, s.ID, to, true) }()
		m := <-held
		machine.mu.Lock()
		machine.sessions = []terminalproto.SessionSnapshot{before}
		machine.afterReconcile = func() {
			body := terminalproto.SessionChanged{State: terminalproto.Running}
			if to == terminalproto.SessionModeChat {
				body.ACPSessionID = switchACPID
			}
			if err := p.Receive(terminalproto.Message{Version: 1, RequestID: m.RequestID, SessionID: m.SessionID, Generation: p.Generation, Body: &body}); err != nil {
				t.Error(err)
			}
			if err := <-done; err != nil {
				t.Error(err)
			}
			if to == terminalproto.SessionModeChat {
				receive(t, p, s.ID, terminalproto.ACPEvent{Kind: "agent", MessageID: "msg_1", Text: "replayed answer"})
			}
		}
		machine.mu.Unlock()
		if err := p.Synchronize(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("a TUI in the reconcile after a switch to the chat", func(t *testing.T) {
		b, p, uid, agent, machine := switchFixture(t, true)
		s := switchChat(t, b, uid, agent)
		if err := b.SwitchSessionMode(t.Context(), uid, s.ID, terminalproto.SessionModeTerminal, false); err != nil {
			t.Fatal(err)
		}
		reconcileAcrossSwitch(t, b, p, uid, machine, s, terminalproto.SessionModeChat,
			terminalproto.SessionSnapshot{ID: s.ID, Title: "Chat", State: terminalproto.Running})
		if !row(t, b, uid, s.ID).Structured || !b.chatExists(uid, s.ID) {
			t.Fatal("a reconcile older than the switch turned the chat into a terminal")
		}
		snapshot, _, _, cancel := b.SubscribeChat(uid, s.ID)
		cancel()
		if len(snapshot) != 1 || snapshot[0].Text != "replayed answer" {
			t.Fatalf("the chat's events: %+v", snapshot)
		}
	})
	t.Run("a chat in the reconcile after a switch to the TUI", func(t *testing.T) {
		b, p, uid, agent, machine := switchFixture(t, true)
		s := switchChat(t, b, uid, agent)
		reconcileAcrossSwitch(t, b, p, uid, machine, s, terminalproto.SessionModeTerminal,
			terminalproto.SessionSnapshot{ID: s.ID, Title: "Chat", State: terminalproto.Running, ACPSessionID: switchACPID})
		if row(t, b, uid, s.ID).Structured || b.chatExists(uid, s.ID) {
			t.Fatal("a reconcile older than the switch turned the terminal back into a chat")
		}
	})
}

// A reconcile that read the rows while the session was a chat, and acts on
// them after a switch to the TUI finished, leaves no chat ring beside the
// terminal.
func TestARowReadBeforeASwitchAnsweredLeavesNoRingBesideTheTerminal(t *testing.T) {
	b, p, uid, agent, machine := switchFixture(t, true)
	s := switchChat(t, b, uid, agent)
	held := make(chan terminalproto.Message, 1)
	setMode(machine, func(p *Peer, m terminalproto.Message, in *terminalproto.SessionMode) terminalproto.Body {
		held <- m
		return nil
	})
	done := make(chan error, 1)
	go func() {
		done <- b.SwitchSessionMode(context.Background(), uid, s.ID, terminalproto.SessionModeTerminal, true)
	}()
	m := <-held
	machine.mu.Lock()
	machine.sessions = []terminalproto.SessionSnapshot{{ID: s.ID, Title: "Chat", State: terminalproto.Running, ACPSessionID: switchACPID}}
	machine.mu.Unlock()
	old := afterSynchronizeRead
	t.Cleanup(func() { afterSynchronizeRead = old })
	afterSynchronizeRead = func() {
		afterSynchronizeRead = old
		if err := p.Receive(terminalproto.Message{Version: 1, RequestID: m.RequestID, SessionID: m.SessionID, Generation: p.Generation,
			Body: &terminalproto.SessionChanged{State: terminalproto.Running}}); err != nil {
			t.Error(err)
		}
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	if err := p.Synchronize(t.Context()); err != nil {
		t.Fatal(err)
	}
	if row(t, b, uid, s.ID).Structured || b.chatExists(uid, s.ID) {
		t.Fatalf("after the switch to the TUI: structured=%v ring=%v", row(t, b, uid, s.ID).Structured, b.chatExists(uid, s.ID))
	}
}

// A reconcile that reads the rows and checks the adoption while a switch's
// answer is still held changes nothing: the machine may yet restore the chat.
func TestAReconcileWhileASwitchIsHeldChangesNothing(t *testing.T) {
	b, p, uid, agent, machine := switchFixture(t, true)
	s := switchChat(t, b, uid, agent)
	held := make(chan terminalproto.Message, 1)
	setMode(machine, func(p *Peer, m terminalproto.Message, in *terminalproto.SessionMode) terminalproto.Body {
		held <- m
		return nil
	})
	done := make(chan error, 1)
	go func() {
		done <- b.SwitchSessionMode(context.Background(), uid, s.ID, terminalproto.SessionModeTerminal, true)
	}()
	m := <-held
	machine.mu.Lock()
	machine.sessions = []terminalproto.SessionSnapshot{{ID: s.ID, Title: "Chat", State: terminalproto.Running}}
	machine.mu.Unlock()
	if err := p.Synchronize(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !row(t, b, uid, s.ID).Structured || !b.chatExists(uid, s.ID) {
		t.Fatal("a reconcile while the switch was held made the chat a terminal")
	}
	if err := p.Receive(terminalproto.Message{Version: 1, RequestID: m.RequestID, SessionID: m.SessionID, Generation: p.Generation,
		Body: &terminalproto.SessionChanged{State: terminalproto.Running}}); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
