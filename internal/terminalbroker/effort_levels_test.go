package terminalbroker

import (
	"errors"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// A level beyond low, medium and high reaches only a machine that negotiated
// effort-levels-v1, and only for an agent whose preset maps it.
func TestTerminalEffortLevelsNeedTheFeatureAndTheAgent(t *testing.T) {
	for _, tc := range []struct {
		levels       bool
		tool, effort string
		want         error
	}{
		{false, "claude", "max", ErrLaunchOptionNeedsReet},
		{true, "claude", "max", nil},
		{true, "codex", "max", nil},
		{false, "codex", "xhigh", ErrLaunchOptionNeedsReet},
		{true, "cline", "max", ErrLaunchOptionUnsupported},
		{false, "claude", "high", nil},
		{false, "opencode", "high", ErrLaunchOptionUnsupported},
		// No mapping beats a missing feature: updating reet would not help.
		{false, "cline", "max", ErrLaunchOptionUnsupported},
	} {
		b, _, uid, agent := chatFixtureCaps(t, nil, func(c *terminalproto.Capabilities) {
			c.AgentsV2, c.EffortLevels, c.Tools = true, tc.levels, []string{"claude", "cline", "codex", "opencode"}
		})
		_, err := b.Create(t.Context(), uid, agent, ID(), terminalproto.Create{Title: "Effort", Cols: 100, Rows: 30, Tool: tc.tool, Effort: tc.effort})
		if tc.want == nil && err != nil || tc.want != nil && !errors.Is(err, tc.want) {
			t.Fatalf("%+v: %v", tc, err)
		}
	}
}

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
			terminalproto.Create{Tool: "opencode", Structured: true, Trust: true, Dir: "/tmp", Effort: "high"}, ErrLaunchOptionNeedsReet},
		{"an effort the agent has no mapping for", func(c *terminalproto.Capabilities) { c.EffortLevels = false },
			terminalproto.Create{Tool: "opencode", Effort: "high"}, ErrLaunchOptionUnsupported},
		{"a chat effort for an agent whose chat has none", func(c *terminalproto.Capabilities) {
			c.Tools = []string{"cline"}
			c.ACPAgents = &[]terminalproto.ACPAgent{{Tool: "cline", Adapter: "cline", State: "available", MinimumVersion: "3.0.74", History: true, Model: true, Approval: true}}
		},
			terminalproto.Create{Tool: "cline", Structured: true, Trust: true, Dir: "/tmp", Effort: "high"}, ErrLaunchOptionUnsupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, _, uid, agent := chatFixtureCaps(t, nil, func(c *terminalproto.Capabilities) {
				c.AgentsV2, c.EffortLevels, c.ACPLiveControls, c.ACPStartOptions, c.Tools = true, true, true, true, []string{"claude", "codex", "opencode"}
				tc.caps(c)
			})
			tc.in.Title, tc.in.Cols, tc.in.Rows = "Refused", 100, 30
			if _, err := b.Create(t.Context(), uid, agent, ID(), tc.in); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestCreateRefusedByTheMachineForItsVersionSaysUpdateTheAgent(t *testing.T) {
	b, _, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) {
		c.AgentsV2, c.EffortLevels, c.Tools = true, true, []string{"codex"}
	}, nil, func(m terminalproto.Message) (terminalproto.Body, bool) {
		if _, ok := m.Body.(terminalproto.Create); ok {
			return terminalproto.Result{Code: terminalproto.LaunchOptionUnsupported}, true
		}
		return nil, true
	})
	_, err := b.Create(t.Context(), uid, agent, ID(), terminalproto.Create{Title: "Old", Cols: 100, Rows: 30, Tool: "codex", Effort: "high"})
	if !errors.Is(err, ErrLaunchToolTooOld) {
		t.Fatalf("err = %v, want %v", err, ErrLaunchToolTooOld)
	}
}
