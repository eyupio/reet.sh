package agenthealth

import (
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// A machine claims session-mcp only to a controller that advertised it, so an
// older controller is never sent the capability and never sends the field.
func TestSessionMCPFollowsTheControllerAdvertisement(t *testing.T) {
	for advertised, want := range map[string]bool{"": false, terminalproto.ACPFeature: false, terminalproto.SessionMCPFeature: true, "session-mcp-v2": false} {
		cfg := AgentConfig{}
		negotiateFeatures(&cfg, advertised)
		if cfg.sessionMCP != want || terminalproto.SupportsSessionMCP(terminalFeatures(cfg)) != want {
			t.Fatalf("%q: sessionMCP %v, features %q", advertised, cfg.sessionMCP, terminalFeatures(cfg))
		}
	}
}
