package terminalbroker

import (
	"errors"
	"sync"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// A provider on a terminal launch reaches only a machine that negotiated
// terminal-provider-v1, and only for an agent whose preset maps one. The row
// keeps it, so a later switch to the chat carries the same source.
func TestTerminalProviderNeedsTheFeatureAndTheAgent(t *testing.T) {
	for _, tc := range []struct {
		name     string
		feature  bool
		tool     string
		provider string
		want     error
	}{
		{"older machine", false, "cline", "cline-pass", ErrLaunchOptionNeedsReet},
		{"negotiated", true, "cline", "cline-pass", nil},
		// An agent with no provider mapping is refused as invalid, whatever the machine negotiated.
		{"agent without a provider flag", true, "codex", "cline-pass", terminalproto.ErrInvalid},
		{"agent without a provider flag, older machine", false, "codex", "cline-pass", terminalproto.ErrInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			var sent []terminalproto.Create
			b, _, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) {
				c.AgentsV2, c.TerminalProvider, c.Tools = true, tc.feature, []string{"cline", "codex"}
			}, nil, func(m terminalproto.Message) (terminalproto.Body, bool) {
				if create, ok := m.Body.(terminalproto.Create); ok {
					mu.Lock()
					sent = append(sent, create)
					mu.Unlock()
					return terminalproto.SessionChanged{State: terminalproto.Running}, true
				}
				return nil, true
			})
			s, err := b.Create(t.Context(), uid, agent, ID(), terminalproto.Create{Title: "Source", Cols: 100, Rows: 30, Tool: tc.tool, Provider: tc.provider})
			if tc.want != nil {
				if !errors.Is(err, tc.want) {
					t.Fatalf("err = %v, want %v", err, tc.want)
				}
				mu.Lock()
				defer mu.Unlock()
				if len(sent) != 0 {
					t.Fatalf("a refused launch reached the machine: %+v", sent)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			mu.Lock()
			defer mu.Unlock()
			if len(sent) != 1 || sent[0].Provider != tc.provider || sent[0].Structured {
				t.Fatalf("the machine did not receive the terminal provider: %+v", sent)
			}
			if got, _ := b.st.TerminalSessionFor(uid, s.ID); got.Provider != tc.provider {
				t.Fatalf("the row did not keep the source: %+v", got)
			}
		})
	}
}
