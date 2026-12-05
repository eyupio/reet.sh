package terminalbroker

import (
	"context"
	"errors"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestStructuredStartupEffortRequiresStartupOptionsNotTerminalPresets(t *testing.T) {
	for _, live := range []bool{false, true} {
		t.Run(map[bool]string{false: "legacy", true: "live"}[live], func(t *testing.T) {
			b, _, uid, agent := chatFixtureCaps(t, nil, func(c *terminalproto.Capabilities) {
				c.ACPLiveControls = true
				c.ACPStartOptions = live
				c.AgentsV2 = false
			})
			s, err := b.Create(t.Context(), uid, agent, ID(), terminalproto.Create{Title: "Effort", Cols: 100, Rows: 30, Tool: "opencode", Structured: true, Trust: true, Dir: "/tmp", Model: "provider/model", Effort: "ultra"})
			if !live {
				if !errors.Is(err, ErrLaunchOptionNeedsReet) {
					t.Fatal("legacy machine admitted effort", err)
				}
				return
			}
			if err != nil || s.Effort != "ultra" || s.Model != "provider/model" {
				t.Fatalf("settings lost at admission: %+v %v", s, err)
			}
		})
	}
}

func TestStructuredEffortRefusalClearsUnconfirmedSessionSettings(t *testing.T) {
	b, _, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) { c.ACPLiveControls = true; c.ACPStartOptions = true }, nil, func(m terminalproto.Message) (terminalproto.Body, bool) {
		if op, ok := m.Body.(terminalproto.Create); ok && op.Structured {
			return terminalproto.Result{Code: terminalproto.ACPUnavailable, Detail: "The chosen effort is unsupported for this model."}, true
		}
		return nil, true
	})
	_, err := b.Create(t.Context(), uid, agent, ID(), terminalproto.Create{Title: "Refused effort", Cols: 100, Rows: 30, Tool: "opencode", Structured: true, Trust: true, Dir: "/tmp", Model: "provider/model", Effort: "ultra"})
	if err == nil {
		t.Fatal("unsupported effort admitted")
	}
	rows, err := b.st.TerminalSessionsFor(uid)
	if err != nil || len(rows) != 1 || rows[0].Model != "" || rows[0].Effort != "" {
		t.Fatalf("unconfirmed settings retained: %+v %v", rows, err)
	}
}

func TestLiveControlsRequireNegotiationAndPersistReadback(t *testing.T) {
	b, _, uid, agent := chatFixture(t)
	s := chatSession(t, b, uid, agent)
	if _, err := b.ChatControl(t.Context(), uid, s.ID, terminalproto.ACPControl{Action: "get"}); !errors.Is(err, ErrLiveControlsUnsupported) {
		t.Fatalf("old connector admitted controls: %v", err)
	}
	b, _, uid, agent = chatFixtureCaps(t, nil, func(c *terminalproto.Capabilities) { c.ACPLiveControls = true; c.ACPStartOptions = true })
	s = chatSession(t, b, uid, agent)
	answer, err := b.ChatControl(t.Context(), uid, s.ID, terminalproto.ACPControl{Action: "set", ConfigID: "effort", Value: "high"})
	if err != nil || !answer.Controls.Working {
		t.Fatalf("working session refused controls: %+v %v", answer, err)
	}
	fresh, err := b.st.TerminalSessionFor(uid, s.ID)
	if err != nil || fresh.Model != "provider/current" || fresh.Effort != "high" {
		t.Fatalf("readback not persisted: %+v %v", fresh, err)
	}
	if _, err := b.ChatControl(t.Context(), uid+1, s.ID, terminalproto.ACPControl{Action: "get"}); err == nil {
		t.Fatal("foreign account accessed controls")
	}
}

// A create that names a provider reaches the machine only when it negotiated
// acp-provider-v1, for a structured Cline chat.
func TestProviderRequiresTheNegotiatedCapability(t *testing.T) {
	for _, supported := range []bool{false, true} {
		t.Run(map[bool]string{false: "legacy", true: "provider"}[supported], func(t *testing.T) {
			var mu sync.Mutex
			var sent []terminalproto.Create
			b, _, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) {
				c.AgentsV2, c.ACPLiveControls, c.ACPProvider = true, true, supported
				c.Tools = []string{"cline"}
				entries := []terminalproto.ACPAgent{{Tool: "cline", Adapter: "cline", State: "available", MinimumVersion: "3.0.74", History: true, Model: true, Approval: true}}
				c.ACPAgents = &entries
			}, nil, func(m terminalproto.Message) (terminalproto.Body, bool) {
				if create, ok := m.Body.(terminalproto.Create); ok {
					mu.Lock()
					sent = append(sent, create)
					mu.Unlock()
					// Cline's own session id shape, which a Cline create requires.
					return terminalproto.SessionChanged{State: terminalproto.Running, ACPSessionID: "1793848855723_8zvJS_cli"}, true
				}
				return nil, true
			})
			create := terminalproto.Create{Title: "Source", Cols: 100, Rows: 30, Tool: "cline", Structured: true, Dir: "/tmp", Provider: "cline-pass"}
			_, err := b.Create(t.Context(), uid, agent, ID(), create)
			if !supported {
				if !errors.Is(err, ErrLaunchOptionNeedsReet) {
					t.Fatal("a machine without acp-provider-v1 admitted a provider", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			mu.Lock()
			defer mu.Unlock()
			if len(sent) != 1 || sent[0].Provider != "cline-pass" {
				t.Fatalf("the machine did not receive the provider: %+v", sent)
			}
			notChat := create
			notChat.Structured = false
			if _, err := b.Create(t.Context(), uid, agent, ID(), notChat); err == nil {
				t.Fatal("a provider was admitted for a terminal session")
			}
		})
	}
}

// The commands control reaches only a machine that negotiated acp-commands-v1;
// an older one is refused here with a plain sentence, and nothing is sent.
func TestCommandsRequireTheNegotiatedCapability(t *testing.T) {
	for _, supported := range []bool{false, true} {
		t.Run(map[bool]string{false: "legacy", true: "commands"}[supported], func(t *testing.T) {
			asked := 0
			b, _, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) { c.ACPLiveControls, c.ACPCommands = true, supported }, nil, func(m terminalproto.Message) (terminalproto.Body, bool) {
				if c, ok := m.Body.(*terminalproto.ACPControl); ok && c.Action == "commands" {
					asked++
					return terminalproto.ACPControlResult{Controls: terminalproto.ACPControls{Options: []terminalproto.ACPSetting{}}, Commands: []terminalproto.ACPCommand{{Name: "review", Description: "Review changes"}}}, true
				}
				return nil, true
			})
			s := chatSession(t, b, uid, agent)
			answer, err := b.ChatControl(t.Context(), uid, s.ID, terminalproto.ACPControl{Action: "commands"})
			if !supported {
				if !errors.Is(err, ErrChatCommandsUnsupported) || asked != 0 {
					t.Fatalf("a machine without acp-commands-v1 was asked: %v %d", err, asked)
				}
				return
			}
			if err != nil || len(answer.Commands) != 1 || answer.Commands[0].Name != "review" {
				t.Fatalf("commands = %+v %v", answer, err)
			}
			if _, err := b.ChatControl(t.Context(), uid+1, s.ID, terminalproto.ACPControl{Action: "commands"}); err == nil {
				t.Fatal("another account read the commands")
			}
		})
	}
}

// A read or set whose answer lists the chat's source keeps it with the session.
func TestControlsReadBackRecordsTheSource(t *testing.T) {
	b, _, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) {
		c.AgentsV2, c.ACPLiveControls, c.ACPProvider = true, true, true
		c.Tools = []string{"cline"}
		entries := []terminalproto.ACPAgent{{Tool: "cline", Adapter: "cline", State: "available", MinimumVersion: "3.0.74", History: true, Model: true, Approval: true}}
		c.ACPAgents = &entries
	}, nil, func(m terminalproto.Message) (terminalproto.Body, bool) {
		switch m.Body.(type) {
		case terminalproto.Create:
			return terminalproto.SessionChanged{State: terminalproto.Running, ACPSessionID: "1793848855723_8zvJS_cli"}, true
		case *terminalproto.ACPControl:
			return terminalproto.ACPControlResult{Controls: terminalproto.ACPControls{Model: "m", Options: []terminalproto.ACPSetting{{ID: "provider", Category: "provider", Current: "openrouter", Values: []string{"openrouter", "cline-pass"}}}}}, true
		}
		return nil, true
	})
	s, err := b.Create(t.Context(), uid, agent, ID(), terminalproto.Create{Title: "Source", Cols: 100, Rows: 30, Tool: "cline", Structured: true, Dir: "/tmp"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.ChatControl(t.Context(), uid, s.ID, terminalproto.ACPControl{Action: "get"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := b.st.TerminalSessionFor(uid, s.ID); got.Provider != "openrouter" {
		t.Fatalf("source not kept: %+v", got)
	}
}

func liveControlsFixture(t *testing.T, script func(terminalproto.Message) (terminalproto.Body, bool)) (*Broker, *Peer, int64, store.TerminalSession) {
	t.Helper()
	b, p, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) { c.ACPLiveControls = true; c.ACPStartOptions = true }, nil, script)
	s := chatSession(t, b, uid, agent)
	if _, err := b.ChatControl(t.Context(), uid, s.ID, terminalproto.ACPControl{Action: "get"}); err != nil {
		t.Fatal(err)
	}
	return b, p, uid, s
}

func TestFailedSetBeforeSendingKeepsTheStoredControls(t *testing.T) {
	b, p, uid, s := liveControlsFixture(t, nil)
	p.send = func(context.Context, terminalproto.Message) error { return errors.New("peer gone") }
	_, err := b.ChatControl(t.Context(), uid, s.ID, terminalproto.ACPControl{Action: "set", ConfigID: "model", Value: "provider/other"})
	if !errors.Is(err, ErrOffline) {
		t.Fatalf("err %v", err)
	}
	if got, _ := b.st.TerminalSessionFor(uid, s.ID); got.Model != "provider/current" || got.Effort != "high" {
		t.Fatalf("stored controls changed: %+v", got)
	}
}

func TestLostAckClearsOnlyTheFieldThatWasSet(t *testing.T) {
	var lose atomic.Bool
	b, _, uid, s := liveControlsFixture(t, func(m terminalproto.Message) (terminalproto.Body, bool) {
		_, isControl := m.Body.(*terminalproto.ACPControl)
		return nil, !(isControl && lose.Load())
	})
	lose.Store(true)
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	if _, err := b.ChatControl(ctx, uid, s.ID, terminalproto.ACPControl{Action: "set", ConfigID: "model", Value: "provider/other"}); !errors.Is(err, ErrOffline) {
		t.Fatalf("err %v", err)
	}
	if got, _ := b.st.TerminalSessionFor(uid, s.ID); got.Model != "" || got.Effort != "high" {
		t.Fatalf("wrong fields cleared: %+v", got)
	}
}

// TestStructuredCreateForAnAgentWithNoChatSaysSo: asking for a Gaffer chat on an agent reet has no chat for is not a
// machine that needs updating.
func TestStructuredCreateForAnAgentWithNoChatSaysSo(t *testing.T) {
	b, _, uid, agent := chatFixtureCaps(t, nil, func(c *terminalproto.Capabilities) { c.AgentsV2 = true })
	_, err := b.Create(t.Context(), uid, agent, ID(), terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "copilot", Structured: true, Trust: true, Dir: "/tmp"})
	if !errors.Is(err, ErrNoChatForTool) {
		t.Fatalf("err = %v, want %v", err, ErrNoChatForTool)
	}
	_, err = b.Create(t.Context(), uid, agent, ID(), terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "nosuchagent", Structured: true, Trust: true, Dir: "/tmp"})
	if !errors.Is(err, ErrToolUnavailable) {
		t.Fatalf("unknown tool: err = %v, want %v", err, ErrToolUnavailable)
	}
}

func TestAConfirmedModelChangeForgetsTheContextSize(t *testing.T) {
	model := "provider/current"
	b, _, uid, s := liveControlsFixture(t, func(m terminalproto.Message) (terminalproto.Body, bool) {
		if c, ok := m.Body.(*terminalproto.ACPControl); ok {
			if c.Action == "set" && c.ConfigID == "model" {
				model = c.Value
			}
			return terminalproto.ACPControlResult{Controls: terminalproto.ACPControls{Model: model, Options: []terminalproto.ACPSetting{{ID: "effort", Category: "thought_level", Current: "high", Values: []string{"low", "high"}}}}}, true
		}
		return nil, true
	})
	if err := b.st.AddTerminalSessionUsage(uid, s.ID, 10, 5, 0, 300, 1000); err != nil {
		t.Fatal(err)
	}
	// An effort-only set leaves the model, so the context stays.
	if _, err := b.ChatControl(t.Context(), uid, s.ID, terminalproto.ACPControl{Action: "set", ConfigID: "effort", Value: "low"}); err != nil {
		t.Fatal(err)
	}
	if u, _ := b.st.TerminalSessionUsageFor(uid, s.ID); u.ContextSize != 1000 || u.ContextUsed != 300 {
		t.Fatalf("context cleared by an effort set: %+v", u)
	}
	if _, err := b.ChatControl(t.Context(), uid, s.ID, terminalproto.ACPControl{Action: "set", ConfigID: "model", Value: "provider/other"}); err != nil {
		t.Fatal(err)
	}
	if u, _ := b.st.TerminalSessionUsageFor(uid, s.ID); u.ContextSize != 0 || u.ContextUsed != 0 || u.InputTokens != 10 || u.OutputTokens != 5 {
		t.Fatalf("after a model change: %+v", u)
	}
}
